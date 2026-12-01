# ReelScarey 0.54.72

- Movie details no longer crash when TMDb watch-provider categories are missing or null. Backend now emits empty provider arrays, and the page treats null categories as "no providers."
- Torrent RSS release links ignore Nyaa's numeric `<comments>` counts instead of turning them into bogus `/0`, `/1` details pages.
- Carried the pending transfer fix forward onto the primary branch.

Validation (release build):
- Frontend: `npm run format:check`, `npm run check`, `npm test` (88 files, 542 tests), `npm run build`.
- Backend: `go test ./...`, `go vet ./...`, `go build ./cmd/reelscarey`.
