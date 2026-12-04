package automation

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

// rssFixtureSQL seeds the feed-index fixture: a movie, a standard show with an
// aired and a future episode plus a future special, and an anime show whose
// automatic search is disabled with one aired and one future episode. The
// historical asymmetry is deliberate: the present index never contained
// anime-disabled rows, while the future index did.
func rssFixtureSQL() string {
	aired := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	future := time.Now().AddDate(0, 0, 7).Format("2006-01-02")
	return fmt.Sprintf(`DELETE FROM media_items;
INSERT INTO media_items(id,kind,tmdb_id,title,year,monitored,release_date,category) VALUES
 (1,'movie',1,'A Test Movie',2020,1,'2020-01-01','standard'),
 (5,'series',5,'Show',2020,1,'2020-01-01','standard'),
 (6,'series',6,'Anime Show',2020,1,'2020-01-01','anime');
INSERT INTO series_details(media_id) VALUES(5),(6);
INSERT INTO seasons(id,series_id,tmdb_id,number,title,overview,air_date,episode_count,monitored,loaded_at) VALUES
 (101,5,101,1,'Season','','2020-01-01',2,1,'2020-01-01'),
 (102,5,102,0,'Specials','','2020-01-01',1,1,'2020-01-01'),
 (103,6,103,1,'Season','','2020-01-01',2,1,'2020-01-01');
INSERT INTO episodes(id,season_id,tmdb_id,number,title,overview,air_date,monitored) VALUES
 (1001,101,1001,1,'Aired','','%s',1),
 (1002,101,1002,2,'Future','','%s',1),
 (2001,102,2001,1,'Future special','','%s',1),
 (3001,103,3001,1,'Future anime','','%s',1),
 (3002,103,3002,2,'Aired anime','','%s',1);
INSERT INTO anime_search_settings(media_id,mode) VALUES(6,'disabled');
INSERT INTO media_files(id,movie_id,relative_path,size_bytes,sha256,probe_json,imported_at,origin) VALUES
 (1,1,'Movies/a-test-movie.mkv',100,'sha','{"width":1920,"height":1080}',1,'existing');
INSERT INTO media_files(id,series_id,relative_path,size_bytes,sha256,probe_json,imported_at,origin) VALUES
 (2,5,'TV/Show/S01E01.mkv',100,'sha','{"width":1920,"height":1080}',1,'existing');
INSERT INTO episode_files(episode_id,media_file_id) VALUES(1001,2);`, aired, future, future, future, aired)
}

func rssIndexEntries(idx rssIndex) map[string]searchTarget {
	out := map[string]searchTarget{}
	for _, targets := range idx.byEpisode {
		for _, t := range targets {
			out[t.Key] = t
		}
	}
	for _, targets := range idx.byYear {
		for _, t := range targets {
			out[t.Key] = t
		}
	}
	return out
}

// referenceFutureIndex keeps the previous future-index query (the inverted
// air-date window) here in the test only, so the single-evaluation index is
// proven against the behaviour it replaces.
func referenceFutureIndex(t *testing.T, s *Service, ctx context.Context, limit int) map[string]searchTarget {
	t.Helper()
	query := `SELECT * FROM (` + strings.Replace(targetSQL, `e.air_date<=?`, `e.air_date>?`, 1) + `) WHERE 1=1 ORDER BY key LIMIT ?`
	rows, err := s.db.QueryContext(ctx, query, s.now().Format("2006-01-02"), 1, limit)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	rules, err := s.exclusions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]searchTarget{}
	for rows.Next() {
		target, err := s.scanTargetWith(rows, rules)
		if err != nil {
			t.Fatal(err)
		}
		if target.TV {
			out[target.Key] = target
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestRSSTargetsMatchPreviousPresentAndFutureQueries(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	if _, err := f.db.Exec(rssFixtureSQL()); err != nil {
		t.Fatal(err)
	}

	present, future, err := f.s.rssTargets(ctx)
	if err != nil {
		t.Fatal(err)
	}
	presentEvidence := rssIndexEntries(present)
	futureEvidence := rssIndexEntries(future)

	// Present reference: the ordinary scheduler query with no focus.
	referenceTargets, err := f.s.targets(ctx, "", rssTargetLimit, "", "", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	wantPresent := map[string]searchTarget{}
	for _, target := range referenceTargets {
		wantPresent[target.Key] = target
	}
	if !reflect.DeepEqual(wantPresent, presentEvidence) {
		t.Fatalf("present index diverged from the reference query:\n got %d entries\nwant %d entries", len(presentEvidence), len(wantPresent))
	}
	wantFuture := referenceFutureIndex(t, f.s, ctx, rssTargetLimit)
	if !reflect.DeepEqual(wantFuture, futureEvidence) {
		t.Fatalf("future index diverged from the inverted-window query:\n got %d entries\nwant %d entries", len(futureEvidence), len(wantFuture))
	}

	// Specific expectations, so a future change cannot silently turn a
	// category into a no-op while still matching itself.
	movieKey := "m:00000000000000000001"
	airedKey := "e:00000000000000001001"
	futureKey := "e:00000000000000001002"
	specialKey := "e:00000000000000002001"
	futureAnimeKey := "e:00000000000000003001"
	airedAnimeKey := "e:00000000000000003002"
	for _, key := range []string{movieKey, airedKey} {
		if _, ok := presentEvidence[key]; !ok {
			t.Fatalf("present index lost %s: %+v", key, presentEvidence)
		}
	}
	for _, key := range []string{futureKey, specialKey, futureAnimeKey} {
		if _, ok := futureEvidence[key]; !ok {
			t.Fatalf("future index lost %s: %+v", key, futureEvidence)
		}
		if _, ok := presentEvidence[key]; ok {
			t.Fatalf("%s leaked into the present index", key)
		}
	}
	if _, ok := futureEvidence[airedKey]; ok {
		t.Fatal("an aired episode leaked into the future index")
	}
	// The historical asymmetry: anime-disabled shows are absent from the
	// present index but were always considered for a future deferral.
	for _, key := range []string{futureAnimeKey, airedAnimeKey} {
		if _, ok := presentEvidence[key]; ok {
			t.Fatalf("anime-disabled row %s leaked into the present index", key)
		}
	}
	if _, ok := futureEvidence[airedAnimeKey]; ok {
		t.Fatal("an aired anime-disabled episode leaked into the future index")
	}

	// Registered files must be visible from both indexes, which share the
	// file maps loaded once per pass.
	if !present.hasFile(presentEvidence[movieKey]) {
		t.Fatal("the registered movie file was not indexed")
	}
	if !present.hasFile(presentEvidence[airedKey]) {
		t.Fatal("the registered episode file was not indexed")
	}
	if future.hasFile(futureEvidence[futureKey]) {
		t.Fatal("an unregistered future episode reported a file")
	}

	// Identity matching must still resolve the aired and future indexes.
	if matches := present.match("Show.S01E01.1080p.WEB"); len(matches) != 1 || *matches[0].EpisodeID != 1001 {
		t.Fatalf("present match changed: %+v", matches)
	}
	if matches := future.match("Show.S01E02.1080p.WEB"); len(matches) != 1 || *matches[0].EpisodeID != 1002 {
		t.Fatalf("future match changed: %+v", matches)
	}
}

// The partition caps must match the previous separate LIMITs for both indexes.
func TestRSSTargetPartitionCapsMatchReferenceCaps(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	if _, err := f.db.Exec(rssFixtureSQL()); err != nil {
		t.Fatal(err)
	}
	const cap = 2
	present, future, err := f.s.rssTargetsLimited(ctx, cap)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(rssIndexEntries(present)); got > cap {
		t.Fatalf("present partition returned %d rows, cap %d", got, cap)
	}
	if got := len(rssIndexEntries(future)); got != cap {
		t.Fatalf("future partition returned %d rows, want its cap %d", got, cap)
	}
	referenceTargets, err := f.s.targets(ctx, "", cap, "", "", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	wantPresent := map[string]searchTarget{}
	for _, target := range referenceTargets {
		wantPresent[target.Key] = target
	}
	if !reflect.DeepEqual(wantPresent, rssIndexEntries(present)) {
		t.Fatal("the capped present partition diverged from the capped reference query")
	}
	if want := referenceFutureIndex(t, f.s, ctx, cap); !reflect.DeepEqual(want, rssIndexEntries(future)) {
		t.Fatal("the capped future partition diverged from the capped inverted-window query")
	}
}

// The production caps are 20,000 rows per index. A library larger than that
// must return the same first 20,000 targets the two previous LIMIT queries did.
func TestRSSTargetsRespectTheTwentyThousandCaps(t *testing.T) {
	if testing.Short() {
		t.Skip("20,000-target cap test skipped in -short mode")
	}
	f := setup(t)
	ctx := context.Background()
	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO media_items(id,kind,tmdb_id,title,year,monitored,release_date) VALUES(5,'series',5,'Cap Show',2020,1,'2020-01-01');
INSERT INTO series_details(media_id) VALUES(5);
INSERT INTO seasons(id,series_id,tmdb_id,number,title,overview,air_date,episode_count,monitored,loaded_at) VALUES(5001,5,5001,1,'Season','','2020-01-01',20003,1,'2020-01-01')`); err != nil {
		t.Fatal(err)
	}
	movie, err := tx.PrepareContext(ctx, `INSERT INTO media_items(id,kind,tmdb_id,title,year,monitored,release_date) VALUES(?,'movie',?,'Cap Movie',2020,1,'2020-01-01')`)
	if err != nil {
		t.Fatal(err)
	}
	future := time.Now().AddDate(0, 0, 7).Format("2006-01-02")
	episode, err := tx.PrepareContext(ctx, `INSERT INTO episodes(id,season_id,tmdb_id,number,title,overview,air_date,monitored) VALUES(?,5001,?,?,'Cap Episode','',?,1)`)
	if err != nil {
		t.Fatal(err)
	}
	for i := int64(0); i < 20003; i++ {
		if _, err := movie.Exec(1000+i, 1000+i); err != nil {
			t.Fatal(err)
		}
		if _, err := episode.Exec(100000+i, 100000+i, i+1, future); err != nil {
			t.Fatal(err)
		}
	}
	movie.Close()
	episode.Close()
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	present, futureIndex, err := f.s.rssTargets(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(rssIndexEntries(present)); got != rssTargetLimit {
		t.Fatalf("present index returned %d rows, want the %d cap", got, rssTargetLimit)
	}
	if got := len(rssIndexEntries(futureIndex)); got != rssTargetLimit {
		t.Fatalf("future index returned %d rows, want the %d cap", got, rssTargetLimit)
	}
	referenceTargets, err := f.s.targets(ctx, "", rssTargetLimit, "", "", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	wantPresent := map[string]searchTarget{}
	for _, target := range referenceTargets {
		wantPresent[target.Key] = target
	}
	if !reflect.DeepEqual(wantPresent, rssIndexEntries(present)) {
		t.Fatal("the capped present index diverged from the reference query")
	}
	if want := referenceFutureIndex(t, f.s, ctx, rssTargetLimit); !reflect.DeepEqual(want, rssIndexEntries(futureIndex)) {
		t.Fatal("the capped future index diverged from the inverted-window query")
	}
}
