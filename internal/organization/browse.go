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

// BrowseListing is one level of a browsable root shown by the folder picker.
// Dir and Parent are relative to that root, and an empty Dir is the root
// itself.
type BrowseListing struct {
	Key       string        `json:"key"`
	Root      string        `json:"root"`
	Dir       string        `json:"dir"`
	Parent    string        `json:"parent"`
	Entries   []BrowseEntry `json:"entries"`
	Truncated bool          `json:"truncated"`
}

// browseLimit bounds one directory listing so a huge folder cannot stall the
// settings page.
const browseLimit = 2000

// BrowseFolders lists the sub-folders of one directory below a browsable root
// so the settings page can offer a picker instead of free-text paths. Only
// directories that would pass validateRoot are returned: dot-folders, symbolic
// links and files are skipped.
func (s *Service) BrowseFolders(ctx context.Context, key, rootID, dir string) (BrowseListing, error) {
	unlock := ReadMedia()
	defer unlock()
	if err := EnsureMediaAvailable(ctx, s.db); err != nil {
		return BrowseListing{}, err
	}
	rootID, root, err := s.browseRoot(rootID)
	if err != nil {
		return BrowseListing{}, err
	}
	defer root.Close()
	dir = normalizeRoot(dir)
	if dir == "." {
		dir = ""
	}
	if dir != "" && !validRelative(dir) {
		return BrowseListing{}, problem("unsafe_path", "Use a safe relative folder below the browsable root.")
	}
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
	out := BrowseListing{Key: key, Root: rootID, Dir: dir, Parent: browseParent(dir), Entries: make([]BrowseEntry, 0, len(entries)), Truncated: truncated}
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

// browseRoot opens one of the roots the picker may walk. The media root is the
// default; the downloads root is offered for the settings that name a folder
// below it.
func (s *Service) browseRoot(id string) (string, *os.Root, error) {
	switch id {
	case "", "media":
		root, _, err := s.openRoot("")
		return "media", root, err
	case "downloads":
		root, err := s.openDownloadsRoot()
		return "downloads", root, err
	default:
		return "", nil, problem("invalid_selection", "Choose the media root or the downloads root.")
	}
}

// openDownloadsRoot opens the downloads directory for browsing, refusing a
// mount that overlaps the config or media directories.
func (s *Service) openDownloadsRoot() (*os.Root, error) {
	resolved, err := filepath.EvalSymlinks(s.cfg.DownloadsDir)
	if err != nil {
		return nil, problem("storage_unavailable", "The downloads directory must exist and be accessible.")
	}
	resolved, err = filepath.Abs(resolved)
	if err != nil {
		return nil, err
	}
	for _, other := range []string{s.cfg.ConfigDir, s.cfg.MediaDir} {
		v, e := filepath.EvalSymlinks(other)
		if e != nil {
			return nil, problem("storage_unavailable", "Config and media directories must exist before browsing downloads.")
		}
		v, e = filepath.Abs(v)
		if e != nil {
			return nil, e
		}
		for _, pair := range [][2]string{{v, resolved}, {resolved, v}} {
			rel, e := filepath.Rel(pair[0], pair[1])
			if e == nil && (rel == "." || filepath.IsLocal(rel)) {
				return nil, problem("unsafe_roots", "Config, downloads and main media directories must not overlap.")
			}
		}
	}
	return os.OpenRoot(resolved)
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
