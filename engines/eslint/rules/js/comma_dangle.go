package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// commaDangleOptions are the normalized options of comma-dangle.
type commaDangleOptions struct {
	arrays, objects, imports, exports, functions string
}

// commaDangleNormalizeOptions normalizes the first option as
// normalizeOptions does.
func commaDangleNormalizeOptions(option any, ecmaVersion int) commaDangleOptions {
	switch v := option.(type) {
	case string:
		functions := v
		if ecmaVersion < 2017 {
			functions = "ignore"
		}
		return commaDangleOptions{arrays: v, objects: v, imports: v, exports: v, functions: functions}
	case map[string]any:
		get := func(key string) string {
			if s, ok := v[key].(string); ok && s != "" {
				return s
			}
			return "never"
		}
		return commaDangleOptions{arrays: get("arrays"), objects: get("objects"), imports: get("imports"), exports: get("exports"), functions: get("functions")}
	}
	return commaDangleOptions{arrays: "never", objects: "never", imports: "never", exports: "never", functions: "never"}
}

// commaDangle ports comma-dangle.
func commaDangle(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	ecmaVersion := 0
	if ctx.LanguageOptions != nil {
		ecmaVersion = ctx.LanguageOptions.EcmaVersion
	}
	options := commaDangleNormalizeOptions(ctx.Option(0), ecmaVersion)

	getLastItem := func(node ast.Node) ast.Node {
		var items []ast.Node
		switch n := node.(type) {
		case *ast.ObjectExpression:
			items = n.Properties
		case *ast.ObjectPattern:
			items = n.Properties
		case *ast.ArrayExpression:
			items = n.Elements
		case *ast.ArrayPattern:
			items = n.Elements
		case *ast.ImportDeclaration:
			items = n.Specifiers
		case *ast.ExportNamedDeclaration:
			items = n.Specifiers
		case *ast.FunctionDeclaration, *ast.FunctionExpression, *ast.ArrowFunctionExpression:
			items = astutils.FunctionParams(node)
		case *ast.CallExpression:
			items = n.Arguments
		case *ast.NewExpression:
			items = n.Arguments
		}
		if len(items) == 0 {
			return nil
		}
		return items[len(items)-1]
	}

	// getTrailingToken returns the trailing comma of a node, or the token
	// after which a trailing comma goes.
	getTrailingToken := func(node, lastItem ast.Node) *linter.Token {
		switch node.(type) {
		case *ast.ObjectExpression, *ast.ArrayExpression, *ast.CallExpression, *ast.NewExpression:
			return sc.GetLastToken(node, linter.Skip(1))
		}
		nextToken := sc.GetTokenAfter(lastItem)
		if astutils.IsCommaToken(nextToken) {
			return nextToken
		}
		return sc.GetLastToken(lastItem)
	}

	// isMultiline reports whether the closing token and the last item of a
	// node are on different lines.
	isMultiline := func(node ast.Node) bool {
		lastItem := getLastItem(node)
		if lastItem == nil {
			return false
		}
		penultimateToken := getTrailingToken(node, lastItem)
		lastToken := sc.GetTokenAfter(penultimateToken)
		return lastToken.Loc.End.Line != penultimateToken.Loc.End.Line
	}

	skipImport := func(node, lastItem ast.Node) bool {
		_, isImport := node.(*ast.ImportDeclaration)
		return isImport && lastItem.Type() != "ImportSpecifier"
	}

	forbidTrailingComma := func(node ast.Node) {
		lastItem := getLastItem(node)
		if lastItem == nil || skipImport(node, lastItem) {
			return
		}
		trailingToken := getTrailingToken(node, lastItem)
		if !astutils.IsCommaToken(trailingToken) {
			return
		}
		ctx.Report(linter.ReportDescriptor{
			Node:      lastItem,
			Loc:       linter.LocOf(trailingToken.Loc),
			MessageID: "unexpected",
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				// The fix covers the tokens around the comma so that no
				// other fix of the same pass adds an element after it
				// (https://github.com/eslint/eslint/issues/15660).
				return linter.Fixes(
					f.Remove(trailingToken),
					f.InsertTextBefore(sc.GetTokenBefore(trailingToken), ""),
					f.InsertTextAfter(sc.GetTokenAfter(trailingToken), ""),
				)
			},
		})
	}

	forceTrailingComma := func(node ast.Node) {
		lastItem := getLastItem(node)
		if lastItem == nil || skipImport(node, lastItem) {
			return
		}
		if t := lastItem.Type(); t == "RestElement" || t == "RestProperty" || t == "ExperimentalRestProperty" {
			forbidTrailingComma(node)
			return
		}
		trailingToken := getTrailingToken(node, lastItem)
		if trailingToken.Value == "," {
			return
		}
		loc := &linter.ReportLoc{Start: trailingToken.Loc.End}
		if next, ok := astutils.GetNextLocation(sc, trailingToken.Loc.End); ok {
			loc.End = &next
		}
		ctx.Report(linter.ReportDescriptor{
			Node:      lastItem,
			Loc:       loc,
			MessageID: "missing",
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(
					f.InsertTextAfter(trailingToken, ","),
					f.InsertTextBefore(trailingToken, ""),
					f.InsertTextAfter(sc.GetTokenAfter(trailingToken), ""),
				)
			},
		})
	}

	predicate := func(value string) func(ast.Node) {
		switch value {
		case "always":
			return forceTrailingComma
		case "always-multiline":
			return func(node ast.Node) {
				if isMultiline(node) {
					forceTrailingComma(node)
				} else {
					forbidTrailingComma(node)
				}
			}
		case "only-multiline":
			return func(node ast.Node) {
				if !isMultiline(node) {
					forbidTrailingComma(node)
				}
			}
		case "never":
			return forbidTrailingComma
		}
		return func(ast.Node) {}
	}

	return linter.Listeners{
		"ObjectExpression":        predicate(options.objects),
		"ObjectPattern":           predicate(options.objects),
		"ArrayExpression":         predicate(options.arrays),
		"ArrayPattern":            predicate(options.arrays),
		"ImportDeclaration":       predicate(options.imports),
		"ExportNamedDeclaration":  predicate(options.exports),
		"FunctionDeclaration":     predicate(options.functions),
		"FunctionExpression":      predicate(options.functions),
		"ArrowFunctionExpression": predicate(options.functions),
		"CallExpression":          predicate(options.functions),
		"NewExpression":           predicate(options.functions),
	}
}
