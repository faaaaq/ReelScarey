package youtube

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/faaaaq/ReelScarey/internal/database"
)

// panicDownloader explodes inside the acquisition handler. The panic must be
// contained by the worker and recorded as one bounded failed job.
type panicDownloader struct{ testDownloader }

func (panicDownloader) DownloadWithSubtitles(context.Context, string, string, DownloadOptions) (DownloadResult, error) {
	panic("fixture downloader exploded")
}

func TestPanickingDownloaderFailsJobWithoutCrashing(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	db, err := database.Open(ctx, filepath.Join(base, "config"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := NewStore(db)
	c, err := s.CreateCollection(ctx, "Generated")
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Preview(ctx, Video{ID: "abcdefghijk", Title: "Generated"}, Target{Kind: "custom", CollectionID: c.ID})
	if err != nil {
		t.Fatal(err)
	}
	j, err := s.Queue(ctx, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	w := Worker{Store: s, Downloader: panicDownloader{}, Prober: testProber{}, StagingRoot: filepath.Join(base, "staging")}
	worked, err := w.ProcessOne(ctx)
	if !worked || !errors.Is(err, ErrJobPanicked) {
		t.Fatalf("panic was not reported as a bounded failure: worked=%v err=%v", worked, err)
	}
	got, err := s.Job(ctx, j.ID)
	if err != nil || got.State != "failed" || got.Message != jobPanicMessage {
		t.Fatalf("panicked job state: %+v %v", got, err)
	}
	var owner string
	var until int64
	if err = db.QueryRow(`SELECT lease_owner,lease_until FROM youtube_jobs WHERE id=?`, j.ID).Scan(&owner, &until); err != nil {
		t.Fatal(err)
	}
	if owner != "" || until != 0 {
		t.Fatalf("panicked job still leased: owner=%q until=%d", owner, until)
	}
	// The worker survives: the failed job is not reclaimed and no panic
	// escapes the next pass.
	if worked, err = w.ProcessOne(ctx); worked || err != nil {
		t.Fatalf("worker did not survive the panic: worked=%v err=%v", worked, err)
	}
}
