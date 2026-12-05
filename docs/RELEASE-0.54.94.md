# Release 0.54.94

## Changes

### Reliability and data safety

- Automatic embedded-title updates no longer retry a failing file forever.
  Every failure is journaled with its actual cause (`title update attempt N
  failed: …`), the row keeps its five-minute retry delay up to three attempts
  (migration 124 adds the `attempts` counter, append-only `ALTER TABLE`), and
  the third failure drops the queue row with a give-up event that states no
  media was changed and what the owner can do next. A row already at the cap is
  dropped immediately on its next claim. The immediate-drop paths for
  `invalid_selection` and `source_changed` are unchanged.
- Motivated by a real case: a registered episode whose video was deleted
  outside the app retried silently every five minutes with no journal entry
  and no bound.

## Validation

- Backend: `go test ./... -count=1` (all packages), `go vet ./...`,
  `gofmt -l cmd internal` clean and `go build ./cmd/reelscarey`.
- New test `TestTitleQueueGivesUpAfterThreeJournalledAttempts` reproduces the
  reported case (registered video deleted from disk, plain non-typed failure),
  asserts attempts 1 and 2 stay queued with journaled causes, the third
  failure drops the row with a give-up event, and a fourth call is a no-op.
- Schema-version ledger tests updated for migration 124, including the
  populated-upgrade downgrade fixture.
- No web changes; the frontend gates were re-run against the release content
  unchanged.

## Notes

- Migration is append-only; back up SQLite before upgrading as usual.
- This release changes an organization write path, so branch checks run on the
  code commit before the release commit is pushed.
- The full `go test -race ./...` suite remains a manual pre-release check.

## Publication and live deployment

Recorded after publication.
