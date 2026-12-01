package importplugin

import (
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/ajv"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// resolved is the result of eslint-module-utils' resolve: a path, null
// (a core module) or undefined (not found, or a resolver error, which
// resolve reports).
type resolved struct {
	path  string
	state lookup
}

// resolveValue ports resolve of eslint-module-utils/resolve.js with its
// three results.
func resolveValue(source string, ctx *linter.RuleContext) resolved {
	p, found, err := resolveModule(source, physicalFilename(ctx), settingsOf(ctx))
	if err != nil {
		reportResolveError(ctx, err)
		return resolved{state: lookupUndefined}
	}
	if !found {
		return resolved{state: lookupUndefined}
	}
	if p == "" {
		return resolved{state: lookupNull}
	}
	return resolved{path: p, state: lookupFound}
}

// fileExtensions ports getFileExtensions of eslint-module-utils/ignore.js:
// the import/extensions setting (default .js, .mjs and .cjs) and the
// extensions of import/parsers, without duplicates.
func fileExtensions(settings map[string]any) []string {
	var exts []string
	add := func(e string) {
		if !containsString(exts, e) {
			exts = append(exts, e)
		}
	}
	if configured, ok := settings["import/extensions"]; ok && jsTruthy(configured) {
		switch v := configured.(type) {
		case []any:
			for _, e := range v {
				add(jsString(e))
			}
		case string:
			for _, r := range v {
				add(string(r))
			}
		}
	} else {
		for _, e := range []string{".js", ".mjs", ".cjs"} {
			add(e)
		}
	}
	if parsers, ok := settings["import/parsers"]; ok {
		if m, ok := parsers.(map[string]any); ok {
			for _, name := range orderedKeys(m) {
				list, ok := m[name].([]any)
				if !ok {
					panic(linter.TypeError(`"settings" for ` + name + ` must be an array`))
				}
				for _, e := range list {
					add(jsString(e))
				}
			}
		}
	}
	return exts
}

// posixNormalize ports path.posix.normalize.
func posixNormalize(p string) string {
	if p == "" {
		return "."
	}
	trailing := strings.HasSuffix(p, "/")
	cleaned := path.Clean(p)
	if cleaned == "/" {
		return cleaned
	}
	if cleaned == "." && !strings.HasPrefix(p, "/") {
		if trailing {
			return "./"
		}
		return "."
	}
	if trailing {
		cleaned += "/"
	}
	return cleaned
}

// posixDirname ports path.posix.dirname.
func posixDirname(p string) string {
	if p == "" {
		return "."
	}
	hasRoot := p[0] == '/'
	end := -1
	matchedSlash := true
	for i := len(p) - 1; i >= 1; i-- {
		if p[i] == '/' {
			if !matchedSlash {
				end = i
				break
			}
		} else {
			matchedSlash = false
		}
	}
	if end == -1 {
		if hasRoot {
			return "/"
		}
		return "."
	}
	if hasRoot && end == 1 {
		return "//"
	}
	return p[:end]
}

var relativePrefixPattern = regexp.MustCompile(`^((\.\.)|(\.))($|/)`)

// uselessToRelativePath ports toRelativePath: the path without a trailing
// slash, with "./" before it unless it starts with "." or "..".
func uselessToRelativePath(p string) string {
	stripped := strings.TrimSuffix(p, "/")
	if relativePrefixPattern.MatchString(stripped) {
		return stripped
	}
	return "./" + stripped
}

func countRelativeParents(segments []string) int {
	n := 0
	for _, s := range segments {
		if s == ".." {
			n++
		}
	}
	return n
}

// importNoUselessPathSegments ports rules/no-useless-path-segments.js.
func importNoUselessPathSegments(ctx *linter.RuleContext) linter.Listeners {
	currentDir := filepath.Dir(physicalFilename(ctx))
	option, _ := ctx.Option(0).(map[string]any)
	noUselessIndex := option != nil && jsTruthy(option["noUselessIndex"])
	checkSourceValue := func(source ast.Node, importPath string, importer ast.Node) {
		report := func(proposedPath string) {
			ctx.Report(linter.ReportDescriptor{
				Node:    source,
				Message: `Useless path segments for "` + importPath + `", should be "` + proposedPath + `"`,
				Fix: func(fixer *linter.RuleFixer) []linter.Fix {
					if proposedPath == "" {
						return nil
					}
					text, _ := ajv.Stringify(proposedPath)
					return linter.Fixes(fixer.ReplaceText(source, text))
				},
			})
		}
		if !strings.HasPrefix(importPath, ".") {
			return
		}
		resolvedPath := resolveValue(importPath, ctx)
		normedPath := uselessToRelativePath(posixNormalize(importPath))
		resolvedNormedPath := resolveValue(normedPath, ctx)
		if normedPath != importPath && resolvedPath == resolvedNormedPath {
			report(normedPath)
			return
		}
		exts := fileExtensions(settingsOf(ctx))
		var escaped []string
		for _, e := range exts {
			escaped = append(escaped, `\`+e)
		}
		unnecessaryIndex, err := jsregex.New(`.*\/index(`+strings.Join(escaped, "|")+`)?$`, "")
		if err != nil {
			panic(linter.SyntaxError(err.Error()))
		}
		if noUselessIndex {
			if matched, _ := unnecessaryIndex.Test(jsregex.TextFromString(importPath)); matched {
				parentDirectory := posixDirname(importPath)
				if parentDirectory != "." && parentDirectory != ".." {
					for _, ext := range exts {
						if r := resolveValue(parentDirectory+ext, ctx); r.state == lookupFound {
							report(parentDirectory + "/")
							return
						}
					}
				}
				report(parentDirectory)
				return
			}
		}
		if strings.HasPrefix(importPath, "./") {
			return
		}
		if resolvedPath.state == lookupUndefined {
			return
		}
		// path.relative with a null path (a core module named by a
		// relative path in import/core-modules) throws; such a path has
		// no parents to compare.
		if resolvedPath.state == lookupNull {
			panic(linter.TypeError(`The "to" argument must be of type string. Received null`))
		}
		expected := relativePath(currentDir, resolvedPath.path)
		expectedSplit := strings.Split(expected, string(filepath.Separator))
		importPathSplit := strings.Split(strings.TrimPrefix(importPath, "./"), "/")
		countImport := countRelativeParents(importPathSplit)
		countExpected := countRelativeParents(expectedSplit)
		diff := countImport - countExpected
		if diff <= 0 {
			return
		}
		var segments []string
		segments = append(segments, importPathSplit[:min(countExpected, len(importPathSplit))]...)
		if countImport+diff < len(importPathSplit) {
			segments = append(segments, importPathSplit[countImport+diff:]...)
		}
		report(uselessToRelativePath(strings.Join(segments, "/")))
	}
	options := map[string]any{}
	for k, v := range option {
		options[k] = v
	}
	return moduleVisitor(checkSourceValue, options)
}
