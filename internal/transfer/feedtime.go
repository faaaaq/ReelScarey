package transfer

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// relativeAgeRe matches phrases like "1.9 months ago", "7 hours ago",
// "2.7 weeks ago" embedded in tracker title cells.
var relativeAgeRe = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*(second|minute|hour|day|week|month|year)s?\s+ago`)

// feedTime converts a provider-supplied publication date to RFC3339 UTC.
// net/http.ParseTime only accepts the three HTTP Date layouts, but Torznab,
// Newznab and RSS feeds commonly publish RFC1123Z, RFC3339 or ISO-like dates.
// An unparseable or missing date stays empty; it is never replaced with now,
// except for explicitly relative ages published by trackers.
func feedTime(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	lower := strings.ToLower(raw)
	// Relative ages published by trackers, e.g. "1.9 months ago".
	if m := relativeAgeRe.FindStringSubmatch(lower); len(m) >= 3 {
		n, err := strconv.ParseFloat(m[1], 64)
		if err == nil && n >= 0 {
			var d time.Duration
			switch m[2] {
			case "second":
				d = time.Duration(n * float64(time.Second))
			case "minute":
				d = time.Duration(n * float64(time.Minute))
			case "hour":
				d = time.Duration(n * float64(time.Hour))
			case "day":
				d = time.Duration(n * 24 * float64(time.Hour))
			case "week":
				d = time.Duration(n * 7 * 24 * float64(time.Hour))
			case "month":
				d = time.Duration(n * 30 * 24 * float64(time.Hour))
			case "year":
				d = time.Duration(n * 365 * 24 * float64(time.Hour))
			}
			if d > 0 {
				return time.Now().UTC().Add(-d).Format(time.RFC3339)
			}
		}
	}
	if strings.Contains(lower, "yesterday") {
		return time.Now().UTC().Add(-24 * time.Hour).Format(time.RFC3339)
	}
	if strings.Contains(lower, "just now") || strings.Contains(lower, "today") {
		return time.Now().UTC().Format(time.RFC3339)
	}
	// Some feeds append a timezone name in parentheses, for example
	// "Thu, 22 Oct 2026 10:00:00 +0000 (UTC)".
	if i := strings.LastIndex(raw, " ("); i > 0 && strings.HasSuffix(raw, ")") {
		raw = strings.TrimSpace(raw[:i])
	}
	// Unix timestamp.
	if ts, err := strconv.ParseInt(raw, 10, 64); err == nil && ts > 1_000_000_000 {
		switch len(raw) {
		case 10:
			return time.Unix(ts, 0).UTC().Format(time.RFC3339)
		case 13:
			return time.UnixMilli(ts).UTC().Format(time.RFC3339)
		}
	}
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		time.RFC1123Z,
		time.RFC1123,
		time.RFC822Z,
		time.RFC822,
		time.RFC850,
		time.ANSIC,
		"Mon, 2 Jan 2006 15:04:05 -0700",
		"Mon, 2 Jan 2006 15:04:05 MST",
		"2 Jan 2006 15:04:05 -0700",
		"2006-01-02 15:04:05 -0700",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
		time.DateOnly,
		"2006-01-02 15:04",
		"02-01-2006 15:04:05",
		"02-01-2006 15:04",
		"02/01/2006 15:04:05",
		"02/01/2006 15:04",
		"02.01.2006 15:04",
		"2006/01/02 15:04:05",
		"2006/01/02 15:04",
		"01-02-2006 15:04",
		"01/02/2006 15:04",
		"2 Jan 2006 15:04",
		"02 Jan 2006 15:04",
		"Jan 2, 2006 15:04",
		"January 2, 2006 15:04",
		"2 January 2006 15:04",
		"02-01-2006",
		"02/01/2006",
		"02.01.2006",
		"2006/01/02",
		"Jan 2, 2006",
		"January 2, 2006",
		"2 January 2006",
		"02-01-06 15:04",
		"02/01/06 15:04",
		"01-02-06 15:04",
		"01/02/06 15:04",
		"Monday, January 2, 2006 at 3:04pm",
		"Monday, January 2, 2006 at 3:04:05pm",
		"Monday, January 2, 2006 at 15:04",
	} {
		if parsed, err := time.Parse(layout, raw); err == nil && !parsed.IsZero() {
			return parsed.UTC().Format(time.RFC3339)
		}
	}
	return ""
}

// releaseInfoURL accepts only an absolute HTTP(S) details page supplied by the
// provider. It never constructs or fetches a URL and never accepts credentials.
func releaseInfoURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 8192 || strings.ContainsAny(raw, "\r\n\\\x00") || strings.ContainsFunc(raw, unicode.IsControl) {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
		return ""
	}
	// Provider feeds occasionally carry API keys or private-tracker passkeys
	// in a details URL. Never place those in a browser response.
	for key := range u.Query() {
		lower := strings.ToLower(key)
		for _, sensitive := range []string{"apikey", "api_key", "passkey", "rsskey", "token", "secret", "signature"} {
			if strings.Contains(lower, sensitive) {
				return ""
			}
		}
	}
	return u.String()
}
