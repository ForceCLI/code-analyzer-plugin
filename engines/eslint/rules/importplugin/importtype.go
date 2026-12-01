package importplugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// This file ports src/core of eslint-plugin-import 2.32.0 (importType.js,
// packagePath.js, sourceType.js and staticRequire.js) and the pkgUp and
// readPkgUp modules of eslint-module-utils 2.14.0.

var scopedPattern = regexp.MustCompile(`^@[^/]+/?[^/]+`)

// isScoped ports isScoped: whether the name starts with a package scope.
func isScoped(name string) bool {
	return name != "" && scopedPattern.MatchString(name)
}

var scopedMainPattern = regexp.MustCompile(`^@[^/]+/?[^/]+$`)

// isScopedMain ports isScopedMain: a scoped package without a path.
func isScopedMain(name string) bool {
	return name != "" && scopedMainPattern.MatchString(name)
}

// baseModule ports baseModule: the package name of a module name.
func baseModule(name string) string {
	parts := strings.Split(name, "/")
	if isScoped(name) {
		if len(parts) < 2 {
			return parts[0] + "/undefined"
		}
		return parts[0] + "/" + parts[1]
	}
	return parts[0]
}

// isAbsoluteName ports isAbsolute (Node's POSIX path.isAbsolute).
func isAbsoluteName(name string) bool {
	return strings.HasPrefix(name, "/")
}

// isBuiltIn ports isBuiltIn. path is the resolved path, which is set only
// when a resolver resolves the name to a file.
func isBuiltIn(name string, settings map[string]any, path string) bool {
	if path != "" || name == "" {
		return false
	}
	base := baseModule(name)
	return isCoreModule(base) || containsJS(settings["import/core-modules"], base)
}

// containsJS ports value.indexOf(item) > -1 for the value of a setting:
// an array's element or a string's substring.
func containsJS(value any, item string) bool {
	switch v := value.(type) {
	case []any:
		for _, e := range v {
			if s, ok := e.(string); ok && s == item {
				return true
			}
		}
	case string:
		return strings.Contains(v, item)
	}
	return false
}

var modulePattern = regexp.MustCompile(`^\w`)

func isModule(name string) bool {
	return name != "" && modulePattern.MatchString(name)
}

// isModuleMain ports /^[\w]((?!\/).)*$/: a name that starts with a word
// character and has no slash or line terminator.
func isModuleMain(name string) bool {
	if !isModule(name) {
		return false
	}
	return !strings.ContainsAny(name, "/\n\r  ")
}

var relativeToParentPattern = regexp.MustCompile(`^\.\.$|^\.\.[\\/]`)

func isRelativeToParent(name string) bool {
	return relativeToParentPattern.MatchString(name)
}

func isIndex(name string) bool {
	switch name {
	case ".", "./", "./index", "./index.js":
		return true
	}
	return false
}

var relativeToSiblingPattern = regexp.MustCompile(`^\.[\\/]`)

func isRelativeToSibling(name string) bool {
	return relativeToSiblingPattern.MatchString(name)
}

// isInternalRegexMatch ports isInternalRegexMatch: new RegExp of the
// import/internal-regex setting tested on the name.
func isInternalRegexMatch(name string, settings map[string]any) bool {
	setting, ok := settings["import/internal-regex"]
	if !ok || !jsTruthy(setting) {
		return false
	}
	re, err := jsregex.New(jsString(setting), "")
	if err != nil {
		panic(linter.SyntaxError(err.Error()))
	}
	matched, err := re.Test(jsregex.TextFromString(name))
	return err == nil && matched
}

func isExternalPath(path string, ctx *linter.RuleContext) bool {
	if path == "" {
		return false
	}
	packagePath := contextPackagePath(ctx)
	if strings.HasPrefix(relativePath(packagePath, path), "..") {
		return true
	}
	folders := []string{"node_modules"}
	if configured, ok := ctx.Settings["import/external-module-folders"]; ok && jsTruthy(configured) {
		folders = nil
		if list, ok := configured.([]any); ok {
			for _, f := range list {
				folders = append(folders, jsString(f))
			}
		}
	}
	for _, folder := range folders {
		folderPath := jsResolve(packagePath, folder)
		if !strings.HasPrefix(relativePath(folderPath, path), "..") {
			return true
		}
	}
	return false
}

func isInternalPath(path string, ctx *linter.RuleContext) bool {
	if path == "" {
		return false
	}
	return !strings.HasPrefix(relativePath(contextPackagePath(ctx), path), "../")
}

// typeTest ports typeTest: the import type of a module name with its
// resolved path, which is "" when the name does not resolve to a file.
func typeTest(name string, ctx *linter.RuleContext, path string) string {
	settings := settingsOf(ctx)
	switch {
	case isInternalRegexMatch(name, settings):
		return "internal"
	case isAbsoluteName(name):
		return "absolute"
	case isBuiltIn(name, settings, path):
		return "builtin"
	case isRelativeToParent(name):
		return "parent"
	case isIndex(name):
		return "index"
	case isRelativeToSibling(name):
		return "sibling"
	case isExternalPath(path, ctx):
		return "external"
	case isInternalPath(path, ctx):
		return "internal"
	case isModule(name) || isScoped(name):
		return "external"
	}
	return "unknown"
}

// isExternalModule ports isExternalModule.
func isExternalModule(name, path string, ctx *linter.RuleContext) bool {
	return (isModule(name) || isScoped(name)) && typeTest(name, ctx, path) == "external"
}

// isExternalModuleMain ports isExternalModuleMain.
func isExternalModuleMain(name, path string, ctx *linter.RuleContext) bool {
	return isModuleMain(name) && typeTest(name, ctx, path) == "external"
}

// importType ports the default export of importType.js: the type of the
// module that name names from the rule's file ("absolute", "builtin",
// "parent", "index", "sibling", "external", "internal" or "unknown").
func importType(name string, ctx *linter.RuleContext) string {
	path, _ := resolveForContext(name, ctx)
	return typeTest(name, ctx, path)
}

// pkgUp ports eslint-module-utils/pkgUp: the path of the package.json
// file in cwd or its closest ancestor, or "" when there is none. Like
// upstream it starts at cwd even when cwd is a file.
func pkgUp(cwd string) string {
	dir, err := filepath.Abs(cwd)
	if err != nil {
		return ""
	}
	for {
		candidate := filepath.Join(dir, "package.json")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// readPkgUp ports eslint-module-utils/readPkgUp: the parsed package.json
// that pkgUp finds and its path. pkg is nil when there is none or it is
// not valid JSON.
func readPkgUp(cwd string) (pkg map[string]any, path string) {
	fp := pkgUp(cwd)
	if fp == "" {
		return nil, ""
	}
	data, err := os.ReadFile(fp)
	if err != nil {
		return nil, ""
	}
	data = []byte(strings.TrimPrefix(string(data), "\uFEFF"))
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, ""
	}
	m, ok := v.(map[string]any)
	if !ok {
		// A package.json whose value is not an object: upstream returns it
		// as pkg; the rules read properties of it, which are undefined.
		return map[string]any{}, fp
	}
	return m, fp
}

// filePackagePath ports getFilePackagePath: the folder of the package.json
// closest to the file. Without one upstream calls dirname(null), which
// throws.
func filePackagePath(filePath string) string {
	fp := pkgUp(filePath)
	if fp == "" {
		panic(linter.TypeError(`The "path" argument must be of type string. Received null`))
	}
	return filepath.Dir(fp)
}

// contextPackagePath ports getContextPackagePath.
func contextPackagePath(ctx *linter.RuleContext) string {
	return filePackagePath(physicalFilename(ctx))
}

// filePackageName ports getFilePackageName: the name of the closest
// package.json that has one, or "" (null) when there is none.
func filePackageName(filePath string) string {
	pkg, path := readPkgUp(filePath)
	if pkg == nil {
		return ""
	}
	if name, ok := pkg["name"]; ok && jsTruthy(name) {
		return jsString(name)
	}
	return filePackageName(filepath.Dir(filepath.Dir(path)))
}

// sourceType ports src/core/sourceType.js: parserOptions.sourceType when
// the parser options have the key, else languageOptions.sourceType.
// Code analyzer's configuration for @babel/eslint-parser sets
// parserOptions.sourceType to undefined, a key that the port's parser
// options (decoded from JSON) do not keep: with that parser the result is
// undefined (""), so the rules that check for "module" do nothing, as
// upstream does in code analyzer. ESLint copies languageOptions.sourceType
// into the parser options of espree only, which the last branch covers.
func sourceType(ctx *linter.RuleContext) string {
	if v, ok := ctx.ParserOptions["sourceType"]; ok {
		s, _ := v.(string)
		return s
	}
	if ctx.LanguageOptions != nil && ctx.LanguageOptions.ParserName == "@babel/eslint-parser" {
		return ""
	}
	if ctx.LanguageOptions != nil {
		return ctx.LanguageOptions.SourceType
	}
	return ""
}

// isStaticRequire ports src/core/staticRequire.js: a call of require with
// one string literal.
func isStaticRequire(n ast.Node) bool {
	call, ok := n.(*ast.CallExpression)
	if !ok {
		return false
	}
	callee, ok := call.Callee.(*ast.Identifier)
	if !ok || callee.Name != "require" || len(call.Arguments) != 1 {
		return false
	}
	_, isString := literalValue(call.Arguments[0])
	return isString
}
