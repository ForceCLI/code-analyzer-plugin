package reactmisc

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/jsxastutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/checked-requires-onchange-or-readonly"] = checkedRequiresOnchangeOrReadonly
}

var checkedTargetProps = map[string]bool{"checked": true, "onChange": true, "readOnly": true, "defaultChecked": true}

// checkedRequiresOnchangeOrReadonly ports
// checked-requires-onchange-or-readonly.
func checkedRequiresOnchangeOrReadonly(ctx *linter.RuleContext) linter.Listeners {
	option := ctx.ObjectOption(0)
	ignoreMissingProperties := truthy(option["ignoreMissingProperties"])
	ignoreExclusiveCheckedAttribute := truthy(option["ignoreExclusiveCheckedAttribute"])
	extract := func(nodes []ast.Node, key string) map[string]bool {
		set := map[string]bool{}
		for _, n := range nodes {
			name, ok := reactutil.Name(reactutil.Child(n, key))
			if ok && checkedTargetProps[name] {
				set[name] = true
			}
		}
		return set
	}
	check := func(node ast.Node, propSet map[string]bool) {
		if !propSet["checked"] {
			return
		}
		if !ignoreExclusiveCheckedAttribute && propSet["defaultChecked"] {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "exclusiveCheckedAttribute"})
		}
		if !ignoreMissingProperties && !(propSet["onChange"] || propSet["readOnly"]) {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "missingProperty"})
		}
	}
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			if jsxastutils.ElementType(n) != "input" {
				return
			}
			check(n, extract(n.(*ast.JSXOpeningElement).Attributes, "name"))
		},
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			if !reactutil.IsCreateElement(ctx, node) || len(node.Arguments) < 2 {
				return
			}
			if s, ok := stringValue(node.Arguments[0]); !ok || s != "input" {
				return
			}
			obj, ok := node.Arguments[1].(*ast.ObjectExpression)
			if !ok {
				return
			}
			check(node, extract(obj.Properties, "key"))
		},
	}
}
