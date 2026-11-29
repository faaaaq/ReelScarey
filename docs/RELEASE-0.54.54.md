# ReelScarey 0.54.54

- Keep running and queued organization work ahead of failed and completed
  history so newer failures cannot hide an active job. The cross-page progress
  banner and deletion dialog link directly to the saved job and its live
  progress and stop controls.
- Allow non-overlapping permanent deletions to be reviewed and queued during
  track cleanup. A queued deletion runs after the current video and before the
  next cleanup file instead of waiting for the entire batch. Filesystem writes
  remain serialized; overlapping selections, other organization operations and
  unsafe recovery journals retain their existing fences.
- Schema migration 118 removes the obsolete single queued/running-row index.
  The worker preserves FIFO queued work, resumes interrupted non-cleanup work
  first, and skips degraded terminal-write failures without starving
  independent jobs. Execution revalidates the complete deletion review before
  changing catalog rows or files.

## Validation

Clean release-content validation passed `npm ci`, frontend format and TypeScript
checks, all 87 frontend test files / 533 tests and the production build. The
full Go test suite, Go vet, application build and `git diff --check` also passed
against the isolated release tree with the built frontend embedded. Regression
coverage proves active jobs remain visible above newer failures, unrelated
deletions run between cleanup files after a worker reopen, and overlapping
selections stay blocked. A local Go race run could not start because this
Windows environment has CGO disabled; the required branch race checks run in
CI.

## Publication and live deployment

Pending mandatory release-branch checks, Docker publication and live upgrade.
