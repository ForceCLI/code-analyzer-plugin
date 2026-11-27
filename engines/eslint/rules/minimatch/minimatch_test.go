package minimatch

import (
	"encoding/json"
	"os"
	"testing"
)

// TestMatch_matches_minimatch compares the matches of a table of patterns
// and paths with minimatch 9's, with its default options and with the dot
// option (generate/extract-minimatch-cases.js).
func TestMatch_matches_minimatch(t *testing.T) {
	data, err := os.ReadFile("testdata/minimatch.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Pattern  string `json:"pattern"`
		Path     string `json:"path"`
		Match    bool   `json:"match"`
		MatchDot bool   `json:"matchDot"`
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	failures := 0
	for _, c := range cases {
		if got := Match(c.Path, c.Pattern, Options{}); got != c.Match {
			failures++
			t.Errorf("Match(%q, %q) = %v, minimatch gives %v", c.Path, c.Pattern, got, c.Match)
		}
		if got := Match(c.Path, c.Pattern, Options{Dot: true}); got != c.MatchDot {
			failures++
			t.Errorf("Match(%q, %q, dot) = %v, minimatch gives %v", c.Path, c.Pattern, got, c.MatchDot)
		}
		if failures > 40 {
			t.Fatal("too many failures")
		}
	}
}
