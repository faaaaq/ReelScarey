# Release 0.54.86

## Changes

- English-dub-only matching now assumes a dual-audio release includes English
  unless it names a non-English language other than the implicit Japanese
  partner. Titles such as "Dual Audio JPN" and "Dual Audio - Japanese" now
  qualify; only dual-audio labels naming another language (French, Hindi, etc.)
  are rejected.
- `internal/quality/dub.go`: `DualAudioEvidence` no longer treats Japanese/JPN/JP
  as evidence against English audio.

## Validation

- Frontend: `npm run format:check`, `npm run check`, `npm test` and
  `npm run build`.
- Backend, after the frontend build: `go test ./...`, `go vet ./...` and
  `go build ./cmd/reelscarey`.
- `gofmt -l` clean on the changed Go files.

## Notes

- No schema, auth, downloader, importer or organization write-path changes.
- Quality/matching behavior change for English-dub-only Anime shows.
