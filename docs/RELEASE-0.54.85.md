# Release 0.54.85

## Changes

- Added a "Search All Monitored" button to the Movies, TV Shows, Anime and
  Music library pages. Movies/TV/Anime trigger the automation bulk search with
  the appropriate scope (`movie`, `series`, or `anime`); Music runs the monitored
  music search now.
- Extended automation bulk search to accept an `anime` scope so Anime library
  titles can be searched in one action.
- Updated `docs/API.md` for the new scope.

## Validation

- Frontend: `npm run format:check`, `npm run check`, `npm test` and
  `npm run build`.
- Backend, after the frontend build: `go test ./...`, `go vet ./...` and
  `go build ./cmd/reelscarey`.
- `gofmt -l` clean on the changed Go files.

## Notes

- No schema, auth, downloader, importer or organization write-path changes.
- Public API contract change: `/api/v1/automation/search-bulk` now accepts
  `scope: "anime"` in addition to `movie` and `series`.
