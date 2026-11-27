package scope

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/octoberswimmer/skyfire/estree"
)

// eslintScopeCase is a line of testdata/eslint_scope_tests.jsonl: an
// analyze call that a test of eslint-scope 8.4.0 makes, with the analysis
// that eslint-scope returns (internal/upstream/capture-eslint-scope-tests.mjs).
type eslintScopeCase struct {
	File  string `json:"file"`
	Title string `json:"title"`
	Code  string `json:"code"`
	Parse struct {
		SourceType   string `json:"sourceType"`
		EcmaFeatures struct {
			JSX bool `json:"jsx"`
		} `json:"ecmaFeatures"`
	} `json:"parse"`
	Options struct {
		Optimistic       bool            `json:"optimistic"`
		IgnoreEval       bool            `json:"ignoreEval"`
		NodejsScope      bool            `json:"nodejsScope"`
		ImpliedStrict    bool            `json:"impliedStrict"`
		SourceType       string          `json:"sourceType"`
		EcmaVersion      int             `json:"ecmaVersion"`
		JSX              bool            `json:"jsx"`
		ChildVisitorKeys json.RawMessage `json:"childVisitorKeys"`
		Fallback         any             `json:"fallback"`
	} `json:"options"`
	Skip  string          `json:"skip"`
	Error string          `json:"error"`
	Dump  json.RawMessage `json:"dump"`
}

// TestESLintScopeTests runs the analyses of eslint-scope's own tests and
// compares every scope, variable, definition and reference with the
// result of eslint-scope 8.4.0. The cases are those of eslint-scope's
// tests folder (all files but typescript.js), named by file and test
// title; the comparison covers more than the tests' assertions, since it
// compares the whole analysis.
//
// Regenerate testdata/eslint_scope_tests.jsonl with
//
//	ESLINT_ENGINE_NODE_MODULES=<node_modules> node internal/upstream/capture-eslint-scope-tests.mjs <eslint-scope tests folder> > testdata/eslint_scope_tests.jsonl
func TestESLintScopeTests(t *testing.T) {
	f, err := os.Open(filepath.Join("testdata", "eslint_scope_tests.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 16<<20), 16<<20)
	n := 0
	for sc.Scan() {
		var c eslintScopeCase
		if err := json.Unmarshal(sc.Bytes(), &c); err != nil {
			t.Fatal(err)
		}
		n++
		t.Run(c.File+"/"+c.Title, func(t *testing.T) {
			if c.Skip != "" {
				t.Skip(c.Skip)
			}
			if c.Error != "" {
				t.Skipf("eslint-scope throws %q for a tree the test changed", c.Error)
			}
			parseType := c.Parse.SourceType
			if parseType != "module" && parseType != "commonjs" {
				parseType = "script"
			}
			program, err := estree.Parse(c.Code, estree.Options{JSX: c.Parse.EcmaFeatures.JSX, SourceType: parseType})
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			opts := Options{
				Optimistic:    c.Options.Optimistic,
				IgnoreEval:    c.Options.IgnoreEval,
				NodejsScope:   c.Options.NodejsScope,
				ImpliedStrict: c.Options.ImpliedStrict,
				SourceType:    c.Options.SourceType,
				EcmaVersion:   c.Options.EcmaVersion,
				JSX:           c.Options.JSX,
			}
			switch string(c.Options.ChildVisitorKeys) {
			case "":
				opts.ChildVisitorKeys = estraverseChildVisitorKeys
			case `"KEYS"`:
				opts.ChildVisitorKeys = espreeChildVisitorKeys
			default:
				var keys map[string][]string
				if err := json.Unmarshal(c.Options.ChildVisitorKeys, &keys); err != nil {
					t.Fatal(err)
				}
				opts.ChildVisitorKeys = MergeVisitorKeys(estraverseChildVisitorKeys, keys)
			}
			sm, err := Analyze(program, opts)
			if err != nil {
				t.Fatalf("analyze: %v", err)
			}
			got := dumpAnalysis(sm, program, espreeChildVisitorKeys, nil)
			gotJSON, _ := json.Marshal(got)
			var gotAny, wantAny map[string]any
			_ = json.Unmarshal(gotJSON, &gotAny)
			if err := json.Unmarshal(c.Dump, &wantAny); err != nil {
				t.Fatal(err)
			}
			for k := range gotAny {
				if _, ok := wantAny[k]; !ok {
					delete(gotAny, k)
				}
			}
			var diffs []string
			diffJSON("", gotAny, wantAny, &diffs, 20)
			for _, d := range diffs {
				t.Error(d)
			}
		})
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("no cases")
	}
}
