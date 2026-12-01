package jest

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// unableToDetectJestVersion is the message of the error that
// detectJestVersion throws.
const unableToDetectJestVersion = "Unable to detect Jest version - please ensure jest package is installed, or otherwise set version explicitly"

// detectJestVersion returns the major version of the installed jest
// package, or the error that utils/detectJestVersion.js throws. Tests
// replace it.
var detectJestVersion = detectInstalledJestVersion

var (
	cachedJestVersionMu sync.Mutex
	cachedJestVersion   float64
)

// detectInstalledJestVersion ports utils/detectJestVersion.js, which
// reads require.resolve('jest/package.json') from the plugin's folder and
// keeps a version that is not 0 or NaN for the rest of the process.
func detectInstalledJestVersion() (float64, error) {
	cachedJestVersionMu.Lock()
	defer cachedJestVersionMu.Unlock()
	if cachedJestVersion != 0 && !math.IsNaN(cachedJestVersion) {
		return cachedJestVersion, nil
	}
	file := findJestPackageJSON()
	if file == "" {
		return 0, errors.New(unableToDetectJestVersion)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return 0, errors.New(unableToDetectJestVersion)
	}
	var pkg map[string]any
	if json.Unmarshal(data, &pkg) != nil {
		return 0, errors.New(unableToDetectJestVersion)
	}
	// version.split is called only on a string; any other truthy value
	// throws inside the try block, which gives the same error.
	version, ok := pkg["version"].(string)
	if !ok || version == "" {
		return 0, errors.New(unableToDetectJestVersion)
	}
	cachedJestVersion = parseDecimalInt(strings.Split(version, ".")[0])
	return cachedJestVersion, nil
}

// findJestPackageJSON returns the file that require.resolve
// ('jest/package.json') finds, or "". Node searches the node_modules
// folders of the requiring module's folder and its ancestors, then its
// global folders. The port has no module folder; it searches from the
// folder of the running executable. Of the global folders it searches
// NODE_PATH, $HOME/.node_modules and $HOME/.node_libraries; Node's
// <prefix>/lib/node, which depends on the location of the node
// executable, is not searched, and the "exports" of a package.json are
// not read.
func findJestPackageJSON() string {
	var folders []string
	if exe, err := os.Executable(); err == nil {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		folders = nodeModulePaths(filepath.Dir(exe))
	}
	folders = append(folders, nodeGlobalPaths()...)
	for _, folder := range folders {
		file := filepath.Join(folder, "jest", "package.json")
		if !filepath.IsAbs(file) {
			if abs, err := filepath.Abs(file); err == nil {
				file = abs
			}
		}
		if info, err := os.Stat(file); err == nil && info.Mode().IsRegular() {
			return file
		}
	}
	return ""
}

// nodeModulePaths ports Module._nodeModulePaths: the node_modules folder
// of each folder from dir up to the root, except of folders that are
// themselves named node_modules.
func nodeModulePaths(dir string) []string {
	var paths []string
	for {
		if filepath.Base(dir) != "node_modules" {
			paths = append(paths, filepath.Join(dir, "node_modules"))
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return paths
		}
		dir = parent
	}
}

// nodeGlobalPaths ports Module._initPaths without <prefix>/lib/node.
func nodeGlobalPaths() []string {
	var paths []string
	for _, p := range filepath.SplitList(os.Getenv("NODE_PATH")) {
		if p != "" {
			paths = append(paths, p)
		}
	}
	home := os.Getenv("HOME")
	if runtime.GOOS == "windows" {
		home = os.Getenv("USERPROFILE")
	}
	if home != "" {
		paths = append(paths, filepath.Join(home, ".node_modules"), filepath.Join(home, ".node_libraries"))
	}
	return paths
}

// parseDecimalInt is parseInt(s, 10).
func parseDecimalInt(s string) float64 {
	s = strings.TrimLeftFunc(s, jsvalue.IsWhiteSpaceOrLineTerminator)
	sign := 1.0
	if s != "" && (s[0] == '+' || s[0] == '-') {
		if s[0] == '-' {
			sign = -1
		}
		s = s[1:]
	}
	end := 0
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	if end == 0 {
		return math.NaN()
	}
	value := 0.0
	for _, c := range s[:end] {
		value = value*10 + float64(c-'0')
	}
	return sign * value
}

// parseJestVersion ports parseJestVersion: a number as it is, the major
// version of a string. Other values throw the TypeError of
// rawVersion.split.
func parseJestVersion(raw any) float64 {
	switch v := raw.(type) {
	case float64:
		return v
	case string:
		return parseDecimalInt(strings.Split(v, ".")[0])
	}
	panic(linter.TypeError("rawVersion.split is not a function or its return value is not iterable"))
}

// jsTruthy reports whether a settings value is truthy in JavaScript.
func jsTruthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case float64:
		return x != 0 && !math.IsNaN(x)
	case string:
		return x != ""
	}
	return true
}

// deprecatedFunctions are the deprecated functions, their replacements
// and the jest version that deprecates them, in the order of the rule.
var deprecatedFunctions = []struct {
	since       float64
	deprecation string
	replacement string
}{
	{15, "jest.resetModuleRegistry", "jest.resetModules"},
	{17, "jest.addMatchers", "expect.extend"},
	{21, "require.requireMock", "jest.requireMock"},
	{21, "require.requireActual", "jest.requireActual"},
	{22, "jest.runTimersToTime", "jest.advanceTimersByTime"},
	{26, "jest.genMockFromModule", "jest.createMockFromModule"},
}

// noDeprecatedFunctions ports no-deprecated-functions.
func noDeprecatedFunctions(ctx *linter.RuleContext) linter.Listeners {
	var raw any
	if jestSettings, ok := ctx.Settings["jest"].(map[string]any); ok {
		raw = jestSettings["version"]
	}
	if !jsTruthy(raw) {
		version, err := detectJestVersion()
		if err != nil {
			panic(err)
		}
		raw = version
	}
	jestVersion := parseJestVersion(raw)
	deprecations := map[string]string{}
	for _, d := range deprecatedFunctions {
		if jestVersion >= d.since {
			deprecations[d.deprecation] = d.replacement
		}
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			callee, ok := node.Callee.(*ast.MemberExpression)
			if !ok {
				return
			}
			deprecation, ok := getNodeName(node)
			if !ok || deprecation == "" {
				return
			}
			replacement, ok := deprecations[deprecation]
			if !ok {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "deprecatedFunction",
				Data:      map[string]any{"deprecation": deprecation, "replacement": replacement},
				Fix: func(fixer *linter.RuleFixer) []linter.Fix {
					name, function, _ := strings.Cut(replacement, ".")
					switch callee.Property.Type() {
					case "Literal":
						function = "'" + function + "'"
					case "TemplateLiteral":
						// Upstream writes the name without quotes, which
						// turns the string key into a variable reference
						// (see testdata/differences.json).
						function = "`" + function + "`"
					}
					return linter.Fixes(fixer.ReplaceText(callee.Object, name), fixer.ReplaceText(callee.Property, function))
				},
			})
		},
	}
}
