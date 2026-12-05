package library

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/faaaaq/ReelScarey/internal/database"
)

type reconcileFixture struct {
	db   *sql.DB
	root string
	rec  *Reconciler
}

func newReconcileFixture(t *testing.T) *reconcileFixture {
	t.Helper()
	db, err := database.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	f := &reconcileFixture{db: db, root: t.TempDir()}
	f.rec = &Reconciler{
		DB:        db,
		MediaRoot: f.root,
		MediaGate: func() func() { return func() {} },
		Batch:     ReconcileBatch,
	}
	return f
}

func (f *reconcileFixture) insertMovie(t *testing.T, id int64, title string) {
	t.Helper()
	if _, err := f.db.Exec(`INSERT INTO media_items(id,kind,tmdb_id,title) VALUES(?,'movie',?,?)`, id, id, title); err != nil {
		t.Fatal(err)
	}
}

func (f *reconcileFixture) insertMovieFile(t *testing.T, id, movieID int64, relative string, checkedAt int64) {
	t.Helper()
	if _, err := f.db.Exec(`INSERT INTO media_files(id,movie_id,relative_path,size_bytes,sha256,probe_json,imported_at,origin,checked_at) VALUES(?,?,?,10,'sha','{}',1,'existing',?)`, id, movieID, relative, checkedAt); err != nil {
		t.Fatal(err)
	}
}

// insertActiveShow seeds the smallest TV catalog that can own an episode file.
func (f *reconcileFixture) insertActiveShow(t *testing.T) {
	t.Helper()
	if _, err := f.db.Exec(`INSERT INTO media_items(id,kind,tmdb_id,title) VALUES(10,'series',10,'Active show');
		INSERT INTO series_details(media_id) VALUES(10);
		INSERT INTO seasons(id,series_id,tmdb_id,number,title,overview,air_date,episode_count,monitored,loaded_at) VALUES(20,10,20,1,'Season 1','','',1,1,'loaded');
		INSERT INTO episodes(id,season_id,tmdb_id,number,title,overview,air_date,monitored) VALUES(30,20,30,1,'Pilot','','',1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO media_files(id,series_id,relative_path,size_bytes,sha256,probe_json,imported_at,origin) VALUES(40,10,'TV/Active show/show.mkv',10,'sha','{}',1,'existing')`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO episode_files(episode_id,media_file_id) VALUES(30,40)`); err != nil {
		t.Fatal(err)
	}
}

func (f *reconcileFixture) writeMedia(t *testing.T, relative string) {
	t.Helper()
	full := filepath.Join(f.root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte("owned fixture media"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (f *reconcileFixture) removeMedia(t *testing.T, relative string) {
	t.Helper()
	if err := os.Remove(filepath.Join(f.root, filepath.FromSlash(relative))); err != nil {
		t.Fatal(err)
	}
}

func (f *reconcileFixture) state(t *testing.T, id int64) (checkedAt int64, missingAt sql.NullInt64) {
	t.Helper()
	if err := f.db.QueryRow(`SELECT checked_at,missing_at FROM media_files WHERE id=?`, id).Scan(&checkedAt, &missingAt); err != nil {
		t.Fatal(err)
	}
	return checkedAt, missingAt
}

func (f *reconcileFixture) setState(t *testing.T, id, checkedAt int64, missingAt any) {
	t.Helper()
	if _, err := f.db.Exec(`UPDATE media_files SET checked_at=?,missing_at=? WHERE id=?`, checkedAt, missingAt, id); err != nil {
		t.Fatal(err)
	}
}

func (f *reconcileFixture) titleEvents(t *testing.T, state string) []string {
	t.Helper()
	rows, err := f.db.Query(`SELECT title FROM activity_events WHERE kind='title' AND state=?`, state)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var titles []string
	for rows.Next() {
		var title string
		if err = rows.Scan(&title); err != nil {
			t.Fatal(err)
		}
		titles = append(titles, title)
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	return titles
}

func TestReconcilerChecksPresentRegisteredFile(t *testing.T) {
	f := newReconcileFixture(t)
	f.insertMovie(t, 1, "Present movie")
	f.insertMovieFile(t, 10, 1, "Movies/present.mkv", 0)
	f.writeMedia(t, "Movies/present.mkv")

	processed, err := f.rec.tick(context.Background())
	if err != nil || processed != 1 {
		t.Fatalf("present file was not checked: processed=%d err=%v", processed, err)
	}
	checkedAt, missingAt := f.state(t, 10)
	if checkedAt <= 0 {
		t.Fatalf("checked_at was not recorded: %d", checkedAt)
	}
	if missingAt.Valid {
		t.Fatalf("present file was marked missing at %d", missingAt.Int64)
	}
	for _, state := range []string{"registered file missing: Movies/present.mkv", "registered file restored: Movies/present.mkv"} {
		if events := f.titleEvents(t, state); len(events) != 0 {
			t.Fatalf("present file recorded %q: %v", state, events)
		}
	}
}

func TestReconcilerMarksMissingOnceThenRestores(t *testing.T) {
	f := newReconcileFixture(t)
	ctx := context.Background()
	f.insertMovie(t, 1, "Vanishing movie")
	f.insertMovieFile(t, 10, 1, "Movies/vanishing.mkv", 0)

	processed, err := f.rec.tick(ctx)
	if err != nil || processed != 1 {
		t.Fatalf("missing file was not checked: processed=%d err=%v", processed, err)
	}
	checkedAt, missingAt := f.state(t, 10)
	if checkedAt <= 0 || !missingAt.Valid || missingAt.Int64 <= 0 {
		t.Fatalf("missing file was not recorded: checked=%d missing=%+v", checkedAt, missingAt)
	}
	missingState := "registered file missing: Movies/vanishing.mkv"
	events := f.titleEvents(t, missingState)
	if len(events) != 1 || events[0] != "Vanishing movie" {
		t.Fatalf("missing transition event = %v, want one event titled by the catalog title", events)
	}

	// A second tick still cannot see the file. It must not repeat the event.
	if _, err = f.rec.tick(ctx); err != nil {
		t.Fatal(err)
	}
	if events = f.titleEvents(t, missingState); len(events) != 1 {
		t.Fatalf("repeated missing tick duplicated the event: %v", events)
	}
	if _, missingAt = f.state(t, 10); !missingAt.Valid {
		t.Fatal("repeated missing tick cleared missing_at")
	}

	// Simulate a stale earlier check so the refresh is visible even when the
	// whole test finishes inside one unixepoch second.
	f.setState(t, 10, 5, missingAt.Int64)
	f.writeMedia(t, "Movies/vanishing.mkv")
	if processed, err = f.rec.tick(ctx); err != nil || processed != 1 {
		t.Fatalf("restored file was not checked: processed=%d err=%v", processed, err)
	}
	checkedAt, missingAt = f.state(t, 10)
	if missingAt.Valid || checkedAt <= 5 {
		t.Fatalf("restored file was not refreshed: checked=%d missing=%+v", checkedAt, missingAt)
	}
	restoredState := "registered file restored: Movies/vanishing.mkv"
	events = f.titleEvents(t, restoredState)
	if len(events) != 1 || events[0] != "Vanishing movie" {
		t.Fatalf("restore transition event = %v, want one event titled by the catalog title", events)
	}
}

func TestReconcilerLeavesRowUntouchedOnTransientStatError(t *testing.T) {
	f := newReconcileFixture(t)
	f.insertMovie(t, 1, "Unreadable movie")
	f.insertMovieFile(t, 10, 1, "Movies/unreadable.mkv", 7)
	f.setState(t, 10, 7, 3)
	f.rec.stat = func(*os.Root, string) (fs.FileInfo, error) { return nil, fs.ErrPermission }

	processed, err := f.rec.tick(context.Background())
	if err != nil || processed != 0 {
		t.Fatalf("transient error was not deferred: processed=%d err=%v", processed, err)
	}
	checkedAt, missingAt := f.state(t, 10)
	if checkedAt != 7 || !missingAt.Valid || missingAt.Int64 != 3 {
		t.Fatalf("transient error changed the row: checked=%d missing=%+v", checkedAt, missingAt)
	}
	for _, state := range []string{"registered file missing: Movies/unreadable.mkv", "registered file restored: Movies/unreadable.mkv"} {
		if events := f.titleEvents(t, state); len(events) != 0 {
			t.Fatalf("transient error recorded %q: %v", state, events)
		}
	}
}

func TestReconcilerSkipsPathsOutsideTheMediaRoot(t *testing.T) {
	f := newReconcileFixture(t)
	f.insertMovie(t, 1, "Escaping movie")
	f.insertMovieFile(t, 10, 1, "../escape.mkv", 9)

	processed, err := f.rec.tick(context.Background())
	if !errors.Is(err, errReconcileUnsafePath) {
		t.Fatalf("unsafe path was not reported: err=%v", err)
	}
	if processed != 0 {
		t.Fatalf("unsafe path was processed: %d", processed)
	}
	checkedAt, missingAt := f.state(t, 10)
	if checkedAt != 9 || missingAt.Valid {
		t.Fatalf("unsafe path changed the row: checked=%d missing=%+v", checkedAt, missingAt)
	}
	if events := f.titleEvents(t, "registered file missing: ../escape.mkv"); len(events) != 0 {
		t.Fatalf("unsafe path recorded an event: %v", events)
	}
}

func TestReconcilerChecksOnlyTheOldestBatch(t *testing.T) {
	f := newReconcileFixture(t)
	f.rec.Batch = 2
	oldest := map[int64]int64{1: 500, 2: 400, 3: 300, 4: 200, 5: 100}
	for id, checkedAt := range oldest {
		f.insertMovie(t, id, fmt.Sprintf("Movie %d", id))
		relative := fmt.Sprintf("Movies/%d.mkv", id)
		f.insertMovieFile(t, id, id, relative, checkedAt)
		f.writeMedia(t, relative)
	}

	processed, err := f.rec.tick(context.Background())
	if err != nil || processed != 2 {
		t.Fatalf("batch bound was not respected: processed=%d err=%v", processed, err)
	}
	for id, previous := range oldest {
		checkedAt, _ := f.state(t, id)
		refreshed := checkedAt > previous
		want := id == 4 || id == 5
		if refreshed != want {
			t.Fatalf("file %d checked_at=%d (was %d), refreshed=%t want %t", id, checkedAt, previous, refreshed, want)
		}
	}
}

func TestReconcilerSkipsFilesOwnedByQueuedOrganizationPlan(t *testing.T) {
	f := newReconcileFixture(t)
	f.insertMovie(t, 1, "Organizing movie")
	f.insertMovieFile(t, 10, 1, "Movies/organizing.mkv", 0)
	if _, err := f.db.Exec(`INSERT INTO organization_plans(id,state,snapshot,created_at,updated_at) VALUES('plan-1','queued',?,1,1)`,
		`{"id":"plan-1","state":"queued","files":[{"media_file_id":10,"media_id":1,"source":"Movies/organizing.mkv","destination":"Movies/Organized/organizing.mkv"}]}`); err != nil {
		t.Fatal(err)
	}

	processed, err := f.rec.tick(context.Background())
	if err != nil || processed != 0 {
		t.Fatalf("queued plan file was checked: processed=%d err=%v", processed, err)
	}
	checkedAt, missingAt := f.state(t, 10)
	if checkedAt != 0 || missingAt.Valid {
		t.Fatalf("queued plan file changed: checked=%d missing=%+v", checkedAt, missingAt)
	}
	if events := f.titleEvents(t, "registered file missing: Movies/organizing.mkv"); len(events) != 0 {
		t.Fatalf("queued plan file recorded an event: %v", events)
	}

	// Once the plan no longer owns it, the same absent path is checked.
	if _, err = f.db.Exec(`UPDATE organization_plans SET state='completed' WHERE id='plan-1'`); err != nil {
		t.Fatal(err)
	}
	if processed, err = f.rec.tick(context.Background()); err != nil || processed != 1 {
		t.Fatalf("released plan file was not checked: processed=%d err=%v", processed, err)
	}
	if events := f.titleEvents(t, "registered file missing: Movies/organizing.mkv"); len(events) != 1 {
		t.Fatalf("released plan file did not record the missing transition: %v", events)
	}
}

func TestReconcilerSkipsFilesWithActiveEpisodeDownloads(t *testing.T) {
	f := newReconcileFixture(t)
	f.insertActiveShow(t)
	for _, query := range []string{
		`INSERT INTO release_candidates(id,movie_id,title,size_bytes,published_at,payload,expires_at) VALUES('r1',10,'release',100,'2026-01-01T00:00:00Z',X'01',1)`,
		`INSERT INTO downloads(id,movie_id,release_id,title,info_hash,payload,client_url,save_path,state,kind,created_at,updated_at) VALUES('job',10,'r1','release','hash-1',X'01','https://unused.invalid','/unused','downloading','series',1,1)`,
		`INSERT INTO download_tv(download_id,series_tmdb_id,series_title,season_number,series_folder,naming) VALUES('job',10,'Active show',1,'TV','standard')`,
		`INSERT INTO episode_downloads(episode_id,download_id) VALUES(30,'job')`,
	} {
		if _, err := f.db.Exec(query); err != nil {
			t.Fatal(query, err)
		}
	}

	processed, err := f.rec.tick(context.Background())
	if err != nil || processed != 0 {
		t.Fatalf("active download file was checked: processed=%d err=%v", processed, err)
	}
	checkedAt, missingAt := f.state(t, 40)
	if checkedAt != 0 || missingAt.Valid {
		t.Fatalf("active download file changed: checked=%d missing=%+v", checkedAt, missingAt)
	}
	if events := f.titleEvents(t, "registered file missing: TV/Active show/show.mkv"); len(events) != 0 {
		t.Fatalf("active download file recorded an event: %v", events)
	}

	// A finished download no longer owns the file.
	if _, err = f.db.Exec(`UPDATE downloads SET state='completed' WHERE id='job'`); err != nil {
		t.Fatal(err)
	}
	if processed, err = f.rec.tick(context.Background()); err != nil || processed != 1 {
		t.Fatalf("finished download file was not checked: processed=%d err=%v", processed, err)
	}
	if events := f.titleEvents(t, "registered file missing: TV/Active show/show.mkv"); len(events) != 1 {
		t.Fatalf("finished download file did not record the missing transition: %v", events)
	}
}
