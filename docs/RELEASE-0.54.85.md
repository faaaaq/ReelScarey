# Release 0.54.85

## Changes

- Added a "Search All Monitored" button to the Movies, TV Shows, Anime and
  Music library pages. Movies/TV/Anime trigger the automation bulk search with
  the appropriate scope (`movie`, `series`, or `anime`); Music runs the monitored
  music search now.
- Extended automation bulk search to accept an `anime` scope so Anime library
  titles can be searched in one action.
- Updated `docs/API.md` for the new scope.

## Validation

- Frontend: `npm run format:check`, `npm run check`, `npm test` and
  `npm run build`.
- Backend, after the frontend build: `go test ./...`, `go vet ./...` and
  `go build ./cmd/reelscarey`.
- `gofmt -l` clean on the changed Go files.

## Notes

- No schema, auth, downloader, importer or organization write-path changes.
- Public API contract change: `/api/v1/automation/search-bulk` now accepts
  `scope: "anime"` in addition to `movie` and `series`.

## Publication and live deployment

Docker publication run `47280617848` passed the amd64 candidate build, release
startup/backup/storage-recovery checks, the arm64 build, manifest assembly and
the final-tag pulls. The verified multi-architecture manifest digest for
`0.54.85`, `latest` and the release commit tag is
`sha256:9b16030e1a9a3010a8ec68e104cd0d6ebad5a47a3e4d799a731b04e9696abe53`.
CI run `47280617877` also passed.

Live deployment is pending: SSH to scareypit (`192.168.1.47`) timed out from
this execution environment, so the Compose upgrade was not performed. The live
stack remains on `0.54.84` until the owner runs the documented upgrade with
`/home/faaaaq/configs/reelscarey/compose.yml` updated to `0.54.85`.
