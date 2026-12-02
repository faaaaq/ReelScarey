package transfer

import (
	"context"
	"errors"
	"strings"

	"github.com/faaaaq/ReelScarey/internal/organization"
	"github.com/faaaaq/ReelScarey/internal/releaseguard"
)

// Library-scoped release exclusions are owner-written words and phrases that
// make a release ineligible for automatic grabs of the titles in one library.
// They are not release blacklist entries: the blacklist blocks one exact
// release identity after a failure, while an exclusion blocks any release whose
// title contains the phrase.

// ReleaseExclusions lists every saved rule.
func (s *Service) ReleaseExclusions(ctx context.Context) ([]releaseguard.Exclusion, error) {
	return releaseguard.NewExclusions(s.db).List(ctx)
}

// AddReleaseExclusion saves one rule for a configured library. The library key
// must be a saved organization library, so a rule can never be written for a
// folder the owner has not configured.
func (s *Service) AddReleaseExclusion(ctx context.Context, libraryKey, pattern string) (releaseguard.Exclusion, error) {
	libraryKey = strings.TrimSpace(libraryKey)
	config, err := organization.New(s.db, s.cfg).Get(ctx)
	if err != nil {
		return releaseguard.Exclusion{}, err
	}
	found := false
	for _, library := range config.Libraries {
		if library.Key == libraryKey {
			found = true
			break
		}
	}
	if !found {
		return releaseguard.Exclusion{}, problem("invalid_library", "Choose a saved library for this release rule.")
	}
	entry, err := releaseguard.NewExclusions(s.db).Add(ctx, libraryKey, pattern)
	if errors.Is(err, releaseguard.ErrExclusion) {
		return releaseguard.Exclusion{}, problem("invalid_exclusion", err.Error())
	}
	return entry, err
}

// RemoveReleaseExclusion deletes one rule by ID.
func (s *Service) RemoveReleaseExclusion(ctx context.Context, id int64) error {
	return releaseguard.NewExclusions(s.db).Remove(ctx, id)
}
