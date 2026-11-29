package transfer

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/faaaaq/ReelScarey/internal/organization"
)

// Duplicate resolution is bounded so one very uniform library cannot return an
// unbounded review page. The overview reports when more groups remain.
const maxDuplicateGroups = 100

type DuplicateFile struct {
	ID       string     `json:"id"`
	Path     string     `json:"path"`
	FullPath string     `json:"full_path"`
	Hint     string     `json:"hint"`
	Size     int64      `json:"size_bytes"`
	Message  string     `json:"message"`
	Episodes []TVTarget `json:"episodes"`
}

type DuplicateGroup struct {
	Key         string          `json:"key"`
	MediaID     int64           `json:"media_id"`
	SeriesTitle string          `json:"series_title"`
	SeriesYear  *int            `json:"series_year"`
	Episode     TVTarget        `json:"episode"`
	Files       []DuplicateFile `json:"files"`
}

type DuplicateGroupPage struct {
	Items     []DuplicateGroup `json:"items"`
	Truncated bool             `json:"truncated"`
}

type DuplicateResolution struct {
	Key        string `json:"key"`
	KeepFileID string `json:"keep_file_id"`
	// Action is required so an older client can never turn a non-destructive
	// skip request into a permanent deletion after upgrading.
	Action   string `json:"action"`
	Reviewed bool   `json:"reviewed"`
}

const (
	DuplicateDeleteOthers = "delete_others"
	DuplicateKeepVersions = "keep_versions"
)

func duplicateEpisodeID(key string) (int64, bool) {
	raw, found := strings.CutPrefix(key, "episode:")
	if !found || raw == "" {
		return 0, false
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id < 1 {
		return 0, false
	}
	return id, true
}

func automaticDuplicateContains(keys []string, key string) bool {
	for _, saved := range keys {
		if saved == key {
			return true
		}
	}
	return false
}

// DuplicateGroups lists the automatic candidates that share one canonical
// episode. Candidates stay in review until one file is chosen explicitly;
// nothing here queues or registers media.
func (s *Service) DuplicateGroups(ctx context.Context, scanID string) (DuplicateGroupPage, error) {
	out := DuplicateGroupPage{Items: []DuplicateGroup{}}
	scan, err := s.LibraryScan(ctx, scanID)
	if err != nil {
		return out, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT c.file_id,c.payload,c.message,f.relative_path,f.size_bytes FROM library_match_candidates c JOIN library_scan_files f ON f.id=c.file_id WHERE c.scan_id=? AND c.state='review' AND f.state='review' AND c.payload<>'{}' ORDER BY f.relative_path`, scanID)
	if err != nil {
		return out, err
	}
	groups := map[string][]DuplicateFile{}
	for rows.Next() {
		var id, raw, message, relative string
		var size int64
		if err = rows.Scan(&id, &raw, &message, &relative, &size); err != nil {
			rows.Close()
			return out, err
		}
		var candidate automaticCandidate
		if json.Unmarshal([]byte(raw), &candidate) != nil || len(candidate.DuplicateKeys) == 0 {
			continue
		}
		file := DuplicateFile{
			ID:       id,
			Path:     relative,
			FullPath: filepath.Join(scan.MediaRoot, filepath.FromSlash(relative)),
			Hint:     discoveryHint(relative, scan.Kind),
			Size:     size,
			Message:  message,
			Episodes: candidate.Snapshot.EpisodeSnapshot,
		}
		if file.Episodes == nil {
			file.Episodes = []TVTarget{}
		}
		for _, key := range candidate.DuplicateKeys {
			if _, found := duplicateEpisodeID(key); !found {
				continue
			}
			groups[key] = append(groups[key], file)
		}
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return out, err
	}
	rows.Close()
	keys := make([]string, 0, len(groups))
	for key := range groups {
		// A corrected file leaves one remaining candidate. Keep that candidate
		// visible here instead of dropping it back into the generic match flow.
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		first, _ := duplicateEpisodeID(keys[i])
		second, _ := duplicateEpisodeID(keys[j])
		return first < second
	})
	if len(keys) > maxDuplicateGroups {
		keys = keys[:maxDuplicateGroups]
		out.Truncated = true
	}
	for _, key := range keys {
		group, err := s.duplicateGroup(ctx, key, groups[key])
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return out, err
		}
		out.Items = append(out.Items, group)
	}
	sort.SliceStable(out.Items, func(i, j int) bool {
		if out.Items[i].Episode.Season != out.Items[j].Episode.Season {
			return out.Items[i].Episode.Season < out.Items[j].Episode.Season
		}
		return out.Items[i].Episode.Number < out.Items[j].Episode.Number
	})
	return out, nil
}

func (s *Service) duplicateGroup(ctx context.Context, key string, files []DuplicateFile) (DuplicateGroup, error) {
	id, _ := duplicateEpisodeID(key)
	group := DuplicateGroup{Key: key, Files: files}
	err := s.db.QueryRowContext(ctx, `SELECT e.id,e.tmdb_id,s.number,e.number,e.title,m.id,m.title,m.year FROM episodes e JOIN seasons s ON s.id=e.season_id JOIN media_items m ON m.id=s.series_id WHERE e.id=?`, id).Scan(&group.Episode.EpisodeID, &group.Episode.TMDbID, &group.Episode.Season, &group.Episode.Number, &group.Episode.Title, &group.MediaID, &group.SeriesTitle, &group.SeriesYear)
	return group, err
}

// ResolveDuplicate applies one explicit owner decision. delete_others keeps
// the selected file and journals permanent deletion for every other candidate;
// keep_versions queues every candidate as an episode version. Neither action
// silently skips a file or opens the unrelated registered-file replacement UI.
func (s *Service) ResolveDuplicate(ctx context.Context, scanID string, in DuplicateResolution) (int, error) {
	defer organization.ReadMedia()()
	episodeID, ok := duplicateEpisodeID(in.Key)
	if !ok || !in.Reviewed || len(in.KeepFileID) != 32 || (in.Action != DuplicateDeleteOthers && in.Action != DuplicateKeepVersions) {
		return 0, problem("review_required", "Choose permanent deletion or keeping all versions, then confirm the duplicate review.")
	}
	if e := organization.EnsureMediaAvailable(ctx, s.db); e != nil {
		return 0, e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return 0, e
	}
	defer tx.Rollback()
	if e = organization.EnsureMediaAvailableTx(ctx, tx); e != nil {
		return 0, e
	}
	if _, e := scanLibraryScan(tx.QueryRowContext(ctx, `SELECT `+libraryScanColumns+` FROM library_scans WHERE id=?`, scanID)); e != nil {
		return 0, e
	}
	var active int
	if e = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM library_match_jobs WHERE scan_id=? AND (state IN ('pending','running','waiting') OR lease_until>=unixepoch())`, scanID).Scan(&active); e != nil {
		return 0, e
	}
	if active > 0 {
		return 0, problem("scan_busy", "Wait for automatic matching to finish before resolving duplicates.")
	}
	var raw string
	e = tx.QueryRowContext(ctx, `SELECT c.payload FROM library_match_candidates c JOIN library_scan_files f ON f.id=c.file_id WHERE c.file_id=? AND c.scan_id=? AND c.state='review' AND f.state='review' AND f.deletion_pending=0`, in.KeepFileID, scanID).Scan(&raw)
	if errors.Is(e, sql.ErrNoRows) {
		return 0, problem("scan_busy", "This duplicate review changed. Reload the scan.")
	}
	if e != nil {
		return 0, e
	}
	var keep automaticCandidate
	if e = json.Unmarshal([]byte(raw), &keep); e != nil || keep.Snapshot.Choice.FileID != in.KeepFileID {
		return 0, mappingError()
	}
	if !automaticDuplicateContains(keep.DuplicateKeys, in.Key) {
		return 0, problem("review_required", "The selected file no longer belongs to this duplicate group. Reload the scan.")
	}
	keepTargets := map[int64]bool{}
	for _, id := range keep.Snapshot.Choice.Episodes {
		keepTargets[id] = true
	}
	if !keepTargets[episodeID] {
		return 0, mappingError()
	}
	type variant struct {
		id        string
		candidate automaticCandidate
	}
	variants := []variant{}
	rows, e := tx.QueryContext(ctx, `SELECT c.file_id,c.payload FROM library_match_candidates c JOIN library_scan_files f ON f.id=c.file_id WHERE c.scan_id=? AND c.state='review' AND f.state='review' AND f.deletion_pending=0 AND c.payload<>'{}'`, scanID)
	if e != nil {
		return 0, e
	}
	for rows.Next() {
		var id, body string
		if e = rows.Scan(&id, &body); e != nil {
			rows.Close()
			return 0, e
		}
		if id == in.KeepFileID {
			continue
		}
		var candidate automaticCandidate
		if json.Unmarshal([]byte(body), &candidate) != nil || candidate.Snapshot.Choice.FileID != id || !automaticDuplicateContains(candidate.DuplicateKeys, in.Key) {
			continue
		}
		if in.Action == DuplicateDeleteOthers {
			for _, target := range candidate.Snapshot.Choice.Episodes {
				if !keepTargets[target] {
					rows.Close()
					return 0, problem("invalid_mapping", "Another file covers an episode the selected file does not. Correct its episode mapping before deleting it.")
				}
			}
		}
		variants = append(variants, variant{id: id, candidate: candidate})
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return 0, e
	}
	if in.Action == DuplicateDeleteOthers && len(variants) == 0 {
		return 0, problem("scan_busy", "There is no other file to delete. Reload this duplicate review.")
	}
	if in.Action == DuplicateDeleteOthers {
		var keepPath, episodeTitle string
		var season, number int
		if e = tx.QueryRowContext(ctx, `SELECT relative_path FROM library_scan_files WHERE id=? AND scan_id=?`, in.KeepFileID, scanID).Scan(&keepPath); e != nil {
			return 0, e
		}
		if e = tx.QueryRowContext(ctx, `SELECT s.number,e.number,e.title FROM episodes e JOIN seasons s ON s.id=e.season_id WHERE e.id=?`, episodeID).Scan(&season, &number, &episodeTitle); e != nil {
			return 0, e
		}
		message := strings.TrimSpace(fmt.Sprintf("Queued for permanent deletion after duplicate review. %s was selected for S%02dE%02d %s.", path.Base(keepPath), season, number, episodeTitle))
		for _, item := range variants {
			var relative string
			if e = tx.QueryRowContext(ctx, `SELECT relative_path FROM library_scan_files WHERE id=? AND scan_id=?`, item.id, scanID).Scan(&relative); e != nil {
				return 0, e
			}
			stage := relative + ".reelscarey-duplicate-" + ID()
			targets, marshalErr := json.Marshal(item.candidate.Snapshot.EpisodeSnapshot)
			if marshalErr != nil {
				return 0, marshalErr
			}
			res, err := tx.ExecContext(ctx, `UPDATE library_scan_files SET state='blocked',message=?,targets=?,deletion_pending=1,deletion_stage=?,deletion_keep_id=?,deletion_episode_id=?,lease_owner='',lease_until=0,updated_at=unixepoch() WHERE id=? AND scan_id=? AND state='review' AND deletion_pending=0 AND lease_until<unixepoch()`, message, string(targets), stage, in.KeepFileID, episodeID, item.id, scanID)
			if err != nil {
				return 0, err
			}
			if n, _ := res.RowsAffected(); n != 1 {
				return 0, problem("scan_busy", "This duplicate review changed. Reload the scan.")
			}
		}
		if e = s.queueExistingRegistrationTx(ctx, tx, in.KeepFileID, ExistingRegistration{MediaID: keep.Snapshot.Choice.MediaID, Episodes: keep.Snapshot.Choice.Episodes}, false); e != nil {
			return 0, e
		}
		if _, e = tx.ExecContext(ctx, `UPDATE library_match_candidates SET state='queued',message='Selected duplicate kept; waiting for file verification.' WHERE file_id=?`, in.KeepFileID); e != nil {
			return 0, e
		}
	} else {
		all := append([]variant{{id: in.KeepFileID, candidate: keep}}, variants...)
		for _, item := range all {
			registration := ExistingRegistration{MediaID: item.candidate.Snapshot.Choice.MediaID, Episodes: item.candidate.Snapshot.Choice.Episodes, AllowVersions: true}
			if e = s.queueExistingRegistrationTx(ctx, tx, item.id, registration, false); e != nil {
				return 0, e
			}
			if _, e = tx.ExecContext(ctx, `UPDATE library_match_candidates SET state='queued',message='Kept as an episode version; waiting for file verification.' WHERE file_id=?`, item.id); e != nil {
				return 0, e
			}
		}
	}
	if e = tx.Commit(); e != nil {
		return 0, e
	}
	return len(variants), nil
}
