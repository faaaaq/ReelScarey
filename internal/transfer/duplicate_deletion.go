package transfer

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/faaaaq/ReelScarey/internal/organization"
)

// processDuplicateDeletion resumes one journaled duplicate decision. Pending 1
// stages the original, pending 2 removes the staged copy, and pending 3 restores
// it after cancellation. Deletion is eligible only after the selected keeper is
// successfully registered; a keeper that fails verification never sacrifices
// the remaining candidates.
func (s *Service) processDuplicateDeletion(ctx context.Context) (bool, error) {
	defer organization.WriteMedia()()
	if err := organization.EnsureMediaAvailable(ctx, s.db); err != nil {
		return false, err
	}
	if err := s.requeueFailedDuplicateKeepers(ctx); err != nil {
		return true, err
	}
	owner := ID()
	now := time.Now().Unix()
	var id string
	ready := `deletion_pending=3 OR (deletion_pending IN (1,2) AND EXISTS(
		SELECT 1 FROM library_scan_files k JOIN media_files mf ON mf.id=k.media_file_id
		JOIN episode_files ef ON ef.media_file_id=k.media_file_id AND ef.episode_id=library_scan_files.deletion_episode_id
		WHERE k.id=library_scan_files.deletion_keep_id AND k.state='registered'))`
	err := s.db.QueryRowContext(ctx, `UPDATE library_scan_files SET lease_owner=?,lease_until=?,updated_at=unixepoch() WHERE id=(SELECT id FROM library_scan_files WHERE deletion_pending<>0 AND lease_until<? AND (`+ready+`) ORDER BY updated_at,id LIMIT 1) RETURNING id`, owner, now+60, now).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return true, err
	}
	f, err := scanDiscovered(s.db.QueryRowContext(ctx, `SELECT `+discoveredColumns+` FROM library_scan_files WHERE id=?`, id))
	if err != nil {
		return true, err
	}
	work, cancel := context.WithTimeout(ctx, 5*time.Minute)
	if f.deletionPending == 3 {
		err = s.restoreDuplicateCancellation(work, id, owner)
	} else {
		err = s.advanceDuplicateDeletion(work, id, owner)
	}
	cancel()
	finish, stop := context.WithTimeout(context.Background(), 3*time.Second)
	defer stop()
	if err != nil {
		message := "Duplicate deletion could not finish. Check the file and media folder, then retry or cancel deletion."
		var p *Error
		if errors.As(err, &p) {
			message = p.Message
		}
		// Back off transient failures instead of retrying every worker tick. The
		// pending journal remains intact and can be cancelled explicitly.
		_, save := s.db.ExecContext(finish, `UPDATE library_scan_files SET message=?,lease_until=unixepoch()+60,updated_at=unixepoch() WHERE id=? AND lease_owner=? AND deletion_pending<>0`, message, id, owner)
		return true, errors.Join(err, save)
	}
	_, save := s.db.ExecContext(finish, `UPDATE library_scan_files SET lease_owner='',lease_until=0 WHERE id=? AND lease_owner=?`, id, owner)
	return true, save
}

// A keeper that failed before registration never made deletion eligible. Return
// every other candidate to review with its original bytes untouched. A keeper
// that registered and was later removed is deliberately not handled here: any
// already-started deletion then requires the explicit cancellation path.
func (s *Service) requeueFailedDuplicateKeepers(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT deletion_keep_id FROM library_scan_files f WHERE deletion_pending=1 AND deletion_keep_id<>'' AND EXISTS(SELECT 1 FROM library_scan_files k WHERE k.id=f.deletion_keep_id AND k.state IN ('blocked','skipped'))`)
	if err != nil {
		return err
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, id := range ids {
		_, err = s.db.ExecContext(ctx, `UPDATE library_scan_files SET state='review',message='The selected file could not be registered. Nothing was deleted. Choose another file or correct the mapping.',deletion_pending=0,deletion_stage='',deletion_keep_id='',deletion_episode_id=0,lease_owner='',lease_until=0,updated_at=unixepoch() WHERE deletion_keep_id=? AND deletion_pending=1 AND EXISTS(SELECT 1 FROM library_scan_files k WHERE k.id=library_scan_files.deletion_keep_id AND k.state IN ('blocked','skipped'))`, id)
		if err != nil {
			return err
		}
	}
	return nil
}

func duplicateKeeperRegistered(ctx context.Context, db *sql.DB, id string, episodeID int64, targets []TVTarget) (bool, error) {
	if episodeID < 1 {
		return false, nil
	}
	ids := []int64{episodeID}
	seen := map[int64]bool{episodeID: true}
	for _, target := range targets {
		if target.EpisodeID > 0 && !seen[target.EpisodeID] {
			seen[target.EpisodeID] = true
			ids = append(ids, target.EpisodeID)
		}
	}
	args := []any{id}
	for _, target := range ids {
		args = append(args, target)
	}
	marks := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	var count int
	err := db.QueryRowContext(ctx, `SELECT COUNT(DISTINCT ef.episode_id) FROM library_scan_files k JOIN media_files mf ON mf.id=k.media_file_id JOIN episode_files ef ON ef.media_file_id=k.media_file_id WHERE k.id=? AND k.state='registered' AND ef.episode_id IN (`+marks+`)`, args...).Scan(&count)
	return count == len(ids), err
}

func duplicateDeletionFile(root *os.Root, f DiscoveredFile, name string) (bool, error) {
	before, err := root.Lstat(filepath.FromSlash(name))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, problem("file_removal", "The duplicate file could not be inspected before deletion.")
	}
	if err = segments(root, name, false); err != nil {
		return false, problem("source_changed", "The duplicate path changed or contains a symbolic link. Nothing was deleted; start a new scan.")
	}
	file, err := openExistingFile(root, filepath.FromSlash(name))
	if err != nil {
		return false, problem("file_removal", "The duplicate file could not be opened for its final identity check.")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() || !os.SameFile(before, info) || info.Size() != f.Size || info.ModTime().UnixNano() != f.Mtime {
		return false, problem("source_changed", "The duplicate file changed after review. Nothing was deleted; start a new scan.")
	}
	identity, err := existingIdentity(file)
	if err != nil {
		return false, err
	}
	if identity != f.identity {
		return false, problem("source_changed", "The duplicate file was replaced after review. Nothing was deleted; start a new scan.")
	}
	return true, nil
}

func (s *Service) advanceDuplicateDeletion(ctx context.Context, id, owner string) error {
	f, err := scanDiscovered(s.db.QueryRowContext(ctx, `SELECT `+discoveredColumns+` FROM library_scan_files WHERE id=?`, id))
	if err != nil {
		return err
	}
	if f.State != "blocked" || f.MediaFileID != nil || (f.deletionPending != 1 && f.deletionPending != 2) || f.deletionStage == "" || len(f.deletionKeepID) != 32 || f.deletionEpisode < 1 || len(f.targets) == 0 {
		return problem("invalid_selection", "This duplicate deletion journal is no longer valid.")
	}
	covered := false
	for _, target := range f.targets {
		covered = covered || target.EpisodeID == f.deletionEpisode
	}
	if !covered {
		return problem("invalid_selection", "The duplicate deletion journal does not name its protected episode.")
	}
	ready, err := duplicateKeeperRegistered(ctx, s.db, f.deletionKeepID, f.deletionEpisode, f.targets)
	if err != nil {
		return err
	}
	if !ready {
		return problem("keeper_unavailable", "The selected version is not registered. The other duplicate was not deleted.")
	}
	if _, err = safeRelative(f.Path); err != nil {
		return err
	}
	if _, err = safeRelative(f.deletionStage); err != nil {
		return err
	}
	scan, err := s.automaticScan(ctx, f.ScanID)
	if err != nil {
		return err
	}
	if _, ok := scanRootFor(scan, f.Path); !ok {
		return problem("unsafe_path", "The duplicate file is outside the selected discovery roots.")
	}
	var registered int
	if err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM media_files WHERE relative_path=? COLLATE NOCASE`, f.Path).Scan(&registered); err != nil {
		return err
	}
	if registered != 0 {
		return problem("invalid_selection", "The duplicate path is now registered. It will not be deleted by this scan review.")
	}
	root, err := s.existingRoot(ctx, &scan)
	if err != nil {
		return err
	}
	defer root.Close()

	originalExists, err := duplicateDeletionFile(root, f, f.Path)
	if err != nil {
		return err
	}
	stageExists, err := duplicateDeletionFile(root, f, f.deletionStage)
	if err != nil {
		return err
	}
	if originalExists && stageExists {
		return problem("source_changed", "Both the original and staged duplicate paths exist. Nothing was deleted; review this scan manually or cancel deletion.")
	}
	if f.deletionPending == 2 && originalExists {
		return problem("source_changed", "The original duplicate path reappeared after staging. Nothing else was deleted; review this scan manually or cancel deletion.")
	}
	if f.deletionPending == 1 {
		switch {
		case originalExists:
			if err = root.Rename(filepath.FromSlash(f.Path), filepath.FromSlash(f.deletionStage)); err != nil {
				return problem("file_removal", "The duplicate file could not be moved aside for permanent deletion: "+err.Error())
			}
			stageExists = true
		case stageExists:
			// A previous process crashed after the rename and before pending 2.
		default:
			return s.finishDuplicateDeletion(ctx, f, owner, "The duplicate file was already missing when deletion ran. The selected version was kept.", false)
		}
		res, updateErr := s.db.ExecContext(ctx, `UPDATE library_scan_files SET deletion_pending=2,updated_at=unixepoch() WHERE id=? AND lease_owner=? AND deletion_pending=1`, id, owner)
		if updateErr != nil {
			return updateErr
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return ErrLease
		}
	}
	if stageExists {
		ready, err = duplicateKeeperRegistered(ctx, s.db, f.deletionKeepID, f.deletionEpisode, f.targets)
		if err != nil {
			return err
		}
		if !ready {
			return problem("keeper_unavailable", "The selected version disappeared before duplicate deletion. The staged duplicate was retained; cancel deletion to restore it.")
		}
		// Recheck the staged inode immediately before unlinking it.
		stageExists, err = duplicateDeletionFile(root, f, f.deletionStage)
		if err != nil {
			return err
		}
		if stageExists {
			if err = root.Remove(filepath.FromSlash(f.deletionStage)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return problem("delete_failed", "The reviewed duplicate could not be permanently deleted. Check its permissions; the staged copy is retained for recovery or cancellation.")
			}
		}
	}
	return s.finishDuplicateDeletion(ctx, f, owner, "Permanently deleted after duplicate review. The selected version was kept.", true)
}

func (s *Service) finishDuplicateDeletion(ctx context.Context, f DiscoveredFile, owner, message string, deleted bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE library_scan_files SET state='skipped',message=?,deletion_pending=0,deletion_stage='',deletion_keep_id='',deletion_episode_id=0,lease_owner='',lease_until=0,updated_at=unixepoch() WHERE id=? AND lease_owner=? AND state='blocked' AND deletion_pending IN (1,2)`, message, f.ID, owner)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrLease
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM library_match_candidates WHERE file_id=?`, f.ID); err != nil {
		return err
	}
	state := "duplicate source was already missing; selected version kept"
	if deleted {
		state = "duplicate file permanently deleted; selected version kept"
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO activity_events(occurred_at,kind,object_id,title,state) VALUES(unixepoch(),'title',?,?,?)`, f.ID, f.Path, state); err != nil {
		return err
	}
	return tx.Commit()
}

// cancelDuplicateDeletion is used by the scan's explicit Cancel deletion
// action. Pending 3 makes cancellation durable before the restore is attempted,
// so a crash cannot turn a cancellation back into an approved deletion.
func (s *Service) cancelDuplicateDeletion(ctx context.Context, id string) (bool, error) {
	defer organization.WriteMedia()()
	if err := organization.EnsureMediaAvailable(ctx, s.db); err != nil {
		return true, err
	}
	var pending int
	err := s.db.QueryRowContext(ctx, `SELECT deletion_pending FROM library_scan_files WHERE id=?`, id).Scan(&pending)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && pending == 0) {
		return false, nil
	}
	if err != nil {
		return true, err
	}
	owner := ID()
	res, err := s.db.ExecContext(ctx, `UPDATE library_scan_files SET deletion_pending=3,lease_owner=?,lease_until=unixepoch()+60,message='Cancelling duplicate deletion and restoring any staged file.',updated_at=unixepoch() WHERE id=? AND state='blocked' AND deletion_pending IN (1,2,3)`, owner, id)
	if err != nil {
		return true, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return true, problem("scan_busy", "This duplicate deletion is already finishing. Reload and try again.")
	}
	return true, s.restoreDuplicateCancellation(ctx, id, owner)
}

func (s *Service) restoreDuplicateCancellation(ctx context.Context, id, owner string) error {
	f, err := scanDiscovered(s.db.QueryRowContext(ctx, `SELECT `+discoveredColumns+` FROM library_scan_files WHERE id=?`, id))
	if err != nil {
		return err
	}
	if f.State != "blocked" || f.deletionPending != 3 || f.deletionStage == "" {
		return problem("invalid_selection", "This duplicate-deletion cancellation is no longer valid.")
	}
	if _, err = safeRelative(f.Path); err != nil {
		return err
	}
	if _, err = safeRelative(f.deletionStage); err != nil {
		return err
	}
	scan, err := s.automaticScan(ctx, f.ScanID)
	if err != nil {
		return err
	}
	root, err := s.existingRoot(ctx, &scan)
	if err != nil {
		return err
	}
	defer root.Close()
	_, originalErr := root.Lstat(filepath.FromSlash(f.Path))
	originalExists := originalErr == nil
	if originalErr != nil && !errors.Is(originalErr, os.ErrNotExist) {
		return originalErr
	}
	_, stageErr := root.Lstat(filepath.FromSlash(f.deletionStage))
	stageExists := stageErr == nil
	if stageErr != nil && !errors.Is(stageErr, os.ErrNotExist) {
		return stageErr
	}
	state, message, event := "review", "Deletion cancelled. The original file was preserved and returned to duplicate review.", "duplicate deletion cancelled; original preserved"
	switch {
	case originalExists && stageExists:
		state = "blocked"
		message = "Deletion cancelled. Both paths were preserved. The original is " + f.Path + "; the staged copy is " + f.deletionStage + ". Review the extra copy manually."
		event = "duplicate deletion cancelled; original and staged copies preserved"
	case !originalExists && stageExists:
		valid, validationErr := duplicateDeletionFile(root, f, f.deletionStage)
		if validationErr == nil && valid {
			if err = root.Rename(filepath.FromSlash(f.deletionStage), filepath.FromSlash(f.Path)); err != nil {
				return problem("file_removal", "The staged duplicate could not be restored: "+err.Error())
			}
			message = "Deletion cancelled. The staged file was restored to its original path and returned to duplicate review."
			event = "duplicate deletion cancelled; staged file restored"
		} else {
			state = "blocked"
			message = "Deletion cancelled. The staged file did not match its reviewed identity and was left untouched at " + f.deletionStage + ". Review it manually."
			event = "duplicate deletion cancelled; changed staged copy preserved"
		}
	case !originalExists && !stageExists:
		state = "skipped"
		message = "Deletion cancelled. The duplicate source was already missing; ReelScarey did not delete it."
		event = "duplicate deletion cancelled; source was already missing"
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE library_scan_files SET state=?,message=?,deletion_pending=0,deletion_stage='',deletion_keep_id='',deletion_episode_id=0,lease_owner='',lease_until=0,updated_at=unixepoch() WHERE id=? AND lease_owner=? AND state='blocked' AND deletion_pending=3`, state, message, id, owner)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrLease
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO activity_events(occurred_at,kind,object_id,title,state) VALUES(unixepoch(),'title',?,?,?)`, f.ID, f.Path, event); err != nil {
		return err
	}
	return tx.Commit()
}
