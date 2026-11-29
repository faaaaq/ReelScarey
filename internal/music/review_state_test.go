package music

import (
	"context"
	"testing"

	"github.com/faaaaq/ReelScarey/internal/database"
)

func reviewStateService(t *testing.T) (*Service, context.Context) {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return NewService(db, t.TempDir()), ctx
}

func TestRankAlbumCandidatesPrefersTheAlbumWithMoreTracks(t *testing.T) {
	service, ctx := reviewStateService(t)
	if _, err := service.store.db.Exec(`INSERT INTO music_artists(id,musicbrainz_id,name,monitored,status,created_at,updated_at) VALUES(1,?,'Nils Frahm',1,'missing',1,1)`, testMBID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.store.db.Exec(`INSERT INTO music_albums(id,artist_id,musicbrainz_id,title,monitored,status,created_at,updated_at) VALUES
		(10,1,'11111111-1111-4111-8111-111111111111','Spaces',1,'missing',1,1),
		(11,1,'22222222-2222-4222-8222-222222222222','Spaces',1,'missing',1,1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := service.store.db.Exec(`INSERT INTO music_tracks(id,album_id,number,title,created_at,updated_at) VALUES
		(100,10,1,'An Aborted Beginning',1,1),
		(101,11,1,'Said and Done',1,1),(102,11,2,'Says',1,1)`); err != nil {
		t.Fatal(err)
	}
	albumID, ok, err := service.findAlbumIDByTitle(ctx, 1, "Spaces")
	if err != nil || !ok || albumID != 11 {
		t.Fatal("ranked duplicate album", albumID, ok, err)
	}
	if _, err := service.store.db.Exec(`INSERT INTO music_tracks(id,album_id,number,title,created_at,updated_at) VALUES(103,10,2,'Over There, It''s Raining',1,1)`); err != nil {
		t.Fatal(err)
	}
	if albumID, ok, err = service.findAlbumIDByTitle(ctx, 1, "Spaces"); err != nil || ok || albumID != 0 {
		t.Fatal("tied duplicate album must stay unresolved", albumID, ok, err)
	}
}

func TestArtistAliasesRoundTripAndFeedTheArtistLookup(t *testing.T) {
	service, ctx := reviewStateService(t)
	if _, err := service.store.db.Exec(`INSERT INTO music_artists(id,musicbrainz_id,name,monitored,status,created_at,updated_at) VALUES(1,?,'The Notwist',1,'missing',1,1)`, testMBID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.store.db.Exec(`INSERT INTO music_albums(id,artist_id,musicbrainz_id,title,monitored,status,created_at,updated_at) VALUES(10,1,'11111111-1111-4111-8111-111111111111','Neon Golden',1,'missing',1,1)`); err != nil {
		t.Fatal(err)
	}
	saved, err := service.SaveArtistAlias(ctx, "Notwist", "The Notwist", "user")
	if err != nil || saved.ID == 0 {
		t.Fatal("save alias", saved, err)
	}
	items, err := service.ListArtistAliases(ctx)
	if err != nil || len(items) != 1 || items[0].Canonical != "The Notwist" {
		t.Fatal("list aliases", items, err)
	}
	canonicals, err := service.aliasCanonicals(ctx, "notwist")
	if err != nil || len(canonicals) != 1 || canonicals[0] != "The Notwist" {
		t.Fatal("alias canonicals", canonicals, err)
	}
	artistID, albumID, err := service.findCatalogAlbum(ctx, "Neon Golden", "Notwist")
	if err != nil || artistID != 1 || albumID != 10 {
		t.Fatal("alias-fed artist lookup", artistID, albumID, err)
	}
	if removed, err := service.DeleteArtistAlias(ctx, saved.ID); err != nil || !removed {
		t.Fatal("delete alias", removed, err)
	}
	if items, err = service.ListArtistAliases(ctx); err != nil || len(items) != 0 {
		t.Fatal("aliases after delete", items, err)
	}
}

func TestSaveArtistAliasRejectsBlankPairs(t *testing.T) {
	service, ctx := reviewStateService(t)
	if _, err := service.SaveArtistAlias(ctx, "  ", "The Notwist", "user"); err == nil {
		t.Fatal("blank alias accepted")
	}
	if _, err := service.SaveArtistAlias(ctx, "Notwist", "", "user"); err == nil {
		t.Fatal("blank canonical accepted")
	}
}
