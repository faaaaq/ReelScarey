# Release 0.54.78

## Changes

- Fixed the "Age" column for IPTorrents results. Tracker pages render the
  publication age as relative text ("1.9 months ago") inside the title cell,
  so `feedTime` now parses relative ages
  (`N seconds/minutes/hours/days/weeks/months/years ago`, plus
  "today"/"yesterday"/"just now") into an approximate RFC3339 timestamp.
- Updated the xspeeds test fixture to use a non-date relative token so the
  absolute-date assertion stays meaningful.

## Validation

- `go test ./internal/transfer/` — all tests pass.
- `go vet ./...` and `go build ./cmd/reelscarey` pass.
- `gofmt -l internal/transfer` clean.

Routine search-result display fix; no migration, auth, downloader behavior or
public API contract changes.
