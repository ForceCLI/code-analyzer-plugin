package tseslint

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-restricted-types", noRestrictedTypes) }

// jsWhitespacePattern matches JavaScript's \s.
var jsWhitespacePattern = regexp.MustCompile(`[` + jsWhitespace + `]`)

func removeSpaces(s string) string { return jsWhitespacePattern.ReplaceAllString(s, "") }

var restrictedTypeKeywords = []struct{ name, nodeType string }{
	{"bigint", "TSBigIntKeyword"},
	{"boolean", "TSBooleanKeyword"},
	{"never", "TSNeverKeyword"},
	{"null", "TSNullKeyword"},
	{"number", "TSNumberKeyword"},
	{"object", "TSObjectKeyword"},
	{"string", "TSStringKeyword"},
	{"symbol", "TSSymbolKeyword"},
	{"undefined", "TSUndefinedKeyword"},
	{"unknown", "TSUnknownKeyword"},
	{"void", "TSVoidKeyword"},
}

// noRestrictedTypes ports no-restricted-types. The option object's keys
// arrive without their order, so of two keys that are equal without
// white space, either one may apply, where upstream applies the last.
func noRestrictedTypes(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	bannedTypes := map[string]any{}
	if types, ok := ctx.ObjectOption(0)["types"].(map[string]any); ok {
		for k, v := range types {
			bannedTypes[removeSpaces(k)] = v
		}
	}
	checkBannedTypes := func(typeNode ast.Node, name string) {
		if name == "" {
			name = removeSpaces(sc.GetText(typeNode))
		}
		bannedType, ok := bannedTypes[name]
		if !ok || bannedType == nil || bannedType == false {
			return
		}
		customMessage := ""
		var fixWith string
		var suggest []any
		switch b := bannedType.(type) {
		case string:
			if b != "" {
				customMessage = " " + b
			}
		case map[string]any:
			if m, ok := b["message"].(string); ok && m != "" {
				customMessage = " " + m
			}
			fixWith, _ = b["fixWith"].(string)
			suggest, _ = b["suggest"].([]any)
		}
		d := linter.ReportDescriptor{
			Node:      typeNode,
			MessageID: "bannedTypeMessage",
			Data:      map[string]any{"name": name, "customMessage": customMessage},
		}
		if fixWith != "" {
			d.Fix = func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.ReplaceText(typeNode, fixWith))
			}
		}
		for _, r := range suggest {
			replacement, _ := r.(string)
			d.Suggest = append(d.Suggest, linter.SuggestionDescriptor{
				MessageID: "bannedTypeReplacement",
				Data:      map[string]any{"name": name, "replacement": replacement},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.ReplaceText(typeNode, replacement))
				},
			})
		}
		ctx.Report(d)
	}
	listeners := linter.Listeners{}
	for _, k := range restrictedTypeKeywords {
		if _, ok := bannedTypes[k.name]; ok {
			name := k.name
			listeners[k.nodeType] = func(node ast.Node) { checkBannedTypes(node, name) }
		}
	}
	listeners["TSClassImplements"] = func(n ast.Node) {
		node := n.(*ast.TSClassImplements)
		checkBannedTypes(node.Expression, "")
		if node.TypeArguments != nil {
			checkBannedTypes(node, "")
		}
	}
	listeners["TSInterfaceHeritage"] = func(n ast.Node) {
		node := n.(*ast.TSInterfaceHeritage)
		checkBannedTypes(node.Expression, "")
		if node.TypeArguments != nil {
			checkBannedTypes(node, "")
		}
	}
	listeners["TSTupleType"] = func(n ast.Node) {
		if len(n.(*ast.TSTupleType).ElementTypes) == 0 {
			checkBannedTypes(n, "")
		}
	}
	listeners["TSTypeLiteral"] = func(n ast.Node) {
		if len(n.(*ast.TSTypeLiteral).Members) == 0 {
			checkBannedTypes(n, "")
		}
	}
	listeners["TSTypeReference"] = func(n ast.Node) {
		node := n.(*ast.TSTypeReference)
		checkBannedTypes(node.TypeName, "")
		if node.TypeArguments != nil {
			checkBannedTypes(node, "")
		}
	}
	return listeners
}
