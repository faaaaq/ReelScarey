package organization

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The durable title queue reports how much work waits, a pause stops the worker
// from claiming new files, and discarding drops the pending work without
// touching any media.
func TestTitleQueuePauseBlocksClaimingAndDiscardEmptiesIt(t *testing.T) {
	ctx := context.Background()
	f := newReviewFixture(t)
	f.movie(t, 1, "Movies/One/one.mkv", []byte("one"))
	f.movie(t, 2, "Movies/Two/two.mkv", []byte("two"))

	q, err := f.s.TitleQueue(ctx)
	if err != nil || q.Pending != 2 || q.Paused {
		t.Fatalf("initial queue: %+v err=%v", q, err)
	}

	// The inspectors the worker needs are present, so only the pause flag can
	// keep it from claiming a file.
	f.s.SetProbe(func(context.Context, *os.File) (string, error) { return `{"embedded_title":""}`, nil })
	f.s.SetTagger(func(context.Context, *os.File, *os.File, string, string) (string, error) {
		t.Fatal("a paused queue claimed a file")
		return "", nil
	})

	if q, err = f.s.SetTitleQueuePaused(ctx, true); err != nil || !q.Paused || q.Pending != 2 {
		t.Fatalf("pause: %+v err=%v", q, err)
	}
	if err = f.s.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	var active int
	if err = f.db.QueryRow(`SELECT COUNT(*) FROM organization_plans WHERE state IN ('queued','running')`).Scan(&active); err != nil || active != 0 {
		t.Fatalf("a paused queue created work: %d err=%v", active, err)
	}

	if q, err = f.s.DiscardPendingTitles(ctx); err != nil || q.Pending != 0 {
		t.Fatalf("discard: %+v err=%v", q, err)
	}
	var events int
	if err = f.db.QueryRow(`SELECT COUNT(*) FROM activity_events WHERE kind='title' AND state LIKE '%discarded%'`).Scan(&events); err != nil || events != 1 {
		t.Fatalf("discard activity: %d err=%v", events, err)
	}

	// Resuming lets the worker claim and finish the queued file in one tick.
	if q, err = f.s.SetTitleQueuePaused(ctx, false); err != nil || q.Paused {
		t.Fatalf("resume: %+v err=%v", q, err)
	}
	if _, err = f.db.Exec(`INSERT INTO video_title_updates(media_file_id,next_attempt) VALUES(1,0)`); err != nil {
		t.Fatal(err)
	}
	f.s.SetInPlaceTagger(func(ctx context.Context, path, extension, title string, beforeSize int64) (string, error) {
		if e := os.WriteFile(path, []byte("edited-in-place"), 0600); e != nil {
			return "", e
		}
		return `{"embedded_title":"Review movie"}`, nil
	})
	if err = f.s.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if q, err = f.s.TitleQueue(ctx); err != nil || q.Pending != 0 {
		t.Fatalf("queue after resume: %+v err=%v", q, err)
	}
	var completed int
	if err = f.db.QueryRow(`SELECT COUNT(*) FROM organization_plans WHERE state='completed'`).Scan(&completed); err != nil || completed != 1 {
		t.Fatalf("completed title update: %d err=%v", completed, err)
	}
}

// The reported case: a registered video was deleted outside the app, so every
// attempt fails on the missing source. Each failure is journaled, the queue
// retries twice after the retry delay, and the third failure drops the row with
// a give-up event instead of retrying the file forever.
func TestTitleQueueGivesUpAfterThreeJournalledAttempts(t *testing.T) {
	ctx := context.Background()
	f := newReviewFixture(t)
	f.movie(t, 1, "Movies/film.mkv", []byte("video"))
	if _, err := f.db.Exec(`UPDATE media_items SET title='Catalog Title' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	f.s.SetProbe(func(context.Context, *os.File) (string, error) {
		return "", errors.New("probe failed: the video stream is unreadable")
	})
	f.s.SetTagger(func(context.Context, *os.File, *os.File, string, string) (string, error) {
		t.Fatal("a failed title update rewrote the media")
		return "", nil
	})
	path := filepath.Join(f.cfg.MediaDir, "Movies", "film.mkv")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	// Registration already queued the file; keep one row and start it now.
	if _, err := f.db.Exec(`INSERT INTO video_title_updates(media_file_id) VALUES(1) ON CONFLICT(media_file_id) DO UPDATE SET next_attempt=0`); err != nil {
		t.Fatal(err)
	}
	// Capture the deterministic failure text so the test can show that the
	// journaled state keeps the cause instead of a hard-coded platform message.
	_, cause := f.s.previewEmbeddedTitle(ctx, 1, "", true)
	if cause == nil {
		t.Fatal("a missing source unexpectedly previewed")
	}
	var typed *Error
	if errors.As(cause, &typed) {
		t.Fatalf("failure was typed as %q, want a plain retryable error", typed.Code)
	}
	causeText := cause.Error()

	attempts := func() int {
		t.Helper()
		var n int
		if err := f.db.QueryRow(`SELECT attempts FROM video_title_updates WHERE media_file_id=1`).Scan(&n); err != nil {
			t.Fatalf("read attempts: %v", err)
		}
		return n
	}
	states := func() []string {
		t.Helper()
		rows, err := f.db.Query(`SELECT state FROM activity_events WHERE kind='title' AND state LIKE 'title update%' ORDER BY id`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var state string
			if err = rows.Scan(&state); err != nil {
				t.Fatal(err)
			}
			out = append(out, state)
		}
		if err = rows.Err(); err != nil {
			t.Fatal(err)
		}
		return out
	}

	for attempt := 1; attempt <= 2; attempt++ {
		if attempt > 1 {
			if _, err := f.db.Exec(`UPDATE video_title_updates SET next_attempt=0 WHERE media_file_id=1`); err != nil {
				t.Fatal(err)
			}
		}
		if queued, err := f.s.queueRegisteredTitle(ctx); err != nil || queued {
			t.Fatalf("attempt %d: queued=%v err=%v", attempt, queued, err)
		}
		if got := attempts(); got != attempt {
			t.Fatalf("attempt %d recorded as %d", attempt, got)
		}
		journaled := states()
		if len(journaled) != attempt {
			t.Fatalf("attempt %d journal: %q", attempt, journaled)
		}
		want := fmt.Sprintf("title update attempt %d failed: ", attempt)
		if !strings.HasPrefix(journaled[attempt-1], want) || !strings.Contains(journaled[attempt-1], causeText) {
			t.Fatalf("attempt %d journal = %q, want %q plus the cause", attempt, journaled[attempt-1], want)
		}
	}

	if _, err := f.db.Exec(`UPDATE video_title_updates SET next_attempt=0 WHERE media_file_id=1`); err != nil {
		t.Fatal(err)
	}
	if queued, err := f.s.queueRegisteredTitle(ctx); err != nil || queued {
		t.Fatalf("final attempt: queued=%v err=%v", queued, err)
	}
	var rows int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM video_title_updates WHERE media_file_id=1`).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("queue row after the cap: %d err=%v", rows, err)
	}
	journaled := states()
	if len(journaled) != 4 {
		t.Fatalf("journal after the cap: %q", journaled)
	}
	giveUp := journaled[3]
	if !strings.Contains(giveUp, "gave up after 3 failed attempts") || !strings.Contains(giveUp, "no media was changed") || !strings.Contains(giveUp, causeText) {
		t.Fatalf("give-up journal = %q", giveUp)
	}

	var events int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM activity_events WHERE kind='title'`).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if queued, err := f.s.queueRegisteredTitle(ctx); err != nil || queued {
		t.Fatalf("call with an empty queue: queued=%v err=%v", queued, err)
	}
	var after int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM activity_events WHERE kind='title'`).Scan(&after); err != nil || after != events {
		t.Fatalf("an empty queue journaled %d events, want %d", after-events, 0)
	}
}

// The queue status names the files waiting in claim order, caps that preview
// while keeping the exact count, omits a missing catalog year, and names the
// file the active rewrite is changing.
func TestTitleQueueNamesPendingAndActiveWork(t *testing.T) {
	ctx := context.Background()
	f := newReviewFixture(t)
	for id := 1; id <= 22; id++ {
		f.movie(t, id, fmt.Sprintf("Movies/Review %02d/%02d.mkv", id, id), []byte(fmt.Sprintf("body-%d", id)))
	}
	// A title refresh resets the queue row's attempt, so name the catalog entry
	// first and then set the durable order the worker will claim.
	if _, err := f.db.Exec(`UPDATE media_items SET title='Untitled Feature',year=NULL WHERE id=22`); err != nil {
		t.Fatal(err)
	}
	for id := 1; id <= 22; id++ {
		if _, err := f.db.Exec(`UPDATE video_title_updates SET next_attempt=? WHERE media_file_id=?`, 1000-id, id); err != nil {
			t.Fatal(err)
		}
	}

	q, err := f.s.TitleQueue(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if q.Pending != 22 {
		t.Fatalf("pending = %d, want 22", q.Pending)
	}
	if len(q.Files) != titleQueuePreviewLimit {
		t.Fatalf("files = %d, want the bounded %d", len(q.Files), titleQueuePreviewLimit)
	}
	first := q.Files[0]
	if first.FileID != 22 || first.MediaID != 22 || first.Title != "Untitled Feature" || first.Kind != "movie" || first.RelativePath != "Movies/Review 22/22.mkv" {
		t.Fatalf("first pending file = %+v", first)
	}
	if first.Year != nil {
		t.Fatalf("NULL catalog year reported as %d", *first.Year)
	}
	if q.Files[19].FileID != 3 {
		t.Fatalf("bounded preview ended on file %d, want 3", q.Files[19].FileID)
	}
	if q.Files[1].Year == nil || *q.Files[1].Year != 2020 {
		t.Fatalf("known catalog year = %v, want 2020", q.Files[1].Year)
	}

	snapshot := `{"replacement":{"automatic_title":true,"title":"Untitled Feature","before":{"path":"Movies/Review 22/22.mkv"}}}`
	if _, err = f.db.Exec(`INSERT INTO organization_plans(id,state,snapshot,created_at,updated_at) VALUES('active-title','running',?,1,1)`, snapshot); err != nil {
		t.Fatal(err)
	}
	if q, err = f.s.TitleQueue(ctx); err != nil {
		t.Fatal(err)
	}
	if q.ActiveID != "active-title" || q.ActiveTitle != "Untitled Feature" || q.ActivePath != "Movies/Review 22/22.mkv" {
		t.Fatalf("active work = %+v", q)
	}

	// A future next_attempt means the file failed and waits out its retry
	// delay. It sorts last, so leave room in the bounded preview to name it.
	retryAt := time.Now().Unix() + 300
	for offset, id := range []int{22, 21, 20} {
		if _, err = f.db.Exec(`UPDATE video_title_updates SET next_attempt=? WHERE media_file_id=?`, retryAt+int64(offset), id); err != nil {
			t.Fatal(err)
		}
	}
	if q, err = f.s.TitleQueue(ctx); err != nil {
		t.Fatal(err)
	}
	claimable := q.Files[0]
	if claimable.FileID != 19 || claimable.Retry || claimable.NextAttempt != 981 {
		t.Fatalf("claimable file = %+v", claimable)
	}
	retrying := q.Files[len(q.Files)-1]
	if retrying.FileID != 22 || !retrying.Retry || retrying.NextAttempt != retryAt {
		t.Fatalf("retrying file = %+v, want a retry at %d", retrying, retryAt)
	}
}
