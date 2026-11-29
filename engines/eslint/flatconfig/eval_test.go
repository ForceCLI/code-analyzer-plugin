package flatconfig

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeFiles writes files below a new temporary folder and returns it.
func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

var testEnvironment = Environment{ESLintJSRules: func(config string) []string {
	if config == "recommended" {
		return []string{"no-debugger", "no-undef"}
	}
	return []string{"no-console", "no-debugger", "no-undef"}
}}

// toJSON converts a value to JSON, writing undefined as "<undefined>",
// plugins as "<plugin name>" and functions as "<function name>".
func toJSON(v Value) any {
	switch x := v.(type) {
	case *Object:
		m := map[string]any{}
		for _, k := range x.Keys() {
			value, _ := x.Get(k)
			m[k] = toJSON(value)
		}
		return m
	case *Array:
		list := []any{}
		for _, e := range x.Elements {
			list = append(list, toJSON(e))
		}
		return list
	case *Plugin:
		return "<plugin " + x.Package + ">"
	case *Function:
		return "<function " + x.Name + ">"
	}
	if v == Undefined {
		return "<undefined>"
	}
	return v
}

func evaluateJSON(t *testing.T, file string) string {
	t.Helper()
	v, err := Evaluate(file, testEnvironment)
	if err != nil {
		t.Fatalf("Evaluate(%s): %v", filepath.Base(file), err)
	}
	var b strings.Builder
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(toJSON(v)); err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func TestEvaluate_supported_constructs(t *testing.T) {
	for _, c := range []struct {
		name, file, source, want string
	}{
		{"an ES module's default export of literals", "eslint.config.mjs",
			"export default [{ name: 'a', files: ['**/*.js'], rules: { 'no-undef': 'error', semi: [2, 'always'], 'max-len': ['warn', { code: 80, ignoreUrls: true }] }, settings: { x: null, y: false, z: -1 } }];",
			`[{"files":["**/*.js"],"name":"a","rules":{"max-len":["warn",{"code":80,"ignoreUrls":true}],"no-undef":"error","semi":[2,"always"]},"settings":{"x":null,"y":false,"z":-1}}]`},
		{"a CommonJS module.exports", "eslint.config.cjs",
			"'use strict';\nmodule.exports = { rules: { 'no-debugger': 0 } };",
			`{"rules":{"no-debugger":0}}`},
		{"module['exports'] with a template literal without substitutions", "eslint.config.cjs",
			"module['exports'] = [{ ignores: [`dist/`] }];",
			`[{"ignores":["dist/"]}]`},
		{"top-level bindings, shorthand properties and spreads", "eslint.config.mjs",
			"const ignores = ['a/', 'b/'];\nlet rules = { 'no-undef': 'off' };\nvar extra = { ...rules, eqeqeq: 'error' };\nexport default [{ ignores }, ...[{ rules: extra }], { rules: { ...undefined, ...null } }];",
			`[{"ignores":["a/","b/"]},{"rules":{"eqeqeq":"error","no-undef":"off"}},{"rules":{}}]`},
		{"computed keys from bindings", "eslint.config.mjs",
			"const ns = '@lwc/lwc/no-api-reassignments';\nexport default { rules: { [ns]: 1, [2]: 'x' } };",
			`{"rules":{"2":"x","@lwc/lwc/no-api-reassignments":1}}`},
		{"member access, optional chaining and void", "eslint.config.mjs",
			"const o = { a: { b: 'warn' }, list: ['x', 'y'] };\nexport default { rules: { ['no-undef']: o.a.b, [`eqeqeq`]: o['a']['b'] }, settings: { first: o.list[0], n: o.list.length, none: o.missing?.b, v: void 0 } };",
			`{"rules":{"eqeqeq":"warn","no-undef":"warn"},"settings":{"first":"x","n":2,"none":"<undefined>","v":"<undefined>"}}`},
		{"a later duplicate key keeps the first position", "eslint.config.mjs",
			"export default { rules: { a: 1, b: 2, a: 0 } };",
			`{"rules":{"a":0,"b":2}}`},
		{"an ES module without a default export gives an empty namespace object", "eslint.config.mjs",
			"const x = 1;",
			`{}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := writeFiles(t, map[string]string{c.file: c.source})
			if got := evaluateJSON(t, filepath.Join(dir, c.file)); got != c.want {
				t.Errorf("got  %s\nwant %s", got, c.want)
			}
		})
	}
}

func TestEvaluate_decides_the_module_type_of_a_js_file_as_node_does(t *testing.T) {
	for _, c := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"type module", map[string]string{"package.json": `{"type":"module"}`, "eslint.config.js": "export default [{}];"}, `[{}]`},
		{"type commonjs", map[string]string{"package.json": `{"type":"commonjs"}`, "eslint.config.js": "module.exports = [{}];"}, `[{}]`},
		{"no type with CommonJS code", map[string]string{"eslint.config.js": "module.exports = { rules: {} };"}, `{"rules":{}}`},
		{"no type with ES module syntax", map[string]string{"package.json": `{"name":"x"}`, "eslint.config.js": "export default { rules: {} };"}, `{"rules":{}}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := writeFiles(t, c.files)
			if got := evaluateJSON(t, filepath.Join(dir, "eslint.config.js")); got != c.want {
				t.Errorf("got %s, want %s", got, c.want)
			}
		})
	}
}

// packageFiles returns the files of a fake installed package.
func packageFiles(name, version string, extra map[string]string) map[string]string {
	files := map[string]string{"node_modules/" + name + "/package.json": `{"name":"` + name + `","version":"` + version + `"}`}
	for k, v := range extra {
		files["node_modules/"+name+"/"+k] = v
	}
	return files
}

func merge(maps ...map[string]string) map[string]string {
	result := map[string]string{}
	for _, m := range maps {
		for k, v := range m {
			result[k] = v
		}
	}
	return result
}

var globalsPackage = packageFiles("globals", "16.5.0", map[string]string{
	"index.js":     "'use strict';\nmodule.exports = require('./globals.json');\n",
	"globals.json": `{"browser":{"window":false,"document":false},"node":{"process":false,"require":false},"jest":{"expect":false}}`,
})

var eslintPackages = merge(packageFiles("eslint", "9.39.5", nil), packageFiles("@eslint/config-helpers", "0.4.2", nil))

func TestEvaluate_imports_of_known_packages(t *testing.T) {
	for _, c := range []struct {
		name  string
		files map[string]string
		file  string
		want  string
	}{
		{"globals from the installed globals.json", merge(globalsPackage, map[string]string{"eslint.config.mjs": "import globals from 'globals';\nexport default [{ languageOptions: { globals: { ...globals.browser, ...globals.jest, $A: 'readonly' } } }];"}),
			"eslint.config.mjs", `[{"languageOptions":{"globals":{"$A":"readonly","document":false,"expect":false,"window":false}}}]`},
		{"globals with require", merge(globalsPackage, map[string]string{"eslint.config.cjs": "const globals = require('globals');\nmodule.exports = [{ languageOptions: { globals: globals.node } }];"}),
			"eslint.config.cjs", `[{"languageOptions":{"globals":{"process":false,"require":false}}}]`},
		{"@eslint/js configs and plugin", merge(packageFiles("@eslint/js", "9.39.5", nil), map[string]string{"eslint.config.mjs": "import js from '@eslint/js';\nexport default [js.configs.recommended, { plugins: { js }, rules: { ...js.configs.all.rules } }];"}),
			"eslint.config.mjs", `[{"rules":{"no-debugger":"error","no-undef":"error"}},{"plugins":{"js":"<plugin @eslint/js>"},"rules":{"no-console":"error","no-debugger":"error","no-undef":"error"}}]`},
		{"a bundled plugin at the bundled version", merge(packageFiles("@lwc/eslint-plugin-lwc", "3.5.0", nil), map[string]string{"eslint.config.cjs": "const lwc = require('@lwc/eslint-plugin-lwc');\nmodule.exports = [{ plugins: { '@lwc/lwc': lwc } }];"}),
			"eslint.config.cjs", `[{"plugins":{"@lwc/lwc":"<plugin @lwc/eslint-plugin-lwc>"}}]`},
		{"defineConfig with extends and globalIgnores", merge(eslintPackages, packageFiles("@eslint/js", "9.39.5", nil), map[string]string{"eslint.config.mjs": `import { defineConfig, globalIgnores } from 'eslint/config';
import js from '@eslint/js';
export default defineConfig([
	globalIgnores(['dist/']),
	{ files: ['src/**/*.js'], ignores: ['src/x.js'], plugins: { js }, extends: ['js/recommended', { files: ['**/*.test.js'], rules: { eqeqeq: 'off' } }], rules: { semi: 'error' } },
	{ extends: [{ rules: { a: 1 } }] },
]);`}),
			"eslint.config.mjs", `[{"ignores":["dist/"],"name":"globalIgnores 0"},{"files":["src/**/*.js"],"ignores":["src/x.js"],"name":"UserConfig[0][1] > js/recommended","rules":{"no-debugger":"error","no-undef":"error"}},{"files":[["src/**/*.js","**/*.test.js"]],"ignores":["src/x.js"],"name":"UserConfig[0][1] > ExtendedConfig[1]","rules":{"eqeqeq":"off"}},{"files":["src/**/*.js"],"ignores":["src/x.js"],"plugins":{"js":"<plugin @eslint/js>"},"rules":{"semi":"error"}},{"name":"UserConfig[0][2] > ExtendedConfig[0]","rules":{"a":1}}]`},
		{"a package in a parent folder's node_modules", merge(globalsPackage, map[string]string{"project/eslint.config.cjs": "module.exports = { languageOptions: { globals: require('globals').jest } };"}),
			"project/eslint.config.cjs", `{"languageOptions":{"globals":{"expect":false}}}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := writeFiles(t, c.files)
			if got := evaluateJSON(t, filepath.Join(dir, c.file)); got != c.want {
				t.Errorf("got  %s\nwant %s", got, c.want)
			}
		})
	}
}

func TestEvaluate_rejects_constructs_it_does_not_evaluate(t *testing.T) {
	for _, c := range []struct {
		name   string
		files  map[string]string
		file   string
		source string
		want   string
	}{
		{"a function call", nil, "eslint.config.mjs", "export default [\n  makeConfig()\n];", "a call of 'makeConfig' at line 2, column 3"},
		{"a conditional", nil, "eslint.config.mjs", "export default [{ rules: { a: 1 ? 'off' : 'on' } }];", "a conditional expression at line 1, column 31"},
		{"process.env", nil, "eslint.config.mjs", "export default [{ rules: { a: process.env.X } }];", "the identifier 'process', which the file does not declare at line 1, column 31"},
		{"an arrow function", nil, "eslint.config.mjs", "export default [{ files: [(f) => true] }];", "a function at line 1, column 27"},
		{"a regular expression", nil, "eslint.config.mjs", "export default [{ settings: { a: /x/ } }];", "a regular expression at line 1, column 34"},
		{"a template literal with substitutions", nil, "eslint.config.mjs", "const d = 'x';\nexport default [{ ignores: [`${d}/`] }];", "a template literal with substitutions at line 2, column 29"},
		{"a named export", nil, "eslint.config.mjs", "export const a = 1;\nexport default [];", "a named export at line 1, column 1"},
		{"a mutation", nil, "eslint.config.mjs", "const c = {};\nc.rules = {};\nexport default [c];", "an assignment other than to module.exports at line 2, column 1"},
		{"an if statement", nil, "eslint.config.cjs", "if (true) {}\nmodule.exports = [];", "an if statement at line 1, column 1"},
		{"exports.x", nil, "eslint.config.cjs", "exports.rules = {};", "an assignment other than to module.exports at line 1, column 1"},
		{"a method", nil, "eslint.config.mjs", "export default [{ get rules() { return {}; } }];", "a method, getter or setter at line 1, column 19"},
		{"a relative import", nil, "eslint.config.mjs", "import x from './x.js';\nexport default [x];", "an import of './x.js', which is not a package at line 1, column 15"},
		{"a Node.js module", nil, "eslint.config.cjs", "const fs = require('node:fs');\nmodule.exports = [];", "the Node.js module 'fs' at line 1, column 12"},
		{"an unknown package", packageFiles("eslint-plugin-x", "1.0.0", nil), "eslint.config.mjs", "import x from 'eslint-plugin-x';\nexport default [];", "the package 'eslint-plugin-x' at line 1, column 15"},
		{"a bundled plugin at another version", packageFiles("eslint-plugin-jest", "28.0.0", nil), "eslint.config.cjs", "module.exports = [{ plugins: { jest: require('eslint-plugin-jest') } }];",
			"version 28.0.0 of the package 'eslint-plugin-jest' (the port implements version 29.16.0) at line 1, column 38"},
		{"a plugin's configs", packageFiles("eslint-plugin-react", "7.37.5", nil), "eslint.config.mjs", "import react from 'eslint-plugin-react';\nexport default [react.configs.flat.recommended];",
			"the property 'configs' of the plugin package 'eslint-plugin-react' at line 2, column 23"},
		{"eslint at another version", merge(packageFiles("eslint", "9.20.0", nil), packageFiles("@eslint/config-helpers", "0.4.2", nil)), "eslint.config.mjs", "import { defineConfig } from 'eslint/config';\nexport default defineConfig([]);",
			"version 9.20.0 of the package 'eslint' (the port implements version 9.39.5) at line 1, column 30"},
		{"a namespace import", globalsPackage, "eslint.config.mjs", "import * as g from 'globals';\nexport default [];", "a namespace import of the package 'globals' at line 1, column 8"},
		{"a named import of a CommonJS package", globalsPackage, "eslint.config.mjs", "import { browser } from 'globals';\nexport default [];", "the named import 'browser' of the package 'globals' at line 1, column 10"},
		{"an extends string of a plugin without known configs", merge(eslintPackages, packageFiles("eslint-plugin-jest", "29.16.0", nil)), "eslint.config.cjs",
			"const { defineConfig } = require('eslint/config');\nconst jest = require('eslint-plugin-jest');\nmodule.exports = defineConfig([{ plugins: { jest }, extends: ['jest/recommended'] }]);",
			"the extends entry 'jest/recommended', whose plugin configurations the port does not have at line 3, column 18"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := writeFiles(t, merge(c.files, map[string]string{c.file: c.source}))
			_, err := Evaluate(filepath.Join(dir, c.file), testEnvironment)
			unsupported, ok := err.(*UnsupportedError)
			if !ok {
				t.Fatalf("err = %v (%T), want an UnsupportedError", err, err)
			}
			if unsupported.Error() != c.want {
				t.Errorf("got  %s\nwant %s", unsupported.Error(), c.want)
			}
		})
	}
}

func TestEvaluate_gives_the_errors_that_node_gives(t *testing.T) {
	for _, c := range []struct {
		name   string
		files  map[string]string
		file   string
		source string
		want   string
	}{
		{"a missing package in an ES module", nil, "eslint.config.mjs", "import x from 'missing-pkg/sub';\nexport default [];", "Cannot find package 'missing-pkg' imported from {dir}/eslint.config.mjs"},
		{"a missing package in a CommonJS module", nil, "eslint.config.cjs", "module.exports = require('missing-pkg/sub');", "Cannot find module 'missing-pkg/sub'\nRequire stack:\n- {dir}/eslint.config.cjs"},
		{"module in an ES module", nil, "eslint.config.mjs", "module.exports = [];", "module is not defined in ES module scope"},
		{"require in a .js ES module", map[string]string{"package.json": `{"type":"module"}`}, "eslint.config.js", "const x = require('x');\nexport default [];",
			"require is not defined in ES module scope, you can use import instead\nThis file is being treated as an ES module because it has a '.js' file extension and '{dir}/package.json' contains \"type\": \"module\". To treat it as a CommonJS script, rename it to use the '.cjs' file extension."},
		{"a binding read before its declaration", nil, "eslint.config.mjs", "const a = b;\nconst b = 1;\nexport default [];", "Cannot access 'b' before initialization"},
		{"a property of undefined", nil, "eslint.config.mjs", "const a = {};\nexport default [a.b.c];", "Cannot read properties of undefined (reading 'c')"},
		{"defineConfig without arguments", eslintPackages, "eslint.config.mjs", "import { defineConfig } from 'eslint/config';\nexport default defineConfig();", "Expected one or more arguments."},
		{"defineConfig with a string", eslintPackages, "eslint.config.mjs", "import { defineConfig } from 'eslint/config';\nexport default defineConfig(['x']);", "Expected an object but received x."},
		{"nested extends", eslintPackages, "eslint.config.mjs", "import { defineConfig } from 'eslint/config';\nexport default defineConfig({ extends: [{ extends: [] }] });", "Nested 'extends' is not allowed."},
		{"globalIgnores without patterns", eslintPackages, "eslint.config.mjs", "import { globalIgnores } from 'eslint/config';\nexport default [globalIgnores([])];", "ignorePatterns must contain at least one pattern"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := writeFiles(t, merge(c.files, map[string]string{c.file: c.source}))
			_, err := Evaluate(filepath.Join(dir, c.file), testEnvironment)
			moduleErr, ok := err.(*ModuleError)
			if !ok {
				t.Fatalf("err = %v (%T), want a ModuleError", err, err)
			}
			if want := strings.ReplaceAll(c.want, "{dir}", dir); moduleErr.Message != want {
				t.Errorf("got  %s\nwant %s", moduleErr.Message, want)
			}
		})
	}
}
