package organization

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"time"
)

func id() string {
	v := make([]byte, 16)
	if _, e := rand.Read(v); e != nil {
		panic(e)
	}
	return hex.EncodeToString(v)
}
func (s *Service) episodes(ctx context.Context, q query, fileID int64) ([]Episode, error) {
	out := []Episode{}
	rows, e := q.QueryContext(ctx, `SELECT e.id,s.number,e.number,e.title,a.absolute_number FROM episode_files f JOIN episodes e ON e.id=f.episode_id JOIN seasons s ON s.id=e.season_id LEFT JOIN anime_episode_numbers a ON a.episode_id=e.id WHERE f.media_file_id=? ORDER BY s.number,e.number`, fileID)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var v Episode
		if e = rows.Scan(&v.ID, &v.Season, &v.Number, &v.Title, &v.Absolute); e != nil {
			return out, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func idle(ctx context.Context, q query, mediaID, fileID int64) error {
	return idleExcept(ctx, q, mediaID, fileID, "", "")
}
func idleExcept(ctx context.Context, q query, mediaID, fileID int64, kind, job string) error {
	var n int
	if e := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM subtitle_edits WHERE media_file_id=? AND (state IN ('queued','running') OR (state='blocked' AND phase<>'planned' AND phase<>'committed'))`, fileID).Scan(&n); e != nil {
		return e
	}
	if n > 0 {
		return problem("media_busy", "Finish or recover the reviewed subtitle edit before organizing this file.")
	}
	e := q.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM downloads WHERE movie_id=? AND id<>? AND state NOT IN ('completed','cancelled'))+(SELECT COUNT(*) FROM subtitle_jobs WHERE media_file_id=? AND (lease_until>=unixepoch() OR (requested=1 AND state IN ('queued','running','retrying','waiting_provider'))))+(SELECT COUNT(*) FROM subtitle_imports WHERE media_file_id=? AND phase<>'committed')+(SELECT COUNT(*) FROM youtube_jobs WHERE media_id=? AND id<>? AND state IN ('queued','downloading','importing'))+(SELECT COUNT(*) FROM youtube_imports i JOIN youtube_jobs j ON j.id=i.job_id WHERE j.media_id=? AND j.id<>? AND i.phase<>'committed')`, mediaID, map[bool]string{true: job}[kind == "download"], fileID, fileID, mediaID, map[bool]string{true: job}[kind == "youtube"], mediaID, map[bool]string{true: job}[kind == "youtube"]).Scan(&n)
	if e != nil {
		return e
	}
	if n != 0 {
		return problem("media_busy", "Finish or cancel pending downloads and subtitle work before organizing these files.")
	}
	return nil
}
func (s *Service) build(ctx context.Context, root *os.Root, q query, ids []int64, target string) ([]PlannedFile, error) {
	out := []PlannedFile{}
	destinations := map[string]bool{}
	for _, fileID := range ids {
		var v PlannedFile
		if e := q.QueryRowContext(ctx, `SELECT id,COALESCE(movie_id,series_id),relative_path,size_bytes,sha256 FROM media_files WHERE id=?`, fileID).Scan(&v.FileID, &v.MediaID, &v.Source, &v.Size, &v.SHA); e != nil {
			return nil, e
		}
		if e := idle(ctx, q, v.MediaID, v.FileID); e != nil {
			return nil, e
		}
		snapshot, e := s.captureFile(ctx, q, v.MediaID, v.FileID, target)
		if e != nil {
			return nil, e
		}
		v.Snapshot = snapshot
		v.Title = snapshot.Content.Title
		v.Episodes, e = s.episodes(ctx, q, fileID)
		if e != nil {
			return nil, e
		}
		v.Destination, e = Destination(snapshot, v.Episodes, v.Source)
		if e != nil {
			return nil, e
		}
		v.Unchanged = v.Source == v.Destination
		if !v.Unchanged && strings.EqualFold(v.Source, v.Destination) {
			return nil, problem("destination_exists", "Case-only renames need a different name or folder; they are not applied automatically.")
		}
		info, e := inspect(root, v.Source)
		if e != nil {
			return nil, e
		}
		if info.Size != v.Size {
			return nil, problem("source_changed", "A file's size no longer matches its registered import.")
		}
		v.Mtime = info.Mtime
		v.Identity = info.Identity
		v.Companions, e = companions(ctx, root, v.Source, v.Destination)
		if e != nil {
			return nil, e
		}
		// Every registered external subtitle must be represented in the reviewed move.
		rows, e := q.QueryContext(ctx, `SELECT relative_path FROM subtitles WHERE media_file_id=? AND relative_path<>'' UNION SELECT destination FROM subtitle_imports WHERE media_file_id=? AND phase='committed'`, fileID, fileID)
		if e != nil {
			return nil, e
		}
		var registered []string
		for rows.Next() {
			var name string
			if e = rows.Scan(&name); e != nil {
				rows.Close()
				return nil, e
			}
			registered = append(registered, name)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return nil, e
		}
		for _, name := range registered {
			found := false
			for _, c := range v.Companions {
				if c.Source == name {
					found = true
				}
			}
			if !found {
				return nil, problem("unsupported_companion", "A registered subtitle has an unrelated name or location. Review it before organizing this video.")
			}
		}
		all := append([]Companion{{Source: v.Source, Destination: v.Destination}}, v.Companions...)
		for _, c := range all {
			key := strings.ToLower(c.Destination)
			if destinations[key] {
				return nil, problem("destination_exists", "Two selected files would use the same destination.")
			}
			destinations[key] = true
			if c.Source != c.Destination {
				exists, e := existsFolded(root, c.Destination)
				if e != nil {
					return nil, e
				}
				if exists {
					return nil, problem("destination_exists", "A destination already exists. No files were changed.")
				}
				var count int
				if e = q.QueryRowContext(ctx, `SELECT COUNT(*) FROM media_files WHERE relative_path=? COLLATE NOCASE AND id<>?`, c.Destination, fileID).Scan(&count); e != nil {
					return nil, e
				}
				if count != 0 {
					return nil, problem("destination_exists", "A destination is already registered to another media file.")
				}
			}
		}
		out = append(out, v)
	}
	return out, nil
}
func (s *Service) Preview(ctx context.Context, ids []int64, target string) (Plan, error) {
	return s.preview(ctx, ids, 0, target, false)
}

func (s *Service) PreviewWithEmbeddedTitle(ctx context.Context, ids []int64, target string) (Plan, error) {
	return s.preview(ctx, ids, 0, target, true)
}

// PreviewTitle captures the complete registered-file set in the same transaction
// as the review. Large titles must be organized in explicit smaller selections.
func (s *Service) PreviewTitle(ctx context.Context, mediaID int64, target string) (Plan, error) {
	if mediaID < 1 || target == "" {
		return Plan{}, problem("invalid_selection", "Choose a title and a destination collection.")
	}
	return s.preview(ctx, nil, mediaID, target, false)
}

func (s *Service) PreviewTitleWithEmbeddedTitle(ctx context.Context, mediaID int64, target string) (Plan, error) {
	if mediaID < 1 || target == "" {
		return Plan{}, problem("invalid_selection", "Choose a title and a destination collection.")
	}
	return s.preview(ctx, nil, mediaID, target, true)
}

func titleFiles(ctx context.Context, q query, mediaID int64) ([]int64, error) {
	rows, err := q.QueryContext(ctx, `SELECT id FROM media_files WHERE movie_id=? OR series_id=? ORDER BY id LIMIT 101`, mediaID, mediaID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Service) preview(ctx context.Context, ids []int64, mediaID int64, target string, updateTag bool) (Plan, error) {
	if mediaID == 0 {
		if len(ids) < 1 || len(ids) > 100 {
			return Plan{}, problem("invalid_selection", "Choose 1–100 registered media files.")
		}
		seen := map[int64]bool{}
		for _, n := range ids {
			if n < 1 || seen[n] {
				return Plan{}, problem("invalid_selection", "Choose distinct registered media files.")
			}
			seen[n] = true
		}
	}
	unlock := ReadMedia()
	defer unlock()
	root, resolved, e := s.openRoot("")
	if e != nil {
		return Plan{}, e
	}
	defer root.Close()
	if e = s.prepareChecksums(ctx, root, ids, mediaID); e != nil {
		return Plan{}, e
	}
	if e = s.prepareQuality(ctx, root, ids, mediaID); e != nil {
		return Plan{}, e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return Plan{}, e
	}
	defer tx.Rollback()
	if mediaID != 0 {
		ids, e = titleFiles(ctx, tx, mediaID)
		if e != nil {
			return Plan{}, e
		}
		if len(ids) == 0 || len(ids) > 100 {
			return Plan{}, problem("invalid_selection", "A whole-title move requires 1–100 registered files. For larger titles, select files in batches.")
		}
	}
	files, e := s.build(ctx, root, tx, ids, target)
	if e != nil {
		return Plan{}, e
	}
	embedded := ""
	if updateTag {
		for index, v := range files {
			embedded, e = reviewedEmbeddedTitle(v)
			if e != nil {
				return Plan{}, e
			}
			files[index].EmbeddedTitle = embedded
		}
		if len(files) != 1 {
			embedded = ""
		}
	}
	c, e := s.config(ctx, tx)
	if e != nil {
		return Plan{}, e
	}
	now := time.Now().Unix()
	p := Plan{ID: id(), State: "review", ConfigRevision: c.Revision, TargetLibrary: target, EntireMediaID: mediaID, Files: files, Created: now, Updated: now, Root: resolved, Phase: "planned", UpdateEmbeddedTitle: updateTag, EmbeddedTitle: embedded}
	raw, e := json.Marshal(p)
	if e != nil {
		return p, e
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO organization_plans(id,state,snapshot,created_at,updated_at) VALUES(?,'review',?,?,?)`, p.ID, string(raw), now, now); e != nil {
		return p, e
	}
	return p, tx.Commit()
}
func (s *Service) Plan(ctx context.Context, id string) (Plan, error) { return readPlan(ctx, s.db, id) }
func readPlan(ctx context.Context, q query, id string) (Plan, error) {
	var p Plan
	var raw, state, message string
	var updated int64
	if e := q.QueryRowContext(ctx, `SELECT snapshot,state,message,updated_at FROM organization_plans WHERE id=?`, id).Scan(&raw, &state, &message, &updated); e != nil {
		return p, e
	}
	if e := json.Unmarshal([]byte(raw), &p); e != nil {
		return p, e
	}
	p.State = state
	p.Message = message
	p.Updated = updated
	if err := reconcileCleanupSkips(ctx, q, &p); err != nil {
		return p, err
	}
	return p, nil
}

// ActivePlan is a bounded summary of the one plan the organization worker is
// currently executing or about to execute. It exists so any page can show
// live progress without downloading every saved plan snapshot.
type ActivePlan struct {
	SkipAttempts int           `json:"skip_attempts"`
	Recovered    int           `json:"recovered"`
	Progress     *WorkProgress `json:"progress,omitempty"`
	Disabled     int           `json:"disabled"`
	Action       string        `json:"action,omitempty"`
	Mode         string        `json:"mode,omitempty"`
	ID           string        `json:"id"`
	State        string        `json:"state"`
	Phase        string        `json:"phase"`
	Message      string        `json:"message,omitempty"`
	Kind         string        `json:"kind"`
	UpdatedAt    int64         `json:"updated_at"`
	// Track-cleanup progress; zero for every other plan kind.
	Processed int      `json:"processed"`
	Total     int      `json:"total"`
	Changed   int      `json:"changed"`
	Skipped   int      `json:"skipped"`
	Dropped   int      `json:"dropped"`
	Issues    []string `json:"issues,omitempty"`
	// Stoppable reports that the owner can stop this plan while it runs.
	Stoppable bool `json:"stoppable,omitempty"`
}

// activeKind names the plan payload so a global indicator can label the
// running work without interpreting the whole snapshot.
func activeKind(p Plan) string {
	switch {
	case p.TrackCleanup != nil:
		return "track_cleanup"
	case p.Removal != nil:
		return "deletion"
	case p.Replacement != nil:
		return "replacement"
	case p.FolderMove != nil:
		return "folder_move"
	default:
		return "organization"
	}
}

// errOwnerStopped marks an execution the owner stopped mid-batch. The plan
// keeps the owner's reviewed state and message instead of being recorded as a
// failure, and its journal still resumes with a fresh apply.
var errOwnerStopped = errors.New("organization: stopped by the owner")

var activeLabels = map[string]string{
	"track_cleanup": "Removing media tracks",
	"deletion":      "Deleting library files",
	"replacement":   "Replacing a library file",
	"folder_move":   "Moving a library folder",
	"organization":  "A library organization job",
}

// busyProblem reports that one media operation at a time is already using the
// library. The error names the operation and its progress so the owner can
// decide to wait or stop it instead of guessing what is blocking the request.
func (s *Service) busyProblem(ctx context.Context, retry string) error {
	plan, active, err := s.Active(ctx)
	if err != nil || !active {
		return problem("organization_busy", "Another media operation is using the library. Wait for it to finish, then "+retry+". Its progress is shown on every page.")
	}
	label := activeLabels[plan.Kind]
	detail := ""
	if plan.Kind == "track_cleanup" {
		count, action := plan.Dropped, "removed"
		if plan.Action == "disable" {
			label = "Hiding media tracks"
			count, action = plan.Disabled, "hidden"
		}
		detail = fmt.Sprintf(" — %d of %d videos reviewed, %d tracks %s", plan.Processed, plan.Total, count, action)
		if plan.Skipped > 0 {
			detail += fmt.Sprintf(", %d skipped", plan.Skipped)
		}
	} else if plan.State == "queued" {
		detail = " — queued, waiting to start"
	}
	return problem("organization_busy", fmt.Sprintf(
		"%s%s is using the library. One media operation runs at a time, so this must wait. Watch its progress on any page, or stop it from there; then %s.",
		label, detail, retry))
}

// Active returns the plan currently executing filesystem work or the next
// queued plan. A track cleanup remains durable-running between its files while
// an independent queued deletion takes a turn; writes still execute one at a time.
func (s *Service) Active(ctx context.Context) (ActivePlan, bool, error) {
	var id, raw string
	var updated int64
	err := s.db.QueryRowContext(ctx, `SELECT id,snapshot,updated_at FROM organization_plans WHERE state IN ('queued','running') ORDER BY CASE WHEN state='running' AND json_extract(snapshot,'$.track_cleanup') IS NULL THEN 0 WHEN state='running' THEN 1 ELSE 2 END,updated_at DESC,created_at,id LIMIT 1`).Scan(&id, &raw, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return ActivePlan{}, false, nil
	}
	if err != nil {
		return ActivePlan{}, false, err
	}
	var p Plan
	if e := json.Unmarshal([]byte(raw), &p); e != nil {
		return ActivePlan{}, false, e
	}
	if err := reconcileCleanupSkips(ctx, s.db, &p); err != nil {
		return ActivePlan{}, false, err
	}
	out := ActivePlan{Progress: p.Progress, ID: id, State: "queued", Phase: p.Phase, Kind: activeKind(p), UpdatedAt: updated}
	if p.TrackCleanup != nil {
		out.Processed = p.TrackCleanup.Processed
		out.Total = len(p.TrackCleanup.Targets)
		out.Disabled = p.TrackCleanup.Disabled
		out.Mode = p.TrackCleanup.Request.Mode
		out.Action = p.TrackCleanup.Request.Action
		out.Changed = p.TrackCleanup.Changed
		out.SkipAttempts = p.TrackCleanup.SkipAttempts
		out.Recovered = p.TrackCleanup.Recovered
		out.Skipped = p.TrackCleanup.Skipped
		out.Dropped = p.TrackCleanup.Dropped
		out.Issues = p.TrackCleanup.Examples
	}
	// The durable state column is authoritative; a snapshot read between
	// writes can briefly disagree with it.
	row := s.db.QueryRowContext(ctx, `SELECT state,message FROM organization_plans WHERE id=?`, id)
	if e := row.Scan(&out.State, &out.Message); e != nil {
		return ActivePlan{}, false, e
	}
	out.Stoppable = out.State == "queued" || p.TrackCleanup != nil ||
		(p.Removal != nil && p.Removal.Selection != "" && p.Removal.Mode == "delete")
	return out, true, nil
}

func (s *Service) Plans(ctx context.Context) ([]Plan, error) {
	rows, e := s.db.QueryContext(ctx, `SELECT id FROM organization_plans ORDER BY CASE WHEN state='running' THEN 0 WHEN state='queued' THEN 1 WHEN state='failed' AND `+unsafeOrganizationFailure+` THEN 2 ELSE 3 END,created_at DESC,id DESC LIMIT 20`)
	if e != nil {
		return nil, e
	}
	var ids []string
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			rows.Close()
			return nil, e
		}
		ids = append(ids, id)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	out := []Plan{}
	for _, id := range ids {
		p, e := s.Plan(ctx, id)
		if e != nil {
			return nil, e
		}
		out = append(out, p)
	}
	return out, nil
}
func (s *Service) Apply(ctx context.Context, id string) (Plan, error) {
	initial, err := s.Plan(ctx, id)
	if err != nil {
		return Plan{}, err
	}
	permanent := initial.Removal != nil && initial.Removal.Mode == "delete"
	if permanent && (initial.State == "completed" || initial.State == "queued" || initial.State == "running") {
		return initial, nil
	}
	// Other organization jobs still fail fast instead of waiting on the worker.
	// A permanent deletion can be queued without touching the filesystem when a
	// non-overlapping track cleanup is active. Execution repeats the complete
	// review under the write gate before changing any catalog row or file.
	deferred := false
	requireActive := false
	if !s.mu.TryLock() {
		if !permanent {
			return initial, s.busyProblem(ctx, "apply again")
		}
		deferred = true
	} else {
		defer s.mu.Unlock()
	}
	if !deferred {
		if permanent {
			if !mediaGate.TryRLock() {
				deferred = true
				requireActive = true
			} else {
				defer mediaGate.RUnlock()
			}
		} else {
			unlock, ok := TryReadMedia()
			if !ok {
				return initial, s.busyProblem(ctx, "apply again")
			}
			defer unlock()
		}
	}
	p, e := s.Plan(ctx, id)
	if e != nil {
		return p, e
	}
	if p.State == "completed" || p.State == "queued" || p.State == "running" {
		return p, nil
	}
	if p.State != "review" && p.State != "failed" {
		return p, problem("invalid_selection", "Review a saved plan before applying.")
	}
	if p.Phase == "failed_safe" {
		return p, problem("plan_stale", "This stopped job is safe but cannot be resumed. Create a new review.")
	}
	root, _, e := s.openRoot(p.Root)
	if e != nil {
		return p, e
	}
	defer root.Close()
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return p, e
	}
	defer tx.Rollback()
	if p.Phase == "planned" && !deferred {
		if p.Replacement != nil {
			e = s.validateReplacement(ctx, root, tx, p)
		} else if p.FolderMove != nil {
			src, err := folderExists(root, p.FolderMove.Source)
			if err != nil {
				return p, err
			}
			dst, err := folderExists(root, p.FolderMove.Destination)
			if err != nil {
				return p, err
			}
			if src == dst {
				return p, problem("source_changed", "The reviewed folder locations changed.")
			}
			e = s.validateFolder(ctx, root, tx, p, !src)
		} else {
			e = s.validate(ctx, root, tx, p, false)
		}
		if e != nil {
			return p, e
		}
	}
	if permanent {
		e = ensureDeletionQueueAvailable(ctx, tx, p, requireActive)
	} else {
		var count int
		if e = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM organization_plans WHERE (state IN ('queued','running') OR (state='failed' AND `+unsafeOrganizationFailure+`)) AND id<>?`, id).Scan(&count); e == nil && count != 0 {
			e = s.busyProblem(ctx, "apply again")
		}
	}
	if e != nil {
		return p, e
	}
	if _, e = tx.ExecContext(ctx, `UPDATE organization_plans SET state='queued',message='',updated_at=unixepoch() WHERE id=? AND state IN ('review','failed')`, id); e != nil {
		return p, e
	}
	if e = tx.Commit(); e != nil {
		return p, e
	}
	return s.Plan(ctx, id)
}
func (s *Service) validate(ctx context.Context, root *os.Root, q query, p Plan, allowPublished bool) error {
	if p.Removal != nil {
		if p.Removal.Selection != "" {
			return s.validateDeletion(ctx, root, q, p, allowPublished)
		}
		if e := s.validateRemoval(ctx, q, p); e != nil {
			return e
		}
		if p.Removal.Mode == "keep" {
			return nil
		}
	}
	if p.EntireMediaID != 0 {
		ids, err := titleFiles(ctx, q, p.EntireMediaID)
		if err != nil {
			return err
		}
		if len(ids) != len(p.Files) {
			return problem("revision_conflict", "The title's registered files changed after review. Create a new review.")
		}
		for i, id := range ids {
			if id != p.Files[i].FileID {
				return problem("revision_conflict", "The title's registered files changed after review. Create a new review.")
			}
		}
	}
	owned := map[string]string{}
	if allowPublished {
		rows, e := q.QueryContext(ctx, `SELECT destination,identity FROM organization_outputs WHERE plan_id=? AND identity<>''`, p.ID)
		if e != nil {
			return e
		}
		for rows.Next() {
			var name, id string
			if e = rows.Scan(&name, &id); e != nil {
				rows.Close()
				return e
			}
			owned[name] = id
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
	}
	c, e := s.config(ctx, q)
	if e != nil {
		return e
	}
	if c.Revision != p.ConfigRevision {
		return problem("revision_conflict", "Organization rules changed after review. Create a new review.")
	}
	for _, v := range p.Files {
		snap, e := s.captureFile(ctx, q, v.MediaID, v.FileID, p.TargetLibrary)
		if e != nil {
			return e
		}
		if !reflect.DeepEqual(snap, v.Snapshot) {
			return problem("revision_conflict", "A title, category, library assignment or naming preference changed after review.")
		}
		var source, sha string
		var size int64
		if e = q.QueryRowContext(ctx, `SELECT relative_path,sha256,size_bytes FROM media_files WHERE id=?`, v.FileID).Scan(&source, &sha, &size); e != nil {
			return e
		}
		if source != v.Source || sha != v.SHA || size != v.Size {
			return problem("revision_conflict", "A registered file changed after review.")
		}
		episodes, e := s.episodes(ctx, q, v.FileID)
		if e != nil {
			return e
		}
		if !reflect.DeepEqual(episodes, v.Episodes) {
			return problem("revision_conflict", "Episode identities or absolute mappings changed after review.")
		}
		if e = idle(ctx, q, v.MediaID, v.FileID); e != nil {
			return e
		}
		all := append([]Companion{{Source: v.Source, Destination: v.Destination, Size: v.Size, Mtime: v.Mtime, SHA: v.SHA, Identity: v.Identity}}, v.Companions...)
		for _, f := range all {
			if e = checkSource(ctx, root, f, false); e != nil {
				return e
			}
			if f.Source != f.Destination && !allowPublished {
				exists, e := existsFolded(root, f.Destination)
				if e != nil {
					return e
				}
				if exists {
					return problem("destination_exists", "A destination appeared after review. It was left unchanged.")
				}
			}
		}
		current, e := companionsIgnoring(ctx, root, v.Source, v.Destination, owned)
		if e != nil {
			return e
		}
		if !reflect.DeepEqual(current, v.Companions) {
			return problem("source_changed", "Subtitle companions changed after review.")
		}
	}
	return nil
}
func (s *Service) Run(ctx context.Context) {
	// Startup recovery for interrupted episode-file removals (NEW-B1): the
	// sweep journals its own findings, so a failure here is recorded, not
	// silent. It runs before the tick loop so no plan competes for the media
	// root while staging copies are reconciled.
	if err := s.RecoverStagedRemovals(ctx); err != nil {
		s.journalRecoverySkipped(ctx)
	}
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		_ = s.Tick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// nextOrganizationPlan chooses durable work without materializing an
// unbounded queue. Interrupted non-cleanup work resumes first. A queued job
// then runs before the next track-cleanup video, so an unrelated deletion is
// not starved behind a library-wide cleanup batch. The media write gate still
// serializes every filesystem operation.
func (s *Service) nextOrganizationPlan(ctx context.Context) (string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM organization_plans WHERE state IN ('queued','running') ORDER BY CASE WHEN state='running' AND json_extract(snapshot,'$.track_cleanup') IS NULL THEN 0 WHEN state='queued' THEN 1 ELSE 2 END,created_at,id`)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return "", err
		}
		// A terminal-write failure leaves the durable row running. Never execute
		// that plan twice; continue to the next independently recoverable job.
		if !s.degraded[id] {
			return id, nil
		}
	}
	return "", rows.Err()
}

func (s *Service) Tick(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	mediaGate.Lock()
	defer mediaGate.Unlock()
	var unresolved int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM organization_plans WHERE state='failed' AND `+unsafeOrganizationFailure+``).Scan(&unresolved); err != nil {
		return err
	}
	if unresolved != 0 {
		return nil
	}
	var id string
	for {
		var e error
		id, e = s.nextOrganizationPlan(ctx)
		if e != nil {
			return e
		}
		if id != "" {
			break
		}
		// An automatic title update is queued inline so it can run in this
		// same tick: with the in-place fast path each file is seconds, and
		// waiting a tick per file would dominate the run time.
		queued, qe := s.queueRegisteredTitle(ctx)
		if qe != nil || !queued {
			return qe
		}
	}
	p, e := s.Plan(ctx, id)
	if e != nil {
		return e
	}
	claimed, e := s.db.ExecContext(ctx, `UPDATE organization_plans SET state='running',updated_at=unixepoch() WHERE id=? AND state IN ('queued','running')`, id)
	if e != nil {
		return e
	}
	// An owner stop that landed between the claim query and this update leaves
	// the plan in review: honor it instead of running it anyway.
	if n, nerr := claimed.RowsAffected(); nerr != nil || n != 1 {
		return nil
	}
	ctx = s.withWorkProgress(ctx, &p)
	e = s.execute(ctx, &p)
	if e != nil && !errors.Is(e, errOwnerStopped) && !(p.TrackCleanup != nil && ctx.Err() != nil) {
		s.recordPlanFailure(ctx, &p, e)
	}
	if errors.Is(e, errOwnerStopped) {
		return nil
	}
	return e
}

// journalRecoverySkipped records a skipped startup sweep as an Activity
// event so an unavailable media root is visible, not silent (RS-0014). The
// write is deduplicated and best-effort: if the database itself is the
// failing component the sweep failure stays visible through the next
// startup attempt instead.
func (s *Service) journalRecoverySkipped(ctx context.Context) {
	const state = "staged-removal recovery could not run; check the media folder and restart"
	_, _ = s.db.ExecContext(context.WithoutCancel(ctx), `INSERT INTO activity_events(occurred_at,kind,object_id,title,state)
		SELECT unixepoch(),'organization','startup','Library organization',?
		WHERE NOT EXISTS (SELECT 1 FROM activity_events WHERE kind='organization' AND object_id='startup' AND state=?)`, state, state)
}

// recordPlanFailure persists the terminal failure of a plan execution. The
// state transition to 'failed' is written first so a failed plan is never
// re-executed by the next tick (RS-0004); the failed_safe phase snapshot is
// recorded afterwards because losing it only costs review convenience, not
// filesystem safety. A terminal write that still fails is journaled and the
// plan is remembered in memory so this process stops claiming it.
func (s *Service) recordPlanFailure(ctx context.Context, p *Plan, execErr error) {
	withoutCancel := context.WithoutCancel(ctx)
	message := "Organization stopped safely. Original files and verified outputs were retained; review the failure before retrying."
	if p.Removal != nil && p.Removal.Mode == "delete" && p.Phase == "committed" {
		message = "Permanent deletion did not finish. Some files may already be deleted. Resolve the issue, then resume the saved deletion."
	}
	var failure *Error
	if errors.As(execErr, &failure) {
		message = failure.Message
	}
	res, err := s.db.ExecContext(withoutCancel, `UPDATE organization_plans SET state='failed',message=?,updated_at=unixepoch() WHERE id=? AND state IN ('queued','running')`, message, p.ID)
	if err == nil {
		if n, nerr := res.RowsAffected(); nerr == nil && n == 1 {
			_, _ = s.db.ExecContext(withoutCancel, `INSERT INTO activity_events(occurred_at,kind,object_id,title,state) VALUES(unixepoch(),'organization',?,'Library organization','plan failed; review the message and retry or remove the plan')`, p.ID)
			s.recordSafePhases(withoutCancel, p)
			return
		}
	}
	_, _ = s.db.ExecContext(withoutCancel, `INSERT INTO activity_events(occurred_at,kind,object_id,title,state) VALUES(unixepoch(),'organization',?,'Library organization','plan failure could not be recorded; check storage, review the plan, then restart to recover')`, p.ID)
	// Tick holds s.mu for the whole claim-execute-fail cycle, so the degraded
	// map needs no separate lock here; every reader runs inside Tick.
	if s.degraded == nil {
		s.degraded = map[string]bool{}
	}
	s.degraded[p.ID] = true
}

// recordSafePhases captures the failed_safe phase whenever the original files
// are verified intact. Its write failure is journaled, never discarded
// (RS-0014): the plan stays failed either way, but an operator must be able
// to see that the safety snapshot is missing.
func (s *Service) recordSafePhases(ctx context.Context, p *Plan) {
	journal := func() {
		_, _ = s.db.ExecContext(ctx, `INSERT INTO activity_events(occurred_at,kind,object_id,title,state) VALUES(unixepoch(),'organization',?,'Library organization','failed-safe phase could not be recorded; the plan stays failed for review')`, p.ID)
	}
	if p.Removal != nil && p.Phase != "committed" {
		if root, _, err := s.openRoot(p.Root); err == nil {
			safe := true
			for _, file := range allFiles(*p) {
				if checkSource(context.WithoutCancel(ctx), root, file, false) != nil {
					safe = false
					break
				}
			}
			if safe {
				if err := s.savePhase(ctx, p, "failed_safe"); err != nil {
					journal()
				}
			}
			root.Close()
		}
	}
	if p.Replacement != nil && (p.Phase == "planned" || p.Phase == "prepared") {
		if root, _, err := s.openRoot(p.Root); err == nil {
			// No source deletion occurs in these phases. Avoid an unbounded
			// checksum during shutdown while confirming the original path is intact.
			if checkSource(context.WithoutCancel(ctx), root, p.Replacement.Original, false) == nil {
				if err := s.savePhase(ctx, p, "failed_safe"); err != nil {
					journal()
				}
			}
			root.Close()
		}
	}
	if p.FolderMove != nil && s.folderStillAtSource(*p) {
		if err := s.savePhase(ctx, p, "failed_safe"); err != nil {
			journal()
		}
	}
}
func (s *Service) savePhase(ctx context.Context, p *Plan, phase string) error {
	p.Phase = phase
	raw, e := json.Marshal(p)
	if e != nil {
		return e
	}
	_, e = s.db.ExecContext(ctx, `UPDATE organization_plans SET snapshot=?,updated_at=unixepoch() WHERE id=?`, string(raw), p.ID)
	return e
}

// ownerStopped reports whether the owner stopped a running plan. The stop is
// the durable state change back to review, which long batches check between
// files so the remaining work is left intact.
func (s *Service) ownerStopped(ctx context.Context, id string) (bool, error) {
	var state string
	if e := s.db.QueryRowContext(ctx, `SELECT state FROM organization_plans WHERE id=?`, id).Scan(&state); e != nil {
		return false, e
	}
	return state != "running", nil
}

// CancelQueued returns an unstarted job to review, or stops a running track
// cleanup or permanent deletion. Jobs with any journaled output or a moved
// folder must instead finish or use their recovery flow.
//
// Stopping a running track cleanup is a single durable state change: the video
// being rewritten finishes on its own journal (its completed work is kept) and
// the worker stops before claiming the next one, so no media-gate wait and no
// in-process coordination is involved. Other running jobs finish their current
// file and are refused here instead.
func (s *Service) CancelQueued(ctx context.Context, id string) (Plan, error) {
	p, err := s.Plan(ctx, id)
	if err != nil {
		return p, err
	}
	if p.State == "running" {
		switch {
		case p.TrackCleanup != nil:
			res, e := s.db.ExecContext(ctx, `UPDATE organization_plans SET state='review',message='Stopped by the owner. The video being rewritten finished safely and its completed changes were kept; the remaining videos are back in review. Apply again to continue, or leave it here.',updated_at=unixepoch() WHERE id=? AND state='running'`, id)
			if e != nil {
				return p, e
			}
			if n, e := res.RowsAffected(); e != nil || n != 1 {
				latest, planErr := s.Plan(ctx, id)
				if planErr != nil {
					return p, planErr
				}
				return latest, problem("plan_stale", "The job already finished.")
			}
			if _, e = s.db.ExecContext(ctx, `INSERT INTO activity_events(occurred_at,kind,object_id,title,state) VALUES(unixepoch(),'organization',?,'Library organization','track cleanup stopped by the owner')`, id); e != nil {
				return p, e
			}
			return s.Plan(ctx, id)
		case p.Removal != nil && p.Removal.Selection != "" && p.Removal.Mode == "delete":
			// The worker checks this state between files, so a permanent
			// deletion stops with the remaining files left in place. The
			// catalog rows are already committed; a fresh apply resumes.
			res, e := s.db.ExecContext(ctx, `UPDATE organization_plans SET state='review',message='Stopped by the owner. Files already removed stay removed; the remaining files were left in place. Apply again to finish the reviewed deletion.',updated_at=unixepoch() WHERE id=? AND state='running'`, id)
			if e != nil {
				return p, e
			}
			if n, e := res.RowsAffected(); e != nil || n != 1 {
				latest, planErr := s.Plan(ctx, id)
				if planErr != nil {
					return p, planErr
				}
				return latest, problem("plan_stale", "The job already finished.")
			}
			if _, e = s.db.ExecContext(ctx, `INSERT INTO activity_events(occurred_at,kind,object_id,title,state) VALUES(unixepoch(),'organization',?,'Library organization','permanent deletion stopped by the owner')`, id); e != nil {
				return p, e
			}
			return s.Plan(ctx, id)
		default:
			return p, problem("invalid_selection", "Only track cleanup and permanent deletion can be stopped while they run; other jobs finish the file they are working on.")
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock := ReadMedia()
	defer unlock()
	p, e := s.Plan(ctx, id)
	if e != nil {
		return p, e
	}
	if p.State != "queued" || p.Phase != "planned" {
		return p, problem("invalid_selection", "Only a queued job that has not started can be cancelled.")
	}
	root, _, e := s.openRoot(p.Root)
	if e != nil {
		return p, e
	}
	defer root.Close()
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return p, e
	}
	defer tx.Rollback()
	var outputs int
	if e = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM organization_outputs WHERE plan_id=?`, id).Scan(&outputs); e != nil {
		return p, e
	}
	if outputs != 0 {
		return p, problem("work_pending", "This job has saved file work and must be resumed.")
	}
	if p.FolderMove != nil {
		src, err := folderExists(root, p.FolderMove.Source)
		if err != nil {
			return p, err
		}
		dst, err := folderExists(root, p.FolderMove.Destination)
		if err != nil {
			return p, err
		}
		if !src || dst || p.FolderMove.Copy || p.FolderMove.Stage != "" {
			return p, problem("work_pending", "This folder job may have started and must be resumed.")
		}
		if e = s.validateFolder(ctx, root, tx, p, false); e != nil {
			return p, e
		}
	}
	res, e := tx.ExecContext(ctx, `UPDATE organization_plans SET state='review',message='Queue cancelled before file changes.',updated_at=unixepoch() WHERE id=? AND state='queued'`, id)
	if e != nil {
		return p, e
	}
	n, e := res.RowsAffected()
	if e != nil {
		return p, e
	}
	if n != 1 {
		return p, problem("work_pending", "The job started and must be resumed.")
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO activity_events(occurred_at,kind,object_id,title,state) VALUES(unixepoch(),'organization',?,'Library organization','queue cancelled')`, id); e != nil {
		return p, e
	}
	if e = tx.Commit(); e != nil {
		return p, e
	}
	return s.Plan(ctx, id)
}
