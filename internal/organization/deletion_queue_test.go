package organization

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func saveRunningCleanup(t *testing.T, f reviewFixture, planID string, fileID int64, path string, processed int) {
	t.Helper()
	now := time.Now().Unix() - 100
	p := Plan{
		ID: planID, State: "running", Root: f.cfg.MediaDir, Phase: "planned",
		Created: now, Updated: now, Files: []PlannedFile{},
		TrackCleanup: &TrackCleanup{
			Request: TrackCleanupRequest{Mode: "other_subtitles", Action: "disable"},
			Targets: []cleanupTarget{{ID: fileID, Path: path}}, Processed: processed,
		},
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.db.Exec(`INSERT INTO organization_plans(id,state,snapshot,created_at,updated_at) VALUES(?,'running',?,?,?)`, planID, string(raw), now, now); err != nil {
		t.Fatal(err)
	}
}

func TestPlansKeepRunningJobAheadOfFailedHistory(t *testing.T) {
	f := newReviewFixture(t)
	ctx := context.Background()
	for i := 0; i < 25; i++ {
		id := fmt.Sprintf("failed-%02d", i)
		raw := fmt.Sprintf(`{"id":%q,"phase":"planned","removal":{"selection":"titles","mode":"delete"}}`, id)
		if _, err := f.db.Exec(`INSERT INTO organization_plans(id,state,snapshot,created_at,updated_at) VALUES(?,'failed',?,?,?)`, id, raw, 100+i, 100+i); err != nil {
			t.Fatal(err)
		}
	}
	raw := `{"id":"still-running","phase":"planned","removal":{"selection":"titles","mode":"delete"}}`
	if _, err := f.db.Exec(`INSERT INTO organization_plans(id,state,snapshot,created_at,updated_at) VALUES('still-running','running',?,1,1)`, raw); err != nil {
		t.Fatal(err)
	}
	plans, err := f.s.Plans(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) != 20 || plans[0].ID != "still-running" || plans[0].State != "running" {
		t.Fatalf("running job was omitted from history: %+v", plans)
	}
	active, present, err := f.s.Active(ctx)
	if err != nil || !present || active.ID != "still-running" {
		t.Fatalf("active and history disagree: %+v %v %v", active, present, err)
	}
}

func TestUnrelatedDeletionQueuesAndRunsBetweenCleanupFiles(t *testing.T) {
	f := newReviewFixture(t)
	ctx := context.Background()
	f.movie(t, 1, "Movies/Cleanup/cleanup.mkv", []byte("cleanup target"))
	f.movie(t, 2, "Movies/Delete/delete.mkv", []byte("delete target"))
	// This is the durable shape after the last cleanup file finishes but before
	// its completion tick. A queued deletion must run before that next tick.
	saveRunningCleanup(t, f, "cleanup", 1, "Movies/Cleanup/cleanup.mkv", 1)

	mediaGate.Lock()
	mediaLocked := true
	defer func() {
		if mediaLocked {
			mediaGate.Unlock()
		}
	}()
	f.s.mu.Lock()
	serviceLocked := true
	defer func() {
		if serviceLocked {
			f.s.mu.Unlock()
		}
	}()
	type reviewResult struct {
		plan Plan
		err  error
	}
	reviewed := make(chan reviewResult, 1)
	go func() {
		p, err := f.s.PreviewDeletion(ctx, DeletionRequest{Selection: "titles", IDs: []int64{2}, Mode: "delete"})
		reviewed <- reviewResult{p, err}
	}()
	select {
	case result := <-reviewed:
		t.Fatalf("deletion review did not wait for the current cleanup file: %+v %v", result.plan, result.err)
	case <-time.After(100 * time.Millisecond):
	}
	mediaGate.Unlock()
	mediaLocked = false
	var result reviewResult
	select {
	case result = <-reviewed:
	case <-time.After(5 * time.Second):
		t.Fatal("deletion review stayed blocked after the cleanup file finished")
	}
	if result.err != nil {
		t.Fatal(result.err)
	}
	// Keep the worker service lock held to model the cleanup's durable running
	// state. Apply must queue from the reviewed journal without filesystem IO.
	queued, err := f.s.Apply(ctx, result.plan.ID)
	if err != nil || queued.State != "queued" {
		t.Fatalf("unrelated deletion was not queued: %+v %v", queued, err)
	}
	f.s.mu.Unlock()
	serviceLocked = false

	worker := New(f.db, f.cfg)
	if err = worker.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(f.cfg.MediaDir, "Movies/Delete/delete.mkv")); !os.IsNotExist(err) {
		t.Fatalf("queued deletion did not run before the next cleanup file: %v", err)
	}
	if _, err = os.Stat(filepath.Join(f.cfg.MediaDir, "Movies/Cleanup/cleanup.mkv")); err != nil {
		t.Fatalf("unrelated cleanup target was touched: %v", err)
	}
	if err = worker.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	cleanup, err := f.s.Plan(ctx, "cleanup")
	if err != nil || cleanup.State != "completed" {
		t.Fatalf("cleanup did not resume and finish: %+v %v", cleanup, err)
	}
}

func TestDeletionQueueRejectsOverlappingCleanupTarget(t *testing.T) {
	f := newReviewFixture(t)
	ctx := context.Background()
	f.movie(t, 1, "Movies/Cleanup/cleanup.mkv", []byte("cleanup target"))
	review, err := f.s.PreviewDeletion(ctx, DeletionRequest{Selection: "titles", IDs: []int64{1}, Mode: "delete"})
	if err != nil {
		t.Fatal(err)
	}
	saveRunningCleanup(t, f, "cleanup", 1, "Movies/Cleanup/cleanup.mkv", 0)
	f.s.mu.Lock()
	_, err = f.s.Apply(ctx, review.ID)
	f.s.mu.Unlock()
	if err == nil {
		t.Fatal("overlapping deletion was queued")
	}
	typed, ok := err.(*Error)
	if !ok || typed.Code != "media_busy" {
		t.Fatalf("unexpected conflict: %T %v", err, err)
	}
	saved, planErr := f.s.Plan(ctx, review.ID)
	if planErr != nil || saved.State != "review" {
		t.Fatalf("rejected deletion changed state: %+v %v", saved, planErr)
	}
	if _, err = os.Stat(filepath.Join(f.cfg.MediaDir, "Movies/Cleanup/cleanup.mkv")); err != nil {
		t.Fatalf("conflicting file was touched: %v", err)
	}
}
