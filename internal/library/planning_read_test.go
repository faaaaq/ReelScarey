package library

import (
	"context"
	"testing"
	"time"
)

// A planning read must not hold the database write lock. The pool opens
// transactions with BEGIN IMMEDIATE by default, so Wanted/Calendar instead pin
// one connection and issue a plain (deferred) BEGIN. This test holds that read
// transaction open after the temp table is built and proves a second connection
// can commit a write inside the driver's 5 s busy window.
func TestPlanningReadTransactionDoesNotBlockConcurrentWriters(t *testing.T) {
	s, db := planningFixture(t)
	ctx := context.Background()
	opened := make(chan struct{})
	release := make(chan struct{})
	planningReadHook = func() {
		close(opened)
		<-release
	}
	defer func() { planningReadHook = nil }()

	type result struct {
		page PlanningPage
		err  error
	}
	done := make(chan result, 1)
	go func() {
		page, err := s.Wanted(ctx, PlanningFilter{OnlyMonitored: true, Status: "all"}, planningNow)
		done <- result{page, err}
	}()

	select {
	case <-opened:
	case <-time.After(5 * time.Second):
		t.Fatal("the planning read transaction did not reach the held state")
	}
	// The held transaction is the first request only; later requests must run
	// normally.
	planningReadHook = nil

	writeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if _, err := db.ExecContext(writeCtx, `INSERT INTO media_items(kind,tmdb_id,title,monitored,release_date) VALUES('movie',9001,'Concurrent writer',1,'2026-10-01')`); err != nil {
		close(release)
		<-done
		t.Fatalf("a concurrent writer was blocked by the planning read transaction: %v", err)
	}

	// The write committed before the read finished, so the read snapshot must
	// not include it while the next planning request can.
	close(release)
	if res := <-done; res.err != nil {
		t.Fatal(res.err)
	} else if res.page.Total == 0 {
		t.Fatal("the planning read returned no rows")
	}
	after, err := s.Wanted(ctx, PlanningFilter{OnlyMonitored: true, Status: "all"}, planningNow)
	if err != nil {
		t.Fatal(err)
	}
	if after.Total != 12 {
		t.Fatalf("the committed write was not visible to a later planning read: total=%d", after.Total)
	}
}

// A panic inside the planning read must roll the transaction back before the
// pinned connection returns to the pool. One pooled connection forces the next
// request to reuse it, so a leaked BEGIN would fail with "transaction within a
// transaction".
func TestPlanningReadTransactionRollsBackOnPanic(t *testing.T) {
	s, db := planningFixture(t)
	ctx := context.Background()
	db.SetMaxOpenConns(1)
	planningReadHook = func() { panic("boom") }
	defer func() { planningReadHook = nil }()

	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("the planning panic did not propagate")
			}
		}()
		_, _ = s.Wanted(ctx, PlanningFilter{OnlyMonitored: true, Status: "all"}, planningNow)
	}()

	planningReadHook = nil
	if _, err := s.Wanted(ctx, PlanningFilter{OnlyMonitored: true, Status: "all"}, planningNow); err != nil {
		t.Fatalf("the connection was returned with an open transaction: %v", err)
	}
}
