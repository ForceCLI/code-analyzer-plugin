package eslint

// Tests transcribed from test/parser-selection.test.ts of the upstream
// engine. Upstream checks that no violation message contains "Parsing
// error" (or "Unexpected character", "Unexpected token"); since parsing
// errors are log events, not violations, the tests here also check that
// no error event is emitted.

import (
	"slices"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

type parserSelectionFlags struct {
	disableJS, disableLWC, disableTS, disableReact bool
}

// parserSelectionConfig is the config object of upstream's cases: the
// disable flags, file_extensions with the given javascript and typescript
// extensions, html ['.html'], css ['.css'] and other [], and the test
// folder as config_root.
func parserSelectionConfig(t *testing.T, flags parserSelectionFlags, javascript, typescript []string) Config {
	config := defaultConfigForTesting(t)
	config.DisableJavaScriptBaseConfig = flags.disableJS
	config.DisableLWCBaseConfig = flags.disableLWC
	config.DisableTypeScriptBaseConfig = flags.disableTS
	config.DisableReactBaseConfig = flags.disableReact
	config.FileExtensions = FileExtensions{
		JavaScript: javascript,
		TypeScript: typescript,
		HTML:       []string{".html"},
		CSS:        []string{".css"},
		Other:      []string{},
	}
	return config
}

func TestParserSelection(t *testing.T) {
	lwcDecorators := testDataPath(t, "workspaceWithLwcDecorators")
	jsxOnly := testDataPath(t, "workspaceWithJsxOnly")
	mixed := testDataPath(t, "workspaceWithMixedJsJsx")
	multiple := testDataPath(t, "workspaceWithMultipleFiles")
	tsDecorators := testDataPath(t, "workspaceWithTypeScriptDecorators")
	tsWithDecorators := testDataPath(t, "workspaceWithTsDecorators")
	tsx := testDataPath(t, "workspaceWithTsx")
	reactViolations := testDataPath(t, "workspaceWithReactViolations")
	lwcViolations := testDataPath(t, "workspaceWithLwcViolations")
	tsViolations := testDataPath(t, "workspaceWithTsViolations")
	modules := testDataPath(t, "workspaceWithModuleFiles")
	js := []string{".js"}
	ts := []string{".ts"}
	parsingError := []string{"Parsing error", "Unexpected character"}

	for _, c := range []struct {
		name       string
		flags      parserSelectionFlags
		javascript []string
		typescript []string
		folders    []string
		targets    []string
		rules      []string
		// errorTexts are the texts that upstream looks for in violation
		// messages.
		errorTexts []string
		check      func(t *testing.T, violations []engineapi.Violation)
	}{
		{name: "Scenario 1: LWC decorators in .js files with disable_lwc_base_config parse with Babel",
			flags: parserSelectionFlags{disableLWC: true}, javascript: js, typescript: ts,
			folders: []string{lwcDecorators}, targets: []string{lwcDecorators + "/lwcComponent.js"}, rules: []string{"no-unused-vars"}, errorTexts: parsingError},
		{name: "Scenario 1: @api, @track and @wire decorators",
			flags: parserSelectionFlags{disableLWC: true, disableReact: true}, javascript: js, typescript: ts,
			folders: []string{lwcDecorators}, targets: []string{lwcDecorators + "/lwcComponent.js"}, rules: []string{"no-debugger"}, errorTexts: parsingError},
		{name: "Scenario 2: .jsx files with only .jsx configured parse with Espree",
			flags: parserSelectionFlags{disableLWC: true}, javascript: []string{".jsx"}, typescript: ts,
			folders: []string{jsxOnly}, targets: []string{jsxOnly + "/ReactComponent.jsx"}, rules: []string{"no-unused-vars"}, errorTexts: []string{"Parsing error"}},
		{name: "Scenario 3: mixed .js and .jsx files parse with Babel",
			flags: parserSelectionFlags{disableLWC: true}, javascript: []string{".js", ".jsx"}, typescript: ts,
			folders: []string{mixed}, targets: []string{mixed + "/lwcFile.js", mixed + "/reactFile.jsx"}, rules: []string{"no-debugger"}, errorTexts: parsingError},
		{name: "Scenario 4: the default extensions include .js and parse with Babel",
			flags: parserSelectionFlags{disableLWC: true}, javascript: []string{".js", ".cjs", ".mjs", ".jsx"}, typescript: ts,
			folders: []string{lwcDecorators}, targets: []string{lwcDecorators + "/lwcComponent.js"}, rules: []string{"no-debugger"}, errorTexts: parsingError},
		{name: "Scenario 6: decorators parse with both LWC and React disabled",
			flags: parserSelectionFlags{disableLWC: true, disableReact: true}, javascript: js, typescript: ts,
			folders: []string{lwcDecorators}, targets: []string{lwcDecorators + "/lwcComponent.js"}, rules: []string{"no-debugger"}, errorTexts: parsingError},
		{name: "Edge Case 1: .ts files with decorators parse with the TypeScript parser",
			flags: parserSelectionFlags{disableLWC: true}, javascript: js, typescript: ts,
			folders: []string{tsDecorators}, targets: []string{tsDecorators + "/tsComponent.ts"}, rules: []string{"no-debugger"}, errorTexts: parsingError},
		{name: "Edge Case 1: .tsx files with decorators parse with the TypeScript parser",
			flags: parserSelectionFlags{disableLWC: true}, javascript: js, typescript: []string{".ts", ".tsx"},
			folders: []string{tsDecorators}, targets: []string{tsDecorators + "/tsxComponent.tsx"}, rules: []string{"no-debugger"}, errorTexts: parsingError},
		{name: "Edge Case 3: a .js file is not scanned when only .jsx is configured",
			flags: parserSelectionFlags{disableLWC: true}, javascript: []string{".jsx"}, typescript: ts,
			folders: []string{lwcDecorators}, targets: []string{lwcDecorators + "/lwcComponent.js"}, rules: []string{"no-debugger"},
			check: func(t *testing.T, violations []engineapi.Violation) {
				if len(violations) != 0 {
					t.Errorf("violations %s", violationsJSON(violations))
				}
			}},
		{name: "Edge Case 4: multiple files where some have violations",
			flags: parserSelectionFlags{disableLWC: true}, javascript: js, typescript: ts,
			folders: []string{multiple}, targets: []string{multiple + "/validLwc.js", multiple + "/withViolations.js"}, rules: []string{"no-debugger", "no-var"}, errorTexts: parsingError,
			check: func(t *testing.T, violations []engineapi.Violation) {
				if len(violationsOfRule(violations, "no-debugger")) == 0 || len(violationsOfRule(violations, "no-var")) == 0 {
					t.Errorf("violations %s", violationsJSON(violations))
				}
			}},
		{name: "Edge Case 4: all files parse when decorators are present",
			flags: parserSelectionFlags{disableLWC: true, disableReact: true}, javascript: js, typescript: ts,
			folders: []string{multiple}, targets: []string{multiple + "/validLwc.js", multiple + "/withViolations.js"}, rules: []string{"no-unused-vars"}, errorTexts: parsingError},
		{name: "Edge Case 5: Babel when .js is first",
			flags: parserSelectionFlags{disableLWC: true}, javascript: []string{".js", ".jsx", ".mjs"}, typescript: ts,
			folders: []string{lwcDecorators}, targets: []string{lwcDecorators + "/lwcComponent.js"}, rules: []string{"no-debugger"}, errorTexts: parsingError},
		{name: "Edge Case 5: Babel when .js is last",
			flags: parserSelectionFlags{disableLWC: true}, javascript: []string{".jsx", ".mjs", ".js"}, typescript: ts,
			folders: []string{lwcDecorators}, targets: []string{lwcDecorators + "/lwcComponent.js"}, rules: []string{"no-debugger"}, errorTexts: parsingError},
		{name: "Edge Case 5: Espree when .js is not configured",
			flags: parserSelectionFlags{disableLWC: true}, javascript: []string{".jsx", ".mjs", ".cjs"}, typescript: ts,
			folders: []string{jsxOnly}, targets: []string{jsxOnly + "/ReactComponent.jsx"}, rules: []string{"no-debugger"}, errorTexts: []string{"Parsing error"}},
		{name: "JS and LWC disabled: .js files with decorators parse",
			flags: parserSelectionFlags{disableJS: true, disableLWC: true}, javascript: js, typescript: ts,
			folders: []string{lwcDecorators}, targets: []string{lwcDecorators + "/lwcComponent.js"}, rules: []string{"no-debugger"}, errorTexts: parsingError},
		{name: "JS and LWC disabled: .jsx files parse with only .jsx configured",
			flags: parserSelectionFlags{disableJS: true, disableLWC: true}, javascript: []string{".jsx"}, typescript: ts,
			folders: []string{jsxOnly}, targets: []string{jsxOnly + "/ReactComponent.jsx"}, rules: []string{"no-debugger"}, errorTexts: []string{"Parsing error"}},
		{name: "JS and LWC disabled: .mjs and .cjs files parse",
			flags: parserSelectionFlags{disableJS: true, disableLWC: true}, javascript: []string{".mjs", ".cjs"}, typescript: ts,
			folders: []string{modules}, targets: []string{modules + "/module.mjs"}, rules: []string{"no-debugger"}, errorTexts: []string{"Parsing error"}},
		{name: "JS and LWC disabled: mixed .js and .jsx files parse",
			flags: parserSelectionFlags{disableJS: true, disableLWC: true}, javascript: []string{".js", ".jsx"}, typescript: ts,
			folders: []string{mixed}, targets: []string{mixed + "/lwcFile.js", mixed + "/reactFile.jsx"}, rules: []string{"no-debugger"}, errorTexts: parsingError},
		{name: "JS, LWC and React disabled: decorators parse",
			flags: parserSelectionFlags{disableJS: true, disableLWC: true, disableReact: true}, javascript: js, typescript: ts,
			folders: []string{lwcDecorators}, targets: []string{lwcDecorators + "/lwcComponent.js"}, rules: []string{"no-debugger"}, errorTexts: parsingError},
		{name: "TypeScript disabled: .ts files with decorators parse",
			flags: parserSelectionFlags{disableTS: true}, javascript: js, typescript: ts,
			folders: []string{tsWithDecorators}, targets: []string{tsWithDecorators + "/tsComponent.ts"}, rules: []string{"no-debugger"}, errorTexts: parsingError},
		{name: "TypeScript disabled: .tsx files parse",
			flags: parserSelectionFlags{disableTS: true}, javascript: js, typescript: []string{".tsx"},
			folders: []string{tsx}, targets: []string{tsx + "/ReactTsComponent.tsx"}, rules: []string{"no-debugger"}, errorTexts: []string{"Parsing error"}},
		{name: "All JavaScript base configs disabled: React JSX files parse",
			flags: parserSelectionFlags{disableJS: true, disableLWC: true, disableReact: true}, javascript: []string{".jsx"}, typescript: ts,
			folders: []string{reactViolations}, targets: []string{reactViolations + "/ComponentWithViolations.jsx"}, rules: []string{"no-debugger"}, errorTexts: []string{"Parsing error"}},
		{name: "JavaScript disabled: LWC files parse with the LWC parser",
			flags: parserSelectionFlags{disableJS: true}, javascript: js, typescript: ts,
			folders: []string{lwcViolations}, targets: []string{lwcViolations + "/lwcComponentWithViolations.js"}, rules: []string{"no-debugger"}, errorTexts: parsingError},
		{name: "JavaScript and React disabled: React and LWC files parse",
			flags: parserSelectionFlags{disableJS: true, disableReact: true}, javascript: []string{".js", ".jsx"}, typescript: ts,
			folders: []string{lwcViolations, reactViolations}, targets: []string{lwcViolations + "/lwcComponentWithViolations.js", reactViolations + "/ComponentWithViolations.jsx"},
			rules: []string{"no-debugger"}, errorTexts: parsingError},
		{name: "JavaScript, LWC and TypeScript disabled: JSX files parse",
			flags: parserSelectionFlags{disableJS: true, disableLWC: true, disableTS: true}, javascript: []string{".jsx"}, typescript: ts,
			folders: []string{reactViolations}, targets: []string{reactViolations + "/ComponentWithViolations.jsx"}, rules: []string{"no-debugger"}, errorTexts: []string{"Parsing error"}},
		{name: "TypeScript disabled: TypeScript files parse",
			flags: parserSelectionFlags{disableTS: true}, javascript: js, typescript: ts,
			folders: []string{tsViolations}, targets: []string{tsViolations + "/tsFileWithViolations.ts"}, rules: []string{"no-debugger"}, errorTexts: []string{"Parsing error", "Unexpected token"}},
		{name: "ParserOnly: JS base rules do not run with JS, LWC and React disabled",
			flags: parserSelectionFlags{disableJS: true, disableLWC: true, disableReact: true}, javascript: js, typescript: ts,
			folders: []string{multiple}, targets: []string{multiple + "/withViolations.js"}, rules: []string{"no-debugger", "no-var"}, errorTexts: parsingError,
			check: func(t *testing.T, violations []engineapi.Violation) {
				if len(violationsOfRule(violations, "no-debugger"))+len(violationsOfRule(violations, "no-var")) != 0 {
					t.Errorf("violations %s", violationsJSON(violations))
				}
			}},
		{name: "ParserOnly: TypeScript base rules do not run with TypeScript disabled",
			flags: parserSelectionFlags{disableTS: true, disableReact: true}, javascript: js, typescript: ts,
			folders: []string{tsViolations}, targets: []string{tsViolations + "/tsFileWithViolations.ts"}, rules: []string{"no-debugger", "@typescript-eslint/no-unused-vars"},
			errorTexts: []string{"Parsing error", "Unexpected token"},
			check: func(t *testing.T, violations []engineapi.Violation) {
				if len(violationsOfRule(violations, "@typescript-eslint/no-unused-vars")) != 0 {
					t.Errorf("violations %s", violationsJSON(violations))
				}
			}},
		{name: "ParserOnly: no TypeScript parser without TypeScript extensions",
			flags: parserSelectionFlags{disableTS: true, disableReact: true}, javascript: js, typescript: []string{},
			folders: []string{lwcDecorators}, targets: []string{lwcDecorators + "/lwcComponent.js"}, rules: []string{"no-debugger"}, errorTexts: []string{"Parsing error"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			engine := createEngineFromPlugin(t, parserSelectionConfig(t, c.flags, c.javascript, c.typescript))
			events := collectEvents(engine)
			results := runEngine(t, engine, c.rules, runOptions(t, newWorkspaceWithTargets(c.folders, c.targets)))
			if results.Violations == nil {
				t.Error("violations are undefined")
			}
			for _, v := range results.Violations {
				for _, text := range c.errorTexts {
					if strings.Contains(v.Message, text) {
						t.Errorf("parsing error %s", violationJSON(v))
					}
				}
			}
			if errors := events.logEvents(engineapi.LogLevelError); len(errors) != 0 {
				t.Errorf("error events %v", errors)
			}
			if c.check != nil {
				c.check(t, results.Violations)
			}
		})
	}
}

func TestParserSelection_engines_are_created_for_configs_without_files_to_run(t *testing.T) {
	for _, c := range []struct {
		name                   string
		flags                  parserSelectionFlags
		javascript, typescript []string
	}{
		// Scenario 5 checks its config object only: .mjs and .cjs, no .js.
		{"Scenario 5: only .mjs and .cjs", parserSelectionFlags{disableLWC: true}, []string{".mjs", ".cjs"}, []string{".ts"}},
		{"Edge Case 2: empty javascript extensions", parserSelectionFlags{disableLWC: true}, []string{}, []string{".ts"}},
		{"no JavaScript extensions with JS and LWC disabled", parserSelectionFlags{disableJS: true, disableLWC: true}, []string{}, []string{".ts"}},
		{"parserOnly without JavaScript and TypeScript extensions", parserSelectionFlags{disableJS: true, disableLWC: true, disableTS: true, disableReact: true}, []string{}, []string{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			engine := createEngineFromPlugin(t, parserSelectionConfig(t, c.flags, c.javascript, c.typescript))
			if engine.Name() != "eslint" {
				t.Errorf("name %s", engine.Name())
			}
			got := engine.(*Engine).Config().FileExtensions.JavaScript
			if !slices.Equal(got, c.javascript) {
				t.Errorf("javascript extensions %v", got)
			}
		})
	}
}
