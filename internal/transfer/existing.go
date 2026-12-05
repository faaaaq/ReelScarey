package transfer

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/faaaaq/ReelScarey/internal/library"
	"github.com/faaaaq/ReelScarey/internal/organization"
	"github.com/faaaaq/ReelScarey/internal/quality"
)

const maxDirectoryEntries = 20000

type LibraryScan struct {
	AutomaticMatching *AutomaticMatchStatus `json:"automatic_matching,omitempty"`
	ID                string                `json:"id"`
	Kind              string                `json:"kind"`
	MediaRoot         string                `json:"media_root"`
	ResolvedRoot      string                `json:"-"`
	Folder            string                `json:"folder"`
	Roots             []string              `json:"roots"`
	State             string                `json:"state"`
	Message           string                `json:"message"`
	Created           int64                 `json:"created_at"`
	Updated           int64                 `json:"updated_at"`
	Discovered        int                   `json:"discovered"`
	Registered        int                   `json:"registered"`
	Queued            int                   `json:"queued"`
	Matched           int                   `json:"matched"`
	NeedsMatch        int                   `json:"needs_match"`
	NeedsAttention    int                   `json:"needs_attention"`
	Examined          int                   `json:"examined"`
	Skipped           int                   `json:"skipped"`
	owner             string
}

const libraryScanColumns = `id,kind,media_root,resolved_root,folder,roots,state,message,created_at,updated_at,lease_owner`

func scanLibraryScan(row scanner) (LibraryScan, error) {
	var s LibraryScan
	var roots string
	e := row.Scan(&s.ID, &s.Kind, &s.MediaRoot, &s.ResolvedRoot, &s.Folder, &roots, &s.State, &s.Message, &s.Created, &s.Updated, &s.owner)
	if e == nil {
		e = json.Unmarshal([]byte(roots), &s.Roots)
	}
	if e == nil && len(s.Roots) == 0 && s.Folder != "" {
		s.Roots = []string{s.Folder}
	}
	return s, e
}
func (s *Service) LibraryScan(ctx context.Context, id string) (LibraryScan, error) {
	out, e := scanLibraryScan(s.db.QueryRowContext(ctx, `SELECT `+libraryScanColumns+` FROM library_scans WHERE id=?`, id))
	if e != nil {
		return out, e
	}
	e = s.db.QueryRowContext(ctx, `SELECT COUNT(*),COALESCE(SUM(state='registered'),0),COALESCE(SUM(state IN ('queued','verifying')),0),COALESCE(SUM(state='review' AND NOT EXISTS(SELECT 1 FROM library_match_candidates c WHERE c.file_id=library_scan_files.id AND c.state='ready')),0),COALESCE(SUM(state='blocked'),0),COALESCE(SUM(state='review' AND EXISTS(SELECT 1 FROM library_match_candidates c WHERE c.file_id=library_scan_files.id AND c.state='ready')),0) FROM library_scan_files WHERE scan_id=?`, id).Scan(&out.Discovered, &out.Registered, &out.Queued, &out.NeedsMatch, &out.NeedsAttention, &out.Matched)
	if e != nil {
		return out, e
	}
	e = s.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(examined),0),COALESCE(SUM(skipped),0) FROM library_scan_dirs WHERE scan_id=?`, id).Scan(&out.Examined, &out.Skipped)
	if e != nil {
		return out, e
	}
	out.AutomaticMatching, e = s.AutomaticMatchStatus(ctx, id)
	return out, e
}
func (s *Service) LibraryScans(ctx context.Context) ([]LibraryScan, error) {
	rows, e := s.db.QueryContext(ctx, `SELECT id FROM library_scans ORDER BY created_at DESC,id DESC LIMIT 20`)
	if e != nil {
		return nil, e
	}
	ids := []string{}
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
	out := []LibraryScan{}
	for _, id := range ids {
		v, e := s.LibraryScan(ctx, id)
		if e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, nil
}
func (s *Service) existingRoot(ctx context.Context, scan *LibraryScan) (*os.Root, error) {
	resolved, e := filepath.EvalSymlinks(s.cfg.MediaDir)
	if e != nil {
		return nil, problem("storage_unavailable", "The configured media root is unavailable on this server.")
	}
	for _, other := range []string{s.cfg.ConfigDir, s.cfg.DownloadsDir} {
		resolvedOther, e := filepath.EvalSymlinks(other)
		if e != nil {
			resolvedOther = filepath.Clean(other)
		}
		if overlap(resolved, resolvedOther) || overlap(resolvedOther, resolved) {
			return nil, problem("unsafe_roots", "Media, downloads and configuration must use separate folders.")
		}
	}
	if scan != nil && (scan.MediaRoot != s.cfg.MediaDir || scan.ResolvedRoot != resolved) {
		return nil, problem("source_changed", "The configured media root changed. Start a new scan before registering files.")
	}
	if e = ctx.Err(); e != nil {
		return nil, e
	}
	return os.OpenRoot(s.cfg.MediaDir)
}

// DiscoveryFolder is shared by scan creation and the advertised import roots.
// The built-in Anime library scans its own folder for movies and shows alike;
// other mixed collections discover the separate Movies and TV Shows leaves.
func DiscoveryFolder(l organization.Library, kind string) string {
	if l.Key == "anime" {
		return l.Folder
	}
	if l.Content == kind {
		return l.Folder
	}
	if l.Content == "mixed" {
		if kind == "movie" {
			return path.Join(l.Folder, "Movies")
		}
		if kind == "series" {
			return path.Join(l.Folder, "TV Shows")
		}
	}
	return ""
}

// scanRootFor finds the configured root that contains a discovered path. A
// multi-root scan records media-relative paths, so prefix checks must use the
// matching root rather than a comma-joined display value.
func scanRootFor(scan LibraryScan, relative string) (string, bool) {
	best := ""
	roots := scan.Roots
	if len(roots) == 0 && scan.Folder != "" {
		roots = []string{scan.Folder}
	}
	for _, root := range roots {
		root = strings.TrimSuffix(root, "/")
		if root == "" {
			continue
		}
		if relative == root || strings.HasPrefix(relative, root+"/") {
			if len(root) > len(best) {
				best = root
			}
		}
	}
	return best, best != ""
}

func (s *Service) StartLibraryScan(ctx context.Context, kind string, collection ...string) (LibraryScan, error) {
	return s.startLibraryScan(ctx, kind, false, "", collection...)
}

// overlappingScanRoots reports whether any library scan still queued or
// scanning covers one of the requested roots (or sits inside one).
func (s *Service) overlappingScanRoots(ctx context.Context, roots []string) (bool, error) {
	rows, e := s.db.QueryContext(ctx, `SELECT roots FROM library_scans WHERE state IN ('queued','scanning')`)
	if e != nil {
		return false, e
	}
	defer rows.Close()
	for rows.Next() {
		var raw string
		if e = rows.Scan(&raw); e != nil {
			return false, e
		}
		var existing []string
		if json.Unmarshal([]byte(raw), &existing) != nil {
			continue
		}
		for _, old := range existing {
			old = strings.TrimSuffix(old, "/")
			if old == "" {
				continue
			}
			for _, next := range roots {
				next = strings.TrimSuffix(next, "/")
				if next == old || strings.HasPrefix(next+"/", old+"/") || strings.HasPrefix(old+"/", next+"/") {
					return true, nil
				}
			}
		}
	}
	return false, rows.Err()
}
func (s *Service) StartLibraryScanWithMatching(ctx context.Context, kind, collection string, automatic bool) (LibraryScan, error) {
	return s.startLibraryScan(ctx, kind, automatic, "", collection)
}

// StartLibraryScanRoots scans every configured root when root is empty, or the
// one configured root selected by the administrator.
func (s *Service) StartLibraryScanRoots(ctx context.Context, kind, collection, root string, automatic bool) (LibraryScan, error) {
	return s.startLibraryScan(ctx, kind, automatic, root, collection)
}

func (s *Service) startLibraryScan(ctx context.Context, kind string, automatic bool, selectedRoot string, collection ...string) (LibraryScan, error) {
	defer organization.ReadMedia()()
	if e := organization.EnsureMediaAvailable(ctx, s.db); e != nil {
		return LibraryScan{}, e
	}
	if kind != "movie" && kind != "series" {
		return LibraryScan{}, problem("invalid_scan", "Choose movies or TV shows.")
	}
	root, e := s.existingRoot(ctx, nil)
	if e != nil {
		return LibraryScan{}, e
	}
	defer root.Close()
	prefs, e := organization.New(s.db, s.cfg).Get(ctx)
	if e != nil {
		return LibraryScan{}, e
	}
	key := "movies"
	if kind == "series" {
		key = "tv"
	}
	if len(collection) > 1 {
		return LibraryScan{}, problem("invalid_scan", "Choose one configured collection.")
	}
	if len(collection) == 1 && collection[0] != "" {
		key = collection[0]
	}
	var library organization.Library
	found := false
	for _, l := range prefs.Libraries {
		if l.Key == key {
			library, found = l, true
			break
		}
	}
	if !found {
		return LibraryScan{}, problem("invalid_scan", "Choose a configured collection compatible with movies or shows.")
	}
	if key == "anime" && kind != "series" {
		return LibraryScan{}, problem("invalid_scan", "The Anime collection is scanned for TV shows, not movies.")
	}
	if key != "anime" && library.Content != "mixed" && library.Content != kind {
		return LibraryScan{}, problem("invalid_scan", "Choose a configured collection compatible with movies or shows.")
	}
	configured, e := organization.New(s.db, s.cfg).EffectiveRoots(ctx, key, kind)
	if e != nil {
		return LibraryScan{}, e
	}
	roots := configured
	if selectedRoot != "" {
		selectedRoot = strings.TrimSpace(strings.ReplaceAll(selectedRoot, "\\", "/"))
		for len(selectedRoot) > 1 && strings.HasSuffix(selectedRoot, "/") {
			selectedRoot = strings.TrimSuffix(selectedRoot, "/")
		}
		roots = nil
		for _, candidate := range configured {
			if candidate == selectedRoot {
				roots = []string{candidate}
				break
			}
		}
		if len(roots) == 0 {
			return LibraryScan{}, problem("invalid_scan", "Choose one of this library's configured scan roots.")
		}
	}
	if len(roots) == 0 {
		return LibraryScan{}, problem("storage_unavailable", "This library has no scan roots. Add one in library roots first.")
	}
	for _, folder := range roots {
		if e = segments(root, folder, false); e != nil {
			return LibraryScan{}, problem("storage_unavailable", "Every selected library root must already exist inside the media root. Check its mount and library roots.")
		}
		dir, e := root.OpenRoot(folder)
		if e != nil {
			return LibraryScan{}, problem("storage_unavailable", "A selected library root cannot be read.")
		}
		dir.Close()
	}
	// Never start a second scan whose roots overlap a scan still queued or
	// scanning: two discovery walks over the same folders would race over the
	// same files and reservations.
	busy, e := s.overlappingScanRoots(ctx, roots)
	if e != nil {
		return LibraryScan{}, e
	}
	if busy {
		return LibraryScan{}, problem("scan_busy", "An existing scan over these folders is running. Wait for it to finish or cancel it before starting another scan.")
	}
	resolved, e := filepath.EvalSymlinks(s.cfg.MediaDir)
	if e != nil {
		return LibraryScan{}, e
	}
	display := strings.Join(roots, ", ")
	id := ID()
	now := time.Now().Unix()
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return LibraryScan{}, e
	}
	defer tx.Rollback()
	if e = organization.EnsureMediaAvailableTx(ctx, tx); e != nil {
		return LibraryScan{}, e
	}
	// Keep bounded history without deleting pending registrations or registered files.
	var count int
	if e = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM library_scans`).Scan(&count); e != nil {
		return LibraryScan{}, e
	}
	if count >= 20 {
		return LibraryScan{}, problem("scan_history_full", "The scan history is full. Remove a finished scan from the review list before starting another.")
	}
	encodedRoots, e := json.Marshal(roots)
	if e != nil {
		return LibraryScan{}, e
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO library_scans(id,kind,media_root,resolved_root,folder,roots,state,created_at,updated_at) VALUES(?,?,?,?,?,?,'queued',?,?)`, id, kind, s.cfg.MediaDir, resolved, display, string(encodedRoots), now, now); e != nil {
		return LibraryScan{}, e
	}
	for _, folder := range roots {
		if _, e = tx.ExecContext(ctx, `INSERT INTO library_scan_dirs(scan_id,relative_path) VALUES(?,?)`, id, folder); e != nil {
			return LibraryScan{}, e
		}
	}
	if automatic {
		category := "standard"
		if key == "anime" {
			category = "anime"
		}
		if _, e = tx.ExecContext(ctx, `INSERT INTO library_match_jobs(scan_id,state,category,message,created_at,updated_at) VALUES(?,'pending',?,'Waiting for discovery to finish.',?,?)`, id, category, now, now); e != nil {
			return LibraryScan{}, e
		}
	}
	if e = tx.Commit(); e != nil {
		return LibraryScan{}, e
	}
	return s.LibraryScan(ctx, id)
}
func (s *Service) CancelLibraryScan(ctx context.Context, id string) error {
	res, e := s.db.ExecContext(ctx, `UPDATE library_scans SET state='cancelled',message='Discovery stopped. Reviewed registrations continue independently.',lease_owner='',lease_until=0,updated_at=unixepoch() WHERE id=? AND state IN ('queued','scanning')`, id)
	if e != nil {
		return e
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return problem("scan_busy", "This scan is no longer running. Reload its status.")
	}
	return s.CancelAutomaticMatching(ctx, id)
}
func (s *Service) RemoveLibraryScan(ctx context.Context, id string) error {
	defer organization.ReadMedia()()
	if e := organization.EnsureMediaAvailable(ctx, s.db); e != nil {
		return e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = organization.EnsureMediaAvailableTx(ctx, tx); e != nil {
		return e
	}
	var active int
	if e = tx.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM library_scans WHERE id=? AND (state IN ('queued','scanning') OR lease_until>=unixepoch()))+(SELECT COUNT(*) FROM library_scan_files WHERE scan_id=? AND (state IN ('queued','verifying') OR deletion_pending<>0 OR lease_until>=unixepoch()))+(SELECT COUNT(*) FROM library_match_jobs WHERE scan_id=? AND (state IN ('pending','running','waiting') OR lease_until>=unixepoch()))`, id, id, id).Scan(&active); e != nil {
		return e
	}
	if active > 0 {
		return problem("scan_busy", "Wait for active discovery and file verification before removing this scan.")
	}
	res, e := tx.ExecContext(ctx, `DELETE FROM library_scans WHERE id=?`, id)
	if e != nil {
		return e
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return sql.ErrNoRows
	}
	return tx.Commit()
}

type DiscoveredFile struct {
	ID               string   `json:"id"`
	ScanID           string   `json:"scan_id"`
	Path             string   `json:"path"`
	FullPath         string   `json:"full_path"`
	Hint             string   `json:"hint"`
	Size             int64    `json:"size_bytes"`
	Mtime            int64    `json:"mtime"`
	State            string   `json:"state"`
	MediaID          *int64   `json:"media_id"`
	MediaFileID      *int64   `json:"media_file_id"`
	Message          string   `json:"message"`
	ProposedIdentity string   `json:"proposed_identity"`
	Destination      string   `json:"destination"`
	PlannedOperation string   `json:"planned_operation"`
	MatchEvidence    []string `json:"match_evidence"`
	Duplicate        bool     `json:"duplicate,omitempty"`
	DeletionPending  bool     `json:"deletion_pending,omitempty"`
	targets          []TVTarget
	owner            string
	identity         string
	allowVersions    bool
	deletionPending  int
	deletionStage    string
	deletionKeepID   string
	deletionEpisode  int64
}

const discoveredColumns = `id,scan_id,relative_path,size_bytes,mtime,state,media_id,media_file_id,message,targets,lease_owner,file_identity,allow_versions,deletion_pending,deletion_stage,deletion_keep_id,deletion_episode_id`

func scanDiscovered(row scanner) (DiscoveredFile, error) {
	var f DiscoveredFile
	var targets string
	e := row.Scan(&f.ID, &f.ScanID, &f.Path, &f.Size, &f.Mtime, &f.State, &f.MediaID, &f.MediaFileID, &f.Message, &targets, &f.owner, &f.identity, &f.allowVersions, &f.deletionPending, &f.deletionStage, &f.deletionKeepID, &f.deletionEpisode)
	f.DeletionPending = f.deletionPending != 0
	if e == nil {
		e = json.Unmarshal([]byte(targets), &f.targets)
	}
	return f, e
}

var hintYear = regexp.MustCompile(`\b(?:19|20)[0-9]{2}\b`)
var hintQuality = regexp.MustCompile(`(?i)\b(?:2160p|1080p|720p|480p|bluray|bdrip|webrip|web-dl|x264|x265|h264|h265)\b`)

func discoveryHint(name, kind string) string {
	base := strings.TrimSuffix(path.Base(name), path.Ext(name))
	if kind == "series" {
		if _, _, start, _, ok := quality.EpisodeSpan(base); ok {
			base = base[:start]
		}
	}
	if i := hintYear.FindStringIndex(base); i != nil {
		base = base[:i[0]]
	} else if i := hintQuality.FindStringIndex(base); i != nil {
		base = base[:i[0]]
	}
	base = strings.NewReplacer(".", " ", "_", " ", "(", " ", ")", " ").Replace(base)
	base = strings.TrimRight(strings.Join(strings.Fields(base), " "), " -–—")
	if base == "" {
		base = path.Base(path.Dir(name))
	}
	if len(base) > 200 {
		base = strings.TrimRight(base[:200], " -–—")
	}
	return base
}

type ImportReviewCounts struct {
	Ready         int `json:"ready"`
	NeedsDecision int `json:"needs_decision"`
	Skipped       int `json:"skipped"`
}

type DiscoveredPage struct {
	Items  []DiscoveredFile   `json:"items"`
	Page   int                `json:"page"`
	Total  int                `json:"total"`
	Limit  int                `json:"limit"`
	Scan   LibraryScan        `json:"scan"`
	Review ImportReviewCounts `json:"review"`
}

func (s *Service) DiscoveredFiles(ctx context.Context, id string, page int, state string) (DiscoveredPage, error) {
	out := DiscoveredPage{Items: []DiscoveredFile{}, Page: page, Limit: 50}
	scan, e := s.LibraryScan(ctx, id)
	out.Scan = scan
	if e != nil {
		return out, e
	}
	if page < 1 || page > 100000 || (state != "" && state != "review" && state != "matched" && state != "registered" && state != "blocked" && state != "skipped") {
		return out, problem("invalid_scan", "Choose a valid scan page and filter.")
	}
	condition := `scan_id=?`
	args := []any{id}
	ready := `EXISTS(SELECT 1 FROM library_match_candidates c WHERE c.file_id=library_scan_files.id AND c.state='ready')`
	if e = s.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(state='review' AND `+ready+`),0),COALESCE(SUM(state='blocked' OR (state='review' AND NOT `+ready+`)),0),COALESCE(SUM(state='skipped'),0) FROM library_scan_files WHERE scan_id=?`, id).Scan(&out.Review.Ready, &out.Review.NeedsDecision, &out.Review.Skipped); e != nil {
		return out, e
	}
	if state == "matched" {
		condition += ` AND state='review' AND ` + ready
	} else if state == "review" {
		condition += ` AND state='review' AND NOT ` + ready
	} else if state != "" {
		condition += ` AND state=?`
		args = append(args, state)
	}
	if e = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM library_scan_files WHERE `+condition, args...).Scan(&out.Total); e != nil {
		return out, e
	}
	args = append(args, (page-1)*50)
	columns := strings.Replace(discoveredColumns, ",state,", ",CASE WHEN state='review' AND "+ready+" THEN 'matched' ELSE state END,", 1)
	order := `relative_path`
	if state == "" {
		// The unfiltered review is an exceptions queue. Registration in place and
		// skipped files remain available below the rows that need an owner.
		order = `CASE WHEN state='blocked' THEN 0 WHEN state='review' AND NOT ` + ready + ` THEN 1 WHEN state='review' THEN 2 WHEN state IN ('queued','verifying') THEN 3 WHEN state='registered' THEN 4 ELSE 5 END,relative_path`
	}
	rows, e := s.db.QueryContext(ctx, `SELECT `+columns+` FROM library_scan_files WHERE `+condition+` ORDER BY `+order+` LIMIT 50 OFFSET ?`, args...)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		f, e := scanDiscovered(rows)
		if e != nil {
			return out, e
		}
		if _, e = safeRelative(f.Path); e != nil {
			return out, e
		}
		f.FullPath = filepath.Join(scan.MediaRoot, filepath.FromSlash(f.Path))
		f.Hint = discoveryHint(f.Path, scan.Kind)
		if e = s.decorateDiscoveredReview(ctx, &f); e != nil {
			return out, e
		}
		out.Items = append(out.Items, f)
	}
	return out, rows.Err()
}

// decorateDiscoveredReview is a read-only projection over the durable scan and
// match snapshots. Registration remains independent of organization: its
// destination is the discovered file itself and no rename, move or retag is
// implied by presenting a proposed catalog identity.
func (s *Service) decorateDiscoveredReview(ctx context.Context, f *DiscoveredFile) error {
	f.Destination = f.FullPath
	f.MatchEvidence = []string{}
	if f.Hint != "" {
		f.MatchEvidence = append(f.MatchEvidence, "Filename hint (supporting evidence): "+f.Hint)
	}
	var raw, candidateMessage, candidateState string
	var candidate automaticCandidate
	err := s.db.QueryRowContext(ctx, `SELECT payload,message,state FROM library_match_candidates WHERE file_id=?`, f.ID).Scan(&raw, &candidateMessage, &candidateState)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	hasCandidate := err == nil && json.Unmarshal([]byte(raw), &candidate) == nil && candidate.Snapshot.Choice.FileID == f.ID
	f.Duplicate = f.State == "review" && candidateState == "review" && hasCandidate && len(candidate.DuplicateKeys) > 0
	title := ""
	targets := f.targets
	if hasCandidate {
		title = candidate.Snapshot.Title
		if len(targets) == 0 {
			targets = candidate.Snapshot.EpisodeSnapshot
		}
		if candidate.Note != "" {
			f.MatchEvidence = append(f.MatchEvidence, candidate.Note)
		}
	}
	if title == "" && f.MediaID != nil {
		if err = s.db.QueryRowContext(ctx, `SELECT title FROM media_items WHERE id=?`, *f.MediaID).Scan(&title); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	if title == "" {
		f.ProposedIdentity = "Unconfirmed filename hint: " + f.Hint
	} else {
		f.ProposedIdentity = title
	}
	if len(targets) > 0 {
		labels := make([]string, 0, len(targets))
		for _, target := range targets {
			labels = append(labels, fmt.Sprintf("S%02dE%02d", target.Season, target.Number))
		}
		f.ProposedIdentity += " — " + strings.Join(labels, ", ")
	}
	if candidateMessage != "" && candidateMessage != f.Message {
		f.MatchEvidence = append(f.MatchEvidence, candidateMessage)
	}
	if f.Message != "" {
		f.MatchEvidence = append(f.MatchEvidence, f.Message)
	}
	if f.deletionPending != 0 {
		f.PlannedOperation = "Permanent deletion is pending after duplicate review. The selected version is preserved."
		f.MatchEvidence = append(f.MatchEvidence, "The exact source identity and staged path are journaled for recovery.")
		return nil
	}
	switch f.State {
	case "registered":
		f.PlannedOperation = "Registered in place; no rename, move or retag was performed."
		f.MatchEvidence = append(f.MatchEvidence, "Persisted mapping and verified file identity.")
	case "queued", "verifying":
		f.PlannedOperation = "Verify and register in place; do not rename, move or retag."
		f.MatchEvidence = append(f.MatchEvidence, "Saved catalog mapping and canonical episode snapshot; file identity is rechecked before registration.")
	case "skipped":
		f.PlannedOperation = "Skipped; the file is unchanged and remains outside the library."
	case "blocked":
		f.PlannedOperation = "No file operation until the exception is reviewed and resolved."
	default:
		if hasCandidate {
			f.PlannedOperation = "Verify and register in place; do not rename, move or retag."
			f.MatchEvidence = append(f.MatchEvidence, "Saved catalog mapping and canonical episode snapshot; file identity is rechecked before registration.")
		} else {
			f.PlannedOperation = "After confirmation, verify and register in place; rename, move and retag remain separate choices."
		}
	}
	return nil
}

func (s *Service) SkipDiscovered(ctx context.Context, id string) error {
	// Cancellation takes the exclusive media gate internally. Ordinary skips
	// retain the existing read-side media behavior.
	if handled, e := s.cancelDuplicateDeletion(ctx, id); handled || e != nil {
		return e
	}
	defer organization.ReadMedia()()
	if e := organization.EnsureMediaAvailable(ctx, s.db); e != nil {
		return e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = organization.EnsureMediaAvailableTx(ctx, tx); e != nil {
		return e
	}
	res, e := tx.ExecContext(ctx, `UPDATE library_scan_files SET state='skipped',message='Skipped during review.',updated_at=unixepoch() WHERE id=? AND state IN ('review','blocked') AND deletion_pending=0 AND lease_until<unixepoch()`, id)
	if e != nil {
		return e
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return problem("scan_busy", "Only unregistered files awaiting review can be skipped.")
	}
	return tx.Commit()
}

type ExistingRegistration struct {
	MediaID  int64   `json:"media_id"`
	Episodes []int64 `json:"episode_ids"`
	Reviewed bool    `json:"reviewed"`
	// AllowVersions is set only by the explicit duplicate-resolution endpoint.
	// It is deliberately not accepted by the ordinary public registration API.
	AllowVersions bool `json:"-"`
}

func (s *Service) RegisterDiscovered(ctx context.Context, id string, in ExistingRegistration) error {
	defer organization.ReadMedia()()
	if e := organization.EnsureMediaAvailable(ctx, s.db); e != nil {
		return e
	}
	if !in.Reviewed || in.MediaID < 1 || len(in.Episodes) > 20 {
		return problem("invalid_mapping", "Review the title and episode match before adding this file.")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = organization.EnsureMediaAvailableTx(ctx, tx); e != nil {
		return e
	}
	if e = s.registerDiscoveredTx(ctx, tx, id, in, false); e != nil {
		return e
	}
	return tx.Commit()
}
func (s *Service) registerDiscoveredTx(ctx context.Context, tx *sql.Tx, id string, in ExistingRegistration, dryRun bool) error {
	if !in.Reviewed || in.MediaID < 1 || len(in.Episodes) > 20 {
		return mappingError()
	}
	return s.queueExistingRegistrationTx(ctx, tx, id, in, dryRun)
}

// Called only after manual review or registerAutomaticCandidate's fenced proof.
func (s *Service) queueExistingRegistrationTx(ctx context.Context, tx *sql.Tx, id string, in ExistingRegistration, dryRun bool) error {
	if in.MediaID < 1 || len(in.Episodes) > 20 {
		return mappingError()
	}
	f, e := scanDiscovered(tx.QueryRowContext(ctx, `SELECT `+discoveredColumns+` FROM library_scan_files WHERE id=?`, id))
	if e != nil {
		return e
	}
	if f.State == "registered" {
		same := f.MediaID != nil && *f.MediaID == in.MediaID && len(f.targets) == len(in.Episodes)
		ids := map[int64]bool{}
		for _, id := range in.Episodes {
			ids[id] = true
		}
		if len(ids) != len(in.Episodes) {
			same = false
		}
		for _, t := range f.targets {
			if !ids[t.EpisodeID] {
				same = false
			}
		}
		if same {
			return nil
		}
		return problem("duplicate_file", "This file is already registered with a different match.")
	}
	if f.State != "review" && f.State != "blocked" {
		return problem("scan_busy", "This file is already queued, skipped or being verified.")
	}
	var kind, targetKind string
	if e = tx.QueryRowContext(ctx, `SELECT kind FROM library_scans WHERE id=?`, f.ScanID).Scan(&kind); e != nil {
		return e
	}
	if e = tx.QueryRowContext(ctx, `SELECT kind FROM media_items WHERE id=?`, in.MediaID).Scan(&targetKind); e != nil {
		return e
	}
	if kind != targetKind {
		return problem("invalid_mapping", "Choose a catalog title of the same type as this scan.")
	}
	targets := []TVTarget{}
	seen := map[int64]bool{}
	for _, id := range in.Episodes {
		if seen[id] {
			return mappingError()
		}
		seen[id] = true
		var t TVTarget
		if e = tx.QueryRowContext(ctx, `SELECT e.id,e.tmdb_id,s.number,e.number,e.title FROM episodes e JOIN seasons s ON s.id=e.season_id WHERE e.id=? AND s.series_id=? AND s.loaded_at<>''`, id, in.MediaID).Scan(&t.EpisodeID, &t.TMDbID, &t.Season, &t.Number, &t.Title); e != nil {
			return problem("invalid_mapping", "Load the selected show's season metadata and choose its episodes.")
		}
		targets = append(targets, t)
	}
	sort.Slice(targets, func(i, j int) bool {
		if targets[i].Season != targets[j].Season {
			return targets[i].Season < targets[j].Season
		}
		return targets[i].Number < targets[j].Number
	})
	if (kind == "movie" && len(targets) != 0) || (kind == "series" && len(targets) == 0) {
		return mappingError()
	}
	for n, t := range targets {
		if n > 0 && (t.Season != targets[0].Season || t.Number != targets[n-1].Number+1) {
			return problem("invalid_mapping", "One file can cover consecutive episodes from one season, up to 20 episodes.")
		}
	}
	if e = existingTargetFree(ctx, tx, in.MediaID, kind, targets, in.AllowVersions); e != nil {
		return e
	}
	payload, e := json.Marshal(targets)
	if e != nil {
		return e
	}
	if dryRun {
		return nil
	}
	res, e := tx.ExecContext(ctx, `UPDATE library_scan_files SET state='queued',media_id=?,targets=?,allow_versions=?,message='Waiting for file verification.',updated_at=unixepoch() WHERE id=? AND state IN ('review','blocked') AND deletion_pending=0 AND lease_until<unixepoch()`, in.MediaID, string(payload), boolInt(in.AllowVersions), id)
	if e != nil {
		return e
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return problem("scan_busy", "The file is still finishing a step. Reload and try again.")
	}
	return nil
}
func existingTargetFree(ctx context.Context, tx *sql.Tx, id int64, kind string, targets []TVTarget, allowVersions bool) error {
	var count int
	if kind == "movie" {
		// Registering an existing version never replaces files or changes download
		// destinations. Path ownership is rechecked by the registration worker.
		// YouTube still reserves the whole movie and has no version selector.
		if e := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM youtube_jobs WHERE media_id=? AND target_kind='movie' AND state NOT IN ('completed','cancelled','failed')`, id).Scan(&count); e != nil {
			return e
		}
		if count > 0 {
			return problem("movie_busy", "This movie has an active YouTube acquisition. Finish or cancel it before registering another version.")
		}
		return nil
	}
	for _, t := range targets {
		if e := validateTVTarget(ctx, tx, id, t); e != nil {
			return e
		}
		if e := tx.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM episode_downloads WHERE episode_id=?)+(SELECT COUNT(*) FROM youtube_jobs WHERE episode_id=? AND target_kind='episode' AND state NOT IN ('completed','cancelled','failed'))`, t.EpisodeID, t.EpisodeID).Scan(&count); e != nil {
			return e
		}
		if count > 0 {
			return problem("episode_busy", "An episode is reserved by an active download. Finish or cancel it before registering another version.")
		}
		if !allowVersions {
			// A registration whose file the reconciler marked missing no longer
			// occupies the episode: the file is not on disk at its registered
			// path, so an existing-file registration may replace it. The stale
			// row stays as the last known location until duplicate review or a
			// successful import resolves it.
			if e := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM episode_files ef JOIN media_files mf ON mf.id=ef.media_file_id WHERE ef.episode_id=? AND mf.missing_at IS NULL`, t.EpisodeID).Scan(&count); e != nil {
				return e
			}
			if count > 0 {
				return problem("episode_busy", "This episode already has a registered file. Use duplicate review to keep another version or choose a different episode.")
			}
		}
	}
	return nil
}

func (s *Service) ImportCatalog(ctx context.Context, kind, query string) ([]library.Item, error) {
	if (kind != "movie" && kind != "series") || len(query) > 200 {
		return nil, problem("invalid_search", "Choose a media type and a title search of up to 200 characters.")
	}
	rows, e := s.db.QueryContext(ctx, `SELECT id FROM media_items WHERE kind=? AND (?='' OR instr(lower(title),lower(?))>0) ORDER BY title,id LIMIT 20`, kind, strings.TrimSpace(query), strings.TrimSpace(query))
	if e != nil {
		return nil, e
	}
	ids := []int64{}
	for rows.Next() {
		var id int64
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
	out := []library.Item{}
	for _, id := range ids {
		item, e := library.New(s.db).Item(ctx, id)
		if e != nil {
			return nil, e
		}
		out = append(out, item)
	}
	return out, nil
}

func registeredMessage(e error) string {
	var p *Error
	if errors.As(e, &p) {
		return p.Message
	}
	return "This file could not be registered. Check media access and retry from review."
}
