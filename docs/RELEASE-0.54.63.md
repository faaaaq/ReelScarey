# ReelScarey 0.54.63

- Manual matching no longer requires knowing the album. The correction search
  accepted only `album`, so a loose track whose album is unknown could not be
  looked up at all even though its artist and title were in the tags. The
  lookup now accepts `artist` and `title` and resolves the album through the
  recordings credited to that artist, returning the release groups those
  recordings appear on. `album` still works and is still the fallback when a
  file has no artist.
- The inline "Find candidates" button uses the artist and title when both are
  present, and only falls back to the album when the artist is missing. The
  empty-result message names what was actually searched.
- Tests: the route answers an artist and title search, rejects an artist
  without a title and an empty search, and the import page issues
  `?artist=2Pac&title=Thugs+Mansion` and renders the returned album.

Local validation passed `gofmt -l` (clean), `go vet`, the full `go test ./...`
suite, `tsc --noEmit`, `prettier --check` and the full `vitest run` suite.
