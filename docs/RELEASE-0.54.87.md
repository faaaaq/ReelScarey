# Release 0.54.87

## Changes

- Automatic search now tries the next eligible release when the best candidate
  is rejected by the Anime English-dub gate, instead of stopping and leaving the
  episode unmatched. A higher-scoring non-dub release no longer prevents a
  qualifying dual-audio release from being grabbed.
- Applies to single-episode automatic searches in download mode.

## Validation

- Frontend: `npm run format:check`, `npm run check`, `npm test` and
  `npm run build`.
- Backend, after the frontend build: `go test ./...`, `go vet ./...` and
  `go build ./cmd/reelscarey`.
- `gofmt -l` clean on the changed Go files.

## Notes

- No schema, auth, downloader, importer or organization write-path changes.
- Quality/matching behavior change for English-dub-only Anime shows.
