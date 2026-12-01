package babel

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/octoberswimmer/skyfire/estree"
)

// eslintAcceptsTypeScript reports whether skyfire parses a .ts or .tsx
// file with the options that code analyzer's ESLint uses for it: JSX only
// for .tsx (engines/eslint/run.go).
func eslintAcceptsTypeScript(source, filename string) bool {
	_, err := estree.Parse(source, estree.Options{TypeScript: true, JSX: strings.HasSuffix(filename, ".tsx"), Flavor: estree.FlavorTSESTree, SourceType: "module"})
	return err == nil
}

type tsCorpusResult struct {
	matched, rejected, skipped int
	failures                   []string
}

// checkTypeScriptCorpus compares parseTypeScript with the recorded
// @babel/parser results of the corpus entries.
func checkTypeScriptCorpus(t *testing.T, sources []corpusSource, asts map[string]corpusAST, oracleEnv string) tsCorpusResult {
	t.Helper()
	var r tsCorpusResult
	for _, src := range sources {
		rec, ok := asts[src.Name]
		if !ok || rec.Parser != "babel" {
			continue
		}
		if !eslintAcceptsTypeScript(src.Source, src.Filename) {
			r.skipped++
			continue
		}
		var got *Node
		var err error
		func() {
			defer func() {
				if p := recover(); p != nil {
					err = errors.New("panic: " + strings.SplitN(strings.TrimSpace(tsPanicText(p)), "\n", 2)[0])
				}
			}()
			got, err = parseTypeScript(src.Source, src.Filename)
		}()
		if rec.Error != nil {
			var perr *ParseError
			if errors.As(err, &perr) {
				r.rejected++
			} else {
				r.failures = append(r.failures, src.Name+": @babel/parser rejects the file ("+*rec.Error+") and the converter accepts it")
			}
			continue
		}
		if err != nil {
			r.failures = append(r.failures, src.Name+": "+err.Error())
			continue
		}
		sum, text := canonicalSHA256(got)
		if sum != *rec.SHA256 {
			r.failures = append(r.failures, src.Name+": AST differs: "+oracleDiff(oracleEnv, src.Name, text))
			continue
		}
		r.matched++
	}
	return r
}

func tsPanicText(v any) string {
	if e, ok := v.(error); ok {
		return e.Error()
	}
	if s, ok := v.(string); ok {
		return s
	}
	return "unknown panic"
}

func TestTypeScript_converter_matches_babel_parser_on_the_corpus(t *testing.T) {
	r := checkTypeScriptCorpus(t, loadCorpusSources(t), loadCorpusASTs(t), "BABEL_AST_ORACLE")
	t.Logf("matched %d, rejected as recorded %d, skipped (ESLint's parse fails) %d, failed %d", r.matched, r.rejected, r.skipped, len(r.failures))
	for _, f := range r.failures {
		t.Error(f)
	}
}

// TestTypeScript_converter_matches_babel_parser_on_an_extra_corpus runs the
// same comparison on a corpus folder (sources.json and ast.json written by
// generate/record-babel-ast.js) named by BABEL_TS_EXTRA_CORPUS, with the
// full dumps in BABEL_TS_EXTRA_ORACLE.
func TestTypeScript_converter_matches_babel_parser_on_an_extra_corpus(t *testing.T) {
	dir := os.Getenv("BABEL_TS_EXTRA_CORPUS")
	if dir == "" {
		t.Skip("BABEL_TS_EXTRA_CORPUS is not set")
	}
	var sources []corpusSource
	loadJSONFile(t, filepath.Join(dir, "sources.json"), &sources)
	var list []corpusAST
	loadJSONFile(t, filepath.Join(dir, "ast.json"), &list)
	asts := map[string]corpusAST{}
	for _, a := range list {
		asts[a.Name] = a
	}
	r := checkTypeScriptCorpus(t, sources, asts, "BABEL_TS_EXTRA_ORACLE")
	t.Logf("matched %d, rejected as recorded %d, skipped (ESLint's parse fails) %d, failed %d", r.matched, r.rejected, r.skipped, len(r.failures))
	if report := os.Getenv("BABEL_TS_EXTRA_REPORT"); report != "" {
		if err := os.WriteFile(report, []byte(strings.Join(r.failures, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	limit := 40
	for i, f := range r.failures {
		if i == limit {
			t.Errorf("and %d more", len(r.failures)-limit)
			break
		}
		t.Error(f)
	}
}

// A top-level await followed by a token after which await could be an
// identifier, in a file without import or export, makes @babel/parser
// parse the file again as a script (ambiguousScriptDifferentAst), where
// await is an identifier: await (x) becomes a call of a function named
// await. The converter keeps skyfire's AwaitExpression and gives the
// Program the script's sourceType and no topLevelAwait, which is the only
// difference from Babel's AST. typescript-estree reports no error for such
// a file, but TypeScript does (TS1375), so it does not occur in code that
// compiles.
func TestTypeScript_ambiguous_top_level_await_keeps_the_await_expression(t *testing.T) {
	file, err := parseTypeScript("await (x);\n", "a.ts")
	if err != nil {
		t.Fatal(err)
	}
	program := file.Child("program")
	if got := program.Str("sourceType"); got != "script" {
		t.Errorf("sourceType = %q, want script", got)
	}
	if program.Has("extra") {
		t.Errorf("Program has extra %s, want none", JSON(program.Obj("extra"), true))
	}
	expr := program.Children("body")[0].Child("expression")
	if expr.Type != "AwaitExpression" {
		t.Errorf("expression is %s, want the AwaitExpression that the converter keeps", expr.Type)
	}
}

func TestTypeScript_parse_errors_are_parse_errors(t *testing.T) {
	cases := map[string]string{
		"a.ts":  "let x = <T>y;\n",
		"b.tsx": "@dec class A {}\n",
		"c.ts":  "let a; let a;\n",
		"d.tsx": "const a = <a>&#x110000;</a>;\n",
		"e.ts":  "let = ;\n",
	}
	for filename, source := range cases {
		_, err := Parse(source, filename)
		var perr *ParseError
		if !errors.As(err, &perr) {
			t.Errorf("Parse(%q, %q) = %v, want a *ParseError", source, filename, err)
		}
	}
}
