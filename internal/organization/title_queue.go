package organization

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// TitleQueueStatus is the durable state of the automatic embedded-title queue:
// how many registered files still wait, whether the queue is paused, and which
// plan the worker is on right now.
type TitleQueueStatus struct {
	Paused   bool   `json:"paused"`
	Pending  int64  `json:"pending"`
	ActiveID string `json:"active_plan_id,omitempty"`
	Message  string `json:"message,omitempty"`
	// ActiveTitle and ActivePath name the file the queued/running rewrite is on,
	// read from the plan snapshot so the owner can see what is being changed.
	ActiveTitle string `json:"active_title,omitempty"`
	ActivePath  string `json:"active_path,omitempty"`
	// Files is a bounded preview of the pending files in claim order. Pending
	// may be larger; the caller reports the remainder without listing it.
	Files []TitleQueueFile `json:"files,omitempty"`
}

// TitleQueueFile is one registered file waiting for an automatic embedded-title
// update, named from the shared catalog so the owner can recognize it.
type TitleQueueFile struct {
	FileID       int64  `json:"file_id"`
	MediaID      int64  `json:"media_id"`
	Title        string `json:"title"`
	Year         *int   `json:"year,omitempty"`
	Kind         string `json:"kind,omitempty"`
	RelativePath string `json:"relative_path"`
	NextAttempt  int64  `json:"next_attempt"`
	Retry        bool   `json:"retry"` // next_attempt is in the future: the file failed an attempt and is waiting out its retry delay
}

// titleQueuePreviewLimit bounds how many pending files the status names. The
// total count stays exact; the rest is reported as a remainder.
const titleQueuePreviewLimit = 20

// titleUpdatesPaused reports the durable pause flag. A missing row (an older
// database) reads as running.
func (s *Service) titleUpdatesPaused(ctx context.Context) (bool, error) {
	var paused bool
	err := s.db.QueryRowContext(ctx, `SELECT paused FROM title_queue_state WHERE id=1`).Scan(&paused)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return paused, err
}

// TitleQueue reports the automatic title-update queue.
func (s *Service) TitleQueue(ctx context.Context) (TitleQueueStatus, error) {
	out := TitleQueueStatus{}
	var e error
	if out.Paused, e = s.titleUpdatesPaused(ctx); e != nil {
		return out, e
	}
	if e = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM video_title_updates`).Scan(&out.Pending); e != nil {
		return out, e
	}
	var id, message string
	var activeTitle, activePath sql.NullString
	e = s.db.QueryRowContext(ctx, `SELECT id,message,json_extract(snapshot,'$.replacement.title'),json_extract(snapshot,'$.replacement.before.path') FROM organization_plans WHERE state IN ('queued','running') AND json_extract(snapshot,'$.replacement.automatic_title')=1 ORDER BY CASE WHEN state='running' THEN 0 ELSE 1 END,id LIMIT 1`).Scan(&id, &message, &activeTitle, &activePath)
	switch {
	case errors.Is(e, sql.ErrNoRows):
	case e != nil:
		return out, e
	default:
		out.ActiveID = id
		out.Message = message
		out.ActiveTitle = activeTitle.String
		out.ActivePath = activePath.String
	}
	if out.Files, e = s.titleQueueFiles(ctx); e != nil {
		return out, e
	}
	return out, nil
}

// titleQueueFiles lists the next files the worker would claim. A registered
// file with no catalog row is skipped here but still counted by Pending, so the
// totals stay honest; the listing is capped at titleQueuePreviewLimit. A row
// whose next_attempt is still in the future failed an attempt and is waiting out
// its retry delay, so the preview names that honestly.
func (s *Service) titleQueueFiles(ctx context.Context) ([]TitleQueueFile, error) {
	rows, e := s.db.QueryContext(ctx, `SELECT f.id,m.id,m.title,m.year,m.kind,f.relative_path,v.next_attempt
		FROM video_title_updates v
		JOIN media_files f ON f.id=v.media_file_id
		JOIN media_items m ON m.id=COALESCE(f.movie_id,f.series_id)
		ORDER BY v.next_attempt,v.media_file_id LIMIT ?`, titleQueuePreviewLimit)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	now := time.Now().Unix()
	var files []TitleQueueFile
	for rows.Next() {
		var file TitleQueueFile
		var year sql.NullInt64
		if e = rows.Scan(&file.FileID, &file.MediaID, &file.Title, &year, &file.Kind, &file.RelativePath, &file.NextAttempt); e != nil {
			return nil, e
		}
		if year.Valid {
			v := int(year.Int64)
			file.Year = &v
		}
		file.Retry = file.NextAttempt > now
		files = append(files, file)
	}
	return files, rows.Err()
}

// SetTitleQueuePaused pauses or resumes the automatic title queue. The pending
// work stays queued; a paused queue simply stops claiming new files. A file
// already being rewritten finishes safely.
func (s *Service) SetTitleQueuePaused(ctx context.Context, paused bool) (TitleQueueStatus, error) {
	if _, e := s.db.ExecContext(ctx, `INSERT INTO title_queue_state(id,paused,updated_at) VALUES(1,?,unixepoch())
		ON CONFLICT(id) DO UPDATE SET paused=excluded.paused,updated_at=excluded.updated_at`, paused); e != nil {
		return TitleQueueStatus{}, e
	}
	state := "resumed"
	if paused {
		state = "paused by the owner; the file in progress finishes safely"
	}
	if _, e := s.db.ExecContext(ctx, `INSERT INTO activity_events(occurred_at,kind,object_id,title,state) VALUES(unixepoch(),'title','title-queue','Embedded title updates',?)`, state); e != nil {
		return TitleQueueStatus{}, e
	}
	return s.TitleQueue(ctx)
}

// DiscardPendingTitles stops the batch: every file still waiting is dropped
// from the queue and recorded once, so nothing is silently forgotten. A file
// already being rewritten finishes safely. No media is changed by discarding.
func (s *Service) DiscardPendingTitles(ctx context.Context) (TitleQueueStatus, error) {
	var pending int64
	if e := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM video_title_updates`).Scan(&pending); e != nil {
		return TitleQueueStatus{}, e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return TitleQueueStatus{}, e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, `DELETE FROM video_title_updates`); e != nil {
		return TitleQueueStatus{}, e
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO activity_events(occurred_at,kind,object_id,title,state) VALUES(unixepoch(),'title','title-queue','Embedded title updates',?)`, pluralizePending(pending)); e != nil {
		return TitleQueueStatus{}, e
	}
	if e = tx.Commit(); e != nil {
		return TitleQueueStatus{}, e
	}
	return s.TitleQueue(ctx)
}

func pluralizePending(n int64) string {
	switch n {
	case 0:
		return "no pending title updates to discard"
	case 1:
		return "1 pending title update discarded by the owner; no files were changed"
	default:
		return fmt.Sprintf("%d pending title updates discarded by the owner; no files were changed", n)
	}
}
