package releaseguard

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode"
)

// Phrase matching lives in the quality package, which owns release title
// normalization. This store keeps the owner's saved library rules and the
// normalized form used for matching and uniqueness.

const (
	// MaxExclusionPatternRunes bounds one saved word or phrase.
	MaxExclusionPatternRunes = 80
	// MaxExclusionsPerLibrary bounds how many rules one library may carry.
	MaxExclusionsPerLibrary = 200
)

// ErrExclusion reports a rejected exclusion rule.
var ErrExclusion = errors.New("Choose a library and a word or phrase of 1-80 printable characters; each rule must be unique within its library.")

// Exclusion is one owner-defined rule for one library.
type Exclusion struct {
	ID         int64  `json:"id"`
	LibraryKey string `json:"library_key"`
	Pattern    string `json:"pattern"`
	CreatedAt  int64  `json:"created_at"`
}

// ExclusionStore persists library-scoped release exclusions.
type ExclusionStore struct{ db *sql.DB }

// NewExclusions returns an exclusion store over the application database.
func NewExclusions(db *sql.DB) *ExclusionStore { return &ExclusionStore{db: db} }

// NormalizeExclusion collapses a typed pattern into the comparison form:
// lowercase letters and digits separated by single spaces. A pattern that
// normalizes to nothing is invalid, because it would match every release.
func NormalizeExclusion(pattern string) (string, error) {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" || len([]rune(pattern)) > MaxExclusionPatternRunes {
		return "", ErrExclusion
	}
	var b strings.Builder
	lastSpace := true
	for _, r := range pattern {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(unicode.ToLower(r))
			lastSpace = false
		case r == ' ' || r == '-' || r == '_' || r == '.' || r == '\'':
			if !lastSpace {
				b.WriteByte(' ')
				lastSpace = true
			}
		default:
			// Punctuation stays part of the typed pattern, but only letters and
			// digits take part in matching.
			continue
		}
	}
	normalized := strings.TrimSpace(b.String())
	if normalized == "" {
		return "", ErrExclusion
	}
	return normalized, nil
}

// Add saves one rule for a library. Re-adding the same normalized phrase is
// reported as ErrExclusion so the owner sees the rule already exists instead of
// a silent duplicate.
func (s *ExclusionStore) Add(ctx context.Context, libraryKey, pattern string) (Exclusion, error) {
	libraryKey = strings.TrimSpace(libraryKey)
	pattern = strings.TrimSpace(pattern)
	if libraryKey == "" || strings.ContainsFunc(libraryKey, unicode.IsControl) {
		return Exclusion{}, ErrExclusion
	}
	normalized, err := NormalizeExclusion(pattern)
	if err != nil {
		return Exclusion{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Exclusion{}, err
	}
	defer tx.Rollback()
	var exists int
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM library_release_exclusions WHERE library_key=? AND normalized=?`, libraryKey, normalized).Scan(&exists); err != nil {
		return Exclusion{}, err
	}
	if exists > 0 {
		return Exclusion{}, ErrExclusion
	}
	var count int
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM library_release_exclusions WHERE library_key=?`, libraryKey).Scan(&count); err != nil {
		return Exclusion{}, err
	}
	if count >= MaxExclusionsPerLibrary {
		return Exclusion{}, ErrExclusion
	}
	now := time.Now().Unix()
	result, err := tx.ExecContext(ctx, `INSERT INTO library_release_exclusions(library_key,pattern,normalized,created_at) VALUES(?,?,?,?)`, libraryKey, pattern, normalized, now)
	if err != nil {
		return Exclusion{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Exclusion{}, err
	}
	if err = tx.Commit(); err != nil {
		return Exclusion{}, err
	}
	return Exclusion{ID: id, LibraryKey: libraryKey, Pattern: pattern, CreatedAt: now}, nil
}

// Remove deletes one rule by ID. Removing a missing rule is not an error.
func (s *ExclusionStore) Remove(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM library_release_exclusions WHERE id=?`, id)
	return err
}

// List returns every saved rule, ordered by library then pattern.
func (s *ExclusionStore) List(ctx context.Context) ([]Exclusion, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,library_key,pattern,created_at FROM library_release_exclusions ORDER BY library_key,normalized,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Exclusion{}
	for rows.Next() {
		var item Exclusion
		if err := rows.Scan(&item.ID, &item.LibraryKey, &item.Pattern, &item.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// ByLibrary returns the normalized phrases for each library. Callers snapshot
// the map once and reuse it, so a rule edit can never change a decision that
// was already based on the older policy.
func (s *ExclusionStore) ByLibrary(ctx context.Context) (map[string][]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT library_key,normalized FROM library_release_exclusions ORDER BY library_key,normalized`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var library, phrase string
		if err := rows.Scan(&library, &phrase); err != nil {
			return nil, err
		}
		out[library] = append(out[library], phrase)
	}
	return out, rows.Err()
}
