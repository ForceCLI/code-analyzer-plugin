package importplugin

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// isCoreModuleVersion ports is-core-module with a Node.js version: whether
// the name is a core module of that version.
func isCoreModuleVersion(name, version string) bool {
	ranges, ok := coreModuleRanges[name]
	if !ok {
		return false
	}
	if ranges == nil {
		return true
	}
	for _, r := range ranges {
		if coreModuleMatchesRange(version, r) {
			return true
		}
	}
	return false
}

var coreModuleRangeSeparator = regexp.MustCompile(` ?&& ?`)

// coreModuleMatchesRange ports matchesRange and specifierIncluded of
// is-core-module.
func coreModuleMatchesRange(current, r string) bool {
	for _, specifier := range coreModuleRangeSeparator.Split(r, -1) {
		nodeParts := strings.Split(current, ".")
		parts := strings.Split(specifier, " ")
		op, version := "=", parts[0]
		if len(parts) > 1 {
			op, version = parts[0], parts[1]
		}
		versionParts := strings.Split(version, ".")
		included, decided := false, false
	parts:
		for i := 0; i < 3; i++ {
			cur, ver := coreModuleVersionPart(nodeParts, i), coreModuleVersionPart(versionParts, i)
			if cur == ver {
				continue
			}
			decided = true
			switch op {
			case "<":
				included = cur < ver
			case ">=":
				included = cur >= ver
			}
			break parts
		}
		if !decided {
			included = op == ">="
		}
		if !included {
			return false
		}
	}
	return true
}

// coreModuleVersionPart ports parseInt(parts[i] || 0, 10), with NaN as -1:
// the versions this rule passes are checked to be numeric.
func coreModuleVersionPart(parts []string, i int) int {
	if i >= len(parts) || parts[i] == "" {
		return 0
	}
	digits := parts[i]
	end := 0
	for end < len(digits) && digits[end] >= '0' && digits[end] <= '9' {
		end++
	}
	n, err := strconv.Atoi(digits[:end])
	if err != nil {
		return -1
	}
	return n
}

var nodeVersionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

// importEnforceNodeProtocolUsage ports rules/enforce-node-protocol-usage.js.
func importEnforceNodeProtocolUsage(ctx *linter.RuleContext) linter.Listeners {
	isCore := func(name string, nodeVersion string) bool {
		if nodeVersion == "" {
			return isCoreModule(name)
		}
		return isCoreModuleVersion(name, nodeVersion)
	}
	checkAndReport := func(src ast.Node) {
		if src == nil || src.Type() == "TemplateLiteral" {
			return
		}
		moduleName, _ := literalValue(src)
		nodeVersion := ""
		if v, ok := ctx.Settings["import/node-version"]; ok {
			s, isString := v.(string)
			if !isString || !nodeVersionPattern.MatchString(s) {
				panic(linter.TypeError("`import/node-version` setting must be a string in the format \"10.23.45\" (a semver version, with no leading zero)"))
			}
			nodeVersion = s
		}
		// replaceStringLiteral: the range inside the quotes of the literal,
		// from relative start to relative end.
		replaceInside := func(fixer *linter.RuleFixer, text string, start, end int) []linter.Fix {
			first := src.GetRange()[0] + 1
			return linter.Fixes(fixer.ReplaceTextRange(ast.Range{first + start, first + end}, text))
		}
		switch ctx.Option(0) {
		case "never":
			if !strings.HasPrefix(moduleName, "node:") {
				return
			}
			actual := moduleName[5:]
			if !isCore(actual, nodeVersion) {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:    src,
				Message: "Prefer `{{moduleName}}` over `node:{{moduleName}}`.",
				Data:    map[string]any{"moduleName": actual},
				Fix: func(fixer *linter.RuleFixer) []linter.Fix {
					return replaceInside(fixer, "", 0, 5)
				},
			})
		case "always":
			if strings.HasPrefix(moduleName, "node:") || !isCore(moduleName, nodeVersion) || !isCore("node:"+moduleName, nodeVersion) {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:    src,
				Message: "Prefer `node:{{moduleName}}` over `{{moduleName}}`.",
				Data:    map[string]any{"moduleName": moduleName},
				Fix: func(fixer *linter.RuleFixer) []linter.Fix {
					return replaceInside(fixer, "node:", 0, 0)
				},
			})
		}
	}
	isStringLiteral := func(n ast.Node) bool {
		_, ok := literalValue(n)
		return ok
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			call := n.(*ast.CallExpression)
			if call.Optional {
				return
			}
			callee, ok := call.Callee.(*ast.Identifier)
			if !ok || callee.Name != "require" || len(call.Arguments) != 1 || !isStringLiteral(call.Arguments[0]) {
				return
			}
			checkAndReport(call.Arguments[0])
		},
		"ExportNamedDeclaration": func(n ast.Node) {
			checkAndReport(n.(*ast.ExportNamedDeclaration).Source)
		},
		"ImportDeclaration": func(n ast.Node) {
			checkAndReport(n.(*ast.ImportDeclaration).Source)
		},
		"ImportExpression": func(n ast.Node) {
			source := n.(*ast.ImportExpression).Source
			if !isStringLiteral(source) {
				return
			}
			checkAndReport(source)
		},
	}
}
