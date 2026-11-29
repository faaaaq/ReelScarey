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

Required release-branch checks passed in GitHub Actions run `46264543522`.
The first attempt reached the 45-minute job timeout during post-action Go cache
cleanup after every application check, including the race suite, had passed;
the failed-job rerun completed green as attempt 2. Docker publication run
`46272087851` passed AMD64 and ARM64 candidate builds, runtime acceptance,
manifest assembly, final-tag pulls and provenance signing.

The verified multi-architecture manifest digest for `0.54.54`, `latest` and the
release commit tag is
`sha256:e49e36f9facc22449d2be5589206473e86720c9b7a4764711c365dbba274d618`,
built from release commit `12011bc2183144242046ea742549c19dbb84abff`.

The live Compose service was upgraded to the versioned tag and reports
`0.54.54`, schema `118`, Docker `healthy` and SQLite `integrity_check = ok`.
Its stopped-container configuration backup is
`/home/faaaaq/configs/reelscarey/config-backup-20261129084459`, with Compose
backup `/home/faaaaq/configs/reelscarey/compose.yml.bak-20261129084459`; the
backup passed SQLite integrity verification before the container was recreated.
The pre-existing organization reservation completed after the upgrade, leaving
no queued or running plans.
