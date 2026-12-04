package discordbot

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func fixedClock(start time.Time) (func() time.Time, func(time.Duration)) {
	now := start
	return func() time.Time { return now }, func(d time.Duration) { now = now.Add(d) }
}

func TestInteractionLimiterWindowResets(t *testing.T) {
	clock, advance := fixedClock(time.Unix(1700000000, 0))
	l := newInteractionLimiter()
	l.now = clock
	for i := 0; i < interactionRateLimit; i++ {
		if allowed, _ := l.allow("203.0.113.1"); !allowed {
			t.Fatalf("request %d inside the window was rejected", i+1)
		}
	}
	allowed, retry := l.allow("203.0.113.1")
	if allowed {
		t.Fatal("request past the window limit was accepted")
	}
	if retry <= 0 || retry > interactionRateWindow {
		t.Fatalf("Retry-After hint is not bounded: %v", retry)
	}
	advance(interactionRateWindow - time.Second)
	if allowed, _ = l.allow("203.0.113.1"); allowed {
		t.Fatal("request inside the original window was accepted after a partial advance")
	}
	advance(time.Second)
	if allowed, _ = l.allow("203.0.113.1"); !allowed {
		t.Fatal("the window did not reset after it expired")
	}
	// Another address keeps its own independent window.
	if allowed, _ = l.allow("203.0.113.2"); !allowed {
		t.Fatal("a separate address inherited another window's count")
	}
}

func TestInteractionLimiterExpiresIdleAddresses(t *testing.T) {
	clock, advance := fixedClock(time.Unix(1700000000, 0))
	l := newInteractionLimiter()
	l.now = clock
	for i := 0; i < 25; i++ {
		l.allow(fmt.Sprintf("203.0.113.%d", i+1))
	}
	advance(interactionRateWindow + time.Second)
	l.allow("198.51.100.1")
	l.mu.Lock()
	size := len(l.windows)
	_, stale := l.windows["203.0.113.1"]
	l.mu.Unlock()
	if size != 1 || stale {
		t.Fatalf("expired addresses were not swept: size=%d stale=%v", size, stale)
	}
}

func TestInteractionLimiterEvictsOldestAddressAtCap(t *testing.T) {
	clock, advance := fixedClock(time.Unix(1700000000, 0))
	l := newInteractionLimiter()
	l.now = clock
	for i := 0; i < interactionRateAddresses; i++ {
		l.allow(fmt.Sprintf("address-%d", i))
		// Strictly increasing starts make the oldest address unambiguous.
		advance(time.Nanosecond)
	}
	l.allow("address-overflow")
	l.mu.Lock()
	size := len(l.windows)
	_, oldest := l.windows["address-0"]
	_, newest := l.windows["address-overflow"]
	l.mu.Unlock()
	if size != interactionRateAddresses {
		t.Fatalf("the address table grew past its cap: %d", size)
	}
	if oldest || !newest {
		t.Fatalf("eviction did not replace the oldest address: oldest=%v newest=%v", oldest, newest)
	}
}

// postInteraction signs and posts a payload for a specific source address.
func (setup *rateLimitSetup) postInteraction(body []byte, stamp time.Time, remote string) *httptest.ResponseRecorder {
	value := strconv.FormatInt(stamp.Unix(), 10)
	sig := ed25519.Sign(setup.private, append([]byte(value), body...))
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	req.RemoteAddr = remote
	req.Header.Set("X-Signature-Timestamp", value)
	req.Header.Set("X-Signature-Ed25519", hex.EncodeToString(sig))
	rec := httptest.NewRecorder()
	setup.s.ServeInteraction(rec, req)
	return rec
}

func TestInteractionLimiterIsCreatedOnce(t *testing.T) {
	setup := setupRateLimitService(t, context.Background())
	installed := setup.s.limiter
	if installed == nil {
		t.Fatal("New must install the interaction limiter")
	}
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(`{"type":1}`)))
	req.RemoteAddr = "203.0.113.20:1111"
	if allowed, _ := setup.s.allowInteraction(req); !allowed {
		t.Fatal("first request was rejected")
	}
	if setup.s.limiter != installed {
		t.Fatal("allowInteraction replaced the limiter installed by New")
	}
	// The handler path must use the same instance, preserving the counters.
	if out := setup.postInteraction([]byte(`{"type":1}`), time.Now(), "203.0.113.21:2222"); out.Code != http.StatusOK {
		t.Fatalf("signed interaction failed: %d %s", out.Code, out.Body.String())
	}
	if setup.s.limiter != installed {
		t.Fatal("ServeInteraction replaced the limiter installed by New")
	}
	// A zero-value Service still gets exactly one limiter.
	var zero Service
	zero.allowInteraction(req)
	created := zero.limiter
	zero.allowInteraction(req)
	if created == nil || zero.limiter != created {
		t.Fatal("the zero-value safety net did not keep one limiter")
	}
}

// A flood must be throttled before signature verification and still leave
// ordinary signed interactions from other addresses untouched.
func TestInteractionRateLimitAppliesBeforeVerification(t *testing.T) {
	ctx := context.Background()
	setup := setupRateLimitService(t, ctx)
	const remote = "203.0.113.9:4444"
	body := []byte(`{"type":1}`)
	for i := 0; i < interactionRateLimit; i++ {
		req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
		req.RemoteAddr = remote
		rec := httptest.NewRecorder()
		setup.s.ServeInteraction(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("forged request %d: %d %s", i+1, rec.Code, rec.Body.String())
		}
	}
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	req.RemoteAddr = remote
	rec := httptest.NewRecorder()
	setup.s.ServeInteraction(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("request past the pre-verification window was not throttled: %d %s", rec.Code, rec.Body.String())
	}
	if hint := rec.Header().Get("Retry-After"); hint == "" {
		t.Fatal("throttled response omitted Retry-After")
	} else if seconds, err := strconv.Atoi(hint); err != nil || seconds < 1 || seconds > int(interactionRateWindow.Seconds()) {
		t.Fatalf("Retry-After is not a bounded number of seconds: %q", hint)
	}
	// The limiter is charged before verification, so a valid signature from
	// the throttled address is still rejected.
	if out := setup.postInteraction(body, time.Now(), remote); out.Code != http.StatusTooManyRequests {
		t.Fatalf("valid signed request bypassed the pre-verification limit: %d %s", out.Code, out.Body.String())
	}
	// An unrelated address is unaffected.
	if out := setup.postInteraction(body, time.Now(), "198.51.100.7:5555"); out.Code != http.StatusOK || !strings.Contains(out.Body.String(), `"type":1`) {
		t.Fatalf("valid signed request from another address failed: %d %s", out.Code, out.Body.String())
	}
}

func TestInteractionEndpointRejectsStaleTimestamp(t *testing.T) {
	ctx := context.Background()
	setup := setupRateLimitService(t, ctx)
	body := []byte(`{"type":1}`)
	const remote = "203.0.113.11:6666"
	if out := setup.postInteraction(body, time.Now().Add(-6*time.Minute), remote); out.Code != http.StatusUnauthorized {
		t.Fatalf("stale interaction was accepted: %d %s", out.Code, out.Body.String())
	}
	if out := setup.postInteraction(body, time.Now().Add(6*time.Minute), remote); out.Code != http.StatusUnauthorized {
		t.Fatalf("future interaction was accepted: %d %s", out.Code, out.Body.String())
	}
	if out := setup.postInteraction(body, time.Now(), remote); out.Code != http.StatusOK {
		t.Fatalf("fresh interaction was rejected: %d %s", out.Code, out.Body.String())
	}
}
