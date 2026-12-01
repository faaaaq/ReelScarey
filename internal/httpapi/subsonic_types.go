package httpapi

import (
	"context"
	"encoding/xml"
	"net/http"
	"strconv"
	"strings"

	"github.com/faaaaq/ReelScarey/internal/music"
)

type subsonicError struct {
	Code    int    `xml:"code,attr" json:"code"`
	Message string `xml:"message,attr" json:"message"`
}

type subsonicLicense struct {
	Valid bool `xml:"valid,attr" json:"valid"`
}

type subsonicMusicFolder struct {
	ID   int    `xml:"id,attr" json:"id"`
	Name string `xml:"name,attr" json:"name"`
}

type subsonicMusicFolders struct {
	Folders []subsonicMusicFolder `xml:"musicFolder" json:"musicFolder"`
}

type subsonicArtist struct {
	ID         string `xml:"id,attr" json:"id"`
	Name       string `xml:"name,attr" json:"name"`
	AlbumCount int    `xml:"albumCount,attr" json:"albumCount"`
	CoverArt   string `xml:"coverArt,attr,omitempty" json:"coverArt,omitempty"`
	Starred    string `xml:"starred,attr,omitempty" json:"starred,omitempty"`
	UserRating int    `xml:"userRating,attr,omitempty" json:"userRating,omitempty"`
}

type subsonicIndex struct {
	Name    string           `xml:"name,attr" json:"name"`
	Artists []subsonicArtist `xml:"artist" json:"artist"`
}

type subsonicArtists struct {
	Indexes []subsonicIndex `xml:"index" json:"index"`
}

type subsonicIndexes struct {
	Indexes []subsonicIndex `xml:"index" json:"index"`
}

type subsonicArtistWithAlbums struct {
	subsonicArtist
	Album []subsonicAlbum `xml:"album" json:"album"`
}

type subsonicAlbum struct {
	ID         string         `xml:"id,attr" json:"id"`
	Name       string         `xml:"name,attr" json:"name"`
	Artist     string         `xml:"artist,attr" json:"artist"`
	ArtistID   string         `xml:"artistId,attr" json:"artistId"`
	CoverArt   string         `xml:"coverArt,attr,omitempty" json:"coverArt,omitempty"`
	SongCount  int            `xml:"songCount,attr" json:"songCount"`
	Duration   int            `xml:"duration,attr" json:"duration"`
	Year       *int           `xml:"year,attr,omitempty" json:"year,omitempty"`
	Created    string         `xml:"created,attr,omitempty" json:"created,omitempty"`
	Songs      []subsonicSong `xml:"song" json:"song,omitempty"`
	PlayCount  int            `xml:"playCount,attr" json:"playCount"`
	Played     string         `xml:"played,attr,omitempty" json:"played,omitempty"`
	Starred    string         `xml:"starred,attr,omitempty" json:"starred,omitempty"`
	UserRating int            `xml:"userRating,attr,omitempty" json:"userRating,omitempty"`
}

// subsonicSong is used both for the <song> element and for the <child> element
// inside a <directory>. A directory child that is an album sets IsDir and only
// the fields that make sense for a folder, so the numeric and media attributes
// carry omitempty to keep those entries clean.
type subsonicSong struct {
	ID          string `xml:"id,attr" json:"id"`
	Parent      string `xml:"parent,attr,omitempty" json:"parent,omitempty"`
	Title       string `xml:"title,attr" json:"title"`
	Album       string `xml:"album,attr,omitempty" json:"album,omitempty"`
	Artist      string `xml:"artist,attr,omitempty" json:"artist,omitempty"`
	Track       int    `xml:"track,attr,omitempty" json:"track,omitempty"`
	DiscNumber  int    `xml:"discNumber,attr,omitempty" json:"discNumber,omitempty"`
	Year        *int   `xml:"year,attr,omitempty" json:"year,omitempty"`
	Duration    int    `xml:"duration,attr,omitempty" json:"duration,omitempty"`
	Suffix      string `xml:"suffix,attr,omitempty" json:"suffix,omitempty"`
	ContentType string `xml:"contentType,attr,omitempty" json:"contentType,omitempty"`
	Size        int64  `xml:"size,attr,omitempty" json:"size,omitempty"`
	CoverArt    string `xml:"coverArt,attr,omitempty" json:"coverArt,omitempty"`
	IsDir       bool   `xml:"isDir,attr" json:"isDir"`
	SongCount   int    `xml:"songCount,attr,omitempty" json:"songCount,omitempty"`
	Starred     string `xml:"starred,attr,omitempty" json:"starred,omitempty"`
	UserRating  int    `xml:"userRating,attr,omitempty" json:"userRating,omitempty"`
	PlayCount   int    `xml:"playCount,attr,omitempty" json:"playCount,omitempty"`
	Played      string `xml:"played,attr,omitempty" json:"played,omitempty"`
	Username    string `xml:"username,attr,omitempty" json:"username,omitempty"`
	MinutesAgo  *int   `xml:"minutesAgo,attr,omitempty" json:"minutesAgo,omitempty"`
}

type subsonicDirectory struct {
	ID       string         `xml:"id,attr" json:"id"`
	Parent   string         `xml:"parent,attr,omitempty" json:"parent,omitempty"`
	Name     string         `xml:"name,attr" json:"name"`
	Children []subsonicSong `xml:"child" json:"child,omitempty"`
}

type subsonicAlbumList struct {
	Albums []subsonicAlbum `xml:"album" json:"album"`
}

type subsonicSearch struct {
	Artists []subsonicArtist `xml:"artist" json:"artist,omitempty"`
	Albums  []subsonicAlbum  `xml:"album" json:"album,omitempty"`
	Songs   []subsonicSong   `xml:"song" json:"song,omitempty"`
}

type subsonicSongs struct {
	Songs []subsonicSong `xml:"song" json:"song"`
}

type subsonicPlaylist struct {
	ID        string         `xml:"id,attr" json:"id"`
	Owner     string         `xml:"owner,attr" json:"owner"`
	Name      string         `xml:"name,attr" json:"name"`
	Comment   string         `xml:"comment,attr,omitempty" json:"comment,omitempty"`
	Public    bool           `xml:"public,attr" json:"public"`
	SongCount int            `xml:"songCount,attr" json:"songCount"`
	Duration  int            `xml:"duration,attr" json:"duration"`
	Created   string         `xml:"created,attr,omitempty" json:"created,omitempty"`
	Changed   string         `xml:"changed,attr,omitempty" json:"changed,omitempty"`
	Entry     []subsonicSong `xml:"entry" json:"entry,omitempty"`
}

type subsonicPlaylists struct {
	Playlists []subsonicPlaylist `xml:"playlist" json:"playlist,omitempty"`
}

type subsonicPlayQueue struct {
	Current   string         `xml:"current,attr,omitempty" json:"current,omitempty"`
	Position  int64          `xml:"position,attr,omitempty" json:"position,omitempty"`
	Username  string         `xml:"username,attr,omitempty" json:"username,omitempty"`
	Changed   string         `xml:"changed,attr,omitempty" json:"changed,omitempty"`
	ChangedBy string         `xml:"changedBy,attr,omitempty" json:"changedBy,omitempty"`
	Entry     []subsonicSong `xml:"entry" json:"entry,omitempty"`
}

type subsonicPlayQueueByIndex struct {
	CurrentIndex *int           `xml:"currentIndex,attr,omitempty" json:"currentIndex,omitempty"`
	Position     int64          `xml:"position,attr,omitempty" json:"position,omitempty"`
	Username     string         `xml:"username,attr,omitempty" json:"username,omitempty"`
	Changed      string         `xml:"changed,attr,omitempty" json:"changed,omitempty"`
	ChangedBy    string         `xml:"changedBy,attr,omitempty" json:"changedBy,omitempty"`
	Entry        []subsonicSong `xml:"entry" json:"entry,omitempty"`
}

type subsonicNowPlaying struct {
	Entry []subsonicSong `xml:"entry" json:"entry,omitempty"`
}

type subsonicStarred struct {
	Artists []subsonicArtist `xml:"artist" json:"artist,omitempty"`
	Albums  []subsonicAlbum  `xml:"album" json:"album,omitempty"`
	Songs   []subsonicSong   `xml:"song" json:"song,omitempty"`
}

type subsonicScanStatus struct {
	Scanning bool `xml:"scanning,attr" json:"scanning"`
	Count    int  `xml:"count,attr" json:"count"`
}

type subsonicArtistInfo struct {
	Biography      string           `xml:"biography,omitempty" json:"biography,omitempty"`
	MusicBrainzID  string           `xml:"musicBrainzId,omitempty" json:"musicBrainzId,omitempty"`
	SmallImageURL  string           `xml:"smallImageUrl,omitempty" json:"smallImageUrl,omitempty"`
	MediumImageURL string           `xml:"mediumImageUrl,omitempty" json:"mediumImageUrl,omitempty"`
	LargeImageURL  string           `xml:"largeImageUrl,omitempty" json:"largeImageUrl,omitempty"`
	SimilarArtist  []subsonicArtist `xml:"similarArtist" json:"similarArtist,omitempty"`
}

type subsonicAlbumInfo struct {
	Notes         string `xml:"notes,omitempty" json:"notes,omitempty"`
	MusicBrainzID string `xml:"musicBrainzId,omitempty" json:"musicBrainzId,omitempty"`
	SmallImageURL string `xml:"smallImageUrl,omitempty" json:"smallImageUrl,omitempty"`
}

type subsonicGenre struct {
	Name       string `xml:"name,attr" json:"name"`
	SongCount  int    `xml:"songCount,attr" json:"songCount"`
	AlbumCount int    `xml:"albumCount,attr" json:"albumCount"`
}

type subsonicGenres struct {
	Genres []subsonicGenre `xml:"genre" json:"genre,omitempty"`
}

type subsonicUser struct {
	Username          string `xml:"username,attr" json:"username"`
	Email             string `xml:"email,attr,omitempty" json:"email,omitempty"`
	ScrobblingEnabled bool   `xml:"scrobblingEnabled,attr" json:"scrobblingEnabled"`
	AdminRole         bool   `xml:"adminRole,attr" json:"adminRole"`
	SettingsRole      bool   `xml:"settingsRole,attr" json:"settingsRole"`
	DownloadRole      bool   `xml:"downloadRole,attr" json:"downloadRole"`
	UploadRole        bool   `xml:"uploadRole,attr" json:"uploadRole"`
	PlaylistRole      bool   `xml:"playlistRole,attr" json:"playlistRole"`
	CoverArtRole      bool   `xml:"coverArtRole,attr" json:"coverArtRole"`
	ShareRole         bool   `xml:"shareRole,attr" json:"shareRole"`
}

type subsonicLyrics struct {
	Artist string `xml:"artist,attr,omitempty" json:"artist,omitempty"`
	Title  string `xml:"title,attr,omitempty" json:"title,omitempty"`
}

type subsonicBookmarks struct {
	Bookmarks []any `xml:"bookmark" json:"bookmark,omitempty"`
}

type subsonicShares struct {
	Shares []any `xml:"share" json:"share,omitempty"`
}

type subsonicPodcasts struct {
	Channels []any `xml:"channel" json:"channel,omitempty"`
}

type subsonicInternetRadioStations struct {
	Stations []any `xml:"internetRadioStation" json:"internetRadioStation,omitempty"`
}

type subsonicChatMessages struct {
	Messages []any `xml:"chatMessage" json:"chatMessage,omitempty"`
}

type subsonicVideos struct {
	Videos []any `xml:"video" json:"video,omitempty"`
}

type subsonicLyricsList struct {
	StructuredLyrics []any `xml:"structuredLyrics" json:"structuredLyrics,omitempty"`
}

type subsonicOpenSubsonicExtension struct {
	Name     string `xml:"name,attr" json:"name"`
	Versions []int  `xml:"versions" json:"versions"`
}

type subsonicOpenSubsonicExtensions struct {
	Extensions []subsonicOpenSubsonicExtension `xml:"openSubsonicExtension" json:"openSubsonicExtension,omitempty"`
}

type subsonicResponse struct {
	XMLName       xml.Name `xml:"subsonic-response" json:"-"`
	Xmlns         string   `xml:"xmlns,attr,omitempty" json:"-"`
	Status        string   `xml:"status,attr" json:"status"`
	Version       string   `xml:"version,attr" json:"version"`
	Type          string   `xml:"type,attr,omitempty" json:"type,omitempty"`
	ServerVersion string   `xml:"serverVersion,attr,omitempty" json:"serverVersion,omitempty"`
	// OpenSubsonic must be true for any server implementing OpenSubsonic API v1.
	// Clients such as Arpeggi gate their whole sync/playback feature set on this
	// flag, so omitting it makes the server look like plain Subsonic 1.16.1.
	OpenSubsonic          bool                            `xml:"openSubsonic,attr" json:"openSubsonic"`
	Error                 *subsonicError                  `xml:"error,omitempty" json:"error,omitempty"`
	License               *subsonicLicense                `xml:"license,omitempty" json:"license,omitempty"`
	MusicFolders          *subsonicMusicFolders           `xml:"musicFolders,omitempty" json:"musicFolders,omitempty"`
	Artists               *subsonicArtists                `xml:"artists,omitempty" json:"artists,omitempty"`
	Indexes               *subsonicIndexes                `xml:"indexes,omitempty" json:"indexes,omitempty"`
	Artist                *subsonicArtistWithAlbums       `xml:"artist,omitempty" json:"artist,omitempty"`
	Album                 *subsonicAlbum                  `xml:"album,omitempty" json:"album,omitempty"`
	Directory             *subsonicDirectory              `xml:"directory,omitempty" json:"directory,omitempty"`
	AlbumList             *subsonicAlbumList              `xml:"albumList,omitempty" json:"albumList,omitempty"`
	AlbumList2            *subsonicAlbumList              `xml:"albumList2,omitempty" json:"albumList2,omitempty"`
	Song                  *subsonicSong                   `xml:"song,omitempty" json:"song,omitempty"`
	SearchResult2         *subsonicSearch                 `xml:"searchResult2,omitempty" json:"searchResult2,omitempty"`
	SearchResult3         *subsonicSearch                 `xml:"searchResult3,omitempty" json:"searchResult3,omitempty"`
	RandomSongs           *subsonicSongs                  `xml:"randomSongs,omitempty" json:"randomSongs,omitempty"`
	Songs                 *subsonicSongs                  `xml:"songs,omitempty" json:"songs,omitempty"`
	SongsByGenre          *subsonicSongs                  `xml:"songsByGenre,omitempty" json:"songsByGenre,omitempty"`
	TopSongs              *subsonicSongs                  `xml:"topSongs,omitempty" json:"topSongs,omitempty"`
	SimilarSongs          *subsonicSongs                  `xml:"similarSongs,omitempty" json:"similarSongs,omitempty"`
	SimilarSongs2         *subsonicSongs                  `xml:"similarSongs2,omitempty" json:"similarSongs2,omitempty"`
	Playlists             *subsonicPlaylists              `xml:"playlists,omitempty" json:"playlists,omitempty"`
	Playlist              *subsonicPlaylist               `xml:"playlist,omitempty" json:"playlist,omitempty"`
	PlayQueue             *subsonicPlayQueue              `xml:"playQueue,omitempty" json:"playQueue,omitempty"`
	PlayQueueByIndex      *subsonicPlayQueueByIndex       `xml:"playQueueByIndex,omitempty" json:"playQueueByIndex,omitempty"`
	NowPlaying            *subsonicNowPlaying             `xml:"nowPlaying,omitempty" json:"nowPlaying,omitempty"`
	Starred               *subsonicStarred                `xml:"starred,omitempty" json:"starred,omitempty"`
	Starred2              *subsonicStarred                `xml:"starred2,omitempty" json:"starred2,omitempty"`
	ScanStatus            *subsonicScanStatus             `xml:"scanStatus,omitempty" json:"scanStatus,omitempty"`
	ArtistInfo            *subsonicArtistInfo             `xml:"artistInfo,omitempty" json:"artistInfo,omitempty"`
	ArtistInfo2           *subsonicArtistInfo             `xml:"artistInfo2,omitempty" json:"artistInfo2,omitempty"`
	AlbumInfo             *subsonicAlbumInfo              `xml:"albumInfo,omitempty" json:"albumInfo,omitempty"`
	AlbumInfo2            *subsonicAlbumInfo              `xml:"albumInfo2,omitempty" json:"albumInfo2,omitempty"`
	Genres                *subsonicGenres                 `xml:"genres,omitempty" json:"genres,omitempty"`
	User                  *subsonicUser                   `xml:"user,omitempty" json:"user,omitempty"`
	Lyrics                *subsonicLyrics                 `xml:"lyrics,omitempty" json:"lyrics,omitempty"`
	LyricsList            *subsonicLyricsList             `xml:"lyricsList,omitempty" json:"lyricsList,omitempty"`
	Bookmarks             *subsonicBookmarks              `xml:"bookmarks,omitempty" json:"bookmarks,omitempty"`
	Shares                *subsonicShares                 `xml:"shares,omitempty" json:"shares,omitempty"`
	Podcasts              *subsonicPodcasts               `xml:"podcasts,omitempty" json:"podcasts,omitempty"`
	InternetRadioStations *subsonicInternetRadioStations  `xml:"internetRadioStations,omitempty" json:"internetRadioStations,omitempty"`
	ChatMessages          *subsonicChatMessages           `xml:"chatMessages,omitempty" json:"chatMessages,omitempty"`
	Videos                *subsonicVideos                 `xml:"videos,omitempty" json:"videos,omitempty"`
	OpenSubsonicExtension *subsonicOpenSubsonicExtensions `xml:"openSubsonicExtensions,omitempty" json:"openSubsonicExtensions,omitempty"`
}

// subsonicUserKey carries the account resolved during authentication into the
// individual Subsonic handlers, which only receive the request.
type subsonicUserKey struct{}

// musicPreferencesService is satisfied by *music.Service and by the test
// fakes. Asserting it locally keeps streaming quality independent of the
// MusicService interface in server.go (same pattern as music_automation.go).
type musicPreferencesService interface {
	GetPreferences(context.Context) (music.MusicPreferences, error)
}

func (s *Server) subsonicArtists(w http.ResponseWriter, r *http.Request) {
	indexes, err := s.subsonicArtistGroups(r)
	if err != nil {
		writeSubsonic(w, r, subsonicFailure(s.version, 0, "Could not read artists."))
		return
	}
	out := subsonicResponseFor(s.version)
	out.Artists = &subsonicArtists{Indexes: indexes}
	writeSubsonic(w, r, out)
}

func (s *Server) subsonicIndexes(w http.ResponseWriter, r *http.Request) {
	indexes, err := s.subsonicArtistGroups(r)
	if err != nil {
		writeSubsonic(w, r, subsonicFailure(s.version, 0, "Could not read artists."))
		return
	}
	out := subsonicResponseFor(s.version)
	out.Indexes = &subsonicIndexes{Indexes: indexes}
	writeSubsonic(w, r, out)
}

func (s *Server) subsonicArtist(w http.ResponseWriter, r *http.Request) {
	id, ok := subsonicRequestID(r, subsonicArtistPrefix)
	if !ok {
		writeSubsonic(w, r, subsonicFailure(s.version, 0, "A valid artist ID is required."))
		return
	}
	details, err := s.music.Artist(r.Context(), id)
	if err != nil {
		writeSubsonic(w, r, subsonicFailure(s.version, 70, "Artist not found."))
		return
	}
	out := subsonicResponseFor(s.version)
	d := s.playbackDecoration(r)
	artist := d.artist(subsonicArtistFrom(details.Artist))
	withAlbums := &subsonicArtistWithAlbums{subsonicArtist: artist, Album: []subsonicAlbum{}}
	for _, album := range details.Albums {
		withAlbums.Album = append(withAlbums.Album, d.album(subsonicAlbumFrom(album)))
	}
	out.Artist = withAlbums
	writeSubsonic(w, r, out)
}

func (s *Server) subsonicArtistInfo(w http.ResponseWriter, r *http.Request) {
	out := subsonicResponseFor(s.version)
	info := &subsonicArtistInfo{SimilarArtist: []subsonicArtist{}}
	if id, ok := subsonicRequestID(r, subsonicArtistPrefix); ok {
		if details, err := s.music.Artist(r.Context(), id); err == nil {
			info.MusicBrainzID = details.Artist.MusicBrainzID
			info.Biography = details.Artist.Overview
		}
	}
	if subsonicAction(r) == "getartistinfo" {
		out.ArtistInfo = info
	} else {
		out.ArtistInfo2 = info
	}
	writeSubsonic(w, r, out)
}

func (s *Server) subsonicAlbum(w http.ResponseWriter, r *http.Request) {
	id, ok := subsonicRequestID(r, subsonicAlbumPrefix)
	if !ok {
		writeSubsonic(w, r, subsonicFailure(s.version, 0, "A valid album ID is required."))
		return
	}
	album, err := s.music.ServerAlbum(r.Context(), id)
	if err != nil {
		writeSubsonic(w, r, subsonicFailure(s.version, 70, "Album not found."))
		return
	}
	d := s.playbackDecoration(r)
	entry := d.album(subsonicAlbumFrom(album.Album))
	entry.Songs = []subsonicSong{}
	if songs, err := s.music.ServerAlbumSongs(r.Context(), id); err == nil {
		for _, song := range songs {
			entry.Songs = append(entry.Songs, subsonicSongFrom(song))
		}
	} else {

		for _, track := range album.Tracks {
			if track.FileID == nil {
				continue
			}
			entry.Songs = append(entry.Songs, subsonicSong{
				ID:         subsonicSongID(*track.FileID),
				Parent:     subsonicAlbumID(album.Album.ID),
				Title:      track.Title,
				Album:      album.Album.Title,
				Artist:     album.Album.ArtistName,
				Track:      track.Number,
				DiscNumber: track.Disc,
				Year:       album.Album.Year,
				Duration:   track.DurationMS / 1000,
				CoverArt:   subsonicAlbumID(album.Album.ID),
			})
		}
	}
	for i := range entry.Songs {
		entry.Songs[i] = d.song(entry.Songs[i])
	}
	entry.SongCount = len(entry.Songs)

	entry.Duration = 0
	for _, song := range entry.Songs {
		entry.Duration += song.Duration
	}
	out := subsonicResponseFor(s.version)
	out.Album = &entry
	writeSubsonic(w, r, out)
}

// subsonicDirectory serves getMusicDirectory. An "ar" id browses an artist's
// albums; an "al" id browses an album's songs; the music-folder id browses all
// artists. Distinct prefixes keep those three cases from colliding.
func (s *Server) subsonicDirectory(w http.ResponseWriter, r *http.Request) {
	raw := strings.TrimSpace(r.URL.Query().Get("id"))

	if raw != strconv.Itoa(subsonicFolderID) && !strings.EqualFold(raw, "root") {
		_, artist := subsonicParseID(raw, subsonicArtistPrefix)
		_, album := subsonicParseID(raw, subsonicAlbumPrefix)
		if !artist && !album {
			if value, err := strconv.ParseInt(raw, 10, 64); err == nil && value > 0 {
				if _, err := s.music.Artist(r.Context(), value); err == nil {
					raw = subsonicArtistID(value)
				} else if _, err := s.music.ServerAlbum(r.Context(), value); err == nil {
					raw = subsonicAlbumID(value)
				}
			}
		}
	}
	if id, ok := subsonicParseID(raw, subsonicArtistPrefix); ok {
		details, err := s.music.Artist(r.Context(), id)
		if err != nil {
			writeSubsonic(w, r, subsonicFailure(s.version, 70, "Directory not found."))
			return
		}
		d := s.playbackDecoration(r)
		dir := &subsonicDirectory{ID: raw, Parent: strconv.Itoa(subsonicFolderID), Name: details.Artist.Name, Children: []subsonicSong{}}
		for _, album := range details.Albums {
			dir.Children = append(dir.Children, subsonicAlbumChild(album, subsonicArtistID(details.Artist.ID)))
		}
		for i := range dir.Children {
			dir.Children[i] = d.child(dir.Children[i])
		}
		out := subsonicResponseFor(s.version)
		out.Directory = dir
		writeSubsonic(w, r, out)
		return
	}
	if id, ok := subsonicParseID(raw, subsonicAlbumPrefix); ok {
		album, err := s.music.ServerAlbum(r.Context(), id)
		if err != nil {
			writeSubsonic(w, r, subsonicFailure(s.version, 70, "Directory not found."))
			return
		}
		d := s.playbackDecoration(r)
		dir := &subsonicDirectory{ID: raw, Parent: subsonicArtistID(album.Album.ArtistID), Name: album.Album.Title, Children: []subsonicSong{}}
		if songs, err := s.music.ServerAlbumSongs(r.Context(), id); err == nil {
			for _, song := range songs {
				dir.Children = append(dir.Children, subsonicSongFrom(song))
			}
		}
		for i := range dir.Children {
			dir.Children[i] = d.song(dir.Children[i])
		}
		out := subsonicResponseFor(s.version)
		out.Directory = dir
		writeSubsonic(w, r, out)
		return
	}
	if raw == strconv.Itoa(subsonicFolderID) || strings.EqualFold(raw, "root") {
		dir := &subsonicDirectory{ID: strconv.Itoa(subsonicFolderID), Name: subsonicFolderName, Children: []subsonicSong{}}
		if indexes, err := s.subsonicArtistGroups(r); err == nil {
			for _, index := range indexes {
				for _, artist := range index.Artists {
					dir.Children = append(dir.Children, subsonicSong{ID: artist.ID, Parent: dir.ID, Title: artist.Name, Artist: artist.Name, IsDir: true, Starred: artist.Starred, UserRating: artist.UserRating})
				}
			}
		}
		out := subsonicResponseFor(s.version)
		out.Directory = dir
		writeSubsonic(w, r, out)
		return
	}
	writeSubsonic(w, r, subsonicFailure(s.version, 0, "A valid directory ID is required."))
}

func (s *Server) subsonicAlbumInfo(w http.ResponseWriter, r *http.Request) {
	out := subsonicResponseFor(s.version)
	info := &subsonicAlbumInfo{}
	if id, ok := subsonicRequestID(r, subsonicAlbumPrefix); ok {
		if album, err := s.music.ServerAlbum(r.Context(), id); err == nil {
			info.MusicBrainzID = album.Album.MusicBrainzID
		}
	}
	if subsonicAction(r) == "getalbuminfo" {
		out.AlbumInfo = info
	} else {
		out.AlbumInfo2 = info
	}
	writeSubsonic(w, r, out)
}

func (s *Server) subsonicAlbumList(w http.ResponseWriter, r *http.Request, second bool) {
	size := subsonicCount(r, "size", 50, 500)
	offset := subsonicCount(r, "offset", 0, subsonicAllSongsOffsetCap)
	out := subsonicResponseFor(s.version)
	if albums, handled, err := s.subsonicStatefulAlbums(r, size, offset); handled {
		if err != nil {
			subsonicStateError(w, r, err)
			return
		}
		list := &subsonicAlbumList{Albums: albums}
		if second {
			out.AlbumList2 = list
		} else {
			out.AlbumList = list
		}
		writeSubsonic(w, r, out)
		return
	}
	order := "alphabeticalByName"
	switch r.URL.Query().Get("type") {
	case "newest":
		order = "newest"
	case "byYear":
		order = "byYear"
	case "alphabeticalByArtist":
		order = "alphabeticalByArtist"
	case "random":
		order = "random"
	}
	albums, err := s.music.ServerAlbums(r.Context(), order, size, offset)
	if err != nil {
		writeSubsonic(w, r, subsonicFailure(s.version, 0, "Could not read albums."))
		return
	}
	list := &subsonicAlbumList{Albums: []subsonicAlbum{}}
	for _, album := range albums {
		list.Albums = append(list.Albums, subsonicAlbumFrom(album))
	}
	s.decorateSubsonicAlbums(r, list.Albums)
	if second {
		out.AlbumList2 = list
	} else {
		out.AlbumList = list
	}
	writeSubsonic(w, r, out)
}

func (s *Server) subsonicSong(w http.ResponseWriter, r *http.Request) {
	id, ok := subsonicRequestID(r, subsonicSongPrefix)
	if !ok {
		writeSubsonic(w, r, subsonicFailure(s.version, 0, "A valid song ID is required."))
		return
	}
	song, err := s.music.ServerSong(r.Context(), id)
	if err != nil {
		writeSubsonic(w, r, subsonicFailure(s.version, 70, "Song not found."))
		return
	}
	entry := s.playbackDecoration(r).song(subsonicSongFrom(song))
	out := subsonicResponseFor(s.version)
	out.Song = &entry
	writeSubsonic(w, r, out)
}

func (s *Server) subsonicSearch(w http.ResponseWriter, r *http.Request, third bool) {
	query := strings.TrimSpace(r.URL.Query().Get("query"))
	if query == "" {
		writeSubsonic(w, r, subsonicFailure(s.version, 0, "A search query is required."))
		return
	}
	songCount := subsonicCount(r, "songCount", 50, 500)
	albumCount := subsonicCount(r, "albumCount", 20, 200)
	out := subsonicResponseFor(s.version)
	result := &subsonicSearch{Artists: []subsonicArtist{}, Albums: []subsonicAlbum{}, Songs: []subsonicSong{}}
	if artists, err := s.music.ListArtists(r.Context(), query, 1); err == nil {
		for _, artist := range artists.Items {
			result.Artists = append(result.Artists, subsonicArtistFrom(artist))
		}
	}
	if albums, err := s.music.ServerSearchAlbums(r.Context(), query, albumCount); err == nil {
		for _, album := range albums {
			result.Albums = append(result.Albums, subsonicAlbumFrom(album))
		}
	}
	if songs, err := s.music.ServerSongs(r.Context(), query, songCount); err == nil {
		for _, song := range songs {
			result.Songs = append(result.Songs, subsonicSongFrom(song))
		}
	}
	d := s.playbackDecoration(r)
	for i := range result.Artists {
		result.Artists[i] = d.artist(result.Artists[i])
	}
	for i := range result.Albums {
		result.Albums[i] = d.album(result.Albums[i])
	}
	for i := range result.Songs {
		result.Songs[i] = d.song(result.Songs[i])
	}
	if third {
		out.SearchResult3 = result
	} else {
		out.SearchResult2 = result
	}
	writeSubsonic(w, r, out)
}

func (s *Server) subsonicScanStatus(w http.ResponseWriter, r *http.Request) {
	count := 0
	if value, err := s.music.ServerSongCount(r.Context()); err == nil {
		count = value
	}
	out := subsonicResponseFor(s.version)
	out.ScanStatus = &subsonicScanStatus{Scanning: false, Count: count}
	writeSubsonic(w, r, out)
}

func (s *Server) subsonicPlaylists(w http.ResponseWriter, r *http.Request) {
	out := subsonicResponseFor(s.version)
	out.Playlists = &subsonicPlaylists{Playlists: []subsonicPlaylist{}}
	writeSubsonic(w, r, out)
}

func (s *Server) subsonicPlaylist(w http.ResponseWriter, r *http.Request) {
	raw := strings.TrimSpace(r.URL.Query().Get("id"))
	out := subsonicResponseFor(s.version)
	out.Playlist = &subsonicPlaylist{ID: raw, Name: "Playlist", Entry: []subsonicSong{}}
	writeSubsonic(w, r, out)
}

func (s *Server) subsonicStarred(w http.ResponseWriter, r *http.Request, second bool) {
	out := subsonicResponseFor(s.version)
	starred := &subsonicStarred{Artists: []subsonicArtist{}, Albums: []subsonicAlbum{}, Songs: []subsonicSong{}}
	if second {
		out.Starred2 = starred
	} else {
		out.Starred = starred
	}
	writeSubsonic(w, r, out)
}

func (s *Server) subsonicUser(w http.ResponseWriter, r *http.Request) {
	username := subsonicUserParam(r)
	out := subsonicResponseFor(s.version)
	account := subsonicRequestUser(r)
	if !account.Anonymous() && account.Username != "" {
		username = account.Username
	}

	out.User = &subsonicUser{
		Username:          username,
		Email:             account.Email,
		ScrobblingEnabled: account.ScrobblingEnabled,
		AdminRole:         account.AdminRole,
		SettingsRole:      account.CanSettings(),
		DownloadRole:      account.CanDownload(),
		UploadRole:        account.CanUpload(),
		PlaylistRole:      account.CanPlaylist(),
		CoverArtRole:      account.CanCoverArt(),
		ShareRole:         account.CanShare(),
	}
	writeSubsonic(w, r, out)
}
