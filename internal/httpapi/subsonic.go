package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/faaaaq/ReelScarey/internal/music"
)

const (
	subsonicVersion = "1.16.1"
	subsonicType    = "ReelScarey"

	// Subsonic identifiers are opaque strings that clients echo back verbatim.
	// Artists, albums and songs live in separate catalog tables but share one
	// integer space, so a bare number is ambiguous: artist 14 and album 14 are
	// different rows. Each namespace gets its own prefix so an id is never
	// interpreted as the wrong kind of object.
	subsonicArtistPrefix = "ar"
	subsonicAlbumPrefix  = "al"
	subsonicSongPrefix   = "tr"

	// The single music folder exposed to clients. ReelScarey has one library
	// root, so the Subsonic folder id is fixed.
	subsonicFolderID   = 1
	subsonicFolderName = "Music"

	// RS-0023: paged client syncs must not be able to scan past a bounded
	// offset. The getSongs offset is clamped against the catalog size, so the
	// 1,000,000 cap only ever materializes as a bounded scan; getAlbumList2
	// offsets feed SQL OFFSET directly and share the same bound.
	subsonicAllSongsOffsetCap = 1000000
)

// subsonicSong is used both for the <song> element and for the <child> element
// inside a <directory>. A directory child that is an album sets IsDir and only
// the fields that make sense for a folder, so the numeric and media attributes
// carry omitempty to keep those entries clean.

// subsonicSupportedExtensions lists the OpenSubsonic extensions this server
// actually implements. Every entry must correspond to working behaviour, so
// the list stays deliberately short:
//
//   - transcodeOffset: the stream endpoint honours ?timeOffset= and seeks the
//     ffmpeg transcode (see music.transcodeArgs / OpenPlayback).
//   - topSongsByArtistId: getTopSongs accepts ?id= with an artist id and scopes
//     songs to that artist (see Server.subsonicTopSongs).
//
// Do not add extensions for actions that only return an empty or inert
// payload, such as songLyrics, formPost or playbackReport.
func subsonicSupportedExtensions() []subsonicOpenSubsonicExtension {
	return []subsonicOpenSubsonicExtension{
		{Name: "transcodeOffset", Versions: []int{1}},
		{Name: "topSongsByArtistId", Versions: []int{1}},
		{Name: "indexBasedQueue", Versions: []int{1}},
	}
}

// OpenSubsonic must be true for any server implementing OpenSubsonic API v1.
// Clients such as Arpeggi gate their whole sync/playback feature set on this
// flag, so omitting it makes the server look like plain Subsonic 1.16.1.

func subsonicResponseFor(version string) subsonicResponse {
	return subsonicResponse{
		Xmlns:         "http://subsonic.org/restapi",
		Status:        "ok",
		Version:       subsonicVersion,
		Type:          subsonicType,
		ServerVersion: version,
		OpenSubsonic:  true,
	}
}

func subsonicFailure(version string, code int, message string) subsonicResponse {
	out := subsonicResponseFor(version)
	out.Status = "failed"
	out.Error = &subsonicError{Code: code, Message: message}
	return out
}

func writeSubsonic(w http.ResponseWriter, r *http.Request, response subsonicResponse) {
	if strings.EqualFold(r.URL.Query().Get("f"), "json") || strings.EqualFold(r.URL.Query().Get("format"), "json") {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{"subsonic-response": response})
		return
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(xml.Header))
	_ = xml.NewEncoder(w).Encode(response)
}

func subsonicAction(r *http.Request) string {
	action := strings.TrimPrefix(r.URL.Path, "/rest/")
	return strings.ToLower(strings.TrimSuffix(action, ".view"))
}

// subsonicUserKey carries the account resolved during authentication into the
// individual Subsonic handlers, which only receive the request.

func withSubsonicUser(ctx context.Context, user music.MusicServerUser) context.Context {
	return context.WithValue(ctx, subsonicUserKey{}, user)
}

// subsonicRequestUser returns the account that authenticated this request. A
// missing context key yields the zero value, which is deliberately
// unprivileged (every Can*() is false), so a handler that somehow runs outside
// s.subsonic fails closed instead of silently acting with full rights. The
// legacy shared token resolves to music.LegacyMusicServerUser, an explicit
// sentinel with full roles, never to the zero value.
func subsonicRequestUser(r *http.Request) music.MusicServerUser {
	user, _ := r.Context().Value(subsonicUserKey{}).(music.MusicServerUser)
	return user
}

// subsonicDenied answers an action the account is not permitted to perform.
func (s *Server) subsonicDenied(w http.ResponseWriter, r *http.Request) {
	writeSubsonic(w, r, subsonicFailure(s.version, 50, "The user is not authorized for this operation."))
}

// musicPreferencesService is satisfied by *music.Service and by the test
// fakes. Asserting it locally keeps streaming quality independent of the
// MusicService interface in server.go (same pattern as music_automation.go).

// musicPreferenceReader accesses the concrete service through the narrow
// local interface above.
func (s *Server) musicPreferenceReader() (musicPreferencesService, bool) {
	if s.music == nil {
		return nil, false
	}
	svc, ok := s.music.(musicPreferencesService)
	return svc, ok
}

// globalStreamingQuality reads the saved global streaming quality preference.
// A missing concrete service or an unreadable preference row must never fail
// a stream, so the built-in default quality applies instead.
func (s *Server) globalStreamingQuality(ctx context.Context) string {
	svc, ok := s.musicPreferenceReader()
	if !ok {
		return music.DefaultStreamingQuality
	}
	prefs, err := svc.GetPreferences(ctx)
	if err != nil {
		return music.DefaultStreamingQuality
	}
	return prefs.StreamingQuality
}

// webPlayerStream opens one registered audio file for the browser player. The
// saved global streaming quality is the default conversion target. Explicit
// format/rate parameters win; original quality still uses the common planner
// so playable files remain direct and incompatible containers convert honestly.
func (s *Server) webPlayerStream(ctx context.Context, id int64, explicitFormat string, explicitRate, timeOffset int, mp3Compatibility bool) (music.PlaybackStream, error) {
	// An explicit format or a rate-only cap takes precedence over saved quality.
	if explicitFormat != "" || explicitRate > 0 {
		return s.music.OpenPlayback(ctx, id, explicitFormat, explicitRate, timeOffset)
	}
	quality := "original"
	if svc, ok := s.musicPreferenceReader(); ok {
		prefs, err := svc.GetPreferences(ctx)
		if err == nil {
			quality = strings.ToLower(strings.TrimSpace(prefs.StreamingQuality))
		}
	}
	format, rate := music.StreamingQualityParams(quality)
	if mp3Compatibility {
		format = "mp3"
		if rate == 0 {
			rate = 192
		}
	}
	// Original-quality playback still uses the common planner: playable files
	// remain byte-for-byte direct, incompatible containers and active seeks get
	// the same honest compatibility conversion as Subsonic clients.
	return s.music.OpenPlayback(ctx, id, format, rate, timeOffset)
}

// clampStreamBitRate parses a client-supplied stream bitrate, falling back to
// the planner default (0) for absent or invalid values.
func clampStreamBitRate(value string) int {
	n, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || n <= 0 {
		return 0
	}
	if n > 320 {
		return 320
	}
	return n
}

func (s *Server) subsonic(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		writeSubsonic(w, r, subsonicFailure(s.version, 0, "The music catalog is unavailable."))
		return
	}
	user, ok, err := s.music.AuthenticateMusicServer(r.Context(), r.URL.Query().Get("u"), r.URL.Query().Get("p"), r.URL.Query().Get("t"), r.URL.Query().Get("s"))
	if err != nil {
		s.logger.Error("music server authentication failed", "error", err)
		writeSubsonic(w, r, subsonicFailure(s.version, 0, "The music server could not verify this request."))
		return
	}
	if !ok {
		// Password attempts over /rest/ arrive unthrottled from clients, so
		// failed authentications are limited per source address like the
		// compatibility API keys.
		ip, _, splitErr := net.SplitHostPort(r.RemoteAddr)
		if splitErr != nil {
			ip = r.RemoteAddr
		}
		if !s.compatLimitedIP(&s.subsonicAttempts, ip) {
			writeSubsonic(w, r, subsonicFailure(s.version, 50, "Too many failed sign-in attempts. Wait a minute and try again."))
			return
		}
		writeSubsonic(w, r, subsonicFailure(s.version, 40, "Wrong username or password."))
		return
	}
	r = r.WithContext(withSubsonicUser(r.Context(), user))
	action := subsonicAction(r)
	if action == "" || strings.Contains(action, "/") {
		writeSubsonic(w, r, subsonicFailure(s.version, 0, "Unknown Subsonic action."))
		return
	}
	switch action {
	case "ping":
		writeSubsonic(w, r, subsonicResponseFor(s.version))
	case "getlicense":
		out := subsonicResponseFor(s.version)
		out.License = &subsonicLicense{Valid: true}
		writeSubsonic(w, r, out)
	case "getmusicfolders":
		out := subsonicResponseFor(s.version)
		out.MusicFolders = &subsonicMusicFolders{Folders: []subsonicMusicFolder{{ID: subsonicFolderID, Name: subsonicFolderName}}}
		writeSubsonic(w, r, out)
	case "getopensubsonicextensions":
		out := subsonicResponseFor(s.version)
		out.OpenSubsonicExtension = &subsonicOpenSubsonicExtensions{Extensions: subsonicSupportedExtensions()}
		writeSubsonic(w, r, out)
	case "getartists":
		s.subsonicArtists(w, r)
	case "getindexes":
		s.subsonicIndexes(w, r)
	case "getartist":
		s.subsonicArtist(w, r)
	case "getartistinfo", "getartistinfo2":
		s.subsonicArtistInfo(w, r)
	case "getalbum":
		s.subsonicAlbum(w, r)
	case "getmusicdirectory":
		s.subsonicDirectory(w, r)
	case "getalbumlist":
		s.subsonicAlbumList(w, r, false)
	case "getalbumlist2":
		s.subsonicAlbumList(w, r, true)
	case "getalbuminfo", "getalbuminfo2":
		s.subsonicAlbumInfo(w, r)
	case "getsong":
		s.subsonicSong(w, r)
	case "search":
		s.subsonicSearch(w, r, false)
	case "search2":
		s.subsonicSearch(w, r, false)
	case "search3":
		s.subsonicSearch(w, r, true)
	case "getrandomsongs":
		s.subsonicRandomSongs(w, r)
	case "gettopsongs":
		s.subsonicTopSongs(w, r)
	case "getsimilarsongs", "getsimilarsongs2", "getsonicsimilartracks":
		s.subsonicSimilarSongs(w, r)
	case "getsongs":
		s.subsonicAllSongs(w, r)
	case "getsongsbygenre":
		s.subsonicSongsByGenre(w, r)
	case "stream", "download":
		if !user.CanDownload() {
			s.subsonicDenied(w, r)
			return
		}
		s.subsonicStream(w, r)
	case "getcoverart":
		if !user.CanCoverArt() {
			s.subsonicDenied(w, r)
			return
		}
		s.subsonicCoverArt(w, r)
	case "getavatar":
		if !user.CanCoverArt() {
			s.subsonicDenied(w, r)
			return
		}
		s.subsonicAvatar(w, r)
	case "getscanstatus":
		// A harmless read that Subsonic clients routinely poll during sync; any
		// authenticated account may see it.
		s.subsonicScanStatus(w, r)
	case "startscan":
		// Starting a scan is a settings-level operation (the equivalent
		// catalog-scan controls behind the session API are administrator-only),
		// so it requires the settings role like every other privileged case
		// above (RS-0018). The handler stays the honest no-op it already is:
		// it reports the current status and never starts a real scan.
		if !user.CanSettings() {
			s.subsonicDenied(w, r)
			return
		}
		s.subsonicScanStatus(w, r)
	case "getplaylists":
		if !user.CanPlaylist() {
			s.subsonicDenied(w, r)
			return
		}
		s.subsonicStatePlaylists(w, r)
	case "getplaylist":
		if !user.CanPlaylist() {
			s.subsonicDenied(w, r)
			return
		}
		s.subsonicStatePlaylist(w, r)
	case "getplayqueue", "getplayqueuebyindex":
		s.subsonicStateQueue(w, r)
	case "getnowplaying":
		s.subsonicStateNowPlaying(w, r)
	case "getstarred":
		s.subsonicStateStarred(w, r, false)
	case "getstarred2":
		s.subsonicStateStarred(w, r, true)
	case "getgenres":
		out := subsonicResponseFor(s.version)
		out.Genres = &subsonicGenres{Genres: []subsonicGenre{}}
		writeSubsonic(w, r, out)
	case "getuser":
		s.subsonicUser(w, r)
	case "getlyrics":
		out := subsonicResponseFor(s.version)
		out.Lyrics = &subsonicLyrics{}
		writeSubsonic(w, r, out)
	case "getlyricsbysongid":
		out := subsonicResponseFor(s.version)
		out.LyricsList = &subsonicLyricsList{StructuredLyrics: []any{}}
		writeSubsonic(w, r, out)
	case "getbookmarks":
		out := subsonicResponseFor(s.version)
		out.Bookmarks = &subsonicBookmarks{Bookmarks: []any{}}
		writeSubsonic(w, r, out)
	case "getshares":
		if !user.CanShare() {
			s.subsonicDenied(w, r)
			return
		}
		out := subsonicResponseFor(s.version)
		out.Shares = &subsonicShares{Shares: []any{}}
		writeSubsonic(w, r, out)
	case "getpodcasts", "getnewestpodcasts":
		// ReelScarey has no podcast support; report an empty list so clients
		// that probe getNewestPodcasts during sync do not treat the server as
		// misconfigured.
		out := subsonicResponseFor(s.version)
		out.Podcasts = &subsonicPodcasts{Channels: []any{}}
		writeSubsonic(w, r, out)
	case "getinternetradiostations":
		out := subsonicResponseFor(s.version)
		out.InternetRadioStations = &subsonicInternetRadioStations{Stations: []any{}}
		writeSubsonic(w, r, out)
	case "getchatmessages":
		out := subsonicResponseFor(s.version)
		out.ChatMessages = &subsonicChatMessages{Messages: []any{}}
		writeSubsonic(w, r, out)
	case "getvideos":
		out := subsonicResponseFor(s.version)
		out.Videos = &subsonicVideos{Videos: []any{}}
		writeSubsonic(w, r, out)
	case "createplaylist", "updateplaylist", "deleteplaylist":
		if !user.CanPlaylist() {
			s.subsonicDenied(w, r)
			return
		}
		s.subsonicStatePlaylistWrite(w, r)
	case "scrobble":
		s.subsonicStateScrobble(w, r)
	case "star":
		s.subsonicStateStar(w, r, true)
	case "unstar":
		s.subsonicStateStar(w, r, false)
	case "setrating":
		s.subsonicStateRating(w, r)
	case "saveplayqueue", "saveplayqueuebyindex":
		s.subsonicStateSaveQueue(w, r)
	default:
		writeSubsonic(w, r, subsonicFailure(s.version, 0, "This Subsonic action is not implemented."))
	}
}

// --- identifier helpers -----------------------------------------------------

func subsonicPrefixedID(prefix string, id int64) string {
	return prefix + strconv.FormatInt(id, 10)
}

func subsonicArtistID(id int64) string { return subsonicPrefixedID(subsonicArtistPrefix, id) }
func subsonicAlbumID(id int64) string  { return subsonicPrefixedID(subsonicAlbumPrefix, id) }
func subsonicSongID(id int64) string   { return subsonicPrefixedID(subsonicSongPrefix, id) }

func subsonicParseID(raw, prefix string) (int64, bool) {
	raw = strings.TrimSpace(raw)
	if len(raw) <= len(prefix) || !strings.EqualFold(raw[:len(prefix)], prefix) {
		return 0, false
	}
	value, err := strconv.ParseInt(raw[len(prefix):], 10, 64)
	return value, err == nil && value > 0
}

// subsonicRequestID reads ?id= and accepts either the given namespace prefix or
// a bare integer. Every id this server emits is prefixed, but clients such as
// Amperfy keep the id form they were given and echo it back; older syncs and
// hand-written URLs also use bare integers. The action itself selects the
// namespace, so a bare integer is unambiguous here.
func subsonicRequestID(r *http.Request, prefix string) (int64, bool) {
	if id, ok := subsonicParseID(r.URL.Query().Get("id"), prefix); ok {
		return id, true
	}
	value, err := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("id")), 10, 64)
	return value, err == nil && value > 0
}

// --- element builders -------------------------------------------------------

func subsonicAlbumFrom(album music.Album) subsonicAlbum {
	return subsonicAlbum{
		ID:        subsonicAlbumID(album.ID),
		Name:      album.Title,
		Artist:    album.ArtistName,
		ArtistID:  subsonicArtistID(album.ArtistID),
		CoverArt:  subsonicAlbumID(album.ID),
		SongCount: album.TrackCount,
		Duration:  album.DurationMS / 1000,
		Year:      album.Year,
		PlayCount: 0,
	}
}

func subsonicSongFrom(song music.ServerSong) subsonicSong {
	return subsonicSong{
		ID:          subsonicSongID(song.FileID),
		Parent:      subsonicAlbumID(song.AlbumID),
		Title:       song.Title,
		Album:       song.Album,
		Artist:      song.Artist,
		Track:       song.Track,
		DiscNumber:  song.Disc,
		Year:        song.Year,
		Duration:    song.DurationMS / 1000,
		Suffix:      strings.TrimPrefix(strings.ToLower(song.Suffix), "."),
		ContentType: song.ContentType,
		Size:        song.SizeBytes,
		CoverArt:    subsonicAlbumID(song.AlbumID),
	}
}

func subsonicArtistFrom(artist music.Artist) subsonicArtist {
	return subsonicArtist{ID: subsonicArtistID(artist.ID), Name: artist.Name, AlbumCount: artist.AlbumCount}
}

// subsonicAlbumChild renders an album as a directory entry (isDir) so an artist
// can be browsed with getMusicDirectory.
func subsonicAlbumChild(album music.Album, parent string) subsonicSong {
	return subsonicSong{
		ID:        subsonicAlbumID(album.ID),
		Parent:    parent,
		Title:     album.Title,
		Album:     album.Title,
		Artist:    album.ArtistName,
		Year:      album.Year,
		Duration:  album.DurationMS / 1000,
		CoverArt:  subsonicAlbumID(album.ID),
		IsDir:     true,
		SongCount: album.TrackCount,
	}
}

func subsonicArtistChild(artist music.Artist) subsonicSong {
	return subsonicSong{
		ID:     subsonicArtistID(artist.ID),
		Parent: strconv.Itoa(subsonicFolderID),
		Title:  artist.Name,
		Artist: artist.Name,
		IsDir:  true,
	}
}

// --- handlers ---------------------------------------------------------------

func (s *Server) subsonicArtistGroups(r *http.Request) ([]subsonicIndex, error) {
	groups := map[string][]subsonicArtist{}
	d := s.playbackDecoration(r)
	for page := 1; page <= 200; page++ {
		list, err := s.music.ListArtists(r.Context(), "", page)
		if err != nil {
			return nil, err
		}
		for _, artist := range list.Items {
			key := subsonicIndexName(artist.Name)
			groups[key] = append(groups[key], d.artist(subsonicArtistFrom(artist)))
		}
		if len(list.Items) < list.Limit || len(list.Items) == 0 || page*list.Limit >= list.Total {
			break
		}
	}
	indexes := []subsonicIndex{}
	for _, name := range sortedKeys(groups) {
		indexes = append(indexes, subsonicIndex{Name: name, Artists: groups[name]})
	}
	return indexes, nil
}

// Fall back to the catalog tracks when the file-backed view fails.

// Report the playable total rather than the catalog sum so the album
// duration matches the songs actually returned to the client.

// subsonicDirectory serves getMusicDirectory. An "ar" id browses an artist's
// albums; an "al" id browses an album's songs; the music-folder id browses all
// artists. Distinct prefixes keep those three cases from colliding.

// A bare integer is ambiguous here, so probe the catalog and adopt the
// namespace that actually exists before dispatching on the prefix below.
// The music-folder id and "root" are reserved and never probed.

// subsonicAllSongs serves getSongs: an alphabetical listing of the whole
// catalog with size/offset paging. Some clients use it instead of
// getAlbumList2 for the initial library sync.
func (s *Server) subsonicAllSongs(w http.ResponseWriter, r *http.Request) {
	size := subsonicCount(r, "size", 500, 500)
	offset := subsonicCount(r, "offset", 0, 1000000)
	// An empty query turns into a match-all LIKE pattern, so the existing
	// catalog search doubles as the full listing. The fetch bound is clamped
	// against the catalog size so a paged client can never materialize
	// size+offset rows beyond the catalog; an offset past the catalog end is
	// an honest empty page for paged clients, not an error.
	count, err := s.music.ServerSongCount(r.Context())
	if err != nil {
		writeSubsonic(w, r, subsonicFailure(s.version, 0, "Could not read songs."))
		return
	}
	if offset >= count {
		out := subsonicResponseFor(s.version)
		out.Songs = &subsonicSongs{Songs: []subsonicSong{}}
		writeSubsonic(w, r, out)
		return
	}
	limit := size + offset
	if limit > count {
		limit = count
	}
	songs, err := s.music.ServerSongs(r.Context(), "", limit)
	if err != nil {
		writeSubsonic(w, r, subsonicFailure(s.version, 0, "Could not read songs."))
		return
	}
	songs = songs[offset:]
	if len(songs) > size {
		songs = songs[:size]
	}
	out := subsonicResponseFor(s.version)
	list := &subsonicSongs{Songs: []subsonicSong{}}
	for _, song := range songs {
		list.Songs = append(list.Songs, subsonicSongFrom(song))
	}
	s.decorateSubsonicSongs(r, list.Songs)
	out.Songs = list
	writeSubsonic(w, r, out)
}

func (s *Server) subsonicRandomSongs(w http.ResponseWriter, r *http.Request) {
	size := subsonicCount(r, "size", 50, 500)
	songs, err := s.music.ServerRandomSongs(r.Context(), size)
	if err != nil {
		writeSubsonic(w, r, subsonicFailure(s.version, 0, "Could not read songs."))
		return
	}
	out := subsonicResponseFor(s.version)
	list := &subsonicSongs{Songs: []subsonicSong{}}
	for _, song := range songs {
		list.Songs = append(list.Songs, subsonicSongFrom(song))
	}
	s.decorateSubsonicSongs(r, list.Songs)
	out.RandomSongs = list
	writeSubsonic(w, r, out)
}

func (s *Server) subsonicTopSongs(w http.ResponseWriter, r *http.Request) {
	count := subsonicCount(r, "count", 50, 500)
	out := subsonicResponseFor(s.version)
	list := &subsonicSongs{Songs: []subsonicSong{}}
	// The topSongsByArtistId extension lets clients ask by artist id instead of
	// by artist name. Prefer the id when it is present and well formed: it is
	// exact, while the name path is a substring match.
	if strings.TrimSpace(r.URL.Query().Get("id")) != "" {
		if id, ok := subsonicRequestID(r, subsonicArtistPrefix); ok {
			if songs, err := s.music.ServerArtistSongs(r.Context(), id, count); err == nil {
				for _, song := range songs {
					list.Songs = append(list.Songs, subsonicSongFrom(song))
				}
			}
		}
	} else if artist := strings.TrimSpace(r.URL.Query().Get("artist")); artist != "" {
		if songs, err := s.music.ServerSongs(r.Context(), artist, count); err == nil {
			for _, song := range songs {
				list.Songs = append(list.Songs, subsonicSongFrom(song))
			}
		}
	}
	s.decorateSubsonicSongs(r, list.Songs)
	out.TopSongs = list
	writeSubsonic(w, r, out)
}

func (s *Server) subsonicSimilarSongs(w http.ResponseWriter, r *http.Request) {
	out := subsonicResponseFor(s.version)
	list := &subsonicSongs{Songs: []subsonicSong{}}
	if subsonicAction(r) == "getsimilarsongs" {
		out.SimilarSongs = list
	} else {
		out.SimilarSongs2 = list
	}
	writeSubsonic(w, r, out)
}

func (s *Server) subsonicSongsByGenre(w http.ResponseWriter, r *http.Request) {
	out := subsonicResponseFor(s.version)
	out.SongsByGenre = &subsonicSongs{Songs: []subsonicSong{}}
	writeSubsonic(w, r, out)
}

// Report the roles that actually govern this account. Scrobble requests
// are rejected for the legacy shared token and for an account whose
// scrobbling permission is off (see the scrobble case); a named account
// with the permission on records its plays under its own ID. The legacy
// shared token resolves to the sentinel account whose explicit full
// roles — including AdminRole — are reported honestly (NEW-E4), so
// existing clients never lose access and a client that gates admin UI on
// AdminRole sees the real state.

// subsonicUserParam resolves the acting account name. Subsonic requires ?u=
// for authentication, while getUser is specified to take ?username=. Accept
// both so the value always reflects the authenticated caller.
func subsonicUserParam(r *http.Request) string {
	if username := strings.TrimSpace(r.URL.Query().Get("username")); username != "" {
		return username
	}
	return strings.TrimSpace(r.URL.Query().Get("u"))
}

// subsonicAvatarPNG is a 1x1 transparent PNG. ReelScarey has no user avatars,
// but several clients request one and treat a missing image as an error.
var subsonicAvatarPNG = []byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
	0x89, 0x00, 0x00, 0x00, 0x0a, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
	0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae,
	0x42, 0x60, 0x82,
}

func (s *Server) subsonicAvatar(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(subsonicAvatarPNG)
}

func (s *Server) subsonicStream(w http.ResponseWriter, r *http.Request) {
	id, ok := subsonicRequestID(r, subsonicSongPrefix)
	if !ok {
		writeSubsonic(w, r, subsonicFailure(s.version, 0, "A valid song ID is required."))
		return
	}
	requested := strings.TrimSpace(r.URL.Query().Get("format"))
	maxBitRate := subsonicQueryInt(r, "maxBitRate")
	// Effective quality resolution: an explicit client parameter always wins
	// and is passed through unchanged. When the client sends neither format
	// nor maxBitRate, the per-server-account stream quality ('' = follow
	// global) then the global streaming quality preference choose the default
	// conversion target; the compatibility fallback for containers clients
	// cannot decode keeps working underneath.
	if requested == "" && maxBitRate == 0 {
		quality := music.ResolveStreamQuality(subsonicRequestUser(r).StreamQuality,
			s.globalStreamingQuality(r.Context()))
		requested, maxBitRate = music.StreamingQualityParams(quality)
	}
	// Convert when the client asked for another format or when the native
	// container is one the client cannot decode; the pristine file is streamed
	// byte-for-byte otherwise.
	started := time.Now()
	playback, err := s.music.OpenPlayback(r.Context(), id, requested,
		maxBitRate, subsonicQueryInt(r, "timeOffset"))
	if err != nil {
		// NEW-A1: an over-limit transcode request is not a missing song; it
		// gets an honest busy failure instead of the not-found code.
		var musicErr *music.Error
		if errors.As(err, &musicErr) {
			switch musicErr.Code {
			case "music_transcode_busy":
				w.Header().Set("Retry-After", "2")
				writeSubsonic(w, r, subsonicFailure(s.version, 50, "The server is at its concurrent conversion limit. Wait a moment and try again."))
			case "music_file_missing":
				writeSubsonic(w, r, subsonicFailure(s.version, 70, "Song file not found."))
			default:
				writeSubsonic(w, r, subsonicFailure(s.version, 0, musicErr.Message))
			}
			return
		}
		if errors.Is(err, sql.ErrNoRows) {
			writeSubsonic(w, r, subsonicFailure(s.version, 70, "Song file not found."))
			return
		}
		writeSubsonic(w, r, subsonicFailure(s.version, 0, "The song could not be opened for playback."))
		return
	}
	defer playback.Close()
	playbackDiagnosticHeaders(w, playback, started)
	w.Header().Set("Content-Type", playback.ContentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if playback.Body != nil {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Accept-Ranges", "none")
		if subsonicAction(r) == "download" {
			w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", playback.Name))
		} else {
			w.Header().Set("Content-Disposition", "inline")
		}
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, playback.Body)
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=3600")
	if subsonicAction(r) == "download" {
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", playback.Name))
	} else {
		w.Header().Set("Content-Disposition", "inline")
	}
	http.ServeContent(w, r, playback.Name, playback.ModTime, playback.File)
}

// subsonicQueryInt parses a bounded non-negative integer query parameter.
func subsonicQueryInt(r *http.Request, key string) int {
	value, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get(key)))
	if err != nil || value < 0 {
		return 0
	}
	return value
}

func (s *Server) subsonicCoverArt(w http.ResponseWriter, r *http.Request) {
	id, ok := subsonicRequestID(r, subsonicAlbumPrefix)
	if !ok {
		writeSubsonic(w, r, subsonicFailure(s.version, 0, "A valid cover ID is required."))
		return
	}
	art, err := s.music.AlbumImage(r.Context(), id)
	if err != nil {
		writeSubsonic(w, r, subsonicFailure(s.version, 70, "Cover art not found."))
		return
	}
	defer art.File.Close()
	w.Header().Set("Content-Type", art.ContentType)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, art.Name, art.ModTime, art.File)
}

func subsonicCount(r *http.Request, key string, fallback, maximum int) int {
	value, err := strconv.Atoi(r.URL.Query().Get(key))
	if err != nil || value < 1 {
		return fallback
	}
	if value > maximum {
		return maximum
	}
	return value
}

func subsonicIndexName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "#"
	}
	first := []rune(strings.ToUpper(name))[0]
	if first >= 'A' && first <= 'Z' {
		return string(first)
	}
	return "#"
}

func sortedKeys(groups map[string][]subsonicArtist) []string {
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i] == "#" {
			return false
		}
		if keys[j] == "#" {
			return true
		}
		return keys[i] < keys[j]
	})
	return keys
}
