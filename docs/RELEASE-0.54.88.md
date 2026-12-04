# Release 0.54.88

## Changes

- Show download status and progress on the Series details episode list, the
  item details page, and the library list status column. Active downloads now
  display queued/submitting/downloading/importing/blocked/failed state with
  percentage progress instead of only "Downloading".
- Added `web/src/useActiveDownloads.ts` polling the active download queue.

## Validation

- Frontend: `npm run format:check`, `npm run check`, `npm test` and
  `npm run build`.
- Backend, after the frontend build: `go test ./...`, `go vet ./...` and
  `go build ./cmd/reelscarey`.
- `gofmt -l` clean on the changed Go files.

## Notes

- No schema, auth, downloader, importer or organization write-path changes.
- Frontend-only change.
