# Release 0.54.73

## Changes

- Removed the redundant "Recent" section from the left sidebar navigation
  (`web/src/App.tsx`), along with the now-unused `useRecents` wiring.
- Fixed the "Age" column on release search results: an unparseable or missing
  publication date now renders an em dash instead of a corrupted character
  (`web/src/pages/details/ReleaseResults.tsx`).

## Validation

- Frontend (Node, Windows host): `npm run format:check`, `npm run check`,
  `npm test` (88 files, 542 tests passed), `npm run build` — all passed.
- Backend (Go, Windows host): `go test ./...` (all packages pass),
  `go vet ./...`, `go build ./cmd/reelscarey` — all passed after the
  frontend build so the binary embeds the updated `web/dist`.

This is a routine UI fix; no migration, auth, downloader/importer or public
API contract changes.
