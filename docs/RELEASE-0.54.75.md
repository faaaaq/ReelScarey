# Release 0.54.75

## Changes

- Fixed the "Age" column still showing an em dash for IPTorrents results. The
  tracker renders the date as a relative "7 hours ago" with an absolute
  timestamp in the element's `title` attribute
  ("Tuesday, December 1, 2026 at 1:03am"). `feedTime` now parses that
  layout, and the direct tracker parser already reads `title`/`datetime`
  attributes from table cells and their descendants
  (`internal/transfer/feedtime.go`, `internal/transfer/direct.go`).

## Validation

- `go test ./...` — all packages pass, including the new IPTorrents tooltip
  case.
- `go vet ./...` and `go build ./cmd/reelscarey` pass.
- `gofmt -l internal/transfer` clean.

Routine search-result display fix; no migration, auth, downloader behavior or
public API contract changes.
