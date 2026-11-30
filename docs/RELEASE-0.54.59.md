# ReelScarey 0.54.59

- Duplicate artist merging no longer waits on an abandoned review scan. The
  guard blocked any group referenced by a scan in `scanning` **or** `review`,
  so a review scan left untouched for weeks stopped every merge indefinitely;
  on the live catalog it held all four duplicate pairs. A `review` scan only
  holds rows for the owner to accept, and the merge re-points
  `music_scan_files.artist_id` to the survivor in the same transaction, so it
  cannot be corrupted by the merge. Only a live `scanning` writer, which could
  re-create the merged-away artist mid-transaction, still blocks.
- Tests: a review scan no longer blocks the merge and its rows follow the
  survivor; a `scanning` scan still skips the group with a reason.

Local validation passed `gofmt -l` (clean) and the `internal/music` suite.
