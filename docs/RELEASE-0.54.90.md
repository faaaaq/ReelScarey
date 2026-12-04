# Release 0.54.90

## Changes

### Reliability and data safety

- Music edit jobs run detached from the HTTP request, are serialized separately
  from the shared media lock, hold that lock only for the claim and each file's
  publish window, renew leases with bounded timeouts, and fail a job on panic
  only through a lease-fenced write.
- Music scans compare one path at a time in SQL instead of preloading every
  file's metadata and every registered path.
- Music submissions record the attempt at reservation time, so an uncertain
  submission is never resubmitted automatically. An explicit owner retry clears
  the fence, and a client that already shows the item is adopted without a
  second submission. Uncertain manual NZB claims are retained.
- In-place Matroska title edits are crash-recoverable: the header backup is
  checksummed, the post-edit state is journaled, and recovery restores only when
  identity, size, mtime and the backup digest match. Otherwise it journals an
  unsafe state and keeps the library fence. The startup sweep and the safety
  reconcile hold the media read gate.
- Organisation moves and deletions hash outside the write transaction and
  re-check identity and size inside it. Sidecar deletion requires an explicit
  journal owner or an exact label-stripped stem match. Library moves complete
  only after destination identity, directory and registered-file checks, and
  replacement recovery takes the media gate before the claim mutex.
- A lost securestore key now fails closed when only notification or TOTP
  secrets exist, and backup validation checks the TOTP secret.
- Job runners in subtitle, YouTube, music and automation contain panics with a
  lease-fenced failure instead of crashing the process.

### Performance

- Wanted and Calendar evaluate the planning CTE once, fetch the page in one
  join and read under a deferred transaction, so a slow read no longer holds
  the app-wide write lock.
- The release feed derives present and future indexes from one target
  evaluation, proven equivalent to the previous queries including the
  20,000-row caps and the anime-disabled asymmetry.
- Static assets are gzip-compressed.

### Web and UX

- Every app route resolves on direct load, including the music player, the
  YouTube pages, Accounts and `/jobs/<plan id>` for alphanumeric plan IDs.
- Mutations invalidate the read cache, browser uploads included, and an
  in-flight read that resolves after a mutation refetches instead of showing
  stale data.
- The session-expiry overlay is a real modal; a page error boundary keeps
  navigation usable and reloads on unrecoverable chunk failures; the music
  player is lazy-loaded.
- Mobile toolbars keep visible short labels and 44 px targets, all numbered
  pagers share one component, byte and timestamp formatting are unified, and
  built-in download-client copy is status-driven on both Status and Download
  Clients.

### Process

- CI runs the frontend format, type, test and build gates, a bounded sharded
  race suite, vet, build and tests.
- Docker publication runs a verify job for every trigger and both publish jobs
  depend on it; tag builds run the Go tests.
- Actions are pinned to verified SHAs and base images to verified digests.

## Validation

- Frontend: `npm run format:check`, `npm run check`, `npm test` (98 files,
  657 tests) and `npm run build`.
- Backend, after the frontend build: `go test ./... -count=1` (39 packages),
  `go vet ./...`, `gofmt -l` and `go build ./cmd/reelscarey`.
- `staticcheck -tests=false ./...` clean.
- CI run `47420334467` passed on the validated tree, including every race shard;
  run `47426255647` passed with the container build fix.
- A disposable instance served every app route, rejected traversal and returned
  gzip-compressed assets.

## Notes

- No schema or migration changes.
- This release changes downloader/importer/organization write paths and public
  HTTP routes, so the branch checks above ran before publication.
- The full `go test -race ./...` suite remains a manual pre-release check; the
  required race gate covers the fast packages in full and the changed
  concurrency tests in the heavy ones.
- The Subtitles and YouTube "work in progress" notices are unchanged.
- The first 0.54.89 image build failed before any tag was pushed: the builder
  stage did not copy `web/src/App.tsx`, which the HTTP route test reads. 0.54.90
  ships that file into the builder stage; 0.54.89 was never published.

## Publication and live deployment

Docker publication run `47428779261` passed: the verify gate, the amd64 and
arm64 builds and the manifest job all succeeded. The verified multi-architecture
manifest digest for `0.54.90`, `latest` and the release commit tag is
`sha256:95eeab7d1c04c4bccd974ffd14674824e2f7e6cb596a0c82687132c5b11f6eca`.
Build provenance was attested.

Live deployment completed on 2026-12-04 against `scareypit`, which now answers
at 192.168.10.46. The Compose file was backed up to `compose.yml.bak-0.54.90`
and the configuration tree to `config-backup-0.54.90`; the image was changed to
the `0.54.90` tag, pulled and the container recreated. The running image digest
matches the published manifest above. The container is healthy, startup logged
version `0.54.90`, and the only warning is the pre-existing IRC source that has
TLS verification disabled by owner choice.
