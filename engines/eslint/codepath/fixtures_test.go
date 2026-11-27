package codepath

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/octoberswimmer/skyfire/estree"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var (
	expectedPattern        = regexp.MustCompile(`/\*expected\s((?:.|[\r\n])+?)\*/`)
	languageOptionsPattern = regexp.MustCompile(`/\*languageOptions\s((?:.|[\r\n])+?)\*/`)
	lineEndingPattern      = regexp.MustCompile(`\r?\n`)
)

// parseJS parses source as ESLint's default configuration does: the
// latest ECMAScript version, as a module unless sourceType says otherwise.
func parseJS(t *testing.T, source, sourceType string) *ast.Program {
	t.Helper()
	opts := estree.Options{}
	switch sourceType {
	case "script", "commonjs":
		opts.SourceType = sourceType
	}
	program, err := estree.Parse(source, opts)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return program
}

func mustSteps(t *testing.T, program ast.Node, opts ...Option) []Step {
	t.Helper()
	steps, err := Steps(program, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return steps
}

// codePathsEnded returns the code paths in the order their
// onCodePathEnd events come.
func codePathsEnded(steps []Step) []*CodePath {
	var out []*CodePath
	for _, s := range steps {
		if s.Kind == CallMethod && s.Method == OnCodePathEnd {
			out = append(out, s.CodePath)
		}
	}
	return out
}

// TestCompletedCodePathsAreCorrect ports the "completed code paths are
// correct" tests of ESLint's code-path-analyzer.js: the DOT arrows of each
// code path of a fixture match its /*expected */ comments.
func TestCompletedCodePathsAreCorrect(t *testing.T) {
	files, err := filepath.Glob("testdata/fixtures/*.js")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no fixtures")
	}
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			source := string(data)
			var expected []string
			for _, m := range expectedPattern.FindAllStringSubmatch(source, -1) {
				expected = append(expected, lineEndingPattern.ReplaceAllString(strings.TrimSpace(m[1]), "\n"))
			}
			if len(expected) == 0 {
				t.Fatal("/*expected */ comments not found.")
			}
			sourceType := ""
			if m := languageOptionsPattern.FindStringSubmatch(source); m != nil {
				var lo struct {
					SourceType string `json:"sourceType"`
				}
				if err := json.Unmarshal([]byte(m[1]), &lo); err != nil {
					t.Fatal(err)
				}
				sourceType = lo.SourceType
			}
			program := parseJS(t, source, sourceType)
			paths := codePathsEnded(mustSteps(t, program))
			if len(paths) != len(expected) {
				t.Fatalf("a count of code paths is wrong: got %d, want %d", len(paths), len(expected))
			}
			for i, cp := range paths {
				if got := MakeDotArrows(cp); got != expected[i] {
					t.Errorf("code path %d (%s):\ngot:\n%s\nwant:\n%s", i, cp.ID, got, expected[i])
				}
			}
		})
	}
}
