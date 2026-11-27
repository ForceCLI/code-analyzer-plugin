package js

import (
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// magicNumberKey returns a key of a number or bigint value under which
// equal values (SameValueZero) are equal.
func magicNumberKey(v any) string {
	switch x := v.(type) {
	case float64:
		if x == 0 {
			x = 0
		}
		return "n" + strconv.FormatFloat(x, 'g', -1, 64)
	case *big.Int:
		return "b" + x.String()
	}
	return ""
}

// noMagicNumbers ports no-magic-numbers.
func noMagicNumbers(ctx *linter.RuleContext) linter.Listeners {
	config := ctx.ObjectOption(0)
	flag := func(name string) bool { return optionBool(config, name, false) }
	detectObjects, enforceConst := flag("detectObjects"), flag("enforceConst")
	ignoreArrayIndexes, ignoreDefaultValues, ignoreClassFieldInitialValues := flag("ignoreArrayIndexes"), flag("ignoreDefaultValues"), flag("ignoreClassFieldInitialValues")
	ignoreEnums, ignoreNumericLiteralTypes, ignoreReadonlyClassProperties, ignoreTypeIndexes := flag("ignoreEnums"), flag("ignoreNumericLiteralTypes"), flag("ignoreReadonlyClassProperties"), flag("ignoreTypeIndexes")
	ignore := map[string]bool{}
	if list, ok := config["ignore"].([]any); ok {
		for _, x := range list {
			switch v := x.(type) {
			case float64:
				ignore[magicNumberKey(v)] = true
			case string:
				if b, ok := new(big.Int).SetString(strings.TrimSuffix(v, "n"), 10); ok {
					ignore[magicNumberKey(b)] = true
				}
			}
		}
	}
	okTypes := map[string]bool{"ObjectExpression": true, "Property": true, "AssignmentExpression": true}
	if detectObjects {
		okTypes = map[string]bool{}
	}
	parentType := func(n ast.Node) string {
		if p := n.GetParent(); p != nil {
			return p.Type()
		}
		return ""
	}
	isTSNumericLiteralType := func(node ast.Node) bool {
		ancestor := node.GetParent()
		for parentType(ancestor) == "TSUnionType" {
			ancestor = ancestor.GetParent()
		}
		return parentType(ancestor) == "TSTypeAliasDeclaration"
	}
	isAncestorTSIndexedAccessType := func(node ast.Node) bool {
		ancestor := node.GetParent()
		for t := parentType(ancestor); t == "TSUnionType" || t == "TSIntersectionType"; t = parentType(ancestor) {
			ancestor = ancestor.GetParent()
		}
		return parentType(ancestor) == "TSIndexedAccessType"
	}
	isArrayIndex := func(node ast.Node, value any) bool {
		m, ok := node.GetParent().(*ast.MemberExpression)
		if !ok || m.Property != node {
			return false
		}
		switch v := value.(type) {
		case float64:
			return v == math.Trunc(v) && v >= 0 && v < math.Pow(2, 32)-1
		case *big.Int:
			return v.Sign() >= 0 && v.Cmp(big.NewInt(1<<32-1)) < 0
		}
		return false
	}
	return linter.Listeners{
		"Literal": func(n ast.Node) {
			node := n.(*ast.Literal)
			if !astutils.IsNumericLiteral(node) {
				return
			}
			var full ast.Node = node
			value, raw := node.Value, node.Raw
			if u, ok := node.GetParent().(*ast.UnaryExpression); ok && (u.Operator == "-" || u.Operator == "+") {
				full = u
				raw = u.Operator + node.Raw
				if u.Operator == "-" {
					switch v := value.(type) {
					case float64:
						value = -v
					case *big.Int:
						value = new(big.Int).Neg(v)
					}
				}
			}
			parent := full.GetParent()
			isDefaultValue := func() bool {
				ap, ok := parent.(*ast.AssignmentPattern)
				return ok && ap.Right == full
			}
			isClassFieldInitialValue := func() bool {
				pd, ok := parent.(*ast.PropertyDefinition)
				return ok && pd.Value == full
			}
			isReadonlyProperty := func() bool {
				pd, ok := parent.(*ast.PropertyDefinition)
				return ok && pd.Readonly
			}
			isParseIntRadix := func() bool {
				call, ok := parent.(*ast.CallExpression)
				return ok && len(call.Arguments) > 1 && call.Arguments[1] == full &&
					(astutils.IsSpecificID(call.Callee, "parseInt") || astutils.IsSpecificMemberAccess(call.Callee, "Number", "parseInt"))
			}
			if ignore[magicNumberKey(value)] ||
				(ignoreDefaultValues && isDefaultValue()) ||
				(ignoreClassFieldInitialValues && isClassFieldInitialValue()) ||
				(ignoreEnums && parent.Type() == "TSEnumMember") ||
				(ignoreNumericLiteralTypes && isTSNumericLiteralType(full)) ||
				(ignoreTypeIndexes && isAncestorTSIndexedAccessType(full)) ||
				(ignoreReadonlyClassProperties && isReadonlyProperty()) ||
				isParseIntRadix() ||
				strings.HasPrefix(parent.Type(), "JSX") ||
				(ignoreArrayIndexes && isArrayIndex(full, value)) {
				return
			}
			if d, ok := parent.(*ast.VariableDeclarator); ok {
				if enforceConst && d.GetParent().(*ast.VariableDeclaration).Kind != "const" {
					ctx.Report(linter.ReportDescriptor{Node: full, MessageID: "useConst"})
				}
				return
			}
			if a, ok := parent.(*ast.AssignmentExpression); !okTypes[parent.Type()] || (ok && a.Left.Type() == "Identifier") {
				ctx.Report(linter.ReportDescriptor{Node: full, MessageID: "noMagic", Data: map[string]any{"raw": raw}})
			}
		},
	}
}
