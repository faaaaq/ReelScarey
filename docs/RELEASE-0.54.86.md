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

## Publication and live deployment

Docker publication run `47288118386` passed. The verified multi-architecture manifest digest for
`0.54.86`, `latest` and the release commit tag is
`sha256:3aad1863f38da672aa05bd82c2309e0ae7ba5518c0b225873d4d6ac45336b766`.
CI run `47288118358` also passed.

Live deployment completed on 2026-12-04: compose file backed up to
`compose.yml.bak-0.54.86`, config tree backed up to `config-backup-0.54.86`, image
pulled and container recreated. Startup logged version `0.54.86`; container is
healthy.
