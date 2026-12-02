package automation

import (
	"context"
	"testing"

	"github.com/faaaaq/ReelScarey/internal/releaseguard"
)

// A library rule makes the matching release ineligible, so a download-mode run
// records why it was rejected and queues nothing. A rule saved for another
// library leaves the same title alone.
func TestScheduledSearchHonorsLibraryReleaseExclusions(t *testing.T) {
	for _, test := range []struct {
		library   string
		pattern   string
		wantQueue int
	}{
		{"movies", "english", 0},
		{"tv", "english", 1},
	} {
		t.Run(test.library, func(t *testing.T) {
			f := setup(t)
			ctx := context.Background()
			if _, e := releaseguard.NewExclusions(f.db).Add(ctx, test.library, test.pattern); e != nil {
				t.Fatal(e)
			}
			configure(t, f.s, true, "download", 10)
			if e := f.s.Request(ctx); e != nil {
				t.Fatal(e)
			}
			if _, e := f.s.ProcessNext(ctx); e != nil {
				t.Fatal(e)
			}
			var count int
			if e := f.db.QueryRow(`SELECT COUNT(*) FROM downloads`).Scan(&count); e != nil {
				t.Fatal(e)
			}
			if count != test.wantQueue {
				t.Fatalf("queued %d downloads, want %d", count, test.wantQueue)
			}
			runs, e := f.s.Runs(ctx)
			if e != nil || len(runs) == 0 {
				t.Fatalf("runs: %v %v", runs, e)
			}
			results, e := f.s.Results(ctx, runs[0].ID)
			if e != nil || len(results) != 1 {
				t.Fatalf("results: %+v %v", results, e)
			}
			if test.wantQueue == 0 {
				if results[0].Outcome == "match" || results[0].Outcome == "queued" {
					t.Fatalf("excluded release still reported a match: %+v", results[0])
				}
				for _, decision := range results[0].Decisions {
					if decision.Eligible {
						t.Fatalf("excluded release stayed eligible: %+v", decision)
					}
				}
			} else if results[0].Outcome != "queued" {
				t.Fatalf("allowed release was not queued: %+v", results[0])
			}
		})
	}
}

// The rule set is attached to the scanned target, so a decision keeps the
// policy it was made under even after the owner edits the rules.
func TestScanTargetAttachesTheLibraryRules(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	if _, e := releaseguard.NewExclusions(f.db).Add(ctx, "movies", "cam"); e != nil {
		t.Fatal(e)
	}
	targets, e := f.s.targets(ctx, "", 10, "", "", 0, "")
	if e != nil || len(targets) == 0 {
		t.Fatalf("targets: %+v %v", targets, e)
	}
	if targets[0].LibraryKey != "movies" {
		t.Fatalf("library key: %q", targets[0].LibraryKey)
	}
	if len(targets[0].ExcludedPhrases) != 1 || targets[0].ExcludedPhrases[0] != "cam" {
		t.Fatalf("phrases: %v", targets[0].ExcludedPhrases)
	}
	if _, e = releaseguard.NewExclusions(f.db).Add(ctx, "anime", "readnfo"); e != nil {
		t.Fatal(e)
	}
	if len(targets[0].ExcludedPhrases) != 1 {
		t.Fatal("an already-scanned target changed after a rule edit")
	}
}
