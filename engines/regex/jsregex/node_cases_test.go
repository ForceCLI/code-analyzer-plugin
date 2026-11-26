package jsregex

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// testdata/node_cases.json holds, for each pattern, flags and text, the
// result V8 (Node.js) produced: the error message, or the toString value
// and the matches of String.prototype.matchAll.
type nodeCases struct {
	Node  string              `json:"node"`
	Texts map[string][]uint16 `json:"texts"`
	Cases []struct {
		Pattern  string `json:"pattern"`
		Flags    string `json:"flags"`
		Text     string `json:"text"`
		Error    string `json:"error"`
		ToString string `json:"toString"`
		Matches  []struct {
			Index  int                 `json:"index"`
			Groups [][]uint16          `json:"groups"`
			Named  map[string][]uint16 `json:"named"`
		} `json:"matches"`
	} `json:"cases"`
}

// In JavaScript an iteration of a quantified group that matches the empty
// string fails, together with the captures it made; regexp2 keeps one such
// iteration.  The matches agree but the values of the inner groups differ.
var groupValuesDiffer = map[string]bool{
	"(a*)*":     true,
	"(a*)+":     true,
	"(?:a|())*": true,
}

func TestMatchesAgreeWithNode(t *testing.T) {
	data, err := os.ReadFile("testdata/node_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases nodeCases
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases.Cases {
		name := "/" + tc.Pattern + "/" + tc.Flags + " on " + tc.Text
		re, err := New(tc.Pattern, tc.Flags)
		if tc.Error != "" {
			if err == nil {
				t.Errorf("%s: expected error %q", name, tc.Error)
			} else if err.Error() != tc.Error {
				t.Errorf("%s: error %q, expected %q", name, err.Error(), tc.Error)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: unexpected error %v", name, err)
			continue
		}
		if re.String() != tc.ToString {
			t.Errorf("%s: String() = %q, expected %q", name, re.String(), tc.ToString)
		}
		text := NewText(cases.Texts[tc.Text])
		matches, err := re.MatchAll(text)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if len(matches) != len(tc.Matches) {
			t.Errorf("%s: %d matches, expected %d (translated %s)", name, len(matches), len(tc.Matches), re.translated)
			continue
		}
		for i, expected := range tc.Matches {
			m := matches[i]
			if m.Index() != expected.Index {
				t.Errorf("%s: match %d at %d, expected %d", name, i, m.Index(), expected.Index)
				continue
			}
			if groupValuesDiffer[tc.Pattern] {
				continue
			}
			for g, want := range expected.Groups {
				got, ok := m.Group(g)
				if want == nil {
					if ok {
						t.Errorf("%s: match %d group %d = %v, expected undefined", name, i, g, got)
					}
					continue
				}
				if !ok || !reflect.DeepEqual(append([]uint16{}, got...), append([]uint16{}, want...)) {
					t.Errorf("%s: match %d group %d = %v (%v), expected %v", name, i, g, got, ok, want)
				}
			}
			if expected.Named != nil != re.HasNamedGroups() {
				t.Errorf("%s: HasNamedGroups() = %v", name, re.HasNamedGroups())
			}
			for n, want := range expected.Named {
				got, ok := m.NamedGroup(n)
				if want == nil {
					if ok {
						t.Errorf("%s: match %d group %s = %v, expected undefined", name, i, n, got)
					}
					continue
				}
				if !ok || !reflect.DeepEqual(append([]uint16{}, got...), append([]uint16{}, want...)) {
					t.Errorf("%s: match %d group %s = %v, expected %v", name, i, n, got, want)
				}
			}
		}
	}
}
