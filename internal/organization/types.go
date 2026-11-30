package organization

import (
	"context"
	"database/sql"
	"github.com/faaaaq/ReelScarey/internal/config"
	"github.com/faaaaq/ReelScarey/internal/filecheck"
	"os"
	"sync"
)

var mediaGate sync.RWMutex

// ReadMedia excludes a reviewed reorganization while normal media work uses paths.
// One application owns a configuration directory through the OS instance lock.
// Organization plans take the read side for their whole run, so they coexist
// with each other and with ordinary media readers while WriteMedia still
// excludes every one of them.
func ReadMedia() func() { mediaGate.RLock(); return mediaGate.RUnlock }

// TryReadMedia is the non-blocking form of ReadMedia. Reviewers use it so a
// queued apply answers immediately instead of holding an HTTP request open
// behind an unrelated media rewrite.
func TryReadMedia() (func(), bool) {
	if !mediaGate.TryRLock() {
		return nil, false
	}
	return mediaGate.RUnlock, true
}

// WriteMedia serializes reviewed sidecar edits with organization and ordinary
// media workers. Durable reservations supply the corresponding crash barrier.
func WriteMedia() func() { mediaGate.Lock(); return mediaGate.Unlock }

// FileIdentity reuses the platform-specific identity used by organization journals.
func FileIdentity(f *os.File) (string, error) { return identity(f) }

type Error struct {
	Code    string
	Message string
	// PlanID names the job that holds the conflicting resources, so the
	// client can link straight to its live monitor.
	PlanID string
}

func (e *Error) Error() string           { return e.Message }
func problem(code, message string) error { return &Error{Code: code, Message: message} }

type Library struct {
	Key             string `json:"key"`
	Name            string `json:"name"`
	Folder          string `json:"folder"`
	Content         string `json:"content"`
	Preset          string `json:"preset"`
	MovieTemplate   string `json:"movie_template"`
	SeriesTemplate  string `json:"series_template"`
	EpisodeTemplate string `json:"episode_template"`
	// The fields below are derived for the settings page and are never
	// persisted. Update ignores them, and config() leaves them empty so plan
	// snapshots stay comparable.
	Path         string     `json:"path,omitempty"`
	Builtin      bool       `json:"builtin,omitempty"`
	Titles       int        `json:"titles,omitempty"`
	ScanRoots    []ScanRoot `json:"scan_roots,omitempty"`
	ScanRootsSet bool       `json:"scan_roots_configured,omitempty"`
}
type Config struct {
	Revision  int       `json:"revision"`
	MainRoot  string    `json:"main_root"`
	Libraries []Library `json:"libraries"`
}
type Assignment struct {
	MediaID          int64   `json:"media_id"`
	LibraryKey       string  `json:"library_key"`
	Revision         int     `json:"revision"`
	UseDefault       bool    `json:"use_default"`
	EffectiveLibrary Library `json:"effective_library"`
}
type Episode struct {
	ID       int64  `json:"id"`
	Season   int    `json:"season"`
	Number   int    `json:"number"`
	Title    string `json:"title"`
	Absolute *int   `json:"absolute"`
}
type Content struct {
	ID               int64  `json:"id"`
	Kind             string `json:"kind"`
	Category         string `json:"category"`
	CategoryRevision int    `json:"category_revision"`
	Title            string `json:"title"`
	Year             *int   `json:"year"`
	TMDbID           int64  `json:"tmdb_id"`
}
type Snapshot struct {
	MovieVersion        string  `json:"movie_version,omitempty"`
	Quality             string  `json:"quality,omitempty"`
	Library             Library `json:"library"`
	Content             Content `json:"content"`
	AssignmentRevision  int     `json:"assignment_revision"`
	ConfigRevision      int     `json:"config_revision"`
	LegacyEpisodeNaming string  `json:"legacy_episode_naming"`
}
type Companion struct {
	Observation *filecheck.Snapshot `json:"observation,omitempty"`
	Source      string              `json:"source"`
	Destination string              `json:"destination"`
	Size        int64               `json:"size_bytes"`
	Mtime       int64               `json:"mtime"`
	SHA         string              `json:"sha256"`
	Identity    string              `json:"identity"`
}
type PlannedFile struct {
	EmbeddedTitle string      `json:"embedded_title,omitempty"`
	FileID        int64       `json:"media_file_id"`
	MediaID       int64       `json:"media_id"`
	Title         string      `json:"title"`
	Source        string      `json:"source"`
	Destination   string      `json:"destination"`
	Size          int64       `json:"size_bytes"`
	Mtime         int64       `json:"mtime"`
	SHA           string      `json:"sha256"`
	Identity      string      `json:"identity"`
	Snapshot      Snapshot    `json:"naming_snapshot"`
	Episodes      []Episode   `json:"episodes"`
	Companions    []Companion `json:"companions"`
	Unchanged     bool        `json:"unchanged"`
}
type Plan struct {
	Progress            *WorkProgress `json:"progress,omitempty"`
	TrackCleanup        *TrackCleanup `json:"track_cleanup,omitempty"`
	Removal             *Removal      `json:"removal,omitempty"`
	RestoresPlan        string        `json:"restores_plan,omitempty"`
	ID                  string        `json:"id"`
	State               string        `json:"state"`
	Message             string        `json:"message"`
	ConfigRevision      int           `json:"config_revision"`
	TargetLibrary       string        `json:"target_library"`
	EntireMediaID       int64         `json:"entire_media_id,omitempty"`
	Files               []PlannedFile `json:"files"`
	Created             int64         `json:"created_at"`
	Updated             int64         `json:"updated_at"`
	Root                string        `json:"root"`
	Phase               string        `json:"phase"`
	FolderMove          *FolderMove   `json:"folder_move,omitempty"`
	LibraryMove         *LibraryMove  `json:"library_move,omitempty"`
	Replacement         *Replacement  `json:"replacement,omitempty"`
	UpdateEmbeddedTitle bool          `json:"update_embedded_title,omitempty"`
	EmbeddedTitle       string        `json:"embedded_title,omitempty"`
}
type FolderMove struct {
	Source      string          `json:"source"`
	Destination string          `json:"destination"`
	Inventory   folderInventory `json:"inventory"`
	Copy        bool            `json:"copy,omitempty"`
	Stage       string          `json:"stage,omitempty"`
	StageID     string          `json:"stage_identity,omitempty"`
}

// LibraryMove relocates one library's whole folder and rewrites every
// registered path below it. It is reviewed and applied like any other plan, so
// the rename and the reference rewrite share one journal and one rollback.
type LibraryMove struct {
	Key         string `json:"key"`
	From        string `json:"from"`
	To          string `json:"to"`
	Identity    string `json:"identity"`
	Directories int    `json:"directories"`
	Files       int    `json:"files"`
}
type Service struct {
	originalLanguage func(context.Context, string, int64) (string, error)
	readTracks       func(context.Context, *os.File) ([]TrackStream, error)
	rewriteTracks    func(context.Context, *os.File, *os.File, string, []int) (string, error)
	db               *sql.DB
	cfg              config.Config
	// claimMu guards the running-plan registry. It is held only for short
	// bookkeeping sections, never across filesystem work.
	claimMu sync.Mutex
	// claims maps a running plan id to the resources it holds.
	claims map[string]claimSet
	// maxConcurrent bounds how many non-conflicting plans run at once.
	maxConcurrent int
	healthMu      sync.Mutex
	// degradedMu guards degraded, which concurrent plan goroutines write.
	degradedMu sync.Mutex
	// linkMu guards the link swap used by publishReplacementCopy.
	linkMu sync.Mutex
	// degraded holds plan ids whose terminal failure could not be persisted
	// (RS-0004): the claim loop skips them so a failed plan is never
	// re-executed because its state write failed.
	degraded map[string]bool
	link     func(*os.Root, string, string) error
	probe    func(context.Context, *os.File) (string, error)
	tag      func(context.Context, *os.File, *os.File, string, string) (string, error)
	// inPlaceTagger edits a Matroska file's embedded title directly on the
	// registered file (mkvpropedit). Nil means the tool is unavailable and
	// every title update uses the verified remux stage.
	inPlaceTagger func(ctx context.Context, path, extension, title string, beforeSize int64) (string, error)
	// matroskaDisabler clears a Matroska track's enabled flag in place. Nil
	// means disabling is unavailable for the running build.
	matroskaDisabler    func(ctx context.Context, path, beforeProbe string, drop []int, beforeSize int64) (string, error)
	matroskaTrackEditor func(ctx context.Context, path, beforeProbe string, edits []TrackMetadataEdit, beforeSize int64) (string, error)
}

func New(db *sql.DB, cfg config.Config) *Service { return &Service{db: db, cfg: cfg} }

// SetMaxConcurrentPlans pins how many non-conflicting plans may run at once.
// Tests use it to keep a single-plan worker; zero restores the default.
func (s *Service) SetMaxConcurrentPlans(n int) { s.maxConcurrent = n }

func (s *Service) concurrency() int {
	if s.maxConcurrent > 0 {
		return s.maxConcurrent
	}
	return maxConcurrentPlans
}

// linker returns the current link implementation under the swap lock, so a
// concurrent replacement cannot publish with a peer's temporary override.
func (s *Service) linker() func(*os.Root, string, string) error {
	s.linkMu.Lock()
	defer s.linkMu.Unlock()
	return s.link
}

// SetProbe supplies the media verifier used by replacement workers.
func (s *Service) SetProbe(probe func(context.Context, *os.File) (string, error)) { s.probe = probe }

func (s *Service) SetTagger(tag func(context.Context, *os.File, *os.File, string, string) (string, error)) {
	s.tag = tag
}

// SetInPlaceTagger supplies the fast in-place title editor for Matroska
// containers. When nil, title updates use the verified remux stage.
func (s *Service) SetInPlaceTagger(fn func(ctx context.Context, path, extension, title string, beforeSize int64) (string, error)) {
	s.inPlaceTagger = fn
}

// SetMatroskaTrackDisabler supplies the in-place Matroska track disabler
// (mkvpropedit). When nil, the disable action is unavailable.
func (s *Service) SetMatroskaTrackDisabler(fn func(ctx context.Context, path, beforeProbe string, drop []int, beforeSize int64) (string, error)) {
	s.matroskaDisabler = fn
}

func (s *Service) SetMatroskaTrackEditor(fn func(ctx context.Context, path, beforeProbe string, edits []TrackMetadataEdit, beforeSize int64) (string, error)) {
	s.matroskaTrackEditor = fn
}
