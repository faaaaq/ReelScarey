# ReelScarey 0.54.56

- The jobs popup now links to a live per-job monitor instead of only naming the
  running operation. `MediaWorkBanner` and every row in Jobs & history open
  `/jobs/{id}`, which polls `GET /api/v1/organization/plans/{id}/live` once a
  second and shows the plan state, batch progress, queue position, the jobs
  blocking it and the resources it reserved. A Stop action is available there.
  When several jobs run at once the banner reads "View job (N running)" and
  links to the queue's active plan.
- Multiple unrelated jobs now run concurrently. `planClaims` derives the files,
  folder subtrees and titles a plan touches from its immutable reviewed
  snapshot, and `ensurePlanQueueAvailable` admits a plan whenever no queued or
  running plan's claims overlap. This replaces the former library-wide fence, so
  two deletions on different files queue together and both complete in a single
  `Tick`. Up to three non-overlapping plans run at once.
- "Directly interfere" is now defined concretely: the same file, a file inside a
  claimed folder, overlapping folders, or the same title. Paths are normalized
  (separators, `path.Clean`, case-folded for Windows). A plan that yields no
  reviewed resource claims the whole library and still fences everything.
- Unsafe journals and reviewed subtitle edits still stop all media work, because
  those need a human decision before more media work starts.
- `Service` locks split into `claimMu` (running-plan registry), `degradedMu` and
  `linkMu`, so `Tick` no longer holds a lock across filesystem work. `Apply` no
  longer needs the media gate or a global lock; admission and the state change
  share one short `claimMu` section.
- Fixed a lock-order inversion in `CancelQueued` (media gate before `claimMu`)
  and a real deadlock in `publishReplacementCopy`, which held `linkMu` while
  `publish` re-locked it. `publishWith` now takes the link function as a
  parameter.
- `ActivePlans()` returns every queued and running plan; `Active()` is its first
  element. `Live()` and `PlanLive` serve the monitor. `Error.PlanID` and
  `failDetail` carry the holding job's id to the client, and `title_queue`
  prefers a running plan.
- Busy messages name the holding job and its plan id, and separate the progress
  clause with a full stop, so a track cleanup reads "Removing media tracks — 12
  of 1 videos reviewed, 34 tracks removed, 2 skipped. Other jobs keep running…"
  instead of running into the next sentence.

Local validation passed `go build ./...`, `go vet`, `gofmt -l` (clean), the full
`go test ./internal/organization/... ./internal/httpapi/...` suite, and in
`web/`: `tsc --noEmit`, `prettier --check src`, all 536 frontend tests and the
production `vite build`.

## Publication and live deployment

Docker publication run `46340260110` passed the AMD64 and ARM64 candidate
builds, runtime acceptance, manifest assembly, final-tag pulls and provenance
signing. The verified multi-architecture manifest digest for `0.54.56`, `latest`
and the release commit tag is
`sha256:43d8841bf468589e0b6fdd9fbe39f118b60d49b7cd2a078278509f67122afd94`,
built from release commit `c9e38dbc27448e5ee54816dadc7e99ac91cef6e0`.

The `Application checks` run `46340260042` passed `test`, `browser-e2e` and
`windows-smoke`. The `acceptance` jobs were skipped, as they only run for the
race and live verification paths.

The live Compose service has not been upgraded to `0.54.56`. SSH to scareypit
with the dedicated acceptance key still returns `Permission denied
(publickey, password)` from this environment, so the upgrade is recorded as
pending rather than attempted. The standing owner instruction to move the live
Compose image to the new release tag still applies and needs a terminal where
that key is accepted.
