# Release 0.54.82

## Changes

- The per-show **English dub only** gate now treats an explicit
  `Dual Audio`/`Dual-Audio`/`[Dual]` release label as proof of English audio,
  matching the documented default rule. The 0.54.56 strict gate previously
  required a separate `Eng`/`English` token, so common NYAA dual-audio names
  matched the saved rule but were rejected at selection time.
- A dual-audio label still proves nothing when the same title names another
  language: `Dual Audio - Japanese`, `Dual Audio JPN`, `Dual Audio Hindi` and a
  subtitle-only `[English Subs]` title remain rejected. `RAW`, bare `Dubbed`
  and Japanese-only releases remain rejected.
- The structural proof is unchanged for explicit `Eng`/`English`/`FuniDub`
  tokens, and a strict show's completed file is still checked for an English
  audio track before import.
- The Anime **English dub only** test box now reports both layers the API
  already returned: "Matches and proves English audio", "Matches the rule but
  does not prove English audio", or "Does not match". Previously it displayed
  only the rule result, which masked a rejected dual-audio release.
- `docs/ANIME_SEARCH.md` now documents the two-step qualification rule.

## Validation

- Frontend: `npm ci`, `npm run format:check`, `npm run check`, `npm test`
  (90 test files passed) and `npm run build`.
- Backend, after the frontend build: `go test ./...`, `go vet ./...` and
  `go build ./cmd/reelscarey`.
- `gofmt -l` clean on the changed Go files.

## Notes

- New coverage: dual-audio qualification in the quality rule, the queue-time
  choke accepting a plain `Dual Audio` release, and the honest test-panel
  response text.
- The change is selection evidence only; it does not alter downloader,
  import, organization or credential behavior. Imported files still need the
  existing review where applicable, and no existing file is replaced.

## Publication and live deployment

- Publication run and verified manifest digest: recorded after the Docker
  Workflow completes.
- Live Compose upgrade: pending unless the dedicated acceptance key is reachable
  from the publishing terminal.
