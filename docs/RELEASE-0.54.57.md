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
