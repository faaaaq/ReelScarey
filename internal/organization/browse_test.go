package organization

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestBrowseFoldersListsOnlySafeSubfolders(t *testing.T) {
	ctx := context.Background()
	f := newReviewFixture(t)
	for _, dir := range []string{"Movies/4K", "Movies/Extras", "Movies/.hidden", "Films"} {
		if err := os.MkdirAll(filepath.Join(f.cfg.MediaDir, filepath.FromSlash(dir)), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(f.cfg.MediaDir, "Movies", "note.txt"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := f.s.BrowseFolders(ctx, "movies", "")
	if err != nil {
		t.Fatal(err)
	}
	if root.Dir != "" || root.Parent != "" {
		t.Fatalf("root listing: %+v", root)
	}
	names := make([]string, 0, len(root.Entries))
	for _, entry := range root.Entries {
		names = append(names, entry.Name)
	}
	if len(names) != 2 || names[0] != "Films" || names[1] != "Movies" {
		t.Fatalf("root entries: %v", names)
	}
	nested, err := f.s.BrowseFolders(ctx, "movies", "Movies")
	if err != nil {
		t.Fatal(err)
	}
	if nested.Parent != "" || nested.Dir != "Movies" {
		t.Fatalf("nested listing: %+v", nested)
	}
	if len(nested.Entries) != 2 || nested.Entries[0].Path != "Movies/4K" || nested.Entries[1].Path != "Movies/Extras" {
		t.Fatalf("nested entries: %+v", nested.Entries)
	}
	deep, err := f.s.BrowseFolders(ctx, "movies", "Movies/4K")
	if err != nil {
		t.Fatal(err)
	}
	if deep.Parent != "Movies" || len(deep.Entries) != 0 {
		t.Fatalf("deep listing: %+v", deep)
	}
}

func TestBrowseFoldersRejectsUnsafePaths(t *testing.T) {
	ctx := context.Background()
	f := newReviewFixture(t)
	for _, dir := range []string{"../outside", "Movies/../..", "C:/Windows"} {
		if _, err := f.s.BrowseFolders(ctx, "movies", dir); err == nil {
			t.Fatalf("expected a rejection for %q", dir)
		}
	}
	if _, err := f.s.BrowseFolders(ctx, "movies", "Missing"); err == nil {
		t.Fatal("expected a rejection for a missing folder")
	}
}
