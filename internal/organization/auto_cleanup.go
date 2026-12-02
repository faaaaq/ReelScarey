package organization

import (
	"context"
	"encoding/json"
)

// Automatic track cleanup runs after a download is imported and registered.
//
// The owner chooses the scope in Subtitles -> Languages & tracks. It is off by
// default. When it is on, every newly registered file is reviewed and queued as
// an ordinary durable track-cleanup plan, so the same language-profile policy,
// skip journaling, verification and progress reporting apply. Nothing here
// bypasses the media gate: the plan waits like any other organization job.
//
// Queueing is best effort on purpose. The import has already committed its
// bytes and catalog rows by the time this runs, so a refusal (a busy library,
// an unsafe journal, a disabled cleaner) must never turn a successful import
// into a failed download. The caller logs the returned error.

// autoCleanupChoice reads the saved post-import cleanup scope.
func autoCleanupChoice(ctx context.Context, q query) (string, error) {
	var choice string
	err := q.QueryRowContext(ctx, `SELECT auto_cleanup FROM subtitle_preferences WHERE id=1`).Scan(&choice)
	return choice, err
}

// QueueAutomaticTrackCleanup queues one cleanup plan for a freshly imported
// file when the owner enabled automatic cleanup and the saved language policy
// gives it something to enforce.
func (s *Service) QueueAutomaticTrackCleanup(ctx context.Context, mediaID, fileID int64) error {
	if mediaID < 1 || fileID < 1 {
		return nil
	}
	choice, err := autoCleanupChoice(ctx, s.db)
	if err != nil {
		return err
	}
	switch choice {
	case "", "off":
		return nil
	case "subtitles", "audio", "both":
	default:
		return problem("invalid_preferences", "The saved automatic track cleanup choice is unsupported.")
	}
	mode, err := s.automaticCleanupMode(ctx, mediaID, fileID, choice)
	if err != nil || mode == "" {
		return err
	}
	// A file-scoped preview matches exactly one registered video; the media id
	// already scoped the language policy read above.
	plan, err := s.PreviewTrackCleanup(ctx, TrackCleanupRequest{Mode: mode, Action: "disable", FileID: fileID})
	if err != nil {
		return err
	}
	_, err = s.Apply(ctx, plan.ID)
	return err
}

// automaticCleanupMode narrows the saved choice to the modes that have a saved
// language policy to enforce. An empty effective subtitle list would otherwise
// mean "drop every subtitle", which is never what an automatic pass should do.
func (s *Service) automaticCleanupMode(ctx context.Context, mediaID, fileID int64, choice string) (string, error) {
	var subtitles, audio string
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(p.subtitle_tracks, so.tracks, g.tracks), COALESCE(p.audio_languages,'[]')
		FROM media_files f JOIN media_items m ON m.id=COALESCE(f.movie_id,f.series_id)
		CROSS JOIN subtitle_preferences g
		LEFT JOIN library_language_defaults d ON d.library_key=CASE WHEN m.category='anime' THEN 'anime' WHEN m.kind='movie' THEN 'movies' ELSE 'tv' END
		LEFT JOIN item_language_profiles i ON i.media_id=m.id
		LEFT JOIN language_profiles p ON p.id=COALESCE(i.profile_id,d.profile_id)
		LEFT JOIN subtitle_overrides so ON so.media_id=m.id
		WHERE f.id=? AND m.id=? AND g.id=1`, fileID, mediaID).Scan(&subtitles, &audio)
	if err != nil {
		return "", err
	}
	var tracks []struct {
		Language string `json:"language"`
	}
	hasSubtitleLanguages := false
	if json.Unmarshal([]byte(subtitles), &tracks) == nil {
		for _, track := range tracks {
			if trackLanguage(track.Language) != "" {
				hasSubtitleLanguages = true
				break
			}
		}
	}
	var audioLanguages []string
	if json.Unmarshal([]byte(audio), &audioLanguages) != nil {
		audioLanguages = nil
	}
	// "subtitles" and "both" clean subtitles; "audio" and "both" clean audio.
	subs := choice != "audio" && hasSubtitleLanguages
	auds := choice != "subtitles" && len(audioLanguages) > 0
	switch {
	case subs && auds:
		return "other_tracks", nil
	case subs:
		return "other_subtitles", nil
	case auds:
		return "other_audio", nil
	}
	return "", nil
}
