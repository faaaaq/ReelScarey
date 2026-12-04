package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/faaaaq/ReelScarey/internal/metadata"
)

func radarrBackupZip(t *testing.T) []byte {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "radarr.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`CREATE TABLE Movies(Id INTEGER PRIMARY KEY, TmdbId INTEGER, Title TEXT, Year INTEGER, Monitored INTEGER);
		INSERT INTO Movies(Id,TmdbId,Title,Year,Monitored) VALUES(1,11,'Canonical provider title',2020,1)`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	body, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	w, err := zw.Create("radarr.db")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.Write(body); err != nil {
		t.Fatal(err)
	}
	if err = zw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func rawRequest(handler http.Handler, path string, body []byte, contentType, token, csrf string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", path, bytes.NewReader(body))
	r.Header.Set("Content-Type", contentType)
	r.Header.Set("X-CSRF-Token", csrf)
	r.AddCookie(&http.Cookie{Name: cookieName, Value: token})
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w
}

func TestArrBackupPreviewAndApply(t *testing.T) {
	provider := &testProvider{}
	handler, db, accounts, code := rawFixture(t, provider)
	session, err := accounts.Setup(context.Background(), "testadmin", "test-only-password", code)
	if err != nil {
		t.Fatal(err)
	}
	if out := request(handler, "PUT", "/api/v1/providers/tmdb", `{"token":"test-only-valid-provider-token"}`, &session, true); out.Code != 200 {
		t.Fatal(out.Code, out.Body.String())
	}
	backup := radarrBackupZip(t)
	out := rawRequest(handler, "/api/v1/library/import/backup/preview", backup, "application/zip", session.Token, session.CSRFToken)
	if out.Code != 200 {
		t.Fatal(out.Code, out.Body.String())
	}
	var preview struct {
		Source string `json:"source"`
		Items  []struct {
			Kind      string `json:"kind"`
			TMDbID    int64  `json:"tmdb_id"`
			Monitored bool   `json:"monitored"`
			InLibrary bool   `json:"in_library"`
		} `json:"items"`
	}
	if err = json.Unmarshal(out.Body.Bytes(), &preview); err != nil || preview.Source != "radarr" || len(preview.Items) != 1 || preview.Items[0].TMDbID != 11 || preview.Items[0].InLibrary {
		t.Fatal(out.Body.String(), err)
	}
	out = request(handler, "POST", "/api/v1/library/import/backup/apply", `{"items":[{"kind":"movie","tmdb_id":11,"monitored":true}]}`, &session, true)
	if out.Code != 200 || !bytes.Contains(out.Body.Bytes(), []byte(`"added":1`)) {
		t.Fatal(out.Code, out.Body.String())
	}
	var monitored int
	if err = db.QueryRow(`SELECT monitored FROM media_items WHERE kind='movie' AND tmdb_id=11`).Scan(&monitored); err != nil || monitored != 1 {
		t.Fatal("the backup movie was not added", monitored, err)
	}
	out = request(handler, "POST", "/api/v1/library/import/backup/apply", `{"items":[{"kind":"movie","tmdb_id":11,"monitored":true}]}`, &session, true)
	if out.Code != 200 || !bytes.Contains(out.Body.Bytes(), []byte(`"skipped":1`)) {
		t.Fatal(out.Code, out.Body.String())
	}
}

func sonarrBackupZip(t *testing.T) []byte {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "sonarr.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`CREATE TABLE Series(Id INTEGER PRIMARY KEY, TvdbId INTEGER, Title TEXT, Year INTEGER, Monitored INTEGER);
		INSERT INTO Series(Id,TvdbId,Title,Year,Monitored) VALUES(1,100,'Fixture show',2020,1)`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	body, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	w, err := zw.Create("sonarr.db")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.Write(body); err != nil {
		t.Fatal(err)
	}
	if err = zw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestArrSonarrBackupPreviewAndApply(t *testing.T) {
	handler, db, accounts, code := rawFixture(t, &tvProvider{})
	session, err := accounts.Setup(context.Background(), "testadmin", "test-only-password", code)
	if err != nil {
		t.Fatal(err)
	}
	if out := request(handler, "PUT", "/api/v1/providers/tmdb", `{"token":"test-only-valid-provider-token"}`, &session, true); out.Code != 200 {
		t.Fatal(out.Code, out.Body.String())
	}
	backup := sonarrBackupZip(t)
	out := rawRequest(handler, "/api/v1/library/import/backup/preview", backup, "application/zip", session.Token, session.CSRFToken)
	if out.Code != 200 || !bytes.Contains(out.Body.Bytes(), []byte(`"tmdb_id":42`)) {
		t.Fatal(out.Code, out.Body.String())
	}
	out = request(handler, "POST", "/api/v1/library/import/backup/apply", `{"items":[{"kind":"series","tvdb_id":100,"monitored":true}]}`, &session, true)
	if out.Code != 200 || !bytes.Contains(out.Body.Bytes(), []byte(`"added":1`)) {
		t.Fatal(out.Code, out.Body.String())
	}
	var id int64
	if err = db.QueryRow(`SELECT id FROM media_items WHERE kind='series' AND tmdb_id=42`).Scan(&id); err != nil {
		t.Fatal("the Sonarr show was not added", err)
	}
}

func TestArrCalendarPreviewAndApply(t *testing.T) {
	handler, db, accounts, code := rawFixture(t, &testProvider{})
	session, err := accounts.Setup(context.Background(), "testadmin", "test-only-password", code)
	if err != nil {
		t.Fatal(err)
	}
	if out := request(handler, "PUT", "/api/v1/providers/tmdb", `{"token":"test-only-valid-provider-token"}`, &session, true); out.Code != 200 {
		t.Fatal(out.Code, out.Body.String())
	}
	calendar := []byte("BEGIN:VCALENDAR\r\nX-WR-CALNAME:Radarr Movies Calendar\r\nBEGIN:VEVENT\r\nSUMMARY:Search fixture (Theatrical Release)\r\nDTSTART;VALUE=DATE:20261110\r\nUID:Radarr_movie_11_cinemas\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n")
	out := rawRequest(handler, "/api/v1/library/import/backup/preview", calendar, "text/calendar", session.Token, session.CSRFToken)
	if out.Code != 200 || !bytes.Contains(out.Body.Bytes(), []byte(`"source":"radarr-ical"`)) || !bytes.Contains(out.Body.Bytes(), []byte(`"tmdb_id":11`)) || !bytes.Contains(out.Body.Bytes(), []byte(`"date":"2026-11-10"`)) {
		t.Fatal(out.Code, out.Body.String())
	}
	out = request(handler, "POST", "/api/v1/library/import/backup/apply", `{"items":[{"kind":"movie","tmdb_id":11,"monitored":true}]}`, &session, true)
	if out.Code != 200 || !bytes.Contains(out.Body.Bytes(), []byte(`"added":1`)) {
		t.Fatal(out.Code, out.Body.String())
	}
	var monitored int
	if err = db.QueryRow(`SELECT monitored FROM media_items WHERE kind='movie' AND tmdb_id=11`).Scan(&monitored); err != nil || monitored != 1 {
		t.Fatal("the calendar movie was not added", monitored, err)
	}
}

func TestArrBackupRejectsInvalidZip(t *testing.T) {
	handler, _, accounts, code := rawFixture(t, &testProvider{})
	session, err := accounts.Setup(context.Background(), "testadmin", "test-only-password", code)
	if err != nil {
		t.Fatal(err)
	}
	out := rawRequest(handler, "/api/v1/library/import/backup/preview", []byte("not a zip"), "application/zip", session.Token, session.CSRFToken)
	if out.Code != 400 {
		t.Fatalf("%d %s", out.Code, out.Body)
	}
}

// arrInvalidMovieProvider returns metadata that the library rejects, so the
// apply handler fails after the provider call.
type arrInvalidMovieProvider struct{ testProvider }

func (p *arrInvalidMovieProvider) Movie(context.Context, string, int64) (metadata.Movie, error) {
	return metadata.Movie{TMDbID: 11}, nil
}

// arrInvalidSeriesProvider returns metadata that the library rejects.
type arrInvalidSeriesProvider struct{ tvProvider }

func (p *arrInvalidSeriesProvider) Series(context.Context, string, int64) (metadata.Series, error) {
	return metadata.Series{}, nil
}

// arrFailTVDBProvider fails TVDB identity resolution.
type arrFailTVDBProvider struct{ tvProvider }

func (p *arrFailTVDBProvider) FindTVDB(context.Context, string, string) (metadata.ExternalTitle, error) {
	return metadata.ExternalTitle{}, &metadata.Error{Code: "tvdb_unavailable", Message: "Provider offline."}
}

// TestArrApplyReportsMonitoringFailure keeps the honest, actionable outcome
// when a show is added but its future-only monitoring write fails.
func TestArrApplyReportsMonitoringFailure(t *testing.T) {
	handler, db, accounts, code := rawFixture(t, &tvProvider{})
	session, err := accounts.Setup(context.Background(), "testadmin", "test-only-password", code)
	if err != nil {
		t.Fatal(err)
	}
	if out := request(handler, "PUT", "/api/v1/providers/tmdb", `{"token":"test-only-valid-provider-token"}`, &session, true); out.Code != 200 {
		t.Fatal(out.Code, out.Body.String())
	}
	if _, err := db.Exec(`CREATE TRIGGER arr_monitor_failure BEFORE UPDATE ON media_items WHEN NEW.kind = 'series' BEGIN SELECT RAISE(ABORT, 'fixture monitoring failure'); END`); err != nil {
		t.Fatal(err)
	}
	out := request(handler, "POST", "/api/v1/library/import/backup/apply", `{"items":[{"kind":"series","tmdb_id":42,"monitored":true}]}`, &session, true)
	if out.Code != 200 {
		t.Fatalf("%d %s", out.Code, out.Body.String())
	}
	if !bytes.Contains(out.Body.Bytes(), []byte(`"added":1`)) {
		t.Fatalf("the show should have been added: %s", out.Body.String())
	}
	var body struct {
		Errors []struct {
			Title   string `json:"title"`
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(out.Body.Bytes(), &body); err != nil {
		t.Fatal(err, out.Body.String())
	}
	if len(body.Errors) != 1 {
		t.Fatalf("errors = %+v", body.Errors)
	}
	want := "The show was added, but future-only monitoring could not be applied. Review its monitoring settings."
	if body.Errors[0].Message != want {
		t.Fatalf("message = %q, want %q", body.Errors[0].Message, want)
	}
	if bytes.Contains(out.Body.Bytes(), []byte("fixture monitoring failure")) {
		t.Fatalf("response exposed internal detail: %s", out.Body.String())
	}
}

// TestArrApplyHidesInternalErrors checks that per-title failures in the backup
// apply review never expose provider, SQL or filesystem detail.
func TestArrApplyHidesInternalErrors(t *testing.T) {
	for _, test := range []struct {
		name        string
		provider    metadata.MovieProvider
		body        string
		wantTitle   string
		wantMessage string
	}{
		{
			name: "movie lookup", provider: &testProvider{fail: true},
			body:        `{"items":[{"kind":"movie","tmdb_id":11,"monitored":true}]}`,
			wantTitle:   "TMDb 11",
			wantMessage: "This movie could not be matched to TMDb. Add it manually.",
		},
		{
			name: "movie add", provider: &arrInvalidMovieProvider{},
			body:        `{"items":[{"kind":"movie","tmdb_id":11,"monitored":true}]}`,
			wantTitle:   "",
			wantMessage: "This movie could not be added to the library. Try again.",
		},
		{
			name: "series lookup", provider: &tvProvider{testProvider: testProvider{fail: true}},
			body:        `{"items":[{"kind":"series","tmdb_id":42,"monitored":true}]}`,
			wantTitle:   "TMDb 42",
			wantMessage: "This show could not be matched to TMDb. Add it manually.",
		},
		{
			name: "series add", provider: &arrInvalidSeriesProvider{},
			body:        `{"items":[{"kind":"series","tmdb_id":42,"monitored":true}]}`,
			wantTitle:   "",
			wantMessage: "This show could not be added to the library. Try again.",
		},
		{
			name: "tvdb resolve", provider: &arrFailTVDBProvider{},
			body:        `{"items":[{"kind":"series","tvdb_id":100,"monitored":true}]}`,
			wantTitle:   "TVDB 100",
			wantMessage: "This show's TVDB ID could not be resolved. Add it manually.",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			handler, _, accounts, code := rawFixture(t, test.provider)
			session, err := accounts.Setup(context.Background(), "testadmin", "test-only-password", code)
			if err != nil {
				t.Fatal(err)
			}
			if out := request(handler, "PUT", "/api/v1/providers/tmdb", `{"token":"test-only-valid-provider-token"}`, &session, true); out.Code != 200 {
				t.Fatal(out.Code, out.Body.String())
			}
			out := request(handler, "POST", "/api/v1/library/import/backup/apply", test.body, &session, true)
			if out.Code != 200 {
				t.Fatalf("%d %s", out.Code, out.Body.String())
			}
			var body struct {
				Errors []struct {
					Title   string `json:"title"`
					Message string `json:"message"`
				} `json:"errors"`
			}
			if err := json.Unmarshal(out.Body.Bytes(), &body); err != nil {
				t.Fatal(err, out.Body.String())
			}
			if len(body.Errors) != 1 {
				t.Fatalf("errors = %+v", body.Errors)
			}
			if body.Errors[0].Message != test.wantMessage {
				t.Fatalf("message = %q, want %q", body.Errors[0].Message, test.wantMessage)
			}
			if test.wantTitle != "" && body.Errors[0].Title != test.wantTitle {
				t.Fatalf("title = %q, want %q", body.Errors[0].Title, test.wantTitle)
			}
			for _, detail := range []string{"Provider offline.", "tmdb_unavailable", "tvdb_unavailable", "invalid movie metadata", "invalid series metadata"} {
				if bytes.Contains(out.Body.Bytes(), []byte(detail)) {
					t.Fatalf("response exposed internal detail %q: %s", detail, out.Body.String())
				}
			}
		})
	}
}
