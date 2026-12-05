# Release 0.54.98

## Changes

### Transfer and importer

- Manual TV searches and manual torrent season targets now include episodes
  whose only registration the reconciler marked missing on disk. Previously a
  missing registration still counted as present, so searching an episode whose
  video had moved or been deleted failed with "There are no selected missing
  episodes for this search."
- Existing-file registration may replace a missing registration: a video that
  moved outside the app (e.g. the Anime library files relocated to the flat
  root) can be registered at its new location for the same episodes instead of
  being refused with "This episode already has a registered file." Present
  registrations still occupy their episodes, and a registered scan file
  refuses a changed match. A stale missing row remains as the last known
  location until duplicate review resolves it.

### Web

- The Search All Monitored watcher counts `retrying` runs as active work, so a
  pass whose provider requests are failing and retrying keeps the live
  progress dialog (with the server's own retry message) instead of resolving
  prematurely or sitting unexplained.

## Validation

- Backend: `go test ./... -count=1` (all packages), `go vet ./...`,
  `gofmt -l cmd internal` clean, `go build ./cmd/reelscarey`.
- Frontend: `npm run format:check`, `npm run check`, `npm test` (99 files,
  674 tests) and `npm run build`.
- New tests: a missing registration allows the season search and a restored
  file blocks it; existing-file registration replaces a missing registration
  while present registrations refuse; the watcher stays live through a
  retrying run and completes when it finishes.
- This release changes importer behavior (the existing-file registration
  path), so the code commit runs the branch CI checks on primary before the
  release commit is pushed.

## Notes

- No schema or migration changes.
- The provider request failures the release was motivated by were diagnosed on
  the live server as indexer-side retries ("A provider or storage request
  failed"), with the scheduler's cursor advancing and the VPN tunnel up; the
  bounded retry backoff handles recovery and this release makes the UI report
  that state honestly.
- The full `go test -race ./...` suite remains a manual pre-release check.

## Publication and live deployment

Recorded after publication.
