package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/faaaaq/ReelScarey/internal/releaseguard"
	"github.com/faaaaq/ReelScarey/internal/transfer"
)

func (s *Server) releaseBlacklist(w http.ResponseWriter, r *http.Request) {
	if s.transfer == nil {
		fail(w, 503, "transfer_unavailable", "Download management is unavailable.")
		return
	}
	entries, err := s.transfer.Blacklist(r.Context(), 500)
	if err != nil {
		s.internal(w, "release_blacklist", err)
		return
	}
	if entries == nil {
		entries = []releaseguard.Entry{}
	}
	send(w, 200, map[string]any{"items": entries})
}

func (s *Server) releaseBlacklistEntry(w http.ResponseWriter, r *http.Request) {
	if s.transfer == nil {
		fail(w, 503, "transfer_unavailable", "Download management is unavailable.")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		fail(w, 400, "invalid_release", "Choose a valid blacklist entry.")
		return
	}
	if err := s.transfer.RemoveBlacklist(r.Context(), id); err != nil {
		s.internal(w, "release_blacklist_remove", err)
		return
	}
	send(w, 200, map[string]bool{"removed": true})
}

// releaseExclusions manages owner-written words and phrases that make a release
// ineligible for automatic grabs in one library.
func (s *Server) releaseExclusions(w http.ResponseWriter, r *http.Request) {
	if s.transfer == nil {
		fail(w, 503, "transfer_unavailable", "Download management is unavailable.")
		return
	}
	switch r.Method {
	case http.MethodGet:
		items, err := s.transfer.ReleaseExclusions(r.Context())
		if err != nil {
			s.internal(w, "release_exclusions", err)
			return
		}
		if items == nil {
			items = []releaseguard.Exclusion{}
		}
		send(w, 200, map[string]any{"items": items})
	case http.MethodPost:
		var in struct {
			LibraryKey string `json:"library_key"`
			Pattern    string `json:"pattern"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		entry, err := s.transfer.AddReleaseExclusion(r.Context(), in.LibraryKey, in.Pattern)
		if err != nil {
			s.releaseExclusionError(w, err)
			return
		}
		send(w, 201, entry)
	default:
		w.Header().Set("Allow", "GET, POST")
		fail(w, 405, "method_not_allowed", "Use GET or POST.")
	}
}

func (s *Server) releaseExclusionEntry(w http.ResponseWriter, r *http.Request) {
	if s.transfer == nil {
		fail(w, 503, "transfer_unavailable", "Download management is unavailable.")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		fail(w, 400, "invalid_exclusion", "Choose a saved release rule.")
		return
	}
	if r.Method != http.MethodDelete {
		w.Header().Set("Allow", "DELETE")
		fail(w, 405, "method_not_allowed", "Use DELETE.")
		return
	}
	if err := s.transfer.RemoveReleaseExclusion(r.Context(), id); err != nil {
		s.internal(w, "release_exclusion_remove", err)
		return
	}
	send(w, 200, map[string]bool{"removed": true})
}

func (s *Server) releaseExclusionError(w http.ResponseWriter, err error) {
	var typed *transfer.Error
	if errors.As(err, &typed) {
		fail(w, 400, typed.Code, typed.Message)
		return
	}
	s.internal(w, "release_exclusion_write", err)
}
