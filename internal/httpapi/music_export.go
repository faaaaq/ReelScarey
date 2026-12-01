package httpapi

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/faaaaq/ReelScarey/internal/music"
)

// musicFileStream serves one registered audio file with Range support so the
// browser player can seek without downloading the whole track. The URL carries
// only the catalog file ID; the stored relative path is never exposed.
func (s *Server) musicFileStream(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}

	started := time.Now()
	playback, err := s.webPlayerStream(r.Context(), id,
		music.NormalizeStreamFormat(r.URL.Query().Get("format")),
		clampStreamBitRate(r.URL.Query().Get("maxBitRate")),
		subsonicQueryInt(r, "timeOffset"), r.URL.Query().Get("compat") == "mp3")
	if err != nil {
		s.musicError(w, err)
		return
	}
	defer playback.Close()
	if key, ok := browserMusicStreamKey(r, id); ok {
		s.musicStreams.put(key, browserMusicStreamInfo{
			Codec:         playback.Codec,
			BitrateKbps:   playback.BitrateKbps,
			Mode:          playback.Mode,
			RangeSeekable: playback.Body == nil,
		})
	}
	playbackDiagnosticHeaders(w, playback, started)
	w.Header().Set("Content-Type", playback.ContentType)
	w.Header().Set("Content-Disposition", "inline")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if playback.Body != nil {

		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Accept-Ranges", "none")
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, playback.Body)
		return
	}
	http.ServeContent(w, r, playback.Name, playback.ModTime, playback.File)
}

// musicFileExport serves GET /api/v1/library/music/files/{id}/export?profile=KEY.
// Profiles with the "original" codec stream the registered file directly with
// byte-range support. A converting profile serves a finished, self-contained
// audio file (metadata and artwork intact) from a validated library variant
// or a fresh conversion into an isolated temporary directory; the stream
// cache is never used because its encodes strip metadata. The route sits
// behind the same auth/CSRF middleware as every other music API; nothing in
// this handler weakens that.
func (s *Server) musicFileExport(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	profileKey := strings.TrimSpace(r.URL.Query().Get("profile"))
	if profileKey == "" {
		fail(w, 400, "invalid_music", "Choose a quality profile for the export.")
		return
	}
	profile, err := s.music.ResolveProfileKey(r.Context(), profileKey)
	if err != nil {
		s.musicError(w, err)
		return
	}
	if profile.Codec == "original" {
		stream, err := s.music.OpenAudioFile(r.Context(), id)
		if err != nil {
			s.musicError(w, err)
			return
		}
		defer stream.File.Close()
		w.Header().Set("Content-Type", stream.ContentType)
		w.Header().Set("Content-Disposition", "attachment")
		w.Header().Set("Cache-Control", "private, max-age=3600")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeContent(w, r, stream.Name, stream.ModTime, stream.File)
		return
	}

	opener, ok := s.music.(exportOpener)
	if !ok {
		playback, err := s.music.OpenPlayback(r.Context(), id, exportFormat(profile.Codec), profile.BitrateKbps, 0)
		if err != nil {
			s.musicError(w, err)
			return
		}
		defer playback.Close()
		w.Header().Set("Content-Type", playback.ContentType)
		w.Header().Set("Content-Disposition", "attachment")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if playback.Body != nil {

			w.Header().Set("Cache-Control", "no-store")
			_, _ = io.Copy(w, playback.Body)
			return
		}
		w.Header().Set("Cache-Control", "private, max-age=3600")
		http.ServeContent(w, r, playback.Name, playback.ModTime, playback.File)
		return
	}

	export, err := opener.OpenExportStream(r.Context(), id, profile)
	if err != nil {
		s.musicError(w, err)
		return
	}

	defer export.Cleanup()
	defer export.File.Close()
	w.Header().Set("Content-Type", export.ContentType)
	w.Header().Set("Content-Disposition", exportAttachmentDisposition(export.Name))
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, export.Name, export.ModTime, export.File)
}

// exportAttachmentDisposition builds an RFC 6266/RFC 5987 attachment header
// for a download filename. It contains only the base file name, never a
// filesystem path: an ASCII-safe quoted filename always travels first, and
// when the name is not pure ASCII a UTF-8 filename* parameter carries the
// exact name percent-encoded per RFC 5987's attr-char rules.
func exportAttachmentDisposition(name string) string {
	ascii := strings.Map(func(r rune) rune {
		switch {
		case r < 32 || r == 127 || r == '"' || r == '\\':
			return -1
		case r > 126:
			return '_'
		default:
			return r
		}
	}, name)
	if ascii == "" {
		ascii = "audio"
	}
	disposition := `attachment; filename="` + ascii + `"`
	if ascii != name {
		disposition += `; filename*=UTF-8''` + exportRFC5987Value(name)
	}
	return disposition
}

// exportRFC5987Value percent-encodes a filename* parameter value exactly per
// RFC 5987: unreserved and attribute characters stay literal, every other
// character is UTF-8 encoded and percent-escaped byte by byte.
func exportRFC5987Value(name string) string {
	var encoded strings.Builder
	for _, char := range name {
		if char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' ||
			strings.ContainsRune("!#$&+-.^_`|~", char) {
			encoded.WriteRune(char)
			continue
		}
		for _, byteValue := range []byte(string(char)) {
			encoded.WriteString(fmt.Sprintf("%%%02X", byteValue))
		}
	}
	return encoded.String()
}

// exportFormat maps a profile codec to the requested-format value OpenPlayback
// understands. Empty means the profile already matched the source and the
// planner passes it through unchanged.
func exportFormat(codec string) string {
	switch strings.ToLower(strings.TrimSpace(codec)) {
	case "mp3", "flac", "aac", "opus":
		return strings.ToLower(strings.TrimSpace(codec))
	}
	return ""
}
