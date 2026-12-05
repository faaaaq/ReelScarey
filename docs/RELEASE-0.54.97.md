# Release 0.54.97

## Changes

### Web and UX

- Anime series pages now trail from `Anime` with the show's title in the
  breadcrumb instead of the URL-matched `TV Shows > TV show` fallback; standard
  shows show their own title too. The URL-derived fallback still applies until
  the show payload loads.
- "Search All Monitored" no longer stops watching after roughly 100 seconds
  and claiming "The run was interrupted; results may be incomplete" — the
  server-side search was still iterating every monitored target across its
  fenced batches the whole time. The watcher now reads the schedule's real
  bulk-request state alongside recent runs, keeps the progress counts live
  while the request is pending or a run is active, finishes with completed
  counts when the server finishes, and if its own watching bound is ever hit
  (~50 minutes) it says the search continues in the background with the counts
  so far. Unreadable status responses surface an error pointing at the
  Automation page instead of a fake completion.

## Validation

- Frontend: `npm run format:check`, `npm run check`, `npm test` (99 files,
  673 tests) and `npm run build` on the changed UI.
- Backend: no Go changes; `go build ./cmd/reelscarey` after the frontend build
  (the binary embeds `web/dist`).
- New tests: anime/standard breadcrumb trails; the polling watcher staying
  live past the old 40-poll cap while the schedule shows a pending request;
  queued-but-not-started staying running; the watching bound producing the
  background-continues message; completion reporting real counts without the
  removed "interrupted" wording.

## Notes

- Web-only change: no schema, no write path, no public API contract changes,
  so this routine fix publishes after the local gates above.
- The full `go test -race ./...` suite remains a manual pre-release check.

## Publication and live deployment

Docker publication run `47491005233` passed: the verify gate, the amd64 and
arm64 builds and the manifest job all succeeded. The verified
multi-architecture manifest digest for `0.54.97`, `latest` and the release
commit tag (`sha-f22a91c`) is
`sha256:a4ffc47f1956e88da89c0beb36deabb6dcdeb8785b0e00df57abcdeb2eaf82a3`.
Build provenance was attested.

Live deployment completed on 2026-12-05 against `scareypit`. The Compose file
was backed up to `compose.yml.bak-0.54.97` and the configuration tree to
`config-backup-0.54.97` (database, secrets key and state); the image was
changed to the `0.54.97` tag, pulled and the container recreated. The running
image digest matches the published manifest above, startup logged version
`0.54.97` and the container reports healthy. The only warning is the
pre-existing IRC source that has TLS verification disabled by owner choice.


