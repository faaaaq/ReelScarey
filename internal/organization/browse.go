package organization

import (
	"context"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// BrowseEntry is one sub-folder offered by the in-app folder picker.
type BrowseEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// BrowseListing is one level of the media root shown by the folder picker.
// Dir and Parent are relative to the media root, and an empty Dir is the root
// itself.
type BrowseListing struct {
	Key       string        `json:"key"`
	Dir       string        `json:"dir"`
	Parent    string        `json:"parent"`
	Entries   []BrowseEntry `json:"entries"`
	Truncated bool          `json:"truncated"`
}

// browseLimit bounds one directory listing so a huge folder cannot stall the
// settings page.
const browseLimit = 2000

// BrowseFolders lists the sub-folders of one directory below the media root so
// the settings page can offer a picker instead of free-text paths. Only
// directories that would pass validateRoot are returned: dot-folders, symbolic
// links and files are skipped.
func (s *Service) BrowseFolders(ctx context.Context, key, dir string) (BrowseListing, error) {
	unlock := ReadMedia()
	defer unlock()
	if err := EnsureMediaAvailable(ctx, s.db); err != nil {
		return BrowseListing{}, err
	}
	dir = normalizeRoot(dir)
	if dir == "." {
		dir = ""
	}
	if dir != "" && !validRelative(dir) {
		return BrowseListing{}, problem("unsafe_path", "Use a safe relative folder below the media root.")
	}
	root, _, err := s.openRoot("")
	if err != nil {
		return BrowseListing{}, err
	}
	defer root.Close()
	if dir != "" {
		if err = segments(root, dir, false); err != nil {
			return BrowseListing{}, err
		}
	}
	target := "."
	if dir != "" {
		target = filepath.FromSlash(dir)
	}
	folder, err := root.Open(target)
	if err != nil {
		return BrowseListing{}, err
	}
	defer folder.Close()
	entries, err := folder.ReadDir(browseLimit + 1)
	if err != nil && !errors.Is(err, io.EOF) {
		return BrowseListing{}, err
	}
	truncated := len(entries) > browseLimit
	if truncated {
		entries = entries[:browseLimit]
	}
	out := BrowseListing{Key: key, Dir: dir, Parent: browseParent(dir), Entries: make([]BrowseEntry, 0, len(entries)), Truncated: truncated}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") || entry.Type()&os.ModeSymlink != 0 || !entry.IsDir() {
			continue
		}
		out.Entries = append(out.Entries, BrowseEntry{Name: name, Path: path.Join(dir, name)})
	}
	sort.Slice(out.Entries, func(a, b int) bool {
		return strings.ToLower(out.Entries[a].Name) < strings.ToLower(out.Entries[b].Name)
	})
	return out, nil
}

// browseParent returns the folder one level above dir, or "" at the media root.
func browseParent(dir string) string {
	if dir == "" {
		return ""
	}
	parent := path.Dir(dir)
	if parent == "." || parent == "/" {
		return ""
	}
	return parent
}
