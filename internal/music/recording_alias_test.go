package music

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/faaaaq/ReelScarey/internal/database"
)

// An alias must reach the provider search, not only the local catalog lookup.
// A file tagged "Makaveli" is credited by MusicBrainz to "2Pac", so without the
// alias the recording search never sees the artist that actually holds it.
func TestProviderMatchUsesArtistAlias(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	result, err := db.Exec(`INSERT INTO music_scans(root,state,created_at,updated_at) VALUES('Music','review',1,1)`)
	if err != nil {
		t.Fatal(err)
	}
	scanID, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO music_scan_files(id,scan_id,relative_path,size_bytes,modified_at,
		tag_artist,tag_title,state,created_at,updated_at)
		VALUES(1,?,'Music/Makaveli/Americaz Crucify/Let''s B Friends.mp3',1,1,'Makaveli','Let''s B Friends','unresolved',1,1)`, scanID); err != nil {
		t.Fatal(err)
	}

	var sawCanonical bool
	brainz := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query().Get("query")
		if strings.Contains(query, `artist:"2Pac"`) {
			sawCanonical = true
			_ = json.NewEncoder(w).Encode(map[string]any{
				"count":  1,
				"offset": 0,
				"recordings": []any{map[string]any{
					"id":     "11111111-1111-4111-8111-111111111111",
					"score":  100,
					"title":  "Let's B Friends",
					"length": 240000,
					"artist-credit": []any{map[string]any{
						"artist": map[string]any{"id": "22222222-2222-4222-8222-222222222222", "name": "2Pac"},
					}},
					"release-groups": []any{map[string]any{
						"id": "33333333-3333-4333-8333-333333333333", "title": "Americaz Crucify", "first-release-date": "1996",
					}},
				}},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"count": 0, "offset": 0, "recordings": []any{}})
	}))
	t.Cleanup(brainz.Close)

	service := NewServiceWithClient(db, newClient(brainz.URL+"/ws/2", brainz.Client(), 0), t.TempDir())
	if _, err := service.SaveArtistAlias(ctx, "Makaveli", "2Pac", "user"); err != nil {
		t.Fatal(err)
	}
	files, err := service.unresolvedScanFilesAll(ctx, scanID)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 {
		t.Fatalf("files = %d", len(files))
	}
	stats := ProviderMatchStats{}
	matched, message, err := service.matchFileRecordings(ctx, files[0],
		&discoveryCache{}, map[string]fingerprintGroup{},
		map[string][]scoredRecording{}, map[string]bool{}, &stats)
	if !sawCanonical {
		t.Fatal("the alias canonical never reached the provider search")
	}
	// The fake provider serves no usable release group, so the album cannot be
	// resolved into the catalog. What matters here is that the alias produced a
	// scored recording hit and the run moved on to album resolution instead of
	// reporting that no recording exists.
	if strings.Contains(message, "have no recording for artist") {
		t.Fatalf("the alias did not produce a recording hit: %q", message)
	}
	if err != nil && !strings.Contains(err.Error(), "release group") {
		t.Fatalf("unexpected error: %v", err)
	}
	if matched {
		t.Fatal("the fake provider has no album, so nothing should be applied")
	}
	if !stats.IssuedMB {
		t.Fatal("the provider was never queried")
	}
}
