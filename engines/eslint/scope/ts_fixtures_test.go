package scope

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/octoberswimmer/skyfire/estree"
)

// TestTSScopeManagerFixtures analyzes the fixtures of
// @typescript-eslint/scope-manager 8.74.0 with AnalyzeTS and compares
// every scope, variable, definition and reference with the analysis of
// @typescript-eslint/parser. Regenerate testdata/ts_scope_manager_fixtures.jsonl
// with
//
//	ESLINT_ENGINE_NODE_MODULES=<node_modules> node internal/upstream/capture-ts-fixtures.js <fixtures folder> > testdata/ts_scope_manager_fixtures.jsonl
func TestTSScopeManagerFixtures(t *testing.T) {
	f, err := os.Open(filepath.Join("testdata", "ts_scope_manager_fixtures.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 16<<20), 16<<20)
	n := 0
	for sc.Scan() {
		var c struct {
			File    string            `json:"file"`
			Code    string            `json:"code"`
			Options map[string]string `json:"options"`
			Error   string            `json:"error"`
			Dump    json.RawMessage   `json:"dump"`
		}
		if err := json.Unmarshal(sc.Bytes(), &c); err != nil {
			t.Fatal(err)
		}
		n++
		name := c.File
		if c.Options["lib"] != "" {
			name += " lib=" + c.Options["lib"]
		}
		t.Run(name, func(t *testing.T) {
			if c.Error != "" {
				t.Skipf("upstream error: %s", c.Error)
			}
			program, err := estree.Parse(c.Code, estree.Options{TypeScript: true, JSX: strings.HasSuffix(c.File, ".tsx"), SourceType: c.Options["sourceType"]})
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			program.SourceType = c.Options["sourceType"]
			opts := TSOptions{SourceType: c.Options["sourceType"], JSXFragmentName: c.Options["jsxFragmentName"]}
			if p, ok := c.Options["jsxPragma"]; ok {
				opts.JSXPragma = &p
			}
			if lib := c.Options["lib"]; lib != "" {
				opts.Lib = strings.Split(lib, ",")
			}
			sm, err := AnalyzeTS(program, opts)
			if err != nil {
				t.Fatalf("analyze: %v", err)
			}
			got := dumpAnalysis(sm, program, tsChildVisitorKeys, nil)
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
