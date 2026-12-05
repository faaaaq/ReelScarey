package organization

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMediaServerPresetsCarryDistinctCanonicalProviderTags(t *testing.T) {
	f := newReviewFixture(t)
	ctx := context.Background()
	year := 2026
	for _, tc := range []struct{ preset, tag string }{{"plex", "{tmdb-123}"}, {"jellyfin", "[tmdbid-123]"}, {"emby", "[tmdbid=123]"}} {
		t.Run(tc.preset, func(t *testing.T) {
			c, e := f.s.Get(ctx)
			if e != nil {
				t.Fatal(e)
			}
			c.Libraries[0].Preset = tc.preset
			c, e = f.s.Update(ctx, c)
			if e != nil {
				t.Fatal(e)
			}
			name, e := Destination(Snapshot{Library: c.Libraries[0], Content: Content{Kind: "movie", Title: "Example", Year: &year, TMDbID: 123}}, nil, "owned.mkv")
			if e != nil || strings.Count(name, tc.tag) != 2 || !strings.HasSuffix(name, ".mkv") {
				t.Fatal("server provider tag missing or extension changed", name, e)
			}
		})
	}
}

// The built-in Anime library keeps one flat catalog for movies and shows, while
// other mixed collections keep the Movies and TV Shows leaves media servers
// expect. Existing Anime registrations keep whatever path they were saved with.
func TestAnimeLibraryOrganizesFlatWhileMixedCollectionsKeepContentLeaves(t *testing.T) {
	f := newReviewFixture(t)
	ctx := context.Background()
	year := 2026
	c, err := f.s.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	anime := -1
	for n := range c.Libraries {
		if c.Libraries[n].Key == "anime" {
			anime = n
		}
	}
	if anime < 0 {
		t.Fatal("built-in Anime library missing")
	}
	c.Libraries[anime].Preset = "emby"
	c.Libraries = append(c.Libraries, Library{Key: "family", Name: "Family", Folder: "Family", Content: "mixed", Preset: "emby"})
	if c, err = f.s.Update(ctx, c); err != nil {
		t.Fatal(err)
	}
	family := len(c.Libraries) - 1
	episodes := []Episode{{ID: 1, Season: 1, Number: 1, Title: "Pilot"}}
	for _, tc := range []struct {
		name     string
		library  Library
		content  Content
		episodes []Episode
		want     string
	}{
		{"anime episode", c.Libraries[anime], Content{Kind: "series", Category: "anime", Title: "Show", Year: &year, TMDbID: 123}, episodes, "Anime/Show (2026) [tmdbid=123]/Season 01/Show - S01E01 - Pilot.mkv"},
		{"anime movie", c.Libraries[anime], Content{Kind: "movie", Category: "anime", Title: "Film", Year: &year, TMDbID: 456}, nil, "Anime/Film (2026) [tmdbid=456]/Film (2026) [tmdbid=456].mkv"},
		{"mixed episode", c.Libraries[family], Content{Kind: "series", Title: "Show", Year: &year, TMDbID: 123}, episodes, "Family/TV Shows/Show (2026) [tmdbid=123]/Season 01/Show - S01E01 - Pilot.mkv"},
		{"mixed movie", c.Libraries[family], Content{Kind: "movie", Title: "Film", Year: &year, TMDbID: 456}, nil, "Family/Movies/Film (2026) [tmdbid=456]/Film (2026) [tmdbid=456].mkv"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, e := Destination(Snapshot{Library: tc.library, Content: tc.content}, tc.episodes, "owned.mkv")
			if e != nil || got != tc.want {
				t.Fatal("unexpected destination", got, e)
			}
		})
	}
}

func TestOrganizationCopyFallbackPublishesBeforeRemovingOldLibraryPath(t *testing.T) {
	f := newReviewFixture(t)
	ctx := context.Background()
	source := "Movies/Original/film.mkv"
	body := []byte(strings.Repeat("owned bytes for copy fallback ", 10000))
	f.movie(t, 1, source, body)
	f.s.link = func(*os.Root, string, string) error { return errors.New("test cross-device hardlink unavailable") }
	p, e := f.s.Preview(ctx, []int64{1}, "anime")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.Apply(ctx, p.ID); e != nil {
		t.Fatal(e)
	}
	if e = f.s.Tick(ctx); e != nil {
		t.Fatal(e)
	}
	v, e := f.s.Plan(ctx, p.ID)
	if e != nil || v.State != "completed" {
		t.Fatal(v.State, e)
	}
	data, e := os.ReadFile(filepath.Join(f.cfg.MediaDir, filepath.FromSlash(p.Files[0].Destination)))
	if e != nil || string(data) != string(body) {
		t.Fatal("copied publication changed bytes", e)
	}
	if _, e = os.Stat(filepath.Join(f.cfg.MediaDir, filepath.FromSlash(source))); !os.IsNotExist(e) {
		t.Fatal("verified copied file did not finish source cleanup", e)
	}
}
