package quality

import "strings"

// ExcludedBy reports the first library release rule that rejects a release
// title, or an empty string when the title is allowed.
//
// A rule is one word or phrase matched against whole tokens of the normalized
// title, so "cam" does not match "camera" and "german dub" matches
// "Movie.2024.German.DL.1080p". Rules may be stored normalized or as typed;
// normalizing twice is harmless.
func ExcludedBy(title string, rules []string) string {
	if len(rules) == 0 {
		return ""
	}
	tokens := Normalize(title)
	if tokens == "" {
		return ""
	}
	padded := " " + tokens + " "
	// A rule also matches when its words are glued together in the release
	// title, so a typed "10-bit" or "H.264" rejects "10bit"/"H264" as well.
	glued := map[string]bool{}
	for _, token := range strings.Fields(tokens) {
		glued[token] = true
	}
	for _, rule := range rules {
		phrase := Normalize(rule)
		if phrase == "" {
			continue
		}
		if strings.Contains(padded, " "+phrase+" ") {
			return rule
		}
		if withoutSpaces := strings.ReplaceAll(phrase, " ", ""); withoutSpaces != phrase && glued[withoutSpaces] {
			return rule
		}
	}
	return ""
}
