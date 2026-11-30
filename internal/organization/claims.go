package organization

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strings"
)

// maxConcurrentPlans bounds how many non-conflicting plans the worker runs at
// once. The database pool opens four connections, so three plans plus one
// request keeps the busy timeout out of reach.
const maxConcurrentPlans = 3

// claimSet is the set of library resources a plan touches while it runs. Two
// plans may execute at the same time only when their claim sets are disjoint:
// that is what "does not directly interfere" means here. A plan whose payload
// yields no resource at all claims the whole library, which is the safe
// default for any kind this file does not understand.
type claimSet struct {
	files   map[string]struct{}
	dirs    map[string]struct{}
	titles  map[string]struct{}
	library bool
}

func newClaimSet() claimSet {
	return claimSet{
		files:  map[string]struct{}{},
		dirs:   map[string]struct{}{},
		titles: map[string]struct{}{},
	}
}

// claimPath normalizes a reviewed path so two spellings of the same location
// compare equal. Reviewed paths are root-relative slash paths; the fold also
// covers the Windows case-insensitive filesystem.
func claimPath(name string) string {
	name = strings.TrimSpace(strings.ReplaceAll(name, `\`, "/"))
	if name == "" {
		return ""
	}
	cleaned := path.Clean(name)
	if cleaned == "." || cleaned == "/" {
		return ""
	}
	return strings.ToLower(cleaned)
}

func (c *claimSet) addFile(name string) {
	if v := claimPath(name); v != "" {
		c.files[v] = struct{}{}
	}
}

func (c *claimSet) addDir(name string) {
	if v := claimPath(name); v != "" {
		c.dirs[v] = struct{}{}
	}
}

func (c *claimSet) addTitle(id int64) {
	if id > 0 {
		c.titles[fmt.Sprintf("media:%d", id)] = struct{}{}
	}
}

func (c *claimSet) empty() bool {
	return len(c.files) == 0 && len(c.dirs) == 0 && len(c.titles) == 0
}

// planClaims derives the resources a saved plan will touch from its reviewed
// snapshot. It reads only immutable review data, so a committed deletion keeps
// conflicting with a later job even after its catalog rows are gone.
func planClaims(p *Plan) claimSet {
	c := newClaimSet()
	switch {
	case p.TrackCleanup != nil:
		for _, target := range p.TrackCleanup.Targets {
			c.addFile(target.Path)
		}
		for _, sidecar := range p.TrackCleanup.Sidecars {
			c.addFile(sidecar.Source)
			c.addFile(sidecar.Destination)
		}
	case p.Removal != nil:
		for _, asset := range p.Removal.Assets {
			c.addFile(asset.Source)
			c.addFile(asset.Destination)
		}
		for _, name := range p.Removal.Paths {
			c.addFile(name)
		}
		c.addTitle(p.Removal.MediaID)
		if p.Removal.Selection == "titles" {
			for _, id := range p.Removal.IDs {
				c.addTitle(id)
			}
		}
	case p.Replacement != nil:
		c.addFile(p.Replacement.Original.Source)
		c.addFile(p.Replacement.Before.Path)
		c.addFile(p.Replacement.After.Path)
		c.addTitle(p.Replacement.MediaID)
	case p.FolderMove != nil:
		c.addDir(p.FolderMove.Source)
		c.addDir(p.FolderMove.Destination)
		for _, file := range p.FolderMove.Inventory.Files {
			c.addFile(file.Source)
			c.addFile(file.Destination)
		}
		for _, dir := range p.FolderMove.Inventory.Directories {
			c.addDir(dir.Path)
		}
	default:
		for _, file := range p.Files {
			c.addFile(file.Source)
			c.addFile(file.Destination)
			for _, companion := range file.Companions {
				c.addFile(companion.Source)
				c.addFile(companion.Destination)
			}
		}
		c.addTitle(p.EntireMediaID)
	}
	if c.empty() {
		c.library = true
	}
	return c
}

// underAny reports whether name is one of dirs or lives below one of them.
func underAny(name string, dirs map[string]struct{}) bool {
	for dir := range dirs {
		if name == dir || strings.HasPrefix(name, dir+"/") {
			return true
		}
	}
	return false
}

// conflictsWith reports whether two plans touch the same resource. A folder
// move claims its whole subtree, and two jobs for the same title conflict even
// when their individual files differ.
func (c claimSet) conflictsWith(other claimSet) bool {
	if c.library || other.library {
		return true
	}
	for file := range c.files {
		if _, ok := other.files[file]; ok {
			return true
		}
		if underAny(file, other.dirs) {
			return true
		}
	}
	for file := range other.files {
		if underAny(file, c.dirs) {
			return true
		}
	}
	for dir := range c.dirs {
		if underAny(dir, other.dirs) {
			return true
		}
	}
	for dir := range other.dirs {
		if underAny(dir, c.dirs) {
			return true
		}
	}
	for title := range c.titles {
		if _, ok := other.titles[title]; ok {
			return true
		}
	}
	return false
}

// keys lists the claimed resources for the live monitor. It is sorted so the
// response is stable between polls.
func (c claimSet) keys() []string {
	out := make([]string, 0, len(c.files)+len(c.dirs)+len(c.titles)+1)
	if c.library {
		out = append(out, "library")
	}
	for file := range c.files {
		out = append(out, "file:"+file)
	}
	for dir := range c.dirs {
		out = append(out, "dir:"+dir)
	}
	for title := range c.titles {
		out = append(out, "title:"+title)
	}
	sort.Strings(out)
	return out
}

// ensurePlanQueueAvailable admits a plan to the queue when no other queued or
// running plan claims the same resources. It replaces the former library-wide
// fence: unrelated jobs may wait side by side, and the worker runs them
// together. Unsafe journals and reviewed subtitle edits still stop everything,
// because those need a human decision before more media work starts.
func ensurePlanQueueAvailable(ctx context.Context, q query, p Plan) error {
	var unresolved int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM organization_plans WHERE state='failed' AND id<>? AND `+unsafeOrganizationFailure, p.ID).Scan(&unresolved); err != nil {
		return err
	}
	if unresolved != 0 {
		return problem("organization_busy", "Resolve the interrupted organization job before queueing more media work.")
	}
	if err := ensureSubtitlesAvailable(ctx, q); err != nil {
		return err
	}
	rows, err := q.QueryContext(ctx, `SELECT id,snapshot FROM organization_plans WHERE state IN ('queued','running') AND id<>? ORDER BY created_at,id`, p.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	mine := planClaims(&p)
	for rows.Next() {
		var id, raw string
		if err = rows.Scan(&id, &raw); err != nil {
			return err
		}
		var other Plan
		if err = json.Unmarshal([]byte(raw), &other); err != nil {
			return err
		}
		if !mine.conflictsWith(planClaims(&other)) {
			continue
		}
		return &Error{
			Code:    "media_busy",
			Message: fmt.Sprintf("%s is using the files you selected. Other jobs keep running; this one waits for it. Open its live monitor, or stop it from there, then apply again.", activeLabels[activeKind(other)]),
			PlanID:  id,
		}
	}
	return rows.Err()
}
