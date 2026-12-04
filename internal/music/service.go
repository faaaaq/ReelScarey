package music

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/faaaaq/ReelScarey/internal/securestore"
)

// maxTranscodes bounds the number of simultaneous ffmpeg conversions the
// Subsonic stream endpoint may run. Each conversion decodes and re-encodes a
// full audio stream, so unbounded concurrent requests exhaust CPU and memory
// on a typical 4-8 core deployment; four slots keep one core per active
// transcode with headroom for the rest of the server.
const maxTranscodes = 4

// defaultTranscodeGrace is how long a stream request that could not take a
// slot immediately may keep waiting before failing with a busy error. Clients
// that start playback in bursts get this window instead of an instant error.
const defaultTranscodeGrace = 2 * time.Second

// transcodeGracePeriod is the active grace period. Tests in this package
// shorten it so busy-error paths finish quickly.
var transcodeGracePeriod = defaultTranscodeGrace

// Service combines the fixed MusicBrainz provider with the local catalog,
// scanning, reviewed catalog discovery, reviewed AcoustID/Chromaprint matching
// and reviewed file edits. Media writes happen only in ApplyEdits, which
// stages, verifies, publishes without overwrite and retains a backup before a
// tag rewrite.
type Service struct {
	client           *Client
	itunes           *itunesCatalog
	itunester        iTunester
	recoveredArtists map[int64]string
	ambiguousFiles   map[int64]bool
	store            *Store
	mediaDir         string
	downloadsDir     string
	prober           AudioProber
	fingerprinter    Fingerprinter
	acoustid         *AcoustIDClient
	secrets          *securestore.Store
	brainz           *musicbrainzStore
	audioMu          sync.RWMutex
	audio            AudioSource
	audioSources     map[string]AudioSource
	topBaseURL       string
	artworkDir       string
	artworkMu        sync.Mutex
	artworkLocks     map[string]*sync.Mutex
	scheduleRunner   ScheduleRunner
	fileMu           sync.Mutex
	// editJobMu serializes whole edit jobs with each other while fileMu is
	// narrowed to each file's publish/edit window. It keeps two durable edit
	// jobs from interleaving even though scans and imports may run between
	// their files.
	editJobMu  sync.Mutex
	scheduleMu sync.Mutex

	// transcodeSem bounds simultaneous ffmpeg conversions. It is created
	// lazily (transcodeSlots) so hand-built test Services work too; it is
	// never replaced after creation. transcodeMu guards the lazy init.
	transcodeMu      sync.Mutex
	transcodeSem     chan struct{}
	transcodeActive  atomic.Int64
	playbackDirect   atomic.Int64
	playbackLive     atomic.Int64
	playbackOffset   atomic.Int64
	streamFillFailed atomic.Int64

	// streamFill* owns detached cache fills independently of request contexts.
	// Add and shutdown are serialized by streamFillMu so Wait cannot race a new
	// Add after closure. The semaphore above remains the single four-process
	// limit shared by live and background FFmpeg conversions.
	streamFillMu     sync.Mutex
	streamFillCtx    context.Context
	streamFillCancel context.CancelFunc
	streamFillWG     sync.WaitGroup
	streamFills      map[string]struct{}
	streamFillClosed bool
}

func (s *Service) SetDownloadsDir(dir string) { s.downloadsDir = dir }

// transcodeSlots lazily creates the bounded conversion semaphore so
// hand-built test Services keep working; the channel is never replaced after
// creation. The transcodeMu field guards only this lazy init.
func (s *Service) transcodeSlots() chan struct{} {
	s.transcodeMu.Lock()
	defer s.transcodeMu.Unlock()
	if s.transcodeSem == nil {
		s.transcodeSem = make(chan struct{}, maxTranscodes)
	}
	return s.transcodeSem
}

// acquireTranscodeSlot reserves one ffmpeg conversion slot. A caller that
// cannot take a slot immediately waits a bounded, ctx-aware grace period for
// a bursting client, then fails with an honest busy error instead of
// queueing unbounded work. The returned release func is idempotent so a
// double Close can never underflow the semaphore.
func (s *Service) acquireTranscodeSlot(ctx context.Context) (func(), error) {
	slots := s.transcodeSlots()
	select {
	case slots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
		timer := time.NewTimer(transcodeGracePeriod)
		defer timer.Stop()
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
			return nil, &Error{Code: "music_transcode_busy", Message: "The server is already converting too many songs. Wait a moment and try again."}
		}
	}
	s.transcodeActive.Add(1)
	released := false
	return func() {
		if released {
			return
		}
		released = true
		<-slots
		s.transcodeActive.Add(-1)
	}, nil
}

func (s *Service) SetArtworkDir(dir string) { s.artworkDir = dir }

func NewService(db *sql.DB, mediaDir string) *Service {
	brainz := &musicbrainzStore{db: db}
	client := New()
	client.SetCache(brainz)
	client.SetCooldownStore(brainz)
	catalog := newITunesCatalog()
	return &Service{client: client, itunes: catalog, itunester: catalog, store: NewStore(db), mediaDir: mediaDir, prober: FFprobeTagger{}, fingerprinter: NewChromaprint(), acoustid: NewAcoustID(), brainz: brainz}
}

func NewServiceWithClient(db *sql.DB, client *Client, mediaDir string) *Service {
	brainz := &musicbrainzStore{db: db}
	if client != nil {
		client.SetCache(brainz)
		client.SetCooldownStore(brainz)
	}
	return &Service{client: client, store: NewStore(db), mediaDir: mediaDir, prober: FFprobeTagger{}, fingerprinter: NewChromaprint(), acoustid: NewAcoustID(), brainz: brainz}
}

// SetiTunesClient replaces the iTunes track-search client. Production wiring
// enables the public client; tests leave it unset so matching never contacts
// the network unless a test injects its own fake.
func (s *Service) SetiTunesClient(client iTunester) {
	s.itunester = client
}

// EnableiTunes attaches the default public iTunes track-search client.
// Production startup calls this once; tests inject fakes with SetiTunesClient
// instead.
func (s *Service) EnableiTunes() {
	s.itunester = newITunesCatalog()
}

func (s *Service) SetProber(prober AudioProber) {
	if prober != nil {
		s.prober = prober
	}
}

func (s *Service) SetFingerprinter(fingerprinter Fingerprinter) {
	if fingerprinter != nil {
		s.fingerprinter = fingerprinter
	}
}

// RecoverScans marks scans interrupted by a restart so they never appear to be
// running forever. A queued, matching, fingerprinting or organizing request is
// put back in the queue with an explicit message; partial matched rows are
// preserved and the durable worker resumes the work. Nothing is silently
// reported as completed.
func (s *Service) RecoverScans(ctx context.Context) error {
	_, err := s.store.db.ExecContext(ctx, `UPDATE music_scans SET state='failed', phase='failed', error='The scan was interrupted by a restart.', updated_at=unixepoch() WHERE state='scanning';
		UPDATE music_scans SET phase=CASE WHEN request='finalize' THEN 'organizing' WHEN request='match' THEN 'matching' ELSE phase END,
			progress_total=CASE WHEN request='finalize' THEN MAX((SELECT COUNT(*) FROM music_scan_files f WHERE f.scan_id=music_scans.id AND f.finalize_requested=1),matched_count,1) WHEN request='match' THEN MAX(unresolved_count,1) ELSE MAX(progress_total,1) END,
			progress_done=0,
			message='The workflow was interrupted by a restart and will resume from the saved state.',
			work_owner='', work_until=0, current_path='', updated_at=unixepoch() WHERE request<>'' AND state IN ('review','completed','failed');
		UPDATE music_scans SET work_owner='', work_until=0 WHERE request='';
		UPDATE music_edit_jobs SET state='failed',error='The edit was interrupted. Inspect the source, output and retained files before retrying.',updated_at=unixepoch() WHERE state='running'`)
	return err
}

func (s *Service) SearchArtists(ctx context.Context, query string, page int) (SearchResults, error) {
	if !ValidQuery(query, page) {
		return SearchResults{}, ErrInvalidInput
	}
	results, err := s.client.SearchArtists(ctx, strings.TrimSpace(query), page)
	if err != nil {
		return SearchResults{}, err
	}
	for i := range results.Items {
		if _, err := s.store.ArtistByMusicBrainzID(ctx, results.Items[i].MusicBrainzID); err == nil {
			results.Items[i].InLibrary = true
		} else if !errors.Is(err, sql.ErrNoRows) {
			return SearchResults{}, err
		}
	}
	return results, nil
}

// AddArtist is idempotent: a repeated add returns the saved artist without
// contacting MusicBrainz, so a retry survives a provider outage.
func (s *Service) AddArtist(ctx context.Context, mbid string, monitored bool) (Artist, bool, error) {
	if !ValidMBID(mbid) {
		return Artist{}, false, ErrInvalidInput
	}
	if existing, err := s.store.ArtistByMusicBrainzID(ctx, mbid); err == nil {
		return existing, false, nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return Artist{}, false, err
	}
	artist, err := s.client.Artist(ctx, mbid)
	if err != nil {
		return Artist{}, false, err
	}
	albums, err := s.client.ArtistAlbums(ctx, mbid)
	if err != nil {
		return Artist{}, false, err
	}
	artist.Monitored = monitored
	saved, err := s.store.SaveArtist(ctx, artist, albums)
	if err != nil {
		return Artist{}, false, err
	}
	return saved, true, nil
}

func (s *Service) ListArtists(ctx context.Context, query string, page int) (ArtistPage, error) {
	return s.store.ListArtists(ctx, query, page)
}

func (s *Service) ListAllArtists(ctx context.Context, query string) (ArtistPage, error) {
	return s.store.ListAllArtists(ctx, query)
}

func (s *Service) ListAlbums(ctx context.Context, query string, page, limit int) (AlbumPage, error) {
	return s.store.ListAlbums(ctx, query, page, limit)
}

func (s *Service) ListTracks(ctx context.Context, query string, page, limit int) (ArtistTrackPage, error) {
	return s.store.ListTracks(ctx, query, page, limit)
}

func (s *Service) ListFiles(ctx context.Context, page int) (MusicFilePage, error) {
	return s.store.ListFiles(ctx, page)
}

// ArtistTracks returns tracks with registered files for one artist.
func (s *Service) ArtistTracks(ctx context.Context, artistID int64, page, limit int) (ArtistTrackPage, error) {
	return s.store.ArtistTracks(ctx, artistID, page, limit)
}

func (s *Service) Artist(ctx context.Context, id int64) (ArtistDetails, error) {
	artist, err := s.store.Artist(ctx, id)
	if err != nil {
		return ArtistDetails{}, err
	}
	albums, err := s.store.Albums(ctx, id)
	if err != nil {
		return ArtistDetails{}, err
	}
	return ArtistDetails{Artist: artist, Albums: albums}, nil
}

// Album returns the saved tracks, loading them from MusicBrainz on first open.
func (s *Service) Album(ctx context.Context, id int64) (AlbumDetails, error) {
	album, err := s.store.Album(ctx, id)
	if err != nil {
		return AlbumDetails{}, err
	}
	tracks, err := s.store.Tracks(ctx, id)
	if err != nil {
		return AlbumDetails{}, err
	}
	if len(tracks) == 0 {
		var loaded bool
		if err := s.store.db.QueryRowContext(ctx, `SELECT tracks_loaded FROM music_albums WHERE id=?`, id).Scan(&loaded); err != nil {
			return AlbumDetails{}, err
		}
		if loaded || IsLocalMusicID(album.MusicBrainzID) {
			// A tag-derived album has no provider identity to load from.
			files, err := s.store.albumFiles(ctx, id)
			return AlbumDetails{Album: album, Tracks: []Track{}, Files: files}, err
		}
		tracks, err = s.loadTracks(ctx, album)
		if err != nil {
			return AlbumDetails{}, err
		}
	}
	files, err := s.store.albumFiles(ctx, id)
	return AlbumDetails{Album: album, Tracks: tracks, Files: files}, err
}

func (s *Service) loadTracks(ctx context.Context, album Album) ([]Track, error) {
	tracks, err := s.providerAlbumTracks(ctx, album.MusicBrainzID)
	if err != nil {
		return nil, err
	}
	if err := s.store.saveTracks(ctx, album.ID, tracks, true); err != nil {
		return nil, err
	}
	return s.store.Tracks(ctx, album.ID)
}

func (s *Service) providerAlbumTracks(ctx context.Context, mbid string) ([]Track, error) {
	releases, err := s.client.ReleaseGroupReleases(ctx, mbid)
	if err != nil {
		return nil, err
	}
	if len(releases) == 0 {
		return nil, &Error{Code: "music_not_found", Message: "MusicBrainz has no releases for this album."}
	}
	chosen := releases[0]
	for _, release := range releases[1:] {
		if betterRelease(release, chosen) {
			chosen = release
		}
	}
	return s.client.ReleaseTracks(ctx, chosen.ID)
}

// betterRelease prefers an official release, then the earliest known date.
func betterRelease(candidate, current mbRelease) bool {
	candidateOfficial := strings.EqualFold(candidate.Status, "Official")
	currentOfficial := strings.EqualFold(current.Status, "Official")
	if candidateOfficial != currentOfficial {
		return candidateOfficial
	}
	if candidate.Date == "" {
		return false
	}
	if current.Date == "" {
		return true
	}
	return candidate.Date < current.Date
}
