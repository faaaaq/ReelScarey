# ReelScarey 0.54.58

- The music artist grid no longer reserves a blank cell for each letter group.
  A group heading was an ordinary grid item, so it consumed one 162px poster
  cell and left a gap beside the first tile that already carried the same
  letter as a flag. The heading now spans the full row and stays the scroll
  target for the jump rail.
- The A-Z# jump rail now leads with `#`. The server orders names with SQLite
  `COLLATE NOCASE`, which sorts symbols and digits before letters, so the rail
  trailed the group it was pointing at. The rail and the list now agree.
- Duplicate artists are merged by name, not only inside the reviewed alias
  groups. Rows are grouped by the same folded name the scanner uses to resolve
  a tagged name, so `(hed) p.e.` and `(hed)p.e.`, `Wings` and `Wings `, or any
  two rows with the same name collapse into one artist. A group is still
  skipped, with its reason, when it holds more than one genuine MusicBrainz
  identity, competing owner renames, or an active scan, tag edit or source
  upgrade.
- Albums that the merging rows hold under the same title or MusicBrainz
  identity are merged too, instead of blocking the artist merge. Tracks, files,
  scan files, upgrade items, release candidates, import jobs, downloads and
  acquisition targets are re-pointed to the surviving album, and its metadata
  is filled from the merged rows. A shared track position means the two
  releases disagree about their own contents, so that group is skipped for
  manual review rather than dropping a track.
- Registered files that still sit under a merged-away artist's folder are moved
  into the surviving artist's folder. Only the standard `root/artist/album/file`
  layout is touched, only when the artist segment is exactly the merged-away
  name, and only when the destination is free; anything else is reported in
  `reorganize_failures` and left in place. A failed path update puts the file
  back so the row and the disk never disagree.
- POST `/api/v1/library/music/artists/consolidate` runs the same sweep on
  demand and returns `{merged, skipped, reorganized, reorganize_failures}`, so
  an owner does not need a restart to clear duplicates.
- Tests cover identical-name merging, overlapping-album merging, the
  conflicting-track-position skip, the filesystem move, the rail order and the
  new route.

Local validation passed `go build ./...`, `go vet ./...`, `gofmt -l` (clean),
the full `go test ./...` suite, `prettier --check`, `tsc --noEmit`, the full
`vitest run` suite and `vite build`.
