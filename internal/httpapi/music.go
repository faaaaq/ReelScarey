package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/faaaaq/ReelScarey/internal/music"
	"github.com/faaaaq/ReelScarey/internal/organization"
)

func (s *Server) musicAvailable(w http.ResponseWriter) bool {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return false
	}
	return true
}

func (s *Server) musicError(w http.ResponseWriter, err error) {
	var media *organization.Error
	if errors.As(err, &media) {
		s.organizationError(w, err)
		return
	}
	var provider *music.Error
	if errors.As(err, &provider) {
		status := http.StatusBadGateway
		switch provider.Code {
		case "music_invalid_request", "invalid_music":
			status = http.StatusBadRequest
		case "music_invalid_url", "music_invalid_musicbrainz_url":
			status = http.StatusBadRequest
		case "music_not_found", "music_file_missing", "music_artwork_missing":
			status = http.StatusNotFound
		case "music_server_unavailable":
			status = http.StatusConflict
		case "music_acquisition_unavailable":
			status = http.StatusConflict
		case "music_link_invalid", "music_link_unsupported", "music_link_empty":
			status = http.StatusBadRequest
		case "music_monitor_kind":
			status = http.StatusBadRequest
		case "music_rate_limited", "music_acoustid_rate_limited":
			status = http.StatusTooManyRequests
		case "music_acoustid_not_configured", "music_fingerprint_unavailable", "music_musicbrainz_unavailable":
			status = http.StatusConflict
		case "music_acoustid_invalid_key", "music_acoustid_invalid_request", "music_fingerprint_input", "music_fingerprint_failed":
			status = http.StatusBadRequest
		case "music_nothing_to_do", "music_destination_exists", "music_backup_exists", "music_rollback_changed", "music_rollback_unverified",
			"music_replace_in_progress", "music_rollback_state", "music_source_missing", "music_scan_state":
			status = http.StatusConflict
		case "music_no_track", "music_no_tracks", "music_import_source", "music_import_empty",
			"music_import_unmatched", "music_import_duplicate", "music_import_missing", "music_scan_root":
			status = http.StatusBadRequest
		case "music_import_missing_source":
			status = http.StatusConflict
		case "music_profile_name_taken", "music_correction_conflict", "music_local_track", "music_ambiguous_artist", "music_ambiguous_album",
			"music_upgrade_state", "music_upgrade_empty", "music_upgrade_overlap", "music_upgrade_ambiguous", "music_upgrade_changed":
			status = http.StatusConflict
		}
		if provider.RetryAfter > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(provider.RetryAfter))
		}
		fail(w, status, provider.Code, provider.Message)
		return
	}
	if errors.Is(err, music.ErrMusicServerUserExists) {
		fail(w, 409, "music_server_user_exists", err.Error())
		return
	}
	if errors.Is(err, music.ErrMusicServerUserAbsent) {
		fail(w, 404, "not_found", err.Error())
		return
	}
	if errors.Is(err, music.ErrMusicServerUsername) || errors.Is(err, music.ErrMusicServerEmail) || errors.Is(err, music.ErrMusicServerPassword) {
		fail(w, 400, "invalid_music", err.Error())
		return
	}
	if errors.Is(err, music.ErrPlanChanged) {
		fail(w, 409, "plan_changed", err.Error())
		return
	}
	if errors.Is(err, music.ErrNotFound) {
		fail(w, 404, "not_found", err.Error())
		return
	}
	if errors.Is(err, music.ErrInvalidInput) {
		fail(w, 400, "invalid_music", err.Error())
		return
	}
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 404, "not_found", "This music item is not in your catalog.")
		return
	}
	s.internal(w, "music", err)
}

// musicArtistTracks lists tracks that have registered files. The artist page
// asks for a small limit, then reuses the same route to page through all of
// them.

// musicFileStream serves one registered audio file with Range support so the
// browser player can seek without downloading the whole track. The URL carries
// only the catalog file ID; the stored relative path is never exposed.

// The browser player defaults to the saved streaming quality (the
// webPlayerStream helper in subsonic.go shares the conversion planner
// with the Subsonic endpoint); "original" or unreadable preferences
// stream the pristine file byte-for-byte as before. A client that
// cannot decode the default container may request a compatible format
// explicitly (capability negotiation); the params are validated and
// clamped before they reach the planner.

// On-the-fly conversion output has no known length and is not
// range-seekable.

// legacy_token_configured (RS-0018) surfaces the legacy shared token —
// a full-rights god credential — so the administrator can discover it
// and delete it. TokenHint is populated only when the shared token
// exists in the secret store, so its presence is exactly that signal;
// the remaining fields mirror MusicServerStatus unchanged.

// musicServerUserBody carries the editable fields of one music server account.
// Every role is a pointer so an omitted field keeps the stored value.

// Optional quality overrides: an omitted field keeps the stored value;
// an explicit "" clears the override so the account follows global.

func (b musicServerUserBody) input() music.MusicServerUserInput {
	return music.MusicServerUserInput{
		Username:          b.Username,
		Email:             b.Email,
		Password:          b.Password,
		ScrobblingEnabled: b.ScrobblingEnabled,
		AdminRole:         b.AdminRole,
		SettingsRole:      b.SettingsRole,
		DownloadRole:      b.DownloadRole,
		UploadRole:        b.UploadRole,
		PlaylistRole:      b.PlaylistRole,
		CoverArtRole:      b.CoverArtRole,
		ShareRole:         b.ShareRole,
		StreamQuality:     b.StreamQuality,
		DownloadProfile:   b.DownloadProfile,
	}
}

// musicServerUsers lists named accounts. Identity creation belongs to central
// Accounts; this legacy collection remains read-only.

// musicServerUser reads one account or edits its protocol roles. Identity
// deletion and credential changes belong to central Accounts.

// musicServerUserPassword issues a new generated password for one account.

// musicMusicServerUser resolves one account by ID using the list projection.

// musicArtistRefresh re-resolves one artist's provider-sourced metadata: the
// canonical MusicBrainz details, the verified artist image and the covers of
// the artist's catalog albums.

// musicAlbumRefresh re-resolves one album's cover art and, for a canonical
// release group, its title and year.

// musicArtistConsolidate merges duplicate artist rows and moves their files
// into the surviving artist's folder. It is the on-demand form of the startup
// sweep, so an owner does not need a restart to clear duplicates.

// musicLibraryMetadataRefresh runs one bounded batch of a library-wide
// metadata refresh. The response carries the next cursor until Done.

// A loose track usually has no known album, so an artist and title search
// is offered alongside the album search. It resolves the album through the
// recordings credited to that artist instead of guessing an album name.

func (s *Server) musicAlbumImport(w http.ResponseWriter, r *http.Request) {
	if !s.musicAvailable(w) {
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	var body struct {
		SourcePath string `json:"source_path"`
		Root       string `json:"root"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.SourcePath) == "" {
		fail(w, 400, "invalid_music", "Choose a completed download folder below the downloads root.")
		return
	}
	root := strings.TrimSpace(body.Root)
	if root == "" {
		root = "Music"
	}
	job, err := s.music.StartImport(r.Context(), id, body.SourcePath, root)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 202, job)
}

func musicID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		fail(w, 400, "invalid_music", "Choose a valid music catalog ID.")
		return 0, false
	}
	return id, true
}

// musicProfiles serves GET and POST /api/v1/library/music/profiles. GET lists
// the builtin quality profiles followed by saved custom rows; POST creates a
// custom profile. Builtin profiles are code and can never be created here.

// Creation only: updates go through PUT /profiles/{id} so a posted ID
// can never silently rewrite an existing custom row.

// musicProfile serves PUT and DELETE /api/v1/library/music/profiles/{id} for
// custom quality profiles. Both actions fail closed through the music service
// when the ID is missing or names a builtin profile.

// musicConversions serves GET /api/v1/library/music/conversions?page=.

// musicConversionAction serves POST /api/v1/library/music/conversions/{id}/
// {cancel|retry}. The action segment is allowlisted so an unknown verb is a
// plain 404 rather than a forwarded mutation.

// musicOptimizePreview serves POST /api/v1/library/music/optimize/preview.
// The dry run never writes files or enqueues jobs; file_ids is optional so the
// whole library can be previewed.

// musicOptimizeApply serves POST /api/v1/library/music/optimize/apply. This is
// the explicit administrator action behind the dry run: it enqueues bounded
// library conversion jobs and never replaces files on its own.

// musicCache serves GET and DELETE /api/v1/library/music/cache. The stats are
// re-keyed to snake_case for the shared frontend contract; Clear removes cache
// files only and never registered music content.

// musicFileExport serves GET /api/v1/library/music/files/{id}/export?profile=KEY.
// Profiles with the "original" codec stream the registered file directly with
// byte-range support. A converting profile serves a finished, self-contained
// audio file (metadata and artwork intact) from a validated library variant
// or a fresh conversion into an isolated temporary directory; the stream
// cache is never used because its encodes strip metadata. The route sits
// behind the same auth/CSRF middleware as every other music API; nothing in
// this handler weakens that.

// exportOpener is the optional finished-file export capability of the
// music service. The concrete music.Service always implements it; test
// doubles that predate finished-file exports keep the legacy
// playback-stream path below, so the MusicService interface and the
// existing handler tests stay unchanged.

// An on-the-fly conversion has no known length; stream it as it is
// produced. Cache hits and unconverted files take the ServeContent
// path below and keep byte-range support.

// A converting profile serves a finished, self-contained audio file with
// its metadata and artwork intact: either a validated library variant or
// a fresh metadata-preserving conversion into an isolated temporary
// directory. The stream cache is never used here because its encodes
// strip metadata with -map_metadata -1.

// Cleanup contract: Cleanup removes the export's temporary directory and
// must run only after File is closed (an open file cannot be removed on
// Windows), so Close is registered as the inner defer. Cleanup is
// idempotent and best-effort.

// exportOpener is implemented by music.Service for finished-file exports.
type exportOpener interface {
	OpenExportStream(context.Context, int64, music.QualityProfile) (music.ExportStream, error)
}

// exportAttachmentDisposition builds an RFC 6266/RFC 5987 attachment header
// for a download filename. It contains only the base file name, never a
// filesystem path: an ASCII-safe quoted filename always travels first, and
// when the name is not pure ASCII a UTF-8 filename* parameter carries the
// exact name percent-encoded per RFC 5987's attr-char rules.

// exportRFC5987Value percent-encodes a filename* parameter value exactly per
// RFC 5987: unreserved and attribute characters stay literal, every other
// character is UTF-8 encoded and percent-escaped byte by byte.

// exportFormat maps a profile codec to the requested-format value OpenPlayback
// understands. Empty means the profile already matched the source and the
// planner passes it through unchanged.
