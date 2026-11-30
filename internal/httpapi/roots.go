package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/faaaaq/ReelScarey/internal/organization"
)

// libraryRoots reads and updates read-only discovery roots. Organization
// destinations and naming templates remain in /api/v1/organization.
func (s *Server) libraryRootsBrowse(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	for key := range query {
		if key != "key" && key != "dir" && key != "root" {
			fail(w, 400, "invalid_request", "Use only key, root and dir.")
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	out, err := s.organization.BrowseFolders(ctx, query.Get("key"), query.Get("root"), query.Get("dir"))
	if err != nil {
		s.organizationError(w, err)
		return
	}
	send(w, 200, out)
}

func (s *Server) libraryRoots(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		out, err := s.organization.GetRoots(r.Context())
		if err != nil {
			s.organizationError(w, err)
			return
		}
		send(w, 200, out)
	case http.MethodPut:
		var in organization.RootsUpdate
		if !decodeJSON(w, r, &in) {
			return
		}
		out, err := s.organization.UpdateRoots(r.Context(), in)
		if err != nil {
			s.organizationError(w, err)
			return
		}
		send(w, 200, out)
	default:
		w.Header().Set("Allow", "GET, PUT")
		fail(w, 405, "method_not_allowed", "Use GET or PUT.")
	}
}
