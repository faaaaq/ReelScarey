package music

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/faaaaq/ReelScarey/internal/filecheck"
	"github.com/faaaaq/ReelScarey/internal/organization"
)

const (
	MaxScanFiles = 100000
	MaxScanDepth = 24
)

var audioExtensions = map[string]bool{
	".mp3": true, ".flac": true, ".m4a": true, ".mp4": true, ".ogg": true,
	".opus": true, ".wav": true, ".aiff": true, ".aif": true, ".wma": true,
}

var (
	errScanLimit     = errors.New("The folder contains more than 100,000 audio files. Narrow the folder.")
	errScanCancelled = errors.New("The scan was cancelled.")
)

type Scan struct {
	ID              int64    `json:"id"`
	Root            string   `json:"root"`
	Roots           []string `json:"roots"`
	State           string   `json:"state"`
	FullScan        bool     `json:"full_scan"`
	Phase           string   `json:"phase"`
	ProgressTotal   int      `json:"progress_total"`
	ProgressDone    int      `json:"progress_done"`
	CurrentPath     string   `json:"current_path"`
	Message         string   `json:"message"`
	FileCount       int      `json:"file_count"`
	MatchedCount    int      `json:"matched_count"`
	UnresolvedCount int      `json:"unresolved_count"`
	RegisteredCount int      `json:"registered_count"`
	SkippedCount    int      `json:"skipped_count"`
	Request         string   `json:"request"`
	RequestedAt     int64    `json:"requested_at"`
	WorkUntil       int64    `json:"work_until"`
	Error           string   `json:"error"`
	CreatedAt       int64    `json:"created_at"`
	UpdatedAt       int64    `json:"updated_at"`
}

type ScanFile struct {
	ID                        int64  `json:"id"`
	ScanID                    int64  `json:"scan_id"`
	RelativePath              string `json:"relative_path"`
	SizeBytes                 int64  `json:"size_bytes"`
	ModifiedAt                int64  `json:"modified_at"`
	SHA256                    string `json:"sha256"`
	Format                    string `json:"format"`
	DurationMS                int    `json:"duration_ms"`
	Bitrate                   int    `json:"bitrate"`
	SampleRate                int    `json:"sample_rate"`
	Channels                  int    `json:"channels"`
	Artist                    string `json:"tag_artist"`
	AlbumArtist               string `json:"tag_album_artist"`
	Album                     string `json:"tag_album"`
	Title                     string `json:"tag_title"`
	Track                     *int   `json:"tag_track"`
	Disc                      *int   `json:"tag_disc"`
	Year                      *int   `json:"tag_year"`
	MusicBrainzArtistID       string `json:"tag_musicbrainz_artist"`
	MusicBrainzAlbumID        string `json:"tag_musicbrainz_album"`
	MusicBrainzReleaseGroupID string `json:"tag_musicbrainz_release_group"`
	MusicBrainzTrackID        string `json:"tag_musicbrainz_track"`
	MusicBrainzRecordingID    string `json:"tag_musicbrainz_recording"`
	TagJSON                   string `json:"tag_json"`
	ArtistID                  *int64 `json:"artist_id"`
	AlbumID                   *int64 `json:"album_id"`
	TrackID                   *int64 `json:"track_id"`
	State                     string `json:"state"`
	Error                     string `json:"error"`
	Ambiguous                 bool   `json:"ambiguous"`
}

type ScanList struct {
	Items []Scan `json:"items"`
	Page  int    `json:"page"`
	Total int    `json:"total"`
	Limit int    `json:"limit"`
}

type ScanPage struct {
	Scan  Scan       `json:"scan"`
	Items []ScanFile `json:"items"`
	Page  int        `json:"page"`
	Total int        `json:"total"`
	Limit int        `json:"limit"`
}

const scanColumns = `id, root, state, full_scan, phase, progress_total, progress_done, current_path, message, file_count, matched_count, unresolved_count, registered_count, skipped_count, request, requested_at, work_until, error, created_at, updated_at`
const scanFileColumns = `id, scan_id, relative_path, size_bytes, modified_at, sha256, format, duration_ms, bitrate, sample_rate, channels, tag_artist, tag_album_artist, tag_album, tag_title, tag_track, tag_disc, tag_year, tag_musicbrainz_artist, tag_musicbrainz_album, tag_musicbrainz_release_group, tag_musicbrainz_track, tag_musicbrainz_recording, tag_json, artist_id, album_id, track_id, state, error, ambiguous`

func scanScan(row interface{ Scan(...any) error }) (Scan, error) {
	var s Scan
	err := row.Scan(&s.ID, &s.Root, &s.State, &s.FullScan, &s.Phase, &s.ProgressTotal, &s.ProgressDone, &s.CurrentPath, &s.Message,
		&s.FileCount, &s.MatchedCount, &s.UnresolvedCount, &s.RegisteredCount, &s.SkippedCount, &s.Request, &s.RequestedAt, &s.WorkUntil,
		&s.Error, &s.CreatedAt, &s.UpdatedAt)
	return s, err
}

func scanScanFile(row interface{ Scan(...any) error }) (ScanFile, error) {
	var f ScanFile
	err := row.Scan(&f.ID, &f.ScanID, &f.RelativePath, &f.SizeBytes, &f.ModifiedAt, &f.SHA256, &f.Format, &f.DurationMS, &f.Bitrate, &f.SampleRate, &f.Channels, &f.Artist, &f.AlbumArtist, &f.Album, &f.Title, &f.Track, &f.Disc, &f.Year, &f.MusicBrainzArtistID, &f.MusicBrainzAlbumID, &f.MusicBrainzReleaseGroupID, &f.MusicBrainzTrackID, &f.MusicBrainzRecordingID, &f.TagJSON, &f.ArtistID, &f.AlbumID, &f.TrackID, &f.State, &f.Error, &f.Ambiguous)
	return f, err
}

func (s *Service) StartScan(ctx context.Context, root string) (Scan, error) {
	return s.StartScanRoots(ctx, []string{root})
}

// StartScanRoots starts one reviewed scan across every configured music root.
// A failure in any root marks the whole scan failed; it never reports success
// for a partial walk.
func (s *Service) StartScanRoots(ctx context.Context, roots []string) (Scan, error) {
	return s.StartScanRootsFull(ctx, roots, false)
}

// StartScanRootsFull starts one reviewed scan. Unless full is set, files that
// were already registered (unchanged) are skipped without repeated work, and
// matched-but-unregistered files are carried into the new scan as matched so
// they stay visible and finalizable. A full scan re-probes and re-matches every
// eligible file; registered library rows are updated in place, never duplicated.
func (s *Service) StartScanRootsFull(ctx context.Context, roots []string, full bool) (Scan, error) {
	if len(roots) == 0 || len(roots) > 20 {
		return Scan{}, ErrInvalidInput
	}
	clean := make([]string, 0, len(roots))
	for _, root := range roots {
		value, err := s.cleanScanRoot(root)
		if err != nil {
			return Scan{}, err
		}
		for _, existing := range clean {
			if existing == value || strings.HasPrefix(value, existing+"/") || strings.HasPrefix(existing, value+"/") {
				return Scan{}, ErrInvalidInput
			}
		}
		clean = append(clean, value)
	}
	now := time.Now().Unix()
	result, err := s.store.db.ExecContext(ctx, `INSERT INTO music_scans(root,state,full_scan,phase,message,created_at,updated_at)
		VALUES(?,'scanning',?, 'queued','Waiting for the scan worker.',?,?)`, strings.Join(clean, ", "), full, now, now)
	if err != nil {
		return Scan{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Scan{}, err
	}
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return Scan{}, err
	}
	defer tx.Rollback()
	for position, root := range clean {
		if _, err = tx.ExecContext(ctx, `INSERT INTO music_scan_roots(scan_id,relative_path,position) VALUES(?,?,?)`, id, root, position); err != nil {
			return Scan{}, err
		}
	}
	if err = tx.Commit(); err != nil {
		return Scan{}, err
	}
	// Keep the review state of the ten most recent finished scans and drop the
	// older per-file rows, so the table cannot grow without bound.
	if _, err = s.store.db.ExecContext(ctx, `DELETE FROM music_scan_files WHERE scan_id IN (
		SELECT id FROM music_scans WHERE state IN ('completed','cancelled','failed')
		ORDER BY id DESC LIMIT -1 OFFSET 10)`); err != nil {
		return Scan{}, err
	}
	go s.runScan(context.WithoutCancel(ctx), id, clean, full)
	return s.Scan(ctx, id)
}

func (s *Service) cleanScanRoot(root string) (string, error) {
	if s.mediaDir == "" {
		return "", ErrInvalidInput
	}
	root = strings.TrimSpace(strings.ReplaceAll(root, "\\", "/"))
	for len(root) > 1 && strings.HasSuffix(root, "/") {
		root = strings.TrimSuffix(root, "/")
	}
	if root == "" || root == "." || strings.HasPrefix(root, "/") || strings.Contains(root, "..") {
		return "", ErrInvalidInput
	}
	clean := path.Clean(root)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", ErrInvalidInput
	}
	abs := filepath.Join(s.mediaDir, filepath.FromSlash(clean))
	if !contained(s.mediaDir, abs) {
		return "", ErrInvalidInput
	}
	info, err := os.Lstat(abs)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", &Error{Code: "music_scan_root", Message: "Choose an existing folder below the media root."}
	}
	resolvedMedia, err := filepath.EvalSymlinks(s.mediaDir)
	if err != nil {
		return "", &Error{Code: "music_scan_root", Message: "The configured media root is unavailable."}
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil || !contained(resolvedMedia, resolved) {
		return "", &Error{Code: "music_scan_root", Message: "The music root resolves outside the media root."}
	}
	return clean, nil
}

func (s *Service) runScan(ctx context.Context, id int64, roots []string, full bool) {
	defer func() {
		if r := recover(); r != nil {
			slog.Default().Error("music scan panicked", "scan_id", id, "panic", r)
			_, _ = s.store.db.ExecContext(context.WithoutCancel(ctx), `UPDATE music_scans SET state='failed',phase='failed',current_path='',message=?,error=?,updated_at=unixepoch() WHERE id=? AND state<>'cancelled'`,
				"The scan stopped unexpectedly. Run it again.", "The scan stopped unexpectedly. Run it again.", id)
		}
	}()
	defer organization.ReadMedia()()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	state, phase, message := "review", "ready", ""
	skipMessage := ""
	total, countErr := s.countScanEligible(ctx, roots)
	if countErr != nil {
		total = 0
		if !errors.Is(countErr, errScanLimit) {
			skipMessage = "Counting the audio files is unavailable; the progress bar is only approximate."
		}
	}
	_, _ = s.store.db.ExecContext(context.WithoutCancel(ctx), `UPDATE music_scans SET phase='scanning',progress_total=?,progress_done=0,message=?,error='',updated_at=unixepoch() WHERE id=? AND state<>'cancelled'`,
		total, firstNonEmpty(skipMessage, "Scanning audio files."), id)
	progress := &scanProgress{}
	var walkErr error
	for _, root := range roots {
		if walkErr != nil {
			break
		}
		if err := s.walkScan(ctx, id, root, progress, full); err != nil {
			walkErr = errors.Join(walkErr, fmt.Errorf("%s: %w", root, err))
			if errors.Is(err, errScanCancelled) || errors.Is(err, context.Canceled) {
				break
			}
		}
	}
	if walkErr == nil || errors.Is(walkErr, errScanLimit) {
		walkErr = errors.Join(walkErr, s.flushScanBatch(ctx, id, progress))
	}
	if walkErr != nil {
		state, phase, message = "failed", "failed", walkErr.Error()
		if errors.Is(walkErr, errScanCancelled) || errors.Is(walkErr, context.Canceled) || errors.Is(walkErr, context.DeadlineExceeded) {
			state, phase, message = "cancelled", "cancelled", ""
		}
		if errors.Is(walkErr, context.DeadlineExceeded) {
			state, phase, message = "failed", "failed", "The scan took too long. Narrow the folder and try again."
		}
	} else {
		advanced, err := s.updateScanPhase(context.WithoutCancel(ctx), id, "matching", "Matching scanned files against the saved catalog.", total, progress.done)
		if err != nil {
			state, phase, message = "failed", "failed", err.Error()
		} else if !advanced {
			// A persisted cancel must not be overwritten by continuing into
			// matching: the cancel was already acknowledged to the caller (CS-8).
			state, phase, message = "cancelled", "cancelled", ""
		} else if err := s.matchScan(ctx, id); err != nil {
			state, phase, message = "failed", "failed", err.Error()
		}
	}
	var files, matched, unresolved int
	if err := s.store.db.QueryRowContext(context.WithoutCancel(ctx), `SELECT COUNT(*), COALESCE(SUM(state='matched'),0), COALESCE(SUM(state='unresolved'),0) FROM music_scan_files WHERE scan_id=?`, id).Scan(&files, &matched, &unresolved); err != nil && state == "review" {
		state, phase, message = "failed", "failed", err.Error()
	}
	if state == "review" && files == 0 && progress.skipped == 0 {
		state, phase, message = "failed", "failed", "No audio files were found in these folders."
	}
	if state == "review" {
		message = scanSummary(files, matched, unresolved, progress.skipped)
		if skipMessage != "" {
			message += " " + skipMessage
		}
	}
	done := progress.done
	if total < done {
		total = done
	}
	// The final write refuses to overwrite a persisted cancel: a cancel that
	// was durably acknowledged must not be silently reverted by the run's
	// completion path (CS-8). A failed state write is journaled, not ignored
	// (RS-0014).
	if _, err := s.store.db.ExecContext(context.WithoutCancel(ctx), `UPDATE music_scans SET state=?,phase=?,progress_total=?,progress_done=?,current_path='',message=?,file_count=?,matched_count=?,unresolved_count=?,skipped_count=?,error=?,updated_at=unixepoch() WHERE id=? AND state<>'cancelled'`,
		state, phase, total, done, message, files, matched, unresolved, progress.skipped, scanError(state, message), id); err != nil {
		_, _ = s.store.db.ExecContext(context.WithoutCancel(ctx), `INSERT INTO activity_events(occurred_at,kind,object_id,title,state) VALUES(unixepoch(),'music',?,?,'scan state update failed')`,
			strconv.FormatInt(id, 10), fmt.Sprintf("Music scan #%d: its final state could not be saved (%v)", id, err))
	}
}

func scanSummary(files, matched, unresolved, skipped int) string {
	message := fmt.Sprintf("Scanned %d audio files: %d matched, %d unresolved.", files, matched, unresolved)
	if skipped > 0 {
		message += fmt.Sprintf(" %d already processed files were skipped without repeated work.", skipped)
	}
	return message
}

func scanError(state, message string) string {
	if state == "failed" {
		return message
	}
	return ""
}

func (s *Service) updateScanPhase(ctx context.Context, id int64, phase, message string, total, done int) (bool, error) {
	r, err := s.store.db.ExecContext(ctx, `UPDATE music_scans SET phase=?,message=?,progress_total=?,progress_done=?,updated_at=unixepoch() WHERE id=? AND state<>'cancelled'`,
		phase, message, total, done, id)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n == 1, err
}

// countScanEligible is the fast name-only pre-count for the progress bar. It
// applies the same extension, depth, symlink and file-count rules as the walk
// and never opens a file, so a slow prober cannot make the count expensive.
func (s *Service) countScanEligible(ctx context.Context, roots []string) (int, error) {
	total := 0
	for _, root := range roots {
		absRoot := filepath.Join(s.mediaDir, filepath.FromSlash(root))
		info, err := os.Lstat(absRoot)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return 0, &Error{Code: "music_scan_root", Message: "A music root is no longer an available folder. Start a new scan."}
		}
		err = filepath.WalkDir(absRoot, func(name string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return nil
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if entry.IsDir() {
				if strings.HasPrefix(entry.Name(), ".") {
					return filepath.SkipDir
				}
				rel, e := filepath.Rel(absRoot, name)
				if e == nil && rel != "." && strings.Count(rel, string(filepath.Separator)) >= MaxScanDepth {
					return filepath.SkipDir
				}
				return nil
			}
			if entry.Type()&os.ModeSymlink != 0 {
				return nil
			}
			if strings.HasPrefix(entry.Name(), ".") {
				return nil
			}
			if !audioExtensions[strings.ToLower(filepath.Ext(name))] {
				return nil
			}
			total++
			if total > MaxScanFiles {
				return errScanLimit
			}
			return nil
		})
		if err != nil {
			return 0, err
		}
	}
	return total, nil
}

// scanProgress accumulates the walk counters shared by every root. Records are
// written in bounded batches so the UI can poll an accurate progress bar.
type scanProgress struct {
	done, files, skipped int
	current              string
	batch                []audioObservation
	carries              []int64
}

type previousScanFile struct {
	ID         int64
	SizeBytes  int64
	ModifiedAt int64
	MtimeNano  int64
	TagVersion int
	State      string
	ArtistID   sql.NullInt64
	AlbumID    sql.NullInt64
	TrackID    sql.NullInt64
}

// scanPathRegistered reports whether one relative path already has a
// registered catalog row. Comparing the path in SQL keeps a large library from
// loading every registered path into memory before the walk starts.
func (s *Service) scanPathRegistered(ctx context.Context, relative string) (bool, error) {
	var registered bool
	if err := s.store.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM music_files WHERE relative_path=?)`, relative).Scan(&registered); err != nil {
		return false, err
	}
	return registered, nil
}

// previousScanFileFor loads the newest observation for one relative path. It is
// the on-demand equivalent of a whole-library preload: a rescan compares the
// file's evidence with the observation that was actually seen before, including
// matched-but-unregistered files, while at most one verification/tag document
// is held in memory. The nanosecond mtime comes from the saved verification
// snapshot so a change within the same second is still detected.
func (s *Service) previousScanFileFor(ctx context.Context, relative string) (previousScanFile, bool, error) {
	var item previousScanFile
	var verification, tagJSON string
	err := s.store.db.QueryRowContext(ctx, `SELECT f.id,f.size_bytes,f.modified_at,f.verification_json,f.tag_json,f.state,f.artist_id,f.album_id,f.track_id
		FROM music_scan_files f WHERE f.relative_path=? ORDER BY f.id DESC LIMIT 1`, relative).
		Scan(&item.ID, &item.SizeBytes, &item.ModifiedAt, &verification, &tagJSON, &item.State, &item.ArtistID, &item.AlbumID, &item.TrackID)
	if errors.Is(err, sql.ErrNoRows) {
		return previousScanFile{}, false, nil
	}
	if err != nil {
		return previousScanFile{}, false, err
	}
	var snapshot filecheck.Snapshot
	if json.Unmarshal([]byte(verification), &snapshot) == nil {
		item.MtimeNano = snapshot.Mtime
	}
	var tags AudioTags
	if json.Unmarshal([]byte(tagJSON), &tags) == nil {
		item.TagVersion = tags.Version
	}
	return item, true, nil
}

func (s *Service) walkScan(ctx context.Context, id int64, root string, progress *scanProgress, full bool) error {
	absRoot := filepath.Join(s.mediaDir, filepath.FromSlash(root))
	info, err := os.Lstat(absRoot)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return &Error{Code: "music_scan_root", Message: "A music root is no longer an available folder. Start a new scan."}
	}
	media, err := os.OpenRoot(s.mediaDir)
	if err != nil {
		return err
	}
	defer media.Close()
	err = filepath.WalkDir(absRoot, func(name string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() {
			if strings.HasPrefix(entry.Name(), ".") {
				return filepath.SkipDir
			}
			rel, e := filepath.Rel(absRoot, name)
			if e == nil && rel != "." && strings.Count(rel, string(filepath.Separator)) >= MaxScanDepth {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if strings.HasPrefix(entry.Name(), ".") {
			return nil
		}
		if !audioExtensions[strings.ToLower(filepath.Ext(name))] {
			return nil
		}
		if progress.done >= MaxScanFiles {
			return errScanLimit
		}
		if progress.done%50 == 0 {
			cancelled, e := s.scanCancelled(ctx, id)
			if e != nil {
				return e
			}
			if cancelled {
				return errScanCancelled
			}
		}
		info, e := entry.Info()
		if e != nil {
			return nil
		}
		relative, e := filepath.Rel(s.mediaDir, name)
		if e != nil || !contained(s.mediaDir, name) {
			return nil
		}
		relative = filepath.ToSlash(relative)
		progress.current = relative
		size, modified, nano := info.Size(), info.ModTime().Unix(), info.ModTime().UnixNano()
		// A full scan re-probes every eligible file and needs neither the saved
		// observation nor the registered set, so it skips both point lookups.
		isRegistered := false
		prev, found := previousScanFile{}, false
		if !full {
			if isRegistered, e = s.scanPathRegistered(ctx, relative); e != nil {
				return e
			}
			if prev, found, e = s.previousScanFileFor(ctx, relative); e != nil {
				return e
			}
		}
		if found {
			unchanged := prev.SizeBytes == size && (prev.MtimeNano == nano || (prev.MtimeNano == 0 && prev.ModifiedAt == modified))
			if unchanged {
				if isRegistered {
					progress.done++
					progress.skipped++
					if progress.done%128 == 0 {
						if err := s.flushScanBatch(ctx, id, progress); err != nil {
							return err
						}
					}
					return nil
				}
				// A matched-but-unregistered file is carried forward only when
				// its saved tag document was written by the current parser.
				if prev.State == "matched" && prev.TagVersion == audioTagVersion && prev.ArtistID.Valid && prev.AlbumID.Valid && prev.TrackID.Valid {
					progress.done++
					progress.skipped++
					progress.carries = append(progress.carries, prev.ID)
					if progress.done%128 == 0 {
						if err := s.flushScanBatch(ctx, id, progress); err != nil {
							return err
						}
					}
					return nil
				}
			}
		}
		observation, err := s.observeAudio(ctx, media, relative)
		if err != nil {
			return err
		}
		observation.relative = relative
		if observation.size == 0 {
			observation.size, observation.modified = size, modified
		}
		progress.batch = append(progress.batch, observation)
		progress.done++
		if len(progress.batch)+len(progress.carries) >= 128 {
			if err := s.flushScanBatch(ctx, id, progress); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil || errors.Is(err, errScanLimit) {
		err = errors.Join(err, s.flushScanBatch(ctx, id, progress))
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("The scan took too long. Narrow the folder and try again.")
	}
	return err
}

func (s *Service) flushScanBatch(ctx context.Context, id int64, progress *scanProgress) error {
	if len(progress.batch) == 0 && len(progress.carries) == 0 {
		return nil
	}
	if err := s.finishScanCarries(ctx, id, progress.carries); err != nil {
		return err
	}
	progress.files += len(progress.carries)
	progress.carries = progress.carries[:0]
	if err := s.saveAudioObservations(ctx, id, progress.batch); err != nil {
		return err
	}
	progress.files += len(progress.batch)
	progress.batch = progress.batch[:0]
	_, err := s.store.db.ExecContext(ctx, `UPDATE music_scans SET progress_done=?,file_count=?,skipped_count=?,current_path=?,message=?,updated_at=unixepoch() WHERE id=?`,
		progress.done, progress.files, progress.skipped, progress.current, "Scanning audio files.", id)
	return err
}

// finishScanCarries copies a previously matched observation into the new scan
// without probing or matching it again. The file stays visible and finalizable.
func (s *Service) finishScanCarries(ctx context.Context, id int64, previousIDs []int64) error {
	if len(previousIDs) == 0 {
		return nil
	}
	for _, previousID := range previousIDs {
		if _, err := s.store.db.ExecContext(ctx, `INSERT INTO music_scan_files(scan_id,relative_path,size_bytes,modified_at,sha256,format,duration_ms,bitrate,sample_rate,channels,
			tag_artist,tag_album_artist,tag_album,tag_title,tag_track,tag_disc,tag_year,
			tag_musicbrainz_artist,tag_musicbrainz_album,tag_musicbrainz_release_group,tag_musicbrainz_track,tag_musicbrainz_recording,
			tag_json,artist_id,album_id,track_id,state,error,verification_json,created_at,updated_at)
			SELECT ?,relative_path,size_bytes,modified_at,sha256,format,duration_ms,bitrate,sample_rate,channels,
			tag_artist,tag_album_artist,tag_album,tag_title,tag_track,tag_disc,tag_year,
			tag_musicbrainz_artist,tag_musicbrainz_album,tag_musicbrainz_release_group,tag_musicbrainz_track,tag_musicbrainz_recording,
			tag_json,artist_id,album_id,track_id,'matched','',verification_json,unixepoch(),unixepoch()
			FROM music_scan_files WHERE id=? AND state='matched'
			ON CONFLICT(scan_id,relative_path) DO NOTHING`, id, previousID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) matchScan(ctx context.Context, id int64) error {
	rows, err := s.store.db.QueryContext(ctx, `SELECT `+scanFileColumns+` FROM music_scan_files WHERE scan_id=? AND state='unresolved' AND error='' ORDER BY id`, id)
	if err != nil {
		return err
	}
	files := []ScanFile{}
	for rows.Next() {
		file, e := scanScanFile(rows)
		if e != nil {
			rows.Close()
			return e
		}
		files = append(files, file)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	// Match every file first, then write the results in one transaction. The
	// matcher reads the catalog, so interleaving reads with writes on the same
	// connection would risk a lock conflict.
	type matchResult struct {
		id                       int64
		artistID, albumID, track int64
		state, message           string
		ambiguous                bool
	}
	results := make([]matchResult, 0, len(files))
	for _, file := range files {
		artistID, albumID, trackID, matchErr := s.matchFile(ctx, file)
		state, message := "matched", ""
		ambiguous := false
		if matchErr != nil {
			var domainErr *Error
			if !errors.As(matchErr, &domainErr) {
				return matchErr
			}
			state, message = "unresolved", matchErr.Error()
			artistID, albumID, trackID = 0, 0, 0
			ambiguous = isAmbiguousMatchCode(domainErr.Code)
		}
		results = append(results, matchResult{file.ID, artistID, albumID, trackID, state, message, ambiguous})
	}
	if len(results) == 0 {
		return nil
	}
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, `UPDATE music_scan_files SET artist_id=?,album_id=?,track_id=?,state=?,error=?,ambiguous=?,updated_at=unixepoch() WHERE id=?`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, r := range results {
		if _, err := stmt.ExecContext(ctx, nullableID(r.artistID), nullableID(r.albumID), nullableID(r.track), r.state, r.message, r.ambiguous, r.id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// isAmbiguousMatchCode reports provider codes that mean "more than one
// candidate", which the review flow must resolve by hand.
func isAmbiguousMatchCode(code string) bool {
	switch code {
	case "music_ambiguous_artist", "music_ambiguous_album", "music_ambiguous_tracklist", "music_acoustid_ambiguous_release_group":
		return true
	}
	return false
}

func (s *Service) matchFile(ctx context.Context, file ScanFile) (int64, int64, int64, error) {
	var artistID, albumID int64
	if ValidMBID(file.MusicBrainzReleaseGroupID) {
		err := s.store.db.QueryRowContext(ctx, `SELECT artist_id,id FROM music_albums WHERE musicbrainz_id=? ORDER BY id LIMIT 1`, file.MusicBrainzReleaseGroupID).Scan(&artistID, &albumID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return 0, 0, 0, err
		}
	}
	if albumID < 1 && file.Album != "" {
		if mbid := trustedArtistMusicBrainzID(file); mbid != "" {
			var id int64
			err := s.store.db.QueryRowContext(ctx, `SELECT id FROM music_artists WHERE musicbrainz_id=?`, mbid).Scan(&id)
			if err == nil {
				if album, ok, err := s.findAlbumIDByTitle(ctx, id, file.Album); err != nil {
					return 0, 0, 0, err
				} else if ok {
					artistID, albumID = id, album
				}
			} else if !errors.Is(err, sql.ErrNoRows) {
				return 0, 0, 0, err
			}
		}
	}
	if albumID < 1 && file.Album != "" {
		var err error
		artistID, albumID, err = s.findCatalogAlbum(ctx, file.Album, firstNonEmpty(file.AlbumArtist, file.Artist))
		if err != nil {
			return 0, 0, 0, err
		}
		if albumID > 0 {
			if taggedMBID := trustedArtistMusicBrainzID(file); taggedMBID != "" {
				var savedMBID string
				if err := s.store.db.QueryRowContext(ctx, `SELECT musicbrainz_id FROM music_artists WHERE id=?`, artistID).Scan(&savedMBID); err != nil {
					return 0, 0, 0, err
				}
				if conflictingGenuineArtistMBID(savedMBID, taggedMBID) {
					return 0, 0, 0, conflictingArtistIdentityError(firstNonEmpty(file.AlbumArtist, file.Artist))
				}
			}
		}
	}
	if albumID < 1 {
		return 0, 0, 0, &Error{Code: "music_unmatched", Message: "No catalog album matches this file's tags. Add the artist first, tag the file with MusicBrainz IDs or run discovery."}
	}
	trackID, err := s.matchTrack(ctx, file, albumID)
	if err != nil {
		return 0, 0, 0, err
	}
	return artistID, albumID, trackID, nil
}

// matchTrack finds the catalog track inside an album that was already resolved
// using the same evidence order as discovery: provider track IDs, then the
// disc/track number, then an exact normalized title.
func (s *Service) matchTrack(ctx context.Context, file ScanFile, albumID int64) (int64, error) {
	if err := s.ensureAlbumTracks(ctx, albumID); err != nil {
		return 0, &Error{Code: "music_album_tracks_unavailable", Message: "The album matched but its MusicBrainz track list could not be loaded. Try again later."}
	}
	tracks, err := s.store.Tracks(ctx, albumID)
	if err != nil {
		return 0, err
	}
	return matchAlbumTrack(file, tracks)
}

func matchAlbumTrack(file ScanFile, tracks []Track) (int64, error) {
	if len(tracks) == 0 {
		return 0, &Error{Code: "music_unmatched_track", Message: "The album matched but MusicBrainz returned no tracks for it."}
	}
	if id := strings.ToLower(strings.TrimSpace(file.MusicBrainzTrackID)); id != "" {
		for _, track := range tracks {
			if strings.EqualFold(track.MusicBrainzID, id) {
				return track.ID, nil
			}
		}
	}
	if id := strings.ToLower(strings.TrimSpace(file.MusicBrainzRecordingID)); id != "" {
		for _, track := range tracks {
			if strings.EqualFold(track.RecordingID, id) {
				return track.ID, nil
			}
		}
	}
	if file.Track != nil && *file.Track > 0 {
		if file.Disc != nil && *file.Disc > 0 {
			for _, track := range tracks {
				if track.Disc == *file.Disc && track.Number == *file.Track {
					return track.ID, nil
				}
			}
		} else {
			// Missing disc tags default to the only disc; for a multi-disc
			// album use the title to choose instead of assuming disc 1.
			numbers := []Track{}
			for _, track := range tracks {
				if track.Number == *file.Track {
					numbers = append(numbers, track)
				}
			}
			if len(numbers) == 1 {
				return numbers[0].ID, nil
			}
			if len(numbers) > 1 {
				if id, unique := uniqueTrackByTitle(numbers, file.Title); unique {
					return id, nil
				}
			}
		}
	}
	if id, unique := uniqueTrackByTitle(tracks, file.Title); unique {
		return id, nil
	} else if !unique && normalizeMatchName(file.Title) != "" && countTracksByTitle(tracks, file.Title) > 1 {
		return 0, &Error{Code: "music_unmatched_track", Message: "More than one track in the album matches this file's title. Add disc and track numbers to the tags and try again."}
	}
	return 0, &Error{Code: "music_unmatched_track", Message: "The album matched but no track matches this file's MusicBrainz track ID, disc/track number or title. Correct the tags and try again."}
}

// trackNumberTitleAgrees reports whether a file's title is compatible with an
// existing catalog track's title. A blank title on either side cannot be
// checked and is accepted; otherwise the titles have to agree under the catalog
// normalization.
func trackNumberTitleAgrees(fileTitle, trackTitle string) bool {
	if normalizeMatchName(fileTitle) == "" || normalizeMatchName(trackTitle) == "" {
		return true
	}
	return trackTitleMatches(trackTitle, trackTitleKeys(fileTitle))
}

// trackMatchContradicts reports whether a file that was matched to an existing
// catalog track actually relies on the disc/number alone while the titles
// disagree. Provider IDs and an agreeing title are strong evidence and are
// never treated as a contradiction. Tag-authoritative callers use this so a new
// song such as "S.A.D" is not conflated with an existing same-numbered
// "DEPENDS" track, while provider-authoritative discovery stays lenient.
func trackMatchContradicts(file ScanFile, track Track) bool {
	if id := strings.TrimSpace(file.MusicBrainzTrackID); id != "" && strings.EqualFold(id, track.MusicBrainzID) {
		return false
	}
	if id := strings.TrimSpace(file.MusicBrainzRecordingID); id != "" && strings.EqualFold(id, track.RecordingID) {
		return false
	}
	if trackNumberTitleAgrees(file.Title, track.Title) {
		return false
	}
	if file.Track == nil || *file.Track <= 0 || track.Number != *file.Track {
		return false
	}
	if file.Disc != nil && *file.Disc > 0 && track.Disc != *file.Disc {
		return false
	}
	return true
}

func uniqueTrackByTitle(tracks []Track, title string) (int64, bool) {
	keys := trackTitleKeys(title)
	if len(keys) == 0 {
		return 0, false
	}
	found := int64(0)
	for _, track := range tracks {
		if !trackTitleMatches(track.Title, keys) {
			continue
		}
		if found != 0 && found != track.ID {
			return 0, false
		}
		found = track.ID
	}
	return found, found != 0
}

func countTracksByTitle(tracks []Track, title string) int {
	keys := trackTitleKeys(title)
	count := 0
	for _, track := range tracks {
		if trackTitleMatches(track.Title, keys) {
			count++
		}
	}
	return count
}

// trackTitleKeys returns the normalized title plus the base title without a
// trailing featured-credit parenthetical. Both are exact comparisons; a title
// with two candidate keys still has to match exactly one catalog track.
func trackTitleKeys(title string) []string {
	keys := []string{}
	add := func(value string) {
		value = normalizeMatchName(value)
		if value == "" {
			return
		}
		for _, existing := range keys {
			if existing == value {
				return
			}
		}
		keys = append(keys, value)
	}
	add(title)
	if base, ok := baseTrackTitle(title); ok {
		add(base)
	}
	return keys
}

func baseTrackTitle(title string) (string, bool) {
	trimmed := strings.TrimSpace(title)
	for _, pair := range [][2]string{{"(", ")"}, {"[", "]"}} {
		if !strings.HasSuffix(trimmed, pair[1]) {
			continue
		}
		index := strings.LastIndex(trimmed, pair[0])
		if index <= 0 {
			continue
		}
		inner := strings.ToLower(strings.TrimSpace(trimmed[index+len(pair[0]) : len(trimmed)-len(pair[1])]))
		if !strings.HasPrefix(inner, "feat") && !strings.HasPrefix(inner, "ft.") &&
			!strings.HasPrefix(inner, "ft ") && !strings.HasPrefix(inner, "featuring") {
			continue
		}
		if base := strings.TrimSpace(trimmed[:index]); base != "" {
			return base, true
		}
	}
	return "", false
}

func trackTitleMatches(trackTitle string, keys []string) bool {
	for _, trackKey := range trackTitleKeys(trackTitle) {
		compact := strings.ReplaceAll(trackKey, " ", "")
		for _, key := range keys {
			if trackKey == key || compact == strings.ReplaceAll(key, " ", "") {
				return true
			}
		}
	}
	return false
}

func (s *Service) scanWithRoots(ctx context.Context, scan Scan) (Scan, error) {
	rows, err := s.store.db.QueryContext(ctx, `SELECT relative_path FROM music_scan_roots WHERE scan_id=? ORDER BY position,relative_path`, scan.ID)
	if err != nil {
		return scan, err
	}
	defer rows.Close()
	roots := []string{}
	for rows.Next() {
		var root string
		if err = rows.Scan(&root); err != nil {
			return scan, err
		}
		roots = append(roots, root)
	}
	if err = rows.Err(); err != nil {
		return scan, err
	}
	if len(roots) == 0 && scan.Root != "" {
		roots = []string{scan.Root}
	}
	scan.Roots = roots
	return scan, nil
}

func musicRootFor(roots []string, relative string) string {
	best := ""
	for _, root := range roots {
		root = strings.TrimSuffix(root, "/")
		if root != "" && (relative == root || strings.HasPrefix(relative, root+"/")) && len(root) > len(best) {
			best = root
		}
	}
	return best
}

func (s *Service) RegisterScan(ctx context.Context, scanID int64, fileIDs []int64) (int, error) {
	defer organization.ReadMedia()()
	s.fileMu.Lock()
	defer s.fileMu.Unlock()
	if scanID < 1 || len(fileIDs) == 0 || len(fileIDs) > 500 {
		return 0, ErrInvalidInput
	}
	seen := map[int64]bool{}
	ids := []int64{}
	for _, id := range fileIDs {
		if id > 0 && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return 0, ErrInvalidInput
	}
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var root string
	if err := tx.QueryRowContext(ctx, `SELECT root FROM music_scans WHERE id=?`, scanID).Scan(&root); err != nil {
		return 0, err
	}
	scanRoots := []string{}
	rows, err := tx.QueryContext(ctx, `SELECT relative_path FROM music_scan_roots WHERE scan_id=? ORDER BY position,relative_path`, scanID)
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		var item string
		if err = rows.Scan(&item); err != nil {
			rows.Close()
			return 0, err
		}
		scanRoots = append(scanRoots, item)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return 0, err
	}
	if len(scanRoots) == 0 && root != "" {
		scanRoots = []string{root}
	}
	registered := 0
	for _, id := range ids {
		file, err := scanScanFile(tx.QueryRowContext(ctx, `SELECT `+scanFileColumns+` FROM music_scan_files WHERE id=? AND scan_id=?`, id, scanID))
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return 0, err
		}
		if file.State != "matched" || file.ArtistID == nil || file.AlbumID == nil || file.TrackID == nil {
			continue
		}
		abs := filepath.Join(s.mediaDir, filepath.FromSlash(file.RelativePath))
		if !contained(s.mediaDir, abs) {
			continue
		}
		fileRoot := musicRootFor(scanRoots, file.RelativePath)
		if fileRoot == "" {
			fileRoot = root
		}
		info, err := os.Stat(abs)
		if err != nil || info.Size() != file.SizeBytes || info.ModTime().Unix() != file.ModifiedAt {
			if _, err := tx.ExecContext(ctx, `UPDATE music_scan_files SET state='unresolved', error='The file changed after the scan. Rescan it.', updated_at=unixepoch() WHERE id=?`, id); err != nil {
				return 0, err
			}
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO music_files(artist_id,album_id,track_id,root,relative_path,size_bytes,sha256,format,bitrate,sample_rate,channels,duration_ms,tag_json,imported_at,origin,source_name)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,unixepoch(),'existing',?)
			ON CONFLICT(relative_path) DO UPDATE SET artist_id=excluded.artist_id,album_id=excluded.album_id,track_id=excluded.track_id,root=excluded.root,size_bytes=excluded.size_bytes,sha256=excluded.sha256,format=excluded.format,bitrate=excluded.bitrate,sample_rate=excluded.sample_rate,channels=excluded.channels,duration_ms=excluded.duration_ms,tag_json=excluded.tag_json,imported_at=excluded.imported_at`,
			*file.ArtistID, *file.AlbumID, *file.TrackID, fileRoot, file.RelativePath, file.SizeBytes, file.SHA256, file.Format, file.Bitrate, file.SampleRate, file.Channels, file.DurationMS, file.TagJSON, filepath.Base(file.RelativePath)); err != nil {
			return 0, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE music_scan_files SET state='registered', updated_at=unixepoch() WHERE id=?`, id); err != nil {
			return 0, err
		}
		registered++
	}
	if _, err := tx.ExecContext(ctx, `UPDATE music_artists SET status='available', updated_at=unixepoch() WHERE id IN (SELECT DISTINCT artist_id FROM music_files)`); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE music_albums SET status='available', updated_at=unixepoch() WHERE id IN (SELECT DISTINCT album_id FROM music_files)`); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE music_scans SET registered_count=registered_count+?, updated_at=unixepoch() WHERE id=?`, registered, scanID); err != nil {
		return 0, err
	}
	return registered, tx.Commit()
}

func (s *Service) ListScans(ctx context.Context, page int) (ScanList, error) {
	if page < 1 || page > 100000 {
		return ScanList{}, ErrInvalidInput
	}
	const limit = 20
	out := ScanList{Items: []Scan{}, Page: page, Limit: limit}
	if err := s.store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM music_scans`).Scan(&out.Total); err != nil {
		return ScanList{}, err
	}
	rows, err := s.store.db.QueryContext(ctx, `SELECT `+scanColumns+` FROM music_scans ORDER BY id DESC LIMIT ? OFFSET ?`, limit, (page-1)*limit)
	if err != nil {
		return ScanList{}, err
	}
	scans := []Scan{}
	for rows.Next() {
		scan, err := scanScan(rows)
		if err != nil {
			rows.Close()
			return ScanList{}, err
		}
		scans = append(scans, scan)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return ScanList{}, err
	}
	for _, scan := range scans {
		scan, err = s.scanWithRoots(ctx, scan)
		if err != nil {
			return ScanList{}, err
		}
		out.Items = append(out.Items, scan)
	}
	return out, nil
}

func (s *Service) Scan(ctx context.Context, id int64) (Scan, error) {
	scan, err := scanScan(s.store.db.QueryRowContext(ctx, `SELECT `+scanColumns+` FROM music_scans WHERE id=?`, id))
	if err != nil {
		return scan, err
	}
	return s.scanWithRoots(ctx, scan)
}

func (s *Service) ScanPage(ctx context.Context, id int64, page int) (ScanPage, error) {
	return s.ScanPageFiltered(ctx, id, page, "")
}

// ScanPageFiltered lists one page of a scan's files, optionally restricted to
// one review state. The import page uses "unresolved" so a large registered
// library does not bury the files that still need attention.
func (s *Service) ScanPageFiltered(ctx context.Context, id int64, page int, state string) (ScanPage, error) {
	if page < 1 || page > 100000 {
		return ScanPage{}, ErrInvalidInput
	}
	state = strings.TrimSpace(state)
	if state != "" && state != "all" && state != "matched" && state != "unresolved" && state != "registered" && state != "skipped" {
		return ScanPage{}, ErrInvalidInput
	}
	scan, err := s.Scan(ctx, id)
	if err != nil {
		return ScanPage{}, err
	}
	const limit = 100
	where := "scan_id=?"
	args := []any{id}
	if state != "" && state != "all" {
		where += " AND state=?"
		args = append(args, state)
	}
	out := ScanPage{Scan: scan, Items: []ScanFile{}, Page: page, Limit: limit}
	if err := s.store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM music_scan_files WHERE `+where, args...).Scan(&out.Total); err != nil {
		return ScanPage{}, err
	}
	rows, err := s.store.db.QueryContext(ctx, `SELECT `+scanFileColumns+` FROM music_scan_files WHERE `+where+` ORDER BY relative_path LIMIT ? OFFSET ?`,
		append(args, limit, (page-1)*limit)...)
	if err != nil {
		return ScanPage{}, err
	}
	defer rows.Close()
	for rows.Next() {
		file, err := scanScanFile(rows)
		if err != nil {
			return ScanPage{}, err
		}
		out.Items = append(out.Items, file)
	}
	return out, rows.Err()
}

func (s *Service) CancelScan(ctx context.Context, id int64) error {
	result, err := s.store.db.ExecContext(ctx, `UPDATE music_scans SET state='cancelled', phase='cancelled', request='', work_owner='', work_until=0, current_path='', message='', updated_at=unixepoch() WHERE id=? AND state IN ('scanning','review')`, id)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		// A no-op update means either an unknown scan or one that just
		// finished before the cancel landed. Reporting ErrNoRows would map
		// to a misleading "not in your catalog"; tell the user the truth.
		var state string
		if lookupErr := s.store.db.QueryRowContext(ctx, `SELECT state FROM music_scans WHERE id=?`, id).Scan(&state); lookupErr != nil {
			return sql.ErrNoRows
		}
		return &Error{Code: "music_scan_state", Message: fmt.Sprintf("The scan already finished (%s); there is nothing left to cancel.", state)}
	}
	return nil
}

func (s *Service) SkipScanFile(ctx context.Context, scanID, fileID int64) error {
	result, err := s.store.db.ExecContext(ctx, `UPDATE music_scan_files SET state='skipped', updated_at=unixepoch() WHERE id=? AND scan_id=? AND state IN ('matched','unresolved')`, fileID, scanID)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Service) scanCancelled(ctx context.Context, id int64) (bool, error) {
	var state string
	if err := s.store.db.QueryRowContext(ctx, `SELECT state FROM music_scans WHERE id=?`, id).Scan(&state); err != nil {
		return false, err
	}
	return state == "cancelled", nil
}

type audioObservation struct {
	relative, sha, stamp, tagJSON, message string
	size, modified                         int64
	tags                                   AudioTags
}

func (s *Service) observeAudio(ctx context.Context, media *os.Root, name string) (audioObservation, error) {
	out := audioObservation{tagJSON: "{}"}
	file, err := filecheck.Open(media, name)
	if err != nil {
		out.message = "The audio file could not be opened safely."
		return out, nil
	}
	defer file.Close()
	before, err := filecheck.Capture(ctx, file)
	if err != nil {
		out.message = "The audio file changed while scanning."
		return out, nil
	}
	out.size, out.modified = before.Size, before.Mtime/int64(time.Second)
	data, err := json.Marshal(before)
	if err != nil {
		return out, err
	}
	var previous, previousSHA, previousTags string
	err = s.store.db.QueryRowContext(ctx, `SELECT verification_json,sha256,tag_json FROM music_scan_files
		WHERE relative_path=? AND verification_json<>'' AND sha256<>'' ORDER BY id DESC LIMIT 1`, name).
		Scan(&previous, &previousSHA, &previousTags)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return out, err
	}
	out.stamp = string(data)
	unchanged := previous == out.stamp && len(previousSHA) == 64
	if unchanged && json.Unmarshal([]byte(previousTags), &out.tags) == nil && out.tags.Version == audioTagVersion {
		out.sha, out.tagJSON = previousSHA, previousTags
		return out, nil
	}
	out.tags, err = s.prober.ProbeAudio(ctx, filepath.Join(s.mediaDir, filepath.FromSlash(name)))
	if err != nil {
		out.tags = AudioTags{}
		out.message = err.Error()
		return out, nil
	}
	out.tags.Version = audioTagVersion
	if unchanged {
		// The saved observation still describes the same bytes; only the tag
		// parser changed, so the digest does not need to be read again.
		out.sha = previousSHA
	} else if out.sha, err = filecheck.Digest(ctx, file); err != nil {
		return out, err
	}
	after, err := filecheck.Capture(ctx, file)
	visible, statErr := media.Lstat(name)
	opened, openErr := file.Stat()
	if err != nil || statErr != nil || openErr != nil || !os.SameFile(visible, opened) || !filecheck.SameContent(after, before) {
		return audioObservation{tagJSON: "{}", message: "The audio file changed while scanning."}, nil
	}
	tags, err := json.Marshal(out.tags)
	out.tagJSON = string(tags)
	return out, err
}

func (s *Service) saveAudioObservations(ctx context.Context, id int64, batch []audioObservation) error {
	if len(batch) == 0 {
		return nil
	}
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO music_scan_files(scan_id,relative_path,size_bytes,modified_at,sha256,format,duration_ms,bitrate,sample_rate,channels,tag_artist,tag_album_artist,tag_album,tag_title,tag_track,tag_disc,tag_year,tag_musicbrainz_artist,tag_musicbrainz_album,tag_musicbrainz_release_group,tag_musicbrainz_track,tag_musicbrainz_recording,tag_json,state,error,verification_json,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,'unresolved',?,?,unixepoch(),unixepoch())
		ON CONFLICT(scan_id,relative_path) DO NOTHING`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, f := range batch {
		t := f.tags
		if _, err := stmt.ExecContext(ctx, id, f.relative, f.size, f.modified, f.sha, t.Format, t.DurationMS, t.Bitrate, t.SampleRate, t.Channels,
			t.Artist, t.AlbumArtist, t.Album, t.Title, t.Track, t.Disc, t.Year, t.MusicBrainzArtistID, t.MusicBrainzAlbumID,
			t.MusicBrainzReleaseGroupID, t.MusicBrainzTrackID, t.MusicBrainzRecordingID, f.tagJSON, f.message, f.stamp); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func nullableID(value int64) any {
	if value < 1 {
		return nil
	}
	return value
}

func contained(base, target string) bool {
	rel, err := filepath.Rel(base, target)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
