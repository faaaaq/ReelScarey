package quality

import "testing"

func TestExcludedByMatchesWholeWordsAndPhrases(t *testing.T) {
	tests := []struct {
		name   string
		title  string
		rules  []string
		expect string
	}{
		{"no rules", "Movie.2024.1080p.WEB-DL", nil, ""},
		{"single word", "Movie.2024.1080p.CAM.x264", []string{"cam"}, "cam"},
		{"whole word only", "Movie.2024.1080p.Camera.x264", []string{"cam"}, ""},
		{"case and punctuation", "Movie.2024.German.DL.1080p", []string{"German DL"}, "German DL"},
		{"phrase needs every word", "Movie.2024.German.Sub.1080p", []string{"german dl"}, ""},
		{"second rule wins", "Show.2024.HC.READNFO.720p", []string{"dubbed", "readnfo"}, "readnfo"},
		{"hyphenated rule", "Movie.2024.10bit.1080p", []string{"10-bit"}, "10-bit"},
		{"dotted rule", "Movie.2024.H264.1080p", []string{"H.264"}, "H.264"},
		{"empty rule ignored", "Movie.2024.1080p", []string{"   "}, ""},
		{"empty title", "", []string{"cam"}, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := ExcludedBy(test.title, test.rules); got != test.expect {
				t.Fatalf("ExcludedBy(%q, %v) = %q, want %q", test.title, test.rules, got, test.expect)
			}
		})
	}
}

// A library rule rejects the release during evaluation and the recorded reason
// names the phrase, so the owner can see why nothing was grabbed.
func TestEvaluateRejectsExcludedReleasesWithThePhrase(t *testing.T) {
	profile := Profile{Qualities: []int{1080}, Cutoff: 1080, Language: "any", MaxSizeGiB: 10}
	target := Target{Title: "Movie", Year: intPtr(2024), ExcludedPhrases: []string{"cam"}}
	seeders := 20
	release := Release{Title: "Movie.2024.1080p.CAM.x264", Size: 2 << 30, Seeders: &seeders}
	decision := Evaluate(profile, target, release)
	if decision.Eligible {
		t.Fatal("excluded release was eligible")
	}
	found := false
	for _, reason := range decision.Reasons {
		if reason == "Excluded for this library: cam" {
			found = true
		}
	}
	if !found {
		t.Fatalf("reasons %v do not name the exclusion", decision.Reasons)
	}
	allowed := Evaluate(profile, target, Release{Title: "Movie.2024.1080p.BluRay.x264", Size: 2 << 30, Seeders: &seeders})
	if !allowed.Eligible {
		t.Fatalf("unrelated release was rejected: %v", allowed.Reasons)
	}
}

func intPtr(v int) *int { return &v }
