# ReelScarey 0.54.61

- Album merging no longer skips a release whose duplicate is a stub. The guard
  compared track positions only, so a one-track `Insomnia` on the duplicate
  artist blocked the `(hed) p.e.` merge even though its single track was the
  same `Madhouse` the full album already held. On the live catalog that was the
  last remaining duplicate pair after 0.54.60 merged the other three.
- Tracks are now merged one at a time. A track that lands on a position the
  survivor already holds is the same track when the folded titles agree, so its
  files follow it to the survivor's row and the duplicate row is dropped; a
  different title still skips the group for manual review with both titles in
  the reason.
- Tests: a stub album merges and its duplicate track is dropped with both files
  on the survivor; a genuinely different title at the same position still skips.

Local validation passed `gofmt -l` (clean), `go vet` and the full `go test ./...`
suite.
