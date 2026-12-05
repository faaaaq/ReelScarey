package library

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

const (
	// ReconcileBatch bounds how many registered files one tick inspects.
	ReconcileBatch = 100
	// ReconcileInterval is the pause between ticks. A 10,000-file library is
	// rechecked roughly every 50 minutes at the default batch and interval.
	ReconcileInterval = 30 * time.Second
)

var (
	// ErrReconcileConfig reports a reconciler without a database, media root or
	// media gate.
	ErrReconcileConfig = errors.New("media file reconciliation is not configured")
	// ErrReconcileMediaRoot reports an unavailable media folder.
	ErrReconcileMediaRoot = errors.New("the media folder is not available")
	// errReconcileUnsafePath reports a catalog path that is not a clean path
	// relative to the media root.
	errReconcileUnsafePath = errors.New("the registered media path is not a clean relative path")
)

// Reconciler marks registered media files missing or restored by looking only at
// the filesystem. It never writes media bytes, changes catalog ownership or
// enqueues work. Marking a file missing is derivable from disk at any time, so
// no journal phase or crash-recovery barrier is needed: a crash between rows
// leaves each already-updated row correct and the rest to the next tick.
//
// MediaGate is organization.ReadMedia supplied by the composition root. Library
// cannot import organization without creating an import cycle, so the shared
// read gate is injected instead of referenced.
type Reconciler struct {
	DB        *sql.DB
	MediaRoot string
	MediaGate func() func()
	Batch     int
	Interval  time.Duration

	// stat is nil in production and lets tests inject an I/O failure that is not
	// a missing file.
	stat func(*os.Root, string) (fs.FileInfo, error)
}

type reconcileRow struct {
	id       int64
	relative string
	mediaID  int64
	title    string
	missing  sql.NullInt64
}

// Run inspects one batch immediately and then one batch per interval until ctx
// is cancelled. Only warnings are logged; an unavailable media root is retried
// on the next tick instead of stopping the worker.
func (r *Reconciler) Run(ctx context.Context, logger *slog.Logger) {
	if logger == nil {
		logger = slog.Default()
	}
	interval := r.Interval
	if interval <= 0 {
		interval = ReconcileInterval
	}
	for {
		if _, err := r.tick(ctx); err != nil && ctx.Err() == nil {
			logger.Warn("media file reconciliation deferred", "error", err)
		}
		if ctx.Err() != nil {
			return
		}
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

// tick checks up to Batch least-recently-checked registered files. A malformed
// media path or a transient filesystem error is skipped without touching the
// row, so the next tick retries it.
func (r *Reconciler) tick(ctx context.Context) (int, error) {
	if r == nil || r.DB == nil || r.MediaRoot == "" || r.MediaGate == nil {
		return 0, ErrReconcileConfig
	}
	defer r.MediaGate()()

	batch := r.Batch
	if batch <= 0 {
		batch = ReconcileBatch
	}
	rows, err := r.DB.QueryContext(ctx, reconcileSelection, batch)
	if err != nil {
		return 0, err
	}
	var pending []reconcileRow
	for rows.Next() {
		var row reconcileRow
		if err = rows.Scan(&row.id, &row.relative, &row.mediaID, &row.title, &row.missing); err != nil {
			rows.Close()
			return 0, err
		}
		pending = append(pending, row)
	}
	err = rows.Err()
	rows.Close()
	if err != nil || len(pending) == 0 {
		return 0, err
	}

	root, err := os.OpenRoot(r.MediaRoot)
	if err != nil {
		return 0, ErrReconcileMediaRoot
	}
	defer root.Close()

	processed := 0
	var firstErr error
	for _, row := range pending {
		if ctx.Err() != nil {
			break
		}
		missing, ok, err := r.present(root, row.relative)
		if err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("inspect %q: %w", row.relative, err)
			}
			continue
		}
		if !ok {
			// A transient I/O error must neither mark the file missing nor
			// advance checked_at: the disk was not actually observed. Retrying
			// later is the honest outcome.
			continue
		}
		if err = r.record(ctx, row, missing); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		processed++
	}
	return processed, firstErr
}

// present reports whether the registered file is present and, separately,
// whether the disk was observed at all. A path that exists but is not a regular
// file (a directory, symbolic link or special file) is not the registered
// media. Only not-exist is a definitive missing result; every other error is
// transient.
func (r *Reconciler) present(root *os.Root, relative string) (missing, observed bool, err error) {
	if relative == "" || relative == "." || !fs.ValidPath(relative) {
		return false, false, errReconcileUnsafePath
	}
	info, err := r.lstat(root, relative)
	if errors.Is(err, fs.ErrNotExist) {
		return true, true, nil
	}
	if err != nil {
		return false, false, nil
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return true, true, nil
	}
	return false, true, nil
}

func (r *Reconciler) lstat(root *os.Root, relative string) (fs.FileInfo, error) {
	if r.stat != nil {
		return r.stat(root, relative)
	}
	return root.Lstat(filepath.FromSlash(relative))
}

// record writes one row update and its transition event in one transaction. The
// conditional update is the transition test, so a concurrent writer that
// already recorded the same result cannot produce a duplicate event.
func (r *Reconciler) record(ctx context.Context, row reconcileRow, missing bool) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if missing {
		result, err := tx.ExecContext(ctx, `
			UPDATE media_files SET checked_at=unixepoch(),missing_at=unixepoch()
			WHERE id=? AND missing_at IS NULL`, row.id)
		if err != nil {
			return err
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if changed == 1 {
			if err = journalFileState(ctx, tx, row, "registered file missing: "+row.relative); err != nil {
				return err
			}
		}
	} else if row.missing.Valid {
		result, err := tx.ExecContext(ctx, `
			UPDATE media_files SET checked_at=unixepoch(),missing_at=NULL
			WHERE id=? AND missing_at IS NOT NULL`, row.id)
		if err != nil {
			return err
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if changed == 0 {
			// Another writer already restored the row; still refresh its check.
			if _, err = tx.ExecContext(ctx, `UPDATE media_files SET checked_at=unixepoch() WHERE id=?`, row.id); err != nil {
				return err
			}
		} else if err = journalFileState(ctx, tx, row, "registered file restored: "+row.relative); err != nil {
			return err
		}
	} else if _, err = tx.ExecContext(ctx, `UPDATE media_files SET checked_at=unixepoch() WHERE id=?`, row.id); err != nil {
		return err
	}
	return tx.Commit()
}

func journalFileState(ctx context.Context, tx *sql.Tx, row reconcileRow, state string) error {
	title := row.title
	if title == "" {
		title = row.relative
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO activity_events(occurred_at,kind,object_id,title,state)
		VALUES(unixepoch(),'title',?,?,?)`, strconv.FormatInt(row.mediaID, 10), title, state)
	return err
}

// reconcileSelection uses the same durable pending-organization exclusion as
// download claiming: a queued or running plan owns the title or the file it
// references, including cleanup targets and replacement/removal snapshots.
// Episode imports are excluded while their download is still active.
const reconcileSelection = `
	SELECT f.id,f.relative_path,COALESCE(f.movie_id,f.series_id,0),COALESCE(m.title,''),f.missing_at
	FROM media_files f
	LEFT JOIN media_items m ON m.id=COALESCE(f.movie_id,f.series_id)
	WHERE f.relative_path<>''
	  AND NOT EXISTS (
		SELECT 1 FROM organization_plans p
		WHERE p.state IN ('queued','running') AND (
			EXISTS (SELECT 1 FROM json_each(p.snapshot,'$.files') file
				WHERE json_extract(file.value,'$.media_file_id')=f.id)
			OR EXISTS (SELECT 1 FROM json_each(p.snapshot,'$.track_cleanup.targets') target
				WHERE json_extract(target.value,'$.id')=f.id)
			OR (f.movie_id IS NOT NULL AND (
				json_extract(p.snapshot,'$.entire_media_id')=f.movie_id
				OR json_extract(p.snapshot,'$.replacement.media_id')=f.movie_id
				OR json_extract(p.snapshot,'$.removal.media_id')=f.movie_id))
			OR (f.series_id IS NOT NULL AND (
				json_extract(p.snapshot,'$.entire_media_id')=f.series_id
				OR json_extract(p.snapshot,'$.replacement.media_id')=f.series_id
				OR json_extract(p.snapshot,'$.removal.media_id')=f.series_id))
		)
	  )
	  AND NOT EXISTS (
		SELECT 1 FROM episode_files ef
		JOIN episode_downloads ed ON ed.episode_id=ef.episode_id
		JOIN downloads d ON d.id=ed.download_id
		WHERE ef.media_file_id=f.id AND d.state NOT IN ('completed','cancelled')
	  )
	ORDER BY f.checked_at ASC,f.id ASC
	LIMIT ?`
