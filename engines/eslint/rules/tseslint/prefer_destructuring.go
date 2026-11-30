package tseslint

import (
	"math"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/js"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-destructuring", preferDestructuring) }

// preferDestructuring ports prefer-destructuring: ESLint's
// prefer-destructuring, which leaves out declarations with a type
// annotation unless enforceForDeclarationWithTypeAnnotation is set, and
// reports the access of an integer index of a value that is not iterable
// as object destructuring only with enforceForRenamedProperties. The core
// rule gives no fix where the left side is not an identifier without a
// type annotation.
func preferDestructuring(ctx *linter.RuleContext) linter.Listeners {
	enabledTypes := ctx.ObjectOption(0)
	options := ctx.ObjectOption(1)
	enforceForDeclarationWithTypeAnnotation, _ := options["enforceForDeclarationWithTypeAnnotation"].(bool)
	enforceForRenamedProperties, _ := options["enforceForRenamedProperties"].(bool)
	services := tu.GetParserServices(ctx)

	// The core rule reads the options of the configuration
	// (context.options); this rule's defaultOptions are not merged into
	// them.
	baseContext := *ctx
	baseContext.Options = ctx.ConfiguredOptions
	baseRules := js.Rules["prefer-destructuring"](&baseContext)
	var baseRulesWithoutFix linter.Listeners
	getBaseRulesWithoutFix := func() linter.Listeners {
		if baseRulesWithoutFix == nil {
			baseRulesWithoutFix = js.Rules["prefer-destructuring"](baseContext.WithReport(func(d linter.ReportDescriptor) {
				d.Fix = nil
				ctx.Report(d)
			}))
		}
		return baseRulesWithoutFix
	}

	getNormalizedEnabledType := func(nodeType, destructuringType string) bool {
		_, hasObject := enabledTypes["object"]
		_, hasArray := enabledTypes["array"]
		if hasObject || hasArray {
			v, _ := enabledTypes[destructuringType].(bool)
			return v
		}
		m, _ := enabledTypes[nodeType].(map[string]any)
		v, _ := m[destructuringType].(bool)
		return v
	}

	performCheck := func(leftNode, rightNode, reportNode ast.Node) {
		typeAnnotation := patternTypeAnnotation(leftNode)
		rules := baseRules
		if _, isIdentifier := leftNode.(*ast.Identifier); !isIdentifier || typeAnnotation != nil {
			rules = getBaseRulesWithoutFix()
		}
		if typeAnnotation != nil && !enforceForDeclarationWithTypeAnnotation {
			return
		}
		if member, ok := rightNode.(*ast.MemberExpression); ok && isArrayLiteralIntegerIndexAccess(member) && member.Object.Type() != "Super" {
			if !isTypeAnyOrIterableType(services.Checker(), services.GetTypeAtLocation(member.Object)) {
				if !enforceForRenamedProperties || !getNormalizedEnabledType(reportNode.Type(), "object") {
					return
				}
				ctx.Report(linter.ReportDescriptor{Node: reportNode, MessageID: "preferDestructuring", Data: map[string]any{"type": "object"}})
				return
			}
		}
		rules[reportNode.Type()].(func(ast.Node))(reportNode)
	}

	return linter.Listeners{
		"AssignmentExpression": func(n ast.Node) {
			node := n.(*ast.AssignmentExpression)
			if node.Operator == "=" {
				performCheck(node.Left, node.Right, node)
			}
		},
		"VariableDeclarator": func(n ast.Node) {
			node := n.(*ast.VariableDeclarator)
			performCheck(node.ID, node.Init, node)
		},
	}
}

func isTypeAnyOrIterableType(checker *tsapi.Checker, t *tsapi.Type) bool {
	if tu.IsTypeAnyType(t) {
		return true
	}
	if t.Flags()&tsapi.TypeFlagsUnion == 0 {
		return tu.GetWellKnownSymbolPropertyOfType(t, "iterator", checker) != nil
	}
	for _, part := range t.Types() {
		if !isTypeAnyOrIterableType(checker, part) {
			return false
		}
	}
	return true
}

func isArrayLiteralIntegerIndexAccess(node *ast.MemberExpression) bool {
	lit, ok := node.Property.(*ast.Literal)
	if !ok {
		return false
	}
	v, ok := lit.Value.(float64)
	return ok && !math.IsInf(v, 0) && v == math.Trunc(v)
}
