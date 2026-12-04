package organization

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// A crash after the folder rename but before the reference commit must resume
// even if an unrelated settings save bumps the configuration revision in
// between: the destination identity proves the rename is this plan's own work.
func TestLibraryRelocationResumesAfterRenameAndRevisionBump(t *testing.T) {
	ctx := context.Background()
	f := newReviewFixture(t)
	f.movie(t, 1, "Movies/Titles/first.mkv", []byte("original movie"))
	plan, err := f.s.PreviewLibraryRelocate(ctx, "movies", "Films")
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a crash immediately after the rename and before the journal
	// records the new folder and rewrites registered paths.
	if err = os.Rename(filepath.Join(f.cfg.MediaDir, "Movies"), filepath.Join(f.cfg.MediaDir, "Films")); err != nil {
		t.Fatal(err)
	}
	// An unrelated settings save bumps the configuration revision while the
	// plan is still waiting to be applied.
	config, err := f.s.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for n := range config.Libraries {
		if config.Libraries[n].Key == "movies" {
			config.Libraries[n].Name = "Films"
		}
	}
	if _, err = f.s.Update(ctx, config); err != nil {
		t.Fatal(err)
	}
	bumped, err := f.s.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if bumped.Revision == plan.ConfigRevision {
		t.Fatalf("config revision was not bumped: %d", bumped.Revision)
	}
	if _, err = f.s.Apply(ctx, plan.ID); err != nil {
		t.Fatal(err)
	}
	if err = New(f.db, f.cfg).Tick(ctx); err != nil {
		t.Fatal(err)
	}
	done, err := f.s.Plan(ctx, plan.ID)
	if err != nil || done.State != "completed" || done.Phase != "committed" {
		t.Fatalf("move did not complete: %+v %v", done, err)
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
	saved, err := f.s.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	library, ok := findLibrary(saved, "movies")
	if !ok || library.Folder != "Films" {
		t.Fatalf("library: %+v", library)
	}
}
