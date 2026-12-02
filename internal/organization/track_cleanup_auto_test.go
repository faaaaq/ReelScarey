package organization

import (
	"context"
	"os"
	"testing"
)

// The combined cleanup mode applies the subtitle rule and the audio rule to the
// same video, and keeps the audio rule's all-audio safety net.
func TestCombinedCleanupDropsSubtitlesAndAudio(t *testing.T) {
	target := cleanupTarget{Original: "eng", Languages: []string{"en"}, AudioLanguages: []string{"en"}}
	streams := []TrackStream{
		{Index: 1, Kind: "audio", Language: "eng"},
		{Index: 2, Kind: "audio", Language: "spa"},
		{Index: 3, Kind: "subtitle", Language: "eng"},
		{Index: 4, Kind: "subtitle", Language: "fre"},
	}
	drop := dropEmbedded("other_tracks", target, streams)
	if len(drop) != 2 || drop[0] != 2 || drop[1] != 4 {
		t.Fatalf("combined drop: %v", drop)
	}
	// A legacy audio-only plan that carries one language list still works.
	if drop := dropEmbedded("other_audio", cleanupTarget{Original: "eng", Languages: []string{"en"}}, streams); len(drop) != 1 || drop[0] != 2 {
		t.Fatalf("legacy audio drop: %v", drop)
	}
	// Losing every audio track refuses the whole edit, including subtitles.
	if drop := dropEmbedded("other_tracks", cleanupTarget{Original: "jpn"}, []TrackStream{
		{Index: 1, Kind: "audio", Language: "eng"},
		{Index: 2, Kind: "subtitle", Language: "fre"},
	}); drop != nil {
		t.Fatalf("unsafe combined drop should be refused: %v", drop)
	}
}

func TestAutomaticCleanupChoiceDecidesTheQueuedMode(t *testing.T) {
	ctx := context.Background()
	f := newReviewFixture(t)
	f.movie(t, 1, "Movies/Film/film.mkv", []byte("registered video"))

	mode := func(choice string) string {
		t.Helper()
		if _, err := f.db.Exec(`UPDATE subtitle_preferences SET auto_cleanup=? WHERE id=1`, choice); err != nil {
			t.Fatal(err)
		}
		got, err := f.s.automaticCleanupMode(ctx, 1, 1, choice)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	// The default preferences configure English subtitles but no audio profile.
	if got := mode("subtitles"); got != "other_subtitles" {
		t.Fatalf("subtitles choice: %s", got)
	}
	if got := mode("audio"); got != "" {
		t.Fatalf("audio choice without an audio policy should queue nothing: %s", got)
	}
	if got := mode("both"); got != "other_subtitles" {
		t.Fatalf("both choice should narrow to the configured policy: %s", got)
	}
	if _, err := f.db.Exec(`INSERT INTO language_profiles(id,name,subtitle_tracks,audio_languages) VALUES(7,'English',?,?)`,
		`[{"language":"en","variant":"full"}]`, `["en"]`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`UPDATE library_language_defaults SET profile_id=7 WHERE library_key='movies'`); err != nil {
		t.Fatal(err)
	}
	if got := mode("both"); got != "other_tracks" {
		t.Fatalf("both choice with an audio policy: %s", got)
	}
	if got := mode("audio"); got != "other_audio" {
		t.Fatalf("audio choice with an audio policy: %s", got)
	}
}

func TestAutomaticTrackCleanupQueuesOnePlanPerImportedFile(t *testing.T) {
	ctx := context.Background()
	f := newReviewFixture(t)
	f.movie(t, 1, "Movies/Film/film.mkv", []byte("registered video"))

	count := func() int {
		t.Helper()
		var n int
		if err := f.db.QueryRow(`SELECT COUNT(*) FROM organization_plans WHERE json_extract(snapshot,'$.track_cleanup') IS NOT NULL`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if err := f.s.QueueAutomaticTrackCleanup(ctx, 1, 1); err != nil {
		t.Fatal(err)
	}
	if n := count(); n != 0 {
		t.Fatalf("cleanup queued while the preference is off: %d", n)
	}
	if _, err := f.db.Exec(`UPDATE subtitle_preferences SET auto_cleanup='subtitles' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	if err := f.s.QueueAutomaticTrackCleanup(ctx, 1, 1); err != nil {
		t.Fatal(err)
	}
	var id, raw, state string
	if err := f.db.QueryRow(`SELECT id,snapshot,state FROM organization_plans WHERE json_extract(snapshot,'$.track_cleanup') IS NOT NULL`).Scan(&id, &raw, &state); err != nil {
		t.Fatal(err)
	}
	if state != "queued" {
		t.Fatalf("automatic cleanup should be queued, got %s", state)
	}
	plan, err := f.s.Plan(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if plan.TrackCleanup.Request.Mode != "other_subtitles" || plan.TrackCleanup.Request.Action != "disable" {
		t.Fatalf("request: %+v", plan.TrackCleanup.Request)
	}
	if len(plan.TrackCleanup.Targets) != 1 || plan.TrackCleanup.Targets[0].ID != 1 {
		t.Fatalf("targets: %+v", plan.TrackCleanup.Targets)
	}
}

// A combined automatic plan hides unwanted subtitle and audio tracks on
// Matroska files in one reviewed pass.
func TestCombinedCleanupHidesSubtitlesAndAudioInPlace(t *testing.T) {
	ctx := context.Background()
	f := newReviewFixture(t)
	f.movie(t, 1, "Movies/Film/film.mkv", []byte("registered video with tracks"))
	if _, err := f.db.Exec(`UPDATE media_items SET original_language='eng' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO language_profiles(id,name,subtitle_tracks,audio_languages) VALUES(9,'English',?,?)`,
		`[{"language":"en","variant":"full"}]`, `["en"]`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO item_language_profiles(media_id,profile_id) VALUES(1,9)`); err != nil {
		t.Fatal(err)
	}
	f.s.SetTrackCleaner(func(context.Context, *os.File) ([]TrackStream, error) {
		return []TrackStream{
			{Index: 1, Kind: "audio", Language: "eng"},
			{Index: 2, Kind: "audio", Language: "spa"},
			{Index: 3, Kind: "subtitle", Language: "eng"},
			{Index: 4, Kind: "subtitle", Language: "fre"},
		}, nil
	}, func(context.Context, *os.File, *os.File, string, []int) (string, error) {
		t.Fatal("hiding must not remux")
		return "", nil
	})
	var gotDrop []int
	f.s.SetMatroskaTrackDisabler(func(ctx context.Context, path, beforeProbe string, drop []int, beforeSize int64) (string, error) {
		gotDrop = append([]int(nil), drop...)
		if e := os.WriteFile(path, []byte("header edited in place"), 0600); e != nil {
			return "", e
		}
		return `{}`, nil
	})
	plan, err := f.s.PreviewTrackCleanup(ctx, TrackCleanupRequest{Mode: "other_tracks", Action: "disable"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.s.Apply(ctx, plan.ID); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err = f.s.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if len(gotDrop) != 2 || gotDrop[0] != 2 || gotDrop[1] != 4 {
		t.Fatalf("disabler drop: %v", gotDrop)
	}
	plan, err = f.s.Plan(ctx, plan.ID)
	if err != nil || plan.State != "completed" || plan.TrackCleanup.Disabled != 2 || plan.TrackCleanup.Skipped != 0 {
		t.Fatalf("plan: state=%s disabled=%d skipped=%d err=%v", plan.State, plan.TrackCleanup.Disabled, plan.TrackCleanup.Skipped, err)
	}
}
