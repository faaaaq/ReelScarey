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

Docker publication run `47269615914` passed the amd64 candidate build, release
startup/backup/storage-recovery checks, the arm64 build, manifest assembly and
the final-tag pulls. The verified multi-architecture manifest digest for
`0.54.82`, `latest` and the release commit tag
`sha-af2b6469789dd6fe2fbdff4fc9fbd7ff8db6bd79` is
`sha256:fb790a27964a26da32afb8010e59dfc0eeda9f143904100c4ad89fbcc40a8a97`.
Provenance signing created the attestation for that digest.

The live Compose service has not been upgraded. SSH to `scareypit`
(`192.168.1.47`) with the dedicated acceptance key timed out from this
environment, so the upgrade is recorded as pending rather than attempted. The
standing instruction to move `/home/faaaaq/configs/reelscarey/compose.yml` to
the versioned `0.54.82` tag after a backup still applies and needs a terminal
where that key is accepted.
