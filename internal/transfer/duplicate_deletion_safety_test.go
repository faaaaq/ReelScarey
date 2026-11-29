package transfer

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDuplicateKeeperFailurePreservesAndRequeuesOtherFiles(t *testing.T) {
	f := setupWorkflow(t)
	ctx := context.Background()
	scan := duplicateFixtureScan(t, f,
		"Anime/Hunter x Hunter (2011) [tmdb-46298]/Season 2/Hunter x Hunter - S02E63 - A x Hard x Master.mkv",
		"Anime/Hunter x Hunter (2011) [tmdb-46298]/Season 2/Hunter x Hunter - S02E63 - A x Hard x Master.mp4",
	)
	finishAutomatic(t, f, scan.ID)
	page, err := f.s.DuplicateGroups(ctx, scan.ID)
	if err != nil || len(page.Items) != 1 {
		t.Fatal(page, err)
	}
	group := page.Items[0]
	keep, other := group.Files[0], group.Files[1]
	f.probe.err = errors.New("generated probe failure")
	if _, err = f.s.ResolveDuplicate(ctx, scan.ID, DuplicateResolution{Key: group.Key, KeepFileID: keep.ID, Action: DuplicateDeleteOthers, Reviewed: true}); err != nil {
		t.Fatal(err)
	}
	for range 5 {
		worked, processErr := f.s.ProcessLibraryNext(ctx)
		if processErr != nil {
			t.Fatal(processErr)
		}
		if !worked {
			break
		}
	}
	for _, candidate := range group.Files {
		if _, statErr := os.Stat(candidate.FullPath); statErr != nil {
			t.Fatalf("a candidate was deleted after keeper verification failed: %s: %v", candidate.FullPath, statErr)
		}
	}
	var state, message string
	var pending int
	if err = f.db.QueryRow(`SELECT state,message,deletion_pending FROM library_scan_files WHERE id=?`, other.ID).Scan(&state, &message, &pending); err != nil {
		t.Fatal(err)
	}
	if state != "review" || pending != 0 {
		t.Fatalf("unselected candidate was not safely requeued: state=%q pending=%d message=%q", state, pending, message)
	}
	if err = f.db.QueryRow(`SELECT state FROM library_scan_files WHERE id=?`, keep.ID).Scan(&state); err != nil || state != "blocked" {
		t.Fatalf("failed keeper did not remain actionable: %q %v", state, err)
	}
	remaining, err := f.s.DuplicateGroups(ctx, scan.ID)
	if err != nil || len(remaining.Items) != 1 || len(remaining.Items[0].Files) != 1 || remaining.Items[0].Files[0].ID != other.ID {
		t.Fatalf("remaining candidate did not return to duplicate review: %+v %v", remaining, err)
	}
	blocked, err := f.s.DiscoveredFiles(ctx, scan.ID, 1, "blocked")
	if err != nil || len(blocked.Items) != 1 || blocked.Items[0].ID != keep.ID || blocked.Items[0].Duplicate {
		t.Fatalf("failed correction points to a nonexistent duplicate card: %+v %v", blocked.Items, err)
	}
}

func TestDuplicateKeeperMustRetainProtectedEpisodeLink(t *testing.T) {
	f := setupWorkflow(t)
	ctx := context.Background()
	scan := duplicateFixtureScan(t, f,
		"Anime/Hunter x Hunter (2011) [tmdb-46298]/Season 2/Hunter x Hunter - S02E63 - A x Hard x Master.mkv",
		"Anime/Hunter x Hunter (2011) [tmdb-46298]/Season 2/Hunter x Hunter - S02E63 - A x Hard x Master.mp4",
	)
	finishAutomatic(t, f, scan.ID)
	page, err := f.s.DuplicateGroups(ctx, scan.ID)
	if err != nil || len(page.Items) != 1 {
		t.Fatal(page, err)
	}
	group := page.Items[0]
	keep, other := group.Files[0], group.Files[1]
	if _, err = f.s.ResolveDuplicate(ctx, scan.ID, DuplicateResolution{Key: group.Key, KeepFileID: keep.ID, Action: DuplicateDeleteOthers, Reviewed: true}); err != nil {
		t.Fatal(err)
	}
	worked, err := f.s.ProcessLibraryNext(ctx)
	if err != nil || !worked {
		t.Fatal(worked, err)
	}
	// Keep the media row but remove its only link to the protected episode. A
	// state='registered' scan row alone must no longer authorize deletion.
	var revision int64
	if err = f.db.QueryRow(`SELECT revision FROM series_details WHERE media_id=?`, group.MediaID).Scan(&revision); err != nil {
		t.Fatal(err)
	}
	if err = f.s.RemoveEpisodeFile(ctx, group.MediaID, revision, group.Episode.EpisodeID, false); err != nil {
		t.Fatal(err)
	}
	worked, err = f.s.ProcessLibraryNext(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if worked {
		t.Fatal("deletion ran after the keeper lost its protected episode link")
	}
	if _, statErr := os.Stat(other.FullPath); statErr != nil {
		t.Fatalf("unselected file was deleted after keeper remapping: %v", statErr)
	}
	if err = f.s.SkipDiscovered(ctx, other.ID); err != nil {
		t.Fatalf("owner could not cancel the blocked deletion: %v", err)
	}
}

func TestCancelDuplicateDeletionRestoresStagedFile(t *testing.T) {
	f := setupWorkflow(t)
	ctx := context.Background()
	scan := duplicateFixtureScan(t, f,
		"Anime/Hunter x Hunter (2011) [tmdb-46298]/Season 2/Hunter x Hunter - S02E63 - A x Hard x Master.mkv",
		"Anime/Hunter x Hunter (2011) [tmdb-46298]/Season 2/Hunter x Hunter - S02E63 - A x Hard x Master.mp4",
	)
	finishAutomatic(t, f, scan.ID)
	page, err := f.s.DuplicateGroups(ctx, scan.ID)
	if err != nil || len(page.Items) != 1 {
		t.Fatal(page, err)
	}
	group := page.Items[0]
	keep, other := group.Files[0], group.Files[1]
	if _, err = f.s.ResolveDuplicate(ctx, scan.ID, DuplicateResolution{Key: group.Key, KeepFileID: keep.ID, Action: DuplicateDeleteOthers, Reviewed: true}); err != nil {
		t.Fatal(err)
	}
	// Register the keeper first. Deletion must not run before this point.
	worked, err := f.s.ProcessLibraryNext(ctx)
	if err != nil || !worked {
		t.Fatal(worked, err)
	}
	var keepState string
	if err = f.db.QueryRow(`SELECT state FROM library_scan_files WHERE id=?`, keep.ID).Scan(&keepState); err != nil || keepState != "registered" {
		t.Fatalf("keeper was not registered before deletion: %q %v", keepState, err)
	}
	var stage string
	if err = f.db.QueryRow(`SELECT deletion_stage FROM library_scan_files WHERE id=?`, other.ID).Scan(&stage); err != nil {
		t.Fatal(err)
	}
	stagedPath := filepath.Join(f.cfg.MediaDir, filepath.FromSlash(stage))
	if err = os.Rename(other.FullPath, stagedPath); err != nil {
		t.Fatal(err)
	}
	if err = f.s.SkipDiscovered(ctx, other.ID); err != nil {
		t.Fatal(err)
	}
	if _, statErr := os.Stat(other.FullPath); statErr != nil {
		t.Fatalf("cancellation did not restore the original: %v", statErr)
	}
	if _, statErr := os.Stat(stagedPath); !os.IsNotExist(statErr) {
		t.Fatalf("cancellation left a staged copy: %v", statErr)
	}
	var pending int
	if err = f.db.QueryRow(`SELECT deletion_pending FROM library_scan_files WHERE id=? AND state='review' AND deletion_keep_id=''`, other.ID).Scan(&pending); err != nil || pending != 0 {
		t.Fatalf("cancellation did not clear the journal: %d %v", pending, err)
	}
	if err = f.s.RemoveLibraryScan(ctx, scan.ID); err != nil {
		t.Fatalf("cancelled deletion left the scan unremovable: %v", err)
	}
}
