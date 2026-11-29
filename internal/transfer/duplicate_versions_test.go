package transfer

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestDuplicateKeepVersionsRegistersEveryFile(t *testing.T) {
	f := setupWorkflow(t)
	ctx := context.Background()
	scan := duplicateFixtureScan(t, f,
		"Anime/Hunter x Hunter (2011) [tmdb-46298]/Season 2/Hunter x Hunter - S02E63 - A x Hard x Master.mkv",
		"Anime/Hunter x Hunter (2011) [tmdb-46298]/Season 2/Hunter x Hunter - S02E63 - A x Hard x Master.mp4",
	)
	finishAutomatic(t, f, scan.ID)
	page, err := f.s.DuplicateGroups(ctx, scan.ID)
	if err != nil || len(page.Items) != 1 || len(page.Items[0].Files) != 2 {
		t.Fatalf("duplicate fixture did not form one group: %+v %v", page, err)
	}
	group := page.Items[0]
	additional, err := f.s.ResolveDuplicate(ctx, scan.ID, DuplicateResolution{Key: group.Key, KeepFileID: group.Files[0].ID, Action: DuplicateKeepVersions, Reviewed: true})
	if err != nil || additional != 1 {
		t.Fatalf("keep-versions resolution failed: %d %v", additional, err)
	}
	for range 20 {
		worked, processErr := f.s.ProcessLibraryNext(ctx)
		if processErr != nil {
			t.Fatal(processErr)
		}
		if !worked {
			break
		}
	}
	var files, links, registered int
	if err = f.db.QueryRow(`SELECT COUNT(*) FROM media_files`).Scan(&files); err != nil || files != 2 {
		t.Fatalf("keep versions registered %d files, want 2: %v", files, err)
	}
	if err = f.db.QueryRow(`SELECT COUNT(*) FROM episode_files WHERE episode_id=(SELECT id FROM episodes LIMIT 1)`).Scan(&links); err != nil || links != 2 {
		t.Fatalf("episode has %d versions, want 2: %v", links, err)
	}
	if err = f.db.QueryRow(`SELECT COUNT(*) FROM library_scan_files WHERE state='registered' AND allow_versions=1`).Scan(&registered); err != nil || registered != 2 {
		t.Fatalf("version intent was not preserved through verification: %d %v", registered, err)
	}
	for _, candidate := range group.Files {
		if _, statErr := os.Stat(candidate.FullPath); statErr != nil {
			t.Fatalf("kept version is missing: %s: %v", candidate.FullPath, statErr)
		}
	}
	remaining, err := f.s.DuplicateGroups(ctx, scan.ID)
	if err != nil || len(remaining.Items) != 0 {
		t.Fatalf("resolved versions remain in review: %+v %v", remaining, err)
	}
}

func TestDuplicateDeletionRecoversCrashBetweenStageAndJournal(t *testing.T) {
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
	keep, remove := group.Files[0], group.Files[1]
	if _, err = f.s.ResolveDuplicate(ctx, scan.ID, DuplicateResolution{Key: group.Key, KeepFileID: keep.ID, Action: DuplicateDeleteOthers, Reviewed: true}); err != nil {
		t.Fatal(err)
	}
	var stage string
	if err = f.db.QueryRow(`SELECT deletion_stage FROM library_scan_files WHERE id=? AND deletion_pending=1`, remove.ID).Scan(&stage); err != nil {
		t.Fatal(err)
	}
	stagedPath := filepath.Join(f.cfg.MediaDir, filepath.FromSlash(stage))
	if err = os.Rename(remove.FullPath, stagedPath); err != nil {
		t.Fatal(err)
	}
	// The row still says pending 1, exactly as after a crash between rename and
	// the pending-2 update. The worker must discover the staged inode and finish.
	for range 20 {
		worked, processErr := f.s.ProcessLibraryNext(ctx)
		if processErr != nil {
			t.Fatal(processErr)
		}
		if !worked {
			break
		}
	}
	if _, statErr := os.Stat(remove.FullPath); !os.IsNotExist(statErr) {
		t.Fatalf("original duplicate path remains: %v", statErr)
	}
	if _, statErr := os.Stat(stagedPath); !os.IsNotExist(statErr) {
		t.Fatalf("staged duplicate path remains: %v", statErr)
	}
	var pending int
	if err = f.db.QueryRow(`SELECT deletion_pending FROM library_scan_files WHERE id=? AND state='skipped'`, remove.ID).Scan(&pending); err != nil || pending != 0 {
		t.Fatalf("deletion journal was not finalized: %d %v", pending, err)
	}
	if _, statErr := os.Stat(keep.FullPath); statErr != nil {
		t.Fatalf("selected version was not preserved: %v", statErr)
	}
}
