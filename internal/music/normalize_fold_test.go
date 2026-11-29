package music

import (
	"context"
	"testing"

	"github.com/faaaaq/ReelScarey/internal/database"
)

func TestTitleFoldsAmpersandAndAbbreviations(t *testing.T) {
	pairs := [][2]string{
		{"Rock & Roll", "Rock and Roll"},
		{"Simon & Garfunkel", "Simon and Garfunkel"},
		{"Greatest Hits Vol. 2", "Greatest Hits Volume 2"},
		{"Song Pt. 1", "Song Part 1"},
	}
	for _, p := range pairs {
		if !matchNameEqual(p[0], p[1]) {
			t.Errorf("%q and %q should match", p[0], p[1])
		}
	}
	if matchNameEqual("Rock", "Roll") {
		t.Error("unrelated titles matched")
	}
}

func TestEditionlessTitleKey(t *testing.T) {
	for in, want := range map[string]string{
		"Abbey Road (Remastered)":    "abbey road",
		"Evolution [Deluxe Edition]": "evolution",
		"Thriller - Remastered 2009": "thriller",
		"Album (Deluxe) (Explicit)":  "album",
		"Abbey Road":                 "",
		"Song (Live)":                "",
		"Heaven - Part 2":            "",
	} {
		if got := editionlessTitleKey(in); got != want {
			t.Errorf("editionlessTitleKey(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFindCatalogAlbumBridgesAmpersandAccentsAndEditions(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`INSERT INTO music_artists(id,musicbrainz_id,name,monitored,status,created_at,updated_at) VALUES(1,?,'Simon and Garfunkel',1,'missing',1,1),(2,?,'Édith Piaf',1,'missing',1,1)`, testMBID, testRGID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO music_albums(id,artist_id,musicbrainz_id,title,monitored,status,created_at,updated_at) VALUES(10,1,?,'Greatest Hits Volume 1 (Remastered)',1,'missing',1,1),(11,2,'11111111-1111-4111-8111-111111111111','La Vie',1,'missing',1,1)`, testRGID); err != nil {
		t.Fatal(err)
	}
	service := NewService(db, t.TempDir())
	artistID, albumID, err := service.findCatalogAlbum(ctx, "Greatest Hits Vol. 1", "Simon & Garfunkel")
	if err != nil || artistID != 1 || albumID != 10 {
		t.Fatal("ampersand/edition lookup", artistID, albumID, err)
	}
	if artistID, _, err = service.findCatalogAlbum(ctx, "La Vie", "édith piaf"); err != nil || artistID != 2 {
		t.Fatal("accent-folded artist lookup", artistID, err)
	}
}
