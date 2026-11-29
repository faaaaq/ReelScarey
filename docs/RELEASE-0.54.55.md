# ReelScarey 0.54.55

- Fold common title spellings in the music matcher: "&" matches "and", "Pt."
  matches "Part" and "Vol." matches "Volume", so tagged files stop landing in
  the unresolved list over punctuation alone.
- Match album titles that differ only by a trailing edition note such as
  "(Deluxe)", "[Remastered]" or " - Expanded Edition". Duplicate titles are now
  ranked by saved track count instead of failing closed; an exact tie still
  stays unresolved rather than guessing.
- Look up artists with a folded comparison when the name carries an accent,
  "&" or "and". SQLite `lower()` is ASCII-only, so the previous pre-filter
  missed those rows entirely.
- Persist the ambiguity flag on `music_scan_files` (migration 120) and reload it
  when a workflow resumes, so a restart no longer lets the weaker local
  fallback resolve a file the provider evidence could not distinguish.
- Stop storing transient match errors as unresolved rows. A non-domain error
  now aborts the match run and is reported, instead of being written into the
  review list as if the file were unmatched.
- Write match results in one transaction after matching finishes, instead of
  one `UPDATE` per file interleaved with catalog reads.
- Raise the bounded scan walk from 20,000 to 100,000 audio files.
- Prune per-file rows for scans older than the ten most recent finished scans
  when a new scan starts.
- Add owner-maintained artist aliases (migration 120, `music_artist_aliases`)
  with `GET/POST /api/v1/library/music/aliases` and
  `DELETE /api/v1/library/music/aliases/{id}`, managed from Music -> Settings.
- Music UI: an estimated time remaining on the import progress bar, a live
  library filter that no longer needs the Apply button, an album search picker
  on Organize in place of typing a numeric album ID, a "Register all matched"
  action on the import review, and a shared music sub-navigation bar.
- Music review: the scanned-file filter is now a tab strip with per-state
  counts instead of a dropdown, so the current review state is visible without
  opening a control.
- Music review: an unresolved row can list its three closest catalog albums
  inline and open the correction picker already filled with the chosen title,
  instead of opening a modal and retyping the album name.
- Music review: a file left unresolved because more than one catalog identity
  fit is labelled "ambiguous" on its row, using the persisted flag rather than
  an in-memory hint.
- Split the album and artist resolution out of `internal/music/scan.go` into
  `scan_albums.go`, and the artist-alias handlers out of
  `internal/httpapi/music.go` into `music_aliases.go`. No behaviour change.
- Split the shared music tiles and the track table out of
  `web/src/pages/Music.tsx` into `web/src/musicTiles.tsx`, re-exported from the
  page so existing imports keep working. No behaviour change.

Local validation passed the frontend format and TypeScript checks, all 535
frontend tests and the production build, the full Go test suite, Go vet and the
application build. `git diff --check` also passed.
