package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-restricted-jest-methods", noRestrictedJestMethods) }

// noRestrictedJestMethods ports no-restricted-jest-methods. Upstream
// looks the method up with the in operator in a plain object, so the
// properties of Object.prototype (toString, constructor and the others)
// are restricted too, with their values' text as the message.
func noRestrictedJestMethods(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	restrictedMethods := ctx.ObjectOption(0)
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			call := p.parse(n)
			if call == nil || call.kind != "jest" || len(call.members) == 0 {
				return
			}
			method := getAccessorValue(call.members[0])
			var message any
			if value, ok := restrictedMethods[method]; ok {
				message = value
			} else if value, ok := objectPrototypeValue(method); ok {
				message = value
			} else {
				return
			}
			messageID := "restrictedJestMethod"
			if s, ok := message.(string); ok && s != "" {
				messageID = "restrictedJestMethodWithMessage"
			}
			last := call.members[len(call.members)-1]
			end := last.GetLoc().End
			ctx.Report(linter.ReportDescriptor{
				MessageID: messageID,
				Data:      map[string]any{"message": message, "restriction": method},
				Loc:       &linter.ReportLoc{Start: call.members[0].GetLoc().Start, End: &end},
			})
		},
	}
}
