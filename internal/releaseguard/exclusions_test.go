package releaseguard

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestExclusionStoreNormalizesAndScopesByLibrary(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	store := NewExclusions(db)

	added, err := store.Add(ctx, "movies", "  German  DL ")
	if err != nil {
		t.Fatal(err)
	}
	if added.Pattern != "German  DL" || added.LibraryKey != "movies" {
		t.Fatalf("stored rule: %+v", added)
	}
	if _, err = store.Add(ctx, "tv", "german-dl"); err != nil {
		t.Fatal(err)
	}
	// The same phrase in another library is a different rule; in the same
	// library it is a duplicate no matter how it was typed.
	if _, err = store.Add(ctx, "movies", "GERMAN.DL"); !errors.Is(err, ErrExclusion) {
		t.Fatalf("duplicate rule was accepted: %v", err)
	}
	rules, err := store.ByLibrary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rules["movies"]) != 1 || rules["movies"][0] != "german dl" {
		t.Fatalf("movies rules: %v", rules["movies"])
	}
	if len(rules["tv"]) != 1 || rules["anime"] != nil {
		t.Fatalf("rules leaked across libraries: %v", rules)
	}
	list, err := store.List(ctx)
	if err != nil || len(list) != 2 {
		t.Fatalf("list: %+v %v", list, err)
	}
	if err = store.Remove(ctx, added.ID); err != nil {
		t.Fatal(err)
	}
	if err = store.Remove(ctx, added.ID); err != nil {
		t.Fatalf("removing a missing rule must be idempotent: %v", err)
	}
	list, _ = store.List(ctx)
	if len(list) != 1 || list[0].LibraryKey != "tv" {
		t.Fatalf("removal did not keep the other library's rule: %+v", list)
	}
}

func TestExclusionStoreRejectsUnusableRules(t *testing.T) {
	ctx := context.Background()
	store := NewExclusions(openTestDB(t))
	for _, pattern := range []string{"", "   ", "...", "---", strings.Repeat("a", MaxExclusionPatternRunes+1)} {
		if _, err := store.Add(ctx, "movies", pattern); !errors.Is(err, ErrExclusion) {
			t.Fatalf("pattern %q was accepted: %v", pattern, err)
		}
	}
	if _, err := store.Add(ctx, "", "cam"); !errors.Is(err, ErrExclusion) {
		t.Fatal("a missing library key was accepted")
	}
	for i := 0; i < MaxExclusionsPerLibrary; i++ {
		if _, err := store.Add(ctx, "movies", "rule "+strings.Repeat("x", i%5)+string(rune('a'+i%26))+strings.Repeat("q", i/26)); err != nil {
			t.Fatalf("rule %d: %v", i, err)
		}
	}
	if _, err := store.Add(ctx, "movies", "one more"); !errors.Is(err, ErrExclusion) {
		t.Fatal("the per-library rule limit was not enforced")
	}
	if _, err := store.Add(ctx, "tv", "one more"); err != nil {
		t.Fatalf("another library should still accept a rule: %v", err)
	}
}
