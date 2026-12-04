package discordbot

import (
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"
)

const (
	// interactionRateWindow and interactionRateLimit bound unauthenticated
	// Discord interaction requests per source address before the encrypted
	// configuration read and the Ed25519 verification happen.
	interactionRateWindow = time.Minute
	interactionRateLimit  = 120
	// interactionRateAddresses caps the in-memory table. A flood from many
	// source addresses evicts the oldest window instead of growing the map
	// without bound.
	interactionRateAddresses = 4096
)

type interactionWindow struct {
	start time.Time
	count int
}

// interactionLimiter is a bounded, expiring per-address fixed-window counter.
// It is deliberately in-memory: it only has to make unauthenticated floods
// cheap, and a restart costs at most one full window of allowance.
type interactionLimiter struct {
	mu      sync.Mutex
	now     func() time.Time
	swept   time.Time
	windows map[string]*interactionWindow
}

func newInteractionLimiter() *interactionLimiter {
	return &interactionLimiter{now: time.Now, windows: map[string]*interactionWindow{}}
}

// allow records one request for address and reports whether it may be
// processed. A denied request also reports how long the caller should wait.
func (l *interactionLimiter) allow(address string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if l.swept.IsZero() || now.Sub(l.swept) >= interactionRateWindow {
		for key, window := range l.windows {
			if now.Sub(window.start) >= interactionRateWindow {
				delete(l.windows, key)
			}
		}
		l.swept = now
	}
	window, ok := l.windows[address]
	if !ok {
		if len(l.windows) >= interactionRateAddresses {
			oldest, oldestKey := time.Time{}, ""
			for key, candidate := range l.windows {
				if oldestKey == "" || candidate.start.Before(oldest) {
					oldest, oldestKey = candidate.start, key
				}
			}
			delete(l.windows, oldestKey)
		}
		window = &interactionWindow{start: now}
		l.windows[address] = window
	}
	if now.Sub(window.start) >= interactionRateWindow {
		window.start, window.count = now, 0
	}
	if window.count >= interactionRateLimit {
		return false, window.start.Add(interactionRateWindow).Sub(now)
	}
	window.count++
	return true, 0
}

// allowInteraction charges one unauthenticated request to the configured
// pre-verification limiter. It runs before any database read or signature
// check so a flood cannot drive either of them. New installs the limiter; the
// once guard is only a safety net for a zero-value Service and never replaces
// an existing limiter (which would discard its counters).
func (s *Service) allowInteraction(r *http.Request) (bool, time.Duration) {
	s.limiterOnce.Do(func() {
		if s.limiter == nil {
			s.limiter = newInteractionLimiter()
		}
	})
	return s.limiter.allow(interactionAddress(r))
}

func interactionAddress(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

// writeInteractionRateLimited answers a throttled request with the wait hint
// so a well-behaved client backs off instead of retrying immediately.
func writeInteractionRateLimited(w http.ResponseWriter, retry time.Duration) {
	seconds := int((retry + time.Second - 1) / time.Second)
	if seconds < 1 {
		seconds = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(seconds))
	http.Error(w, "too many requests", http.StatusTooManyRequests)
}
