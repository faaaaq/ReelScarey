package httpapi

import (
	"net/http"
	"strings"

	"github.com/faaaaq/ReelScarey/internal/music"
)

func (s *Server) musicEdits(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	page, valid := pageNumber(r, 100000)
	if !valid {
		fail(w, 400, "invalid_music", "Choose a valid page.")
		return
	}
	out, err := s.music.ListEditJobs(r.Context(), page)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, out)
}

func (s *Server) musicEdit(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	out, err := s.music.EditJob(r.Context(), id)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, out)
}

func (s *Server) musicEditPreview(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	var body struct {
		FileIDs []int64 `json:"file_ids"`
		AlbumID int64   `json:"album_id"`
		Year    int     `json:"year"`
		Album   string  `json:"album"`
		Artist  string  `json:"artist"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	fileIDs := body.FileIDs
	if body.AlbumID > 0 {
		ids, err := s.music.AlbumFileIDs(r.Context(), body.AlbumID)
		if err != nil {
			s.musicError(w, err)
			return
		}
		fileIDs = ids
	}
	if len(fileIDs) == 0 || len(fileIDs) > 500 {
		fail(w, 400, "invalid_music", "Choose between 1 and 500 registered files.")
		return
	}
	plan, err := s.music.PreviewEditsWith(r.Context(), fileIDs, music.EditOverrides{Year: body.Year, Album: body.Album, Artist: body.Artist})
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, plan)
}

func (s *Server) musicEditApply(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	var body struct {
		FileIDs  []int64 `json:"file_ids"`
		AlbumID  int64   `json:"album_id"`
		Year     int     `json:"year"`
		Album    string  `json:"album"`
		Artist   string  `json:"artist"`
		PlanHash string  `json:"plan_hash"`
		Reviewed bool    `json:"reviewed"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if !body.Reviewed {
		fail(w, 400, "review_required", "Review the organization and tag changes before applying them.")
		return
	}
	fileIDs := body.FileIDs
	if body.AlbumID > 0 {
		ids, err := s.music.AlbumFileIDs(r.Context(), body.AlbumID)
		if err != nil {
			s.musicError(w, err)
			return
		}
		fileIDs = ids
	}
	if len(fileIDs) == 0 || len(fileIDs) > 500 || strings.TrimSpace(body.PlanHash) == "" {
		fail(w, 400, "invalid_music", "Choose between 1 and 500 registered files and a reviewed plan.")
		return
	}
	job, err := s.music.ApplyEditsWith(r.Context(), fileIDs, body.PlanHash, true, music.EditOverrides{Year: body.Year, Album: body.Album, Artist: body.Artist})
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 202, job)
}

func (s *Server) musicEditRollback(w http.ResponseWriter, r *http.Request) {
	if s.music == nil {
		fail(w, 503, "music_unavailable", "The music catalog is unavailable.")
		return
	}
	id, ok := musicID(w, r)
	if !ok {
		return
	}
	var body struct {
		Reviewed bool `json:"reviewed"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if !body.Reviewed {
		fail(w, 400, "review_required", "Review the rollback before applying it.")
		return
	}
	job, err := s.music.RollbackEdits(r.Context(), id, true)
	if err != nil {
		s.musicError(w, err)
		return
	}
	send(w, 200, job)
}
