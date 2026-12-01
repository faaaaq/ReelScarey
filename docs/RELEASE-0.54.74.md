# Release 0.54.74

## Changes

- Fixed the "Age" column on release search results showing an em dash for
  every row. The backend now parses the tracker table date layouts used by
  direct indexers (day-first and month-first absolute dates, Unix timestamps
  from `title`/`datetime` attributes) in addition to the feed formats already
  supported, and stores `published_at` so the frontend can render the age
  (`internal/transfer/feedtime.go`, `internal/transfer/direct.go`). Relative
  date text still stays unknown rather than being guessed.

## Validation

- `go test ./...` — all packages pass, including new `feedTime` layout cases.
- `go vet ./...` and `go build ./cmd/reelscarey` pass.
- `gofmt -l internal/transfer` clean; frontend untouched this release.

This is a routine search-result display fix; no migration, auth, downloader
behavior or public API contract changes.
