package jest

import (
	"sort"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-restricted-matchers", noRestrictedMatchers) }

// noRestrictedMatchersIsChainRestricted ports isChainRestricted: a
// restriction that is a modifier or ends with ".not" restricts the
// chains that start with it, others restrict the chain that equals it.
func noRestrictedMatchersIsChainRestricted(chain, restriction string) bool {
	if modifierNames[restriction] || strings.HasSuffix(restriction, ".not") {
		return strings.HasPrefix(chain, restriction)
	}
	return chain == restriction
}

// noRestrictedMatchers ports no-restricted-matchers. Upstream checks the
// restrictions in the order of the option's keys and reports the first
// that matches; the linter gives option objects as Go maps, so the port
// checks them in the order of jsvalue.OwnKeys of the sorted keys.
func noRestrictedMatchers(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	restrictions := ctx.ObjectOption(0)
	keys := make([]string, 0, len(restrictions))
	for k := range restrictions {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	keys = jsvalue.OwnKeys(keys)
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			call := p.parse(n)
			if call == nil || call.kind != "expect" {
				return
			}
			names := make([]string, len(call.members))
			for i, m := range call.members {
				names[i] = getAccessorValue(m)
			}
			chain := strings.Join(names, ".")
			for _, restriction := range keys {
				if !noRestrictedMatchersIsChainRestricted(chain, restriction) {
					continue
				}
				message := restrictions[restriction]
				messageID := "restrictedChain"
				if s, ok := message.(string); ok && s != "" {
					messageID = "restrictedChainWithMessage"
				}
				end := call.members[len(call.members)-1].GetLoc().End
				ctx.Report(linter.ReportDescriptor{
					MessageID: messageID,
					Data:      map[string]any{"message": message, "restriction": restriction},
					Loc:       &linter.ReportLoc{Start: call.members[0].GetLoc().Start, End: &end},
				})
				break
			}
		},
	}
}
