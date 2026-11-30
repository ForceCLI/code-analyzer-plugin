package ruletest

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// Difference is a documented difference from upstream: a recorded case
// for which upstream's rule throws because of a bug in the rule, and the
// port gives Messages instead (PORT_NOTES.md, "Upstream rule errors the
// port does not reproduce"), or, with Bug set, a recorded case for which
// upstream's rule reports a wrong location, fix or message because of a
// bug in the rule, and the port gives Messages instead (PORT_NOTES.md,
// "Upstream Rule Bugs the Port Does Not Reproduce").
type Difference struct {
	// File is the path of the file of recorded cases, as Run gets it.
	File string `json:"file"`
	Code string `json:"code"`
	// Options, when set, selects the case with these options.
	Options    []any  `json:"options,omitempty"`
	Difference string `json:"difference"`
	Bug        bool   `json:"bug,omitempty"`
	// TypeScript marks a difference that comes from TypeScript 7's
	// checker, which the typed rules run on in place of TypeScript 5.9.
	// As for Bug, the recorded messages differ from the port's.
	TypeScript bool      `json:"typescript,omitempty"`
	Messages   []Message `json:"messages"`
}

// LoadDifferences reads a file of documented differences.
func LoadDifferences(t *testing.T, path string) []Difference {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var differences []Difference
	if err := json.Unmarshal(data, &differences); err != nil {
		t.Fatal(err)
	}
	return differences
}

// FindDifference returns the documented difference of a case of a file,
// or nil.
func FindDifference(differences []Difference, file string, c Case) *Difference {
	for i, d := range differences {
		if d.Code != c.Code || !strings.HasSuffix(file, d.File) {
			continue
		}
		if d.Options != nil && jsonOf(d.Options) != jsonOf(c.Options) {
			continue
		}
		return &differences[i]
	}
	return nil
}

// CheckDifference checks a case with a documented difference: the
// recorded upstream result is an error, and the port gives the
// difference's messages without an error.
func CheckDifference(t *testing.T, c Case, d *Difference, got []Message, err error) {
	t.Helper()
	t.Logf("documented difference from upstream: %s", d.Difference)
	if d.Bug || d.TypeScript {
		if c.Error != "" {
			t.Errorf("code %q: the recorded upstream case throws %q; the documented difference %q does not apply", c.Code, c.Error, d.Difference)
		}
		if jsonOf(c.Messages) == jsonOf(d.Messages) {
			t.Errorf("code %q: the recorded upstream messages equal the port's; the documented difference %q does not apply", c.Code, d.Difference)
		}
	} else if c.Error == "" {
		t.Errorf("code %q: the recorded upstream case has no error; the documented difference %q does not apply", c.Code, d.Difference)
	}
	if err != nil {
		t.Errorf("code %q: the port throws %v, documented difference %q", c.Code, err, d.Difference)
		return
	}
	want := d.Messages
	if want == nil {
		want = []Message{}
	}
	if got == nil {
		got = []Message{}
	}
	if jsonOf(got) != jsonOf(want) {
		t.Errorf("code %q (documented difference %q):\n got %s\nwant %s", c.Code, d.Difference, jsonOf(got), jsonOf(want))
	}
}
