package tseslint

import (
	"math/big"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/js"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-magic-numbers", noMagicNumbers) }

// noMagicNumbers ports no-magic-numbers, which decides enum members,
// numeric literal types, type indexes and readonly class properties by
// its own options and leaves other numbers to ESLint's rule.
func noMagicNumbers(ctx *linter.RuleContext) linter.Listeners {
	base := js.Rules["no-magic-numbers"](ctx)
	baseLiteral := base["Literal"].(func(ast.Node))
	options := ctx.ObjectOption(0)
	ignored := map[string]bool{}
	if list, ok := options["ignore"].([]any); ok {
		for _, v := range list {
			ignored[magicNumberIgnoreKey(v)] = true
		}
	}
	return linter.Listeners{
		"Literal": func(n ast.Node) {
			node := n.(*ast.Literal)
			typ := literalTypeOf(node)
			if typ != "number" && typ != "bigint" {
				return
			}
			var isAllowed *bool
			set := func(v bool) { isAllowed = &v }
			switch {
			case ignored[magicNumberLiteralKey(node)]:
				set(true)
			case magicNumberIsParentTSEnumDeclaration(node):
				set(options["ignoreEnums"] == true)
			case magicNumberIsTSNumericLiteralType(node):
				set(options["ignoreNumericLiteralTypes"] == true)
			case magicNumberIsAncestorTSIndexedAccessType(node):
				set(options["ignoreTypeIndexes"] == true)
			case magicNumberIsParentTSReadonlyPropertyDefinition(node):
				set(options["ignoreReadonlyClassProperties"] == true)
			}
			if isAllowed == nil {
				baseLiteral(node)
				return
			}
			if *isAllowed {
				return
			}
			var fullNumberNode ast.Node = node
			raw := node.Raw
			if u, ok := node.GetParent().(*ast.UnaryExpression); ok && u.Operator == "-" {
				fullNumberNode = u
				raw = u.Operator + node.Raw
			}
			ctx.Report(linter.ReportDescriptor{Node: fullNumberNode, MessageID: "noMagic", Data: map[string]any{"raw": raw}})
		},
	}
}

// magicNumberIgnoreKey is the key of an ignore option value in the set of
// ignored values: numbers, and bigints written as strings ("1n").
func magicNumberIgnoreKey(v any) string {
	if s, ok := v.(string); ok {
		b, ok := new(big.Int).SetString(strings.TrimSpace(s[:max(len(s)-1, 0)]), 0)
		if !ok {
			panic(linter.SyntaxError("Cannot convert " + s[:max(len(s)-1, 0)] + " to a BigInt"))
		}
		return "bigint:" + b.String()
	}
	return "number:" + jsvalue.NumberToString(jsvalue.ToNumber(v))
}

// magicNumberLiteralKey is normalizeLiteralValue as a key of the set of
// ignored values.
func magicNumberLiteralKey(node *ast.Literal) string {
	negative := false
	if u, ok := node.GetParent().(*ast.UnaryExpression); ok && u.Operator == "-" {
		negative = true
	}
	if b, ok := node.Value.(*big.Int); ok && b != nil {
		if negative {
			b = new(big.Int).Neg(b)
		}
		return "bigint:" + b.String()
	}
	f := jsvalue.ToNumber(node.Value)
	if negative {
		f = -f
	}
	return "number:" + jsvalue.NumberToString(f)
}

func magicNumberLiteralParent(node ast.Node) ast.Node {
	if u, ok := node.GetParent().(*ast.UnaryExpression); ok && (u.Operator == "-" || u.Operator == "+") {
		return u.GetParent()
	}
	return node.GetParent()
}

func magicNumberIsParentTSEnumDeclaration(node ast.Node) bool {
	parent := magicNumberLiteralParent(node)
	return parent != nil && parent.Type() == "TSEnumMember"
}

func grandparentType(node ast.Node) string {
	if p := node.GetParent(); p != nil {
		if gp := p.GetParent(); gp != nil {
			return gp.Type()
		}
	}
	return ""
}

func magicNumberIsTSNumericLiteralType(node ast.Node) bool {
	if u, ok := node.GetParent().(*ast.UnaryExpression); ok && u.Operator == "-" {
		node = u
	}
	if p := node.GetParent(); p == nil || p.Type() != "TSLiteralType" {
		return false
	}
	if grandparentType(node) == "TSTypeAliasDeclaration" {
		return true
	}
	if grandparentType(node) == "TSUnionType" {
		return grandparentType(node.GetParent()) == "TSTypeAliasDeclaration"
	}
	return false
}

func magicNumberIsParentTSReadonlyPropertyDefinition(node ast.Node) bool {
	p, ok := magicNumberLiteralParent(node).(*ast.PropertyDefinition)
	return ok && p.Readonly
}

func magicNumberIsAncestorTSIndexedAccessType(node ast.Node) bool {
	ancestor := magicNumberLiteralParent(node)
	for ancestor != nil && ancestor.GetParent() != nil && (ancestor.GetParent().Type() == "TSUnionType" || ancestor.GetParent().Type() == "TSIntersectionType") {
		ancestor = ancestor.GetParent()
	}
	return ancestor != nil && ancestor.GetParent() != nil && ancestor.GetParent().Type() == "TSIndexedAccessType"
}
