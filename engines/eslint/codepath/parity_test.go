package codepath

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/octoberswimmer/skyfire/estree"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// The step dumps that these tests read are written by
// internal/dump-steps.js, which runs ESLint's SourceCode.traverse().

func nodeText(n ast.Node) string {
	if n == nil {
		return "null"
	}
	r := n.GetRange()
	return fmt.Sprintf("%s@%d-%d", n.Type(), r[0], r[1])
}

// stepText formats a step as dump-steps.js does.
func stepText(s Step) string {
	switch s.Kind {
	case EnterNode:
		return ">" + nodeText(s.Node)
	case ExitNode:
		return "<" + nodeText(s.Node)
	}
	parts := []string{s.Method}
	switch s.Method {
	case OnCodePathStart, OnCodePathEnd:
		parts = append(parts, s.CodePath.ID)
	case OnCodePathSegmentLoop:
		parts = append(parts, s.FromSegment.ID, s.ToSegment.ID)
	default:
		parts = append(parts, s.Segment.ID)
	}
	return strings.Join(append(parts, nodeText(s.Node)), " ")
}

var commonjsPattern = regexp.MustCompile(`/\*languageOptions\s(?:.|[\r\n])*?"sourceType"\s*:\s*"commonjs"`)

// parseLikeDump parses a file with the options dump-steps.js uses for it.
// parser is the parser that dump-steps.js used, "espree" or "typescript".
func parseLikeDump(file, parser, source string) (*ast.Program, error) {
	ext := strings.ToLower(filepath.Ext(file))
	opts := estree.Options{TypeScript: parser == "typescript"}
	switch ext {
	case ".ts", ".mts", ".cts":
		opts.TypeScript = true
	case ".tsx":
		opts.TypeScript = true
		opts.JSX = true
	case ".jsx":
		opts.JSX = true
	}
	if !opts.TypeScript && (ext == ".cjs" || commonjsPattern.MatchString(source)) {
		opts.SourceType = "commonjs"
	}
	return estree.Parse(source, opts)
}

type dumpRecord struct {
	File   string   `json:"file"`
	Parser string   `json:"parser"`
	Steps  []string `json:"steps"`
	Error  string   `json:"error"`
}

type parityResult struct {
	files int
	// eslintErrors counts files that ESLint's parser rejected.
	eslintErrors int
	// skyfireErrors counts files that ESLint parsed and skyfire did not.
	skyfireErrors int
	// stepsErrors counts files for which Steps returned an error.
	stepsErrors int
	// exact counts files whose steps match ESLint's exactly.
	exact int
	// treeDiffers counts files whose enter and exit steps differ from
	// ESLint's, which means skyfire's tree differs from the parser's.
	treeDiffers int
	// eventsDiffer counts files whose enter and exit steps match ESLint's
	// but whose code path events differ: differences in this package.
	eventsDiffer int
	// eventsDifferFiles lists the first files of eventsDiffer with the
	// first differing step.
	eventsDifferFiles []string
	treeDiffersFiles  []string
	skyfireErrorFiles []string
}

func openDump(path string) (io.ReadCloser, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	if !strings.HasSuffix(path, ".gz") {
		return f, nil
	}
	z, err := gzip.NewReader(f)
	if err != nil {
		f.Close()
		return nil, err
	}
	return struct {
		io.Reader
		io.Closer
	}{z, f}, nil
}

func visitsOnly(steps []string) []string {
	var out []string
	for _, s := range steps {
		if s[0] == '>' || s[0] == '<' {
			out = append(out, s)
		}
	}
	return out
}

func firstDifference(a, b []string) string {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return fmt.Sprintf("step %d: got %q, want %q", i, a[i], b[i])
		}
	}
	return fmt.Sprintf("got %d steps, want %d", len(a), len(b))
}

// compareWithDump runs Steps on every file of a dump and compares the
// result with ESLint's steps.
func compareWithDump(t *testing.T, dumpPath string) parityResult {
	t.Helper()
	r, err := openDump(dumpPath)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var res parityResult
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 1<<20), 1<<30)
	const keep = 20
	for scanner.Scan() {
		var rec dumpRecord
		if err := json.Unmarshal(scanner.Bytes(), &rec); err != nil {
			t.Fatal(err)
		}
		res.files++
		if rec.Error != "" {
			res.eslintErrors++
			continue
		}
		data, err := os.ReadFile(rec.File)
		if err != nil {
			t.Fatal(err)
		}
		program, err := parseLikeDump(rec.File, rec.Parser, string(data))
		if err != nil {
			res.skyfireErrors++
			if len(res.skyfireErrorFiles) < keep {
				res.skyfireErrorFiles = append(res.skyfireErrorFiles, rec.File+": "+err.Error())
			}
			continue
		}
		steps, err := Steps(program)
		if err != nil {
			res.stepsErrors++
			t.Errorf("%s: %v", rec.File, err)
			continue
		}
		got := make([]string, len(steps))
		for i, s := range steps {
			got[i] = stepText(s)
		}
		switch {
		case equalStrings(got, rec.Steps):
			res.exact++
		case !equalStrings(visitsOnly(got), visitsOnly(rec.Steps)):
			res.treeDiffers++
			if len(res.treeDiffersFiles) < keep {
				res.treeDiffersFiles = append(res.treeDiffersFiles, rec.File+": "+firstDifference(visitsOnly(got), visitsOnly(rec.Steps)))
			}
		default:
			res.eventsDiffer++
			if len(res.eventsDifferFiles) < keep {
				res.eventsDifferFiles = append(res.eventsDifferFiles, rec.File+": "+firstDifference(got, rec.Steps))
			}
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	return res
}

func (r parityResult) log(t *testing.T, name string) {
	t.Logf("%s: %d files, %d rejected by ESLint's parser, %d rejected by skyfire, %d Steps errors, %d exact matches, %d with different trees, %d with different code path events",
		name, r.files, r.eslintErrors, r.skyfireErrors, r.stepsErrors, r.exact, r.treeDiffers, r.eventsDiffer)
	for _, f := range r.skyfireErrorFiles {
		t.Logf("  skyfire error: %s", f)
	}
	for _, f := range r.treeDiffersFiles {
		t.Logf("  tree differs: %s", f)
	}
	for _, f := range r.eventsDifferFiles {
		t.Logf("  events differ: %s", f)
	}
}

// TestSteps_match_ESLint_for_the_fixtures compares Steps with ESLint's
// steps for ESLint's code path fixtures and for testdata/constructs, which
// combine finally blocks, labels, switch cases, optional chains, logical
// assignments, class fields and TypeScript syntax. testdata/steps.jsonl.gz
// was written in this directory by
//
//	ls testdata/fixtures/*.js testdata/constructs/* |
//		node internal/dump-steps.js "$ESLINT_ENGINE_NODE_MODULES" - testdata/steps.jsonl
//	gzip -9 testdata/steps.jsonl
func TestSteps_match_ESLint_for_the_fixtures(t *testing.T) {
	res := compareWithDump(t, "testdata/steps.jsonl.gz")
	res.log(t, "fixtures")
	if res.files == 0 || res.exact != res.files {
		t.Errorf("%d of %d files match", res.exact, res.files)
	}
}

// TestSteps_match_ESLint_for_a_corpus compares Steps with dumps of larger
// corpora that dump-steps.js wrote. CODEPATH_PARITY_DUMPS lists the dump
// files, separated by the path list separator. Differences in skyfire's
// trees are logged; differences in the code path events fail the test.
func TestSteps_match_ESLint_for_a_corpus(t *testing.T) {
	dumps := os.Getenv("CODEPATH_PARITY_DUMPS")
	if dumps == "" {
		t.Skip("CODEPATH_PARITY_DUMPS is not set")
	}
	for _, dump := range filepath.SplitList(dumps) {
		res := compareWithDump(t, dump)
		res.log(t, dump)
		if res.eventsDiffer > 0 {
			t.Errorf("%s: %d files with different code path events", dump, res.eventsDiffer)
		}
	}
}
