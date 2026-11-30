# ReelScarey 0.54.57

- Fixed a library-wide acquisition deadlock. A failed organization plan holds
  the broad `organization_busy` fence while its journal is unsafe, and
  `recordSafePhases` only recorded `failed_safe` for a replacement whose
  reviewed source still matched. A metadata-only replacement that stopped in
  `planned` after its source changed therefore stayed unsafe forever, so every
  release search, download reservation and import answered "This title is
  reserved by library work" and `Tick` refused to run any organization work.
  The plan that caused it was created by the same import it was blocking.
- A replacement outside a cleanup batch writes nothing before it saves
  `prepared`, so a failure in `planned` is now recorded `failed_safe`
  unconditionally. A cleanup batch reuses `planned` between videos after it has
  written, so it keeps the source check and stays fenced for recovery.
- New `reconcileFailedPlanSafety` startup sweep re-derives the phase for failed
  plans that still hold the fence, so rows recorded before this rule repair on
  restart instead of needing a manual database edit. It only changes plans whose
  files verify safe; anything else keeps its fence and its review. A skipped
  sweep is journaled as an Activity event rather than dropped.
- `ensureAcquisitionAvailable` now separates the two fences: the title-scoped
  cleanup reservation keeps its message, and an unsafe journal answers that all
  media work is held until it is resolved, instead of claiming other titles can
  still be searched and downloaded.
- Tests: a changed-source planned replacement releases the fence after the
  sweep, and a cleanup `planned` failure keeps it.

Local validation passed `go build ./...`, `go vet ./...`, `gofmt -l` (clean) and
the full `go test ./...` suite. No frontend files changed.

## Publication and live deployment

Docker publication run `46349859858` passed the AMD64 and ARM64 candidate
builds, runtime acceptance, manifest assembly, final-tag pulls and provenance
signing. The verified multi-architecture manifest digest for `0.54.57`, `latest`
and the release commit tag is
`sha256:dfd491bfdef34583d58d60197f3af48f5de799f0610c0e8e75a3dbd7a14c84cb`,
built from release commit `b7171801fae7621101c6143c8b6e378552f524a8`.

The `Application checks` run `46349859799` passed `browser-e2e` and
`windows-smoke`. Its first `test` attempt failed on six frontend music/browsing
tests that hit their 5s/15s/30s bounds on a loaded runner; the same five files
pass 48/48 in 12.6s locally, and the change touches no frontend files. The job
was re-run in place and the run finished green on all three jobs.

The live Compose service was upgraded to `0.54.57` from the published digest.
The previous container is retained as `reelscarey-prev` for rollback. The
startup safety sweep found no unsafe journal to repair, and both downloads that
the fence had been blocking completed: DIG S01 imported 10 episodes and The
Body S01 began importing.
