package httpapi

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

var appRoutePathPattern = regexp.MustCompile(`path="([^"]+)"`)

// appRoutePaths reads the client-side route table from App.tsx so a page that
// is added there cannot be left out of the direct-load SPA fallback.
func appRoutePaths(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "web", "src", "App.tsx"))
	if err != nil {
		t.Fatal(err)
	}
	var routes []string
	for _, match := range appRoutePathPattern.FindAllStringSubmatch(string(raw), -1) {
		route := match[1]
		if route == "*" {
			continue
		}
		if !strings.HasPrefix(route, "/") {
			// App.tsx's only nested route group is /music.
			route = "/music/" + route
		}
		routes = append(routes, route)
	}
	if len(routes) < 40 {
		t.Fatalf("App.tsx route scan found only %d routes; the scan needs updating", len(routes))
	}
	return routes
}

func appRouteURL(pattern string) string {
	return strings.NewReplacer(":id", "1", ":section", "general").Replace(pattern)
}

func TestEveryAppRouteServesIndex(t *testing.T) {
	handler := frontend(fstest.MapFS{"index.html": {Data: []byte("app shell")}})
	for _, pattern := range appRoutePaths(t) {
		target := appRouteURL(pattern)
		t.Run(pattern, func(t *testing.T) {
			for _, requestPath := range []string{target, target + "?tab=review"} {
				recorder := httptest.NewRecorder()
				handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, requestPath, nil))
				if recorder.Code != http.StatusOK || recorder.Body.String() != "app shell" {
					t.Errorf("direct GET %s: %d %q", requestPath, recorder.Code, recorder.Body.String())
				}
			}
		})
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/does-not-exist", nil))
	if recorder.Code != http.StatusNotFound {
		t.Errorf("unknown client route: %d", recorder.Code)
	}
	if recorder.Body.String() != "app shell" {
		t.Errorf("unknown client route should still render the shell: %q", recorder.Body.String())
	}
}

func TestJobMonitorDeepLinks(t *testing.T) {
	handler := frontend(fstest.MapFS{"index.html": {Data: []byte("app shell")}})
	for _, target := range []string{"/jobs/p1", "/jobs/zzzz-degraded", "/jobs/a.b_c~d", "/jobs/42"} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, target, nil))
		if recorder.Code != http.StatusOK || recorder.Body.String() != "app shell" {
			t.Errorf("direct GET %s: %d %q", target, recorder.Code, recorder.Body.String())
		}
	}
	for _, target := range []string{"/jobs/../x", "/jobs/", "/jobs/a/b", "/jobs/%2e%2e/x", "/jobs/bad$id", "/jobs/."} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, target, nil))
		if recorder.Code == http.StatusOK {
			t.Errorf("direct GET %s should not be a page: %d", target, recorder.Code)
		}
	}
}

func TestFrontendAssetCompression(t *testing.T) {
	body := []byte(strings.Repeat(".vendor{color:#123456}\n", 256))
	assets := fstest.MapFS{
		"index.html":        {Data: []byte("app shell")},
		"assets/vendor.css": {Data: body},
		"assets/small.css":  {Data: []byte("a{color:red}")},
		"assets/logo.png":   {Data: body},
	}
	handler := frontend(assets)
	serve := func(t *testing.T, target, acceptEncoding string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(http.MethodGet, target, nil)
		if acceptEncoding != "" {
			request.Header.Set("Accept-Encoding", acceptEncoding)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder
	}

	t.Run("gzip", func(t *testing.T) {
		recorder := serve(t, "/assets/vendor.css", "gzip")
		if recorder.Code != http.StatusOK {
			t.Fatalf("status: %d", recorder.Code)
		}
		if got := recorder.Header().Get("Content-Encoding"); got != "gzip" {
			t.Fatalf("Content-Encoding = %q, want gzip", got)
		}
		if got := recorder.Header().Get("Vary"); !strings.Contains(got, "Accept-Encoding") {
			t.Fatalf("Vary = %q, want Accept-Encoding", got)
		}
		if got, want := recorder.Header().Get("Content-Length"), strconv.Itoa(recorder.Body.Len()); got != want {
			t.Fatalf("Content-Length = %q, want %s", got, want)
		}
		if got := recorder.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/css") {
			t.Fatalf("Content-Type = %q, want text/css", got)
		}
		reader, err := gzip.NewReader(bytes.NewReader(recorder.Body.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := io.ReadAll(reader)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(decoded, body) {
			t.Fatalf("gzip body did not decode to the original %d bytes", len(body))
		}
		// The compressed form is cached per asset; the second request must
		// still return a complete, correct response.
		again := serve(t, "/assets/vendor.css", "gzip")
		if again.Code != http.StatusOK || !bytes.Equal(again.Body.Bytes(), recorder.Body.Bytes()) {
			t.Fatal("cached compressed asset response changed")
		}
	})

	t.Run("identity", func(t *testing.T) {
		recorder := serve(t, "/assets/vendor.css", "")
		if recorder.Code != http.StatusOK {
			t.Fatalf("status: %d", recorder.Code)
		}
		if got := recorder.Header().Get("Content-Encoding"); got != "" {
			t.Fatalf("Content-Encoding = %q, want none", got)
		}
		if !bytes.Equal(recorder.Body.Bytes(), body) {
			t.Fatal("identity body did not match the asset")
		}
	})

	t.Run("gzip disabled by client", func(t *testing.T) {
		recorder := serve(t, "/assets/vendor.css", "gzip;q=0")
		if got := recorder.Header().Get("Content-Encoding"); got != "" {
			t.Fatalf("Content-Encoding = %q, want none for gzip;q=0", got)
		}
		if !bytes.Equal(recorder.Body.Bytes(), body) {
			t.Fatal("client that disabled gzip received an encoded body")
		}
	})

	t.Run("small asset", func(t *testing.T) {
		recorder := serve(t, "/assets/small.css", "gzip")
		if got := recorder.Header().Get("Content-Encoding"); got != "" {
			t.Fatalf("small asset Content-Encoding = %q, want none", got)
		}
		if recorder.Body.String() != "a{color:red}" {
			t.Fatalf("small asset body: %q", recorder.Body.String())
		}
	})

	t.Run("already compressed type", func(t *testing.T) {
		recorder := serve(t, "/assets/logo.png", "gzip")
		if got := recorder.Header().Get("Content-Encoding"); got != "" {
			t.Fatalf("png Content-Encoding = %q, want none", got)
		}
		if got := recorder.Header().Get("Vary"); got != "" {
			t.Fatalf("png Vary = %q, want none", got)
		}
	})
}

func TestCompressedAssetKeepsSecurityHeaders(t *testing.T) {
	handler, _, _, _ := rawFixture(t, nil)
	for _, acceptEncoding := range []string{"gzip", "identity"} {
		request := httptest.NewRequest(http.MethodGet, "/assets/vendor.css", nil)
		request.Header.Set("Accept-Encoding", acceptEncoding)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s: status %d", acceptEncoding, recorder.Code)
		}
		for _, header := range []struct{ name, want string }{
			{"Content-Security-Policy", "default-src 'self'"},
			{"X-Content-Type-Options", "nosniff"},
			{"Referrer-Policy", "no-referrer"},
			{"X-Frame-Options", "DENY"},
		} {
			if got := recorder.Header().Get(header.name); !strings.Contains(got, header.want) {
				t.Fatalf("%s: %s = %q, want %q", acceptEncoding, header.name, got, header.want)
			}
		}
	}
}
