package organization

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// titleUpdateMaxAttempts bounds the automatic title-update retry loop. Every
// failed attempt is journaled; when this count is reached the queue row is
// dropped with a give-up event instead of retrying the same file forever.
const titleUpdateMaxAttempts = 3

// queueRegisteredTitle builds and queues one reviewed automatic title update
// when the durable queue has work. It reports whether a plan was queued so the
// worker can execute it in the same tick instead of waiting for the next one.
//
// A file that cannot be updated is retried at most titleUpdateMaxAttempts times,
// five minutes apart, and every failure is recorded in the activity journal.
// Reachable review problems (invalid selections and changed sources) drop the
// row immediately with their own message; any other failure is retried until
// the cap, then the row is dropped with a give-up event so the owner can fix
// the file manually or remove the title. Nothing is ever retried silently.
func (s *Service) queueRegisteredTitle(ctx context.Context) (bool, error) {
	if s.tag == nil || s.probe == nil {
		return false, nil
	}
	if err := EnsureMediaAvailable(ctx, s.db); err != nil {
		return false, nil
	}
	if paused, err := s.titleUpdatesPaused(ctx); err != nil {
		return false, err
	} else if paused {
		return false, nil
	}
	var fileID int64
	err := s.db.QueryRowContext(ctx, `SELECT media_file_id FROM video_title_updates WHERE next_attempt<=unixepoch() ORDER BY next_attempt,media_file_id LIMIT 1`).Scan(&fileID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, err = s.previewEmbeddedTitle(ctx, fileID, "", true)
	if err == nil {
		return true, nil
	}
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	var typed *Error
	if errors.As(err, &typed) && (typed.Code == "invalid_selection" || typed.Code == "source_changed") {
		tx, dbErr := s.db.BeginTx(ctx, nil)
		if dbErr != nil {
			return false, dbErr
		}
		defer tx.Rollback()
		if _, dbErr = tx.ExecContext(ctx, `INSERT INTO activity_events(occurred_at,kind,object_id,title,state) SELECT unixepoch(),'title',m.id,m.title,? FROM media_files f JOIN media_items m ON m.id=COALESCE(f.movie_id,f.series_id) WHERE f.id=?`, typed.Message, fileID); dbErr != nil {
			return false, dbErr
		}
		if _, dbErr = tx.ExecContext(ctx, `DELETE FROM video_title_updates WHERE media_file_id=?`, fileID); dbErr != nil {
			return false, dbErr
		}
		return false, tx.Commit()
	}
	if dbErr := s.recordTitleUpdateFailure(ctx, fileID, err); dbErr != nil {
		return false, dbErr
	}
	return false, nil
}

// recordTitleUpdateFailure journals one failed automatic title attempt and
// advances its bounded retry budget in a single transaction. Below the cap the
// row keeps its five-minute retry delay; at the cap (or for a row that already
// reached it) the row is dropped and a give-up event explains that no media was
// changed. A row removed concurrently is simply left alone.
func (s *Service) recordTitleUpdateFailure(ctx context.Context, fileID int64, cause error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var attempts int
	if err = tx.QueryRowContext(ctx, `SELECT attempts FROM video_title_updates WHERE media_file_id=?`, fileID).Scan(&attempts); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	if attempts >= titleUpdateMaxAttempts {
		if err = journalTitleUpdateFailure(ctx, tx, fileID, titleUpdateGiveUpState(attempts, cause)); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `DELETE FROM video_title_updates WHERE media_file_id=?`, fileID); err != nil {
			return err
		}
		return tx.Commit()
	}
	if _, err = tx.ExecContext(ctx, `UPDATE video_title_updates SET next_attempt=unixepoch()+300, attempts=attempts+1 WHERE media_file_id=?`, fileID); err != nil {
		return err
	}
	if err = tx.QueryRowContext(ctx, `SELECT attempts FROM video_title_updates WHERE media_file_id=?`, fileID).Scan(&attempts); err != nil {
		return err
	}
	if err = journalTitleUpdateFailure(ctx, tx, fileID, fmt.Sprintf("title update attempt %d failed: %s", attempts, cause.Error())); err != nil {
		return err
	}
	if attempts >= titleUpdateMaxAttempts {
		if err = journalTitleUpdateFailure(ctx, tx, fileID, titleUpdateGiveUpState(attempts, cause)); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `DELETE FROM video_title_updates WHERE media_file_id=?`, fileID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// titleUpdateGiveUpState is the journaled explanation for a file the automatic
// queue can no longer update. It names the failed attempts, states that the
// media was left untouched and tells the owner what to do next.
func titleUpdateGiveUpState(attempts int, cause error) string {
	return fmt.Sprintf("title update queue gave up after %d failed attempts; no media was changed. Fix the file manually or remove the title from the library. Last failure: %s", attempts, cause.Error())
}

// journalTitleUpdateFailure records one automatic title-update event against the
// file's shared catalog entry, matching the other title-queue events.
func journalTitleUpdateFailure(ctx context.Context, tx *sql.Tx, fileID int64, state string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO activity_events(occurred_at,kind,object_id,title,state) SELECT unixepoch(),'title',m.id,m.title,? FROM media_files f JOIN media_items m ON m.id=COALESCE(f.movie_id,f.series_id) WHERE f.id=?`, state, fileID)
	return err
}
