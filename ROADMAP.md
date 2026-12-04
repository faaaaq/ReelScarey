# ReelScarey roadmap

Status is evidence-based: checked items are implemented, not planned adapters.
Use [MILESTONES.md](MILESTONES.md) for the active completion scope. Older sections
record historical boundaries; optional extensions are not new implementation requests.

## Deployment direction

Docker is the sole supported deployment target. Future releases, installation
instructions and acceptance should focus on the container and its persistent
volumes; standalone Windows and native packages are not product deliverables.
Historical native and package results below remain as records of past work.

## Requested features

- [x] Central user accounts: one username/password with independent Requests,
  browser Music player and Subsonic grants; administrator-managed status and
  password reset, default-deny API authorization, standalone player-only UI,
  and additive migration preserving request/playback profile IDs without
  auto-merging same-named legacy identities. See
  [authentication](docs/AUTHENTICATION.md#central-accounts-and-system-access).

- [x] Header-only track disabling defaults to bounded verification, with explicit
  full-checksum mode and separately recorded observations. Organization separates
  file actions, jobs/history and naming; batch progress names the current file
  and stage and reports hidden tracks separately from removed tracks.


- [x] Durable media-work progress on every page: track cleanup and other
  organization plans report live progress that survives navigation and reloads,
  and initiating work answers immediately instead of blocking behind a running
  media operation.
- [x] Duplicate review actions: dismiss reviewed groups so they stop being
  flagged (restorable), and delete selected duplicate files through the reviewed
  deletion flow. Whole-season deletion joins the per-title, per-file and
  bulk-delete controls.
- [x] Fast embedded-title rewrites and owner control over every batch: Matroska
  title updates rewrite the header in place with `mkvpropedit` (seconds per
  file, no demux/remux) with a verified remux fallback, and the durable
  automatic-title queue can be paused, resumed or stopped outright without
  changing any media. Any running track cleanup or permanent deletion can be
  stopped from the persistent progress banner, and the busy message names the
  running operation, its progress and how to stop it.
- [x] Hide unwanted audio/subtitle languages without deleting anything: the
  track cleanup action `disable` clears the Matroska track enabled flag in place
  with `mkvpropedit` (seconds, no rewrite, every track and external subtitle
  kept), for Matroska files, verified against `mkvmerge` and live before/after
  probes so older catalog records without indexes or flags remain supported.
- [x] Automatic track cleanup after import: choose subtitles, audio, or both in
  Subtitles → Languages & tracks, and every completed download import queues the
  same reviewed cleanup plan for its exact file instead of waiting for a manual
  pass. One cleanup mode covers subtitles and audio together, and a title's
  detail page offers all three scopes in the same dialog.
- [x] Custom release exclusions per library: owner-written words and phrases on
  the Release blacklist page make any matching release ineligible for a
  library's automatic grabs, with the phrase recorded in the decision. Rules
  follow each title's effective library and stay separate from quality-profile
  terms and per-release blacklist failures.

- [x] Permanent library-file and external subtitle deletion after review, with
  an explicit keep-files option. Large movie reviews use bounded file checks;
  interrupted deletion resumes from its durable cleanup journal.

- [x] Follow through on existing collections: queue older registered video and
  matched music files for canonical metadata checks; correct music album/artist
  tags even when the track title already matches, and retain failed writes for
  retry. Separate subtitle deletion and audio cleanup controls remain accessible
  when provider settings are unavailable. See [control locations](docs/LIBRARY_MANAGEMENT.md).

- [x] Review and delete selected movie, TV, anime, or music entries. Detail pages
  support individual registered-file deletion. Supported video and matched
  music imports queue canonical embedded titles, and stopped download tracking
  appears in History.
- [x] Library and title-scoped embedded subtitle, external subtitle, and audio
  cleanup under Subtitles. The cleanup runs as a durable organization plan whose
  progress is shown on every page and survives navigation and reloads; applying
  never blocks on another running media operation. TheTVDB provides TV series
  and default episode order when selected as a fallback source. See [API](docs/API.md).


- [x] Integration surface: scoped API keys with one-time tokens and revocation,
  Sonarr v3/Radarr v3/Prowlarr v1-compatible read endpoints plus a small
  allowlisted command set, durable multi-provider notifications with an
  uncertainty-aware outbox, and encrypted Jellyfin/Plex activity and refresh
  connections. See [integrations](docs/INTEGRATIONS.md). The compatibility layer
  is an explicit subset and never fabricates history or files.

- [x] Quality and library additions: profile-local regex custom formats with
  required/excluded rules and visible scoring reasons, per-library quality
  profile defaults for new Movies/TV/Anime titles, TMDb region watch-provider
  suggestions, a read-only diagnostics page, read-only storage insights and an
  opt-in movie poster sidecar. See [API](docs/API.md).

- [x] Consistent TV/Anime episode ordering in Emby and Jellyfin: generated and
  newly registered episode NFOs keep sort titles blank, including manual
  imports and installations with NFO generation disabled. A confirmed,
  resumable settings batch cleans existing registered episode NFOs without
  changing videos or unrelated metadata. See [operations](docs/OPERATIONS.md).

- [x] Language profiles: named ordered subtitle tracks, up to three optional
  audio languages, Movies/TV/Anime library defaults and explicit per-title
  overrides. Profiles overlay the global subtitle preferences; audio choices are
  stored for display and do not yet change release selection. See
  [subtitles](docs/SUBTITLES.md).

- [x] Cardigann-compatible indexer definitions: bounded YAML search rows,
  common filters, cookie/user-agent sessions and torrent/magnet downloads with
  host confinement and redirect refusal. See [integrations](docs/INTEGRATIONS.md).

- [x] Built-in torrent queue limits: queueing on/off, maximum active
  downloads, uploads and total torrents, editable from the Torrents page and
  persisted across supervised restarts. Defaults match qBittorrent (3/3/5).

- [x] Release reliability pack: persistent release blacklist, visible soft
  ranking penalties, per-profile automatic grab delay, stalled-download activity
  detection and bounded SABnzbd/NZBGet completion parsing. Release blacklist
  entries survive restarts and can be removed by the owner. See
  [download clients](docs/DOWNLOAD_CLIENTS.md) and [API](docs/API.md).

- [x] Optional library analysis and metadata export: bounded background FFprobe
  analysis on registered media, opt-in Jellyfin-compatible `.nfo` sidecars that
  never replace existing files, a duplicate review page with owner dismissals
  and reviewed file deletion, and an authenticated Prometheus metrics snapshot.
  Two-factor administrator login uses RFC 6238 TOTP with encrypted secrets and
  one-time recovery codes.

- [x] Sonarr/Radarr-style configuration/library database backup manager: live
  snapshots, paused-by-default schedules, count/age retention, ZIP download/upload,
  verified review, pre-restore safety copy, controlled restart and interrupted
  switch rollback. Media files and host deployment settings remain separate.

- [x] Choose hardlink-when-possible or copy-only library imports during first-run
  setup, with a Settings control for existing installations. Hardlink imports
  require the download and media roots to share one writable mount; separate or
  read-only mounts use a verified copy. Publication remains hardlink-only and
  symbolic-link imports are not supported.

- [x] Queue automatic metadata details for every added title, existing-file
  registration and completed import, independent of the paused-by-default
  schedule. Library pages expose a full-library refresh that loads all eligible
  seasons while preserving canonical IDs, monitoring and files.

- [x] Add a Music catalog with MusicBrainz artist, album and track metadata, a
  Music tab, existing-file scanning, MusicBrainz and iTunes album discovery,
  reviewed match corrections, AcoustID/Chromaprint fingerprint matching, reviewed registration
  and organization, verified tag writing with
  rollback, audio release search and reviewed completed-folder import,
  automatic client queueing, a leased download worker, audio preferences,
  wanted albums, upgrade suggestions, per-album overrides, blocked-download
  file mapping and a search schedule. The core Lidarr-style music path is
  implemented. See [music catalog](docs/MUSIC.md).

- [x] Add a MediaMonkey-inspired full music player with library/artist/album
  browsing, detailed track metadata, in-place previews, an editable Now Playing
  queue, persistent revision-checked library playlists, complete-scope shuffle,
  repeat and responsive three-pane layout. Playback uses the existing
  authenticated audio engine and browser-local queue persistence. Playlists use
  canonical track IDs independently of Subsonic playlists. See
  [full music player workspace](docs/MUSIC.md#full-music-player-workspace).

- [x] Add in-place artist, album and track editing with artwork search and
  upload, per-track and batch metadata changes, filename edits and optional
  audio tag writes. See [editing the music library](docs/MUSIC.md#editing-the-music-library).

- [x] Update embedded movie and TV titles while organizing and renaming media,
  with verified copies and recovery that preserve streams and seeding sources.
  Reviewed MP4/M4V, Matroska, MOV, AVI and WebM updates preserve streams and rollback copies, and
  can follow selected-file and whole-folder moves automatically. Other video
  containers and rewrites that alter packet timing remain unsupported for embedded-title updates.

- [x] Move media physically between configured libraries, with a clear preview,
  collision handling, safe transfer and recovery, and updated catalog paths.
  Registered videos and subtitles can be moved through a reviewed title or file
  selection. Reviewed whole-folder moves include extras across filesystems.
- [ ] Provide non-admin accounts and a request system in which each user can
  configure their own IMDb, TMDb and Trakt import lists. Give administrators
  control over approval and importing, with clear request status for users.
  Request accounts, approval, public TMDb/Trakt synchronization, automatic IMDb
  synchronization via an MDBList account, and one-time IMDb CSV imports are
  implemented. Private TMDb/Trakt lists now use encrypted per-user access tokens.
  Public and private Trakt watchlists import as pending requests. Direct/private
  IMDb synchronization and owner-service acceptance remain open.
- [ ] Add built-in Discord webhook notifications. Let users supply their own
  webhook information and receive notifications when their requests are fulfilled.
  Per-user encrypted webhooks and durable fulfillment notifications are
  implemented; live owner-service acceptance remains open.
- [x] Make unmatched files easy to discover and review for matching or registration.
  Configured-root scans, including several roots per collection, show unresolved
  and blocked counts and open to matching review.
- [ ] Integrate Emby play activity so users can see what is actually being watched.
  On-demand snapshots and opt-in recording of observed playback sessions are
  implemented; live acceptance and complete server-side history remain open.
- [x] Make per-series release preferences easy to set beyond a quality profile,
  including codecs such as H.264/H.265 and release groups such as Obscure/Megusta.
  These rules apply to scheduled searches and require explicit release labels;
  manual searches are unrestricted.
- [x] Show related franchise titles on a title's detail page, inspired by Mydia's
  presentation, with clear links and library status. TMDb movie collections can
  be loaded from movie details; explicit mutual links connect saved movies and
  TV shows. Automatic cross-media discovery uses Wikidata's explicit franchise
  memberships and exact TMDb IDs, with provider limitations and local status shown.
- [x] Offer to create the destination folder when adding a title, before media
  is fetched, so files can be placed there manually.
- [ ] Add a Discord companion bot that accepts requests, searches and replies
  with interactive release-selection buttons. Notify the server administrator
  with the same interactive information when a request is made in ReelScarey.
  Implemented with linked accounts and signed interactions; live Discord
  acceptance remains open.
- [x] Add an accessible history/notification tray along the edge of the interface,
  with a compact timeline of events, timestamps and a way to see more, inspired
  by the supplied reference image. The tray and paginated timeline record key
  state changes and reconstruct available historical facts. Earlier intermediate
  transitions that were not stored cannot be reconstructed.

## 1 — Foundation

Current follow-through: manually acquired movie/TV upgrades and catalog-targeted
YouTube videos connect to reviewed, versioned replacement and rollback, preserving
canonical episode mappings, source provenance and selected VTT copies. Catalog
removal offers keep-files or retained-trash reviews. Schema 30 adds acquisition
reservations and private-list credentials; see docs/API.md and MILESTONES.md.

- [x] Go server, structured logging, graceful shutdown and validated environment
- [x] SQLite initialization, transactional checksummed migrations and persistence
- [x] Versioned REST API, health/readiness, settings and library reads
- [x] React/TypeScript/Vite/Tailwind/Radix UI with responsive navigation
- [x] Dashboard from live API data and editable persisted library settings
- [x] Multi-stage Dockerfile, Compose mounts and healthcheck configuration
- [x] Architecture, API, contributor and operational documentation
- [x] Automated tests and native launch/API/frontend verification
- [x] Docker build and runtime smoke test executed successfully

## 2 — Movie workflow
- [x] Authenticate administration: code-protected setup, login/logout, persistent
  sessions, CSRF/Host checks, password hashing, throttling and local recovery.
- [x] Implement encrypted, write-only TMDb credentials with real test/replace/
  disconnect operations; document key backup and fail-closed recovery.
- [x] Implement real TMDb movie search/details with timeouts, safe errors,
  rate-limit cooldown and contract tests.
- [x] Add a movie idempotently from canonical provider metadata; persist artwork
  references and monitoring state, show paginated library collections.
- [x] Test authentication, search/add API behavior, duplicate/restart cases,
  provider failures and frontend interaction with isolated fixtures.
- [x] Verify authenticated search/details/add against live TMDb with the owner's
  token entered directly in Settings: Mutiny (2026), TMDb 1288445.
- [x] Configure/test Torznab; normalize real API release responses.
- [x] Configure/test qBittorrent; deduplicate releases and reconcile lost responses.
- [x] Verify the owner's saved qBittorrent connection in Settings after a restart.
- [x] Introduce persistent jobs, leases and restart-safe download reconciliation.
- [x] Detect completion, map paths, probe files and plan safe imports.
- [x] Preserve seeding sources; prefer Linux hardlinks and safely stage copies.
- [x] Journal imports, update library availability and display actionable failures.
- [ ] Complete owner-service acceptance after a Torznab service and shared download
  mount are connected. Disposable real-client CI validation is recorded separately.
  Owner explicitly deferred Torznab setup on 2026-10-22 and authorized continuing
  the project; this acceptance item remains deferred rather than blocking TV work.

Acceptance: a real movie moves from TMDb search through a real indexer and
download client to a verified library file. Restart during download/import must
recover; collision and cross-filesystem tests must pass. Disposable services and
temporary libraries only. Never use unauthorized content as test material.

## 3 — Television
- [x] Real TMDb TV search/details using the existing encrypted provider connection.
- [x] Canonical, idempotent show adds; paginated TV library and saved season summaries.
- [x] Load/refresh season episodes on demand and retain metadata for offline browsing.
- [x] Persist show/season/episode monitoring with revision conflicts and parent pauses
  that preserve individual selections. Specials start unselected.
- [x] Episode and season release searches, reviewed multi-episode mapping and availability.
- [x] Reuse download/import services; configurable, validated episode naming.
- [x] Reserve episode targets, retain per-file journals and resume partial season imports.
- [ ] Owner-service acceptance remains deferred with Torznab and the shared mount setup.

## 4 — Automation
- [x] Persistent opt-in scheduled monitoring/search and one-off requests.
- [x] Editable quality/language profiles and per-movie/show assignments.
- [x] Conservative identity filtering, ranked decisions and rejection explanations.
- [x] Resolution cutoff/upgrade suggestions that preserve existing files.
- [x] Automatic missing-item downloads through shared reservations and safe imports.
- [x] Renewed leases, bounded provider retries, cursor rotation and restart recovery.
- [x] Failed download visibility/manual retry and duplicate prevention through transfer.
- [ ] Owner-service acceptance remains deferred with Torznab/shared mount setup.
- [x] Reviewed versioned replacements and source/codec scoring were completed in
  later milestones. Audio-language verification beyond tags remains optional.

## 5 — Subtitles
- [x] Provider interface and real OpenSubtitles.com REST integration; encrypted,
  write-only credentials, connection tests, quota/cooldown handling.
- [x] Revision-checked language, full/signs/forced and hearing-impaired preferences;
  default English full, signs/songs and forced tracks, automatic work paused.
- [x] Embedded and existing SRT/VTT/ASS/SSA detection for registered movie/TV files.
- [x] Hash/exact-release automatic matching, catalog identity checks, explicit
  review for uncertain timing, expiring opaque selections.
- [x] Leased automatic searches/downloads, bounded retries, persistent allowance
  state and journaled SRT publication with collision refusal and restart recovery.
- [x] Owner reports OpenSubtitles connected through private settings.
- [ ] Owner-library subtitle download acceptance awaits imported media; it is
  separate from the completed connection and generated-media tests.
- [x] Per-show language/track overrides and reviewed sidecar timing, replacement
  and retained-version rollback. See [current behavior](docs/SEVEN_FEATURES.md).
- [x] SubDL and original ASS/SSA/VTT downloads were completed in versions 0.25–0.26.
  Arbitrary-library scanning remains outside this subtitle milestone.

## 6 — Production hardening
- [x] Guided setup checklist with optional/deferred Torznab and real settings links.
- [x] Explicit authenticated installation checks, private folder/publication probes,
  database/key integrity and correctly labeled runtime resource snapshots.
- [x] OS configuration/maintenance locks, verified offline backup/check/new-folder
  restore, revoked sessions and paused workers requiring authenticated review.
- [x] Threat model, upgrade/rollback and backup/recovery documentation.
- [x] Private Linux amd64/arm64 and Windows amd64 packaging with checksums;
  automated native recovery drill and dependency vulnerability checks.
- [ ] Independent security review and signed public-release provenance.
- [ ] Sustained performance/resource budgets on representative NAS hardware;
  arm64 runtime and shared-storage filesystem acceptance.
- [ ] Owner chooses open-source license before public distribution.

## 7 — Direct indexers and title details
- [x] Managed encrypted multi-indexer CRUD, explicit tests, offline disabling,
  source-bound selections and visible partial failures.
- [x] Independent direct IPTorrents/XSpeeds session adapters, public NYAA RSS,
  private RSS and multiple Torznab endpoints; Prowlarr optional.
- [x] Movie/TV detail navigation, cached cast/creators/directors/writers,
  IMDb/TMDb/trailer links and offline local status.
- [x] Verified file paths/sizes/technical details, original release/source history
  and individual Activity links; shared TV files counted once.
- [ ] Owner private tracker session acceptance and shared-storage import acceptance.
- [ ] Absolute anime numbering, automatic challenge solving and arbitrary library
  scanning are outside this milestone.

See [setup and exact limits](docs/INDEXERS_DETAILS.md). Current validation is
recorded in [validation](docs/VALIDATION.md).

## 8 — Existing-library discovery and registration
- [x] Explicit bounded discovery of configured movie/TV roots, with several
  roots per collection and durable restart recovery, review history, skip/stop
  controls and no arbitrary paths.
- [x] Saved-catalog/TMDb match review, new titles paused, explicit consecutive
  TV episode selection and no automatic filename-based registration.
- [x] Stable identity/size/mtime checks, bounded observations and FFprobe inspection,
  lease-fenced atomic in-place registration and download/episode conflict refusal.
- [x] Genuine existing-file provenance, preserved migration references and shared
  availability/quality/subtitle consumers without fabricated download history.
- [ ] Owner-library acceptance is separate from generated/disposable tests.
- [x] Reviewed bulk metadata suggestions and in-place registration within configured collections.
- [ ] Arbitrary-root browsing and automatic identity selection remain outside scope.
  Later milestones implement reviewed organization and versioned replacement.

IPTorrents and XSpeeds account acceptance remains explicitly deferred by the owner.
See [existing-library workflow](docs/EXISTING_LIBRARY.md).

## 9 — Usenet search, downloads and safe imports
- [x] Managed Newznab caps/search/NZBs, encrypted keys, bounded responses,
  source provenance, same-origin download URLs and redirect refusal.
- [x] Encrypted SABnzbd settings/tests and protocol-aware client routing,
  without applying torrent seed counts to Usenet.
- [x] Durable client identity/progress, lost-reply reconciliation, conservative
  uncertain-submission handling and completed post-processing gates.
- [x] Bounded dedicated-folder discovery, stable file choices, shared movie/TV
  reservations, mandatory TV review and journaled source-preserving imports.
- [x] Generated-video real SABnzbd/NNTP/FFprobe movie and TV tests on Windows.
- [x] Final Linux race/container/package and real SABnzbd acceptance.
- [ ] Owner Newznab/SABnzbd/shared-mount acceptance requires private setup.
- [x] Usenet retention/propagation filters and explained source/codec scoring.
- [x] Multiple named SABnzbd clients and NZBGet were completed in version 0.24.
- [x] Optional bundled headless SABnzbd daemon (`sabnzbdplus` + `par2` in the
  image), encrypted NNTP settings, supervised lifecycle, Usenet queue/settings
  page, explicit opt-in and selectable Usenet default. External SABnzbd/NZBGet
  remain supported; no provider, quota or indexer is bundled.

See [Usenet setup and limits](docs/USENET.md). IPTorrents and XSpeeds account
testing remains deferred.

## 10 — Wanted and release calendar
- [x] Authenticated read-only movie/episode planning from registered files,
  tracked reservations, monitoring hierarchy and validated cached dates.
- [x] Wanted filters, literal title search, counts, stable pagination and real
  links to existing release searches, title details and Activity.
- [x] Monthly calendar agenda, retained filter bookmarks, civil-date display and
  explicit undated/unloaded metadata coverage without forecasting episodes.
- [x] Invalid catalog dates cannot authorize automated provider searches.
- [x] Complete browser/native/package/Linux acceptance for the application head.
- [x] Scheduled metadata refresh with preserved canonical identities and local
  runtime/status/freshness calendar facts. Later milestones add file checks and replacements.
- [ ] Exact broadcast scheduling requires provider data beyond cached release dates.

See [planning behavior and limits](docs/PLANNING.md). IPTorrents and XSpeeds
account testing remains deferred.

## 11 — Library browsing and visual overhaul
- [x] Literal title search, saved status/parent monitoring filters, stable title,
  year and recently-added ordering with bounded pagination and coherent counts.
- [x] Bookmarkable poster/table views, filter preservation, page recovery and
  explicit partial-show availability labels.
- [x] Shared catalog layout, compact navigation, functional overview and removal
  of application slogans, decorative labels, welcome art and promotional copy.
- [x] Local backend/API checks and 62 UI interaction tests.
- [x] Complete browser/native/package/Linux acceptance and preview upgrade.
- [x] Later milestones completed bulk editing, reviewed removal, registered-file
  health checks and reviewed versioned replacements. Private-account tests remain separate.

See [browsing behavior and interface](docs/LIBRARY_BROWSING.md). IPTorrents and
XSpeeds account testing remains explicitly deferred.

## 12 — Reviewed bulk monitoring
- [x] Explicit page selection in poster/table views, current-state review and
  atomic parent movie/show pause/resume with stale-edit rejection.
- [x] Preserve child selections, existing downloads, profiles and schedules;
  invalidate older TV/assignment editors and automatic queue decisions.
- [x] Keep the catalog layout and plain copy; replace olive with graphite/blue.
- [x] Local feature/API/security checks and 70 UI tests.
- [x] Complete clean/native/package/browser/Linux acceptance and preview upgrade.
- [x] Later milestones completed bulk episode monitoring, reviewed removal,
  file moves and versioned replacements. Private tracker testing stays deferred.

See [bulk monitoring and limits](docs/BULK_MONITORING.md).

## 13 — Reviewed profile assignment
- [x] Library effective-profile labels and filters, including inherited defaults.
- [x] Explicit page selection, target-rule review and atomic profile assignment
  or return to schedule-default inheritance for movies/shows.
- [x] Fence stale assignments/profile rules/defaults and automatic queue decisions;
  preserve monitoring, child choices, schedules, existing downloads and files.
- [x] Complete local/browser/native/package/Linux acceptance and preview upgrade.
- [ ] Replacement imports, episode bulk edits, removal and file moving remain
  future work. IPTorrents/XSpeeds account testing stays deferred.

See [profile assignment and exact limits](docs/BULK_PROFILES.md). The graphite/blue
layout and plain interface copy are retained.

## 14 — Anime and configurable organization
- [x] Separate mixed movie/show Anime catalog, explicit classification and
  revision-checked absolute aliases retaining canonical provider/episode IDs.
- [x] Reviewed absolute filename hints, immutable queued alias/naming snapshots
  and conservative manual Anime episode release searching.
- [x] Movies/TV/Anime/custom collections below the deployment main root,
  media-server naming presets/custom tokens and inherited/explicit assignments.
- [x] Collection-aware existing-library discovery with explicit registration.
- [x] Exact registered-file batch reviews, durable no-overwrite publication,
  atomic video/subtitle reference changes and selective cleanup/restart recovery.
- [x] Independent migration, API, concurrency, partial publication/copy and
  generated FFmpeg/FFprobe shared Anime/ASS/seeding-link acceptance.
- [x] Clean locked frontend checks, 95 interface tests and production build.
- [x] Complete full native/browser/package/Linux acceptance and preview upgrade.
- [ ] Live main-root migration, whole-folder extras/artwork moves, queued batch
  rollback/cancellation, AniDB identity and alternate-order automation remain
  future work. IPTorrents/XSpeeds account testing stays deferred.

See [Anime, organization and exact limits](docs/ANIME_ORGANIZATION.md). Graphite/blue
and plain functional interface copy are retained.

## 15 — Automatic Anime episode searching
- [x] Per-show opt-in canonical season/episode or explicit absolute-number mode;
  reviewed alternate identity titles and a single chosen query title.
- [x] Bounded padded numeric queries, source deduplication, exact single-episode
  matching, quality profiles and visible missing-number outcomes.
- [x] Policy/category/numbering/profile/monitoring fences, immutable queued search
  evidence and retained canonical IDs with mandatory file mapping review.
- [x] Complete clean/native/browser/package/Linux application acceptance and preview upgrade;
  GitHub's final package upload is blocked by account artifact storage quota.
- [x] Provider-order matching is separately available through mapped mode below.
  IPTorrents/XSpeeds account testing stays deferred.

See [Anime searches](docs/ANIME_SEARCH.md) and the consolidated
[remaining work](docs/REMAINING.md). Graphite/blue remains unchanged.

## 16 — Anime provider identity and episode-order mapping
- [x] Reviewed scoped AniList identity links, cached offline facts and bounded
  public title search without credentials or title/count-based episode inference.
- [x] TMDb series/group membership checks and exact-ID subgroup order proposals,
  typed release labels, explicit per-episode review and stale/replayed review refusal.
- [x] Manual mapped specials and cross-season packs with immutable queued order
  snapshots, canonical reservations and mandatory reviewed per-file import mappings.
- [x] Preserve ordinary automation, explicit absolute aliases, monitoring and files;
  reject ambiguous filename identities across provider links and stale queues.
- [x] Complete clean/native/browser/package/Linux acceptance and preview upgrade.
  All application gates pass; account storage quota blocks GitHub artifact
  retention. Verified private installation packages remain available locally.
- [ ] AniDB, guided cached-identity
  refresh and cross-season shared single-video mapping remain future extensions.

See [Anime providers and order review](docs/ANIME_PROVIDER_ORDERS.md). Graphite/blue
and deferred IPTorrents/XSpeeds account testing are retained.

## 17 — Mapped Anime automation
- [x] Per-show approval of a saved order, with separate special and pack options,
  exact typed-label matching and bounded pack size.
- [x] Recheck policy, mapping, monitoring and target availability before queueing;
  retain immutable evidence and require completed-file review.
- [x] Linux race, real-client generated-media regressions, native/package and
  container acceptance pass; the preview is upgraded after a verified backup.
  See [validation](docs/VALIDATION.md) for limits.

## 18 — YouTube sourcing and subtitle sidecars
- [x] Review public channel, playlist and video identities; explicitly select an
  existing movie/episode or a custom collection without inferring a match.
- [x] Acquire a single selected video and requested creator or automatic VTT
  captions, with durable review, target reservations and no-overwrite import.
- [x] Exercise both XG test sources and a real XG DAYS video with English VTT in
  disposable Linux storage. See [validation](docs/VALIDATION.md) for limitations.

## Validation record

2026-10-26 Anime identities/orders: 114 interface tests, full backend/race/static
checks, live public AniList access, generated real qBittorrent specials/multi-season
pack imports, regression workflows and native/package/container recovery pass.
The installed Windows app also searches AniList successfully with a disposable
account; a temporary Go test-executable socket restriction is recorded separately.
Reviewed mappings survive edits/reopen, canonical targets and seeding files remain
preserved, and imports require explicit file review. The owner preview runs 0.18
after a verified schema-13 backup. The
[final workflow](https://github.com/faaaaq/ReelScarey/actions/runs/40279969256)
fails only at package upload because account artifact storage is full; verified
local packages remain available. Private tracker testing is deferred and the
graphite/blue style is retained. See [validation](docs/VALIDATION.md).

2026-10-25 automatic Anime searches: per-show opt-in canonical/explicit absolute
matching, alternate titles, bounded queries, immutable job evidence and stale-policy
queue rejection pass local and Linux tests. All 102 UI tests, Go race/static,
real generated Anime scheduler/qBittorrent/reviewed import, qBittorrent/SABnzbd
regressions, native/package recovery and container restart pass in the
[workflow](https://github.com/faaaaq/ReelScarey/actions/runs/40247030198).
Its overall result is failure only because GitHub artifact storage quota blocked
the final upload; verified packages are retained locally. The preview is backed
up and running 0.17/schema 13. Graphite/blue is retained and private tracker
account testing stays deferred. See [validation](docs/VALIDATION.md) for exact
evidence and the consolidated [remaining work](docs/REMAINING.md).

2026-10-25 Anime and organization: the
[Linux workflow](https://github.com/faaaaq/ReelScarey/actions/runs/40170620500)
passes all 95 interface tests, backend/race/static/vulnerability checks, real
disposable download/import regressions, generated Anime/ASS/absolute-number
organization, package recovery and container restart. Separate browser data
verifies catalog separation, explicit numbering, custom collections/presets,
cancel/apply and completed video/subtitle paths on desktop and phone. The owner
preview was backed up and upgraded from schema 10/version 0.15 to schema 12/version
0.16, with healthy local checks. Graphite/blue is retained; private tracker account
testing stays deferred. See [validation and limits](docs/VALIDATION.md).

2026-10-24 reviewed profile assignment: the
[Linux workflow](https://github.com/faaaaq/ReelScarey/actions/runs/40139874438)
passes all 78 UI tests, backend/race/static/vulnerability checks, real disposable
download/import regressions, package recovery and container restart. Browser
checks verify effective/default-only filters, exact movie/show reviews, target
rules, cancel/apply, inheritance and retained TV episode/specials choices on
desktop and phone. Graphite/blue is retained. The owner preview is backed up and
running 0.15; private tracker account testing remains deferred. See
[validation and environment limits](docs/VALIDATION.md).

2026-10-24 reviewed bulk monitoring: the
[Linux workflow](https://github.com/faaaaq/ReelScarey/actions/runs/40136864657)
passes all 70 UI tests, backend/race/static/vulnerability checks, real disposable
download/import regressions, package recovery and container restart. Browser
checks verify exact selections, cancel/apply, changed/unchanged counts and retained
TV episode/specials choices on desktop and phone. The layout stays intact with
graphite/blue replacing olive. The owner preview is backed up and running 0.14;
no owner media or preferences were used as test data. IPTorrents/XSpeeds account
testing remains deferred. Full evidence and limits are in
[validation](docs/VALIDATION.md).

2026-10-24 library browsing and visual overhaul: the
[final Linux workflow](https://github.com/faaaaq/ReelScarey/actions/runs/40133125302)
passes all 62 UI tests, backend/race/static/vulnerability checks, real disposable
download/import regressions, checksummed packages/recovery and container restart.
Desktop/phone browser checks verify poster/table views, saved filters, ordering,
pagination, navigation and the functional overview. Slogans, decorative labels,
welcome art and promotional copy are removed. The owner preview is backed up and
running 0.13. No owner media or private services were used as fixtures; IPTorrents
and XSpeeds account testing remains deferred. Full evidence and limits are in
[validation](docs/VALIDATION.md).

2026-10-24 Wanted and calendar: the
[Linux workflow](https://github.com/faaaaq/ReelScarey/actions/runs/40073977195)
passes all 55 UI tests, backend/race/static/vulnerability checks, real disposable
download/import regressions, package recovery and container restart. Disposable
browser checks verify monitoring, registered/shared files, job links, saved
filters, undated coverage, month navigation and responsive layouts. The owner
preview is backed up and running 0.12; no owner media or private services were
used as fixtures. IPTorrents/XSpeeds account tests remain deferred. Dates are
cached catalog metadata, not broadcast times or a promise of release availability.
Full evidence and limits are in [validation](docs/VALIDATION.md).

2026-10-24 Usenet: the
[final Linux workflow](https://github.com/faaaaq/ReelScarey/actions/runs/40071407180)
passes all 47 UI tests, backend/race/static/vulnerability checks, real generated
SABnzbd/NNTP movie and reviewed TV imports, torrent/subtitle/existing-library
regressions, package recovery and container restart. Windows real-client and
disposable browser checks also pass. The preview is backed up and running 0.11;
no owner media or private accounts were used as fixtures. The initial Linux
failure was missing SABnzbd runtime tools, now installed and checked. Owner
Usenet/shared-mount acceptance and IPTorrents/XSpeeds account testing remain
separate/deferred. Full evidence is in [validation](docs/VALIDATION.md).

2026-10-23 existing-library registration: the
[Linux workflow](https://github.com/faaaaq/ReelScarey/actions/runs/40057876547)
passes all 44 UI tests, backend/race/static/vulnerability gates, generated-media
registration and real disposable-client regressions, native/package recovery and
container restart checks. Browser acceptance verifies reviewed movie and shared
TV-file registration with generated videos, preserving their original paths and
recording no invented download history. The owner preview is backed up and
upgraded to 0.10; no owner library scan was initiated. IPTorrents/XSpeeds account
testing remains deferred. Full evidence and limits are in
[validation](docs/VALIDATION.md).

2026-10-23 direct indexers and title details: the
[Linux workflow](https://github.com/faaaaq/ReelScarey/actions/runs/40048388113)
passes all 39 UI tests, backend/race/static/vulnerability gates, generated-media
and real disposable-client regressions, native/package recovery and container
restart checks. Browser acceptance verifies source management and title/file
history with disposable data. The owner preview is backed up and upgraded to
0.9. Public NYAA RSS format/search was read successfully, but the Go adapter's
direct socket is blocked by this Windows environment; private tracker account
checks await owner sessions. Full evidence and limits are in
[validation](docs/VALIDATION.md).

2026-10-23 production hardening: setup guidance, explicit local diagnostics,
config ownership locks, verified offline backups and new-folder restores with
session revocation/worker review are implemented. The
[final Linux workflow](https://github.com/faaaaq/ReelScarey/actions/runs/40028358946)
passed all 35 UI tests, race/static/vulnerability checks, real disposable client
and generated-media regressions, native/extracted-package recovery drills,
checksummed cross-builds and the memory-limited container restart test. The
extracted Windows package also passes locally. The owner preview was backed up
and upgraded; Torznab stays deferred. NAS/arm64 runtime, independent security
review, release provenance and license choice remain release gates. Detailed
evidence and limits are in [validation](docs/VALIDATION.md).

2026-10-22: Foundation native checks passed. Its first GitHub run failed because
the npm lock omitted cross-platform dependencies. The lock was regenerated in a
clean directory; a clean Windows install and Linux resolution check now pass.
The movie catalog backend suite and 12 frontend tests pass. Native process smoke
checks include setup, login, persistent sessions/settings, logout and password
recovery/revocation. Linux race/static checks and authenticated Docker restart
checks passed in GitHub Actions. Live TMDb search/details/add saved Mutiny (2026)
with artwork and monitoring state. Full details are in
[validation evidence](docs/VALIDATION.md).

2026-10-22 movie workflow: local backend/API/static checks and 17 UI tests pass.
Generated-video FFprobe validation, partial-copy and publication restart,
destination collisions and source retention pass in temporary roots. CI adds a
disposable real qBittorrent/web-seed test and actual cross-filesystem copy. The
[workflow run](https://github.com/faaaaq/ReelScarey/actions/runs/39889570064)
passed the real client download, application-state reopen, verified import and
source-retention check, plus race/static/native checks, the frontend suite and
Docker build/container restart checks. The workflow completed successfully.
The owner's hosted qBittorrent connection also verifies after an app restart;
owner-service acceptance still requires an indexer and shared download mount.
Owner supplied a qBittorrent URL but does not currently use Torznab; existing
user torrents/library files are not used for testing.

2026-10-22 television catalog: canonical TV search/add, on-demand season episode
metadata, parent monitoring pauses, metadata refresh and revision conflicts are
implemented. All 19 frontend tests, backend/API tests, migration upgrade checks,
static checks and native restart smoke pass locally. Live read-only TMDb browser
search/details returned FROM (2022), TMDb 124364, using the saved connection.
No owner show was added as test data. TV download/import mapping remains next.
The [Linux workflow](https://github.com/faaaaq/ReelScarey/actions/runs/39892317129)
also passed the complete frontend/race/static checks, disposable qBittorrent
regression, native smoke and Docker build/container restart checks.

2026-10-23 television downloads: reviewed episode/file mappings, episode target
reservations, shared multi-episode files and per-file safe import recovery pass
backend/API tests and all 22 UI tests. The
[Linux workflow](https://github.com/faaaaq/ReelScarey/actions/runs/39916273665)
passed race/static/native/container checks and real disposable qBittorrent movie
and TV pack downloads. The TV check reopens state around download and mapping,
imports two generated videos for three episodes, and preserves seeding sources.
Disposable browser verification also confirmed review gating, both verified
imports and three available episodes. The owner preview was backed up and
upgraded; owner Torznab/shared-mount acceptance remains deferred.

2026-10-23 automation: durable interval/one-off searches, editable quality/language
profiles, item assignments, conservative ranked decisions and opt-in automatic
missing-item queues are implemented. Restart/reclaim, cursor fairness, provider
backoff, deduplication and changed-policy fences pass backend/API checks; all 26
frontend interaction tests pass. Native smoke preserves schedule/profile/session
settings across restart. Disposable browser checks confirm save/reload, waiting
for a deferred indexer and pausing without touching owner services. Movie/TV
resolution upgrades are suggestions only; existing files remain protected and
TV imports require reviewed mappings. The
[successful Linux workflow](https://github.com/faaaaq/ReelScarey/actions/runs/39983093550)
passed all UI/race/static checks, real disposable movie/TV qBittorrent downloads,
native smoke and Docker build/authenticated restart persistence. Full evidence
is in [validation](docs/VALIDATION.md); owner Torznab/shared-mount acceptance is deferred.

## Version 0.22 follow-through

All seven follow-through features are implemented: scheduled metadata refresh
and richer calendar facts, reviewed refresh of linked AniList identities,
per-show subtitle preferences, reviewed subtitle timing/replacement/rollback,
YouTube subscriptions and bulk acquisition, source/codec scoring with Usenet age
filters, and reviewed bulk metadata matching. See [feature behavior and bounds](docs/SEVEN_FEATURES.md).
Provider credentials, private-service acceptance and the license still require
owner decisions or access where listed in the remaining-work record.

## Version 0.23 storage and reliability

The Storage page browses media/download folders and up to eight explicitly
mounted read-only roots. A guided offline CLI reviews and copies the main media
tree, creates a verified configuration backup, retains originals, refuses
replacement and requires activation of the new mount before workers resume.
See [storage behavior and commands](docs/STORAGE.md). Standard TV matching now
also accepts explicit 1x02, spaced S01 E02 and Season 1 Episode 2 labels while
rejecting ambiguous or multi-episode automatic selections. No database migration
or runtime dependency is added. [Workload checks](docs/WORKLOAD.md) define the
repeatable constrained container budget and its limits.

## Version 0.24 download clients

Named qBittorrent, SABnzbd and NZBGet connections now have tested, paused
creation, explicit enablement and per-protocol defaults. Jobs retain their
original client and local folder mapping across default changes and restarts.
Credentials use the existing encrypted backup/restore path. NZBGet reconciles
uncertain submissions without resubmitting and shares reviewed TV mapping and
verified import/source retention. See [Download clients](docs/DOWNLOAD_CLIENTS.md).

## Version 0.25 subtitle formats and release labels

The existing subtitle provider can retain original SRT, VTT, ASS and SSA files,
including styling, with explicit preference and bounded timing validation.
Pending imports keep their original format through restart and settings changes;
reviewed edits and rollback preserve styled payloads. SRT remains the default.
See [Subtitles](docs/SUBTITLES.md). More explicit TV labels share a conservative
parser across ranking, discovery hints and reviewed file mappings. Ordinary
automation still requires a single canonical episode; range/chain suggestions
remain manual and bounded to twenty consecutive episodes in one season.

## Version 0.26 integrations and alignment

Implemented Transmission 4 named clients, Kitsu Anime identity search/link/refresh,
SubDL subtitles with explicit review, and reference-subtitle timing alignment with
retained-version rollback. Schema 40/41 preserves existing client IDs/defaults and
adds subtitle provider provenance. The application remains one Docker container.
See [download clients](docs/DOWNLOAD_CLIENTS.md), [Anime providers](docs/ANIME_PROVIDER_ORDERS.md)
and [subtitles](docs/SUBTITLES.md) for exact bounds.

Container publishing now records the application version, immutable commit tag,
SBOM and build provenance. Signed GitHub attestation is conditional on repository
eligibility; public distribution and license selection remain separate. See
[release process](docs/RELEASING.md) and [executed validation](docs/VALIDATION.md).


## Version 0.26.2 installation

Single-file Docker Compose installation supports PUID/PGID, timezone, an existing
reverse-proxy network and separate library mounts. Private state, backups and
acquisition staging persist under one config mount; retained library versions
use a persistent parent volume. Existing hardened deployments remain supported.
See [installation](docs/INSTALL.md) and [validation](docs/VALIDATION.md).

## Version 0.27 automatic existing-library matching

Implemented explicit scan-and-match jobs for clear movie identities and canonical
TV episodes, automatic title/season metadata loading, progress/stop/retry controls
and durable restart recovery. The UI enables matching by default when starting a
scan; older scans require one explicit start. Ambiguous identities, duplicate
versions and uncertain numbering remain review exceptions. Existing files remain
in place and require file/FFprobe inspection. Backup restore pauses matching.
See [matching behavior](docs/EXISTING_LIBRARY.md). Authenticated testing on the
owner's Ubuntu server remains separate from disposable-container acceptance.

## Version 0.27.5 existing-library performance

Folder-first identities, scan-scoped title/season reuse, independent metadata
queueing and bounded in-place video inspection replace full-file checksum reads
at registration. Seekable FFprobe input handles trailing movie metadata. Progress
separates matched files from unmatched exceptions. Full integrity checks remain
part of explicit file operations; schema 043 persists deferred observations.
See [existing-library behavior](docs/EXISTING_LIBRARY.md).

## Version 0.28 movie versions

Existing movie resolutions and editions register under one title. Optional HD/4K
targets have separate quality profiles, availability, reservations and downloads.
Manual extra-edition acquisition and explicit per-file replacement preserve other
copies and sidecars. Version-aware naming keeps organization destinations unique.
See [movie versions](docs/MOVIE_VERSIONS.md) for behavior and remaining boundaries.

## Version 0.29 UI, discovery and matching

The shell uses shared Emby-inspired light/dark tokens, a compact navigation and
a command palette. Existing-library scans run explicit match jobs with
folder-first identity, exact title-only episode fallbacks, guarded season
refreshes and honest review exceptions. Unverified registration is opt-in.

## Version 0.30 inspected quality and title records

Registered filenames include the inspected resolution and HDR/SDR transfer
label; files probed before HDR detection keep resolution only. Embedded-title
updates use a verified metadata-only stage, replace the original in place and
record the previous title and old/new checksums. No duplicate video copy is
retained, and metadata-only plans refuse byte-level rollback.

## Version 0.31 built-in torrent client

The Docker image ships qbittorrent-nox and the application supervises its
lifecycle: generated loopback-only configuration, tested enable, honest
stopped/failed status and graceful shutdown with fastresume. The connection is
an ordinary paused named client; the torrent default routes new jobs. The
daemon saves only into `downloads/builtin`, which hardened installs opt into
with `DOWNLOADS_READ_ONLY=false`.

## Version 0.32 manual torrent uploads

An owner-uploaded .torrent file becomes the release selection for a movie or a
series season: bounded metainfo parsing derives the display name, size and
exact-bencoded v1 infohash, duplicates are refused by hash, v2-only metadata is
refused honestly, and the exact bytes queue through the normal reservation,
client submission and verified import. Season packs cover the season's selected
missing episodes; explicit episode numbers cover exactly those.

## Version 0.33 Mullvad VPN kill switch

The optional Mullvad tunnel comes up with routes suppressed (`Table = off`) so
only the built-in torrent client — bound directly to `reelscarey0` — uses it.
The client stops while the tunnel is down and starts again when it returns;
everything else keeps the normal network. NET_ADMIN retention through the
privilege drop is opt-in (`REELSCAREY_KEEP_NET_ADMIN=1` plus `cap_add`). The
private key lives in the encrypted integration store, is never returned by the
API, and is redacted from any tool output that reaches logs or status. The
kill-switch toggle is separate: off permits unbound torrent traffic when the
tunnel is down, and the UI states that exposure explicitly.

## Version 0.34 IRC announce feeds

Tracker IRC announce channels are captured through encrypted sources for
IPTorrents, TorrentLeech, FileList, BeyondHD, AnimeBytes and MyAnonamouse.
Announces are parsed with the trackers' real formats and stored as a bounded,
deduped history with tracker links. Automatic grabbing is not part of this
release. It is paused at the owner's request; basic Sonarr/Radarr-style library
and download management takes priority, and this work resumes only when the
owner explicitly asks.

## Version 0.34.1 Settings and IPTorrents setup

Settings uses a Sonarr/Radarr-style left rail with General, Media Management,
Indexers, Download Clients, Connect and System, and a single focused content
area. Sections stay mounted while hidden, preserving unsaved edits, and the old
`#qbittorrent`, `#torznab`, `#tmdb` and field anchors still open the right
section. The indexer dialog explains how to obtain tracker cookies and user
agents and strips pasted header labels.

## Version 0.34.2 Collections in Settings

Settings → Media Management embeds the shared collection editor. Movies, TV
Shows and Anime are always visible; custom collections can be added with their
own folder, content type and naming preset. General no longer implies that only
movie and TV folders exist.
## Version 0.34.3 IRC readiness

Announce sources are saved paused and only connect when explicitly enabled. The
live list refreshes while open, and the UI warns that a dedicated bot nick is
required because two clients on the same nick disconnect each other. Live
tracker acceptance remains deferred until the owner retires the other IRC client.
## Version 0.34.4 tracker download key

Announce sources can store the tracker download credential now, encrypted and
write-only: IPTorrents passkey, TorrentLeech/BeyondHD RSS key, FileList/
AnimeBytes passkey or MyAnonamouse session cookie. It is not used until the
automatic-grab step is enabled.

## Version 0.38 interface overhaul

The interface follows the Sonarr/Radarr design language: a fixed header with
global search, a sidebar whose sections reveal child pages, page toolbars,
fieldset-style settings and dense tables. Settings is split into routed pages
(General, Media Management, Connect, Primary Connections) with an index; old
`#section` links redirect. System shows status, health checks and resources.
Torrents is a qBittorrent-WebUI-style console for the built-in client with
filters, multi-select, context menu, queue and speed limits, share limits,
per-file priorities (not for ReelScarey downloads) and a properties panel;
tracker addresses are shortened to hide passkeys and the native WebUI and
client preferences stay unexposed. See [UI.md](docs/UI.md) and
[TORRENTS.md](docs/TORRENTS.md).

## Version 0.38.1 settings and admin pages

Download Clients lists named clients as cards with an add tile and edits them
in a dialog; defaults, the built-in client and the VPN follow as sections.
Connection forms (TMDb, Torznab, qBittorrent, SABnzbd) use label-left rows.
Indexers, Subtitles, Backups, Requests and YouTube gained page toolbars;
Subtitles stacks provider then preferences, and Requests shows requested
titles and accounts as tables with approve/decline actions.

## Version 0.38.2 announce feeds and calendar coverage

Announce Feeds lists sources and recent announces as tables, with add/edit in a
dialog. The Calendar and Wanted coverage note now explains that unloaded seasons
have no episode list yet and links to the Metadata refresh schedule. Dialog
headers keep the close button at the right edge.


## Version 0.38.3 dismissible coverage notes and stable episode toggles

Calendar and Wanted coverage notes can be dismissed for the session or hidden
permanently, with a Show again link. Toggling an episode's monitoring refreshes
the season in place instead of remounting it, so the page keeps its scroll
position. A missing as_of_date no longer crashes the calendar.


## Version 0.38.4 built-in client included by default

Owner decision: the supervised built-in qBittorrent client is provisioned and
enabled automatically on deployments that ship qbittorrent-nox, and it becomes
the torrent default when no default is chosen, so a new installation can
download without setup. Turning it off clears its torrent default, keeps
existing jobs on their client, and the supervisor never re-enables it. Release
downloads fall back to it when no default is chosen and the qBittorrent
Settings connection is not configured; the Releases page treats it as a ready
torrent client. docs/UI.md sidebar Requests entry unchanged. See
[DOWNLOAD_CLIENTS.md](docs/DOWNLOAD_CLIENTS.md).

## Version 0.38.5 seeder priority, title searches and unambiguous TV imports

Automatic ranking now lets torrent seeders dominate within a resolution, so
the best-seeded eligible release wins when the search runs; source, codec and
preferred-term bonuses rank just below it. **Search** buttons on movies, shows
and episodes trigger one focused automatic search for that title (the ordinary
scheduled pipeline with its lease, mode and fences); a show search continues
across batches until its missing episodes are done, and the latest outcome per
title is readable per item. A TV download imports without review only when one
video completed, one episode is reserved, no replacement is registered and the
filename parses to exactly that episode; everything else keeps the explicit
mapping review and the automatic path journals an "imported automatically"
event. See [AUTOMATION.md](docs/AUTOMATION.md) and
[TV_DOWNLOADS.md](docs/TV_DOWNLOADS.md).

## Version 0.38.6 calendar actions, bulk searches and episode lifecycle

Calendar entries show the saved synopsis and offer manual and automatic search,
with the run's outcome reported inline. The Calendar can search every missing
monitored movie or TV episode behind a confirmation and reports the result. The
Calendar remembers its last month, filters and view until Reset. Series details
gain Search All Monitored, newest-first seasons, and per-episode automatic
search, manual replacement search and a reviewed Remove from library that keeps
the file on disk. The TV Shows and Anime libraries end with a confirmed
Monitor all future episodes action. Unambiguous single-episode TV downloads
still import without review; ambiguous ones keep the review. See
[UI.md](docs/UI.md), [AUTOMATION.md](docs/AUTOMATION.md) and
[TV_DOWNLOADS.md](docs/TV_DOWNLOADS.md).

## Version 0.38.7 scoped replacement searches and real episode deletion

A replacement search started from an episode is locked to that registered file:
the purpose control shows the file instead of a list, and the list offered
elsewhere only contains files of the season and episode being reviewed. Removing
an episode now deletes the media copy from disk as well as the library record,
staged so a failed commit restores the file; files shared by several episodes,
tracked replacements and download-folder seeding sources are refused. See
[TV_DOWNLOADS.md](docs/TV_DOWNLOADS.md) and [API.md](docs/API.md).

## Version 0.38.8 search links, queue history and single-page libraries

Release titles link to the tracker's details page in a new tab, and search
results show a correct age again: feed dates are parsed from RFC1123 and other
common layouts, not only GMT. The Activity queue lists active downloads only;
completions are recorded once in History. Indexers gain NZBGeek and Prowlarr
presets (UI-side; the adapter kinds stay Torznab/Newznab). The library API sorts
alphabetically ignoring a leading "The" and returns every match for one-page
libraries (bounded at 5000). The library pages drop pagination in favour of an
A-Z jump bar, Subtitles and YouTube show a first-visit Work in progress overlay,
Organize Files leaves the navigation (still reachable from Media Management) and
Automation no longer lists every saved title. See [UI.md](docs/UI.md).

## Anime English-dub filtering

Per-show English-dub-only filtering rejects releases that do not match an
editable global rule during search and again at queue time. The Anime page can
enable or disable it for every show in one reviewed action, and includes a rule
editor and test box. See [Anime searches](docs/ANIME_SEARCH.md).

## Version 0.39.0 bundled Usenet, seeding limits and subtitle redesign

The Docker image now ships a supervised SABnzbd daemon as an opt-in built-in
Usenet client: it starts only after news-server credentials are saved, is
registered as a selectable Usenet client (never auto-enabled), and the new
Usenet page manages its queue, reviewed deletions, speed limit, NZB upload and
settings. External SABnzbd/NZBGet remain supported. A supervised seeding policy
can pause, remove or remove-and-delete completed built-in torrents once a ratio
or seeding time is reached, with ReelScarey job files never deleted. The
Subtitles page is rebuilt into provider, languages/tracks, automatic matching
and activity sections. Image builds use a persistent BuildKit cache, release
builds skip duplicate in-image Go tests, and runners are configurable for a
second self-hosted machine. See [USENET.md](docs/USENET.md),
[TORRENTS.md](docs/TORRENTS.md), [UI.md](docs/UI.md) and
[RELEASING.md](docs/RELEASING.md).

## Version 0.39.2 future-only monitoring defaults

Newly added movies and shows default to future-only monitoring: a title with a
release today or later is monitored, while an already-released or undated title
is unmonitored. A newly monitored show applies the same rule to its seasons and
episodes, and the existing-library automatic match uses the same default.
"Monitor all future episodes" also turns off previously monitored past and
undated regular episodes; specials keep their choices. See
[existing library](docs/EXISTING_LIBRARY.md) and [UI](docs/UI.md).

## Version 0.39.1 whole-library selection, future-only monitoring, release dates

Library selection is no longer capped at 200; review and apply accept up to 5000
explicit IDs, so a whole library can be monitored or unmonitored in one reviewed
action. "Monitor all future episodes" now monitors only regular episodes airing
today or later and turns off past/undated regular episodes (specials untouched). The Calendar shows movies once per
theatrical, original digital and physical release date with a release-kind filter, polls
while open so downloaded items update, and reports live progress for its bulk
searches. Automation now treats an enabled built-in client as ready, fixing the
bulk "Search episodes" run that stopped at waiting_client. The Dashboard is
rebuilt around status, active queue, wanted, upcoming and library panels. See
[UI.md](docs/UI.md), [PLANNING.md](docs/PLANNING.md) and
[BULK_MONITORING.md](docs/BULK_MONITORING.md).

## Version 0.40 release feed sync (Sonarr/Radarr-style)

Owner decision: release detection now works like Sonarr/Radarr. Every install
starts with a release feed check **enabled every 15 minutes** (5–1440 minutes in
Settings). Each cycle asks every enabled Torznab/Newznab/direct RSS/NYAA/
IPTorrents/XSpeeds source for its newest releases without a title query, matches
unseen entries against monitored, released, missing movies and loaded episodes
using the existing exact title/year, single `SxxEyy`, quality, language, size and
seed rules, and grabs a match immediately through the normal reservations,
client submission and journaled import. Feed entries are processed once per
indexer. Registered files are never replaced and upgrades remain suggestions;
packs, ambiguous labels and non-standard Anime numbering stay with the scheduled
or manual flows. Feed checking grabs even while the missing-title search schedule
is paused or in search-only mode, while manual release searches still return
results for review. Adding a monitored movie or show requests one focused
search-on-add using the saved automatic-search mode. Indexer failures are per
source; temporary client failures retry on the next check. Automation shows the saved interval, last pass, and the
newest grab/rejection rows. See [AUTOMATION.md](docs/AUTOMATION.md).


## Post-0.40 feature record (docs-backed)

The sections above stop at 0.40; the application is now 0.54.x (0.54.88). These
capabilities are implemented and documented in `docs/`:

- Named qBittorrent, SABnzbd, NZBGet and Transmission clients, per-protocol
  defaults, a supervised built-in torrent and Usenet client, torrent queue
  limits and stalled-download detection. See [DOWNLOAD_CLIENTS.md](docs/DOWNLOAD_CLIENTS.md)
  and [TORRENTS.md](docs/TORRENTS.md).
- Persistent release blacklist, soft ranking penalties, per-profile grab delay
  and bounded completion parsing. See [DOWNLOAD_CLIENTS.md](docs/DOWNLOAD_CLIENTS.md).
- Configuration/catalog backup manager with schedules, ZIP download/upload,
  verified restore and interrupted-restore rollback. See [BACKUPS.md](docs/BACKUPS.md).
- Optional Jellyfin-compatible NFO export, bounded FFprobe analysis, read-only
  duplicate review, authenticated Prometheus metrics and RFC 6238 TOTP with
  recovery codes. See [OPERATIONS.md](docs/OPERATIONS.md).
- Music catalog, scanning, reviewed registration and organization, tag rewrites
  with rollback, audio release search/import, wanted albums, Deezer charts,
  public Spotify/Deezer/YouTube track downloads, monitored playlists, optional
  TIDAL sourcing that prefers a connected TIDAL account's full-quality files
  over the default source, and an optional Subsonic-compatible endpoint. See
  [MUSIC.md](docs/MUSIC.md).
- Music quality profiles, post-download conversion, a durable conversion queue,
  confirmed source upgrades that keep the original file as an archive variant,
  live-first cold streaming with a detached persistent cache, per-user Subsonic
  streaming quality, and a web player that applies quality changes to the
  current track and reports the delivered format. Includes stars, ratings,
  playlists, saved queues and play history,
  multi-format track variants, existing-library optimization with a dry run and
  converted export downloads. See [MUSIC.md](docs/MUSIC.md).
- Request accounts, approvals, public/private TMDb and Trakt lists, MDBList
  IMDb synchronization, one-time IMDb CSV import, encrypted per-user Discord
  webhooks and a signed companion bot. See [REQUESTS.md](docs/REQUESTS.md).
- Emby on-demand snapshots and opt-in observed playback recording. See
  [EMBY.md](docs/EMBY.md).
- Reviewed physical moves, hardlink/copy import choice, whole-folder moves with
  extras and cross-filesystem recovery. See [STORAGE.md](docs/STORAGE.md).

Owner-service acceptance items remain open as listed in
[MILESTONES.md](MILESTONES.md) and [docs/REMAINING.md](docs/REMAINING.md).
