package organization

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestLibraryRelocationMovesFolderAndRewritesPaths(t *testing.T) {
	ctx := context.Background()
	f := newReviewFixture(t)
	f.movie(t, 1, "Movies/Titles/first.mkv", []byte("original movie"))
	plan, err := f.s.PreviewLibraryRelocate(ctx, "movies", "Films")
	if err != nil {
		t.Fatal(err)
	}
	if plan.LibraryMove == nil || plan.LibraryMove.From != "Movies" || plan.LibraryMove.To != "Films" {
		t.Fatalf("move: %+v", plan.LibraryMove)
	}
	if len(plan.Files) != 1 || plan.Files[0].Destination != "Films/Titles/first.mkv" {
		t.Fatalf("files: %+v", plan.Files)
	}
	if _, err = f.s.Apply(ctx, plan.ID); err != nil {
		t.Fatal(err)
	}
	if err = New(f.db, f.cfg).Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(f.cfg.MediaDir, "Films", "Titles", "first.mkv")); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(f.cfg.MediaDir, "Movies")); !os.IsNotExist(err) {
		t.Fatalf("old folder remains: %v", err)
	}
	var registered string
	if err = f.db.QueryRow(`SELECT relative_path FROM media_files WHERE movie_id=1`).Scan(&registered); err != nil {
		t.Fatal(err)
	}
	if registered != "Films/Titles/first.mkv" {
		t.Fatalf("registered path: %q", registered)
	}
	config, err := f.s.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	library, ok := findLibrary(config, "movies")
	if !ok || library.Folder != "Films" || library.Path != filepath.ToSlash(filepath.Join(f.cfg.MediaDir, "Films")) {
		t.Fatalf("library: %+v", library)
	}
	if len(library.ScanRoots) != 1 || library.ScanRoots[0].Path != "Films" || !library.ScanRoots[0].Default {
		t.Fatalf("scan roots: %+v", library.ScanRoots)
	}
}

func TestLibraryRelocationRefusesAnExistingDestination(t *testing.T) {
	ctx := context.Background()
	f := newReviewFixture(t)
	f.movie(t, 1, "Movies/Titles/first.mkv", []byte("original movie"))
	if err := os.MkdirAll(filepath.Join(f.cfg.MediaDir, "Films"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.PreviewLibraryRelocate(ctx, "movies", "Films"); err == nil {
		t.Fatal("expected a destination_exists error")
	}
	if _, err := os.Stat(filepath.Join(f.cfg.MediaDir, "Movies", "Titles", "first.mkv")); err != nil {
		t.Fatalf("review moved files: %v", err)
	}
}

func TestLibraryRelocationRollsBack(t *testing.T) {
	ctx := context.Background()
	f := newReviewFixture(t)
	f.movie(t, 1, "Movies/Titles/first.mkv", []byte("original movie"))
	plan, err := f.s.PreviewLibraryRelocate(ctx, "movies", "Films")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.s.Apply(ctx, plan.ID); err != nil {
		t.Fatal(err)
	}
	if err = New(f.db, f.cfg).Tick(ctx); err != nil {
		t.Fatal(err)
	}
	undo, err := f.s.PreviewRollback(ctx, plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	if undo.LibraryMove == nil || undo.LibraryMove.To != "Movies" {
		t.Fatalf("undo: %+v", undo.LibraryMove)
	}
	if _, err = f.s.Apply(ctx, undo.ID); err != nil {
		t.Fatal(err)
	}
	if err = New(f.db, f.cfg).Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(f.cfg.MediaDir, "Movies", "Titles", "first.mkv")); err != nil {
		t.Fatal(err)
	}
	var registered string
	if err = f.db.QueryRow(`SELECT relative_path FROM media_files WHERE movie_id=1`).Scan(&registered); err != nil {
		t.Fatal(err)
	}
	if registered != "Movies/Titles/first.mkv" {
		t.Fatalf("registered path: %q", registered)
	}
}

func TestLibrarySaveWritesFoldersAndScanRootsTogether(t *testing.T) {
	ctx := context.Background()
	f := newReviewFixture(t)
	for _, dir := range []string{"Movies", "TV Shows", "Anime", "Movies 4K"} {
		if err := os.MkdirAll(filepath.Join(f.cfg.MediaDir, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	config, err := f.s.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for n := range config.Libraries {
		if config.Libraries[n].Key == "movies" {
			config.Libraries[n].Folder = "Films"
			config.Libraries[n].ScanRoots = []ScanRoot{{Path: "Movies 4K"}}
		}
	}
	if err = os.MkdirAll(filepath.Join(f.cfg.MediaDir, "Films"), 0700); err != nil {
		t.Fatal(err)
	}
	saved, err := f.s.Update(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	library, _ := findLibrary(saved, "movies")
	if library.Folder != "Films" {
		t.Fatalf("folder: %q", library.Folder)
	}
	if !library.ScanRootsSet || len(library.ScanRoots) != 1 || library.ScanRoots[0].Path != "Movies 4K" {
		t.Fatalf("scan roots: %+v", library.ScanRoots)
	}
	revision, roots, err := f.s.rootsState(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if revision < 2 || len(roots["movies"]) != 1 || roots["movies"][0] != "Movies 4K" {
		t.Fatalf("stored roots: %d %v", revision, roots)
	}
}
