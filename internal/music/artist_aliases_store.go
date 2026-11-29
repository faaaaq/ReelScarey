package music

import (
	"context"
	"strings"
	"time"
)

// ArtistAlias maps a local spelling to the catalog artist name. Aliases are
// owner-maintained; the reviewed groups in normalize.go stay in code.
type ArtistAlias struct {
	ID        int64  `json:"id"`
	Alias     string `json:"alias"`
	Canonical string `json:"canonical"`
	Source    string `json:"source"`
}

// ListArtistAliases returns every saved alias, newest first.
func (s *Service) ListArtistAliases(ctx context.Context) ([]ArtistAlias, error) {
	rows, err := s.store.db.QueryContext(ctx, `SELECT id,alias,canonical,source FROM music_artist_aliases ORDER BY alias,canonical`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ArtistAlias{}
	for rows.Next() {
		var a ArtistAlias
		if err := rows.Scan(&a.ID, &a.Alias, &a.Canonical, &a.Source); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// SaveArtistAlias inserts or updates one alias pair and returns the row.
func (s *Service) SaveArtistAlias(ctx context.Context, alias, canonical, source string) (ArtistAlias, error) {
	alias = strings.TrimSpace(alias)
	canonical = strings.TrimSpace(canonical)
	if alias == "" || canonical == "" || len(alias) > 200 || len(canonical) > 200 {
		return ArtistAlias{}, ErrInvalidInput
	}
	if source != "musicbrainz" {
		source = "user"
	}
	now := time.Now().Unix()
	if _, err := s.store.db.ExecContext(ctx, `INSERT INTO music_artist_aliases(alias,canonical,source,created_at,updated_at)
		VALUES(?,?,?,?,?)
		ON CONFLICT(alias,canonical) DO UPDATE SET source=excluded.source,updated_at=excluded.updated_at`,
		alias, canonical, source, now, now); err != nil {
		return ArtistAlias{}, err
	}
	var a ArtistAlias
	if err := s.store.db.QueryRowContext(ctx, `SELECT id,alias,canonical,source FROM music_artist_aliases WHERE alias=? AND canonical=?`, alias, canonical).
		Scan(&a.ID, &a.Alias, &a.Canonical, &a.Source); err != nil {
		return ArtistAlias{}, err
	}
	return a, nil
}

// DeleteArtistAlias removes one alias row.
func (s *Service) DeleteArtistAlias(ctx context.Context, id int64) (bool, error) {
	result, err := s.store.db.ExecContext(ctx, `DELETE FROM music_artist_aliases WHERE id=?`, id)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}
