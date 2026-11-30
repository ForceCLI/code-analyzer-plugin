package tseslint

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-regexp-exec", preferRegExpExec) }

// The kinds of the constituents of match's argument (ArgumentType).
const (
	argumentTypeOther  = 0
	argumentTypeString = 1
	argumentTypeRegExp = 2
)

// preferRegExpExec ports prefer-regexp-exec.
func preferRegExpExec(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	globalScope := sc.GetScope(sc.AST)
	services := tu.GetParserServices(ctx)

	isStringType := func(t *tsapi.Type) bool { return tu.GetTypeName(services.Checker(), t) == "string" }
	isRegExpType := func(t *tsapi.Type) bool { return tu.GetTypeName(services.Checker(), t) == "RegExp" }
	collectArgumentTypes := func(types []*tsapi.Type) int {
		result := argumentTypeOther
		for _, t := range types {
			if isRegExpType(t) {
				result |= argumentTypeRegExp
			} else if isStringType(t) {
				result |= argumentTypeString
			}
		}
		return result
	}
	// definitelyDoesNotContainGlobalFlag is whether the code shows that a
	// RegExp(...) or new RegExp(...) has no g flag.
	definitelyDoesNotContainGlobalFlag := func(node ast.Node) bool {
		var callee ast.Node
		var arguments []ast.Node
		switch n := node.(type) {
		case *ast.CallExpression:
			callee, arguments = n.Callee, n.Arguments
		case *ast.NewExpression:
			callee, arguments = n.Callee, n.Arguments
		default:
			return false
		}
		if !astutils.IsSpecificID(callee, "RegExp") {
			return false
		}
		if len(arguments) < 2 {
			return true
		}
		flags := astutils.GetStaticValue(arguments[1], globalScope)
		if flags == nil {
			return false
		}
		s, isString := flags.Value.(string)
		return !isString || !strings.Contains(s, "g")
	}

	return linter.Listeners{
		"CallExpression[arguments.length=1] > MemberExpression": func(n ast.Node) {
			memberNode := n.(*ast.MemberExpression)
			if !tsutil.IsStaticMemberAccessOfValue(memberNode, sc, "match") {
				return
			}
			objectNode := memberNode.Object
			callNode := memberNode.GetParent().(*ast.CallExpression)
			argumentNode := callNode.Arguments[0]
			argumentValue := astutils.GetStaticValue(argumentNode, globalScope)
			if !isStringType(services.GetTypeAtLocation(objectNode)) {
				return
			}
			// A regular expression with the g flag is left alone.
			if argumentValue == nil && !definitelyDoesNotContainGlobalFlag(argumentNode) {
				return
			}
			if argumentValue != nil {
				if re, ok := argumentValue.Value.(*astutils.JSRegExp); ok && strings.Contains(re.Flags, "g") {
					return
				}
			}
			report := func(innerNodes []ast.Node, wrap func(codes ...string) string) {
				ctx.Report(linter.ReportDescriptor{
					Node:      memberNode.Property,
					MessageID: "regExpExecOverStringMatch",
					Fix:       tsutil.GetWrappingFixer(sc, tsutil.WrappingFixer{Node: callNode, InnerNodes: innerNodes, Wrap: wrap}),
				})
			}
			if lit, ok := argumentNode.(*ast.Literal); ok {
				if value, ok := lit.Value.(string); ok {
					re, err := jsregex.New(value, "")
					if err != nil {
						return
					}
					report([]ast.Node{objectNode}, func(codes ...string) string { return re.String() + ".exec(" + codes[0] + ")" })
					return
				}
			}
			switch collectArgumentTypes(tu.UnionConstituents(services.GetTypeAtLocation(argumentNode))) {
			case argumentTypeRegExp:
				report([]ast.Node{objectNode, argumentNode}, func(codes ...string) string { return codes[1] + ".exec(" + codes[0] + ")" })
			case argumentTypeString:
				report([]ast.Node{objectNode, argumentNode}, func(codes ...string) string { return "RegExp(" + codes[1] + ").exec(" + codes[0] + ")" })
			}
		},
	}
}
