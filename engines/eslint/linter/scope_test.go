package linter

import (
	"testing"

	"github.com/octoberswimmer/skyfire/estree"
)

// globalNames verifies text as TypeScript and reports which of names the
// global scope declares.
func globalNames(t *testing.T, parserOptions map[string]any, program *ProgramScope, names ...string) map[string]bool {
	t.Helper()
	config := &Config{LanguageOptions: LanguageOptions{
		EcmaVersion:   2026,
		SourceType:    "module",
		Parser:        estree.Options{TypeScript: true, SourceType: "module"},
		ParserOptions: parserOptions,
	}}
	var sc *SourceCode
	if _, err := (&Linter{}).Verify("export const a = 1;\n", config, VerifyOptions{Filename: "a.ts", ProgramScope: program, OnSourceCode: func(s *SourceCode) { sc = s }}); err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, name := range names {
		_, found[name] = sc.ScopeManager().GlobalScope.Set[name]
	}
	return found
}

func TestVerify_takes_the_scope_libs_from_the_program_when_the_parser_options_leave_lib_unset(t *testing.T) {
	// typescript-eslint's lib "lib" is es5, dom, webworker.importscripts and
	// scripthost; its esnext has no dom. The ECMAScript globals of
	// ecmaVersion are in the global scope whatever the libs.
	es5 := &ProgramScope{Lib: []string{"lib"}}
	if got := globalNames(t, nil, es5, "HTMLElement", "PromiseLike"); !got["HTMLElement"] || !got["PromiseLike"] {
		t.Errorf("program lib lib: %v", got)
	}
	if got := globalNames(t, map[string]any{"lib": nil}, es5, "HTMLElement"); !got["HTMLElement"] {
		t.Errorf("a null lib is unset: %v", got)
	}
	if got := globalNames(t, map[string]any{"lib": []any{"es2021"}}, es5, "HTMLElement", "PromiseLike"); got["HTMLElement"] || !got["PromiseLike"] {
		t.Errorf("parser options lib es2021: %v", got)
	}
	if got := globalNames(t, nil, nil, "HTMLElement"); got["HTMLElement"] {
		t.Errorf("no program (esnext): %v", got)
	}
}

func TestScopeLanguageOptions_fills_the_jsx_names_the_parser_options_leave_out_and_keeps_the_configuration(t *testing.T) {
	program := &ProgramScope{Lib: []string{"es2020"}, JSXPragma: "h", JSXFragmentName: "Frag"}
	options := &LanguageOptions{Parser: estree.Options{TypeScript: true}, ParserOptions: map[string]any{"jsxPragma": nil}}
	got := scopeLanguageOptions(options, program)
	if v, ok := got.ParserOptions["jsxPragma"]; !ok || v != nil {
		t.Errorf("jsxPragma %v, want the configured null", v)
	}
	if got.ParserOptions["jsxFragmentName"] != "Frag" {
		t.Errorf("jsxFragmentName %v", got.ParserOptions["jsxFragmentName"])
	}
	if len(options.ParserOptions) != 1 {
		t.Errorf("the configuration's parser options changed: %v", options.ParserOptions)
	}
	js := &LanguageOptions{ParserOptions: map[string]any{}}
	if scopeLanguageOptions(js, program) != js {
		t.Error("JavaScript options changed")
	}
}

func TestScopeLanguageOptions_sets_a_null_jsx_pragma_for_the_automatic_jsx_runtime(t *testing.T) {
	program := &ProgramScope{AutomaticJSXRuntime: true}
	options := &LanguageOptions{Parser: estree.Options{TypeScript: true}, ParserOptions: map[string]any{}}
	got := scopeLanguageOptions(options, program)
	if v, ok := got.ParserOptions["jsxPragma"]; !ok || v != nil {
		t.Errorf("jsxPragma %v (%v), want null", v, ok)
	}
	configured := &LanguageOptions{Parser: estree.Options{TypeScript: true}, ParserOptions: map[string]any{"jsxPragma": "React"}}
	if got := scopeLanguageOptions(configured, program); got.ParserOptions["jsxPragma"] != "React" {
		t.Errorf("configured jsxPragma replaced by %v", got.ParserOptions["jsxPragma"])
	}
}

// reactReferences verifies a .tsx file that imports React and uses JSX,
// and returns the number of references to the import.
func reactReferences(t *testing.T, program *ProgramScope) int {
	t.Helper()
	config := &Config{LanguageOptions: LanguageOptions{
		EcmaVersion:   2026,
		SourceType:    "module",
		Parser:        estree.Options{TypeScript: true, JSX: true, SourceType: "module"},
		ParserOptions: map[string]any{"ecmaFeatures": map[string]any{"jsx": true}},
	}}
	var sc *SourceCode
	text := "import React from 'react';\n\nexport const A = () => <div />;\n"
	if _, err := (&Linter{}).Verify(text, config, VerifyOptions{Filename: "a.tsx", ProgramScope: program, OnSourceCode: func(s *SourceCode) { sc = s }}); err != nil {
		t.Fatal(err)
	}
	module := sc.ScopeManager().GlobalScope.ChildScopes[0]
	variable, ok := module.Set["React"]
	if !ok {
		t.Fatalf("no React variable in the %s scope", module.Type)
	}
	return len(variable.References)
}

func TestVerify_references_the_jsx_pragma_only_without_the_automatic_jsx_runtime(t *testing.T) {
	// @typescript-eslint/parser 8.74.0 sets jsxPragma to null when the
	// program's jsx is react-jsx or react-jsxdev and jsxFactory is unset.
	if got := reactReferences(t, &ProgramScope{}); got != 1 {
		t.Errorf("jsx react: %d references, want 1", got)
	}
	if got := reactReferences(t, &ProgramScope{AutomaticJSXRuntime: true}); got != 0 {
		t.Errorf("jsx react-jsx: %d references, want 0", got)
	}
}
