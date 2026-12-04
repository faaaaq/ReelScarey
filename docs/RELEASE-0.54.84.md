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

Docker publication run `47276829986` passed the amd64 candidate build, release
startup/backup/storage-recovery checks, the arm64 build, manifest assembly and
the final-tag pulls. The verified multi-architecture manifest digest for
`0.54.84`, `latest` and the release commit tag is
`sha256:391290bcfc1a5a44535d37f96db00e7abf05c2e582c3393efdeaf0ed66fa41da`.

The live Compose service was upgraded to `0.54.84` on 2026-12-04. The compose
file was backed up to `compose.yml.bak-0.54.84`, the image was pulled and the
container recreated. Startup logged version `0.54.84`. A focused search then
queued episodes 6-9 of `A Returner's Magic Should Be Special` (season 2), which
had previously failed on title identity and the `H.264` codec label.
