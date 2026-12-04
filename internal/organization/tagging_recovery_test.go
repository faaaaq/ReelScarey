package organization

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// crashInPlaceTitleEdit drives an applied in-place title plan through its
// "planned" phase and stops where a crash would: the journal stage holds the
// bounded header backup and the registered file already carries the edited
// bytes, while the durable snapshot still says "planned" because
// savePhase("prepared") never ran. It returns the plan ID.
func crashInPlaceTitleEdit(t *testing.T, f reviewFixture, edited []byte) string {
	t.Helper()
	ctx := context.Background()
	p, err := f.s.PreviewEmbeddedTitle(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.s.Apply(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	if p, err = f.s.Plan(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	root, _, err := f.s.openRoot(p.Root)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	unlock := ReadMedia()
	defer unlock()
	if err = f.s.validateReplacement(ctx, root, f.s.db, p); err != nil {
		t.Fatal(err)
	}
	if err = checkSource(ctx, root, p.Replacement.Original, true); err != nil {
		t.Fatal(err)
	}
	if err = f.s.prepareEmbeddedTitle(ctx, root, &p); err != nil {
		t.Fatal(err)
	}
	stored, err := f.s.Plan(ctx, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Phase != "planned" || stored.Replacement.InPlace {
		t.Fatalf("crash state was not reached: phase=%q in_place=%v", stored.Phase, stored.Replacement.InPlace)
	}
	limit := stored.Replacement.Original.Size
	if limit > titleHeaderBackupBytes {
		limit = titleHeaderBackupBytes
	}
	stage, err := os.Stat(filepath.Join(f.cfg.MediaDir, filepath.FromSlash(stored.Replacement.TagStage)))
	if err != nil || stage.Size() != limit {
		t.Fatalf("header backup: size=%v err=%v, want %d", stage, err, limit)
	}
	got, err := os.ReadFile(filepath.Join(f.cfg.MediaDir, filepath.FromSlash(stored.Replacement.Original.Source)))
	if err != nil || !bytes.Equal(got, edited) {
		t.Fatalf("registered file was not edited: %q err=%v", got, err)
	}
	return stored.ID
}

// A crash between the in-place edit and the durable "prepared" phase leaves a
// modified registered file under a "planned" plan. Startup recovery must put
// the reviewed bytes back and let the resumed plan finish, so the file is never
// silently accepted as reviewed while it still differs.
func TestRecoverInterruptedInPlaceTitleEditRestoresHeaderAndResumes(t *testing.T) {
	ctx := context.Background()
	f := newReviewFixture(t)
	before := []byte("matroska-header-before-the-title-edit")
	after := []byte("matroska-header-after-a-longer-title-edit")
	const rel = "Movies/Film/Film.mkv"
	f.movie(t, 1, rel, before)

	f.s.SetTagger(func(context.Context, *os.File, *os.File, string, string) (string, error) {
		t.Fatal("an interrupted in-place edit fell back to the remux stage")
		return "", nil
	})
	f.s.SetInPlaceTagger(func(ctx context.Context, path, extension, title string, beforeSize int64) (string, error) {
		if e := os.WriteFile(path, after, 0600); e != nil {
			return "", e
		}
		return `{"embedded_title":"Review movie"}`, nil
	})

	id := crashInPlaceTitleEdit(t, f, after)
	registered := filepath.Join(f.cfg.MediaDir, filepath.FromSlash(rel))
	// Recovery is idempotent and journals once even when it runs again.
	for i := 0; i < 2; i++ {
		if err := f.s.RecoverInterruptedTitleEdits(ctx); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(registered)
	if err != nil || !bytes.Equal(got, before) {
		t.Fatalf("recovery did not restore the original bytes: %q err=%v", got, err)
	}
	p, err := f.s.Plan(ctx, id)
	if err != nil || p.State != "queued" || p.Phase != "planned" {
		t.Fatalf("recovered plan: state=%q phase=%q err=%v", p.State, p.Phase, err)
	}
	root, _, err := f.s.openRoot(p.Root)
	if err != nil {
		t.Fatal(err)
	}
	if err = checkSource(ctx, root, p.Replacement.Original, true); err != nil {
		root.Close()
		t.Fatalf("restored file does not match the reviewed original: %v", err)
	}
	root.Close()
	var events int
	if err = f.db.QueryRow(`SELECT COUNT(*) FROM activity_events WHERE kind='organization' AND object_id=? AND state=?`, id, titleRecoveryRepaired).Scan(&events); err != nil || events != 1 {
		t.Fatalf("recovery journal: %d err=%v", events, err)
	}
	// The plan resumes against the restored original and completes normally.
	if err = f.s.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if p, err = f.s.Plan(ctx, id); err != nil || p.State != "completed" || !p.Replacement.InPlace {
		t.Fatalf("resumed plan: state=%q in_place=%v err=%v", p.State, p.Replacement.InPlace, err)
	}
	if got, err = os.ReadFile(registered); err != nil || !bytes.Equal(got, after) {
		t.Fatalf("resumed edit: %q err=%v", got, err)
	}
}

// A failed plan in the same crash window is only "failed_safe" once the saved
// header backup restored the reviewed bytes; the fence is then cleared.
func TestRecordSafePhasesRestoresInterruptedInPlaceTitleEdit(t *testing.T) {
	ctx := context.Background()
	f := newReviewFixture(t)
	before := []byte("matroska-header-before-the-title-edit")
	after := []byte("matroska-header-after-a-longer-title-edit")
	const rel = "Movies/Film/Film.mkv"
	f.movie(t, 1, rel, before)
	f.s.SetTagger(func(context.Context, *os.File, *os.File, string, string) (string, error) {
		t.Fatal("an interrupted in-place edit fell back to the remux stage")
		return "", nil
	})
	f.s.SetInPlaceTagger(func(ctx context.Context, path, extension, title string, beforeSize int64) (string, error) {
		if e := os.WriteFile(path, after, 0600); e != nil {
			return "", e
		}
		return `{"embedded_title":"Review movie"}`, nil
	})

	id := crashInPlaceTitleEdit(t, f, after)
	if _, err := f.db.Exec(`UPDATE organization_plans SET state='failed' WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	p, err := f.s.Plan(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	f.s.recordSafePhases(ctx, &p)
	got, err := os.ReadFile(filepath.Join(f.cfg.MediaDir, filepath.FromSlash(rel)))
	if err != nil || !bytes.Equal(got, before) {
		t.Fatalf("failed_safe did not restore the original bytes: %q err=%v", got, err)
	}
	if p, err = f.s.Plan(ctx, id); err != nil || p.Phase != "failed_safe" {
		t.Fatalf("safe phase: %q err=%v", p.Phase, err)
	}
	if err = EnsureOrganizationAvailable(ctx, f.db); err != nil {
		t.Fatalf("a repaired plan still holds the unsafe fence: %v", err)
	}
}

// When the header backup cannot repair the file, the plan must keep the
// library-wide unsafe fence and its review; the modified bytes are never
// rewritten or presented as safe.
func TestRecordSafePhasesKeepsFenceWhenHeaderRepairFails(t *testing.T) {
	ctx := context.Background()
	f := newReviewFixture(t)
	before := []byte("matroska-header-before-the-title-edit")
	after := []byte("matroska-header-after-a-longer-title-edit")
	const rel = "Movies/Film/Film.mkv"
	f.movie(t, 1, rel, before)
	f.s.SetTagger(func(context.Context, *os.File, *os.File, string, string) (string, error) {
		t.Fatal("an interrupted in-place edit fell back to the remux stage")
		return "", nil
	})
	f.s.SetInPlaceTagger(func(ctx context.Context, path, extension, title string, beforeSize int64) (string, error) {
		if e := os.WriteFile(path, after, 0600); e != nil {
			return "", e
		}
		return `{"embedded_title":"Review movie"}`, nil
	})

	id := crashInPlaceTitleEdit(t, f, after)
	p, err := f.s.Plan(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	// The backup is gone: nothing can prove the file is the reviewed original.
	if err = os.Remove(filepath.Join(f.cfg.MediaDir, filepath.FromSlash(p.Replacement.TagStage))); err != nil {
		t.Fatal(err)
	}
	if _, err = f.db.Exec(`UPDATE organization_plans SET state='failed' WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	if p, err = f.s.Plan(ctx, id); err != nil {
		t.Fatal(err)
	}
	f.s.recordSafePhases(ctx, &p)
	if p, err = f.s.Plan(ctx, id); err != nil || p.Phase != "planned" {
		t.Fatalf("unrepaired plan phase: %q err=%v", p.Phase, err)
	}
	if err = EnsureOrganizationAvailable(ctx, f.db); err == nil {
		t.Fatal("an unrepaired in-place edit did not hold the unsafe fence")
	}
	got, err := os.ReadFile(filepath.Join(f.cfg.MediaDir, filepath.FromSlash(rel)))
	if err != nil || !bytes.Equal(got, after) {
		t.Fatalf("the unrepaired file was rewritten: %q err=%v", got, err)
	}
	var events int
	if err = f.db.QueryRow(`SELECT COUNT(*) FROM activity_events WHERE kind='organization' AND object_id=? AND state=?`, id, titleRecoveryUnsafe).Scan(&events); err != nil || events != 1 {
		t.Fatalf("unsafe journal: %d err=%v", events, err)
	}
	// Startup recovery must not queue the unrepaired plan again either.
	if err = f.s.RecoverInterruptedTitleEdits(ctx); err != nil {
		t.Fatal(err)
	}
	if p, err = f.s.Plan(ctx, id); err != nil || p.State != "failed" || p.Phase != "planned" {
		t.Fatalf("recovered unsafe plan: state=%q phase=%q err=%v", p.State, p.Phase, err)
	}
}

// A same-size content edit by another writer between the crash and the startup
// sweep must never be overwritten by the saved header backup: recovery refuses,
// keeps the unsafe fence and leaves the file alone.
func TestRecoverInterruptedInPlaceTitleEditRefusesAChangedFile(t *testing.T) {
	ctx := context.Background()
	f := newReviewFixture(t)
	before := []byte("matroska-header-before-the-title-edit")
	after := []byte("matroska-header-after-a-longer-title-edit")
	tampered := []byte("matroska-header-ALTER-a-longer-title-edit")
	if len(tampered) != len(after) {
		t.Fatalf("tampered content must keep the size: %d != %d", len(tampered), len(after))
	}
	const rel = "Movies/Film/Film.mkv"
	f.movie(t, 1, rel, before)

	f.s.SetTagger(func(context.Context, *os.File, *os.File, string, string) (string, error) {
		t.Fatal("an interrupted in-place edit fell back to the remux stage")
		return "", nil
	})
	f.s.SetInPlaceTagger(func(ctx context.Context, path, extension, title string, beforeSize int64) (string, error) {
		if e := os.WriteFile(path, after, 0600); e != nil {
			return "", e
		}
		return `{"embedded_title":"Review movie"}`, nil
	})

	id := crashInPlaceTitleEdit(t, f, after)
	p, err := f.s.Plan(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if p.Replacement.PostEdit == nil {
		t.Fatal("the interrupted edit recorded no post-edit state")
	}
	// The other writer keeps both the size and the recorded modification time,
	// so only the content check can tell the file is no longer the edit's own.
	registered := filepath.Join(f.cfg.MediaDir, filepath.FromSlash(rel))
	stamp := time.Unix(0, p.Replacement.PostEdit.Mtime)
	if err = os.WriteFile(registered, tampered, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Chtimes(registered, stamp, stamp); err != nil {
		t.Fatal(err)
	}

	if err = f.s.RecoverInterruptedTitleEdits(ctx); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(registered); err != nil || !bytes.Equal(got, tampered) {
		t.Fatalf("recovery rewrote a file another writer changed: %q err=%v", got, err)
	}
	if p, err = f.s.Plan(ctx, id); err != nil || p.State != "failed" || p.Phase != "planned" {
		t.Fatalf("refused plan: state=%q phase=%q err=%v", p.State, p.Phase, err)
	}
	if err = EnsureOrganizationAvailable(ctx, f.db); err == nil {
		t.Fatal("a refused restore did not hold the unsafe fence")
	}
	var events int
	if err = f.db.QueryRow(`SELECT COUNT(*) FROM activity_events WHERE kind='organization' AND object_id=? AND state=?`, id, titleRecoveryUnsafe).Scan(&events); err != nil || events != 1 {
		t.Fatalf("unsafe journal: %d err=%v", events, err)
	}
	// A second sweep must not change its answer either.
	if err = f.s.RecoverInterruptedTitleEdits(ctx); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(registered); err != nil || !bytes.Equal(got, tampered) {
		t.Fatalf("repeated recovery rewrote the changed file: %q err=%v", got, err)
	}
}

// A crash inside the editor itself leaves no post-edit record; the sweep still
// repairs the partially written header from the journaled backup.
func TestRecoverInterruptedInPlaceTitleEditWithoutARecordStillRestores(t *testing.T) {
	ctx := context.Background()
	f := newReviewFixture(t)
	before := []byte("matroska-header-before-the-title-edit")
	after := []byte("matroska-header-after-a-longer-title-edit")
	const rel = "Movies/Film/Film.mkv"
	f.movie(t, 1, rel, before)
	f.s.SetTagger(func(context.Context, *os.File, *os.File, string, string) (string, error) {
		t.Fatal("an interrupted in-place edit fell back to the remux stage")
		return "", nil
	})
	f.s.SetInPlaceTagger(func(ctx context.Context, path, extension, title string, beforeSize int64) (string, error) {
		if e := os.WriteFile(path, after, 0600); e != nil {
			return "", e
		}
		return `{"embedded_title":"Review movie"}`, nil
	})

	id := crashInPlaceTitleEdit(t, f, after)
	p, err := f.s.Plan(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a crash before the post-edit state was journaled, with the
	// editor's partial write still on disk.
	p.Replacement.PostEdit = nil
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.db.Exec(`UPDATE organization_plans SET snapshot=? WHERE id=?`, string(raw), id); err != nil {
		t.Fatal(err)
	}
	registered := filepath.Join(f.cfg.MediaDir, filepath.FromSlash(rel))
	if err = os.WriteFile(registered, after[:12], 0600); err != nil {
		t.Fatal(err)
	}

	if err = f.s.RecoverInterruptedTitleEdits(ctx); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(registered); err != nil || !bytes.Equal(got, before) {
		t.Fatalf("recovery did not restore the partially written original: %q err=%v", got, err)
	}
	if p, err = f.s.Plan(ctx, id); err != nil || p.State != "queued" || p.Phase != "planned" {
		t.Fatalf("recovered plan: state=%q phase=%q err=%v", p.State, p.Phase, err)
	}
	var events int
	if err = f.db.QueryRow(`SELECT COUNT(*) FROM activity_events WHERE kind='organization' AND object_id=? AND state=?`, id, titleRecoveryRepaired).Scan(&events); err != nil || events != 1 {
		t.Fatalf("recovery journal: %d err=%v", events, err)
	}
}

// The embedded-title probe runs outside the database transaction: a probe that
// itself needs the database must not wait on the connection the transaction
// holds.
func TestPreviewEmbeddedTitleProbesOutsideTheTransaction(t *testing.T) {
	ctx := context.Background()
	f := newReviewFixture(t)
	f.movie(t, 1, "Movies/Film/Film.mkv", []byte("matroska-header"))
	f.db.SetMaxOpenConns(1)
	t.Cleanup(func() { f.db.SetMaxOpenConns(0) })
	f.s.SetProbe(func(ctx context.Context, file *os.File) (string, error) {
		probeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		var one int
		if err := f.db.QueryRowContext(probeCtx, `SELECT 1`).Scan(&one); err != nil {
			return "", err
		}
		return `{"embedded_title":"Probed title"}`, nil
	})
	p, err := f.s.PreviewEmbeddedTitle(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if p.Replacement.PreviousTitle == nil || *p.Replacement.PreviousTitle != "Probed title" {
		t.Fatalf("probed previous title: %v", p.Replacement.PreviousTitle)
	}
}
