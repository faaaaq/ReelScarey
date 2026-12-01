# Release 0.54.77

## Changes

- Fixed the "Age" column for IPTorrents results. The tracker renders the
  date as a relative age ("1.9 months ago") inside the title cell, so
  `feedTime` now parses relative ages (`N seconds/minutes/hours/days/weeks/
  months/years ago`, plus "today"/"yesterday"/"just now") and converts them
  to an approximate RFC3339 timestamp. The diagnostic log line added in 0.54.76
  was removed.

## Validation

- `go test ./...` — all packages pass.
- `go vet ./...` and `go build ./cmd/reelscarey` pass.
- `gofmt -l internal/transfer` clean.

Routine search-result display fix; no migration, auth, downloader behavior or
public API contract changes.
