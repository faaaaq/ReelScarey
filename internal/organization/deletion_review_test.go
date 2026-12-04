package organization

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// A source changed after the out-of-transaction verification but before the
// write transaction must still abort the review instead of journaling stale
// identity facts.
func TestDeletionReviewRejectsSourceChangedBetweenPrecheckAndTransaction(t *testing.T) {
	ctx := context.Background()
	f := newReviewFixture(t)
	f.movie(t, 1, "Movies/changed.mkv", []byte("original media"))
	changed := false
	plan, err := f.s.previewDeletion(ctx, DeletionRequest{Selection: "video_files", IDs: []int64{1}, Mode: "delete"}, func() {
		changed = true
		name := filepath.Join(f.cfg.MediaDir, "Movies/changed.mkv")
		if e := os.WriteFile(name, []byte("a larger changed file"), 0600); e != nil {
			t.Fatal(e)
		}
	})
	if !changed {
		t.Fatal("the pre-check hook did not run")
	}
	if err == nil {
		t.Fatalf("a changed source was accepted: %+v", plan.Removal)
	}
	var count int
	if e := f.db.QueryRow(`SELECT COUNT(*) FROM organization_plans`).Scan(&count); e != nil || count != 0 {
		t.Fatalf("rejected review was journaled: %d %v", count, e)
	}
}

// A subtitle named with a resolution label belongs to the unregistered sibling
// video of that name, not to the selected file whose stem is only a prefix.
func TestDeletionKeepsSubtitlesNamedForUnregisteredSibling(t *testing.T) {
	ctx := context.Background()
	f := newReviewFixture(t)
	f.movie(t, 1, "Movies/Film/Movie.mkv", []byte("the movie"))
	dir := filepath.Join(f.cfg.MediaDir, "Movies/Film")
	sibling := filepath.Join(dir, "Movie.1080p.mkv")
	siblingSub := filepath.Join(dir, "Movie.1080p.en.srt")
	ownSub := filepath.Join(dir, "Movie.en.srt")
	for name, body := range map[string]string{
		sibling:    "unregistered sibling",
		siblingSub: "sibling subtitles",
		ownSub:     "own subtitles",
	} {
		if err := os.WriteFile(name, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	p, err := f.s.PreviewDeletion(ctx, DeletionRequest{Selection: "video_files", IDs: []int64{1}, Mode: "delete"})
	if err != nil {
		t.Fatal(err)
	}
	claimed := map[string]bool{}
	for _, a := range p.Removal.Assets {
		claimed[a.Source] = true
	}
	if claimed["Movies/Film/Movie.1080p.en.srt"] {
		t.Fatalf("the review claims the unregistered sibling's subtitles: %+v", p.Removal.Assets)
	}
	if !claimed["Movies/Film/Movie.en.srt"] {
		t.Fatalf("the review does not claim the selected video's subtitles: %+v", p.Removal.Assets)
	}
	if _, err = f.s.Apply(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	if err = New(f.db, f.cfg).Tick(ctx); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{sibling, siblingSub} {
		if _, err = os.Stat(name); err != nil {
			t.Fatalf("unselected sibling path %s was removed: %v", name, err)
		}
	}
	for _, name := range []string{filepath.Join(dir, "Movie.mkv"), ownSub} {
		if _, err = os.Stat(name); !os.IsNotExist(err) {
			t.Fatalf("selected path %s was kept: %v", name, err)
		}
	}
}

// A committed provider or YouTube sidecar may not follow the video's filename,
// but its journal entry is an explicit owner and must not be orphaned when the
// video is permanently deleted.
func TestPermanentDeletionRemovesCommittedImportedSidecars(t *testing.T) {
	ctx := context.Background()
	f := newReviewFixture(t)
	f.movie(t, 1, "Movies/Film/Movie.mkv", []byte("the movie"))
	providerSub := "Movies/Film/Provider.Title.en.srt"
	youtubeSub := "Movies/Film/YouTube.Caption.en.vtt"
	for rel, body := range map[string]string{
		providerSub: "provider text",
		youtubeSub:  "WEBVTT\n\n00:00.000 --> 00:01.000\nHello\n",
	} {
		name := filepath.Join(f.cfg.MediaDir, filepath.FromSlash(rel))
		if err := os.WriteFile(name, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.db.Exec(`INSERT INTO subtitle_imports(id,media_file_id,language,variant,provider_file_id,destination,stage_name,sha256,size_bytes,phase,updated_at)
		VALUES('import',1,'en','full',1,?, '.stage','sha',?,'committed',1)`, providerSub, len("provider text")); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO youtube_reviews(id,video_id,video_title,channel,target_kind,media_id,target_snapshot,expires_at)
		VALUES('review','video','Video','Channel','movie',1,'{}',9999999999);
		INSERT INTO youtube_jobs(id,review_id,video_id,video_title,channel,target_kind,media_id,target_snapshot,state,created_at,updated_at)
		VALUES('job','review','video','Video','Channel','movie',1,'{}','completed',1,1);
		INSERT INTO youtube_files(job_id,media_file_id,video_id,title,relative_path,size_bytes,sha256,probe_json,imported_at)
		VALUES('job',1,'video','Video','Movies/Film/Movie.mkv',9,'sha','{}',1);
		INSERT INTO youtube_subtitle_imports(job_id,language,source_path,destination_path,stage_name,size_bytes,source_mtime,sha256,phase)
		VALUES('job','en','source',?,'stage',? ,1,'sha','committed')`, youtubeSub, len("WEBVTT\n\n00:00.000 --> 00:01.000\nHello\n")); err != nil {
		t.Fatal(err)
	}
	p, err := f.s.PreviewDeletion(ctx, DeletionRequest{Selection: "titles", IDs: []int64{1}, Mode: "delete"})
	if err != nil {
		t.Fatal(err)
	}
	claimed := map[string]bool{}
	for _, a := range p.Removal.Assets {
		claimed[a.Source] = true
	}
	for _, rel := range []string{providerSub, youtubeSub} {
		if !claimed[rel] {
			t.Fatalf("committed imported sidecar %s was orphaned: %+v", rel, p.Removal.Assets)
		}
	}
	if _, err = f.s.Apply(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	if err = New(f.db, f.cfg).Tick(ctx); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"Movies/Film/Movie.mkv", providerSub, youtubeSub} {
		name := filepath.Join(f.cfg.MediaDir, filepath.FromSlash(rel))
		if _, err = os.Stat(name); !os.IsNotExist(err) {
			t.Fatalf("reviewed path %s was kept: %v", rel, err)
		}
	}
}
