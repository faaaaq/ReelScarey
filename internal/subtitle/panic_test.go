package subtitle

import (
	"context"
	"errors"
	"testing"
)

// A panicking provider handler must not take the process down or leave the
// job leased as running: the worker converts it into one bounded failed job.
func TestPanickingProviderFailsJobWithoutCrashing(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	enable(t, f, true, Track{"en", "full"})
	f.p.onFetch = func() { panic("fixture provider exploded") }
	ok, e := f.s.ProcessNext(ctx)
	if !ok {
		t.Fatal("the panicking job was not reported as processed")
	}
	var typed *Error
	if !errors.As(e, &typed) || typed.Code != "job_panicked" || typed.Message != jobPanicMessage {
		t.Fatalf("panic was not reported as a bounded failure: %v", e)
	}
	var state, message, owner string
	var until, next int64
	if err := f.db.QueryRow(`SELECT state,message,lease_owner,lease_until,next_run FROM subtitle_jobs WHERE media_file_id=1`).Scan(&state, &message, &owner, &until, &next); err != nil {
		t.Fatal(err)
	}
	if state != "failed" || message != jobPanicMessage || owner != "" || until != 0 {
		t.Fatalf("panicked job state: state=%q message=%q owner=%q until=%d", state, message, owner, until)
	}
	if next <= f.s.now().Unix() {
		t.Fatalf("panicked job would be claimed immediately: next_run=%d", next)
	}
	// The worker survives: the next pass has no claimable work and no panic
	// escapes.
	if ok, e = f.s.ProcessNext(ctx); ok || e != nil {
		t.Fatalf("worker did not survive the panic: ok=%v err=%v", ok, e)
	}
}
