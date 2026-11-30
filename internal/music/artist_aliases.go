package music

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// ArtistAliasMerge records one consolidated reviewed alias group. MergedIDs
// are the removed duplicate rows; SurvivorID remains stable for existing links.
type ArtistAliasMerge struct {
	SurvivorID  int64    `json:"survivor_id"`
	MergedIDs   []int64  `json:"merged_ids"`
	MergedNames []string `json:"merged_names"`
	Name        string   `json:"name"`
}

// ArtistAliasSkip explains why a reviewed alias group was left unchanged.
type ArtistAliasSkip struct {
	ArtistIDs []int64 `json:"artist_ids"`
	Name      string  `json:"name"`
	Reason    string  `json:"reason"`
}

// ArtistAliasReport summarizes startup consolidation without hiding skipped
// duplicates. Reorganized counts registered files moved into the surviving
// artist's folder; ReorganizeFailures names the files left in place.
type ArtistAliasReport struct {
	Merged             []ArtistAliasMerge `json:"merged"`
	Skipped            []ArtistAliasSkip  `json:"skipped"`
	Reorganized        int                `json:"reorganized"`
	ReorganizeFailures []string           `json:"reorganize_failures"`
}

// ConsolidateArtistAliases combines duplicate artist rows and then moves their
// registered files into the surviving artist's folder. Production calls this
// before workers resume, so active-work checks are defensive rather than a
// replacement for startup serialization.
func (s *Service) ConsolidateArtistAliases(ctx context.Context) (ArtistAliasReport, error) {
	report, err := s.store.consolidateArtistAliases(ctx)
	if err != nil {
		return report, err
	}
	for _, merged := range report.Merged {
		moved, failures := s.reorganizeMergedArtistFiles(ctx, merged)
		report.Reorganized += moved
		report.ReorganizeFailures = append(report.ReorganizeFailures, failures...)
	}
	return report, nil
}

type artistAliasRow struct {
	Artist
	createdAt int64
}

type artistAlbumRow struct {
	id        int64
	artistID  int64
	mbid      string
	title     string
	primary   string
	secondary string
	year      sql.NullInt64
	release   string
	cover     string
	monitored int
	status    string
	createdAt int64
}

func (s *Store) consolidateArtistAliases(ctx context.Context) (ArtistAliasReport, error) {
	var report ArtistAliasReport
	rows, err := s.db.QueryContext(ctx, `SELECT id,musicbrainz_id,name,sort_name,disambiguation,country,artist_type,overview,image_url,monitored,status,created_at,name_overridden FROM music_artists ORDER BY id`)
	if err != nil {
		return report, err
	}
	groups := map[string][]artistAliasRow{}
	for rows.Next() {
		var row artistAliasRow
		var monitored int
		var overridden int
		if err := rows.Scan(&row.ID, &row.MusicBrainzID, &row.Name, &row.SortName, &row.Disambiguation,
			&row.Country, &row.Type, &row.Overview, &row.ImageURL, &monitored, &row.Status, &row.createdAt, &overridden); err != nil {
			rows.Close()
			return report, err
		}
		row.Monitored = monitored != 0
		row.NameOverridden = overridden != 0
		// Identical names are the same artist unless a guard in
		// mergeArtistAliasGroup proves otherwise. normalizeArtistName folds
		// case, punctuation and the reviewed alias groups, and is the same key
		// the scanner uses to resolve a tagged name to a saved artist, so this
		// merges exactly what the catalog already treats as one identity.
		key := normalizeArtistName(row.Name)
		if key == "" || key == "various artists" {
			continue
		}
		groups[key] = append(groups[key], row)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return report, err
	}
	if err := rows.Close(); err != nil {
		return report, err
	}
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		artists := groups[key]
		if len(artists) < 2 {
			continue
		}
		merged, skip, err := s.mergeArtistAliasGroup(ctx, artists)
		if err != nil {
			return report, err
		}
		if skip != "" {
			ids := make([]int64, 0, len(artists))
			for _, artist := range artists {
				ids = append(ids, artist.ID)
			}
			report.Skipped = append(report.Skipped, ArtistAliasSkip{ArtistIDs: ids, Name: artists[0].Name, Reason: skip})
			continue
		}
		report.Merged = append(report.Merged, merged)
	}
	return report, nil
}

func (s *Store) mergeArtistAliasGroup(ctx context.Context, artists []artistAliasRow) (ArtistAliasMerge, string, error) {
	// One explicitly owner-renamed row takes precedence over the default
	// lowest-ID survivor. Multiple competing owner choices stay untouched.
	overridden := -1
	for i, artist := range artists {
		if !artist.NameOverridden {
			continue
		}
		if overridden >= 0 {
			return ArtistAliasMerge{}, "multiple owner-renamed rows require manual review", nil
		}
		overridden = i
	}
	if overridden > 0 {
		artists[0], artists[overridden] = artists[overridden], artists[0]
	}
	ids := make([]int64, 0, len(artists))
	genuineMBIDs := map[string]bool{}
	for _, artist := range artists {
		ids = append(ids, artist.ID)
		if strings.TrimSpace(artist.MusicBrainzID) != "" && !IsLocalMusicID(artist.MusicBrainzID) {
			genuineMBIDs[strings.ToLower(strings.TrimSpace(artist.MusicBrainzID))] = true
		}
	}
	if len(genuineMBIDs) > 1 {
		return ArtistAliasMerge{}, "multiple different MusicBrainz artist identities require manual review", nil
	}

	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ArtistAliasMerge{}, "", err
	}
	defer tx.Rollback()
	placeholders := artistAliasPlaceholders(len(ids))
	args := artistAliasArgs(ids)

	// A scan in 'scanning' is actively inserting rows and could re-create the
	// merged-away artist mid-transaction, so it blocks the merge. A scan in
	// 'review' only holds rows for the owner to accept, and those rows are
	// re-pointed to the survivor below in this same transaction, so it does
	// not. Blocking on 'review' left an abandoned review scan stopping every
	// duplicate merge indefinitely.
	var active int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM music_scan_files f JOIN music_scans s ON s.id=f.scan_id
		WHERE s.state='scanning' AND f.artist_id IN (`+placeholders+`)`, args...).Scan(&active); err != nil {
		return ArtistAliasMerge{}, "", err
	}
	if active > 0 {
		return ArtistAliasMerge{}, "a running scan references these artists", nil
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM music_edit_jobs j JOIN music_edit_files e ON e.job_id=j.id
		JOIN music_files f ON f.id=e.music_file_id WHERE j.state='running' AND f.artist_id IN (`+placeholders+`)`, args...).Scan(&active); err != nil {
		return ArtistAliasMerge{}, "", err
	}
	if active > 0 {
		return ArtistAliasMerge{}, "a running tag-edit job references these artists", nil
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM music_upgrade_jobs j WHERE j.state IN ('queued','running') AND
		((j.scope='artist' AND j.scope_id IN (`+placeholders+`)) OR EXISTS(SELECT 1 FROM music_upgrade_items i
		WHERE i.job_id=j.id AND i.artist_id IN (`+placeholders+`)))`, append(append([]any{}, args...), args...)...).Scan(&active); err != nil {
		return ArtistAliasMerge{}, "", err
	}
	if active > 0 {
		return ArtistAliasMerge{}, "a queued or running source-upgrade job references these artists", nil
	}

	// Albums that the two rows hold under the same title or MusicBrainz
	// identity are the same release, so they are merged before the artist rows
	// are combined. Leaving them apart would put two identical albums under one
	// artist, which is why this used to skip the whole group.
	if skip, err := mergeArtistAlbums(ctx, tx, ids); err != nil {
		return ArtistAliasMerge{}, "", err
	} else if skip != "" {
		return ArtistAliasMerge{}, skip, nil
	}

	survivor := artists[0]
	originalMBID := survivor.MusicBrainzID
	adoptedMBID := originalMBID
	if IsLocalMusicID(adoptedMBID) {
		for _, artist := range artists[1:] {
			if !IsLocalMusicID(artist.MusicBrainzID) {
				adoptedMBID = artist.MusicBrainzID
				break
			}
		}
	}
	for _, loser := range artists[1:] {
		survivor.Monitored = survivor.Monitored || loser.Monitored
		if loser.createdAt < survivor.createdAt {
			survivor.createdAt = loser.createdAt
		}
		mergeArtistAliasMetadata(&survivor, loser)
		if _, err := tx.ExecContext(ctx, `UPDATE music_albums SET artist_id=?,updated_at=unixepoch() WHERE artist_id=?`, survivor.ID, loser.ID); err != nil {
			return ArtistAliasMerge{}, "", err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE music_files SET artist_id=? WHERE artist_id=?`, survivor.ID, loser.ID); err != nil {
			return ArtistAliasMerge{}, "", err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE music_scan_files SET artist_id=? WHERE artist_id=?`, survivor.ID, loser.ID); err != nil {
			return ArtistAliasMerge{}, "", err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE music_upgrade_items SET artist_id=? WHERE artist_id=?`, survivor.ID, loser.ID); err != nil {
			return ArtistAliasMerge{}, "", err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE music_upgrade_jobs SET scope_id=?,updated_at=unixepoch() WHERE scope='artist' AND scope_id=?`, survivor.ID, loser.ID); err != nil {
			return ArtistAliasMerge{}, "", err
		}
		if err := mergeArtistPlaybackMarks(ctx, tx, survivor.ID, loser.ID); err != nil {
			return ArtistAliasMerge{}, "", err
		}
	}

	// Keep the survivor's display and sort names unchanged. Apart from
	// respecting owner choice, this avoids enqueueing automatic tag rewrites
	// through the music_artist_metadata_refreshed trigger.
	if _, err := tx.ExecContext(ctx, `UPDATE music_artists SET name=?,sort_name=?,disambiguation=?,country=?,artist_type=?,overview=?,image_url=?,monitored=?,
		status=CASE WHEN EXISTS(SELECT 1 FROM music_files WHERE artist_id=?) THEN 'available' ELSE 'missing' END,created_at=?,updated_at=unixepoch() WHERE id=?`,
		survivor.Name, survivor.SortName, survivor.Disambiguation, survivor.Country, survivor.Type, survivor.Overview,
		survivor.ImageURL, boolInt(survivor.Monitored), survivor.ID, survivor.createdAt, survivor.ID); err != nil {
		return ArtistAliasMerge{}, "", err
	}
	for _, loser := range artists[1:] {
		if _, err := tx.ExecContext(ctx, `DELETE FROM music_artists WHERE id=?`, loser.ID); err != nil {
			return ArtistAliasMerge{}, "", err
		}
	}
	if adoptedMBID != originalMBID {
		if _, err := tx.ExecContext(ctx, `UPDATE music_artists SET musicbrainz_id=?,updated_at=unixepoch() WHERE id=?`, adoptedMBID, survivor.ID); err != nil {
			return ArtistAliasMerge{}, "", err
		}
	}
	check, err := tx.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		return ArtistAliasMerge{}, "", err
	}
	if check.Next() {
		check.Close()
		return ArtistAliasMerge{}, "", errors.New("music artist alias consolidation failed its foreign-key check")
	}
	if err := check.Err(); err != nil {
		check.Close()
		return ArtistAliasMerge{}, "", err
	}
	if err := check.Close(); err != nil {
		return ArtistAliasMerge{}, "", err
	}
	if err := tx.Commit(); err != nil {
		return ArtistAliasMerge{}, "", err
	}
	merged := ArtistAliasMerge{SurvivorID: survivor.ID, MergedIDs: ids[1:], Name: survivor.Name}
	for _, loser := range artists[1:] {
		merged.MergedNames = append(merged.MergedNames, loser.Name)
	}
	return merged, "", nil
}

// reorganizeMergedArtistFiles moves registered files that still sit under a
// folder other than the surviving artist's into that folder. Only the standard
// root/artist/album/file layout is touched, and only when the destination is
// free. Anything else is reported and left in place rather than rewritten.
//
// The folder is compared against the survivor's own name rather than against
// the merged-away names: two rows can carry the identical name and still hold
// files under different folders, because the folder came from the album's
// artist credit at import time. Comparing names alone left those files behind.
func (s *Service) reorganizeMergedArtistFiles(ctx context.Context, merged ArtistAliasMerge) (int, []string) {
	if s.mediaDir == "" {
		return 0, nil
	}
	want := safeName(merged.Name)
	if want == "" || want == "Unknown" {
		return 0, nil
	}
	rows, err := s.store.db.QueryContext(ctx, `SELECT id,relative_path FROM music_files WHERE artist_id=? ORDER BY id`, merged.SurvivorID)
	if err != nil {
		return 0, []string{err.Error()}
	}
	type pending struct {
		id   int64
		from string
		to   string
	}
	var moves []pending
	for rows.Next() {
		var id int64
		var relative string
		if err := rows.Scan(&id, &relative); err != nil {
			rows.Close()
			return 0, []string{err.Error()}
		}
		segments := strings.Split(filepath.ToSlash(relative), "/")
		if len(segments) < 4 || segments[1] == want {
			continue
		}
		next := append([]string{segments[0], want}, segments[2:]...)
		moves = append(moves, pending{id: id, from: filepath.ToSlash(relative), to: path.Join(next...)})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, []string{err.Error()}
	}
	if err := rows.Close(); err != nil {
		return 0, []string{err.Error()}
	}
	root, err := os.OpenRoot(s.mediaDir)
	if err != nil {
		return 0, []string{err.Error()}
	}
	defer root.Close()
	moved := 0
	var failures []string
	for _, move := range moves {
		if err := ctx.Err(); err != nil {
			failures = append(failures, err.Error())
			break
		}
		source, err := root.Stat(filepath.FromSlash(move.from))
		if err != nil {
			failures = append(failures, move.from+": "+err.Error())
			continue
		}
		if destination, err := root.Stat(filepath.FromSlash(move.to)); err == nil {
			// A case- or dot-insensitive filesystem resolves both segments to
			// the same file, so there is nothing to move and only the row is
			// stale.
			if os.SameFile(source, destination) {
				if _, err := s.store.db.ExecContext(ctx, `UPDATE music_files SET relative_path=? WHERE id=?`, move.to, move.id); err != nil {
					failures = append(failures, move.from+": "+err.Error())
					continue
				}
				moved++
				continue
			}
			failures = append(failures, move.from+": destination already exists")
			continue
		}
		if err := root.MkdirAll(filepath.FromSlash(path.Dir(move.to)), 0o755); err != nil {
			failures = append(failures, move.from+": "+err.Error())
			continue
		}
		if err := root.Rename(filepath.FromSlash(move.from), filepath.FromSlash(move.to)); err != nil {
			failures = append(failures, move.from+": "+err.Error())
			continue
		}
		if _, err := s.store.db.ExecContext(ctx, `UPDATE music_files SET relative_path=? WHERE id=?`, move.to, move.id); err != nil {
			// Put the file back so the row and the disk never disagree.
			if back := root.Rename(filepath.FromSlash(move.to), filepath.FromSlash(move.from)); back != nil {
				failures = append(failures, move.to+": "+err.Error()+"; rollback failed: "+back.Error())
			} else {
				failures = append(failures, move.from+": "+err.Error())
			}
			continue
		}
		moved++
	}
	return moved, failures
}

// mergeArtistAlbums combines album rows that the merging artists hold under the
// same title or MusicBrainz identity. A shared track position means the two
// releases disagree about their own contents, so the group is skipped for
// manual review instead of silently dropping a track.
func mergeArtistAlbums(ctx context.Context, tx *sql.Tx, ids []int64) (string, error) {
	placeholders := artistAliasPlaceholders(len(ids))
	args := artistAliasArgs(ids)
	rows, err := tx.QueryContext(ctx, `SELECT id,artist_id,musicbrainz_id,title,primary_type,secondary_types,year,release_date,cover_url,monitored,status,created_at
		FROM music_albums WHERE artist_id IN (`+placeholders+`) ORDER BY id`, args...)
	if err != nil {
		return "", err
	}
	var albums []artistAlbumRow
	for rows.Next() {
		var row artistAlbumRow
		if err := rows.Scan(&row.id, &row.artistID, &row.mbid, &row.title, &row.primary, &row.secondary,
			&row.year, &row.release, &row.cover, &row.monitored, &row.status, &row.createdAt); err != nil {
			rows.Close()
			return "", err
		}
		albums = append(albums, row)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return "", err
	}
	if err := rows.Close(); err != nil {
		return "", err
	}
	if len(albums) < 2 {
		return "", nil
	}
	parent := make([]int, len(albums))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	union := func(a, b int) {
		if ra, rb := find(a), find(b); ra != rb {
			parent[rb] = ra
		}
	}
	byTitle := map[string]int{}
	byMBID := map[string]int{}
	for i, album := range albums {
		if key := compactMatchName(album.title); key != "" {
			if previous, ok := byTitle[key]; ok {
				union(previous, i)
			} else {
				byTitle[key] = i
			}
		}
		if mbid := strings.ToLower(strings.TrimSpace(album.mbid)); mbid != "" {
			if previous, ok := byMBID[mbid]; ok {
				union(previous, i)
			} else {
				byMBID[mbid] = i
			}
		}
	}
	groups := map[int][]int{}
	for i := range albums {
		root := find(i)
		groups[root] = append(groups[root], i)
	}
	roots := make([]int, 0, len(groups))
	for root := range groups {
		roots = append(roots, root)
	}
	sort.Ints(roots)
	for _, root := range roots {
		members := groups[root]
		if len(members) < 2 {
			continue
		}
		survivor := albums[members[0]]
		for _, index := range members[1:] {
			if albums[index].id < survivor.id {
				survivor = albums[index]
			}
		}
		merged := survivor
		for _, index := range members {
			loser := albums[index]
			if loser.id == survivor.id {
				continue
			}
			if skip, err := mergeAlbumTracks(ctx, tx, survivor.id, loser.id); err != nil {
				return "", err
			} else if skip != "" {
				return skip, nil
			}
			for _, statement := range []string{
				`UPDATE music_files SET album_id=? WHERE album_id=?`,
				`UPDATE music_scan_files SET album_id=? WHERE album_id=?`,
				`UPDATE music_upgrade_items SET album_id=? WHERE album_id=?`,
				`UPDATE music_release_candidates SET album_id=? WHERE album_id=?`,
				`UPDATE music_import_jobs SET album_id=? WHERE album_id=?`,
				`UPDATE music_downloads SET album_id=? WHERE album_id=?`,
				`UPDATE music_acquisition_tracks SET target_album_id=? WHERE target_album_id=?`,
			} {
				if _, err := tx.ExecContext(ctx, statement, survivor.id, loser.id); err != nil {
					return "", err
				}
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM music_albums WHERE id=?`, loser.id); err != nil {
				return "", err
			}
			if merged.primary == "" {
				merged.primary = loser.primary
			}
			if merged.secondary == "" {
				merged.secondary = loser.secondary
			}
			if !merged.year.Valid {
				merged.year = loser.year
			}
			if merged.release == "" {
				merged.release = loser.release
			}
			if merged.cover == "" {
				merged.cover = loser.cover
			}
			if loser.monitored != 0 {
				merged.monitored = 1
			}
			if loser.status == "available" {
				merged.status = "available"
			}
			if loser.createdAt < merged.createdAt {
				merged.createdAt = loser.createdAt
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE music_albums SET primary_type=?,secondary_types=?,year=?,release_date=?,cover_url=?,monitored=?,status=?,created_at=?,updated_at=unixepoch() WHERE id=?`,
			merged.primary, merged.secondary, merged.year, merged.release, merged.cover, merged.monitored, merged.status, merged.createdAt, survivor.id); err != nil {
			return "", err
		}
	}
	return "", nil
}

// mergeAlbumTracks moves the loser album's tracks onto the survivor. A track
// that lands on a position the survivor already holds is the same track when
// the folded titles agree, so its files follow it to the survivor's row and the
// duplicate row is dropped; a different title means the two releases disagree
// about their own contents, so the group is skipped for manual review.
func mergeAlbumTracks(ctx context.Context, tx *sql.Tx, survivorID, loserID int64) (string, error) {
	existing := map[string]int64{}
	rows, err := tx.QueryContext(ctx, `SELECT id,disc,number,title FROM music_tracks WHERE album_id=?`, survivorID)
	if err != nil {
		return "", err
	}
	for rows.Next() {
		var id int64
		var disc, number int
		var title string
		if err := rows.Scan(&id, &disc, &number, &title); err != nil {
			rows.Close()
			return "", err
		}
		existing[fmt.Sprintf("%d:%d", disc, number)] = id
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return "", err
	}
	if err := rows.Close(); err != nil {
		return "", err
	}
	type loserTrack struct {
		id     int64
		disc   int
		number int
		title  string
	}
	var tracks []loserTrack
	rows, err = tx.QueryContext(ctx, `SELECT id,disc,number,title FROM music_tracks WHERE album_id=? ORDER BY id`, loserID)
	if err != nil {
		return "", err
	}
	for rows.Next() {
		var track loserTrack
		if err := rows.Scan(&track.id, &track.disc, &track.number, &track.title); err != nil {
			rows.Close()
			return "", err
		}
		tracks = append(tracks, track)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return "", err
	}
	if err := rows.Close(); err != nil {
		return "", err
	}
	for _, track := range tracks {
		key := fmt.Sprintf("%d:%d", track.disc, track.number)
		survivorTrack, taken := existing[key]
		if !taken {
			if _, err := tx.ExecContext(ctx, `UPDATE music_tracks SET album_id=? WHERE id=?`, survivorID, track.id); err != nil {
				return "", err
			}
			existing[key] = track.id
			continue
		}
		var survivorTitle string
		if err := tx.QueryRowContext(ctx, `SELECT title FROM music_tracks WHERE id=?`, survivorTrack).Scan(&survivorTitle); err != nil {
			return "", err
		}
		if compactMatchName(survivorTitle) != compactMatchName(track.title) {
			return fmt.Sprintf("album tracks disagree at disc %d track %d (%q and %q)", track.disc, track.number, survivorTitle, track.title), nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE music_files SET track_id=? WHERE track_id=?`, survivorTrack, track.id); err != nil {
			return "", err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM music_tracks WHERE id=?`, track.id); err != nil {
			return "", err
		}
	}
	return "", nil
}

func mergeArtistAliasMetadata(survivor *artistAliasRow, loser artistAliasRow) {
	if survivor.Disambiguation == "" {
		survivor.Disambiguation = loser.Disambiguation
	}
	if survivor.Country == "" {
		survivor.Country = loser.Country
	}
	if survivor.Type == "" {
		survivor.Type = loser.Type
	}
	if survivor.Overview == "" {
		survivor.Overview = loser.Overview
	}
	if survivor.ImageURL == "" {
		survivor.ImageURL = loser.ImageURL
	}
}

func mergeArtistPlaybackMarks(ctx context.Context, tx *sql.Tx, survivorID, loserID int64) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO music_playback_marks(user_id,kind,object_id,starred_at,rating,updated_at)
		SELECT user_id,'artist',?,starred_at,rating,updated_at FROM music_playback_marks WHERE kind='artist' AND object_id=?
		ON CONFLICT(user_id,kind,object_id) DO UPDATE SET
		starred_at=CASE WHEN excluded.starred_at>0 AND (music_playback_marks.starred_at=0 OR excluded.starred_at<music_playback_marks.starred_at)
			THEN excluded.starred_at ELSE music_playback_marks.starred_at END,
		rating=MAX(music_playback_marks.rating,excluded.rating),updated_at=MAX(music_playback_marks.updated_at,excluded.updated_at)`, survivorID, loserID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM music_playback_marks WHERE kind='artist' AND object_id=?`, loserID)
	return err
}

func artistAliasPlaceholders(count int) string {
	return strings.TrimSuffix(strings.Repeat("?,", count), ",")
}

func artistAliasArgs(ids []int64) []any {
	args := make([]any, 0, len(ids))
	for _, id := range ids {
		args = append(args, id)
	}
	return args
}
