package httpapi

import (
	"net/http"
	"strings"

	"github.com/faaaaq/ReelScarey/internal/music"
	"github.com/faaaaq/ReelScarey/internal/organization"
)

func (s *Server) musicScans(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	switch r.Method {
	case http.MethodGet:
		page, valid := pageNumber(r, 100000)
		if !valid {
			fail(w, 400, "invalid_music", "Choose a valid page.")
			return
		}
		items, err := s.music.ListScans(r.Context(), page)
		if err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 200, items)
	case http.MethodPost:
		var body struct {
			Root  string   `json:"root"`
			Roots []string `json:"roots"`
			Full  bool     `json:"full"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		root := strings.TrimSpace(body.Root)
		selected := body.Roots
		if len(selected) > 0 {
			configured, err := organization.New(s.db, s.config).EffectiveRoots(r.Context(), "music", "music")
			if err != nil {
				s.internal(w, "music_scan_roots", err)
				return
			}
			allowed := map[string]bool{}
			for _, item := range configured {
				allowed[item] = true
			}
			clean := make([]string, 0, len(selected))
			for _, item := range selected {
				item = strings.TrimSpace(strings.ReplaceAll(item, "\\", "/"))
				for len(item) > 1 && strings.HasSuffix(item, "/") {
					item = strings.TrimSuffix(item, "/")
				}
				if !allowed[item] {
					fail(w, 400, "invalid_music_scan", "Choose configured music roots from library roots.")
					return
				}
				clean = append(clean, item)
			}
			selected = clean
		}
		if len(selected) == 0 && root != "" {
			selected = []string{root}
		}
		if len(selected) == 0 {
			fail(w, 400, "invalid_music_scan", "Choose at least one configured music root below the media root.")
			return
		}
		scan, err := s.music.StartScanRootsFull(r.Context(), selected, body.Full)
		if err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 202, scan)
	default:
		w.Header().Set("Allow", "GET, POST")
		fail(w, 405, "method_not_allowed", "Use GET or POST.")
	}
}

func (s *Server) musicScan(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	page, valid := pageNumber(r, 100000)
	if !valid {
		fail(w, 400, "invalid_music", "Choose a valid page.")
		return
	}
	out, err := s.music.ScanPageFiltered(r.Context(), id, page, r.URL.Query().Get("state"))
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, out)
}

func (s *Server) musicScanRegister(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	var body struct {
		FileIDs  []int64 `json:"file_ids"`
		Reviewed bool    `json:"reviewed"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if !body.Reviewed {
		fail(w, 400, "review_required", "Review the matched files before registering them.")
		return
	}
	registered, err := s.music.RegisterScan(r.Context(), id, body.FileIDs)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, map[string]any{"registered": registered})
}

func (s *Server) musicScanAlbumLookup(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	if _, ok := musicID(w, r); !ok {
		return
	}
	query := r.URL.Query()
	search, preview := s.music.SearchScanAlbums, s.music.PreviewScanAlbum
	id := query.Get("release_group_id")
	switch query.Get("source") {
	case "", "musicbrainz":
	case "itunes":
		search, preview = s.music.SearchITunesScanAlbums, s.music.PreviewITunesScanAlbum
		id = query.Get("collection_id")
	default:
		fail(w, 400, "invalid_music", "Choose MusicBrainz or iTunes.")
		return
	}
	if id != "" {
		album, err := preview(r.Context(), id)
		if err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 200, album)
		return
	}

	if album := strings.TrimSpace(query.Get("album")); album == "" {
		artist, title := strings.TrimSpace(query.Get("artist")), strings.TrimSpace(query.Get("title"))
		if artist == "" || title == "" {
			fail(w, 400, "invalid_music", "Search by album, or by artist and title.")
			return
		}
		items, complete, err := s.music.SearchScanRecordings(r.Context(), artist, title)
		if err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 200, map[string]any{"items": items, "complete": complete})
		return
	}
	items, complete, err := search(r.Context(), query.Get("album"))
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, map[string]any{"items": items, "complete": complete})
}
func (s *Server) musicScanCorrections(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	var body struct {
		music.ScanCorrections
		Reviewed bool `json:"reviewed"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if !body.Reviewed {
		fail(w, 400, "review_required", "Review the track assignments before saving.")
		return
	}
	if err := s.music.CorrectScanMatches(r.Context(), id, body.ScanCorrections); err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, map[string]int{"matched": len(body.Files)})
}

func (s *Server) musicScanDiscover(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	var body struct {
		FileIDs  []int64 `json:"file_ids"`
		All      bool    `json:"all"`
		Reviewed bool    `json:"reviewed"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if !body.Reviewed {
		fail(w, 400, "review_required", "Review the unresolved files before discovering catalog entries.")
		return
	}
	if body.All && len(body.FileIDs) > 0 {
		fail(w, 400, "invalid_music", "Choose selected unresolved files or all unresolved files, not both.")
		return
	}
	if !body.All && (len(body.FileIDs) < 1 || len(body.FileIDs) > music.MaxDiscoverFiles) {
		fail(w, 400, "invalid_music", "Choose between 1 and 500 unresolved files, or all unresolved files.")
		return
	}
	for _, fileID := range body.FileIDs {
		if fileID < 1 {
			fail(w, 400, "invalid_music", "Choose valid unresolved files.")
			return
		}
	}
	result, err := s.music.DiscoverScan(r.Context(), id, body.FileIDs, body.All)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, result)
}

func (s *Server) musicScanFingerprint(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	var body struct {
		FileIDs  []int64 `json:"file_ids"`
		All      bool    `json:"all"`
		Reviewed bool    `json:"reviewed"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if !body.Reviewed {
		fail(w, 400, "review_required", "Review the unresolved files before fingerprint matching.")
		return
	}
	if body.All && len(body.FileIDs) > 0 {
		fail(w, 400, "invalid_music", "Choose selected unresolved files or all unresolved files, not both.")
		return
	}
	if !body.All && (len(body.FileIDs) < 1 || len(body.FileIDs) > music.MaxDiscoverFiles) {
		fail(w, 400, "invalid_music", "Choose between 1 and 500 unresolved files; at most 20 are fingerprinted per run.")
		return
	}
	for _, fileID := range body.FileIDs {
		if fileID < 1 {
			fail(w, 400, "invalid_music", "Choose valid unresolved files.")
			return
		}
	}
	result, err := s.music.FingerprintScan(r.Context(), id, body.FileIDs, body.All)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, result)
}

func (s *Server) musicScanMatchAll(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	var body struct {
		Reviewed bool `json:"reviewed"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if !body.Reviewed {
		fail(w, 400, "review_required", "Review the unresolved files before matching them all.")
		return
	}
	scan, err := s.music.RequestMatchAll(r.Context(), id, true)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 202, scan)
}

func (s *Server) musicScanFinalize(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	var body struct {
		Reviewed bool `json:"reviewed"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if !body.Reviewed {
		fail(w, 400, "review_required", "Review the matched files before registering and organizing them.")
		return
	}
	scan, err := s.music.RequestFinalize(r.Context(), id, true)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 202, scan)
}

func (s *Server) musicAcoustID(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	switch r.Method {
	case http.MethodGet:
		status, err := s.music.AcoustIDStatus(r.Context())
		if err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 200, status)
	case http.MethodPut:
		var body struct {
			APIKey string `json:"api_key"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		if !music.ValidAcoustIDKey(body.APIKey) {
			fail(w, 400, "invalid_acoustid_key", "Enter an AcoustID application key of 8–128 printable characters.")
			return
		}
		if err := s.music.SaveAcoustIDKey(r.Context(), body.APIKey); err != nil {
			s.musicError(w, err)
			return
		}
		status, err := s.music.AcoustIDStatus(r.Context())
		if err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 200, status)
	case http.MethodDelete:
		if err := s.music.DeleteAcoustIDKey(r.Context()); err != nil {
			s.musicError(w, err)
			return
		}
		status, err := s.music.AcoustIDStatus(r.Context())
		if err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 200, status)
	default:
		w.Header().Set("Allow", "GET, PUT, DELETE")
		fail(w, 405, "method_not_allowed", "Use GET, PUT or DELETE.")
	}
}

func (s *Server) musicMusicBrainz(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	switch r.Method {
	case http.MethodGet:
		status, err := s.music.MusicBrainzStatus(r.Context())
		if err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 200, status)
	case http.MethodPut:
		var body struct {
			BaseURL string `json:"base_url"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		if strings.TrimSpace(body.BaseURL) == "" {
			fail(w, 400, "invalid_musicbrainz_url", "Enter a MusicBrainz base URL, or reset to the public server.")
			return
		}
		status, err := s.music.SaveMusicBrainzBaseURL(r.Context(), body.BaseURL)
		if err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 200, status)
	case http.MethodDelete:
		status, err := s.music.DeleteMusicBrainzBaseURL(r.Context())
		if err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 200, status)
	default:
		w.Header().Set("Allow", "GET, PUT, DELETE")
		fail(w, 405, "method_not_allowed", "Use GET, PUT or DELETE.")
	}
}

func (s *Server) musicScanCancel(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	var body struct{}
	if !decodeJSON(w, r, &body) {
		return
	}
	if err := s.music.CancelScan(r.Context(), id); err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, map[string]bool{"cancelled": true})
}

func (s *Server) musicScanSkip(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	var body struct {
		FileID int64 `json:"file_id"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.FileID < 1 {
		fail(w, 400, "invalid_music", "Choose a scanned file to skip.")
		return
	}
	if err := s.music.SkipScanFile(r.Context(), id, body.FileID); err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, map[string]bool{"skipped": true})
}
