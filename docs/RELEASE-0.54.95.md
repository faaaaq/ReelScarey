# Release 0.54.95

## Changes

### Library and data safety

- Registered files are now checked against the disk by a bounded background
  reconciler: 100 files every 30 seconds, oldest check first, under the shared
  media read gate. Files claimed by pending organization plans or active
  episode imports are skipped, so nothing is marked missing mid-move or
  mid-import. A file that disappears is marked missing once with a journal
  entry naming the registered path; a file that returns clears the mark and
  refreshes its check. Transient filesystem errors touch nothing. Reads still
  never scan disk (migration 125 adds `checked_at`/`missing_at`).
- Planning, season counts and the television endpoint treat a
  missing-registered file as not available while keeping its identity
  (`file_id`/`file_path` stay visible), so a show honestly reports e.g.
  3 / 10 episodes on disk instead of claiming files that are gone.
- The release feed, announce path, RSS deferrals, mapped Anime automation and
  the transfer reservation guards now treat a missing registration as
  replaceable: deleted episodes become searchable again and the feed can
  re-acquire them, while present files keep their never-replaced guarantee.
  Automatic mapped Anime search derives its target identity from present files
  only, so an episode whose every registration is missing becomes eligible
  again.
- The series page labels such episodes "File missing" between On disk and
  Upcoming.

### Anime library layout

- The built-in Anime library now organizes anime movies and shows directly
  under `Anime/` instead of `Anime/Movies` and `Anime/TV Shows`; custom mixed
  collections keep their content subfolders. Anime movie discovery scans the
  Anime root, and title-folder derivation scopes flat titles correctly while
  still recognizing legacy nested paths. Existing registrations keep their
  saved paths. (Ships in this release; committed earlier on primary.)

## Validation

- Backend: `go test ./... -count=1` (all packages), `go vet ./...`,
  `gofmt -l cmd internal` clean, `go build ./cmd/reelscarey`.
- Frontend: `npm run format:check`, `npm run check`, `npm test` (666 tests)
  and `npm run build`.
- New coverage: reconciliation worker transitions (missing once, restore,
  transient-error safety, batch/LRU bounds, organization-plan and
  active-import exclusions), planning/television missing cases, RSS/announce/
  deferral/mapped variants proving a missing registration is searchable while
  a present one still blocks, and the "File missing" series label with honest
  season counts.
- Schema-version ledger tests updated for migrations 124 and 125.
- Because this release changes migrations and library planning/public
  responses, the code commits run the branch CI checks on primary before the
  release commit is pushed.

## Notes

- Migration 125 is append-only (`ALTER TABLE ADD COLUMN`); back up SQLite
  before upgrading as usual.
- The reconciler marks and journals only; it never deletes registrations or
  media bytes. A missing episode's registered path is kept as the last known
  location.
- The full `go test -race ./...` suite remains a manual pre-release check.

## Publication and live deployment

Recorded after publication.
