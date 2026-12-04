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

## Publication and live deployment

Docker publication run `47291157418` passed. The verified multi-architecture manifest digest for
`0.54.87`, `latest` and the release commit tag is
`sha256:91f30ee35e8f2a2eca103d062287152d31a731a1e8daa5be406794542cf99103`.
CI run `47291157320` also passed.

Live deployment completed on 2026-12-04: compose file backed up to
`compose.yml.bak-0.54.87`, config tree backed up to `config-backup-0.54.87`, image
pulled and container recreated. Startup logged version `0.54.87`; container is
healthy.
