package library

import (
	"context"
	"testing"

	"github.com/faaaaq/ReelScarey/internal/database"
	"github.com/faaaaq/ReelScarey/internal/metadata"
)

func TestTVSeasonReturnsOneEpisodeWithPrimaryFileAndAllVersionsRemainRegistered(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store := New(db)
	show := metadata.Series{Movie: metadata.Movie{TMDbID: 42, Title: "Versioned show"}, Seasons: []metadata.SeasonSummary{{TMDbID: 43, Number: 1, Title: "Season 1", EpisodeCount: 1}}}
	item, _, err := store.AddSeries(ctx, show, true)
	if err != nil {
		t.Fatal(err)
	}
	detail, err := store.TVShow(ctx, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.SaveSeason(ctx, item.ID, metadata.Season{SeasonSummary: show.Seasons[0], Episodes: []metadata.Episode{{TMDbID: 44, Number: 1, Title: "Pilot"}}}, detail.Revision); err != nil {
		t.Fatal(err)
	}
	saved, err := store.TVSeason(ctx, item.ID, 1)
	if err != nil || len(saved.Episodes) != 1 {
		t.Fatal(saved, err)
	}
	for _, file := range []struct {
		id   int
		path string
	}{{10, "TV/Versioned/show-1080p.mkv"}, {11, "TV/Versioned/show-720p.mkv"}} {
		if _, err = db.Exec(`INSERT INTO media_files(id,series_id,relative_path,size_bytes,sha256,probe_json,imported_at,origin) VALUES(?,?,?,100,'hash','{}',1,'existing')`, file.id, item.ID, file.path); err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec(`INSERT INTO episode_files(episode_id,media_file_id) VALUES(?,?)`, saved.Episodes[0].ID, file.id); err != nil {
			t.Fatal(err)
		}
	}
	saved, err = store.TVSeason(ctx, item.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Episodes) != 1 || !saved.Episodes[0].Available || saved.Episodes[0].FileID == nil || *saved.Episodes[0].FileID != 10 || saved.Episodes[0].FilePath != "TV/Versioned/show-1080p.mkv" {
		t.Fatalf("season projection duplicated the episode or chose an unstable primary file: %+v", saved.Episodes)
	}
	if saved.Season.AvailableEpisodes != 1 {
		t.Fatalf("versions inflated available episode count: %d", saved.Season.AvailableEpisodes)
	}
	var versions int
	if err = db.QueryRow(`SELECT COUNT(*) FROM episode_files WHERE episode_id=?`, saved.Episodes[0].ID).Scan(&versions); err != nil || versions != 2 {
		t.Fatalf("registered versions were not retained: %d %v", versions, err)
	}
}
