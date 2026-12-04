package organization

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// The episode-file removal (internal/transfer stageMediaRemoval) renames the
// library copy beside itself before its removal transaction commits. A crash
// between that rename and the commit leaves the catalog referencing a path
// whose content lives only under a `.reelscarey-removing-<ns>` neighbour
// name; the in-process restore and its Activity journal ran with the process
// that crashed, so no durable warning exists (NEW-B1). The sweep below
// re-derives the state from the filesystem and the catalog at startup.
const (
	stagedRemovalSuffix   = ".reelscarey-removing-"
	stagedRemovalGrace    = 5 * time.Minute
	stagedRemovalRepaired = "staged removal reconciled at startup"
	stagedRemovalOrphan   = "orphaned staged copy; delete manually"
	stagedRemovalLeft     = "leftover staged copy; review its location"
)

// RecoverStagedRemovals reconciles every staging copy an interrupted
// episode-file removal left inside the media root. The in-process restore
// path covers failures the process survived; this sweep covers the crash
// windows it cannot see:
//   - original path missing on disk and registered to a media_files row:
//     the removal transaction never committed, so the staged copy is the
//     file's only content — rename it back and journal the reconciliation;
//   - original path missing on disk and unregistered: the commit landed but
//     the post-commit cleanup did not — journal the orphan for manual
//     deletion; content is never auto-deleted (NEW-B2);
//   - original path present on disk: a leftover copy beside a live file —
//     journal its location and leave both untouched.
//
// Staged copies younger than the grace period are ignored entirely: an
// in-flight removal stages inside an open transaction and restores itself
// on failure, so a fresh staging name is not evidence of a crash.
func (s *Service) RecoverStagedRemovals(ctx context.Context) error {
	root, _, err := s.openRoot("")
	if err != nil {
		return err
	}
	defer root.Close()
	return s.sweepStagedRemovals(ctx, root, ".", 0)
}

func (s *Service) sweepStagedRemovals(ctx context.Context, root *os.Root, dir string, depth int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if depth > 20 {
		return nil
	}
	f, err := root.Open(filepath.FromSlash(dir))
	if err != nil {
		return err
	}
	entries, err := f.ReadDir(-1)
	f.Close()
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := entry.Name()
		child := path.Join(dir, name)
		if entry.IsDir() {
			if strings.HasPrefix(name, ".") {
				continue
			}
			if err := s.sweepStagedRemovals(ctx, root, child, depth+1); err != nil {
				return err
			}
			continue
		}
		if !entry.Type().IsRegular() {
			continue
		}
		idx := strings.LastIndex(name, stagedRemovalSuffix)
		if idx < 1 {
			continue
		}
		ns, err := strconv.ParseInt(name[idx+len(stagedRemovalSuffix):], 10, 64)
		if err != nil || ns <= 0 {
			continue
		}
		if time.Since(time.Unix(0, ns)) < stagedRemovalGrace {
			continue
		}
		original := path.Join(dir, name[:idx])
		s.reconcileStagedRemoval(ctx, root, original, child)
	}
	return nil
}

// The in-place Matroska metadata edits (title, track fields, disabled tracks)
// write the registered file through mkvpropedit before the plan saves its
// "prepared" phase, so a crash in that window leaves a modified library file
// under a plan that still says "planned". The journal stage holds a bounded
// copy of the original header; the sweep below restores it and re-verifies the
// reviewed original before anything may call the plan safe.
const (
	titleRecoveryRepaired = "interrupted in-place metadata edit repaired from its header backup"
	titleRecoveryUnsafe   = "interrupted in-place metadata edit could not be repaired; check the file before retrying"
)

// interruptedTitleEdit reports whether a durable snapshot describes a
// metadata-only plan whose in-place header edit may have started. The edit
// path writes the original bytes and only then records InPlace, so a plan
// that is still "planned" while a stage exists is the crash window.
func interruptedTitleEdit(p *Plan) bool {
	r := p.Replacement
	return r != nil && r.MetadataOnly && !r.InPlace && p.Phase == "planned" && r.TagStage != ""
}

// journalTitleEditRecovery records the sweep outcome as an Activity event,
// deduplicated on (object_id, state) so a file awaiting review produces one
// event per startup rather than one per attempt.
func (s *Service) journalTitleEditRecovery(ctx context.Context, p *Plan, state, message string) {
	_, _ = s.db.ExecContext(context.WithoutCancel(ctx), `INSERT INTO activity_events(occurred_at,kind,object_id,title,state)
		SELECT unixepoch(),'organization',?,?,?
		WHERE NOT EXISTS (SELECT 1 FROM activity_events WHERE kind='organization' AND object_id=? AND state=?)`,
		p.ID, message, state, p.ID, state)
}

// blockInterruptedTitleEdit keeps an unrepaired edit out of the worker queue.
// The plan keeps its "planned" phase, which holds the library-wide unsafe
// fence until an operator reviews the file, and the message says why.
func (s *Service) blockInterruptedTitleEdit(ctx context.Context, p *Plan) {
	_, _ = s.db.ExecContext(context.WithoutCancel(ctx), `UPDATE organization_plans SET state='failed',message=?,updated_at=unixepoch() WHERE id=? AND state IN ('queued','running')`,
		"An in-place metadata edit was interrupted and its saved header backup could not be restored. Check the file before retrying.", p.ID)
}

// recoverInterruptedTitleEdit repairs a registered Matroska file whose
// in-place metadata edit was interrupted before the plan saved "prepared".
// The header backup is restored first and the reviewed original is then fully
// re-verified; it reports whether the registered file is the reviewed original
// again. The restore only runs while the path still holds the interrupted
// edit's own post-edit state, so bytes another writer changed after the crash
// are never overwritten. A failure is journaled and reports false so the
// caller keeps the unsafe fence instead of accepting a modified file. Caller
// holds the media gate.
func (s *Service) recoverInterruptedTitleEdit(ctx context.Context, root *os.Root, p *Plan) bool {
	r := p.Replacement
	limit := r.Original.Size
	if limit > titleHeaderBackupBytes {
		limit = titleHeaderBackupBytes
	}
	if limit <= 0 {
		s.journalTitleEditRecovery(ctx, p, titleRecoveryUnsafe, "The registered file has no saved content to compare against.")
		return false
	}
	// The header backup is written before mkvpropedit runs. Without a saved
	// output row and a complete backup copy the edit never started, so the
	// reviewed original only has to still match its recorded facts.
	var saved string
	e := s.db.QueryRowContext(ctx, `SELECT identity FROM organization_outputs WHERE plan_id=? AND destination=? AND identity<>''`, p.ID, r.TagStage).Scan(&saved)
	if errors.Is(e, sql.ErrNoRows) {
		return checkSource(context.WithoutCancel(ctx), root, r.Original, false) == nil
	}
	if e != nil {
		s.journalTitleEditRecovery(ctx, p, titleRecoveryUnsafe, "The saved header backup could not be looked up.")
		return false
	}
	stage, e := root.OpenFile(filepath.FromSlash(r.TagStage), os.O_RDWR, 0)
	if e != nil {
		// The backup is recorded but gone, so only a full comparison can tell
		// whether the registered file still holds its reviewed bytes.
		if checkSource(ctx, root, r.Original, true) == nil {
			s.journalTitleEditRecovery(ctx, p, titleRecoveryRepaired, "The interrupted edit left the registered file unchanged.")
			return true
		}
		s.journalTitleEditRecovery(ctx, p, titleRecoveryUnsafe, "The saved header backup is missing and the registered file no longer matches the reviewed original.")
		return false
	}
	defer stage.Close()
	info, e := stage.Stat()
	if e != nil {
		s.journalTitleEditRecovery(ctx, p, titleRecoveryUnsafe, "The saved header backup could not be inspected.")
		return false
	}
	if info.Size() != limit {
		// The backup copy did not finish, so mkvpropedit never ran.
		return checkSource(context.WithoutCancel(ctx), root, r.Original, false) == nil
	}
	actual, e := identity(stage)
	if e != nil || actual != saved {
		s.journalTitleEditRecovery(ctx, p, titleRecoveryUnsafe, "The saved header backup was replaced; it was not used to restore the file.")
		return false
	}
	current, e := inspect(root, r.Original.Source)
	if e != nil {
		s.journalTitleEditRecovery(ctx, p, titleRecoveryUnsafe, "The registered file could not be inspected for its header backup.")
		return false
	}
	if current.Identity != r.Original.Identity {
		s.journalTitleEditRecovery(ctx, p, titleRecoveryUnsafe, "The registered path no longer names the reviewed file; the header backup was not applied.")
		return false
	}
	// A crash after the restore but before the next step left the reviewed
	// original in place: nothing has to be written, and nothing may be.
	if current.Size == r.Original.Size && current.Mtime == r.Original.Mtime {
		if e = checkSource(ctx, root, r.Original, true); e == nil {
			s.journalTitleEditRecovery(ctx, p, titleRecoveryRepaired, "The interrupted edit left the registered file unchanged.")
			return true
		}
	}
	// The restore overwrites registered bytes, so it may only run while the
	// path still holds the interrupted edit's own output. A file another
	// writer changed after the crash is never repaired from the backup.
	if e = s.checkTitleRestoreTarget(ctx, root, r); e != nil {
		s.journalTitleEditRecovery(ctx, p, titleRecoveryUnsafe, "The registered file is no longer the interrupted edit's own output; the header backup was not applied: "+e.Error())
		return false
	}
	if e = s.restoreTitleHeader(ctx, root, stage, r); e != nil {
		s.journalTitleEditRecovery(ctx, p, titleRecoveryUnsafe, "The saved header backup could not be restored: "+e.Error())
		return false
	}
	if e = checkSource(ctx, root, r.Original, true); e != nil {
		s.journalTitleEditRecovery(ctx, p, titleRecoveryUnsafe, "The restored file does not match the reviewed original: "+e.Error())
		return false
	}
	s.journalTitleEditRecovery(ctx, p, titleRecoveryRepaired, "A crash interrupted an in-place metadata edit; the reviewed original was restored from its header backup.")
	return true
}

// RecoverInterruptedTitleEdits repairs every registered file whose in-place
// Matroska metadata edit was interrupted before the plan saved "prepared", so
// a resumed plan re-runs against the reviewed original instead of failing on
// changed bytes, and a failed plan is never called safe while its file still
// differs. Plans whose repair fails are kept out of the queue with the
// library-wide unsafe fence held for review.
func (s *Service) RecoverInterruptedTitleEdits(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT snapshot,state FROM organization_plans
		WHERE json_extract(snapshot,'$.phase')='planned'
		  AND json_extract(snapshot,'$.replacement.metadata_only')=1`)
	if err != nil {
		return err
	}
	var plans []Plan
	for rows.Next() {
		var raw, state string
		if err = rows.Scan(&raw, &state); err != nil {
			rows.Close()
			return err
		}
		var p Plan
		if json.Unmarshal([]byte(raw), &p) != nil || !interruptedTitleEdit(&p) {
			continue
		}
		// The durable state column is authoritative: Apply records "queued" in
		// the row without rewriting the snapshot, so the embedded copy can
		// still say "review" for a plan that already started. Matches readPlan.
		p.State = state
		plans = append(plans, p)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for i := range plans {
		if err = ctx.Err(); err != nil {
			return err
		}
		p := &plans[i]
		if p.State != "queued" && p.State != "running" {
			continue
		}
		root, _, e := s.openRoot(p.Root)
		if e != nil || !s.recoverInterruptedTitleEdit(ctx, root, p) {
			if root != nil {
				root.Close()
			}
			s.blockInterruptedTitleEdit(ctx, p)
			continue
		}
		root.Close()
	}
	return nil
}

// reconcileStagedRemoval applies the three-case repair and journals the
// outcome as an Activity event. The journal insert is deduplicated on
// (object_id, state) so a leftover an operator has not yet resolved
// produces one event per state instead of one per startup.
func (s *Service) reconcileStagedRemoval(ctx context.Context, root *os.Root, original, staged string) {
	journal := func(objectID, message, state string) {
		_, _ = s.db.ExecContext(context.WithoutCancel(ctx), `INSERT INTO activity_events(occurred_at,kind,object_id,title,state)
			SELECT unixepoch(),'title',?,?,? WHERE NOT EXISTS (SELECT 1 FROM activity_events WHERE kind='title' AND object_id=? AND state=?)`,
			objectID, message, state, objectID, state)
	}
	exists, err := existsFolded(root, original)
	if err != nil {
		journal(staged, "A staged removal copy could not be checked against its original path ("+err.Error()+").", stagedRemovalLeft)
		return
	}
	if exists {
		journal(staged, "A staged removal copy remains beside a live file at "+original+". Delete the staged copy or restore it manually, then rescan.", stagedRemovalLeft)
		return
	}
	var registered int
	var stored string
	if err = s.db.QueryRowContext(ctx, `SELECT COUNT(*),COALESCE(sha256,'') FROM media_files WHERE relative_path=? COLLATE NOCASE`, original).Scan(&registered, &stored); err != nil {
		journal(staged, "A staged removal copy could not be checked against the catalog ("+err.Error()+").", stagedRemovalLeft)
		return
	}
	if registered == 0 {
		journal(staged, "An orphaned staged removal copy remains at "+staged+" after its removal committed. The catalog no longer references it; delete the file manually.", stagedRemovalOrphan)
		return
	}
	// The removal never committed: the catalog still references the original
	// path and the staged copy is its only content. Renaming it back is
	// irreversible and trusts the staged file, so verify its digest against
	// the registered row's stored sha256 first; anything that cannot be
	// verified is never restored and stays for manual review instead.
	stagedFile, err := root.Open(filepath.FromSlash(staged))
	if err != nil {
		journal(staged, "The staged removal copy at "+staged+" could not be read for its registered path "+original+" ("+err.Error()+"). Restore or delete it manually, then rescan.", stagedRemovalLeft)
		return
	}
	actual, hashErr := hash(ctx, stagedFile)
	stagedFile.Close()
	if hashErr != nil {
		journal(staged, "The staged removal copy at "+staged+" could not be hashed for its registered path "+original+" ("+hashErr.Error()+"). Restore or delete it manually, then rescan.", stagedRemovalLeft)
		return
	}
	if stored == "" || actual != stored {
		journal(staged, "The staged removal copy at "+staged+" does not match the registered checksum of "+original+"; it was not restored. Restore or delete it manually, then rescan.", stagedRemovalLeft)
		return
	}
	// Re-check the original path after hashing: a removal that started after
	// this sweep began but before the hash finished could still be in flight,
	// and renaming the staged copy back now would race that removal's commit
	// (NEW-V4-1). If the original appeared while we were hashing, leave the
	// staged copy alone and journal it for manual review instead.
	if appeared, err := existsFolded(root, original); err == nil && appeared {
		journal(staged, "The staged removal copy at "+staged+" was left in place because "+original+" reappeared while its content was being verified. Review the staged copy, then rescan.", stagedRemovalLeft)
		return
	}
	// The staged copy is verified registered content: rename it back.
	if err = root.Rename(filepath.FromSlash(staged), filepath.FromSlash(original)); err != nil {
		journal(staged, "The staged removal copy at "+staged+" could not be restored to its registered path "+original+" ("+err.Error()+"). Restore or delete it manually, then rescan.", stagedRemovalLeft)
		return
	}
	journal(original, "The staged removal copy of "+original+" was restored to its registered path after an interrupted removal.", stagedRemovalRepaired)
}
