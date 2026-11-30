package music

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"
	"unicode"
)

type ScanAlbumCandidate struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Artist     string `json:"artist"`
	Year       *int   `json:"year"`
	TrackCount int    `json:"track_count,omitempty"`
}

type ScanAlbumPreview struct {
	ScanAlbumCandidate
	Tracks []Track `json:"tracks"`
}

const albumTitleSearchLimit = 15

func (s *Service) SearchScanAlbums(ctx context.Context, title string) ([]ScanAlbumCandidate, bool, error) {
	title, ok := cleanText(title, 500)
	if !ok {
		return nil, false, ErrInvalidInput
	}
	var response mbReleaseGroupSearch
	if err := s.client.request(ctx, "/release-group", url.Values{
		"query": {"releasegroup:" + quoteSearchValue(title)},
		"limit": {strconv.Itoa(albumTitleSearchLimit)},
	}, &response, 2<<20); err != nil {
		return nil, false, err
	}
	if response.Count < len(response.ReleaseGroups) || response.Offset != 0 || len(response.ReleaseGroups) > albumTitleSearchLimit {
		return nil, false, invalidResponse("album search")
	}
	results := make([]ScanAlbumCandidate, 0, len(response.ReleaseGroups))
	seen := map[string]bool{}
	for _, raw := range response.ReleaseGroups {
		album, err := normalizeAlbum(raw)
		if err != nil {
			return nil, false, err
		}
		if !seen[album.MusicBrainzID] {
			results = append(results, ScanAlbumCandidate{ID: album.MusicBrainzID, Title: album.Title, Artist: releaseGroupCredit(raw), Year: album.Year})
			seen[album.MusicBrainzID] = true
		}
	}
	return results, response.Count == len(response.ReleaseGroups), nil
}

// SearchScanRecordings finds albums through a recording search scoped to an
// artist and a track title. The album-title search cannot help when the album
// is unknown, which is the common case for a loose track, so the release
// groups credited on the matching recordings are offered instead. Hits whose
// release groups are unknown still report the recording itself so the caller
// can show that the track exists without a usable album.
func (s *Service) SearchScanRecordings(ctx context.Context, artist, title string) ([]ScanAlbumCandidate, bool, error) {
	artist, okArtist := cleanText(artist, 500)
	title, okTitle := cleanText(title, 500)
	if !okArtist || !okTitle {
		return nil, false, ErrInvalidInput
	}
	hits, err := s.client.SearchRecordingByArtistName(ctx, artist, title)
	if err != nil {
		return nil, false, err
	}
	results := make([]ScanAlbumCandidate, 0, len(hits))
	seen := map[string]bool{}
	for _, hit := range hits {
		for _, group := range hit.ReleaseGroups {
			if seen[group.MusicBrainzID] {
				continue
			}
			seen[group.MusicBrainzID] = true
			results = append(results, ScanAlbumCandidate{
				ID:     group.MusicBrainzID,
				Title:  group.Title,
				Artist: firstNonEmpty(hit.ArtistName, artist),
				Year:   group.Year,
			})
		}
	}
	return results, true, nil
}

func releaseGroupCredit(raw mbReleaseGroup) string {
	var name strings.Builder
	for _, credit := range raw.ArtistCredit {
		name.WriteString(firstNonEmpty(credit.Name, credit.Artist.Name))
		name.WriteString(credit.JoinPhrase)
	}
	return strings.TrimSpace(name.String())
}

func (s *Service) PreviewScanAlbum(ctx context.Context, id string) (ScanAlbumPreview, error) {
	id = genuineMBID(id)
	if id == "" {
		return ScanAlbumPreview{}, ErrInvalidInput
	}
	var raw mbReleaseGroup
	if err := s.client.request(ctx, "/release-group/"+id, url.Values{"inc": {"artist-credits"}}, &raw, 2<<20); err != nil {
		return ScanAlbumPreview{}, err
	}
	if !strings.EqualFold(raw.ID, id) {
		return ScanAlbumPreview{}, invalidResponse("release group details")
	}
	album, err := normalizeAlbum(raw)
	if err != nil {
		return ScanAlbumPreview{}, err
	}
	tracks, err := s.scanAlbumTracks(ctx, id)
	if err != nil {
		return ScanAlbumPreview{}, err
	}
	return ScanAlbumPreview{
		ScanAlbumCandidate: ScanAlbumCandidate{ID: id, Title: album.Title, Artist: releaseGroupCredit(raw), Year: album.Year},
		Tracks:             tracks,
	}, nil
}

// Use the same track list that will be used when saving the match.
func (s *Service) scanAlbumTracks(ctx context.Context, mbid string) ([]Track, error) {
	album, err := s.store.AlbumByMusicBrainzID(ctx, mbid)
	if err == nil && album.TrackCount > 0 {
		return s.store.Tracks(ctx, album.ID)
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	return s.providerAlbumTracks(ctx, mbid)
}

// Album title alone is insufficient. This fallback requires one complete,
// unambiguous track list in a single scanned folder, including files already
// matched on the scan. Number tags and the provider's primary artist name are
// not required. A conflicting provider ID or a duplicate title fails closed.
func (s *Service) recoverAlbumByTracklist(ctx context.Context, scanID int64, group *discoverGroup, cache *discoveryCache) (map[int64]albumTrackMatch, error) {
	matches := map[int64]albumTrackMatch{}
	folders, order := discoveryFolders(group.files)
	for _, folder := range order {
		if err := ctx.Err(); err != nil {
			return matches, err
		}
		cohort, err := s.scanAlbumFolder(ctx, scanID, folder, group)
		if err != nil {
			return matches, err
		}
		if len(cohort) < 2 {
			continue
		}
		candidates, complete, err := s.SearchScanAlbums(ctx, group.album)
		if err != nil {
			return matches, err
		}
		if !complete {
			return matches, nil
		}
		var chosen string
		for _, candidate := range candidates {
			if !matchNameEqual(candidate.Title, group.album) {
				continue
			}
			tracks, err := s.scanAlbumTracks(ctx, candidate.ID)
			if err != nil {
				return matches, err
			}
			if !sameAlbumTracklist(cohort, tracks, candidate.ID) {
				// The provider has an album with this exact title; the file
				// cohort just did not prove which edition it belongs to. The
				// reviewed Correct-match flow owns the choice, so the weaker
				// local fallback must not guess a duplicate local album.
				s.rememberAmbiguousFiles(group.files)
				continue
			}
			if chosen != "" {
				s.rememberAmbiguousFiles(group.files)
				return matches, &Error{Code: "music_ambiguous_tracklist", Message: "More than one MusicBrainz album has this exact tracklist. Use Correct match to choose the edition."}
			}
			chosen = candidate.ID
		}
		if chosen == "" {
			continue
		}
		album, artistMBID, err := s.client.ReleaseGroup(ctx, chosen)
		if err != nil {
			return matches, err
		}
		if len(group.artistMBIDs) > 0 && !group.artistMBIDs[strings.ToLower(artistMBID)] {
			continue
		}
		artistID, albumID, err := s.saveDiscoveredAlbum(ctx, artistMBID, album, cache)
		if err != nil {
			return matches, err
		}
		tracks, err := s.store.Tracks(ctx, albumID)
		if err != nil {
			return matches, err
		}
		if !sameAlbumTracklist(cohort, tracks, chosen) {
			continue
		}
		for _, file := range folders[folder] {
			id, _ := uniqueTrackByTitle(tracks, file.Title)
			matches[file.ID] = albumTrackMatch{artistID, albumID, id}
		}
	}
	return matches, nil
}

func discoveryFolders(files []ScanFile) (map[string][]ScanFile, []string) {
	folders := map[string][]ScanFile{}
	var order []string
	for _, file := range files {
		folder := path.Dir(file.RelativePath)
		if folders[folder] == nil {
			order = append(order, folder)
		}
		folders[folder] = append(folders[folder], file)
	}
	return folders, order
}

type albumTrackMatch struct {
	artistID, albumID, trackID int64
}

func (s *Service) scanAlbumFolder(ctx context.Context, scanID int64, folder string, group *discoverGroup) ([]ScanFile, error) {
	query := `SELECT ` + scanFileColumns + ` FROM music_scan_files WHERE scan_id=?`
	args := []any{scanID}
	if folder != "." {
		query += ` AND relative_path>=? AND relative_path<?`
		args = append(args, folder+"/", folder+"0")
	}
	rows, err := s.store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var files []ScanFile
	for rows.Next() {
		file, err := scanScanFile(rows)
		if err != nil {
			return nil, err
		}
		if path.Dir(file.RelativePath) != folder {
			continue
		}
		if !matchNameEqual(group.album, file.Album) || !artistNamesEqual(group.artist, firstNonEmpty(file.AlbumArtist, file.Artist)) {
			return nil, nil
		}
		files = append(files, file)
	}
	return files, rows.Err()
}

func sameAlbumTracklist(files []ScanFile, tracks []Track, releaseGroupID string) bool {
	if len(files) < 2 || len(files) != len(tracks) {
		return false
	}
	// Provider tracks are not in the local catalog yet and have no local IDs.
	comparable := append([]Track(nil), tracks...)
	for i := range comparable {
		comparable[i].ID = int64(i + 1)
	}
	used := map[int64]bool{}
	for _, file := range files {
		id, unique := uniqueTrackByTitle(comparable, file.Title)
		if groupID := genuineMBID(file.MusicBrainzReleaseGroupID); groupID != "" && groupID != releaseGroupID {
			return false
		}
		if !unique || used[id] {
			return false
		}
		track := comparable[id-1]
		if trackID := genuineMBID(file.MusicBrainzTrackID); trackID != "" && trackID != track.MusicBrainzID {
			return false
		}
		if recording := genuineMBID(file.MusicBrainzRecordingID); recording != "" && recording != track.RecordingID {
			return false
		}
		used[id] = true
	}
	return true
}

// findCatalogAlbum resolves one saved album by normalized title inside one
// artist. It never creates anything and never guesses between two exact titles.
func (s *Service) findCatalogAlbum(ctx context.Context, title, artistName string) (int64, int64, error) {
	if strings.TrimSpace(artistName) == "" {
		return 0, 0, nil
	}
	seen := map[int64]bool{}
	ids := []int64{}
	names := artistNameVariants(artistName)
	if extra, err := s.aliasCanonicals(ctx, artistName); err != nil {
		return 0, 0, err
	} else {
		names = append(names, extra...)
	}
	for _, name := range names {
		rows, err := s.store.db.QueryContext(ctx, `SELECT id,name FROM music_artists WHERE lower(trim(name))=lower(?) ORDER BY id`, name)
		if err != nil {
			return 0, 0, err
		}
		for rows.Next() {
			var id int64
			var stored string
			if err := rows.Scan(&id, &stored); err != nil {
				rows.Close()
				return 0, 0, err
			}
			if !seen[id] && artistNamesEqual(stored, artistName) {
				seen[id] = true
				ids = append(ids, id)
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return 0, 0, err
		}
		rows.Close()
	}
	if len(ids) == 0 && needsFoldedArtistScan(artistName) {
		// SQLite lower() is ASCII-only and cannot bridge "&"/"and", so fall
		// back to comparing every artist with the folded matcher.
		rows, err := s.store.db.QueryContext(ctx, `SELECT id,name FROM music_artists ORDER BY id`)
		if err != nil {
			return 0, 0, err
		}
		for rows.Next() {
			var id int64
			var stored string
			if err := rows.Scan(&id, &stored); err != nil {
				rows.Close()
				return 0, 0, err
			}
			if artistNamesEqual(stored, artistName) {
				ids = append(ids, id)
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return 0, 0, err
		}
		rows.Close()
	}
	artistID, albumID, _, err := s.albumByTitleInArtists(ctx, ids, title)
	return artistID, albumID, err
}

// aliasCanonicals returns the catalog names a user alias points at.
func (s *Service) aliasCanonicals(ctx context.Context, name string) ([]string, error) {
	rows, err := s.store.db.QueryContext(ctx, `SELECT canonical FROM music_artist_aliases WHERE lower(trim(alias))=lower(trim(?)) ORDER BY id`, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var canonical string
		if err := rows.Scan(&canonical); err != nil {
			return nil, err
		}
		out = append(out, canonical)
	}
	return out, rows.Err()
}

// needsFoldedArtistScan reports names the ASCII-only SQL pre-filter can miss.
func needsFoldedArtistScan(name string) bool {
	if strings.ContainsRune(name, '&') || strings.Contains(strings.ToLower(name), " and ") {
		return true
	}
	for _, r := range name {
		if r > unicode.MaxASCII {
			return true
		}
	}
	return false
}

// artistNameVariants covers the common "The ..." article difference without a
// full catalog scan.
func artistNameVariants(name string) []string {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	out := []string{name}
	if len(name) > 4 && strings.EqualFold(name[:4], "the ") {
		if trimmed := strings.TrimSpace(name[4:]); trimmed != "" {
			out = append(out, trimmed)
		}
	} else {
		out = append(out, "The "+name)
	}
	if group, ok := reviewedArtistAlias(name); ok {
		seen := map[string]bool{}
		for _, existing := range out {
			seen[strings.ToLower(strings.TrimSpace(existing))] = true
		}
		for _, alias := range group.names {
			key := strings.ToLower(strings.TrimSpace(alias))
			if !seen[key] {
				seen[key] = true
				out = append(out, alias)
			}
		}
	}
	return out
}

func (s *Service) albumByTitleInArtists(ctx context.Context, artistIDs []int64, title string) (int64, int64, bool, error) {
	matchedArtist, matchedAlbum := int64(0), int64(0)
	for _, artistID := range artistIDs {
		albumID, ok, err := s.findAlbumIDByTitle(ctx, artistID, title)
		if err != nil {
			return 0, 0, false, err
		}
		if !ok {
			continue
		}
		if matchedAlbum != 0 && matchedAlbum != albumID {
			return 0, 0, false, &Error{Code: "music_ambiguous_album", Message: fmt.Sprintf("More than one saved album matches this file's title %q. Tag the file with the MusicBrainz release-group ID.", title)}
		}
		matchedArtist, matchedAlbum = artistID, albumID
	}
	return matchedArtist, matchedAlbum, matchedAlbum != 0, nil
}

// findAlbumIDByTitle keeps the common exact-title case to one indexed query and
// only loads the bounded album list when Unicode or punctuation folding is
// needed. Two exact matches are reported as no match, never guessed.
func (s *Service) findAlbumIDByTitle(ctx context.Context, artistID int64, title string) (int64, bool, error) {
	rows, err := s.store.db.QueryContext(ctx, `SELECT id FROM music_albums WHERE artist_id=? AND lower(trim(title))=lower(?) ORDER BY id LIMIT 2`, artistID, title)
	if err != nil {
		return 0, false, err
	}
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, false, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, false, err
	}
	rows.Close()
	if len(ids) == 1 {
		return ids[0], true, nil
	}
	if len(ids) > 1 {
		return s.rankAlbumCandidates(ctx, ids)
	}
	albums, err := s.store.Albums(ctx, artistID)
	if err != nil {
		return 0, false, err
	}
	candidates := []int64{}
	for _, album := range albums {
		if matchNameEqual(album.Title, title) {
			candidates = append(candidates, album.ID)
		}
	}
	if len(candidates) > 0 {
		return s.rankAlbumCandidates(ctx, candidates)
	}
	// Second tier: ignore trailing edition notes such as "(Deluxe)" on either
	// side.
	want := editionlessTitleKey(title)
	if want == "" {
		want = normalizeMatchName(title)
	}
	if want == "" {
		return 0, false, nil
	}
	for _, album := range albums {
		key := editionlessTitleKey(album.Title)
		if key == "" {
			key = normalizeMatchName(album.Title)
		}
		if key != want || (key == normalizeMatchName(album.Title) && key == normalizeMatchName(title)) {
			continue
		}
		candidates = append(candidates, album.ID)
	}
	if len(candidates) == 0 {
		return 0, false, nil
	}
	return s.rankAlbumCandidates(ctx, candidates)
}

// rankAlbumCandidates resolves duplicate album titles by the number of saved
// tracks. A tie stays unresolved rather than guessing.
func (s *Service) rankAlbumCandidates(ctx context.Context, ids []int64) (int64, bool, error) {
	unique := map[int64]bool{}
	clean := make([]int64, 0, len(ids))
	for _, id := range ids {
		if !unique[id] {
			unique[id] = true
			clean = append(clean, id)
		}
	}
	if len(clean) == 1 {
		return clean[0], true, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(clean)), ",")
	args := make([]any, len(clean))
	for i, id := range clean {
		args[i] = id
	}
	rows, err := s.store.db.QueryContext(ctx, `SELECT album_id, COUNT(*) FROM music_tracks WHERE album_id IN (`+placeholders+`) GROUP BY album_id`, args...)
	if err != nil {
		return 0, false, err
	}
	counts := map[int64]int{}
	for rows.Next() {
		var id int64
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			rows.Close()
			return 0, false, err
		}
		counts[id] = n
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, false, err
	}
	rows.Close()
	best, bestCount, tie := int64(0), -1, false
	for _, id := range clean {
		n := counts[id]
		switch {
		case n > bestCount:
			best, bestCount, tie = id, n, false
		case n == bestCount:
			tie = true
		}
	}
	if best == 0 || tie {
		return 0, false, nil
	}
	return best, true, nil
}
