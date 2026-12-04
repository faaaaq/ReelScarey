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

Docker publication run `47274269500` passed the amd64 candidate build, release
startup/backup/storage-recovery checks, the arm64 build, manifest assembly and
the final-tag pulls. The verified multi-architecture manifest digest for
`0.54.83`, `latest` and the release commit tag is
`sha256:fadb63130c890f55fd7ca17747d316b0c6489061963992703911d52863000dd6`.

The live Compose service has not been upgraded. SSH to `scareypit`
(`192.168.10.46`) timed out from this environment, so the upgrade is recorded
as pending rather than attempted. The standing instruction to move
`/home/faaaaq/configs/reelscarey/compose.yml` to the versioned `0.54.83` tag
after a backup still applies and needs a terminal where the acceptance key is
accepted.
