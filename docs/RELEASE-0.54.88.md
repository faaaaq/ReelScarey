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

## Publication and live deployment

Docker publication run `47296809921` passed. The verified multi-architecture manifest digest for
`0.54.88`, `latest` and the release commit tag is
`sha256:4e4a8c936dd749070157f9a616eadacb7d4edeff9ad9c1712a27c22506b88846`.
CI run `47296809809` also passed.

Live deployment completed on 2026-12-04: compose file backed up to
`compose.yml.bak-0.54.88`, config tree backed up to `config-backup-0.54.88`, image
pulled and container recreated. Startup logged version `0.54.88`; container is
healthy.
