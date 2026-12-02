package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/faaaaq/ReelScarey/internal/auth"
	"github.com/faaaaq/ReelScarey/internal/config"
	"github.com/faaaaq/ReelScarey/internal/database"
	"github.com/faaaaq/ReelScarey/internal/releaseguard"
	"github.com/faaaaq/ReelScarey/internal/securestore"
	"github.com/faaaaq/ReelScarey/internal/transfer"
)

func TestReleaseExclusionsAPIRoundTrip(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, e := database.Open(ctx, dir)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	accounts, e := auth.New(ctx, db, dir)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := securestore.SecretFile(filepath.Join(dir, "setup-token"), 32, false)
	if e != nil {
		t.Fatal(e)
	}
	session, e := accounts.Setup(ctx, "testadmin", "test-only-password", base64.RawURLEncoding.EncodeToString(raw))
	if e != nil {
		t.Fatal(e)
	}
	secrets, e := securestore.New(ctx, db, dir)
	if e != nil {
		t.Fatal(e)
	}
	cfg := config.Config{ConfigDir: dir, MediaDir: t.TempDir(), DownloadsDir: t.TempDir(), PublicURL: "http://example.com"}
	workflow := transfer.New(db, secrets, cfg, transfer.NewQBittorrent(), transfer.NewTorznab())
	handler := New(db, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), fstest.MapFS{"index.html": {Data: []byte("ReelScarey")}}, "test", Dependencies{Auth: accounts, Transfer: workflow})

	for _, endpoint := range []struct{ method, path, body string }{
		{"GET", "/api/v1/releases/exclusions", ""},
		{"POST", "/api/v1/releases/exclusions", `{"library_key":"movies","pattern":"cam"}`},
		{"DELETE", "/api/v1/releases/exclusions/1", ""},
	} {
		if out := request(handler, endpoint.method, endpoint.path, endpoint.body, nil, false); out.Code != 401 {
			t.Fatalf("%s %s is not administrator-only: %d", endpoint.method, endpoint.path, out.Code)
		}
	}
	if out := request(handler, "POST", "/api/v1/releases/exclusions", `{"library_key":"movies","pattern":"cam"}`, &session, false); out.Code != 403 {
		t.Fatalf("write without CSRF was accepted: %d", out.Code)
	}
	for _, body := range []string{
		`{"library_key":"bogus","pattern":"cam"}`,
		`{"library_key":"movies","pattern":"   "}`,
	} {
		if out := request(handler, "POST", "/api/v1/releases/exclusions", body, &session, true); out.Code != 400 {
			t.Fatalf("invalid rule %s was accepted: %d %s", body, out.Code, out.Body)
		}
	}

	out := request(handler, "POST", "/api/v1/releases/exclusions", `{"library_key":"movies","pattern":"German DL"}`, &session, true)
	var created releaseguard.Exclusion
	if out.Code != 201 || json.Unmarshal(out.Body.Bytes(), &created) != nil || created.ID < 1 || created.LibraryKey != "movies" {
		t.Fatalf("create: %d %s", out.Code, out.Body)
	}
	if out := request(handler, "POST", "/api/v1/releases/exclusions", `{"library_key":"movies","pattern":"german-dl"}`, &session, true); out.Code != 400 {
		t.Fatalf("duplicate rule was accepted: %d %s", out.Code, out.Body)
	}
	out = request(handler, "GET", "/api/v1/releases/exclusions", "", &session, false)
	var list struct {
		Items []releaseguard.Exclusion `json:"items"`
	}
	if out.Code != 200 || json.Unmarshal(out.Body.Bytes(), &list) != nil || len(list.Items) != 1 || list.Items[0].Pattern != "German DL" {
		t.Fatalf("list: %d %s", out.Code, out.Body)
	}
	if out := request(handler, "DELETE", "/api/v1/releases/exclusions/"+itoa64(created.ID), "", &session, true); out.Code != 200 {
		t.Fatalf("remove: %d %s", out.Code, out.Body)
	}
	out = request(handler, "GET", "/api/v1/releases/exclusions", "", &session, false)
	if json.Unmarshal(out.Body.Bytes(), &list) != nil || len(list.Items) != 0 {
		t.Fatalf("removed rule still listed: %s", out.Body)
	}
	if out := request(handler, "DELETE", "/api/v1/releases/exclusions/not-a-number", "", &session, true); out.Code != 400 {
		t.Fatalf("invalid id: %d", out.Code)
	}
	if out := request(handler, "GET", "/api/v1/releases/exclusions/1", "", &session, false); out.Code != 405 || !strings.Contains(out.Body.String(), "DELETE") {
		t.Fatalf("read on the entry route: %d %s", out.Code, out.Body)
	}
}

func itoa64(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}
