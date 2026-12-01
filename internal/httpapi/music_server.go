package httpapi

import (
	"context"
	"net/http"

	"github.com/faaaaq/ReelScarey/internal/music"
)

func (s *Server) musicServer(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	switch r.Method {
	case http.MethodGet:
		status, err := s.music.MusicServer(r.Context())
		if err != nil {
			s.musicError(w, err)
			return
		}

		send(w, 200, map[string]any{
			"enabled":                 status.Enabled,
			"configured":              status.Configured,
			"token_hint":              status.TokenHint,
			"users":                   status.Users,
			"revision":                status.Revision,
			"updated_at":              status.UpdatedAt,
			"legacy_token_configured": status.TokenHint != "",
		})
	case http.MethodPut:
		var body struct {
			Enabled  bool `json:"enabled"`
			Revision int  `json:"revision"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		status, err := s.music.SaveMusicServer(r.Context(), body.Enabled, body.Revision)
		if err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 200, status)
	default:
		w.Header().Set("Allow", "GET, PUT")
		fail(w, 405, "method_not_allowed", "Use GET or PUT.")
	}
}

func (s *Server) musicServerToken(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	switch r.Method {
	case http.MethodPost:
		token, status, err := s.music.GenerateMusicServerToken(r.Context())
		if err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 201, map[string]any{"token": token, "server": status})
	case http.MethodDelete:
		status, err := s.music.DeleteMusicServerToken(r.Context())
		if err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 200, status)
	default:
		w.Header().Set("Allow", "POST, DELETE")
		fail(w, 405, "method_not_allowed", "Use POST or DELETE.")
	}
}

// musicServerUserBody carries the editable fields of one music server account.
// Every role is a pointer so an omitted field keeps the stored value.
type musicServerUserBody struct {
	Username          string `json:"username"`
	Email             string `json:"email"`
	Password          string `json:"password"`
	ScrobblingEnabled *bool  `json:"scrobbling_enabled"`
	AdminRole         *bool  `json:"admin_role"`
	SettingsRole      *bool  `json:"settings_role"`
	DownloadRole      *bool  `json:"download_role"`
	UploadRole        *bool  `json:"upload_role"`
	PlaylistRole      *bool  `json:"playlist_role"`
	CoverArtRole      *bool  `json:"cover_art_role"`
	ShareRole         *bool  `json:"share_role"`
	// Optional quality overrides: an omitted field keeps the stored value;
	// an explicit "" clears the override so the account follows global.
	StreamQuality   *string `json:"stream_quality"`
	DownloadProfile *string `json:"download_profile"`
}

// musicServerUsers lists named accounts. Identity creation belongs to central
// Accounts; this legacy collection remains read-only.
func (s *Server) musicServerUsers(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	switch r.Method {
	case http.MethodGet:
		users, err := s.music.ListMusicServerUsers(r.Context())
		if err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 200, map[string]any{"users": users})
	case http.MethodPost:
		var body musicServerUserBody
		if !decodeJSON(w, r, &body) {
			return
		}
		fail(w, http.StatusConflict, "use_central_accounts", "Create the account and grant Subsonic access from Accounts; protocol roles remain editable here.")
	default:
		w.Header().Set("Allow", "GET, POST")
		fail(w, 405, "method_not_allowed", "Use GET or POST.")
	}
}

// musicServerUser reads one account or edits its protocol roles. Identity
// deletion and credential changes belong to central Accounts.
func (s *Server) musicServerUser(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		user, found, err := s.musicMusicServerUser(r.Context(), id)
		if err != nil {
			s.musicError(w, err)
			return
		}
		if !found {
			fail(w, 404, "not_found", music.ErrMusicServerUserAbsent.Error())
			return
		}
		send(w, 200, user)
	case http.MethodPut:
		var body musicServerUserBody
		if !decodeJSON(w, r, &body) {
			return
		}
		if body.Password != "" {
			fail(w, http.StatusConflict, "use_central_accounts", "Reset the shared password from Accounts; protocol roles remain editable here.")
			return
		}
		user, err := s.music.UpdateMusicServerUser(r.Context(), id, body.input())
		if err != nil {
			s.musicError(w, err)
			return
		}
		send(w, 200, user)
	case http.MethodDelete:
		fail(w, http.StatusConflict, "use_central_accounts", "Remove the account or revoke Subsonic access from Accounts; protocol roles remain editable here.")
	default:
		w.Header().Set("Allow", "GET, PUT, DELETE")
		fail(w, 405, "method_not_allowed", "Use GET, PUT or DELETE.")
	}
}

// musicServerUserPassword issues a new generated password for one account.
func (s *Server) musicServerUserPassword(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		fail(w, 405, "method_not_allowed", "Use POST.")
		return
	}
	if _, ok := musicID(w, r); !ok {
		return
	}
	fail(w, http.StatusConflict, "use_central_accounts", "Reset the shared password from Accounts so browser and Subsonic credentials stay synchronized.")
}

// musicMusicServerUser resolves one account by ID using the list projection.
func (s *Server) musicMusicServerUser(ctx context.Context, id int64) (music.MusicServerUser, bool, error) {
	users, err := s.music.ListMusicServerUsers(ctx)
	if err != nil {
		return music.MusicServerUser{}, false, err
	}
	for _, user := range users {
		if user.ID == id {
			return user, true, nil
		}
	}
	return music.MusicServerUser{}, false, nil
}
