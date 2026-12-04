package quality

import (
	"errors"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// DefaultDubRule is the editable rule used when a show is marked English-dub
// only. Regex terms use /.../i; every other line is a case-insensitive phrase.
// A !-prefixed line is an exclusion: a release naming another dub language
// never matches the rule, so a Dual Audio release without English is rejected.
// Every acquisition path must consult DubRule.Qualifies, which additionally
// requires English-audio proof: an explicit English token, or a dual-audio
// label that does not name a non-English language. A Japanese-only release or
// a bare "Dubbed" claim can never qualify regardless of the stored rule text.
const DefaultDubRule = `/([\[\(][Ee]nglish[\W]?([aA-zZ ]+)?[Dd]ubs?|FuniDub|Dual( |-|.)?Audio|\[Dual\])/i
/([\[\(][Ee]ng[\W]?([aA-zZ ]+)?[Dd]ubs?|FuniDub|Dual( |-|.)?Audio|\[Dual\])/i
Eng Dub
Eng Dubs
English Dub
English Dubs
English-Dub
English-Dubs
English Audio
Eng Audio
dual-audio
Dual-Audio
!/\b(french|fra|fre)\b/i
!/\b(spanish|spa|esp)\b/i
!/\b(portuguese|portugu[eê]s|pob|por[- ]br|por)\b/i
!/\b(german|ger|deu)\b/i
!/\b(italian|ita)\b/i
!/\b(korean|kor)\b/i
!/\b(chinese|mandarin|cantonese|chi|zho|zh)\b/i
!/\b(russian|rus)\b/i`

var ErrDubRule = errors.New("The English-dub rule must contain at most 100 regex or phrase lines, each regex must compile, /.../i is the only supported regex form, and a !-prefixed line excludes matching releases.")

type DubRule struct {
	patterns         []*regexp.Regexp
	phrases          []string
	excludedPatterns []*regexp.Regexp
	excludedPhrases  []string
}

func ParseDubRule(text string) (*DubRule, error) {
	if len(text) > 8192 || !utf8.ValidString(text) {
		return nil, ErrDubRule
	}
	out := &DubRule{}
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.ContainsFunc(line, unicode.IsControl) {
			return nil, ErrDubRule
		}
		excluded := strings.HasPrefix(line, "!")
		if excluded {
			line = strings.TrimSpace(strings.TrimPrefix(line, "!"))
			if line == "" {
				return nil, ErrDubRule
			}
		}
		if strings.HasPrefix(line, "/") {
			end := strings.LastIndex(line, "/")
			if end <= 0 {
				return nil, ErrDubRule
			}
			pattern := line[1:end]
			flags := strings.TrimSpace(line[end+1:])
			if pattern == "" || (flags != "" && !strings.EqualFold(flags, "i")) {
				return nil, ErrDubRule
			}
			re, err := regexp.Compile("(?i)" + pattern)
			if err != nil {
				return nil, ErrDubRule
			}
			if excluded {
				out.excludedPatterns = append(out.excludedPatterns, re)
			} else {
				out.patterns = append(out.patterns, re)
			}
		} else {
			if excluded {
				out.excludedPhrases = append(out.excludedPhrases, strings.ToLower(line))
			} else {
				out.phrases = append(out.phrases, strings.ToLower(line))
			}
		}
		if len(out.patterns)+len(out.phrases)+len(out.excludedPatterns)+len(out.excludedPhrases) > 100 {
			return nil, ErrDubRule
		}
	}
	if len(out.patterns)+len(out.phrases)+len(out.excludedPatterns)+len(out.excludedPhrases) == 0 {
		return nil, ErrDubRule
	}
	return out, nil
}

func (r *DubRule) Matches(title string) bool {
	if r == nil {
		return false
	}
	lower := strings.ToLower(title)
	for _, phrase := range r.excludedPhrases {
		if strings.Contains(lower, phrase) {
			return false
		}
	}
	for _, re := range r.excludedPatterns {
		if re.MatchString(title) {
			return false
		}
	}
	for _, re := range r.patterns {
		if re.MatchString(title) {
			return true
		}
	}
	for _, phrase := range r.phrases {
		if strings.Contains(lower, phrase) {
			return true
		}
	}
	return false
}

// DubRejectionMessage is the user-facing reason recorded everywhere the
// English-audio requirement rejects a release, so every acquisition path
// explains the rejection the same way.
const DubRejectionMessage = "Release does not prove English audio; the show requires an English dub."

// englishSubtitleLabel removes subtitle annotations so a language token that
// belongs to a subtitle track is never mistaken for English *audio* evidence.
// "Show [Japanese] [English Subs]" has no English-audio proof; "Dual Audio
// ENG/JPN" names English audio directly. A dual-audio label is evaluated
// separately by DualAudioEvidence after these subtitle annotations are removed.
var englishSubtitleLabel = regexp.MustCompile(`(?i)\b(eng|english|en)[\s._-]*(sub|subs|subbed|subtitled|subtitles?|srt)\b`)

// dualAudioLabel matches the explicit dual-audio release labels used by anime
// groups. In anime releases "dual audio" means two audio tracks, conventionally
// Japanese and English; a title that names a different language is handled by
// nonEnglishLanguage below and by the rule's exclusion lines.
var dualAudioLabel = regexp.MustCompile(`(?i)(?:\bdual[\s._-]*audio\b|\[dual\])`)

// nonEnglishLanguage matches language names or abbreviations that would make a
// bare "Dual Audio" claim ambiguous. The rule's own exclusion lines cover the
// languages in the seeded default; this list keeps the structural proof honest
// even when an owner supplies a custom rule without exclusions.
var nonEnglishLanguage = regexp.MustCompile(`(?i)\b(?:japanese|jpn|jp|hindi|hin|french|fra|fre|spanish|spa|esp|portuguese|portugu[eê]s|pob|german|ger|deu|italian|ita|korean|kor|chinese|mandarin|cantonese|chi|zho|zh|russian|rus|arabic|ara)\b`)

// DualAudioEvidence reports whether the title carries an explicit dual-audio
// label without naming a non-English language. The seeded rule already treats
// Dual Audio/Dual-Audio/[Dual] as dub labels, so this keeps the structural
// gate consistent with that documented behavior while still rejecting a title
// that says, for example, "Dual Audio - Japanese" or "Dual Audio Hindi".
func DualAudioEvidence(title string) bool {
	cleaned := englishSubtitleLabel.ReplaceAllString(title, " ")
	return dualAudioLabel.MatchString(cleaned) && !nonEnglishLanguage.MatchString(cleaned)
}

// EnglishAudioEvidence reports whether a release title explicitly names
// English as an audio language: standalone `eng`/`english` tokens (including
// language pairs such as `eng/jpn`, `jpn+eng`, `[eng]`), English dub labels,
// and FuniDub (an English dub by definition). English subtitles alone never
// prove English audio; a dual-audio label is handled separately by
// DualAudioEvidence.
func EnglishAudioEvidence(title string) bool {
	cleaned := englishSubtitleLabel.ReplaceAllString(title, " ")
	for _, word := range strings.FieldsFunc(cleaned, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		lower := strings.ToLower(word)
		switch lower {
		case "eng", "english", "funidub", "funidubs":
			return true
		}
	}
	return false
}

// Qualifies is the gate every acquisition path must use for an
// English-dub-only show: the editable rule must match the release AND the
// title must prove English audio. Proof is either an explicit English token
// (eng/english/FuniDub) or a dual-audio label that does not name a non-English
// language, matching the documented default rule. A Japanese-only release, a
// bare "Dubbed" claim, or a title naming another language still cannot
// satisfy the requirement regardless of rule text.
func (r *DubRule) Qualifies(title string) bool {
	return r.Matches(title) && (EnglishAudioEvidence(title) || DualAudioEvidence(title))
}
