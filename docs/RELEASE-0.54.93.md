# Release 0.54.93

## Changes

### Web and UX

- The "Automatic title updates" card sits directly under the "Jobs & history"
  heading, before any other content in the section.
- The card explains what a title update is and why the queue is not claiming
  right now, one reason at a time: the queue is paused, one file is being
  rewritten and the rest wait for their turn, the organization worker is busy
  with another job (from the real plans list), a failed attempt is waiting out
  its automatic retry delay, or the worker has not claimed the next file yet.
- Files waiting out a retry delay are marked `retrying` in the pending list.

### API

- The `title_queue.files` entries in `GET /api/v1/organization/title-queue` and
  `GET /api/v1/organization/active` add `next_attempt` (epoch seconds) and
  `retry` (true when the file failed an attempt and its next attempt is in the
  future). Additive and backward compatible; documented in `docs/API.md`.

## Validation

- Frontend: `npm run format:check`, `npm run check`, `npm test` (666 tests) and
  `npm run build` on the changed UI.
- Backend, after the frontend build: `go test ./... -count=1`, `go vet ./...`,
  `gofmt -l cmd internal` clean and `go build ./cmd/reelscarey`.
- The title-queue Go test now covers a claimable file and a retrying file in
  the bounded preview; the Organization tests cover the card's position, the
  retry line and marker, and the worker-busy line derived from the plans list.
- Because the change extends a public API response, the code commit ran the
  branch CI checks on primary before the release commit was pushed, and the
  incidental sha-tag image build was allowed to finish so no two publish jobs
  ran concurrently.

## Notes

- No schema or migration changes and no write-path changes; the only backend
  work is the same bounded read-only catalog join plus the row's retry
  timestamp.
- The full `go test -race ./...` suite remains a manual pre-release check.

## Publication and live deployment

Docker publication run `47463279289` passed: the verify gate, the amd64 and
arm64 builds and the manifest job all succeeded. The verified
multi-architecture manifest digest for `0.54.93`, `latest` and the release
commit tag (`sha-5067924`) is
`sha256:ef778351722043d53ede626e26484f727dc2dcfebc840c13e62e592444f8db4e`.
Build provenance was attested. Branch CI run `47460893344` passed on the code
commit `371d577` before the release commit was pushed, and the incidental
`sha-371d577` image build run `47460893238` completed first so no two publish
jobs ran concurrently.

Live deployment completed on 2026-12-05 against `scareypit`. The Compose file
was backed up to `compose.yml.bak-0.54.93` and the configuration tree to
`config-backup-0.54.93` (database, secrets key and state); the image was
changed to the `0.54.93` tag, pulled and the container recreated. The running
image digest matches the published manifest above, startup logged version
`0.54.93` and the container reports healthy. The only warning is the
pre-existing IRC source that has TLS verification disabled by owner choice.


