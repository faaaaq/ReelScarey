package youtube

import (
	"context"
	"database/sql"
)

type SeriesSource struct {
	ID           string          `json:"id"`
	MediaID      int64           `json:"media_id"`
	URL          string          `json:"source_url"`
	Title        string          `json:"title"`
	Mapping      string          `json:"mapping"`
	Season       int             `json:"season_number"`
	StartEpisode int             `json:"start_episode"`
	Quality      string          `json:"quality"`
	Subtitles    DownloadOptions `json:"subtitles"`
	AutoImport   bool            `json:"auto_import"`
	Enabled      bool            `json:"enabled"`
	Interval     int             `json:"interval_hours"`
	Initialized  bool            `json:"initialized"`
	Revision     int             `json:"revision"`
	Requested    bool            `json:"requested"`
	NextRun      int64           `json:"next_run"`
	LastChecked  int64           `json:"last_checked"`
	State        string          `json:"state"`
	Message      string          `json:"message"`
	Created      int64           `json:"created_at"`
	snapshot     string
	owner        string
}

type SeriesSourceInput struct {
	URL          string          `json:"source_url"`
	Mapping      string          `json:"mapping"`
	Season       int             `json:"season_number"`
	StartEpisode int             `json:"start_episode"`
	Quality      string          `json:"quality"`
	Subtitles    DownloadOptions `json:"subtitles"`
	AutoImport   bool            `json:"auto_import"`
	Enabled      bool            `json:"enabled"`
	Interval     int             `json:"interval_hours"`
	Revision     int             `json:"revision"`
	Reviewed     bool            `json:"reviewed"`
}

type SeriesEntry struct {
	VideoID    string `json:"video_id"`
	Title      string `json:"title"`
	Channel    string `json:"channel"`
	Position   int    `json:"position"`
	State      string `json:"state"`
	EpisodeID  int64  `json:"episode_id,omitempty"`
	JobID      string `json:"job_id,omitempty"`
	Note       string `json:"note"`
	Discovered int64  `json:"discovered_at"`
}

type SeriesPreviewEntry struct {
	Video     Video  `json:"video"`
	Position  int    `json:"position"`
	Season    int    `json:"season_number"`
	Episode   int    `json:"episode_number"`
	EpisodeID int64  `json:"episode_id,omitempty"`
	Label     string `json:"label"`
	State     string `json:"state"`
	Note      string `json:"note"`
}

type SeriesPreview struct {
	Title     string               `json:"title"`
	Channel   string               `json:"channel"`
	Truncated bool                 `json:"truncated"`
	Entries   []SeriesPreviewEntry `json:"entries"`
}

type SeriesMatch struct {
	VideoID      string `json:"video_id"`
	Title        string `json:"title"`
	Channel      string `json:"channel"`
	Position     int    `json:"position"`
	EpisodeID    int64  `json:"episode_id"`
	SeasonNumber int    `json:"season_number"`
	EpisodeNum   int    `json:"episode_number"`
	EpisodeTitle string `json:"episode_title"`
}

type SeriesMatchVideo struct {
	VideoID   string `json:"video_id"`
	Title     string `json:"title"`
	Channel   string `json:"channel"`
	Position  int    `json:"position"`
	EpisodeID int64  `json:"episode_id,omitempty"`
	Label     string `json:"label"`
	State     string `json:"state"`
	Note      string `json:"note"`
}

type SeriesEpisodeOption struct {
	ID            int64  `json:"id"`
	SeasonNumber  int    `json:"season_number"`
	EpisodeNumber int    `json:"episode_number"`
	Title         string `json:"title"`
	Label         string `json:"label"`
	Monitored     bool   `json:"monitored"`
	Files         int    `json:"files"`
	Active        int    `json:"active"`
}

type SeriesMatchPreview struct {
	Title     string                `json:"title"`
	Channel   string                `json:"channel"`
	Truncated bool                  `json:"truncated"`
	Videos    []SeriesMatchVideo    `json:"videos"`
	Episodes  []SeriesEpisodeOption `json:"episodes"`
}

type SeriesMatchInput struct {
	VideoID   string `json:"video_id"`
	EpisodeID int64  `json:"episode_id"`
	Title     string `json:"title"`
	Channel   string `json:"channel"`
}

type rowsQueryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// SeriesSourceCounts aggregates per-source activity for the shows overview.
// downloaded counts the bound episodes that already have a registered file;
// missing counts the bound episodes without one.
type SeriesSourceCounts struct {
	Entries        int64 `json:"entries"`
	Queued         int64 `json:"queued"`
	Downloading    int64 `json:"downloading"`
	AwaitingReview int64 `json:"awaiting_review"`
	Completed      int64 `json:"completed"`
	Downloaded     int64 `json:"downloaded"`
	Missing        int64 `json:"missing"`
}

type SeriesSourceShow struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

type SeriesSourceSummary struct {
	ID           string             `json:"id"`
	MediaID      int64              `json:"media_id"`
	ShowTitle    string             `json:"show_title"`
	SourceURL    string             `json:"source_url"`
	Mapping      string             `json:"mapping"`
	Season       int                `json:"season_number"`
	StartEpisode int                `json:"start_episode"`
	Quality      string             `json:"quality"`
	Subtitles    DownloadOptions    `json:"subtitles"`
	AutoImport   bool               `json:"auto_import"`
	Enabled      bool               `json:"enabled"`
	Interval     int                `json:"interval_hours"`
	Initialized  bool               `json:"initialized"`
	Revision     int                `json:"revision"`
	State        string             `json:"state"`
	Message      string             `json:"message"`
	NextRun      int64              `json:"next_run"`
	LastChecked  int64              `json:"last_checked"`
	Counts       SeriesSourceCounts `json:"counts"`
	Show         SeriesSourceShow   `json:"show"`
}

// SeriesEpisodeVideo is one bound video of an episode as seen by the source.
type SeriesEpisodeVideo struct {
	VideoID  string `json:"video_id"`
	Title    string `json:"title"`
	Position int    `json:"position"`
	State    string `json:"state"`
	JobID    string `json:"job_id,omitempty"`
}

// SeriesEpisodeStatus derives one episode's state from its job, its registered
// file and its subtitle evidence. english_subtitles is nil while no download
// attempt has produced evidence; false means captions were fetched but no
// English track appeared; true means an English track is on record.
type SeriesEpisodeStatus struct {
	EpisodeID        int64                `json:"episode_id"`
	SeasonNumber     int                  `json:"season_number"`
	EpisodeNumber    int                  `json:"episode_number"`
	Title            string               `json:"title"`
	Monitored        bool                 `json:"monitored"`
	FileCount        int                  `json:"file_count"`
	State            string               `json:"state"`
	Note             string               `json:"note"`
	EnglishSubtitles *bool                `json:"english_subtitles"`
	Videos           []SeriesEpisodeVideo `json:"videos"`
}

type seriesEpisodeJob struct {
	id      string
	state   string
	message string
}

// SeriesEpisodeSelection queues one video of a source against one episode of
// the source's show.
type SeriesEpisodeSelection struct {
	VideoID   string `json:"video_id"`
	EpisodeID int64  `json:"episode_id"`
}

type SeriesQueueResult struct {
	VideoID   string `json:"video_id"`
	EpisodeID int64  `json:"episode_id"`
	JobID     string `json:"job_id,omitempty"`
	State     string `json:"state"`
	Message   string `json:"message"`
}
