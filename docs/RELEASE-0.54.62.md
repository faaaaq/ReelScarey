# ReelScarey 0.54.62

- Merged artists now have their files moved even when both rows carry the
  identical name. The sweep compared each file's artist folder against the
  merged-away names, so two rows both called `(hed) p.e.` produced an empty set
  and nothing moved; on the live catalog one file stayed under
  `music/(hed) Planet Earth/Insomnia/`. The folder is now compared against the
  surviving artist's own canonical folder, which is what the standard
  `root/artist/album/file` layout requires.
- A destination that resolves to the same file is no longer reported as a
  collision. Case- and dot-insensitive filesystems treat `(hed) p.e.` and
  `(hed) p.e` as one folder, so the move is a no-op and only the registered
  path is corrected.
- Tests: identical-name rows move their files into the canonical folder, and a
  survivor file registered under a trailing-dot folder is corrected in place.

Local validation passed `gofmt -l` (clean), `go vet` and the full `go test ./...`
suite.
