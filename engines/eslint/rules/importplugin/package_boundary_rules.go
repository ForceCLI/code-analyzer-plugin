package importplugin

import (
	"path/filepath"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/ajv"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// relativePackagesFindNamed ports findNamedPackage of
// rules/no-relative-packages.js: the closest package.json with a name,
// looking past package.json files without one.
func relativePackagesFindNamed(filePath string) (map[string]any, string) {
	pkg, path := readPkgUp(filePath)
	if pkg != nil && !jsTruthy(pkg["name"]) {
		return relativePackagesFindNamed(filepath.Join(path, "../.."))
	}
	return pkg, path
}

// importNoRelativePackages ports rules/no-relative-packages.js.
func importNoRelativePackages(ctx *linter.RuleContext) linter.Listeners {
	return moduleVisitor(func(source ast.Node, importPath string, importer ast.Node) {
		switch importType(importPath, ctx) {
		case "parent", "index", "sibling":
		default:
			return
		}
		resolvedImport := resolveValue(importPath, ctx)
		resolvedContext := physicalFilename(ctx)
		if resolvedImport.state != lookupFound || resolvedContext == "" {
			return
		}
		importPkg, importPkgPath := relativePackagesFindNamed(resolvedImport.path)
		contextPkg, _ := relativePackagesFindNamed(resolvedContext)
		if importPkg == nil || contextPkg == nil || jsString(importPkg["name"]) == jsString(contextPkg["name"]) {
			return
		}
		importBaseName := filepath.Base(importPath)
		importRoot := filepath.Dir(importPkgPath)
		properPath := relativePath(importRoot, resolvedImport.path)
		last := importBaseName
		if importBaseName == filepath.Base(importRoot) {
			last = ""
		}
		properImport := filepath.Join(jsString(importPkg["name"]), jsDirname(properPath), last)
		ctx.Report(linter.ReportDescriptor{
			Node:    source,
			Message: "Relative import from another package is not allowed. Use `" + properImport + "` instead of `" + importPath + "`",
			Fix: func(fixer *linter.RuleFixer) []linter.Fix {
				text, _ := ajv.Stringify(strings.ReplaceAll(properImport, `\`, "/"))
				return linter.Fixes(fixer.ReplaceText(source, text))
			},
		})
	}, ctx.ObjectOption(0))
}

// jsDirname ports path.dirname for the paths of the running system,
// which on POSIX systems is path.posix.dirname.
func jsDirname(p string) string {
	return posixDirname(p)
}

// importNoRelativeParentImports ports rules/no-relative-parent-imports.js.
func importNoRelativeParentImports(ctx *linter.RuleContext) linter.Listeners {
	myPath := physicalFilename(ctx)
	if myPath == "<text>" {
		return linter.Listeners{}
	}
	return moduleVisitor(func(source ast.Node, depPath string, importer ast.Node) {
		if importType(depPath, ctx) == "external" {
			return
		}
		absDepPath := resolveValue(depPath, ctx)
		if absDepPath.state != lookupFound {
			return
		}
		relDepPath := relativePath(filepath.Dir(myPath), absDepPath.path)
		if importType(relDepPath, ctx) == "parent" {
			ctx.Report(linter.ReportDescriptor{
				Node:    source,
				Message: "Relative imports from parent directories are not allowed. Please either pass what you're importing through at runtime (dependency injection), move `" + filepath.Base(myPath) + "` to same directory as `" + depPath + "` or consider making `" + depPath + "` a package.",
			})
		}
	}, ctx.ObjectOption(0))
}

// importNoInternalModules ports rules/no-internal-modules.js. Its allow
// and forbid patterns are compiled with minimatch.makeRe; an empty or
// comment pattern ("#..."), for which makeRe gives false and upstream
// throws a TypeError when it tests a path with it, matches nothing.
func importNoInternalModules(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	allow := stringOptions(options["allow"])
	forbid := stringOptions(options["forbid"])
	compile := func(patterns []string) []*jsregex.RegExp {
		var out []*jsregex.RegExp
		for _, p := range patterns {
			out = append(out, minimatchMakeRe(p))
		}
		return out
	}
	allowRegexps, forbidRegexps := compile(allow), compile(forbid)
	matchesAny := func(regexps []*jsregex.RegExp, p string) bool {
		for _, re := range regexps {
			if re == nil {
				continue
			}
			if matched, err := re.Test(jsregex.TextFromString(p)); err == nil && matched {
				return true
			}
		}
		return false
	}
	normalizeSep := func(p string) string {
		return strings.ReplaceAll(p, `\`, "/")
	}
	toSteps := func(p string) []string {
		var steps []string
		for _, step := range strings.Split(normalizeSep(p), "/") {
			switch {
			case step == "" || step == ".":
			case step == "..":
				if len(steps) > 0 {
					steps = steps[:len(steps)-1]
				}
			default:
				steps = append(steps, step)
			}
		}
		return steps
	}
	isAllowViolation := func(importPath string) bool {
		steps := toSteps(importPath)
		nonScope := 0
		for _, step := range steps {
			if !strings.HasPrefix(step, "@") {
				nonScope++
			}
		}
		if nonScope <= 1 {
			return false
		}
		justSteps := strings.Join(steps, "/")
		if matchesAny(allowRegexps, justSteps) || matchesAny(allowRegexps, "/"+justSteps) {
			return false
		}
		resolved := resolveValue(importPath, ctx)
		if resolved.state != lookupFound || matchesAny(allowRegexps, normalizeSep(resolved.path)) {
			return false
		}
		return true
	}
	isForbidViolation := func(importPath string) bool {
		justSteps := strings.Join(toSteps(importPath), "/")
		if matchesAny(forbidRegexps, justSteps) || matchesAny(forbidRegexps, "/"+justSteps) {
			return true
		}
		resolved := resolveValue(importPath, ctx)
		return resolved.state == lookupFound && matchesAny(forbidRegexps, normalizeSep(resolved.path))
	}
	isReachViolation := isAllowViolation
	if forbidOption, ok := options["forbid"]; ok && jsTruthy(forbidOption) {
		isReachViolation = isForbidViolation
	}
	return moduleVisitor(func(source ast.Node, importPath string, importer ast.Node) {
		switch importType(importPath, ctx) {
		case "parent", "index", "sibling", "external", "internal":
		default:
			return
		}
		if isReachViolation(importPath) {
			ctx.Report(linter.ReportDescriptor{Node: source, Message: `Reaching to "` + importPath + `" is not allowed.`})
		}
	}, map[string]any{"commonjs": true})
}
