package organization

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// PreviewLibraryRelocate reviews moving one library's whole folder to a new
// relative folder below the media root. Nothing is written until the owner
// applies the plan, and the rename plus every registered path rewrite share one
// journal so a rollback restores both.
func (s *Service) PreviewLibraryRelocate(ctx context.Context, key, folder string) (Plan, error) {
	unlock := ReadMedia()
	defer unlock()
	return s.previewLibraryRelocate(ctx, key, folder)
}

func (s *Service) previewLibraryRelocate(ctx context.Context, key, folder string) (Plan, error) {
	if e := EnsureMediaAvailable(ctx, s.db); e != nil {
		return Plan{}, e
	}
	folder = normalizeRoot(folder)
	if !validRelative(folder) {
		return Plan{}, problem("invalid_organization", "Use a safe relative folder below the media root.")
	}
	root, resolved, err := s.openRoot("")
	if err != nil {
		return Plan{}, err
	}
	defer root.Close()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Plan{}, err
	}
	defer tx.Rollback()
	config, err := s.config(ctx, tx)
	if err != nil {
		return Plan{}, err
	}
	library, ok := findLibrary(config, key)
	if !ok {
		return Plan{}, problem("invalid_selection", "Choose a saved library.")
	}
	if strings.EqualFold(library.Folder, folder) {
		return Plan{}, problem("invalid_selection", "Choose a different folder for this library.")
	}
	for _, other := range config.Libraries {
		if other.Key == key {
			continue
		}
		if rootsOverlap(other.Folder, folder) {
			return Plan{}, problem("invalid_organization", "Library folders must be separate, non-overlapping folders.")
		}
	}
	exists, err := folderExists(root, library.Folder)
	if err != nil {
		return Plan{}, err
	}
	if !exists {
		return Plan{}, problem("invalid_selection", "This library folder does not exist yet. Change its folder instead of relocating it.")
	}
	taken, err := existsFolded(root, folder)
	if err != nil {
		return Plan{}, err
	}
	if taken {
		return Plan{}, problem("destination_exists", "The destination folder already exists. No files were changed.")
	}
	identity, directories, err := libraryFolderIdentity(root, library.Folder)
	if err != nil {
		return Plan{}, err
	}
	files, err := libraryFiles(ctx, tx, library.Folder, folder)
	if err != nil {
		return Plan{}, err
	}
	now := time.Now().Unix()
	p := Plan{
		ID: id(), State: "review", ConfigRevision: config.Revision, Root: resolved,
		Phase: "planned", Created: now, Updated: now, Files: files,
		LibraryMove: &LibraryMove{Key: key, From: library.Folder, To: folder, Identity: identity, Directories: directories, Files: len(files)},
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return Plan{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO organization_plans(id,state,snapshot,created_at,updated_at) VALUES(?,'review',?,?,?)`, p.ID, string(raw), now, now); err != nil {
		return Plan{}, err
	}
	return p, tx.Commit()
}

// libraryFiles lists every registered path below one library folder with its
// reviewed destination. Companions travel with their video, so subtitles and
// sidecars keep their place inside the moved folder.
func libraryFiles(ctx context.Context, q query, from, to string) ([]PlannedFile, error) {
	rows, err := q.QueryContext(ctx, `SELECT id,COALESCE(movie_id,series_id),relative_path,size_bytes,sha256 FROM media_files WHERE relative_path>=? COLLATE NOCASE AND relative_path<? COLLATE NOCASE ORDER BY id LIMIT 20001`, strings.ToLower(from)+"/", strings.ToLower(from)+"0")
	if err != nil {
		return nil, err
	}
	out := []PlannedFile{}
	for rows.Next() {
		var v PlannedFile
		if err = rows.Scan(&v.FileID, &v.MediaID, &v.Source, &v.Size, &v.SHA); err != nil {
			rows.Close()
			return nil, err
		}
		if !strings.HasPrefix(strings.ToLower(v.Source), strings.ToLower(from)+"/") {
			continue
		}
		v.Destination = to + strings.TrimPrefix(v.Source, from)
		v.Companions = []Companion{}
		out = append(out, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if len(out) > 20000 {
		return nil, problem("folder_too_large", "This library holds more than 20000 registered files. Relocate it in smaller steps.")
	}
	for n := range out {
		v := &out[n]
		subs, e := q.QueryContext(ctx, `SELECT relative_path FROM subtitles WHERE media_file_id=? AND relative_path<>'' UNION SELECT destination FROM subtitle_imports WHERE media_file_id=? AND phase='committed'`, v.FileID, v.FileID)
		if e != nil {
			return nil, e
		}
		for subs.Next() {
			var name string
			if e = subs.Scan(&name); e != nil {
				subs.Close()
				return nil, e
			}
			if !strings.HasPrefix(strings.ToLower(name), strings.ToLower(from)+"/") {
				continue
			}
			v.Companions = append(v.Companions, Companion{Source: name, Destination: to + strings.TrimPrefix(name, from)})
		}
		e = subs.Err()
		subs.Close()
		if e != nil {
			return nil, e
		}
	}
	return out, nil
}

// libraryFolderIdentity returns the reviewed directory identity and the number
// of nested directories, so an apply can tell our own rename from a folder that
// was replaced between review and execution.
func libraryFolderIdentity(root *os.Root, folder string) (string, int, error) {
	if err := segments(root, folder, false); err != nil {
		return "", 0, err
	}
	f, err := root.Open(filepath.FromSlash(folder))
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", 0, err
	}
	if !info.IsDir() {
		return "", 0, problem("unsafe_path", "The library folder must be a directory.")
	}
	identity, err := identity(f)
	if err != nil {
		return "", 0, err
	}
	directories := 0
	var walk func(string, int) error
	walk = func(dir string, depth int) error {
		if depth > 20 {
			return nil
		}
		entries, e := os.ReadDir(filepath.Join(root.Name(), filepath.FromSlash(dir)))
		if e != nil {
			return e
		}
		for _, entry := range entries {
			if entry.IsDir() {
				directories++
				if e = walk(dir+"/"+entry.Name(), depth+1); e != nil {
					return e
				}
			}
		}
		return nil
	}
	if err = walk(folder, 0); err != nil {
		return "", 0, err
	}
	return identity, directories, nil
}

func (s *Service) validateLibraryMove(ctx context.Context, root *os.Root, q query, p Plan, moved bool) error {
	c, err := s.config(ctx, q)
	if err != nil {
		return err
	}
	library, ok := findLibrary(c, p.LibraryMove.Key)
	if !ok {
		return problem("revision_conflict", "This library no longer exists.")
	}
	// The saved folder is still the reviewed source until the plan commits, so
	// both the pre-rename and post-rename checks expect it unchanged.
	if !strings.EqualFold(library.Folder, p.LibraryMove.From) {
		return problem("revision_conflict", "This library's folder changed after review. Create a new review.")
	}
	// Before the rename, a settings change is unrelated state we must not apply
	// against. After our own rename, the folder on disk and its reviewed
	// identity prove this plan already moved it, so a settings revision bump
	// (for example an unrelated scan-root edit) must not strand the plan. The
	// admission check also arrives here with moved=false, so it recognises the
	// same completed rename from the reviewed destination identity.
	if !moved && c.Revision != p.ConfigRevision {
		source, err := folderExists(root, p.LibraryMove.From)
		if err != nil {
			return err
		}
		destination, err := folderExists(root, p.LibraryMove.To)
		if err != nil {
			return err
		}
		if source || !destination {
			return problem("revision_conflict", "Library settings changed after review. Create a new review.")
		}
		moved = true
	}
	if moved {
		for _, other := range c.Libraries {
			if other.Key == p.LibraryMove.Key {
				continue
			}
			if rootsOverlap(other.Folder, p.LibraryMove.To) {
				return problem("revision_conflict", "Another library now uses the destination folder. Create a new review.")
			}
		}
	}
	source, destination := p.LibraryMove.From, p.LibraryMove.To
	// The data lives in the source before the rename and in the destination
	// after it; the registered paths stay on the source prefix until the
	// reference rewrite runs.
	current := source
	if moved {
		current = destination
	}
	exists, err := folderExists(root, source)
	if err != nil {
		return err
	}
	if exists == moved {
		return problem("source_changed", "The reviewed folder locations changed; both locations were retained for review.")
	}
	taken, err := folderExists(root, destination)
	if err != nil {
		return err
	}
	if taken != moved {
		return problem("source_changed", "The reviewed folder locations changed; both locations were retained for review.")
	}
	identity, directories, err := libraryFolderIdentity(root, current)
	if err != nil {
		return err
	}
	if identity != p.LibraryMove.Identity || directories != p.LibraryMove.Directories {
		return problem("source_changed", "The library folder or its contents changed after review.")
	}
	files, err := libraryFiles(ctx, q, source, destination)
	if err != nil {
		return err
	}
	if len(files) != len(p.Files) {
		return problem("revision_conflict", "The library's registered files changed after review. Create a new review.")
	}
	for n, v := range p.Files {
		if files[n].FileID != v.FileID || files[n].Source != v.Source || files[n].SHA != v.SHA || files[n].Size != v.Size {
			return problem("revision_conflict", "A registered file changed after review. Create a new review.")
		}
	}
	return nil
}

func (s *Service) executeLibraryMove(ctx context.Context, p *Plan) error {
	root, _, err := s.openRoot(p.Root)
	if err != nil {
		return err
	}
	defer root.Close()
	if p.Phase == "committed" {
		return s.finishOrganization(ctx, p)
	}
	src, err := folderExists(root, p.LibraryMove.From)
	if err != nil {
		return err
	}
	dst, err := folderExists(root, p.LibraryMove.To)
	if err != nil {
		return err
	}
	if src && dst || !src && !dst {
		return problem("source_changed", "The reviewed folder locations changed; both locations were retained for review.")
	}
	if src {
		tx, e := s.db.BeginTx(ctx, nil)
		if e != nil {
			return e
		}
		e = s.validateLibraryMove(ctx, root, tx, *p, false)
		if e == nil {
			e = tx.Commit()
		} else {
			tx.Rollback()
		}
		if e != nil {
			return e
		}
		if err = renameLibraryFolder(root, p.LibraryMove.From, p.LibraryMove.To); err != nil {
			return err
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = s.validateLibraryMove(ctx, root, tx, *p, true); err != nil {
		return err
	}
	if err = s.commitFolderReferences(ctx, tx, p); err != nil {
		return err
	}
	if err = s.setLibraryFolder(ctx, tx, p.LibraryMove.Key, p.LibraryMove.To); err != nil {
		return err
	}
	p.Phase = "committed"
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE organization_plans SET snapshot=?,updated_at=unixepoch() WHERE id=?`, string(raw), p.ID); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return s.finishOrganization(ctx, p)
}

// renameLibraryFolder renames one directory inside the media root without
// replacing an existing destination. It is portable, unlike the Linux-only
// whole-folder move, because a library relocation is a single rename.
func renameLibraryFolder(root *os.Root, source, destination string) error {
	// A top-level library folder has no parent segment to check.
	for _, name := range []string{source, destination} {
		dir := path.Dir(name)
		if dir == "." {
			continue
		}
		if err := segments(root, dir, true); err != nil {
			return err
		}
		if err := root.MkdirAll(filepath.FromSlash(dir), 0755); err != nil {
			return err
		}
	}
	taken, err := existsFolded(root, destination)
	if err != nil {
		return err
	}
	if taken {
		return problem("destination_exists", "The destination folder already exists.")
	}
	if err = root.Rename(filepath.FromSlash(source), filepath.FromSlash(destination)); err != nil {
		if errors.Is(err, os.ErrExist) {
			return problem("destination_exists", "The destination folder already exists.")
		}
		return err
	}
	return nil
}

// setLibraryFolder records the new folder and rewrites this library's saved
// scan roots that lived inside the old folder, so discovery keeps following the
// files that just moved.
func (s *Service) setLibraryFolder(ctx context.Context, tx *sql.Tx, key, folder string) error {
	var raw string
	if err := tx.QueryRowContext(ctx, `SELECT libraries FROM organization_config WHERE id=1`).Scan(&raw); err != nil {
		return err
	}
	var libraries []Library
	if err := json.Unmarshal([]byte(raw), &libraries); err != nil {
		return err
	}
	from, found := "", false
	for n := range libraries {
		if libraries[n].Key == key {
			from, found = libraries[n].Folder, true
			libraries[n].Folder = folder
		}
	}
	if !found {
		return problem("invalid_selection", "This library no longer exists.")
	}
	out, err := json.Marshal(libraries)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE organization_config SET libraries=?,revision=revision+1 WHERE id=1`, string(out)); err != nil {
		return err
	}
	_, roots, err := rootsStateIn(ctx, tx)
	if err != nil {
		return err
	}
	paths, ok := roots[key]
	if !ok || len(paths) == 0 {
		return nil
	}
	moved := make([]string, 0, len(paths))
	for _, p := range paths {
		if strings.HasPrefix(strings.ToLower(p), strings.ToLower(from)+"/") {
			p = folder + strings.TrimPrefix(p, from)
		}
		moved = append(moved, p)
	}
	return s.saveRoots(ctx, tx, map[string][]string{key: moved})
}
