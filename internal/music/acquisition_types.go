package music

import "context"

// AudioSource is the narrow downloader contract used by music acquisitions.
// It is implemented outside this package so tests can provide a fixture.
type AudioSource interface {
	SearchAudio(ctx context.Context, query string, limit int) ([]AudioCandidate, error)
	DownloadAudio(ctx context.Context, id, directory, format string) (AudioFile, error)
	InspectAudio(ctx context.Context, rawURL string) (AudioInspection, error)
}

type AudioInspection struct {
	Kind    string
	Title   string
	Channel string
	Entries []AudioEntry
}

type AudioEntry struct {
	ID              string
	Title           string
	Channel         string
	DurationSeconds int64
}

type AudioCandidate struct {
	ID              string `json:"id"`
	Title           string `json:"title"`
	Channel         string `json:"channel"`
	DurationSeconds int64  `json:"duration_seconds"`
}

type AudioCandidateEvidence struct {
	Candidate          AudioCandidate `json:"candidate"`
	Score              int            `json:"score"`
	Reasons            []string       `json:"reasons"`
	Eligible           bool           `json:"eligible"`
	DurationDifference *int64         `json:"duration_difference_seconds,omitempty"`
}

type AudioCandidateDecision struct {
	Candidates []AudioCandidateEvidence `json:"candidates"`
	Chosen     *AudioCandidate          `json:"chosen,omitempty"`
	Reason     string                   `json:"reason"`
}

type AudioFile struct {
	Path   string
	Format string
}

type AcquisitionTrackInput struct {
	TargetAlbumID  int64  `json:"target_album_id,omitempty"`
	TargetTrackID  int64  `json:"target_track_id,omitempty"`
	RecordingID    string `json:"recording_id,omitempty"`
	TrackMBID      string `json:"musicbrainz_track_id,omitempty"`
	ReleaseGroupID string `json:"release_group_id,omitempty"`
	ReleaseID      string `json:"release_id,omitempty"`
	Version        string `json:"version_qualifiers,omitempty"`
	Title          string `json:"title"`
	Artist         string `json:"artist"`
	Album          string `json:"album"`
	AlbumArtist    string `json:"album_artist"`
	Year           *int   `json:"year"`
	TrackNumber    int    `json:"track_number"`
	DiscNumber     int    `json:"disc_number"`
	DurationMS     int    `json:"duration_ms"`
	CoverURL       string `json:"cover_url"`
	SourceURL      string `json:"source_url"`
	SearchQuery    string `json:"search_query"`
}

type AudioSourceAttempt struct {
	ID          int64                    `json:"id"`
	AttemptedAt int64                    `json:"attempted_at"`
	SourceID    string                   `json:"source_id"`
	SourceURL   string                   `json:"source_url"`
	Outcome     string                   `json:"outcome"`
	Evidence    []AudioCandidateEvidence `json:"evidence,omitempty"`
}

type AcquisitionTrack struct {
	Attempts          []AudioSourceAttempt     `json:"attempts,omitempty"`
	TargetAlbumID     int64                    `json:"target_album_id,omitempty"`
	TargetTrackID     int64                    `json:"target_track_id,omitempty"`
	RecordingID       string                   `json:"recording_id,omitempty"`
	TrackMBID         string                   `json:"musicbrainz_track_id,omitempty"`
	ReleaseGroupID    string                   `json:"release_group_id,omitempty"`
	ReleaseID         string                   `json:"release_id,omitempty"`
	Version           string                   `json:"version_qualifiers,omitempty"`
	CandidateEvidence []AudioCandidateEvidence `json:"candidate_evidence,omitempty"`
	SelectedSourceID  string                   `json:"selected_source_id,omitempty"`
	SelectedSourceURL string                   `json:"selected_source_url,omitempty"`
	ID                int64                    `json:"id"`
	JobID             int64                    `json:"job_id"`
	Position          int                      `json:"position"`
	Title             string                   `json:"title"`
	Artist            string                   `json:"artist"`
	Album             string                   `json:"album"`
	AlbumArtist       string                   `json:"album_artist"`
	Year              *int                     `json:"year"`
	TrackNumber       int                      `json:"track_number"`
	DiscNumber        int                      `json:"disc_number"`
	DurationMS        int                      `json:"duration_ms"`
	CoverURL          string                   `json:"cover_url"`
	SourceURL         string                   `json:"source_url"`
	SearchQuery       string                   `json:"search_query"`
	State             string                   `json:"state"`
	Error             string                   `json:"error"`
	MusicFileID       *int64                   `json:"music_file_id"`
	ImportJobID       *int64                   `json:"import_job_id"`
}

type AcquisitionJob struct {
	ID             int64  `json:"id"`
	SourceURL      string `json:"source_url"`
	SourceKind     string `json:"source_kind"`
	Title          string `json:"title"`
	Root           string `json:"root"`
	Format         string `json:"format"`
	AudioSource    string `json:"audio_source"`
	State          string `json:"state"`
	TrackCount     int    `json:"track_count"`
	CompletedCount int    `json:"completed_count"`
	Error          string `json:"error"`
	CreatedAt      int64  `json:"created_at"`
	UpdatedAt      int64  `json:"updated_at"`
	// AcknowledgedAt is a unix timestamp once the owner cleared the job's
	// attention state; 0 means it still needs attention.
	AcknowledgedAt int64              `json:"acknowledged_at"`
	Tracks         []AcquisitionTrack `json:"tracks,omitempty"`
}

type AcquisitionJobList struct {
	Items []AcquisitionJob `json:"items"`
	Page  int              `json:"page"`
	Total int              `json:"total"`
	Limit int              `json:"limit"`
	// Active counts queued/running jobs across every page, not just this
	// page's items, so status banners never under-report.
	Active int `json:"active"`
	// Issues counts jobs that still need attention across every page:
	// failed jobs, or jobs whose tracks did not all complete. Acknowledged
	// jobs are excluded so a resolved warning stays resolved.
	Issues int `json:"issues"`
}

// AudioSourceNamer lets provider adapters identify themselves in actionable
// errors without making the music package depend on a concrete provider.
type AudioSourceNamer interface{ AudioSourceName() string }
