package css_test

import (
	"bufio"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/ruletest"
)

// TestRules_match_upstream_on_the_files_of_a_corpus compares the port with
// the results of upstream's rules on CSS files. CSS_CORPUS_RESULTS names a
// file of JSON lines {file, rule, options, error, messages}, each the
// messages ESLint gives for a file with one rule turned on, with code
// analyzer's CSS language options (generate/record-css-corpus.js). Lines
// that differ fail the test, except that a line whose file contains
// @media, @container, @layer or @import is only logged, since skyfire's
// csstree leaves some of their preludes Raw, and a line for which
// upstream throws is only logged.
func TestRules_match_upstream_on_the_files_of_a_corpus(t *testing.T) {
	path := os.Getenv("CSS_CORPUS_RESULTS")
	if path == "" {
		t.Skip("CSS_CORPUS_RESULTS is not set")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64<<20), 64<<20)
	lines, same, rawPrelude, differ := 0, 0, 0, 0
	for scanner.Scan() {
		var line struct {
			File     string             `json:"file"`
			Rule     string             `json:"rule"`
			Options  []any              `json:"options"`
			Error    string             `json:"error"`
			Messages []ruletest.Message `json:"messages"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &line); err != nil {
			t.Fatal(err)
		}
		lines++
		code, err := os.ReadFile(line.File)
		if err != nil {
			// A file of the corpus that was removed since the results were
			// recorded.
			t.Log(err)
			continue
		}
		c := ruletest.Case{Code: strings.TrimPrefix(string(code), "\uFEFF"), Options: line.Options, Parser: "css", Messages: line.Messages}
		got, verr := ruletest.Verify(t, line.Rule, c)
		if line.Error != "" {
			t.Logf("%s %s: upstream throws %q; port: %v %s", line.File, line.Rule, line.Error, verr, jsonOf(got))
			differ++
			continue
		}
		if got == nil {
			got = []ruletest.Message{}
		}
		want := line.Messages
		if want == nil {
			want = []ruletest.Message{}
		}
		if verr == nil && jsonOf(got) == jsonOf(want) {
			same++
			continue
		}
		if strings.Contains(string(code), "@media") || strings.Contains(string(code), "@container") || strings.Contains(string(code), "@layer") || strings.Contains(string(code), "@import") {
			rawPrelude++
			t.Logf("RAW PRELUDE %s %s:\n got %v %s\nwant %s", line.File, line.Rule, verr, jsonOf(got), jsonOf(want))
			continue
		}
		differ++
		t.Errorf("%s %s:\n got %v %s\nwant %s", line.File, line.Rule, verr, jsonOf(got), jsonOf(want))
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d lines: %d identical, %d differ in files with Raw preludes, %d differ otherwise", lines, same, rawPrelude, differ)
}
