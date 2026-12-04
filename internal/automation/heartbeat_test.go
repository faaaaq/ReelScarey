package automation

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

// A panic inside a nested job heartbeat must be contained and must leave the
// run in the same claimable, consistently-flagged state as a normal failure:
// lease released, bounded next_run, retry count recorded, and the run row
// agreeing with the schedule row.
func TestHeartbeatPanicLeavesClaimableSearchRun(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	configure(t, f.s, true, "search", 10)
	owner, revision, interval := "panic-run", 0, 0
	if e := f.db.QueryRow(`SELECT revision,interval_minutes FROM search_schedule WHERE id=1`).Scan(&revision, &interval); e != nil {
		t.Fatal(e)
	}
	now := time.Now().Unix()
	if _, e := f.db.Exec(`UPDATE search_schedule SET lease_owner=?,lease_until=?,state='running',attempts=0,next_run=0 WHERE id=1`, owner, now+60); e != nil {
		t.Fatal(e)
	}
	if _, e := f.db.Exec(`INSERT INTO automation_runs(id,started_at,state,mode) VALUES(?,?,'running','search')`, owner, now); e != nil {
		t.Fatal(e)
	}
	c := claim{Schedule: Schedule{Interval: interval, Revision: revision}, ID: owner}
	work, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		jobHeartbeat(work, cancel, time.Millisecond, func() { f.s.failPanickedSearch(c) }, func(context.Context) error {
			panic("boom")
		})
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("heartbeat did not stop after a panicking renew")
	}
	if work.Err() == nil {
		t.Fatal("a panicking heartbeat did not cancel the work context")
	}
	var state, message, leaseOwner, runState string
	var leaseUntil, nextRun int64
	var attempts int
	if e := f.db.QueryRow(`SELECT state,message,attempts,next_run,lease_owner,lease_until FROM search_schedule WHERE id=1`).Scan(&state, &message, &attempts, &nextRun, &leaseOwner, &leaseUntil); e != nil {
		t.Fatal(e)
	}
	if state != "retrying" || attempts != 1 {
		t.Fatalf("panicked run was not flagged for a bounded retry: state=%q attempts=%d", state, attempts)
	}
	if leaseOwner != "" || leaseUntil != 0 {
		t.Fatalf("panicked run kept its lease: owner=%q until=%d", leaseOwner, leaseUntil)
	}
	if nextRun <= time.Now().Unix() {
		t.Fatalf("panicked run has no future retry time: next_run=%d", nextRun)
	}
	if e := f.db.QueryRow(`SELECT state FROM automation_runs WHERE id=?`, owner).Scan(&runState); e != nil {
		t.Fatal(e)
	}
	if runState != state {
		t.Fatalf("run row %q disagrees with the schedule state %q", runState, state)
	}
	// Once its retry time is due the run is claimable by the real claim path.
	if _, e := f.db.Exec(`UPDATE search_schedule SET next_run=0 WHERE id=1`); e != nil {
		t.Fatal(e)
	}
	got, e := f.s.claim(ctx)
	if e != nil || got.ID == "" {
		t.Fatalf("the panicked run was not claimable: %+v %v", got, e)
	}
}

// A panic inside a nested job heartbeat must be contained: the process keeps
// running, the runner's failure marker executes and the work context is
// cancelled so the pass stops instead of continuing without a live lease.
func TestJobHeartbeatPanicIsContainedAndMarksFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var marked, renewed atomic.Bool
	done := make(chan struct{})
	go func() {
		defer close(done)
		jobHeartbeat(ctx, cancel, time.Millisecond, func() { marked.Store(true) }, func(context.Context) error {
			renewed.Store(true)
			panic("boom")
		})
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("heartbeat did not stop after a panicking renew")
	}
	if !renewed.Load() {
		t.Fatal("the renew handler never ran")
	}
	if !marked.Load() {
		t.Fatal("a panicking heartbeat did not mark the job failed")
	}
	select {
	case <-ctx.Done():
	default:
		t.Fatal("a panicking heartbeat did not cancel the work context")
	}
}
