# Release 0.54.91

## Changes

### Web and UX

- The cross-page media-work indicator collapses to a single-line pill by
  default: spinner, short status label, the job link and an expand control.
  Progress details, the plan stop button and the title-queue pause/stop
  controls appear only when the pill is expanded. The owner's choice is
  remembered for the browser session, and an action error always expands the
  pill so the message is visible.
- The indicator's link now leads to live state in every case. When a title
  update is being rewritten, the link opens that job's live monitor directly.
  When work is only waiting in the automatic title queue, the link opens the
  organization Jobs & history view, which now carries an "Automatic title
  updates" card with the live pending count, the worker's status message,
  pause/resume and stop-batch controls and a live-monitor link for the claimed
  file. The card appears only while work is pending or the queue is paused and
  disappears when the queue drains. Previously the link landed on a list of
  saved plans only, with no representation of the waiting queue.

## Validation

- Frontend: `npm run format:check`, `npm run check`, `npm test` (98 files,
  661 tests) and `npm run build` on the changed UI.
- Backend, after the frontend build: `go test ./... -count=1`, `go vet ./...`
  and `go build ./cmd/reelscarey`.
- Self-review of the diff: the collapsed state correctly overrides the base
  banner CSS, the new Organization hooks run unconditionally, the queue poll
  stops when the jobs section is not visible, and the queue-only link targets
  were covered by new component tests.

## Notes

- No schema or migration changes.
- UI-only change: no authentication, downloader/importer/organization write
  path or public API contract changes, so this routine fix publishes after the
  local gates above.
- The full `go test -race ./...` suite remains a manual pre-release check.

## Publication and live deployment

Recorded after publication.
