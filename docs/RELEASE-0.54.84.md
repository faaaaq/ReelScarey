# Release 0.54.84

## Changes

- Anime and standard TV release matching now treats codec labels such as
  `H.264`/`H.265` (and `x264`/`x265`) as technical evidence instead of an
  extra episode number. A release named `... S02E06 1080p CR WEB-DL DUAL
  AAC2.0 H.264 (...)` now matches instead of being rejected as ambiguous.
- Apostrophe folding from 0.54.83 remains in effect.
- `docs/AUTOMATION.md` records the apostrophe-folding rule.

## Validation

- Frontend: `npm run format:check`, `npm run check`, `npm test` and
  `npm run build`.
- Backend, after the frontend build: `go test ./...`, `go vet ./...` and
  `go build ./cmd/reelscarey`.
- `gofmt -l` clean on the changed Go files.

## Notes

- New coverage: an apostrophe-containing canonical title matching a release
  spelled without it, and a release carrying an `H.264` codec label.
- No schema, auth, downloader, importer or organization write-path changes.

## Publication and live deployment

- Publication run and verified manifest digest: recorded after the Docker
  Workflow completes.
- Live Compose upgrade: pending unless the dedicated acceptance key is reachable
  from the publishing terminal.
