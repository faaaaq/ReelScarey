package transfer

import (
	"context"
	"strings"
	"testing"
	"time"
)

// TestMusicResubmitSurvivesLeaseExpiryDuringAdd proves the fenced pre-submit:
// when a claimant's lease is stolen while the client Add is in flight, its
// finalize is refused and the next claimant reconciles the visible torrent
// instead of resubmitting it.
func TestMusicResubmitSurvivesLeaseExpiryDuringAdd(t *testing.T) {
	f := setupWorkflow(t)
	albumID := musicTestAlbum(t, f)
	musicTestCandidate(t, f, albumID, "release-1", time.Now().Unix()+600)
	// A definitive rejection lets an explicit retry resubmit once.
	f.client.addErr = problem("client_add_rejected", "test rejection")
	job, e := f.s.QueueMusic(context.Background(), albumID, "release-1", "Music")
	if e != nil || job.SubmissionAttempted != 0 {
		t.Fatalf("the rejection was not recorded: %+v %v", job, e)
	}
	f.client.addErr = nil
	stolen := false
	f.client.beforeAdd = func() {
		if stolen {
			return
		}
		stolen = true
		if _, e := f.db.Exec(`UPDATE music_downloads SET lease_owner='stale-claimant',lease_until=unixepoch()+60 WHERE id=?`, job.ID); e != nil {
			t.Fatal(e)
		}
	}
	if e := f.s.RetryMusic(context.Background(), job.ID); e != nil {
		t.Fatal(e)
	}
	if _, e := musicTestProcess(t, f); e != nil {
		t.Fatal(e)
	}
	if f.client.adds != 2 {
		t.Fatalf("expected exactly one resubmission, got %d adds", f.client.adds)
	}
	got := musicTestState(t, f, job.ID)
	if got.SubmissionAttempted != 1 || got.State != "submitting" {
		t.Fatalf("the resubmitted job was not durably marked as submitted: %+v", got)
	}
	// The stale lease expires; a fresh claimant finds the visible torrent and
	// resumes tracking without ever calling Add again.
	if _, e := f.db.Exec(`UPDATE music_downloads SET lease_owner='',lease_until=0 WHERE id=?`, job.ID); e != nil {
		t.Fatal(e)
	}
	if processed, e := musicTestProcess(t, f); e != nil || !processed {
		t.Fatal("the reconciling claimant did not resume the job", processed, e)
	}
	if got = musicTestState(t, f, job.ID); got.State != "downloading" {
		t.Fatalf("the visible music torrent did not resume tracking: %+v", got)
	}
	if f.client.adds != 2 {
		t.Fatalf("the lease handover produced a duplicate submission: %d adds", f.client.adds)
	}
}

// A crash after the client accepted a submission but before the result was
// persisted leaves the reservation in 'submitting' with submission_attempted=1.
// Automatic claims must reconcile only: the job stays stuck (and eventually
// blocks as submission_unknown) instead of resubmitting the same selection.
func TestMusicAutomaticReconcileNeverResubmitsUncertainSubmission(t *testing.T) {
	ctx := context.Background()
	f := setupWorkflow(t)
	albumID := musicTestAlbum(t, f)
	musicTestCandidate(t, f, albumID, "release-1", time.Now().Unix()+600)
	observed := false
	f.client.beforeAdd = func() {
		var state string
		var attempted int
		if e := f.db.QueryRow(`SELECT state,submission_attempted FROM music_downloads WHERE album_id=?`, albumID).Scan(&state, &attempted); e != nil {
			t.Fatal(e)
		}
		if state != "submitting" || attempted != 1 {
			t.Fatalf("reservation did not fence the submission before contacting the client: state=%q attempted=%d", state, attempted)
		}
		observed = true
	}
	job, e := f.s.QueueMusic(ctx, albumID, "release-1", "Music")
	if e != nil || !observed {
		t.Fatal(job, e)
	}
	if f.client.adds != 1 {
		t.Fatalf("expected one submission, got %d", f.client.adds)
	}
	// Simulate a crash after Add returned but before the result was persisted.
	if _, e := f.db.Exec(`UPDATE music_downloads SET state='submitting',remote_id='',error='',submission_attempted=1,lease_owner='',lease_until=0,next_run=0,updated_at=unixepoch() WHERE id=?`, job.ID); e != nil {
		t.Fatal(e)
	}
	f.client.torrent = nil
	adds := f.client.adds
	if processed, e := musicTestProcess(t, f); e != nil || !processed {
		t.Fatal("the reconciling claimant did not process the job", processed, e)
	}
	if f.client.adds != adds {
		t.Fatal("an uncertain music submission was resubmitted after a crash")
	}
	if got := musicTestState(t, f, job.ID); got.State != "submitting" || got.SubmissionAttempted != 1 {
		t.Fatalf("crash recovery did not keep the reconcile-only state: %+v", got)
	}
	// Once the 90 s reconcile grace expires the automatic path must block as
	// uncertain, still without calling Add.
	if _, e := f.db.Exec(`UPDATE music_downloads SET created_at=unixepoch()-120 WHERE id=?`, job.ID); e != nil {
		t.Fatal(e)
	}
	if processed, e := musicTestProcess(t, f); e != nil || !processed {
		t.Fatal("the aged reconcile claimant did not process the job", processed, e)
	}
	if f.client.adds != adds {
		t.Fatal("an aged uncertain music submission was resubmitted automatically")
	}
	if got := musicTestState(t, f, job.ID); got.State != "blocked" || got.SubmissionAttempted != 1 || !strings.Contains(got.Error, "not visible") {
		t.Fatalf("automatic reconcile did not block the uncertain submission: %+v", got)
	}
}

// An explicit owner retry is the only path allowed to clear the submission
// fence. When the client still has no item, the saved selection is submitted
// exactly once.
func TestMusicExplicitRetryResubmitsWhenClientStillMissing(t *testing.T) {
	ctx := context.Background()
	f := setupWorkflow(t)
	albumID := musicTestAlbum(t, f)
	musicTestCandidate(t, f, albumID, "release-1", time.Now().Unix()+600)
	f.client.lostResponse = true
	job, e := f.s.QueueMusic(ctx, albumID, "release-1", "Music")
	if e != nil || job.State != "blocked" || job.SubmissionAttempted != 1 {
		t.Fatalf("expected an uncertain blocked job: %+v %v", job, e)
	}
	if f.client.adds != 1 {
		t.Fatalf("expected one initial submission, got %d", f.client.adds)
	}
	f.client.lostResponse = false
	// The owner confirms the client did not retain the item.
	f.client.torrent = nil
	if e := f.s.RetryMusic(ctx, job.ID); e != nil {
		t.Fatal(e)
	}
	if armed := musicTestState(t, f, job.ID); armed.SubmissionAttempted != 0 || armed.State != "downloading" {
		t.Fatalf("explicit retry did not clear the submission fence: %+v", armed)
	}
	adds := f.client.adds
	if processed, e := musicTestProcess(t, f); e != nil || !processed {
		t.Fatal("the explicit retry was not processed", processed, e)
	}
	if f.client.adds != adds+1 {
		t.Fatalf("explicit retry did not resubmit exactly once: %d -> %d", adds, f.client.adds)
	}
	if got := musicTestState(t, f, job.ID); got.State != "downloading" || got.SubmissionAttempted != 1 {
		t.Fatalf("the resubmitted job did not resume tracking: %+v", got)
	}
}

// If the client actually shows the item after the explicit retry, the worker
// reconciles it without submitting again and restores the fence.
func TestMusicExplicitRetryReconcilesVisibleClientItemWithoutAdding(t *testing.T) {
	ctx := context.Background()
	f := setupWorkflow(t)
	albumID := musicTestAlbum(t, f)
	musicTestCandidate(t, f, albumID, "release-1", time.Now().Unix()+600)
	f.client.lostResponse = true
	job, e := f.s.QueueMusic(ctx, albumID, "release-1", "Music")
	if e != nil || job.State != "blocked" || job.SubmissionAttempted != 1 {
		t.Fatalf("expected an uncertain blocked job: %+v %v", job, e)
	}
	f.client.lostResponse = false
	if e := f.s.RetryMusic(ctx, job.ID); e != nil {
		t.Fatal(e)
	}
	adds := f.client.adds
	if processed, e := musicTestProcess(t, f); e != nil || !processed {
		t.Fatal("the explicit retry was not processed", processed, e)
	}
	if f.client.adds != adds {
		t.Fatal("a visible client item was submitted again after an explicit retry")
	}
	if got := musicTestState(t, f, job.ID); got.State != "downloading" || got.SubmissionAttempted != 1 {
		t.Fatalf("the visible client item did not restore the submission fence: %+v", got)
	}
}
