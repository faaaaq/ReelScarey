# Release 0.54.92

## Changes

### Web and UX

- The automatic title-queue status names the work itself. The queue status
  carries the title and path of the file the worker is rewriting right now and
  a bounded preview (20 files, claim order) of the pending files with their
  catalog titles; `pending` stays the exact total, so the remainder is reported
  instead of listed.
- The organization jobs view leads with this state: the "Automatic title
  updates" card sits directly under the section intro, shows `Rewriting: <title>`
  plus the waiting files as `<title> (year) — <relative path>` with an
  `and N more older files` remainder line, and keeps its pause, stop-batch and
  live-monitor controls.
- The collapsed cross-page indicator names the work too: `Rewriting <title>`
  while a rewrite runs, `Title update for <title> waiting` for a single pending
  file, and the previous count summary otherwise.

### API

- `GET /api/v1/organization/title-queue` and the `title_queue` object in
  `GET /api/v1/organization/active` add optional `active_title`, `active_path`
  and `files` fields. Additive and backward compatible; documented in
  `docs/API.md`.

## Validation

- Frontend: `npm run format:check`, `npm run check`, `npm test` (664 tests) and
  `npm run build` on the changed UI.
- Backend, after the frontend build: `go test ./... -count=1`, `go vet ./...`,
  `gofmt -l cmd internal` clean and `go build ./cmd/reelscarey`.
- New Go test `TestTitleQueueNamesPendingAndActiveWork` covers claim order, the
  20-file preview cap with the exact pending total, NULL year omission and the
  active title/path read from a running automatic-title plan snapshot.
- Because the change extends a public API response, the code commit ran the
  branch CI checks on primary before the release commit was pushed.

## Notes

- No schema or migration changes and no write-path changes; the only backend
  work is a bounded read-only catalog join.
- The full `go test -race ./...` suite remains a manual pre-release check.

## Publication and live deployment

Docker publication run `47455087642` passed: the verify gate, the amd64 and
arm64 builds and the manifest job all succeeded. The verified
multi-architecture manifest digest for `0.54.92`, `latest` and the release
commit tag (`sha-f1e2ced`) is
`sha256:47005415796a398cde9bb161ef88318a736de80bf12a3210e092c85160e68ea3`.
Build provenance was attested. Branch CI run `47452470089` passed on the code
commit `0e84090` before the release commit was pushed, and the incidental
`sha-0e84090` image build run `47452470121` also completed before publication
so no two publish jobs ran concurrently.

Live deployment completed on 2026-12-05 against `scareypit`. The Compose file
was backed up to `compose.yml.bak-0.54.92` and the configuration tree to
`config-backup-0.54.92` (database, secrets key and state); the image was
changed to the `0.54.92` tag, pulled and the container recreated. The running
image digest matches the published manifest above, startup logged version
`0.54.92` and the container reports healthy. The only warning is the
pre-existing IRC source that has TLS verification disabled by owner choice.


