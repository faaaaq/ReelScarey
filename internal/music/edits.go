package music

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/faaaaq/ReelScarey/internal/organization"
)

var ErrPlanChanged = errors.New("The catalog changed after this review. Preview the files again.")

type EditTags struct {
	LibraryEdit               *libraryTagEdit `json:"library_edit,omitempty"`
	Artist                    string          `json:"artist"`
	AlbumArtist               string          `json:"album_artist"`
	Album                     string          `json:"album"`
	Title                     string          `json:"title"`
	Track                     int             `json:"track"`
	TrackTotal                int             `json:"track_total"`
	Disc                      int             `json:"disc"`
	DiscTotal                 int             `json:"disc_total"`
	Year                      int             `json:"year"`
	MusicBrainzArtistID       string          `json:"musicbrainz_artist_id"`
	MusicBrainzAlbumID        string          `json:"musicbrainz_album_id"`
	MusicBrainzReleaseGroupID string          `json:"musicbrainz_release_group_id"`
	MusicBrainzTrackID        string          `json:"musicbrainz_track_id"`
	MusicBrainzRecordingID    string          `json:"musicbrainz_recording_id"`
}

type EditFile struct {
	MusicFileID     int64    `json:"music_file_id"`
	SourcePath      string   `json:"source_path"`
	DestinationPath string   `json:"destination_path"`
	Action          string   `json:"action"`
	Tags            EditTags `json:"tags"`
	PreviousTagJSON string   `json:"-"`
}

type EditPlan struct {
	Files    []EditFile `json:"files"`
	PlanHash string     `json:"plan_hash"`
}

// EditOverrides lets a caller correct catalog values that the catalog itself
// reports wrongly, such as a tag year of 6666. Any non-zero field replaces the
// value derived from the catalog before the retag/move plan is built, so the
// corrected values are written back to both the file tags and the catalog rows.
type EditOverrides struct {
	Year   int
	Album  string
	Artist string
}

func (o EditOverrides) empty() bool {
	return o.Year <= 0 && strings.TrimSpace(o.Album) == "" && strings.TrimSpace(o.Artist) == ""
}

func (o EditOverrides) fields() string {
	fields := []string{}
	if o.Year > 0 {
		fields = append(fields, "year")
	}
	if strings.TrimSpace(o.Album) != "" {
		fields = append(fields, "album")
	}
	if strings.TrimSpace(o.Artist) != "" {
		fields = append(fields, "artist")
	}
	return strings.Join(fields, ",")
}

func hasOverrideField(mask, field string) bool {
	for _, saved := range strings.Split(mask, ",") {
		if saved == field {
			return true
		}
	}
	return false
}

type EditJob struct {
	ID        int64         `json:"id"`
	State     string        `json:"state"`
	FileCount int           `json:"file_count"`
	Error     string        `json:"error"`
	CreatedAt int64         `json:"created_at"`
	UpdatedAt int64         `json:"updated_at"`
	Files     []EditJobFile `json:"files,omitempty"`
}

type EditJobFile struct {
	MusicFileID     int64  `json:"music_file_id"`
	SourcePath      string `json:"source_path"`
	DestinationPath string `json:"destination_path"`
	Action          string `json:"action"`
	State           string `json:"state"`
	Error           string `json:"error"`
}

type EditJobList struct {
	Items []EditJob `json:"items"`
	Page  int       `json:"page"`
	Total int       `json:"total"`
	Limit int       `json:"limit"`
}

// AlbumFileIDs returns the registered file IDs for every track on an album, in
// disc/track order. It lets a metadata correction target a whole album without
// the caller first enumerating files.
func (s *Service) AlbumFileIDs(ctx context.Context, albumID int64) ([]int64, error) {
	if albumID <= 0 {
		return nil, ErrInvalidInput
	}
	rows, err := s.store.db.QueryContext(ctx, `SELECT f.id FROM music_files f
		JOIN music_tracks t ON t.id=f.track_id
		WHERE t.album_id=? ORDER BY t.disc, t.number, f.id`, albumID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Service) PreviewEdits(ctx context.Context, fileIDs []int64) (EditPlan, error) {
	return s.PreviewEditsWith(ctx, fileIDs, EditOverrides{})
}

// PreviewEditsWith builds the edit plan with optional catalog corrections
// applied, so a caller can preview a year/album/artist fix before applying it.
func (s *Service) PreviewEditsWith(ctx context.Context, fileIDs []int64, overrides EditOverrides) (EditPlan, error) {
	files, err := s.loadEditFilesWith(ctx, fileIDs, overrides)
	if err != nil {
		return EditPlan{}, err
	}
	return EditPlan{Files: files, PlanHash: editPlanHash(files)}, nil
}

func (s *Service) loadEditFiles(ctx context.Context, fileIDs []int64) ([]EditFile, error) {
	return s.loadEditFilesWith(ctx, fileIDs, EditOverrides{})
}

func (s *Service) loadEditFilesWith(ctx context.Context, fileIDs []int64, overrides EditOverrides) ([]EditFile, error) {
	if len(fileIDs) == 0 || len(fileIDs) > 500 {
		return nil, ErrInvalidInput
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
		return nil, ErrInvalidInput
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := s.store.db.QueryContext(ctx, `SELECT f.id, f.root, f.relative_path, f.tag_json,
		`+trackDisplayArtist+`, ar.musicbrainz_id, `+trackDisplayAlbum+`, `+trackDisplayYear+`, a.musicbrainz_id,
		`+trackDisplayTitle+`, `+trackDisplayDisc+`, `+trackDisplayNumber+`, t.musicbrainz_id, t.recording_id,
		COALESCE(json_extract(t.editor_fields,'$.album_artist'),`+albumDisplayArtist+`),
		(SELECT COUNT(*) FROM music_tracks x WHERE x.album_id=f.album_id),
		(SELECT COALESCE(MAX(x.disc),1) FROM music_tracks x WHERE x.album_id=f.album_id)
		FROM music_files f
		JOIN music_artists ar ON ar.id=f.artist_id
		JOIN music_albums a ON a.id=f.album_id
		LEFT JOIN music_tracks t ON t.id=f.track_id
		WHERE f.id IN (`+placeholders+`)
		ORDER BY f.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	files := []EditFile{}
	for rows.Next() {
		var id int64
		var root, relative, tagJSON, artistName, artistMBID, albumTitle, albumMBID, albumArtist string
		var trackTitle, trackMBID, recordingID sql.NullString
		var year, disc, number, trackTotal, discTotal sql.NullInt64
		if err := rows.Scan(&id, &root, &relative, &tagJSON, &artistName, &artistMBID, &albumTitle, &year, &albumMBID, &trackTitle, &disc, &number, &trackMBID, &recordingID, &albumArtist, &trackTotal, &discTotal); err != nil {
			return nil, err
		}
		if !trackTitle.Valid || !number.Valid || number.Int64 < 1 {
			return nil, &Error{Code: "music_no_track", Message: "A selected file has no matched catalog track. Rescan and match it first."}
		}
		discN := int(disc.Int64)
		if discN < 1 {
			discN = 1
		}
		root = strings.Trim(strings.ReplaceAll(root, "\\", "/"), "/")
		if root == "" {
			if slash := strings.IndexByte(relative, '/'); slash > 0 {
				root = relative[:slash]
			} else {
				root = "Music"
			}
		}
		ext := filepath.Ext(relative)
		prefix := fmt.Sprintf("%02d", number.Int64)
		if discTotal.Int64 > 1 {
			prefix = fmt.Sprintf("%d-%02d", discN, number.Int64)
		}
		tags := EditTags{
			Artist:      artistName,
			AlbumArtist: albumArtist,
			Album:       albumTitle,
			Title:       trackTitle.String,
			Track:       int(number.Int64),
			TrackTotal:  int(trackTotal.Int64),
			Disc:        discN,
			DiscTotal:   int(discTotal.Int64),
			Year:        int(year.Int64),
			// Local tag identities are catalog keys, not MusicBrainz IDs.
			// Only genuine values may be written back to a file's tags.
			MusicBrainzArtistID:       genuineMBID(artistMBID),
			MusicBrainzReleaseGroupID: genuineMBID(albumMBID),
			MusicBrainzTrackID:        genuineMBID(trackMBID.String),
			MusicBrainzRecordingID:    genuineMBID(recordingID.String),
		}
		if overrides.Year > 0 {
			tags.Year = overrides.Year
		}
		if v := strings.TrimSpace(overrides.Album); v != "" {
			tags.Album = v
		}
		if v := strings.TrimSpace(overrides.Artist); v != "" {
			tags.Artist = v
			tags.AlbumArtist = v
		}
		// Recompute the destination from the (possibly corrected) tags so a
		// renamed album or artist also moves the file to the matching folder.
		destination := path.Join(root, safeName(tags.Artist), safeName(tags.Album), prefix+" "+safeName(tags.Title)+ext)
		retag := needsRetag(tagJSON, tags)
		move := destination != relative
		action := ""
		switch {
		case move && retag:
			action = "move_retag"
		case move:
			action = "move"
		case retag:
			action = "retag"
		default:
			continue
		}
		files = append(files, EditFile{
			MusicFileID:     id,
			SourcePath:      relative,
			DestinationPath: destination,
			Action:          action,
			Tags:            tags,
			PreviousTagJSON: tagJSON,
		})
	}
	return files, rows.Err()
}

func needsRetag(currentJSON string, target EditTags) bool {
	var current AudioTags
	if json.Unmarshal([]byte(currentJSON), &current) != nil {
		return true
	}
	if !equalFold(current.Artist, target.Artist) || !equalFold(current.AlbumArtist, target.AlbumArtist) ||
		!equalFold(current.Album, target.Album) || current.Title != target.Title {
		return true
	}
	if current.Track == nil || *current.Track != target.Track || current.Disc == nil || *current.Disc != target.Disc {
		return true
	}
	if target.Year > 0 && (current.Year == nil || *current.Year != target.Year) {
		return true
	}
	// Older saved observations have no total fields. Do not turn that lack of
	// evidence into a needless rewrite; current FFprobe observations and any
	// actual conflicting total are still checked, and every write is verified.
	if target.TrackTotal > 0 && (current.TrackTotal != nil && *current.TrackTotal != target.TrackTotal || current.Version >= audioTagVersion && current.TrackTotal == nil) {
		return true
	}
	if target.DiscTotal > 0 && (current.DiscTotal != nil && *current.DiscTotal != target.DiscTotal || current.Version >= audioTagVersion && current.DiscTotal == nil) {
		return true
	}
	for _, pair := range [][2]string{
		{current.MusicBrainzArtistID, target.MusicBrainzArtistID},
		{current.MusicBrainzReleaseGroupID, target.MusicBrainzReleaseGroupID},
		{current.MusicBrainzTrackID, target.MusicBrainzTrackID},
		{current.MusicBrainzRecordingID, target.MusicBrainzRecordingID},
	} {
		// Local pseudo-identifiers are not file tags (see writeTags), so their
		// absence is not evidence of a needed rewrite either.
		if ValidMBID(pair[1]) && !equalFold(pair[0], pair[1]) {
			return true
		}
	}
	return false
}

func editPlanHash(files []EditFile) string {
	data, _ := json.Marshal(files)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func safeName(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "Unknown"
	}
	value = strings.NewReplacer("/", "-", "\\", "-", ":", "-", "*", "", "?", "", "\"", "", "<", "", ">", "", "|", "-").Replace(value)
	value = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, value)
	value = strings.Trim(value, ". ")
	if value == "" {
		return "Unknown"
	}
	runes := []rune(value)
	if len(runes) > 120 {
		value = string(runes[:120])
	}
	return value
}

func (s *Service) ApplyEdits(ctx context.Context, fileIDs []int64, planHash string, reviewed bool) (EditJob, error) {
	return s.ApplyEditsWith(ctx, fileIDs, planHash, reviewed, EditOverrides{})
}

// ApplyEditsWith applies a reviewed plan that may carry catalog corrections.
func (s *Service) ApplyEditsWith(ctx context.Context, fileIDs []int64, planHash string, reviewed bool, overrides EditOverrides) (EditJob, error) {
	if !reviewed {
		return EditJob{}, ErrInvalidInput
	}
	plan, err := s.PreviewEditsWith(ctx, fileIDs, overrides)
	if err != nil {
		return EditJob{}, err
	}
	if plan.PlanHash != planHash {
		return EditJob{}, ErrPlanChanged
	}
	if len(plan.Files) == 0 {
		return EditJob{}, &Error{Code: "music_nothing_to_do", Message: "These files are already organized and tagged."}
	}
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return EditJob{}, err
	}
	defer tx.Rollback()
	jobID, err := persistEditJob(ctx, tx, plan.Files, false, overrides.fields())
	if err != nil {
		return EditJob{}, err
	}
	if err := tx.Commit(); err != nil {
		return EditJob{}, err
	}
	// Detach the durable job from the request that happened to start it. The
	// job owns its own 30-minute budget in runEditJob; net/http cancels the
	// request context as soon as the 202 response is written.
	go s.runEditJob(context.WithoutCancel(ctx), jobID)
	return s.EditJob(ctx, jobID)
}

func persistEditJob(ctx context.Context, tx *sql.Tx, files []EditFile, automatic bool, overrideMask ...string) (int64, error) {
	now := time.Now().Unix()
	mask := ""
	if len(overrideMask) > 0 {
		mask = overrideMask[0]
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO music_edit_jobs(state,file_count,created_at,updated_at,automatic_title,override_fields) VALUES('running',?,?,?,?,?)`, len(files), now, now, automatic, mask)
	if err != nil {
		return 0, err
	}
	jobID, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	for _, file := range files {
		tagsJSON, _ := json.Marshal(file.Tags)
		if _, err := tx.ExecContext(ctx, `INSERT INTO music_edit_files(job_id,music_file_id,source_path,destination_path,action,tags_json,previous_tag_json,state,created_at,updated_at) VALUES(?,?,?,?,?,?,?,'pending',?,?)`,
			jobID, file.MusicFileID, file.SourcePath, file.DestinationPath, file.Action, string(tagsJSON), file.PreviousTagJSON, now, now); err != nil {
			return 0, err
		}
	}
	return jobID, nil
}

// editLeaseOwner returns a random lease identity for one edit-job claimant.
func editLeaseOwner() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("edit-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

// editJobTestHook is a test-only barrier invoked before each file's publish
// window, after the job has claimed its lease and outside the shared file
// lock. Production leaves it nil. The mutex keeps a failure path that abandons
// a running job race-free with the test cleanup that resets it.
var (
	editJobTestHookMu sync.Mutex
	editJobTestHook   func(jobID int64)
)

func editJobHook() func(jobID int64) {
	editJobTestHookMu.Lock()
	defer editJobTestHookMu.Unlock()
	return editJobTestHook
}

func setEditJobTestHook(hook func(jobID int64)) {
	editJobTestHookMu.Lock()
	defer editJobTestHookMu.Unlock()
	editJobTestHook = hook
}

func (s *Service) runEditJob(ctx context.Context, jobID int64) {
	// Lock order: editJobMu -> fileMu. No caller may hold fileMu when starting
	// an edit job; the workflow worker's automatic title update calls this
	// synchronously without either lock. Keep edit jobs serialized with each
	// other for the whole run, while the shared file lock is only taken for the
	// claim and each file's publish window so a long edit never blocks scans or
	// imports for its full duration.
	s.editJobMu.Lock()
	defer s.editJobMu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	// Claim a 60s lease on the job row so a stale claimant can never finish a
	// job a new worker has taken over, and a cancelled job is detectably free.
	owner := editLeaseOwner()
	now := time.Now().Unix()
	var claimed sql.Result
	var err error
	func() {
		s.fileMu.Lock()
		defer s.fileMu.Unlock()
		claimed, err = s.store.db.ExecContext(ctx, `UPDATE music_edit_jobs SET lease_owner=?,lease_until=? WHERE id=? AND state='running' AND lease_until<?`, owner, now+60, jobID, now)
	}()
	if err != nil {
		return
	}
	if n, _ := claimed.RowsAffected(); n != 1 {
		return
	}
	// Clear the lease when this run ends. This defer is registered before the
	// panic handler so the handler's fenced failure write runs first (defers run
	// LIFO); a reclaimed job is therefore never cleared by a stale owner.
	defer func() {
		clearCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		_, _ = s.store.db.ExecContext(clearCtx, `UPDATE music_edit_jobs SET lease_owner='',lease_until=0 WHERE id=? AND lease_owner=?`, jobID, owner)
	}()
	// Only the current leaseholder may turn a panic into a failed job. The
	// write is fenced by the lease and running state, so a recovery that has
	// already taken the row keeps its own state and error.
	defer func() {
		if r := recover(); r != nil {
			slog.Default().Error("music edit job panicked", "job_id", jobID, "panic", r)
			recoverCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
			defer cancel()
			_, _ = s.store.db.ExecContext(recoverCtx, `UPDATE music_edit_jobs SET state='failed',error=?,updated_at=unixepoch() WHERE id=? AND lease_owner=? AND state='running'`,
				"The edit stopped unexpectedly. Review the source, output and retained files, then apply the plan again.", jobID, owner)
		}
	}()
	var overrideMask string
	if err := s.store.db.QueryRowContext(ctx, `SELECT override_fields FROM music_edit_jobs WHERE id=?`, jobID).Scan(&overrideMask); err != nil {
		s.finishEditJob(ctx, jobID, "failed", err.Error())
		return
	}
	type item struct {
		id, musicFileID int64
		source, dest    string
		action, tags    string
	}
	items := []item{}
	rows, err := s.store.db.QueryContext(ctx, `SELECT id,music_file_id,source_path,destination_path,action,tags_json FROM music_edit_files WHERE job_id=? AND state='pending' ORDER BY id`, jobID)
	if err == nil {
		for rows.Next() {
			var it item
			if rows.Scan(&it.id, &it.musicFileID, &it.source, &it.dest, &it.action, &it.tags) == nil {
				items = append(items, it)
			}
		}
		rows.Close()
	}
	if err != nil {
		s.finishEditJob(ctx, jobID, "failed", err.Error())
		return
	}
	renewLease := func() bool {
		// Bound the renewal so a hung database cannot block the worker forever.
		// Cancellation is deliberately not inherited: the lease is what lets a
		// cancelled job still record its terminal state.
		renewCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cancel()
		result, e := s.store.db.ExecContext(renewCtx, `UPDATE music_edit_jobs SET lease_until=? WHERE id=? AND lease_owner=?`, time.Now().Unix()+60, jobID, owner)
		if e != nil {
			return false
		}
		n, _ := result.RowsAffected()
		return n == 1
	}
	failedFiles := 0
	for _, it := range items {
		if ctx.Err() != nil {
			// A cancelled job is fenced through its still-owned lease so the
			// terminal write lands and the files stay retryable.
			s.finishEditJob(context.Background(), jobID, "failed", "The edit was cancelled. Review the source, output and retained files, then apply the plan again.")
			return
		}
		// The job is between files here: it holds no shared file lock, so a
		// scan or import may proceed. Tests use the hook as a deterministic
		// barrier at exactly this point.
		if hook := editJobHook(); hook != nil {
			hook(jobID)
		}
		// Hold the shared media read lock and the file lock only around each
		// file's work, not the whole job, so a long edit never blocks scans or
		// imports for its full duration. A panic still releases both locks.
		var applyErr error
		func() {
			release := organization.ReadMedia()
			defer release()
			s.fileMu.Lock()
			defer s.fileMu.Unlock()
			applyErr = s.applyEdit(ctx, jobID, it.id, it.musicFileID, it.source, it.dest, it.action, it.tags)
		}()
		err := applyErr
		if err != nil {
			_, _ = s.store.db.ExecContext(context.WithoutCancel(ctx), `UPDATE music_edit_files SET state='failed',error=?,updated_at=unixepoch() WHERE id=?`, err.Error(), it.id)
			if overrideMask != libraryEditJobMask {
				s.finishEditJob(context.Background(), jobID, "failed", err.Error())
				return
			}
			failedFiles++
		} else {
			_, _ = s.store.db.ExecContext(context.WithoutCancel(ctx), `UPDATE music_edit_files SET state='completed',updated_at=unixepoch() WHERE id=?`, it.id)
		}
		if !renewLease() {
			s.finishEditJob(context.Background(), jobID, "failed", "The edit lease was lost. Review the files, then apply the plan again.")
			return
		}
	}
	if failedFiles != 0 {
		s.finishEditJob(ctx, jobID, "failed", fmt.Sprintf("%d of %d file changes failed. See individual files for details.", failedFiles, len(items)))
		return
	}
	// A completed edit whose original copy could not be removed leaves a
	// duplicate on disk. Keep the job completed so rollback stays available, but
	// surface the leftover file in the durable job error instead of only on the
	// file row.
	var leftovers int
	if err := s.store.db.QueryRowContext(context.WithoutCancel(ctx), `SELECT COUNT(*) FROM music_edit_files WHERE job_id=? AND state='completed' AND error<>''`, jobID).Scan(&leftovers); err != nil {
		// Fail loud: a leftover-count query error must never silently finalize
		// the job as a clean completion. Report it as a leftover condition so
		// the duplicate check stays honest.
		s.finishEditJob(ctx, jobID, "completed", "The leftover-file check could not be completed: "+err.Error()+" Duplicates may remain on disk; review the file list before rolling back.")
		return
	}
	if leftovers > 0 {
		s.finishEditJob(ctx, jobID, "completed", fmt.Sprintf("%d original file(s) could not be removed; duplicates remain on disk. Review the file list before rolling back.", leftovers))
		return
	}
	s.finishEditJob(ctx, jobID, "completed", "")
}

func (s *Service) finishEditJob(ctx context.Context, jobID int64, state, message string) {
	_, _ = s.store.db.ExecContext(context.WithoutCancel(ctx), `UPDATE music_edit_jobs SET state=?,error=?,updated_at=unixepoch() WHERE id=?`, state, message, jobID)
}

func (s *Service) applyEdit(ctx context.Context, jobID, editID, musicFileID int64, sourceRel, destRel, action, tagsJSON string) error {
	var tags EditTags
	if json.Unmarshal([]byte(tagsJSON), &tags) != nil {
		return ErrInvalidInput
	}
	sourceRel = filepath.ToSlash(sourceRel)
	destRel = filepath.ToSlash(destRel)
	source := filepath.Join(s.mediaDir, filepath.FromSlash(sourceRel))
	dest := filepath.Join(s.mediaDir, filepath.FromSlash(destRel))
	if !contained(s.mediaDir, source) || !contained(s.mediaDir, dest) {
		return ErrInvalidInput
	}
	media, err := os.OpenRoot(s.mediaDir)
	if err != nil {
		return err
	}
	defer media.Close()
	originalSHA, _, err := musicDigest(ctx, media, sourceRel)
	if err != nil {
		return &Error{Code: "music_source_missing", Message: "The source file is no longer present. Nothing was changed."}
	}
	if tags.LibraryEdit != nil && tags.LibraryEdit.ExpectedSHA != "" && !equalFold(originalSHA, tags.LibraryEdit.ExpectedSHA) {
		return &Error{Code: "music_source_changed", Message: "The audio file changed since it was registered. Verify the current file before applying this edit."}
	}
	var originalRoot string
	if err := s.store.db.QueryRowContext(ctx, `SELECT root FROM music_files WHERE id=? AND relative_path=?`, musicFileID, sourceRel).Scan(&originalRoot); err != nil {
		return err
	}
	var automatic bool
	var overrideMask string
	if err := s.store.db.QueryRowContext(ctx, `SELECT automatic_title,override_fields FROM music_edit_jobs WHERE id=?`, jobID).Scan(&automatic, &overrideMask); err != nil {
		return err
	}
	if automatic {
		var digest, title string
		var allowed bool
		if err := s.store.db.QueryRowContext(ctx, `SELECT f.sha256,`+trackDisplayTitle+`,`+automaticMusicTagsAllowed+`
			FROM music_files f JOIN music_tracks t ON t.id=f.track_id
			JOIN music_albums a ON a.id=f.album_id JOIN music_artists ar ON ar.id=f.artist_id
			WHERE f.id=? AND f.relative_path=?`, musicFileID, sourceRel).Scan(&digest, &title, &allowed); err != nil {
			return err
		}
		if !allowed {
			return &Error{Code: "music_source_changed", Message: "A manual metadata edit superseded this automatic tag update. The original was retained."}
		}
		if digest != "" && digest != originalSHA || title != tags.Title {
			return ErrPlanChanged
		}
	}
	// A conflicting destination is resolved after staging (see placeMusicStage):
	// identical content is deduplicated, differing content is set aside under a
	// versioned sibling name instead of failing the whole edit.
	if err := media.MkdirAll(path.Dir(destRel), 0o755); err != nil {
		return err
	}
	ext := filepath.Ext(source)
	stage := filepath.Join(filepath.Dir(dest), fmt.Sprintf(".reelscarey-stage-%d-%d%s", jobID, editID, ext))
	stageRel, err := filepath.Rel(s.mediaDir, stage)
	if err != nil {
		return err
	}
	stageRel = filepath.ToSlash(stageRel)
	retag := action == "retag" || action == "move_retag"
	backup := ""
	backupRelative := ""
	var verified AudioTags
	if retag {
		backupRelative = sourceRel + ".reelscarey-backup"
		if automatic || tags.LibraryEdit != nil {
			backupRelative += fmt.Sprintf("-%d", editID)
		}
		backup = filepath.Join(s.mediaDir, filepath.FromSlash(backupRelative))
		if _, err := os.Stat(backup); err == nil {
			return &Error{Code: "music_backup_exists", Message: "A previous retained copy exists. Review it before retagging this file again."}
		}
		if err := copyFileExclusive(ctx, source, backup); err != nil {
			return err
		}
		stageFile, err := media.OpenFile(stageRel, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		if err := stageFile.Close(); err != nil {
			return err
		}
		write := writeTags
		verify := verifyEditTags
		if tags.LibraryEdit != nil {
			write = writeLibraryTags
			verify = verifyLibraryTags
		}
		if err := write(ctx, source, stage, tags, ext); err != nil {
			os.Remove(stage)
			os.Remove(backup)
			return err
		}
		actual, err := s.prober.ProbeAudio(ctx, stage)
		if err != nil {
			os.Remove(backup)
			os.Remove(stage)
			return err
		}
		if err := verify(actual, tags); err != nil {
			os.Remove(backup)
			os.Remove(stage)
			return err
		}
		verified = actual
	} else if err := linkOrCopy(ctx, source, stage); err != nil {
		return err
	}
	editedSHA, editedSize, err := musicDigest(ctx, media, stageRel)
	if err != nil {
		return err
	}
	if retag {
		if err := expectMusicDigest(ctx, media, backupRelative, originalSHA); err != nil {
			return err
		}
	}
	if err := expectMusicDigest(ctx, media, sourceRel, originalSHA); err != nil {
		return err
	}
	if _, err := s.store.db.ExecContext(ctx, `UPDATE music_edit_files SET stage_path=?,backup_path=?,original_sha=?,edited_sha=?,original_root=? WHERE id=?`,
		stage, backup, originalSHA, editedSHA, originalRoot, editID); err != nil {
		return err
	}
	replaced := ""
	deduped := false
	aside := ""
	if dest == source {
		replaced = sourceRel + ".reelscarey-replaced"
		if err := media.Link(sourceRel, replaced); err != nil {
			return &Error{Code: "music_replace_in_progress", Message: "The original could not be retained without overwriting. Review the retained files before retrying."}
		}
		if !sameMusicFile(media, sourceRel, replaced) {
			return ErrPlanChanged
		}
		if err := media.Remove(sourceRel); err != nil {
			return err
		}
		if err := media.Link(stageRel, destRel); err != nil {
			// Restore only into a vacant name and keep the retained original
			// even if another process occupied the path.
			_ = media.Link(replaced, sourceRel)
			return err
		}
		os.Remove(stage)
	} else if tags.LibraryEdit != nil {
		// Publish at a vacant name. A user renaming a file has not approved
		// renaming or deduplicating another item that appeared at that path.
		if err := media.Link(stageRel, destRel); err != nil {
			_ = media.Remove(stageRel)
			if backupRelative != "" {
				_ = media.Remove(backupRelative)
			}
			return &Error{Code: "music_filename_occupied", Message: "The destination could not be created without overwriting. The original was retained."}
		}
		_ = media.Remove(stageRel)
	} else {
		deduped, aside, err = placeMusicStage(ctx, media, destRel, stageRel, editedSHA)
		if aside != "" {
			// The previous occupant of the destination was renamed aside to
			// preserve its content. Record the retained sibling in stage_path:
			// the staged file is removed below and rollback never reads
			// stage_path, so the column is the least invasive durable journal
			// of the set-aside rename without a schema change.
			_, _ = s.store.db.ExecContext(context.WithoutCancel(ctx), `UPDATE music_edit_files SET stage_path=? WHERE id=?`, filepath.Join(s.mediaDir, filepath.FromSlash(aside)), editID)
		}
		if err != nil {
			os.Remove(stage)
			if backup != "" {
				os.Remove(backup)
			}
			return err
		}
		// A deduplicated destination (identical content) needs no placement:
		// keep the existing file, drop the staged duplicate, and let the shared
		// source removal below deduplicate the original. The catalog
		// reconciliation below handles a registered duplicate row.
		os.Remove(stage)
	}
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	root := destRel
	if slash := strings.IndexByte(root, '/'); slash > 0 {
		root = root[:slash]
	} else {
		root = ""
	}
	if deduped {
		// The destination already held identical content registered under
		// another catalog row. Drop that duplicate row so this edit's row can
		// take over the destination path; the job's journal references this
		// row, not the duplicate, so rollback stays intact.
		if _, err := tx.ExecContext(ctx, `DELETE FROM music_files WHERE relative_path=? AND id<>?`, destRel, musicFileID); err != nil {
			return err
		}
	} else if aside != "" {
		// The previous occupant of the destination was renamed aside on disk.
		// Repoint its catalog row before this edit's row claims the
		// destination path, otherwise the UNIQUE(relative_path) constraint
		// fails the whole job and leaves the occupant row pointing at a path
		// that now holds the edited content.
		asideRoot := destRel
		if slash := strings.IndexByte(aside, '/'); slash > 0 {
			asideRoot = aside[:slash]
		} else {
			asideRoot = ""
		}
		if _, err := tx.ExecContext(ctx, `UPDATE music_files SET relative_path=?,root=? WHERE relative_path=? AND id<>?`, aside, asideRoot, destRel, musicFileID); err != nil {
			return err
		}
	}
	if retag {
		tagJSON, _ := json.Marshal(verified)
		if _, err := tx.ExecContext(ctx, `UPDATE music_files SET relative_path=?,root=?,sha256=?,size_bytes=?,tag_json=? WHERE id=?`, destRel, root, editedSHA, editedSize, string(tagJSON), musicFileID); err != nil {
			return err
		}
		// Keep the album/artist rows in step with the corrected file tags. The
		// tag_json is the source of truth; without this the library, Subsonic
		// clients and the web UI keep showing the stale (e.g. year 6666) values.
		if !automatic && hasOverrideField(overrideMask, "year") && tags.Year > 0 {
			if _, err := tx.ExecContext(ctx, `UPDATE music_albums SET year=?,year_overridden=CASE WHEN ? THEN 1 ELSE year_overridden END,updated_at=unixepoch() WHERE id=(SELECT album_id FROM music_files WHERE id=?)`, tags.Year, hasOverrideField(overrideMask, "year"), musicFileID); err != nil {
				return err
			}
		}
		if !automatic && hasOverrideField(overrideMask, "album") && strings.TrimSpace(tags.Album) != "" {
			if _, err := tx.ExecContext(ctx, `UPDATE music_albums SET title=?,title_overridden=CASE WHEN ? THEN 1 ELSE title_overridden END,updated_at=unixepoch() WHERE id=(SELECT album_id FROM music_files WHERE id=?)`, tags.Album, hasOverrideField(overrideMask, "album"), musicFileID); err != nil {
				return err
			}
		}
		if !automatic && hasOverrideField(overrideMask, "artist") && strings.TrimSpace(tags.Artist) != "" {
			if _, err := tx.ExecContext(ctx, `UPDATE music_artists SET name=?,name_overridden=CASE WHEN ? THEN 1 ELSE name_overridden END,updated_at=unixepoch() WHERE id=(SELECT artist_id FROM music_files WHERE id=?)`, tags.Artist, hasOverrideField(overrideMask, "artist"), musicFileID); err != nil {
				return err
			}
		}
	} else if _, err := tx.ExecContext(ctx, `UPDATE music_files SET relative_path=?,root=?,sha256=?,size_bytes=? WHERE id=?`, destRel, root, editedSHA, editedSize, musicFileID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE music_edit_files SET state='completed' WHERE id=?`, editID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if replaced != "" && expectMusicDigest(ctx, media, replaced, originalSHA) == nil {
		_ = media.Remove(replaced)
	}
	if dest != source {
		if err := expectMusicDigest(ctx, media, sourceRel, originalSHA); err != nil {
			return err
		}
		if err := os.Remove(source); err != nil {
			_, _ = s.store.db.ExecContext(context.WithoutCancel(ctx), `UPDATE music_edit_files SET error=? WHERE id=?`, "The original file could not be removed and remains on disk: "+err.Error()+" The edit is completed; roll back to compare the two copies.", editID)
		}
	}
	return nil
}

func writeTags(ctx context.Context, source, stage string, tags EditTags, ext string) error {
	args := []string{"-y", "-v", "error", "-i", source, "-c", "copy", "-map_metadata", "0", "-fflags", "+bitexact",
		"-metadata", "artist=" + tags.Artist,
		"-metadata", "album_artist=" + tags.AlbumArtist,
		"-metadata", "album=" + tags.Album,
		"-metadata", "title=" + tags.Title,
		"-metadata", "track=" + trackValue(tags.Track, tags.TrackTotal),
		"-metadata", "disc=" + trackValue(tags.Disc, tags.DiscTotal),
	}
	if tags.Year > 0 {
		args = append(args, "-metadata", fmt.Sprintf("date=%d", tags.Year))
	}
	for _, pair := range [][2]string{
		{"musicbrainz_artistid", tags.MusicBrainzArtistID},
		{"musicbrainz_albumid", tags.MusicBrainzAlbumID},
		{"musicbrainz_releasegroupid", tags.MusicBrainzReleaseGroupID},
		{"musicbrainz_trackid", tags.MusicBrainzTrackID},
		{"musicbrainz_recordingid", tags.MusicBrainzRecordingID},
	} {
		// Only genuine MusicBrainz UUIDs become musicbrainz_* file tags.
		// Local catalog pseudo-identifiers ("local-album:…", "local-track:…")
		// are database identity, not MusicBrainz evidence: writing them would
		// mislabel the file, and the tag reader drops non-MBID values, so the
		// write would also fail verification every time.
		if ValidMBID(pair[1]) {
			args = append(args, "-metadata", pair[0]+"="+pair[1])
		}
	}
	if strings.EqualFold(ext, ".mp3") {
		args = append(args, "-id3v2_version", "3")
	}
	if strings.EqualFold(ext, ".m4a") || strings.EqualFold(ext, ".mp4") {
		args = append(args, "-movflags", "use_metadata_tags")
	}
	args = append(args, stage)
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	var stderr boundedBuffer
	stderr.max = 16 << 10
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return &Error{Code: "music_tag_failed", Message: "FFmpeg could not write tags to this file. The original was retained."}
	}
	return nil
}

func verifyEditTags(actual AudioTags, tags EditTags) error {
	mismatch := func(message string) error {
		return &Error{Code: "music_tag_verify", Message: message + " The original was retained."}
	}
	if !equalFold(actual.Artist, tags.Artist) || !equalFold(actual.AlbumArtist, tags.AlbumArtist) || !equalFold(actual.Album, tags.Album) || actual.Title != tags.Title {
		return mismatch("The written artist, album artist, album or title did not match the reviewed edit.")
	}
	if actual.Track == nil || *actual.Track != tags.Track || actual.Disc == nil || *actual.Disc != tags.Disc {
		return mismatch("The written track or disc number did not match the reviewed edit.")
	}
	if tags.TrackTotal > 0 && (actual.TrackTotal == nil || *actual.TrackTotal != tags.TrackTotal) || tags.DiscTotal > 0 && (actual.DiscTotal == nil || *actual.DiscTotal != tags.DiscTotal) {
		return mismatch("The written track or disc total did not match the reviewed edit.")
	}
	if tags.Year > 0 && (actual.Year == nil || *actual.Year != tags.Year) {
		return mismatch("The written year did not match the reviewed edit.")
	}
	for _, pair := range [][2]string{
		{actual.MusicBrainzArtistID, tags.MusicBrainzArtistID},
		{actual.MusicBrainzAlbumID, tags.MusicBrainzAlbumID},
		{actual.MusicBrainzReleaseGroupID, tags.MusicBrainzReleaseGroupID},
		{actual.MusicBrainzTrackID, tags.MusicBrainzTrackID},
		{actual.MusicBrainzRecordingID, tags.MusicBrainzRecordingID},
	} {
		// Verification requires exactly the genuine MBIDs that writeTags
		// writes; a local pseudo-identifier is never written and therefore
		// never required, so imports into tag-derived local albums complete.
		if ValidMBID(pair[1]) && !equalFold(pair[0], pair[1]) {
			return mismatch("A written MusicBrainz identifier did not match the reviewed edit.")
		}
	}
	return nil
}

func trackValue(number, total int) string {
	if total > 0 && number > 0 {
		return fmt.Sprintf("%d/%d", number, total)
	}
	return fmt.Sprintf("%d", number)
}

func equalFold(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

func linkOrCopy(ctx context.Context, source, destination string) error {
	if err := os.Link(source, destination); err == nil {
		return nil
	}
	return copyFileExclusive(ctx, source, destination)
}

func copyFileExclusive(ctx context.Context, source, destination string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(destination)
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		os.Remove(destination)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(destination)
		return err
	}
	if err := ctx.Err(); err != nil {
		os.Remove(destination)
		return err
	}
	return nil
}

// occupiedDestinationError reports a destination that cannot be resolved
// automatically, such as a directory or an unreadable file.
func occupiedDestinationError() error {
	return &Error{Code: "music_destination_exists", Message: "A file already exists at the destination and its content could not be safely set aside. Nothing was overwritten."}
}

// nextVersionedMusicName returns the first free "name (N).ext" sibling of name
// in its own directory, starting at " (2)". This mirrors how acquisition
// places a new song beside an occupied track number instead of conflating
// the two.
func nextVersionedMusicName(root *os.Root, name string) (string, error) {
	name = filepath.ToSlash(name)
	dir, base := path.Split(name)
	ext := path.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for n := 2; n <= 999; n++ {
		candidate := dir + fmt.Sprintf("%s (%d)%s", stem, n, ext)
		if _, err := root.Lstat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate, nil
		} else if err != nil {
			return "", err
		}
	}
	return "", &Error{Code: "music_destination_exists", Message: "No free versioned name is available beside the occupied destination. Nothing was overwritten."}
}

// setAsideOccupiedMusicDestination preserves the current content of an
// occupied destination by renaming it to the first free versioned sibling,
// letting the incoming file supersede it without losing anything.
func setAsideOccupiedMusicDestination(root *os.Root, destRel string) (string, error) {
	aside, err := nextVersionedMusicName(root, destRel)
	if err != nil {
		return "", err
	}
	if err := root.Rename(destRel, aside); err != nil {
		return "", err
	}
	return aside, nil
}

// linkMusicStage publishes staged content at destRel exclusively: hardlink
// first, exclusive copy as a fallback. Never overwrites an existing path.
func linkMusicStage(ctx context.Context, root *os.Root, destRel, stageRel string) error {
	if err := root.Link(stageRel, destRel); err == nil {
		return nil
	}
	return copyMusicStage(ctx, root, stageRel, destRel)
}

// reconcileMusicDestination prepares an occupied destination before staging is
// finalized: differing content is renamed aside, identical content is left in
// place to be deduplicated at publish time. A missing destination is a no-op.
// It reports whether the destination already held identical content and the
// sibling path when an existing file was renamed aside, so the caller can
// reconcile the catalog rows for the resolved conflict.
func reconcileMusicDestination(ctx context.Context, root *os.Root, destRel, stagedSHA string) (bool, string, error) {
	info, err := root.Lstat(destRel)
	if errors.Is(err, os.ErrNotExist) {
		return false, "", nil
	}
	if err != nil {
		return false, "", err
	}
	if !info.Mode().IsRegular() {
		return false, "", occupiedDestinationError()
	}
	destSHA, _, err := musicDigest(ctx, root, destRel)
	if err != nil {
		return false, "", occupiedDestinationError()
	}
	if destSHA == stagedSHA {
		return true, "", nil
	}
	aside, err := setAsideOccupiedMusicDestination(root, destRel)
	return false, aside, err
}

// placeMusicStage publishes staged content at destRel, resolving conflicts:
// a destination holding identical content is a duplicate and nothing is
// linked; differing content is renamed aside first. It reports whether the
// destination already held identical content and the sibling path when an
// existing file was renamed aside.
func placeMusicStage(ctx context.Context, root *os.Root, destRel, stageRel, stagedSHA string) (deduped bool, aside string, err error) {
	info, err := root.Lstat(destRel)
	if errors.Is(err, os.ErrNotExist) {
		return false, "", linkMusicStage(ctx, root, destRel, stageRel)
	}
	if err != nil {
		return false, "", err
	}
	if !info.Mode().IsRegular() {
		return false, "", occupiedDestinationError()
	}
	destSHA, _, err := musicDigest(ctx, root, destRel)
	if err != nil {
		return false, "", occupiedDestinationError()
	}
	if destSHA == stagedSHA {
		return true, "", nil
	}
	if aside, err = setAsideOccupiedMusicDestination(root, destRel); err != nil {
		return false, "", err
	}
	return false, aside, linkMusicStage(ctx, root, destRel, stageRel)
}

func (s *Service) EditJob(ctx context.Context, id int64) (EditJob, error) {
	var job EditJob
	err := s.store.db.QueryRowContext(ctx, `SELECT id,state,file_count,error,created_at,updated_at FROM music_edit_jobs WHERE id=?`, id).
		Scan(&job.ID, &job.State, &job.FileCount, &job.Error, &job.CreatedAt, &job.UpdatedAt)
	if err != nil {
		return EditJob{}, err
	}
	rows, err := s.store.db.QueryContext(ctx, `SELECT music_file_id,source_path,destination_path,action,state,error FROM music_edit_files WHERE job_id=? ORDER BY id`, id)
	if err != nil {
		return EditJob{}, err
	}
	defer rows.Close()
	job.Files = []EditJobFile{}
	for rows.Next() {
		var file EditJobFile
		if err := rows.Scan(&file.MusicFileID, &file.SourcePath, &file.DestinationPath, &file.Action, &file.State, &file.Error); err != nil {
			return EditJob{}, err
		}
		job.Files = append(job.Files, file)
	}
	return job, rows.Err()
}

func (s *Service) ListEditJobs(ctx context.Context, page int) (EditJobList, error) {
	if page < 1 || page > 100000 {
		return EditJobList{}, ErrInvalidInput
	}
	const limit = 20
	out := EditJobList{Items: []EditJob{}, Page: page, Limit: limit}
	if err := s.store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM music_edit_jobs`).Scan(&out.Total); err != nil {
		return EditJobList{}, err
	}
	rows, err := s.store.db.QueryContext(ctx, `SELECT id,state,file_count,error,created_at,updated_at FROM music_edit_jobs ORDER BY id DESC LIMIT ? OFFSET ?`, limit, (page-1)*limit)
	if err != nil {
		return EditJobList{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var job EditJob
		if err := rows.Scan(&job.ID, &job.State, &job.FileCount, &job.Error, &job.CreatedAt, &job.UpdatedAt); err != nil {
			return EditJobList{}, err
		}
		out.Items = append(out.Items, job)
	}
	return out, rows.Err()
}
