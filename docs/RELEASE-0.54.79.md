# Release 0.54.79

Code-quality and performance release. No behavior changes to media handling.

## Changes

- Split oversized Go files into cohesive sub-files:
  - `internal/httpapi/music.go` → per-feature handler files
  - `internal/httpapi/subsonic.go` → `subsonic_types.go`
  - `internal/music/acquisition.go` → `acquisition_types.go`
  - `internal/youtube/series_sources.go` → `series_sources_types.go`
- Added a `musicAvailable` helper to deduplicate music-service nil checks.
- Fixed staticcheck correctness findings (dead assignments, a shadowed error in
  YouTube subscription updates, and an ignored cleanup commit) and added
  `staticcheck.conf`.
- Frontend: vendor chunk splitting (react/radix/icons/router) and `vmThreads`
  vitest pool (test suite ~38s → ~26s, main app chunk ~340 KB → ~70 KB).
- CI: added `-race` tests for concurrency-heavy packages, a `staticcheck`
  gate, and a file-size check.

## Validation

- Frontend: `npm run format:check`, `npm run check`, `npm test` (542 passed),
  `npm run build`.
- Backend: `go test ./...`, `go vet ./...`, `go build ./cmd/reelscarey`,
  `staticcheck -tests=false ./...` (clean).

## Notes

- Live-race suite runs on Linux CI (no local cgo on the Windows dev host).
