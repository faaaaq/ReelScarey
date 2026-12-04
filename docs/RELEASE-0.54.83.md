# Release 0.54.83

## Changes

- TV and Anime release matching now ignores apostrophes when comparing the
  canonical show title to the release prefix. A show titled "A Returner's Magic
  Should Be Special" now matches releases named "A Returners Magic Should Be
  Special ..." without requiring an alternate title. This fixes focused and
  automatic searches for shows whose TMDb title contains an apostrophe while
  release groups spell it without one.
- The change is limited to title-prefix evidence. It does not alter release
  scoring, quality profiles, exclusion matching or any download/import behavior.
- `docs/AUTOMATION.md` records the apostrophe-folding rule.

## Validation

- Frontend: `npm run format:check`, `npm run check`, `npm test` and
  `npm run build`.
- Backend, after the frontend build: `go test ./...`, `go vet ./...` and
  `go build ./cmd/reelscarey`.
- `gofmt -l` clean on the changed Go files.

## Notes

- New coverage: an apostrophe-containing canonical title matching a release
  spelled without it.
- No schema, auth, downloader, importer or organization write-path changes.

## Publication and live deployment

- Publication run and verified manifest digest: recorded after the Docker
  Workflow completes.
- Live Compose upgrade: pending unless the dedicated acceptance key is reachable
  from the publishing terminal.
