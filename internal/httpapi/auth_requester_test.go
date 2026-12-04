package httpapi

import (
	"bytes"
	"context"
	"crypto/tls"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/faaaaq/ReelScarey/internal/config"
	"github.com/faaaaq/ReelScarey/internal/database"
)

func TestSessionCookieFlags(t *testing.T) {
	for _, test := range []struct {
		name   string
		config config.Config
		tls    bool
		secure bool
	}{
		{"plain HTTP LAN", config.Config{ListenAddr: "0.0.0.0:8787", PublicURL: "http://media.lan:8787"}, false, false},
		{"HTTPS public URL", config.Config{ListenAddr: "0.0.0.0:8787", PublicURL: "https://media.example.com"}, false, true},
		{"TLS request", config.Config{}, true, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := &Server{config: test.config}
			request := httptest.NewRequest(http.MethodGet, "/api/v1/auth/session", nil)
			if test.tls {
				request.TLS = &tls.ConnectionState{}
			}
			recorder := httptest.NewRecorder()
			server.cookie(recorder, request, "test-token", time.Now().Add(time.Hour).Unix())
			cookies := recorder.Result().Cookies()
			if len(cookies) != 1 {
				t.Fatalf("cookies: %v", cookies)
			}
			cookie := cookies[0]
			if cookie.Name != cookieName || !cookie.HttpOnly || cookie.Path != "/" || cookie.SameSite != http.SameSiteStrictMode {
				t.Fatalf("cookie flags: %+v", cookie)
			}
			if cookie.Secure != test.secure {
				t.Fatalf("Secure = %v, want %v", cookie.Secure, test.secure)
			}
		})
	}
}

func TestInsecureBindWarningLoggedOnceAtStartup(t *testing.T) {
	dir := t.TempDir()
	db, err := database.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	var output bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&output, &slog.HandlerOptions{Level: slog.LevelWarn}))
	handler := New(db, config.Config{ConfigDir: dir, MediaDir: "/media", DownloadsDir: "/downloads", ListenAddr: "0.0.0.0:8787", PublicURL: "http://media.lan:8787"}, logger, fstest.MapFS{"index.html": {Data: []byte("app shell")}}, "test", Dependencies{})
	if got := strings.Count(output.String(), "insecure bind"); got != 1 {
		t.Fatalf("warning count at startup = %d, want 1\n%s", got, output.String())
	}
	if !strings.Contains(output.String(), "REELSCAREY_PUBLIC_URL") {
		t.Fatalf("warning does not mention REELSCAREY_PUBLIC_URL: %s", output.String())
	}
	for range 3 {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	}
	if got := strings.Count(output.String(), "insecure bind"); got != 1 {
		t.Fatalf("warning repeated per request: %d\n%s", got, output.String())
	}
}

func TestInsecureBindWarningEligibility(t *testing.T) {
	for _, test := range []struct {
		name   string
		config config.Config
		want   bool
	}{
		{"loopback HTTP", config.Config{ListenAddr: "127.0.0.1:8787", PublicURL: "http://localhost:8787"}, false},
		{"LAN HTTP", config.Config{ListenAddr: "0.0.0.0:8787", PublicURL: "http://media.lan:8787"}, true},
		{"LAN HTTPS", config.Config{ListenAddr: "0.0.0.0:8787", PublicURL: "https://media.example.com"}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := insecureBindWarning(test.config); got != test.want {
				t.Fatalf("insecureBindWarning = %v, want %v", got, test.want)
			}
		})
	}
}

func TestRequesterRoutesAreReviewed(t *testing.T) {
	want := []string{
		"/api/v1/requester/search/movies",
		"/api/v1/requester/search/series",
		"/api/v1/requester/requests",
		"/api/v1/requester/discord",
		"/api/v1/requester/password",
		"/api/v1/requester/lists",
		"/api/v1/requester/lists/{id}",
		"/api/v1/requester/lists/{id}/refresh",
		"/api/v1/requester/imdb-csv",
		"/api/v1/requester/requests/{id}/notification/retry",
	}
	got := make([]string, 0, len(requesterRoutes))
	for _, route := range requesterRoutes {
		got = append(got, route.pattern)
		if !strings.HasPrefix(route.pattern, "/api/v1/requester/") {
			t.Errorf("requester route outside the authorized prefix: %s", route.pattern)
		}
		if route.handler == nil {
			t.Errorf("requester route without a handler: %s", route.pattern)
		}
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("the requester route table changed; review the authorization boundary before extending it\n got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
