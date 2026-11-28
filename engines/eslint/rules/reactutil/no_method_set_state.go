package reactutil

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var methodNoopsAsOf = map[string]string{
	"componentDidMount":  ">= 16.3.0",
	"componentDidUpdate": ">= 16.3.0",
}

func shouldBeNoop(ctx *linter.RuleContext, methodName string) bool {
	rng, ok := methodNoopsAsOf[methodName]
	return ok && TestReactVersion(ctx, rng) && !TestReactVersion(ctx, "999.999.999")
}

var functionTypePattern = regexp.MustCompile(`Function(Expression|Declaration)$`)

// MakeNoMethodSetStateRule ports makeNoMethodSetStateRule: the create
// function of a rule that reports this.setState calls in the method
// methodName (and in UNSAFE_<methodName> when shouldCheckUnsafe returns
// true).
func MakeNoMethodSetStateRule(methodName string, shouldCheckUnsafe func(*linter.RuleContext) bool) func(*linter.RuleContext) linter.Listeners {
	return func(ctx *linter.RuleContext) linter.Listeners {
		mode := "allow-in-func"
		if s, ok := ctx.Option(0).(string); ok && s != "" {
			mode = s
		}
		nameMatches := func(name string) bool {
			if name == methodName {
				return true
			}
			if shouldCheckUnsafe != nil && shouldCheckUnsafe(ctx) {
				return name == "UNSAFE_"+methodName
			}
			return false
		}
		if shouldBeNoop(ctx, methodName) {
			return linter.Listeners{}
		}
		return linter.Listeners{
			"CallExpression": func(n ast.Node) {
				callee, ok := n.(*ast.CallExpression).Callee.(*ast.MemberExpression)
				if !ok || !Is(callee.Object, "ThisExpression") {
					return
				}
				if _, hasName := callee.Property.Prop("name"); !hasName || !NameIs(callee.Property, "setState") {
					return
				}
				ancestors := ctx.SourceCode.GetAncestors(n)
				depth := 0
				for i := len(ancestors) - 1; i >= 0; i-- {
					ancestor := ancestors[i]
					if functionTypePattern.MatchString(ancestor.Type()) {
						depth++
					}
					switch ancestor.Type() {
					case "Property", "MethodDefinition", "ClassProperty", "PropertyDefinition":
					default:
						continue
					}
					name, _ := Name(Child(ancestor, "key"))
					if !nameMatches(name) || (mode != "disallow-in-func" && depth > 1) {
						continue
					}
					ctx.Report(linter.ReportDescriptor{Node: callee, MessageID: "noSetState", Data: map[string]any{"name": name}})
					return
				}
			},
		}
	}
}
