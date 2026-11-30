package organization

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestAcquisitionFenceOnlyReservesCleanupTitles(t *testing.T) {
	f := newReviewFixture(t)
	f.movie(t, 1, "Movies/One/one.mkv", []byte("video"))
	ctx := context.Background()
	_, err := f.db.Exec(`INSERT INTO organization_plans(id,state,snapshot,created_at,updated_at) VALUES('cleanup','running','{"track_cleanup":{"targets":[{"id":1}]},"phase":"planned"}',1,1)`)
	if err != nil {
		t.Fatal(err)
	}
	if err := EnsureAcquisitionAvailable(ctx, f.db, 1); err == nil {
		t.Fatal("selected title was not reserved")
	}
	for _, id := range []int64{0, 99} {
		if err := EnsureAcquisitionAvailable(ctx, f.db, id); err != nil {
			t.Fatalf("unrelated acquisition %d blocked: %v", id, err)
		}
	}
	if _, err := f.db.Exec(`UPDATE organization_plans SET state='failed',snapshot='{"replacement":{},"phase":"published"}'`); err != nil {
		t.Fatal(err)
	}
	if err := EnsureAcquisitionAvailable(ctx, f.db, 99); err == nil {
		t.Fatal("unsafe recovery did not block unrelated acquisition")
	}
}

// A replacement that stopped in "planned" never wrote to the library, so it
// must not keep the library-wide unsafe fence even when its reviewed source
// changed and the plan can never be applied again.
func TestPlannedReplacementFailureReleasesTheLibraryFence(t *testing.T) {
	ctx := context.Background()
	f := newReviewFixture(t)
	f.movie(t, 1, "Movies/One/one.mkv", []byte("video"))
	path := filepath.Join(f.cfg.MediaDir, "Movies/One/one.mkv")
	if err := os.WriteFile(path, []byte("changed video"), 0600); err != nil {
		t.Fatal(err)
	}
	p := Plan{ID: "planned", Phase: "planned", Replacement: &Replacement{
		FileID: 1, MediaID: 1, MetadataOnly: true,
		Original: Companion{Source: "Movies/One/one.mkv", Size: 5},
	}}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.db.Exec(`INSERT INTO organization_plans(id,state,snapshot,created_at,updated_at) VALUES('planned','failed',?,1,1)`, string(raw)); err != nil {
		t.Fatal(err)
	}
	if err = EnsureAcquisitionAvailable(ctx, f.db, 99); err == nil {
		t.Fatal("unsafe journal did not block acquisition before the sweep")
	}
	if err = f.s.reconcileFailedPlanSafety(ctx); err != nil {
		t.Fatal(err)
	}
	var phase string
	if err = f.db.QueryRow(`SELECT json_extract(snapshot,'$.phase') FROM organization_plans WHERE id='planned'`).Scan(&phase); err != nil {
		t.Fatal(err)
	}
	if phase != "failed_safe" {
		t.Fatalf("write-free failure kept phase %q", phase)
	}
	if err = EnsureAcquisitionAvailable(ctx, f.db, 99); err != nil {
		t.Fatalf("reconciled plan still blocked acquisition: %v", err)
	}
}

// A cleanup batch reuses "planned" between videos after it has written, so its
// failed journal keeps the fence until the owner resolves it.
func TestCleanupPlannedFailureKeepsTheLibraryFence(t *testing.T) {
	ctx := context.Background()
	f := newReviewFixture(t)
	f.movie(t, 1, "Movies/One/one.mkv", []byte("video"))
	p := Plan{ID: "cleanup", Phase: "planned", TrackCleanup: &TrackCleanup{Targets: []cleanupTarget{{ID: 1}}}, Replacement: &Replacement{
		FileID: 1, MediaID: 1, MetadataOnly: true,
		Original: Companion{Source: "Movies/One/one.mkv", Size: 5},
	}}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.db.Exec(`INSERT INTO organization_plans(id,state,snapshot,created_at,updated_at) VALUES('cleanup','failed',?,1,1)`, string(raw)); err != nil {
		t.Fatal(err)
	}
	if err = f.s.reconcileFailedPlanSafety(ctx); err != nil {
		t.Fatal(err)
	}
	var phase string
	if err = f.db.QueryRow(`SELECT json_extract(snapshot,'$.phase') FROM organization_plans WHERE id='cleanup'`).Scan(&phase); err != nil {
		t.Fatal(err)
	}
	if phase != "planned" {
		t.Fatalf("cleanup failure was marked %q", phase)
	}
	if err = EnsureAcquisitionAvailable(ctx, f.db, 99); err == nil {
		t.Fatal("cleanup failure released the library fence")
	}
}
