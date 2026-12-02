# Release 0.54.80

Automatic track cleanup after download imports, plus a combined subtitle and
audio cleanup scope.

## Changes

- Schema 122 adds `subtitle_preferences.auto_cleanup`: `off` (default),
  `subtitles`, `audio` or `both`. The choice is exposed at Subtitles →
  Languages & tracks → **Automatic track cleanup after an import** and saved
  through the existing revision-checked `PUT /api/v1/subtitles/preferences`
  route. An older client that omits the field keeps the saved value.
- When automatic cleanup is on, each registered download import queues the same
  reviewed `track_cleanup` plan the owner would create by hand, scoped to that
  exact file, after the bytes and catalog rows are committed. It uses the
  item language profile, then the library default, then the global policy, and
  hides unwanted Matroska tracks in place. Queueing is best effort: a busy
  library or an unsafe recovery journal logs a warning and never fails a
  completed import.
- No plan is queued when the effective subtitle language list is empty, because
  an empty policy would otherwise mean removing every subtitle. Manually
  registered existing files and YouTube imports keep their explicit review, so
  a scan never rewrites media on its own.
- Track cleanup gains `mode:"other_tracks"`, which applies the subtitle rule and
  the audio rule to one video. A title with no known original language keeps the
  subtitle rule and leaves audio alone instead of skipping the whole file.
  Reviewed targets now record `audio_languages` separately, with the previous
  single language list as the fallback, so saved plans keep their retry,
  reconciliation and policy comparisons across the upgrade.
- The per-title **Open track cleanup** dialog groups its scopes as
  **Subtitles and audio**, **Subtitles** and **Audio**, and defaults to the
  combined scope. That makes subtitle cleanup visible on a detail page instead
  of reading as an audio-only control.
- Docs: API modes and the automatic preference, subtitle operations, library
  management controls and the roadmap entry.

## Validation

- Frontend: `npm run format:check`, `npm run check`, `npm test` (544 passed),
  `npm run build`.
- Backend: `go test ./...`, `go vet ./...`, `go build ./cmd/reelscarey`,
  `gofmt -l` clean.
- Branch checks passed in GitHub Actions run `46802131528` (build 9m24s plus
  file-size) on the content commit before the release bump.

## Notes

- New coverage: combined-mode stream rules, automatic scope narrowing, one plan
  per import, an import-level queueing test, a detail-dialog option test and a
  preferences-save test. Migration-version expectations in the database and
  maintenance tests now read 122.
- The restore safety pass keeps saving the restored automatic-cleanup choice
  rather than rewriting it, because `OpenCurrent` does not migrate older
  databases and the column may not exist yet.
