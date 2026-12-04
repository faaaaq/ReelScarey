package music

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// A durable edit job must outlive the HTTP request that started it. net/http
// cancels the request context as soon as the 202 response is written, so the
// job has to run on a detached context.
func TestApplyEditsCompletesAfterRequestContextCancelled(t *testing.T) {
	service, db, media := editFixture(t)
	sourceRel := "Music/Artist/Album/Song.flac"
	source := filepath.Join(media, filepath.FromSlash(sourceRel))
	if err := os.MkdirAll(filepath.Dir(source), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("fixture"), 0o644); err != nil {
		t.Fatal(err)
	}
	insertMusicFile(t, db, 1, 3, sourceRel, matchingTags())
	plan, err := service.PreviewEdits(context.Background(), []int64{1})
	if err != nil || len(plan.Files) != 1 {
		t.Fatal("preview", plan, err)
	}

	requestCtx, cancelRequest := context.WithCancel(context.Background())
	job, err := service.ApplyEdits(requestCtx, []int64{1}, plan.PlanHash, true)
	if err != nil {
		t.Fatal(err)
	}
	cancelRequest()

	job = waitForEditJob(t, context.Background(), service, job.ID)
	if job.State != "completed" {
		t.Fatal("cancelled request stopped the edit job", job)
	}
	destination := filepath.Join(media, filepath.FromSlash(plan.Files[0].DestinationPath))
	if _, err := os.Stat(destination); err != nil {
		t.Fatal("edit did not publish its destination", err)
	}
}

// A long edit job must not hold the shared file lock for its whole duration.
// The job is held at a deterministic barrier between files (after the claim and
// outside the shared lock), so a second import must be able to take the lock
// and return while the edit is still running.
func TestEditJobReleasesFileLockBetweenFiles(t *testing.T) {
	ctx := context.Background()
	service, db, media := editFixture(t)
	const count = 2
	ids := make([]int64, 0, count)
	for i := 0; i < count; i++ {
		trackID := int64(100 + i)
		mbid := fmt.Sprintf("33333333-3333-4333-8333-%012d", i)
		recordingID := fmt.Sprintf("44444444-4444-4444-8444-%012d", i)
		title := fmt.Sprintf("Song %02d", i)
		if _, err := db.Exec(`INSERT INTO music_tracks(id,album_id,musicbrainz_id,recording_id,disc,number,title,created_at,updated_at) VALUES(?,2,?,?,1,?,?,1,1)`,
			trackID, mbid, recordingID, i+2, title); err != nil {
			t.Fatal(err)
		}
		// A non-canonical source name forces a move for every file.
		relative := fmt.Sprintf("Music/Artist/Album/source-%02d.flac", i)
		absolute := filepath.Join(media, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(absolute), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(absolute, []byte(fmt.Sprintf("fixture-%02d", i)), 0o644); err != nil {
			t.Fatal(err)
		}
		tags := fmt.Sprintf(`{"artist":"Artist","album_artist":"Artist","album":"Album","title":%q,"track":%d,"disc":1,"musicbrainz_artist_id":%q,"musicbrainz_release_group_id":%q,"musicbrainz_track_id":%q,"musicbrainz_recording_id":%q}`,
			title, i+2, testMBID, testRGID, mbid, recordingID)
		insertMusicFile(t, db, int64(1000+i), trackID, relative, tags)
		ids = append(ids, int64(1000+i))
	}
	plan, err := service.PreviewEdits(ctx, ids)
	if err != nil || len(plan.Files) != count {
		t.Fatalf("preview: %d files, %v", len(plan.Files), err)
	}

	entered := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	defer unblock()
	var once sync.Once
	setEditJobTestHook(func(int64) {
		once.Do(func() {
			close(entered)
			<-release
		})
	})
	t.Cleanup(func() { setEditJobTestHook(nil) })

	job, err := service.ApplyEdits(ctx, ids, plan.PlanHash, true)
	if err != nil {
		t.Fatal(err)
	}

	// The hook fires only after the durable claim, and it blocks outside the
	// shared file lock. A whole-job lock would still be held here.
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("edit job never reached the barrier")
	}

	done := make(chan error, 1)
	go func() {
		_, processErr := service.ProcessImport(context.Background())
		done <- processErr
	}()
	select {
	case processErr := <-done:
		if processErr != nil {
			t.Fatal(processErr)
		}
	case <-time.After(5 * time.Second):
		unblock()
		t.Fatal("a second import was blocked for the whole edit job")
	}

	var state string
	if err := db.QueryRow(`SELECT state FROM music_edit_jobs WHERE id=?`, job.ID).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "running" {
		t.Fatalf("import only proceeded after the edit finished: state=%s", state)
	}
	unblock()
	job = waitForEditJob(t, ctx, service, job.ID)
	if job.State != "completed" {
		t.Fatal("edit job did not complete after the barrier was released", job)
	}
}

// A panic in an old worker must not overwrite a job that a recovery or a new
// claim has already taken. The fenced failure write checks the lease owner and
// the running state, and the lease-clearing defer runs after it.
func TestEditJobPanicDoesNotOverwriteReclaimedJob(t *testing.T) {
	ctx := context.Background()
	service, db, media := editFixture(t)
	sourceRel := "Music/Artist/Album/Song.flac"
	source := filepath.Join(media, filepath.FromSlash(sourceRel))
	if err := os.MkdirAll(filepath.Dir(source), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("fixture"), 0o644); err != nil {
		t.Fatal(err)
	}
	insertMusicFile(t, db, 1, 3, sourceRel, matchingTags())
	plan, err := service.PreviewEdits(ctx, []int64{1})
	if err != nil || len(plan.Files) != 1 {
		t.Fatal("preview", plan, err)
	}

	entered := make(chan struct{})
	panicNow := make(chan struct{})
	var once sync.Once
	setEditJobTestHook(func(int64) {
		once.Do(func() {
			close(entered)
			<-panicNow
			panic("edit hook panic")
		})
	})
	t.Cleanup(func() { setEditJobTestHook(nil) })

	job, err := service.ApplyEdits(ctx, []int64{1}, plan.PlanHash, true)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("edit job never reached the barrier")
	}

	// Another claim takes the row before the old worker panics.
	if _, err := db.Exec(`UPDATE music_edit_jobs SET lease_owner='new-owner', error='owned-by-new-worker', updated_at=unixepoch() WHERE id=?`, job.ID); err != nil {
		t.Fatal(err)
	}
	close(panicNow)

	// runEditJob releases editJobMu last, after the panic handler's fenced
	// write, so acquiring it is a deterministic "the old worker is done" signal.
	acquired := make(chan struct{})
	go func() {
		service.editJobMu.Lock()
		close(acquired)
		service.editJobMu.Unlock()
	}()
	select {
	case <-acquired:
	case <-time.After(10 * time.Second):
		t.Fatal("edit job did not finish after its panic")
	}

	var owner, state, message string
	if err := db.QueryRow(`SELECT lease_owner,state,error FROM music_edit_jobs WHERE id=?`, job.ID).Scan(&owner, &state, &message); err != nil {
		t.Fatal(err)
	}
	if owner != "new-owner" || state != "running" || message != "owned-by-new-worker" {
		t.Fatalf("old worker overwrote the reclaimed job: owner=%q state=%q error=%q", owner, state, message)
	}
}
