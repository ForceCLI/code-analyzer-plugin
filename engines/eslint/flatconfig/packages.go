package flatconfig

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const eslintJSPackage = "@eslint/js"

// Versions of the packages that Code Analyzer 5.16.0's eslint engine
// bundles, which the port implements.
const (
	eslintVersion        = "9.39.5"
	configHelpersVersion = "0.4.2"
)

// bundledPlugins are the plugin packages of Code Analyzer's base
// configuration: their versions and the namespaces the base configuration
// registers them under.
var bundledPlugins = map[string]struct{ version, namespace string }{
	"@lwc/eslint-plugin-lwc":              {"3.5.0", "@lwc/lwc"},
	"@lwc/eslint-plugin-lwc-platform":     {"6.3.0", "@lwc/lwc-platform"},
	"@salesforce/eslint-plugin-lightning": {"2.0.0", "@salesforce/lightning"},
	"@salesforce-ux/eslint-plugin-slds":   {"1.2.1", "@salesforce-ux/slds"},
	"@typescript-eslint/eslint-plugin":    {"8.68.0", "@typescript-eslint"},
	"eslint-plugin-import":                {"2.32.0", "import"},
	"eslint-plugin-jest":                  {"29.16.0", "jest"},
	"eslint-plugin-jsx-a11y":              {"6.10.2", "jsx-a11y"},
	"eslint-plugin-react":                 {"7.37.5", "react"},
	"eslint-plugin-react-hooks":           {"7.1.1", "react-hooks"},
}

// Environment gives the evaluator the data of packages that the port has
// elsewhere.
type Environment struct {
	// ESLintJSRules returns the rule names of a configuration of
	// @eslint/js 9.39.5 ("all" or "recommended") in the order of the
	// package's file; each rule is set to "error".
	ESLintJSRules func(config string) []string
}

// packageHandler gives the module record of an import of a package, or
// nil and the construct to name in an UnsupportedError.
type packageHandler func(e *evaluator, pkg *installedPackage, subpath string) (*moduleRecord, string, error)

var knownPackages map[string]packageHandler

func init() {
	knownPackages = map[string]packageHandler{
		"globals":       loadGlobals,
		eslintJSPackage: loadESLintJS,
		"eslint":        loadESLint,
	}
	for name := range bundledPlugins {
		knownPackages[name] = loadPlugin
	}
}

func versionMismatch(pkg *installedPackage, want string) string {
	return fmt.Sprintf("version %s of the package '%s' (the port implements version %s)", pkg.version, pkg.name, want)
}

func subpathUnsupported(pkg *installedPackage, subpath string) string {
	return fmt.Sprintf("the module '%s%s'", pkg.name, subpath)
}

// loadGlobals reads the data of the globals package, whose main module
// is module.exports = require('./globals.json'), from the installed
// package, so that any version gives the values the file gets.
func loadGlobals(e *evaluator, pkg *installedPackage, subpath string) (*moduleRecord, string, error) {
	if subpath != "" {
		return nil, subpathUnsupported(pkg, subpath), nil
	}
	entry := packageEntry(pkg, e.esm)
	if entry != "index.js" {
		return nil, fmt.Sprintf("the package 'globals' with the main module '%s'", entry), nil
	}
	main, err := os.ReadFile(filepath.Join(pkg.dir, "index.js"))
	if err != nil {
		return nil, "the package 'globals' without its index.js", nil
	}
	compact := strings.ReplaceAll(strings.Join(strings.Fields(string(main)), ""), `"`, "'")
	compact = strings.TrimPrefix(compact, "'usestrict';")
	if compact != "module.exports=require('./globals.json');" {
		return nil, fmt.Sprintf("version %s of the package 'globals', whose main module does not only export globals.json", pkg.version), nil
	}
	data, err := os.ReadFile(filepath.Join(pkg.dir, "globals.json"))
	if err != nil {
		return nil, "the package 'globals' without its globals.json", nil
	}
	value, err := decodeOrderedJSON(data)
	if err != nil {
		return nil, fmt.Sprintf("the package 'globals' with a globals.json that is not valid JSON (%v)", err), nil
	}
	return &moduleRecord{defaultExport: value}, "", nil
}

// packageEntry returns the main module of a package relative to its
// folder, as Node.js resolves the package name: the "." entry of
// "exports" for the conditions of import or require, otherwise "main",
// otherwise index.js.
func packageEntry(pkg *installedPackage, esm bool) string {
	clean := func(s string) string {
		s = filepath.ToSlash(filepath.Clean(strings.TrimPrefix(s, "./")))
		if !strings.HasSuffix(s, ".js") && !strings.HasSuffix(s, ".json") && !strings.HasSuffix(s, ".cjs") && !strings.HasSuffix(s, ".mjs") {
			if info, err := os.Stat(filepath.Join(pkg.dir, s)); err == nil && info.IsDir() {
				return filepath.ToSlash(filepath.Join(s, "index.js"))
			}
			return s + ".js"
		}
		return s
	}
	if exports, ok := pkg.json["exports"]; ok {
		target := exports
		if m, ok := exports.(map[string]any); ok {
			if dot, ok := m["."]; ok {
				target = dot
			}
		}
		conditions := []string{"node", "require", "default"}
		if esm {
			conditions = []string{"node", "import", "default"}
		}
		for {
			m, ok := target.(map[string]any)
			if !ok {
				break
			}
			var next any
			for _, c := range conditions {
				if v, ok := m[c]; ok {
					next = v
					break
				}
			}
			if next == nil {
				return ""
			}
			target = next
		}
		if s, ok := target.(string); ok {
			return clean(s)
		}
		return ""
	}
	if main, ok := pkg.json["main"].(string); ok && main != "" {
		return clean(main)
	}
	return "index.js"
}

// loadESLintJS gives @eslint/js 9.39.5, the version of the ESLint that
// upstream runs: an object with meta and the configs all and
// recommended, which configurations also register as a plugin.
func loadESLintJS(e *evaluator, pkg *installedPackage, subpath string) (*moduleRecord, string, error) {
	if subpath != "" {
		return nil, subpathUnsupported(pkg, subpath), nil
	}
	if pkg.version != eslintVersion {
		return nil, versionMismatch(pkg, eslintVersion), nil
	}
	if e.env.ESLintJSRules == nil {
		return nil, "the package '@eslint/js'", nil
	}
	configs := NewObject()
	for _, name := range []string{"all", "recommended"} {
		rules := NewObject()
		for _, rule := range e.env.ESLintJSRules(name) {
			rules.Set(rule, "error")
		}
		config := NewObject()
		config.Set("rules", rules)
		configs.Set(name, config)
	}
	plugin := &Plugin{Package: pkg.name, Version: pkg.version, Configs: configs}
	return &moduleRecord{defaultExport: plugin}, "", nil
}

// loadESLint gives eslint/config of ESLint 9.39.5, whose defineConfig and
// globalIgnores come from @eslint/config-helpers 0.4.2.
func loadESLint(e *evaluator, pkg *installedPackage, subpath string) (*moduleRecord, string, error) {
	if subpath != "/config" {
		return nil, subpathUnsupported(pkg, subpath), nil
	}
	if pkg.version != eslintVersion {
		return nil, versionMismatch(pkg, eslintVersion), nil
	}
	helpers, err := (&evaluator{dir: pkg.dir, esm: true, file: e.file}).findPackage("@eslint/config-helpers")
	if err != nil {
		return nil, "", err
	}
	if helpers == nil {
		return nil, "the module 'eslint/config' without the package '@eslint/config-helpers'", nil
	}
	if helpers.version != configHelpersVersion {
		return nil, versionMismatch(helpers, configHelpersVersion), nil
	}
	define := &Function{Name: "defineConfig", call: defineConfig}
	ignores := &Function{Name: "globalIgnores", call: globalIgnores}
	module := NewObject()
	module.Set("defineConfig", define)
	module.Set("globalIgnores", ignores)
	return &moduleRecord{defaultExport: module, named: map[string]Value{"defineConfig": define, "globalIgnores": ignores}}, "", nil
}

// loadPlugin gives a plugin of the base configuration when the installed
// version is the one that upstream bundles. Upstream then uses its own
// copy of the plugin for the namespace, so the rules are the ones the port
// has.
func loadPlugin(e *evaluator, pkg *installedPackage, subpath string) (*moduleRecord, string, error) {
	if subpath != "" {
		return nil, subpathUnsupported(pkg, subpath), nil
	}
	bundled := bundledPlugins[pkg.name]
	if pkg.version != bundled.version {
		return nil, versionMismatch(pkg, bundled.version), nil
	}
	return &moduleRecord{defaultExport: &Plugin{Package: pkg.name, Version: pkg.version, Namespace: bundled.namespace}}, "", nil
}

// decodeOrderedJSON decodes JSON into Values, keeping the order of object
// keys.
func decodeOrderedJSON(data []byte) (Value, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	v, err := decodeJSONValue(decoder)
	if err != nil {
		return nil, err
	}
	if decoder.More() {
		return nil, fmt.Errorf("extra data after the value")
	}
	return v, nil
}

func decodeJSONValue(decoder *json.Decoder) (Value, error) {
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	switch t := token.(type) {
	case json.Delim:
		switch t {
		case '{':
			object := NewObject()
			for decoder.More() {
				keyToken, err := decoder.Token()
				if err != nil {
					return nil, err
				}
				key, _ := keyToken.(string)
				value, err := decodeJSONValue(decoder)
				if err != nil {
					return nil, err
				}
				object.Set(key, value)
			}
			if _, err := decoder.Token(); err != nil {
				return nil, err
			}
			return object, nil
		case '[':
			array := &Array{Elements: []Value{}}
			for decoder.More() {
				value, err := decodeJSONValue(decoder)
				if err != nil {
					return nil, err
				}
				array.Elements = append(array.Elements, value)
			}
			if _, err := decoder.Token(); err != nil {
				return nil, err
			}
			return array, nil
		}
	case json.Number:
		f, err := t.Float64()
		return f, err
	case string, bool, nil:
		return t, nil
	}
	return nil, fmt.Errorf("unexpected token %v", token)
}
