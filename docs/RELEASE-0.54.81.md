# Release 0.54.81

Owner-defined release exclusions, scoped to each organization library.

## Changes

- Schema 123 adds `library_release_exclusions`: one row per word or phrase and
  library, with a normalized column so uniqueness and matching ignore case,
  punctuation and spacing.
- Releases → **Release blacklist** gains a **Library release rules** section.
  Choose a library, add a word or phrase, and any release whose title contains it
  as whole words becomes ineligible for that library's automatic grabs. Rules
  can be removed after a confirmation.
- Enforcement lives in the shared quality decision, so scheduled searches, the
  release feed check, deferred re-evaluation after an air date, and announces all
  apply the same rules. A rejection is recorded as
  `Excluded for this library: <phrase>`, making a wrong rule visible instead of
  a silent drop.
- The automation target query now projects each title's effective library
  (explicit assignment, else the anime/movie/TV default) and snapshots that
  library's rules per pass, so a recorded decision keeps the policy it was made
  under. A rule edit invalidates a pending Anime mapped plan exactly like any
  other policy change.
- Matching accepts whole words and a glued form, so `10-bit` rejects `10bit` and
  `H.264` rejects `H264`. Rules must name a saved library, contain 1–80
  characters, normalize to at least one letter or digit, and be unique within
  their library; a library holds at most 200 rules.
- Rules stay independent of quality profiles and of the per-release failure
  blacklist: profile terms and revisions are untouched, removing a rule never
  re-grabs a queued release, and manual release picks remain the owner's explicit
  choice.
- API: `GET/POST /api/v1/releases/exclusions` and
  `DELETE /api/v1/releases/exclusions/{id}`, administrator-only with the
  existing CSRF and same-origin checks. Errors use `400 invalid_library` and
  `400 invalid_exclusion`.
- Docs: API endpoints and semantics, automation decision flow, library management
  controls and the roadmap entry.

## Validation

- Frontend: `npm run format:check`, `npm run check`, `npm test` (547 passed),
  `npm run build`.
- Backend: `go test ./...`, `go vet ./...`, `go build ./cmd/reelscarey`,
  `gofmt -l` clean.
- Branch checks passed in GitHub Actions run `46828856031` on the content commit
  before the release bump.

## Notes

- New coverage: phrase matching with word boundaries and glued forms, the
  rejection reason reaching the decision, store normalization/uniqueness/limits,
  a scheduled run proving a Movies rule blocks while TV still grabs, snapshotted
  rules on a scanned target, and the full API contract including 401/403/400
  responses.
- The populated-upgrade fixture drops schema 123's table with the other post-109
  objects so the upgrade path is exercised from the pre-123 schema.
