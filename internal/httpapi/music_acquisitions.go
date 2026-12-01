package httpapi

import (
	"net/http"
	"strconv"

	"github.com/faaaaq/ReelScarey/internal/music"
)

func (s *Server) musicAlbumAcquire(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	var body struct {
		Root        string `json:"root"`
		Format      string `json:"format"`
		AudioSource string `json:"audio_source"`
		Reviewed    bool   `json:"reviewed"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if !body.Reviewed {
		fail(w, 400, "review_required", "Review the album before starting the download.")
		return
	}
	job, err := s.music.StartAlbumAcquisition(r.Context(), id, body.Root, body.Format, body.AudioSource)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 202, job)
}

func (s *Server) musicProviderAlbumAcquire(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	var body struct {
		Root        string `json:"root"`
		Format      string `json:"format"`
		AudioSource string `json:"audio_source"`
		Reviewed    bool   `json:"reviewed"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if !body.Reviewed {
		fail(w, 400, "review_required", "Review the album before starting the download.")
		return
	}
	job, err := s.music.StartProviderAlbumAcquisition(r.Context(), strconv.FormatInt(id, 10), body.Root, body.Format, body.AudioSource)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 202, job)
}

func (s *Server) musicAcquisitions(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	switch r.Method {
	case http.MethodGet:
		page, valid := pageNumber(r, 100000)
		if !valid {
			fail(w, 400, "invalid_music", "Choose a valid acquisition page.")
			return
		}
		jobs, err := s.music.ListAcquisitions(r.Context(), page)
		if err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 200, jobs)
	case http.MethodPost:
		var body struct {
			SourceURL  string                        `json:"source_url"`
			SourceKind string                        `json:"source_kind"`
			Title      string                        `json:"title"`
			Root       string                        `json:"root"`
			Format     string                        `json:"format"`
			Tracks     []music.AcquisitionTrackInput `json:"tracks"`
			Reviewed   bool                          `json:"reviewed"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		if !body.Reviewed {
			fail(w, 400, "review_required", "Review the selected tracks before starting the download.")
			return
		}
		job, err := s.music.StartAcquisition(r.Context(), body.SourceURL, body.SourceKind, body.Title, body.Root, body.Format, body.Tracks)
		if err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 202, job)
	default:
		w.Header().Set("Allow", "GET, POST")
		fail(w, 405, "method_not_allowed", "Use GET or POST.")
	}
}

func (s *Server) musicAcquisition(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	job, err := s.music.Acquisition(r.Context(), id)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, job)
}

func (s *Server) musicAcquisitionAcknowledge(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	job, err := s.music.AcknowledgeAcquisition(r.Context(), id)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, job)
}

func (s *Server) musicAcquisitionRetry(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	job, err := s.music.RetryAcquisitionTracks(r.Context(), id)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, job)
}

func (s *Server) musicAcquisitionTrackRetry(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	trackID, err := strconv.ParseInt(r.PathValue("track"), 10, 64)
	if err != nil || trackID < 1 {
		fail(w, 400, "invalid_music", "Choose a failed acquisition track.")
		return
	}
	var body struct {
		SourceURL string `json:"source_url"`
		Reviewed  bool   `json:"reviewed"`
	}
	if !decodeBoundedJSON(w, r, &body, 8<<10) {
		return
	}
	job, err := s.music.RetryAcquisitionTrack(r.Context(), id, trackID, body.SourceURL, body.Reviewed)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, job)
}

func (s *Server) musicLinkPreview(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	var body struct {
		URL string `json:"url"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	preview, err := s.music.ResolveLink(r.Context(), body.URL)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, preview)
}

func (s *Server) musicLinkAcquire(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	var body struct {
		URL          string `json:"url"`
		TrackIndices []int  `json:"track_indices"`
		Root         string `json:"root"`
		Format       string `json:"format"`
		Reviewed     bool   `json:"reviewed"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if !body.Reviewed {
		fail(w, 400, "review_required", "Review the selected tracks before starting the download.")
		return
	}
	preview, err := s.music.ResolveLink(r.Context(), body.URL)
	if err != nil {
		s.musicError(w, err)
		return
	}
	if len(body.TrackIndices) == 0 || len(body.TrackIndices) > 100 {
		fail(w, 400, "invalid_music", "Select between 1 and 100 tracks.")
		return
	}
	seen := map[int]bool{}
	tracks := make([]music.AcquisitionTrackInput, 0, len(body.TrackIndices))
	for _, index := range body.TrackIndices {
		if index < 0 || index >= len(preview.Tracks) || seen[index] {
			fail(w, 400, "invalid_music", "A selected track is not part of this link.")
			return
		}
		seen[index] = true
		track := preview.Tracks[index]
		tracks = append(tracks, music.AcquisitionTrackInput{
			Title: track.Title, Artist: track.Artist, Album: track.Album, AlbumArtist: track.AlbumArtist,
			Year: track.Year, TrackNumber: track.TrackNumber, DiscNumber: track.DiscNumber,
			DurationMS: track.DurationMS, CoverURL: track.CoverURL, SourceURL: track.SourceURL, SearchQuery: track.SearchQuery,
		})
	}
	job, err := s.music.StartAcquisition(r.Context(), body.URL, "link", preview.Title, body.Root, body.Format, tracks)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 202, job)
}
