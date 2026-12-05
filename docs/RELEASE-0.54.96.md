# Release 0.54.96

## Changes

### Web and API

- The calendar month grid rendered one 50-item page, so a month with more
  episodes showed a blank second half (e.g. November's episodes after the 50th
  never appeared) and the adjacent-month leading/trailing cells could never
  fill, because the server clamps responses strictly to the calendar month.
- `GET /api/v1/calendar` gains an optional `grid=1` parameter: the month grid
  now requests the complete visible Sunday-first week span (including
  adjacent-month days), page 1, bounded at 1000 entries with the same stable
  ordering. `total` still counts the whole span, so truncation is visible
  rather than silent. The agenda/list view keeps its 50-item paging, Wanted
  rejects the parameter, and any other `grid` value is a 400.
- The grid's page-limit notice now states the 1000-entry bound honestly.
  Additive and backward compatible; documented in `docs/API.md` and
  `docs/PLANNING.md`.

## Validation

- Frontend: `npm run format:check`, `npm run check`, `npm test` (667 tests)
  and `npm run build` on the changed UI.
- Backend, after the frontend build: `go test ./... -count=1`, `go vet ./...`,
  `gofmt -l cmd internal` clean and `go build ./cmd/reelscarey`.
- New tests: a >50-episode month returns 50 with the full total on a plain
  request and everything plus adjacent-month days with `grid=1`; `/wanted`
  rejects the parameter; the month-view client fetch includes `grid=1` and an
  adjacent-month cell renders; the agenda view fetch does not.
- Because the change adds a public API parameter, the code commit runs the
  branch CI checks on primary before the release commit is pushed.

## Notes

- No schema or migration changes and no write-path changes; the read model's
  ordering and page mechanics are unchanged.
- The full `go test -race ./...` suite remains a manual pre-release check.

## Publication and live deployment

Docker publication run `47487589775` passed: the verify gate, the amd64 and
arm64 builds and the manifest job all succeeded. The verified
multi-architecture manifest digest for `0.54.96`, `latest` and the release
commit tag (`sha-337e390`) is
`sha256:1aac57bdf5a3af049be1e964ea55b808594191c7a71912995655fcec2cc6ea7d`.
Build provenance was attested. Branch CI run `47485711443` passed on the code
commit `70e5352` before the release commit was pushed, and that commit's
sha-tag image build run `47485711408` completed first so no two publish jobs
ran concurrently.

Live deployment completed on 2026-12-05 against `scareypit`. The Compose file
was backed up to `compose.yml.bak-0.54.96` and the configuration tree to
`config-backup-0.54.96` (database, secrets key and state); the image was
changed to the `0.54.96` tag, pulled and the container recreated. The running
image digest matches the published manifest above, startup logged version
`0.54.96` and the container reports healthy. The only warning is the
pre-existing IRC source that has TLS verification disabled by owner choice.


