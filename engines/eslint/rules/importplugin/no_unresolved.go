package importplugin

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"unicode"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// importNoUnresolved ports rules/no-unresolved.js.
func importNoUnresolved(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	checkSourceValue := func(source ast.Node, value string, importer ast.Node) {
		if kind, _ := importer.Prop("importKind"); kind == "type" {
			return
		}
		if kind, _ := importer.Prop("exportKind"); kind == "type" {
			return
		}
		caseSensitive := !caseSensitiveFS() && options["caseSensitive"] != false
		caseSensitiveStrict := !caseSensitiveFS() && jsTruthy(options["caseSensitiveStrict"])
		path, found, err := resolveModule(value, physicalFilename(ctx), settingsOf(ctx))
		if err != nil {
			reportResolveError(ctx, err)
			found = false
		}
		if !found {
			ctx.Report(linter.ReportDescriptor{Node: source, Message: "Unable to resolve path to module '" + value + "'."})
		} else if caseSensitive || caseSensitiveStrict {
			if !fileExistsWithCaseSync(path, caseSensitiveStrict) {
				ctx.Report(linter.ReportDescriptor{Node: source, Message: "Casing of " + value + " does not match the underlying filesystem."})
			}
		}
	}
	return moduleVisitor(checkSourceValue, options)
}

// moduleVisitor ports eslint-module-utils/moduleVisitor.js: listeners
// that call visitor with each module path of the file that is a string
// literal. Import and export declarations, import() and, with the amd
// and commonjs options, require and define calls give module paths. The
// ignore option's patterns, which new RegExp compiles when the rule is
// created, leave out the paths they match.
func moduleVisitor(visitor func(source ast.Node, value string, importer ast.Node), options map[string]any) linter.Listeners {
	amd := jsTruthy(options["amd"])
	commonjs := jsTruthy(options["commonjs"])
	esmodule := true
	if v, ok := options["esmodule"]; ok {
		esmodule = jsTruthy(v)
	}
	var ignore []*jsregex.RegExp
	if patterns, ok := options["ignore"].([]any); ok {
		for _, p := range patterns {
			pattern, _ := p.(string)
			re, err := jsregex.New(pattern, "")
			if err != nil {
				panic(linter.SyntaxError(err.Error()))
			}
			ignore = append(ignore, re)
		}
	}
	checkSourceValue := func(source ast.Node, importer ast.Node) {
		if source == nil {
			return
		}
		value, ok := literalValue(source)
		if !ok {
			return
		}
		for _, re := range ignore {
			if matched, err := re.Test(jsregex.TextFromString(value)); err == nil && matched {
				return
			}
		}
		visitor(source, value, importer)
	}
	stringLiteral := func(n ast.Node) bool {
		_, ok := literalValue(n)
		return ok
	}
	checkSource := func(n ast.Node) {
		switch node := n.(type) {
		case *ast.ImportDeclaration:
			checkSourceValue(node.Source, node)
		case *ast.ExportNamedDeclaration:
			checkSourceValue(node.Source, node)
		case *ast.ExportAllDeclaration:
			checkSourceValue(node.Source, node)
		}
	}
	checkImportCall := func(n ast.Node) {
		var modulePath ast.Node
		switch node := n.(type) {
		case *ast.ImportExpression:
			modulePath = node.Source
		case *ast.CallExpression:
			if node.Callee == nil || node.Callee.Type() != "Import" || len(node.Arguments) != 1 {
				return
			}
			modulePath = node.Arguments[0]
		}
		if modulePath == nil || !stringLiteral(modulePath) {
			return
		}
		checkSourceValue(modulePath, n)
	}
	checkCommon := func(call *ast.CallExpression) {
		callee, ok := call.Callee.(*ast.Identifier)
		if !ok || callee.Name != "require" || len(call.Arguments) != 1 {
			return
		}
		if !stringLiteral(call.Arguments[0]) {
			return
		}
		checkSourceValue(call.Arguments[0], call)
	}
	checkAMD := func(call *ast.CallExpression) {
		callee, ok := call.Callee.(*ast.Identifier)
		if !ok || (callee.Name != "require" && callee.Name != "define") || len(call.Arguments) != 2 {
			return
		}
		modules, ok := call.Arguments[0].(*ast.ArrayExpression)
		if !ok {
			return
		}
		for _, element := range modules.Elements {
			if element == nil || !stringLiteral(element) {
				continue
			}
			if value, _ := literalValue(element); value == "require" || value == "exports" {
				continue
			}
			checkSourceValue(element, element)
		}
	}
	listeners := linter.Listeners{}
	if esmodule {
		listeners["ImportDeclaration"] = checkSource
		listeners["ExportNamedDeclaration"] = checkSource
		listeners["ExportAllDeclaration"] = checkSource
		listeners["CallExpression"] = checkImportCall
		listeners["ImportExpression"] = checkImportCall
	}
	if commonjs || amd {
		listeners["CallExpression"] = func(n ast.Node) {
			if esmodule {
				checkImportCall(n)
			}
			call := n.(*ast.CallExpression)
			if commonjs {
				checkCommon(call)
			}
			if amd {
				checkAMD(call)
			}
		}
	}
	return listeners
}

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

// caseSensitiveFS ports CASE_SENSITIVE_FS of eslint-module-utils/resolve.js,
// which tests whether a name that differs from the name of its own file
// in case only is missing. The port tests the running executable's path
// with its folder in upper case and its file name's case swapped. Tests
// replace it.
var caseSensitiveFS = sync.OnceValue(func() bool {
	exe, err := os.Executable()
	if err != nil {
		return true
	}
	variant := filepath.Join(strings.ToUpper(filepath.Dir(exe)), swapCase(filepath.Base(exe)))
	if variant == exe {
		return true
	}
	_, err = os.Stat(variant)
	return err != nil
})

func swapCase(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsUpper(r) {
			return unicode.ToLower(r)
		}
		return unicode.ToUpper(r)
	}, s)
}

// fileExistsWithCaseSync ports fileExistsWithCaseSync of
// eslint-module-utils/resolve.js: whether each name of the path, up to
// the root or (unless strict) the working directory, is in its folder's
// listing with the same case. "" is the path of a core module. Upstream
// keeps the results in its module cache for import/cache's lifetime;
// the port reads the folders each time.
func fileExistsWithCaseSync(path string, strict bool) bool {
	if caseSensitiveFS() {
		return true
	}
	if path == "" {
		return true
	}
	if cwd, err := os.Getwd(); err == nil && strings.ToLower(path) == strings.ToLower(cwd) && !strict {
		return true
	}
	dir, base := parsePath(path)
	if dir == "" || filepath.VolumeName(path)+string(filepath.Separator) == path {
		return true
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		panic(fsError(err, "scandir", dir))
	}
	if !slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.Name() == base }) {
		return false
	}
	return fileExistsWithCaseSync(dir, strict)
}

// parsePath returns the dir and base of path.parse.
func parsePath(p string) (string, string) {
	trimmed := strings.TrimRight(p, string(filepath.Separator))
	if trimmed == "" || trimmed == filepath.VolumeName(p) {
		return p, ""
	}
	i := strings.LastIndexByte(trimmed, filepath.Separator)
	if i < 0 {
		return "", trimmed
	}
	dir := trimmed[:i]
	if dir == "" || dir == filepath.VolumeName(p) {
		dir += string(filepath.Separator)
	}
	return dir, trimmed[i+1:]
}

// fsError is the message of Node's error for a failed fs call.
func fsError(err error, syscallName, path string) error {
	var description string
	switch {
	case errors.Is(err, os.ErrNotExist):
		description = "ENOENT: no such file or directory"
	case errors.Is(err, os.ErrPermission):
		description = "EACCES: permission denied"
	case errors.Is(err, syscall.ENOTDIR):
		description = "ENOTDIR: not a directory"
	default:
		return err
	}
	return errors.New(description + ", " + syscallName + " '" + path + "'")
}
