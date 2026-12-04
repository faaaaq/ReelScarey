export type Settings = {
  library_name: string;
  movie_folder: string;
  series_folder: string;
  episode_naming?: "standard" | "with-title";
  register_unverified_video: boolean;
  import_mode: "hardlink" | "copy";
  nfo_export: boolean;
  artwork_export: boolean;
  revision: number;
  updated_at: string;
};

export type SettingsUpdate = Omit<Settings, "updated_at">;
export type System = {
  name: string;
  version: string;
  milestone: string;
  database: string;
  schema_version: number;
  uptime_seconds: number;
  paths: { config: string; media: string; downloads: string };
  capabilities: Record<string, boolean>;
};
export type RecentTitle = {
  id: number;
  kind: "movie" | "series" | "album";
  category: string;
  title: string;
  year: number | null;
  artwork_url: string;
};

export type Dashboard = {
  recent?: RecentTitle[];
  library_name: string;
  counts: { movies: number; series: number; anime?: number };
  settings_revision: number;
  settings_updated_at: string;
};
export type ProfileSummary = { id: number; name: string; revision: number };
export type LibraryDefault = {
  library_key: "movies" | "tv" | "anime";
  profile_id: number | null;
  revision: number;
};
export type LibraryProfileDefaults = {
  items: LibraryDefault[];
  profiles: ProfileSummary[];
};
export type CatalogProfileContext = {
  default_profile: ProfileSummary;
  profiles: ProfileSummary[];
};
export type CatalogProfile = {
  profile_id: number | null;
  effective_profile: ProfileSummary;
  /** item_automation revision; 0 when the title has no explicit assignment. */
  revision?: number;
};
export type MediaItem = {
  id: number;
  kind: "movie" | "series";
  tmdb_id: number;
  title: string;
  year: number | null;
  monitored: boolean;
  status: string;
  overview: string;
  poster_url: string;
  poster_path: string;
  release_date: string;
  runtime_minutes: number | null;
  quality_profile?: CatalogProfile;
  category?: "standard" | "anime";
  category_revision?: number;
};

/** One recent cast role returned for a TMDb person. */
export type PersonCredit = {
  kind: "movie" | "series";
  tmdb_id: number;
  title: string;
  year?: number;
  date?: string;
  character: string;
  poster_url: string;
  category: "standard" | "anime";
  in_library: boolean;
};

export type MusicArtist = {
  id?: number;
  musicbrainz_id: string;
  name: string;
  name_overridden?: boolean;
  sort_name: string;
  disambiguation: string;
  country: string;
  type: string;
  overview: string;
  image_url: string;
  monitored: boolean;
  status: string;
  album_count: number;
  in_library?: boolean;
};

export type MusicAlbum = {
  id?: number;
  artist_id?: number;
  artist_name?: string;
  musicbrainz_id: string;
  title: string;
  title_overridden?: boolean;
  year_overridden?: boolean;
  primary_type: string;
  secondary_types: string[];
  year: number | null;
  release_date: string;
  cover_url: string;
  monitored: boolean;
  status: string;
  track_count: number;
};

export type MusicTrack = {
  id?: number;
  album_id?: number;
  musicbrainz_id: string;
  recording_id: string;
  disc: number;
  number: number;
  title: string;
  duration_ms: number;
  /** Preferred registered file for playback, when one exists. */
  file_id?: number | null;
  /** Properties of that same primary file; absent for provider-only tracks. */
  artist_credit?: string;
  album_credit?: string;
  year_credit?: number;
  bitrate?: number;
  size_bytes?: number;
  format?: string;
  relative_path?: string;
};

export type MusicArtistPage = {
  items: MusicArtist[];
  page: number;
  total: number;
  limit: number;
};

export type MusicSearchResults = {
  items: MusicArtist[];
  page: number;
  total_pages: number;
  total_results: number;
};

export type MusicArtistDetails = {
  artist: MusicArtist;
  albums: MusicAlbum[];
};

export type MusicArtistTrack = MusicTrack & {
  artist_name?: string;
  album_title: string;
  album_year: number | null;
  cover_url: string;
};

export type MusicArtistTrackPage = {
  items: MusicArtistTrack[];
  page: number;
  total: number;
  limit: number;
};

export type MusicPlaylistSummary = {
  id: number;
  name: string;
  track_count: number;
  duration_ms: number;
  revision: number;
  created_at: number;
  updated_at: number;
};

export type MusicPlaylistList = {
  items: MusicPlaylistSummary[];
};

export type MusicPlaylistDetails = {
  playlist: MusicPlaylistSummary;
  tracks: MusicArtistTrack[];
};

export type MusicAlbumPage = {
  items: MusicAlbum[];
  page: number;
  total: number;
  limit: number;
};

export type MusicDiscographyAlbum = {
  provider_id: string;
  title: string;
  artist: string;
  year: number | null;
  cover_url: string;
  track_count: number;
  in_library: boolean;
  album_id: number | null;
  status: string;
};

export type MusicDiscographyPage = {
  source: string;
  items: MusicDiscographyAlbum[];
  message: string;
};

export type MusicTopTrack = {
  provider_id: string;
  title: string;
  artist: string;
  album: string;
  cover_url: string;
  duration_ms: number;
  in_library: boolean;
  file_id: number | null;
  album_id: number | null;
  track_id: number | null;
  bitrate?: number;
  size_bytes?: number;
  format?: string;
  relative_path?: string;
};

export type MusicTopTrackPage = {
  source: string;
  items: MusicTopTrack[];
  message: string;
};

export type MusicAudioCandidateEvidence = {
  candidate: {
    id: string;
    title: string;
    channel: string;
    duration_seconds: number;
  };
  score: number;
  reasons: string[];
  eligible: boolean;
  duration_difference_seconds?: number;
};

export type MusicAudioSourceAttempt = {
  id: number;
  attempted_at: number;
  source_id: string;
  source_url: string;
  outcome: string;
  evidence?: MusicAudioCandidateEvidence[];
};

export type MusicAcquisitionTrackInput = {
  target_album_id?: number;
  target_track_id?: number;
  recording_id?: string;
  musicbrainz_track_id?: string;
  release_group_id?: string;
  release_id?: string;
  version_qualifiers?: string;
  candidate_evidence?: MusicAudioCandidateEvidence[];
  selected_source_id?: string;
  selected_source_url?: string;
  attempts?: MusicAudioSourceAttempt[];
  title: string;
  artist: string;
  album: string;
  album_artist: string;
  year?: number | null;
  track_number: number;
  disc_number: number;
  duration_ms: number;
  cover_url: string;
  source_url: string;
  search_query: string;
};

export type MusicAcquisitionTrack = MusicAcquisitionTrackInput & {
  id: number;
  job_id: number;
  position: number;
  state: string;
  error: string;
  music_file_id: number | null;
  import_job_id: number | null;
};

export type MusicAcquisitionJob = {
  id: number;
  source_url: string;
  source_kind: string;
  title: string;
  root: string;
  format: string;
  /** Requested audio provider; empty means the automatic source chain. */
  audio_source: MusicDownloadSource;
  state: string;
  track_count: number;
  completed_count: number;
  error: string;
  created_at: number;
  updated_at: number;
  /** Unix timestamp once the owner cleared the job's attention state; 0 = needs attention. */
  acknowledged_at: number;
  tracks?: MusicAcquisitionTrack[];
};

export type MusicAcquisitionJobList = {
  items: MusicAcquisitionJob[];
  page: number;
  total: number;
  limit: number;
  /** Queued/running jobs across every page. */
  active: number;
  /** Jobs that still need attention across every page (acknowledged excluded). */
  issues: number;
};

export type MusicLinkTrack = {
  title: string;
  artist: string;
  album: string;
  album_artist: string;
  year: number | null;
  track_number: number;
  disc_number: number;
  duration_ms: number;
  cover_url: string;
  source_url: string;
  search_query: string;
};

export type MusicLinkPreview = {
  source: string;
  kind: string;
  title: string;
  subtitle: string;
  cover_url: string;
  tracks: MusicLinkTrack[];
};

export type MusicMonitorSettings = {
  enabled: boolean;
  interval_hours: number;
  next_run: number;
  last_run: number;
  last_error: string;
  revision: number;
  updated_at: number;
};

export type MusicMonitorSource = {
  id: number;
  url: string;
  title: string;
  kind: string;
  provider: string;
  enabled: boolean;
  last_checked: number;
  last_error: string;
  created_at: number;
  updated_at: number;
};

export type MusicMonitorSourceList = {
  items: MusicMonitorSource[];
};

export type MusicServerStatus = {
  enabled: boolean;
  configured: boolean;
  token_hint: string;
  users: number;
  revision: number;
  updated_at: number;
};

export type MusicServerUser = {
  id: number;
  username: string;
  email: string;
  password_generated: boolean;
  scrobbling_enabled: boolean;
  admin_role: boolean;
  settings_role: boolean;
  download_role: boolean;
  upload_role: boolean;
  playlist_role: boolean;
  cover_art_role: boolean;
  share_role: boolean;
  created_at: number;
  updated_at: number;
  last_used_at: number;
};

export type MusicServerUserInput = {
  username: string;
  email: string;
  password?: string;
  scrobbling_enabled?: boolean;
  admin_role?: boolean;
  settings_role?: boolean;
  download_role?: boolean;
  upload_role?: boolean;
  playlist_role?: boolean;
  cover_art_role?: boolean;
  share_role?: boolean;
};

export type MusicAlbumDetails = {
  album: MusicAlbum;
  tracks: MusicTrack[];
  files?: MusicFile[];
};

/** Workflow phase of a reviewed music scan. */
export type MusicScanPhase =
  | "queued"
  | "scanning"
  | "matching"
  | "fingerprinting"
  | "ready"
  | "organizing"
  | "completed"
  | "failed"
  | "cancelled";

export type MusicScan = {
  id: number;
  root: string;
  roots?: string[];
  state: "scanning" | "review" | "completed" | "failed" | "cancelled";
  /** Extended workflow fields; older servers omit them. */
  full_scan?: boolean;
  phase?: MusicScanPhase;
  progress_total?: number;
  progress_done?: number;
  current_path?: string;
  message?: string;
  skipped_count?: number;
  file_count: number;
  matched_count: number;
  unresolved_count: number;
  registered_count: number;
  request?: "match" | "finalize" | "";
  error: string;
  created_at: number;
  updated_at: number;
};

export type LibraryRoot = {
  path: string;
  available: boolean;
  default: boolean;
  message?: string;
};

export type LibraryRoots = {
  key: "movies" | "tv" | "anime" | "music" | string;
  name: string;
  kind: string;
  configured: boolean;
  roots: LibraryRoot[];
  message?: string;
};

export type LibraryRootsConfig = {
  revision: number;
  media_root: string;
  libraries: LibraryRoots[];
};

export type MusicScanFile = {
  id: number;
  scan_id: number;
  relative_path: string;
  size_bytes: number;
  modified_at: number;
  sha256: string;
  format: string;
  duration_ms: number;
  bitrate: number;
  sample_rate: number;
  channels: number;
  tag_artist: string;
  tag_album_artist: string;
  tag_album: string;
  tag_title: string;
  tag_track: number | null;
  tag_disc: number | null;
  tag_year: number | null;
  tag_musicbrainz_artist: string;
  tag_musicbrainz_album: string;
  tag_musicbrainz_release_group: string;
  tag_musicbrainz_track: string;
  tag_musicbrainz_recording: string;
  tag_json: string;
  artist_id: number | null;
  album_id: number | null;
  track_id: number | null;
  state: "matched" | "unresolved" | "registered" | "skipped";
  error: string;
  ambiguous: boolean;
};

export type MusicScanList = {
  items: MusicScan[];
  page: number;
  total: number;
  limit: number;
};

export type MusicScanPage = {
  scan: MusicScan;
  items: MusicScanFile[];
  page: number;
  total: number;
  limit: number;
};

export type MusicDiscoverResult = {
  selected: number;
  matched: number;
  itunes_matched?: number;
  artists_added: number;
  albums_added: number;
  unresolved: number;
  remaining: number;
  deferred: number;
  warnings: string[];
};

export type AcoustIDStatus = {
  configured: boolean;
  updated_at: string;
  fingerprint_available: boolean;
  message: string;
};

/** Optional MusicBrainz provider and local cache status. No secret is exposed. */
export type MusicBrainzStatus = {
  base_url: string;
  default_base_url: string;
  using_default: boolean;
  cooldown_until: number;
  message: string;
  cache_entries: number;
};

/** Fingerprint matching extends discovery with Chromaprint evidence counts. */
export type MusicFingerprintResult = MusicDiscoverResult & {
  fingerprinted: number;
  provider_calls: number;
};

export type MusicFile = {
  id: number;
  artist_id: number;
  album_id: number;
  track_id: number | null;
  artist_name: string;
  album_title: string;
  track_title: string;
  disc: number;
  number: number;
  relative_path: string;
  format: string;
  duration_ms: number;
  size_bytes: number;
};

export type MusicFilePage = {
  items: MusicFile[];
  page: number;
  total: number;
  limit: number;
};

export type MusicEditTags = {
  artist: string;
  album_artist: string;
  album: string;
  title: string;
  track: number;
  track_total: number;
  disc: number;
  disc_total: number;
  year: number;
  musicbrainz_artist_id: string;
  musicbrainz_album_id: string;
  musicbrainz_release_group_id: string;
  musicbrainz_track_id: string;
  musicbrainz_recording_id: string;
};

export type MusicEditFile = {
  music_file_id: number;
  source_path: string;
  destination_path: string;
  action: "move" | "retag" | "move_retag";
  tags: MusicEditTags;
};

export type MusicEditPlan = {
  files: MusicEditFile[];
  plan_hash: string;
};

export type MusicEditJobFile = {
  music_file_id: number;
  source_path: string;
  destination_path: string;
  action: string;
  state: string;
  error: string;
};

export type MusicEditJob = {
  id: number;
  state: "running" | "completed" | "failed" | "rolled_back";
  file_count: number;
  error: string;
  created_at: number;
  updated_at: number;
  files?: MusicEditJobFile[];
};

export type MusicEditJobList = {
  items: MusicEditJob[];
  page: number;
  total: number;
  limit: number;
};

export type MusicRelease = {
  id: string;
  protocol: string;
  indexer_id: string;
  indexer_name: string;
  freeleech: boolean;
  title: string;
  size: number;
  seeders: number | null;
  peers: number | null;
  published: string;
  info_url: string;
  parsed_artist: string;
  parsed_album: string;
  year: number | null;
  format: string;
  bitrate: number;
  lossless: boolean;
};

export type MusicReleaseSearch = {
  items: MusicRelease[];
  warnings?: string[];
};

export type MusicImportFile = {
  id: number;
  source_path: string;
  track_id: number | null;
  destination_path: string;
  state: string;
  error: string;
};

export type MusicImportJob = {
  id: number;
  album_id: number;
  root: string;
  source_path: string;
  state: "running" | "completed" | "failed";
  file_count: number;
  imported_count: number;
  error: string;
  created_at: number;
  updated_at: number;
  files?: MusicImportFile[];
};

export type MusicImportJobList = {
  items: MusicImportJob[];
  page: number;
  total: number;
  limit: number;
};

export type MusicStreamingQuality =
  "auto" | "data-saver" | "balanced" | "high" | "premium" | "original";

export type MusicOriginalRetention = "keep" | "delete" | "ask";

export type MusicFallbackPolicy = "best" | "skip" | "approve";

export type MusicDownloadSource = "" | "tidal" | "youtube";
export type TidalQuality = "" | "LOW" | "HIGH" | "LOSSLESS" | "HI_RES_LOSSLESS";

export type MusicPreferences = {
  allow_lossless: boolean;
  min_bitrate: number;
  preferred_formats: string[];
  /** Download/import profile used when nothing more specific applies. */
  download_profile: string;
  streaming_quality: MusicStreamingQuality;
  original_retention: MusicOriginalRetention;
  fallback_policy: MusicFallbackPolicy;
  transcoding_enabled: boolean;
  cache_limit_mb: number;
  max_conversions: number;
  /** Empty uses the automatic provider chain; explicit choices never silently reroute. */
  download_source: MusicDownloadSource;
  /** Empty inherits the server's environment-configured TIDAL quality. */
  tidal_quality: TidalQuality;
  revision: number;
};

export type MusicWantedAlbum = {
  id: number;
  artist_id: number;
  artist_name: string;
  title: string;
  year: number | null;
  status: string;
  track_count: number;
};

export type MusicWantedPage = {
  items: MusicWantedAlbum[];
  page: number;
  total: number;
  limit: number;
};

export type MusicSchedule = {
  enabled: boolean;
  interval_hours: number;
  mode: "search" | "download";
  next_run: number;
  last_run: number;
  last_error: string;
  revision: number;
};

export type MusicJob = {
  id: string;
  album_id: number;
  release_id: string;
  title: string;
  state: string;
  progress: number;
  total_bytes: number;
  downloaded_bytes: number;
  error: string;
  import_job_id?: number;
  created_at: number;
  updated_at: number;
};

export type MusicJobPage = {
  items: MusicJob[];
  page: number;
  total: number;
  limit: number;
};

export type MusicAlbumPreferences = {
  preferences: MusicPreferences;
  inherited: boolean;
  revision: number;
};

export type MusicUpgradeSuggestion = {
  album_id: number;
  artist_id: number;
  artist_name: string;
  title: string;
  year: number | null;
  formats: string[];
  bitrate: number;
  reason: string;
};

export type MusicUpgradeList = {
  items: MusicUpgradeSuggestion[];
};

export type MusicSourceUpgradeScope = "library" | "artist" | "album" | "track";
export type MusicSourceUpgradeTarget = "high" | "lossless" | "hires";
export type MusicSourceUpgradeState =
  "queued" | "running" | "completed" | "failed" | "cancelled";

/** A durable background search for better source copies of saved music. */
export type MusicSourceUpgradeJob = {
  id: number;
  scope: MusicSourceUpgradeScope;
  scope_id: number;
  scope_name: string;
  target_quality: MusicSourceUpgradeTarget;
  max_bitrate_kbps: number;
  rate_per_hour: number;
  state: MusicSourceUpgradeState;
  total_count: number;
  processed_count: number;
  upgraded_count: number;
  skipped_count: number;
  failed_count: number;
  current_track: string;
  error: string;
  created_at: number;
  updated_at: number;
};

export type MusicSourceUpgradeJobPage = {
  items: MusicSourceUpgradeJob[];
  page: number;
  total: number;
  limit: number;
};

export type MusicDownloadFile = {
  index: number;
  name: string;
  artist: string;
  album: string;
  title: string;
  track: number | null;
  disc: number | null;
};

export type MusicDownloadFileList = {
  items: MusicDownloadFile[];
};

/** Builtin or custom music transcoding profile. */
export type QualityProfile = {
  id?: number;
  name: string;
  /** Stable builtin key, or empty for custom profiles. */
  key?: string;
  codec: "original" | "flac" | "mp3" | "aac" | "opus" | string;
  container?: string;
  /** 0 means lossless. */
  bitrate_kbps: number;
  vbr: boolean;
  compression_level?: number;
  require_lossless: boolean;
  keep_original: boolean;
  custom?: boolean;
};

/** One entry of the durable conversion queue. */
export type ConversionJob = {
  id: number;
  kind: "download" | "library" | "export" | string;
  /** Catalog music file id for library/export jobs; 0 for downloads. */
  file_id: number;
  profile: string;
  state:
    "queued" | "processing" | "completed" | "failed" | "cancelled" | string;
  priority: number;
  /** 0..100 while processing. */
  progress: number;
  attempts: number;
  error: string;
  created_at: number;
  updated_at: number;
  completed_at?: number | null;
  source_path: string;
  output_path: string;
};

export type ConversionJobPage = {
  items: ConversionJob[];
  page: number;
  total: number;
  limit: number;
};

/** Per-file dry-run result of a library optimization preview. */
export type OptimizationItem = {
  file_id: number;
  eligible: boolean;
  /** Why the file is not eligible, when it is not. */
  reason: string;
  current_bytes: number;
  estimated_bytes: number;
  saved_bytes: number;
};

export type OptimizationPreview = {
  profile: string;
  items: OptimizationItem[];
  eligible_count?: number;
  current_bytes?: number;
  estimated_bytes?: number;
  saved_bytes?: number;
};

export type StreamCacheStats = {
  entries: number;
  size_bytes: number;
  limit_bytes: number;
  hits: number;
  misses: number;
  direct_streams: number;
  live_streams: number;
  offset_streams: number;
  active_transcodes: number;
  active_cache_fills: number;
  cache_fill_failures: number;
};

export type AnimePreferences = {
  dub_rule: string;
  revision: number;
  default_rule: string;
};

export type AnimeLibrarySettings = {
  id: number;
  kind: "movie" | "series";
  category: "standard" | "anime";
  revision: number;
  numbering_revision: number;
  episodes: {
    episode_id: number;
    season: number;
    number: number;
    title: string;
    absolute_number: number | null;
  }[];
};

export type Movie = Omit<MediaItem, "id" | "kind" | "monitored" | "status">;
export type SearchResult = Movie & { in_library: boolean };
export type SearchResults = {
  items: SearchResult[];
  page: number;
  total_pages: number;
  total_results: number;
};
export type LibraryPage = {
  profile_context?: CatalogProfileContext;
  collection_total: number;
  items: MediaItem[];
  page: number;
  total: number;
  limit: number;
};
export type TVSeason = {
  available_episodes?: number;
  id: number;
  tmdb_id: number;
  number: number;
  title: string;
  overview: string;
  air_date: string;
  episode_count: number;
  monitored: boolean;
  loaded_at: string;
  known_episodes: number;
  selected_episodes: number;
};
export type TVEpisode = {
  available?: boolean;
  file_id?: number;
  file_path?: string;
  id: number;
  tmdb_id: number;
  number: number;
  title: string;
  overview: string;
  air_date: string;
  runtime_minutes: number | null;
  monitored: boolean;
  effective_monitored: boolean;
};
export type TVSeries = MediaItem & {
  series_status: string;
  revision: number;
  updated_at: string;
  seasons: TVSeason[];
};
export type TVSeasonDetails = {
  season: TVSeason;
  episodes: TVEpisode[];
  revision: number;
  series_monitored: boolean;
};
export type Session = {
  username: string;
  csrf_token: string;
  expires_at: number;
  role: "admin" | "requester" | "user";
  account_id: number;
  user_account_id?: number;
  access: string[];
};

/**
 * Returns whether a session may use one named capability.
 *
 * Administrator sessions retain every capability. The role/access checks also
 * tolerate an older response while a session is being upgraded: a missing role
 * is the former administrator shape, and a legacy requester can always use
 * Requests. This is only a UI concern; the server remains the access boundary.
 */
export function hasAccess(session: Session, access: string) {
  if (!session.role || session.role === "admin") return true;
  if (
    session.role === "requester" &&
    access === "requests" &&
    !Array.isArray(session.access)
  )
    return true;
  return session.access?.includes(access) ?? false;
}

export type AuthStatus = {
  setup_required: boolean;
  authenticated: boolean;
  session?: Session;
  /** True when the administrator must supply an authenticator code to sign in. */
  totp_enabled?: boolean;
};
export type ProviderStatus = {
  tvdb_configured?: boolean;
  configured: boolean;
  updated_at: string;
  using_default?: boolean;
  default_available?: boolean;
};

export type TidalStatus = {
  available: boolean;
  /** True only after a real provider session check succeeds. */
  logged_in: boolean;
  /** Local file presence only; never proof of an authenticated session. */
  token_present: boolean;
  quality?: TidalQuality;
  verification_state:
    "not_checked" | "verified" | "failed" | "unavailable" | (string & {});
  /** Unix timestamp of the latest attempted session check. */
  verified_at?: number;
  detail?: string;
  login?: TidalLoginState;
};

export type TidalLoginState = {
  phase: "idle" | "waiting" | "done" | (string & {});
  result?: string;
  error?: string;
  lines?: string[];
};
export type IntegrationStatus = {
  configured: boolean;
  url: string;
  username?: string;
  download_path?: string;
};
export type Release = {
  protocol?: "torrent" | "usenet";
  indexer?: string;
  indexer_id?: string;
  freeleech?: boolean;
  pack?: boolean;
  /** Tracker page for this exact release; absent when the source has none. */
  info_url?: string | null;
  id: string;
  movie_id: number;
  title: string;
  size_bytes: number;
  seeders: number | null;
  peers: number | null;
  published_at?: string | null;
};
export type DownloadJob = {
  movie_version?: string;
  client_key?: string;
  client_kind?: "qbittorrent" | "sabnzbd" | "nzbget";
  client_label?: string;
  anime_search?: {
    mode: string;
    search_title: string;
    canonical_title: string;
    alternate_titles: string[];
    policy_revision: number;
    absolute_number?: number;
    queries: string[];
  };
  anime_order?: {
    media_id: number;
    revision: number;
    entries: {
      episode_id: number;
      provider_id: number;
      release_title: string;
      label: string;
    }[];
    identities: { id: number; title: string; url: string }[];
  };
  protocol?: "torrent" | "usenet";
  client_id?: string;
  kind?: "movie" | "series";
  targets?: {
    episode_id: number;
    tmdb_id: number;
    absolute_number?: number | null;
    season: number;
    number: number;
    title: string;
    skipped: boolean;
    imported: boolean;
  }[];
  id: string;
  movie_id: number;
  movie_title: string;
  title: string;
  info_hash: string;
  state: string;
  progress: number;
  total_bytes: number;
  downloaded_bytes: number;
  client_state: string;
  selected_file: number | null;
  choices: {
    index: number;
    name: string;
    size_bytes: number;
    suggestions?: number[];
  }[];
  attempts: number;
  error_code: string;
  error_message: string;
  created_at: number;
  updated_at: number;
};
export type DownloadPage = {
  items: DownloadJob[];
  page: number;
  total: number;
  limit: number;
};

/** One terminal release failure that automatic grabbing will skip. */
export type ReleaseBlacklistEntry = {
  id: number;
  protocol: "torrent" | "usenet";
  release_key: string;
  indexer: string;
  title: string;
  reason: string;
  /** Unix seconds. `expires_at` of 0 means the entry is permanent. */
  created_at: number;
  expires_at: number;
};

// One owner-written word or phrase that makes releases ineligible for a library.
export type ReleaseExclusion = {
  id: number;
  library_key: string;
  pattern: string;
  created_at: number;
};

export type DuplicateFile = {
  id: number;
  relative_path: string;
  size_bytes: number;
  sha256: string;
  resolution: number;
};

/** A read-only duplicate review group. */
export type DuplicateGroup = {
  kind: "movie" | "episode";
  media_id: number;
  episode_id?: number;
  title: string;
  episode_title?: string;
  season?: number;
  episode?: number;
  file_count: number;
  status: "probable_duplicate" | "needs_attention";
  reason: string;
  files: DuplicateFile[];
  /** Present when the report includes groups the owner dismissed. */
  dismissed?: boolean;
};

export type DuplicateReport = {
  groups: DuplicateGroup[];
  total: number;
  limit: number;
  truncated: boolean;
};

export type TOTPStatus = {
  configured: boolean;
  enabled: boolean;
  recovery_codes_remaining: number;
};

/** Returned once by provisioning; never store the secret client-side. */
export type TOTPProvision = {
  secret: string;
  otpauth_uri: string;
};

export type APIKey = {
  id: number;
  name: string;
  prefix: string;
  scopes: string[];
  created_at: number;
  last_used_at: number;
  expires_at: number;
  revoked_at: number;
};

export type APIKeyCreated = APIKey & { token: string };

export type APIKeyList = {
  items: APIKey[];
  scopes: string[];
};

export type NotificationKind =
  "email" | "ntfy" | "gotify" | "pushover" | "telegram" | "discord" | "webhook";

export type NotificationChannel = {
  id: number;
  name: string;
  kind: NotificationKind;
  enabled: boolean;
  config: Record<string, string>;
  events: string[];
  has_secret: boolean;
  revision: number;
  created_at: number;
  updated_at: number;
};

export type NotificationChannelInput = {
  name: string;
  kind: NotificationKind;
  enabled: boolean;
  config: Record<string, string>;
  events: string[];
  secret?: string;
  revision: number;
};

export type NotificationChannelList = {
  items: NotificationChannel[];
  events: string[];
  kinds: NotificationKind[];
};

export type StorageInsightFile = {
  id: number;
  title: string;
  kind: string;
  relative_path: string;
  size_bytes: number;
  quality: number;
  cutoff: number;
  has_analysis: boolean;
};

export type StorageInsights = {
  summary: {
    registered_files: number;
    registered_bytes: number;
    duplicate_groups: number;
    below_cutoff: number;
    unresolved: number;
    largest_returned: number;
  };
  below_cutoff: StorageInsightFile[];
  largest: StorageInsightFile[];
  unresolved: number;
};

export type Diagnostics = {
  downloads: {
    id: string;
    title: string;
    media: string;
    state: string;
    error_code: string;
    error: string;
    updated_at: number;
  }[];
  blacklist: {
    id: number;
    indexer: string;
    title: string;
    reason: string;
    created_at: number;
  }[];
  events: {
    id: number;
    occurred_at: number;
    kind: string;
    title: string;
    state: string;
  }[];
  indexers: {
    id: string;
    name: string;
    last_error: string;
    last_test_at: number;
  }[];
  automation_runs: {
    id: string;
    state: string;
    message: string;
    started_at: number;
    finished_at: number;
  }[];
  counts: {
    downloads: number;
    blacklist: number;
    events: number;
    indexers: number;
    automation_runs: number;
  };
  /** Read-only write-ahead-log health (RS-0037). Omitted by older servers. */
  wal?: {
    page_count: number;
    freelist_pages: number;
    page_size: number;
    wal_file_bytes: number;
    autocheckpoint_pages: number;
  };
};

export type SubtitleTrack = {
  language: string;
  variant: string;
};

export type LanguageProfile = {
  id: number;
  name: string;
  tracks: SubtitleTrack[];
  audio_languages: string[];
  revision: number;
};

export type LanguageDefault = {
  library_key: "movies" | "tv" | "anime";
  profile_id: number | null;
  revision: number;
};

export type WatchOffer = {
  name: string;
  logo_url: string;
};

export type WatchProviders = {
  region: string;
  providers: {
    link: string;
    flatrate: WatchOffer[];
    rent: WatchOffer[];
    buy: WatchOffer[];
    free: WatchOffer[];
  };
};

export type MediaServerStatus = {
  url: string;
  configured: boolean;
  section_id?: string;
};

export type MediaServerActivity = {
  title: string;
  series: string;
  kind: string;
  season: number | null;
  episode: number | null;
  last_played: string;
  play_count: number;
  played: boolean;
  progress: number;
};

export type MediaServerActivityResult = {
  items: MediaServerActivity[];
  truncated: boolean;
  checked_at: string;
};

export type NotificationOutboxItem = {
  id: number;
  channel_id: number;
  event: string;
  title: string;
  body: string;
  state: "pending" | "sending" | "sent" | "failed" | "uncertain" | "cancelled";
  attempts: number;
  next_attempt: number;
  last_error: string;
  created_at: number;
  updated_at: number;
};

let csrfToken = "";
export function setCSRFToken(value: string) {
  csrfToken = value;
}

/**
 * Tells the app that the server rejected a request as unauthenticated. The
 * shared `api()` wrapper calls this itself; raw fetch/XHR helpers must call it
 * so they reach the same sign-in funnel as every other request.
 */
export function notifyUnauthorized(status: number, path = "") {
  if (status !== 401 || path === "/auth/login" || path === "/auth/setup")
    return;
  window.dispatchEvent(new Event("reelscarey:unauthorized"));
}

/**
 * Bumped after every successful non-GET request so read caches can be
 * invalidated without importing the cache module here.
 */
let mutationVersion = 0;
const mutationListeners = new Set<() => void>();

export function apiMutationVersion() {
  return mutationVersion;
}

/**
 * Registers a callback that runs after any successful non-GET request.
 * Returns an unsubscribe function.
 */
export function onApiMutation(listener: () => void) {
  mutationListeners.add(listener);
  return () => {
    mutationListeners.delete(listener);
  };
}

/** Shared success path for writes that bypass `api()` (e.g. XHR uploads). */
function recordMutation() {
  mutationVersion += 1;
  for (const listener of mutationListeners) listener();
}

export class APIError extends Error {
  constructor(
    message: string,
    public status: number,
    public code = "",
    /** The job holding the conflicting resources, when the server names one. */
    public planID = "",
  ) {
    super(message);
  }
}

export async function api<T>(
  path: string,
  options: RequestInit = {},
): Promise<T> {
  const method = (options.method ?? "GET").toUpperCase();
  const response = await fetch(`/api/v1${path}`, {
    ...options,
    headers: {
      ...(options.body ? { "Content-Type": "application/json" } : {}),
      ...options.headers,
      ...(method !== "GET" && csrfToken ? { "X-CSRF-Token": csrfToken } : {}),
    },
    credentials: "same-origin",
    signal: options.signal ?? AbortSignal.timeout(30000),
  });
  let body: {
    error?: { message?: string; code?: string; plan_id?: string };
  } | null = null;
  if (response.status !== 204) {
    try {
      body = await response.json();
    } catch {
      body = null;
    }
  }
  if (!response.ok) {
    notifyUnauthorized(response.status, path);
    throw new APIError(
      body?.error?.message ??
        `The request could not be completed (HTTP ${response.status}).`,
      response.status,
      body?.error?.code ?? "",
      body?.error?.plan_id ?? "",
    );
  }
  if (method !== "GET") recordMutation();
  if (response.status === 204) return undefined as T;
  return body as T;
}

export function messageFor(error: unknown): string {
  if (error instanceof APIError) return error.message;
  // AbortSignal.timeout rejects with a DOMException named TimeoutError; some
  // browsers wrap it in a TypeError, so match on the name in both cases.
  if (
    (error instanceof DOMException && error.name === "TimeoutError") ||
    (error instanceof Error && error.name === "TimeoutError")
  )
    return "The request timed out. It may still have completed — check Activity before retrying.";
  return "ReelScarey could not be reached. Check that the server is running, then try again.";
}

// ---------------------------------------------------------------------------
// Music transcoding: quality profiles, conversions, optimization and the
// stream cache. Endpoints and shapes follow audit/music-transcode/CONTRACTS.md.
// ---------------------------------------------------------------------------

export async function listProfiles() {
  return api<QualityProfile[]>("/library/music/profiles");
}

export async function saveCustomProfile(profile: QualityProfile) {
  return api<QualityProfile>("/library/music/profiles", {
    method: "POST",
    body: JSON.stringify({
      name: profile.name,
      codec: profile.codec,
      bitrate_kbps: profile.bitrate_kbps,
      vbr: profile.vbr,
      compression_level: profile.compression_level ?? 0,
      require_lossless: profile.require_lossless,
      keep_original: profile.keep_original,
    }),
  });
}

export async function updateCustomProfile(id: number, profile: QualityProfile) {
  return api<QualityProfile>(`/library/music/profiles/${id}`, {
    method: "PUT",
    body: JSON.stringify({
      name: profile.name,
      codec: profile.codec,
      bitrate_kbps: profile.bitrate_kbps,
      vbr: profile.vbr,
      compression_level: profile.compression_level ?? 0,
      require_lossless: profile.require_lossless,
      keep_original: profile.keep_original,
    }),
  });
}

export async function deleteCustomProfile(id: number) {
  return api<void>(`/library/music/profiles/${id}`, { method: "DELETE" });
}

export async function listConversions(page = 1) {
  return api<ConversionJobPage>(`/library/music/conversions?page=${page}`);
}

export async function cancelConversion(id: number) {
  return api<void>(`/library/music/conversions/${id}/cancel`, {
    method: "POST",
    body: JSON.stringify({}),
  });
}

export async function retryConversion(id: number) {
  return api<void>(`/library/music/conversions/${id}/retry`, {
    method: "POST",
    body: JSON.stringify({}),
  });
}

export async function previewOptimization(profile: string, fileIDs?: number[]) {
  return api<OptimizationPreview>("/library/music/optimize/preview", {
    method: "POST",
    body: JSON.stringify({
      profile,
      ...(fileIDs && fileIDs.length > 0 ? { file_ids: fileIDs } : {}),
    }),
  });
}

export async function applyOptimization(profile: string, fileIDs: number[]) {
  return api<{ enqueued?: number }>("/library/music/optimize/apply", {
    method: "POST",
    body: JSON.stringify({ profile, file_ids: fileIDs }),
  });
}

export async function getCacheStats() {
  return api<StreamCacheStats>("/library/music/cache");
}

export async function clearCache() {
  return api<void>("/library/music/cache", { method: "DELETE" });
}

export type MusicArtistRefreshResult = {
  artist_id: number;
  name: string;
  artist_updated: boolean;
  image_updated: boolean;
  image_cleared: boolean;
  albums_updated: number;
  message: string;
};

export type MusicAlbumRefreshResult = {
  album_id: number;
  title: string;
  album_updated: boolean;
  cover_updated: boolean;
  cover_cleared: boolean;
  message: string;
};

export type MusicLibraryRefreshResult = {
  processed: number;
  artists_updated: number;
  images_cleared: number;
  albums_updated: number;
  failed: number;
  cursor: number;
  done: boolean;
  message: string;
};

/** Re-resolves one artist's provider metadata: details, image, album covers. */
export async function refreshMusicArtist(id: number) {
  return api<MusicArtistRefreshResult>(`/library/music/artists/${id}/refresh`, {
    method: "POST",
    body: JSON.stringify({}),
    signal: AbortSignal.timeout(60000),
  });
}

/** Re-resolves one album's cover art and canonical title/year. */
export async function refreshMusicAlbum(id: number) {
  return api<MusicAlbumRefreshResult>(`/library/music/albums/${id}/refresh`, {
    method: "POST",
    body: JSON.stringify({}),
    signal: AbortSignal.timeout(60000),
  });
}

export async function restoreMusicArtistField(id: number, field: "name") {
  return api<MusicArtistRefreshResult>(`/library/music/artists/${id}/restore`, {
    method: "POST",
    body: JSON.stringify({ field }),
    signal: AbortSignal.timeout(60000),
  });
}

export async function restoreMusicAlbumField(
  id: number,
  field: "title" | "year",
) {
  return api<MusicAlbumRefreshResult>(`/library/music/albums/${id}/restore`, {
    method: "POST",
    body: JSON.stringify({ field }),
    signal: AbortSignal.timeout(60000),
  });
}

/**
 * Runs one bounded batch of a library-wide metadata refresh. Loop with the
 * returned cursor until done; each batch is independent and idempotent.
 */
export async function refreshMusicLibraryMetadata(cursor: number) {
  return api<MusicLibraryRefreshResult>("/library/music/metadata/refresh", {
    method: "POST",
    body: JSON.stringify({ cursor }),
    signal: AbortSignal.timeout(60000),
  });
}

/** Authenticated converted-file download URL; cookies carry the session. */
export function exportFileURL(fileID: number, profileKey?: string) {
  const params = new URLSearchParams();
  if (profileKey) params.set("profile", profileKey);
  const query = params.toString();
  return `/api/v1/library/music/files/${fileID}/export${query ? `?${query}` : ""}`;
}

// ---------------------------------------------------------------------------
// Importing: manual version labels and browser-picked copies into the library.
// ---------------------------------------------------------------------------

/** Records (or clears, with an empty label) one movie file's version label. */
export async function setFileVersionLabel(fileID: number, label: string) {
  return api<{ saved: boolean }>(`/library/files/${fileID}/version`, {
    method: "PUT",
    body: JSON.stringify({ version_label: label }),
  });
}

/**
 * Resolves the saved catalog title behind a TMDb id so links can open the
 * title's own library page. 404 means the title is not saved.
 */
export async function lookupLibraryItem(
  kind: "movie" | "series",
  tmdbID: number,
) {
  return api<{ id: number; kind: string }>(
    `/library/lookup/${tmdbID}?kind=${kind}`,
  );
}

export type ImportUploadPrepare = { destination: string };

/** Resolves (and creates when missing) the destination folder for a copy. */
export async function prepareImportUpload(
  kind: "movie" | "series",
  mediaID: number,
  collection?: string,
) {
  return api<ImportUploadPrepare>("/library/imports/upload/prepare", {
    method: "POST",
    body: JSON.stringify({
      kind,
      media_id: mediaID,
      ...(collection ? { collection } : {}),
    }),
  });
}

/**
 * Copies one file picked with the browser's native file picker into the
 * prepared destination and queues its reviewed registration. Sent as a raw
 * body with upload progress events; the session cookie carries the request
 * and the CSRF token guards the mutation.
 */
export function uploadImportFile(opts: {
  kind: "movie" | "series";
  mediaID: number;
  name: string;
  file: File;
  collection?: string;
  episodes?: number[];
  onProgress?: (loaded: number, total: number) => void;
}): Promise<unknown> {
  const params = new URLSearchParams({
    kind: opts.kind,
    media_id: String(opts.mediaID),
    name: opts.name,
  });
  if (opts.collection) params.set("collection", opts.collection);
  if (opts.episodes?.length) params.set("episode_ids", opts.episodes.join(","));
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("POST", `/api/v1/library/imports/upload?${params.toString()}`);
    xhr.setRequestHeader("Content-Type", "application/octet-stream");
    if (csrfToken) xhr.setRequestHeader("X-CSRF-Token", csrfToken);
    xhr.upload.onprogress = (event) => {
      if (event.lengthComputable) opts.onProgress?.(event.loaded, event.total);
    };
    xhr.onload = () => {
      let body: { error?: { message?: string; code?: string } } | null = null;
      try {
        body = JSON.parse(xhr.responseText);
      } catch {
        body = null;
      }
      if (xhr.status >= 200 && xhr.status < 300) {
        // An upload is a write even though it bypasses api(); cached reads
        // must be invalidated on success, never on a failed upload.
        recordMutation();
        resolve(body);
        return;
      }
      // This upload bypasses api(), so it must report an expired session
      // itself or the app never reaches the sign-in overlay.
      notifyUnauthorized(xhr.status);
      reject(
        new APIError(
          body?.error?.message ??
            `The copy could not be completed (HTTP ${xhr.status}).`,
          xhr.status,
          body?.error?.code ?? "",
        ),
      );
    };
    xhr.onerror = () =>
      reject(
        new APIError(
          "The copy could not be completed. Check the connection and try again.",
          0,
          "network",
        ),
      );
    xhr.send(opts.file);
  });
}
