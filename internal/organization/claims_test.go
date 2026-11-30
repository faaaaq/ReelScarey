package organization

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestPlanClaimsSeparateUnrelatedWork(t *testing.T) {
	a := Plan{Files: []PlannedFile{{Source: "Movies/A/a.mkv", Destination: "Movies/A/a.mkv"}}}
	b := Plan{Files: []PlannedFile{{Source: "Movies/B/b.mkv", Destination: "Movies/B/b.mkv"}}}
	if planClaims(&a).conflictsWith(planClaims(&b)) {
		t.Fatal("unrelated files were treated as a conflict")
	}
	same := Plan{Files: []PlannedFile{{Source: "movies/a/A.MKV", Destination: "Movies/A/a.mkv"}}}
	if !planClaims(&a).conflictsWith(planClaims(&same)) {
		t.Fatal("the same file under another spelling was not a conflict")
	}
	move := Plan{FolderMove: &FolderMove{
		Source:      "Movies/A",
		Destination: "Movies/A (2020)",
		Inventory:   folderInventory{Files: []Companion{{Source: "Movies/A/a.mkv"}}},
	}}
	if !planClaims(&move).conflictsWith(planClaims(&a)) {
		t.Fatal("a folder move did not claim the file inside it")
	}
	first := Plan{Removal: &Removal{Selection: "titles", IDs: []int64{7}, MediaID: 7}}
	second := Plan{Removal: &Removal{Selection: "titles", IDs: []int64{7}, MediaID: 7}}
	if !planClaims(&first).conflictsWith(planClaims(&second)) {
		t.Fatal("two jobs for the same title were treated as unrelated")
	}
	empty := planClaims(&Plan{})
	if !empty.library {
		t.Fatal("a plan with no reviewed resource did not claim the library")
	}
	if !empty.conflictsWith(planClaims(&a)) {
		t.Fatal("a library-wide claim did not conflict with a file claim")
	}
}

func TestUnrelatedDeletionsQueueAndRunInOneTick(t *testing.T) {
	f := newReviewFixture(t)
	ctx := context.Background()
	f.movie(t, 1, "Movies/A/a.mkv", []byte("a"))
	f.movie(t, 2, "Movies/B/b.mkv", []byte("b"))
	first, err := f.s.PreviewDeletion(ctx, DeletionRequest{Selection: "titles", IDs: []int64{1}, Mode: "delete"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.s.PreviewDeletion(ctx, DeletionRequest{Selection: "titles", IDs: []int64{2}, Mode: "delete"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.s.Apply(ctx, first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = f.s.Apply(ctx, second.ID); err != nil {
		t.Fatalf("a job that touches different files was rejected: %v", err)
	}
	worker := New(f.db, f.cfg)
	if err = worker.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{first.ID, second.ID} {
		plan, planErr := worker.Plan(ctx, id)
		if planErr != nil || plan.State != "completed" {
			t.Fatalf("job %s did not finish in the same tick: %+v %v", id, plan, planErr)
		}
	}
	for _, name := range []string{"Movies/A/a.mkv", "Movies/B/b.mkv"} {
		if _, err = os.Stat(filepath.Join(f.cfg.MediaDir, name)); !os.IsNotExist(err) {
			t.Fatalf("%s was not deleted: %v", name, err)
		}
	}
}

func TestOverlappingDeletionNamesTheJobThatHoldsTheFiles(t *testing.T) {
	f := newReviewFixture(t)
	ctx := context.Background()
	f.movie(t, 1, "Movies/A/a.mkv", []byte("a"))
	first, err := f.s.PreviewDeletion(ctx, DeletionRequest{Selection: "titles", IDs: []int64{1}, Mode: "delete"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.s.PreviewDeletion(ctx, DeletionRequest{Selection: "titles", IDs: []int64{1}, Mode: "delete"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.s.Apply(ctx, first.ID); err != nil {
		t.Fatal(err)
	}
	_, err = f.s.Apply(ctx, second.ID)
	if err == nil {
		t.Fatal("a job that touches the same title was queued")
	}
	typed, ok := err.(*Error)
	if !ok || typed.Code != "media_busy" {
		t.Fatalf("unexpected conflict: %T %v", err, err)
	}
	if typed.PlanID != first.ID {
		t.Fatalf("conflict did not name the holding job: %q", typed.PlanID)
	}
}
