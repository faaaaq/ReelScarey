package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"reflect"
	"time"

	"github.com/faaaaq/ReelScarey/internal/metadata"
)

type MetadataRefresh struct {
	Movie        metadata.Movie
	Series       *metadata.Series
	Seasons      []metadata.Season
	Information  metadata.Information
	SeasonCursor int
}

// QueueMetadataRefreshTx records a durable metadata refresh request in the
// current catalog transaction. Add/import paths use full=false; a manual
// library refresh uses full=true so every eligible loaded/upcoming season is
// fetched instead of the scheduled five-season rotation.
//
// Ownership boundary: metadata_refresh_queue and metadata_refresh_state are
// drained by internal/automation. This writer is the one documented catalog-side
// producer; do not add other writers here. A future read-only transaction
// helper should be used for the existing-library reads, not for this insert.
func QueueMetadataRefreshTx(ctx context.Context, tx *sql.Tx, mediaID int64, full bool) error {
	if mediaID < 1 {
		return ErrRevision
	}
	value := 0
	if full {
		value = 1
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO metadata_refresh_queue(media_id,full,next_attempt) VALUES(?,?,unixepoch()+10) ON CONFLICT(media_id) DO UPDATE SET requested_at=unixepoch(),full=CASE WHEN excluded.full=1 THEN 1 ELSE metadata_refresh_queue.full END,attempts=0,next_attempt=0,last_error=''`, mediaID, value)
	return err
}

// ApplyMetadataRefresh atomically applies fetched facts only while the catalog
// snapshot and scheduling authorization still match. Monitoring, files and
// canonical IDs are retained. Partial provider responses preserve cached facts.
//
// Ownership boundary: the metadata_refresh_state row written below is the
// scheduling state owned by internal/automation. It is updated here only as
// part of the same applied snapshot the automation refresher requested; new
// callers must go through the automation refresher rather than writing it
// directly.
func (s *Store) ApplyMetadataRefresh(ctx context.Context, expected Item, revision int64, fresh MetadataRefresh, authorize func(*sql.Tx) error) error {
	if fresh.Movie.TMDbID != expected.TMDbID || (expected.Kind == "series" && (fresh.Series == nil || fresh.Series.TMDbID != expected.TMDbID)) {
		return ErrRevision
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = authorize(tx); e != nil {
		return e
	}
	current, e := scan(tx.QueryRowContext(ctx, "SELECT "+columns+" FROM media_items WHERE id=?", expected.ID))
	if e != nil {
		return e
	}
	current.QualityProfile = nil
	expected.QualityProfile = nil
	// Availability can change while metadata is fetched without invalidating identity.
	current.Status = expected.Status
	if !reflect.DeepEqual(current, expected) {
		return ErrRevision
	}
	if expected.Kind == "series" {
		if e = bumpSeries(ctx, tx, expected.ID, revision); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, `UPDATE series_details SET series_status=COALESCE(NULLIF(?,''),series_status) WHERE media_id=?`, fresh.Series.SeriesStatus, expected.ID); e != nil {
			return e
		}
		if e = putSeasons(ctx, tx, expected.ID, fresh.Series.Seasons); e != nil {
			return e
		}
		for _, season := range fresh.Seasons {
			var seasonID, providerID int64
			if e = tx.QueryRowContext(ctx, `SELECT id,tmdb_id FROM seasons WHERE series_id=? AND number=?`, expected.ID, season.Number).Scan(&seasonID, &providerID); e != nil {
				return e
			}
			if providerID != season.TMDbID {
				return ErrRevision
			}
			for _, ep := range season.Episodes {
				var prior int64
				e = tx.QueryRowContext(ctx, `SELECT tmdb_id FROM episodes WHERE season_id=? AND number=?`, seasonID, ep.Number).Scan(&prior)
				if e != nil && e != sql.ErrNoRows {
					return e
				}
				if e == nil && prior != ep.TMDbID {
					return ErrRevision
				}
				// A partial provider response must not erase previously valid
				// facts: empty strings and missing runtimes keep the stored
				// values instead of overwriting them with null/blank.
				if _, e = tx.ExecContext(ctx, `INSERT INTO episodes(season_id,tmdb_id,number,title,overview,air_date,runtime_minutes) VALUES(?,?,?,?,?,?,?) ON CONFLICT(season_id,number) DO UPDATE SET title=COALESCE(NULLIF(excluded.title,''),episodes.title),overview=COALESCE(NULLIF(excluded.overview,''),episodes.overview),air_date=COALESCE(NULLIF(excluded.air_date,''),episodes.air_date),runtime_minutes=COALESCE(excluded.runtime_minutes,episodes.runtime_minutes)`, seasonID, ep.TMDbID, ep.Number, ep.Title, ep.Overview, ep.AirDate, ep.RuntimeMinutes); e != nil {
					return e
				}
			}
			// Same null-preserving merge for the season summary itself.
			if _, e = tx.ExecContext(ctx, `UPDATE seasons SET title=COALESCE(NULLIF(?,''),title),overview=COALESCE(NULLIF(?,''),overview),air_date=COALESCE(NULLIF(?,''),air_date),episode_count=?,loaded_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE id=?`, season.Title, season.Overview, season.AirDate, len(season.Episodes), seasonID); e != nil {
				return e
			}
		}
	}
	// The media row merges the same way: a partial provider response keeps
	// previously valid facts. A complete movie release list can also replace
	// the derived digital date with an empty selection.
	m := fresh.Movie
	digitalDate := m.DigitalReleaseDate
	if digitalDate == "" && !(expected.Kind == "movie" && m.DigitalReleaseDatesLoaded) {
		digitalDate = current.DigitalReleaseDate
	}
	if _, e = tx.ExecContext(ctx, `UPDATE media_items SET title=COALESCE(NULLIF(?,''),title),year=COALESCE(?,year),overview=COALESCE(NULLIF(?,''),overview),poster_path=COALESCE(NULLIF(?,''),poster_path),release_date=COALESCE(NULLIF(?,''),release_date),theatrical_release_date=COALESCE(NULLIF(?,''),theatrical_release_date),digital_release_date=?,physical_release_date=COALESCE(NULLIF(?,''),physical_release_date),runtime_minutes=COALESCE(?,runtime_minutes),original_language=COALESCE(NULLIF(?,''),original_language) WHERE id=?`, m.Title, m.Year, m.Overview, m.PosterPath, m.ReleaseDate, m.TheatricalReleaseDate, digitalDate, m.PhysicalReleaseDate, m.RuntimeMinutes, m.OriginalLanguage, expected.ID); e != nil {
		return e
	}
	payload, e := json.Marshal(fresh.Information)
	if e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO media_enrichment(media_id,payload,updated_at) VALUES(?,?,?) ON CONFLICT(media_id) DO UPDATE SET payload=excluded.payload,updated_at=excluded.updated_at`, expected.ID, string(payload), time.Now().Unix()); e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO metadata_refresh_state(media_id,last_success,season_cursor,state,message) VALUES(?,?,?,'ready','Metadata refreshed; monitoring and files preserved.') ON CONFLICT(media_id) DO UPDATE SET last_success=excluded.last_success,season_cursor=excluded.season_cursor,state=excluded.state,message=excluded.message`, expected.ID, time.Now().Unix(), fresh.SeasonCursor); e != nil {
		return e
	}
	return tx.Commit()
}
