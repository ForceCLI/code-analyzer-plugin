package typeinfo

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/microsoft/typescript-go/pkg/tsapi"
)

func TestScopeOptionsOf_gives_the_libs_that_lib_names_as_TypeScript_5_9_reads_them(t *testing.T) {
	options := &tsapi.CompilerOptions{Lib: []string{
		"lib.es2019.d.ts",
		"lib.DOM.d.ts",
		// TypeScript 7 gives the es2025 files for esnext.promise and
		// esnext.iterator, and accepts es2025 and esnext.date, which 5.9.3
		// rejects.
		"lib.es2025.promise.d.ts",
		"lib.es2025.iterator.d.ts",
		"lib.es2025.d.ts",
		"lib.esnext.date.d.ts",
	}}
	got := ScopeOptionsOf(options).Lib
	want := []string{"es2019", "dom", "esnext.promise", "esnext.iterator"}
	if !slices.Equal(got, want) {
		t.Errorf("lib %v, want %v", got, want)
	}
}

func TestScopeOptionsOf_gives_the_default_lib_of_the_target(t *testing.T) {
	for _, tc := range []struct {
		target tsapi.ScriptTarget
		want   string
	}{
		{tsapi.ScriptTargetNone, "lib"},
		{tsapi.ScriptTargetES5, "lib"},
		{tsapi.ScriptTargetES2015, "es6"},
		{tsapi.ScriptTargetES2020, "es2020.full"},
		{tsapi.ScriptTargetES2024, "es2024.full"},
		// TypeScript 5.9.3 has no ES2025 target and leaves it unset.
		{tsapi.ScriptTargetES2025, "lib"},
		{tsapi.ScriptTargetESNext, "esnext.full"},
	} {
		got := ScopeOptionsOf(&tsapi.CompilerOptions{Target: tc.target}).Lib
		if !slices.Equal(got, []string{tc.want}) {
			t.Errorf("target %v: lib %v, want %s", tc.target, got, tc.want)
		}
	}
}

func TestScopeOptionsOf_gives_an_empty_lib_for_an_empty_lib_option(t *testing.T) {
	got := ScopeOptionsOf(&tsapi.CompilerOptions{Lib: []string{}, Target: tsapi.ScriptTargetES2020}).Lib
	if got == nil || len(got) != 0 {
		t.Errorf("lib %v, want []", got)
	}
}

func TestScopeOptionsOf_takes_the_first_name_of_the_jsx_factories(t *testing.T) {
	got := ScopeOptionsOf(&tsapi.CompilerOptions{JsxFactory: "preact.h", JsxFragmentFactory: " Fragment "})
	if got.JSXPragma != "preact" || got.JSXFragmentName != "Fragment" {
		t.Errorf("jsxPragma %q, jsxFragmentName %q", got.JSXPragma, got.JSXFragmentName)
	}
	got = ScopeOptionsOf(&tsapi.CompilerOptions{})
	if got.JSXPragma != "" || got.JSXFragmentName != "" {
		t.Errorf("jsxPragma %q, jsxFragmentName %q without factories", got.JSXPragma, got.JSXFragmentName)
	}
}

func TestScopeOptionsOfConfig_reads_the_configuration_and_its_base(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("base.json", `{"compilerOptions": {"target": "es2017"}}`)
	write("tsconfig.json", `{"extends": "./base.json"}`)
	got, ok := ScopeOptionsOfConfig(filepath.Join(dir, "tsconfig.json"))
	if !ok || !slices.Equal(got.Lib, []string{"es2017.full"}) {
		t.Errorf("options %v, %v", got, ok)
	}
	if _, ok := ScopeOptionsOfConfig(filepath.Join(dir, "missing", "tsconfig.json")); ok {
		t.Error("options for a missing configuration")
	}
}

func TestScopeOptionsOfConfig_marks_the_automatic_jsx_runtime_without_a_jsx_factory(t *testing.T) {
	for _, tc := range []struct {
		compilerOptions string
		want            bool
	}{
		{`{"jsx": "react-jsx"}`, true},
		{`{"jsx": "react-jsxdev"}`, true},
		{`{"jsx": "react-jsx", "jsxFactory": "h"}`, false},
		{`{"jsx": "react"}`, false},
		{`{"jsx": "preserve"}`, false},
		{`{}`, false},
	} {
		dir := t.TempDir()
		config := filepath.Join(dir, "tsconfig.json")
		if err := os.WriteFile(config, []byte(`{"compilerOptions": `+tc.compilerOptions+`}`), 0o644); err != nil {
			t.Fatal(err)
		}
		got, ok := ScopeOptionsOfConfig(config)
		if !ok || got.AutomaticJSXRuntime != tc.want {
			t.Errorf("%s: automatic JSX runtime %v (%v), want %v", tc.compilerOptions, got.AutomaticJSXRuntime, ok, tc.want)
		}
	}
}
