package transfer

import (
	"context"
	"strings"
	"testing"
)

// A completed download import queues the same reviewed track-cleanup plan the
// owner would create by hand when automatic cleanup is enabled. The import
// itself is unaffected either way.
func TestImportQueuesAutomaticTrackCleanup(t *testing.T) {
	for _, choice := range []string{"off", "subtitles"} {
		t.Run(choice, func(t *testing.T) {
			ctx := context.Background()
			f := setupWorkflow(t)
			if choice != "off" {
				if _, err := f.db.Exec(`UPDATE subtitle_preferences SET auto_cleanup=? WHERE id=1`, choice); err != nil {
					t.Fatal(err)
				}
			}
			j := f.queue(t)
			f.tick(t)
			f.complete(t, j, []byte(strings.Repeat("automatic cleanup video bytes ", 5000)))
			f.tick(t)
			if job, err := f.s.Job(ctx, j.ID); err != nil || job.State != "completed" {
				t.Fatalf("import did not complete: %+v %v", job, err)
			}
			var state, raw string
			err := f.db.QueryRow(`SELECT state,snapshot FROM organization_plans WHERE json_extract(snapshot,'$.track_cleanup') IS NOT NULL`).Scan(&state, &raw)
			if choice == "off" {
				if err == nil {
					t.Fatalf("cleanup was queued while the preference is off: %s", state)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if state != "queued" {
				t.Fatalf("automatic cleanup state = %s", state)
			}
			if !strings.Contains(raw, `"mode":"other_subtitles"`) || !strings.Contains(raw, `"action":"disable"`) {
				t.Fatalf("unexpected automatic cleanup request: %s", raw)
			}
		})
	}
}
