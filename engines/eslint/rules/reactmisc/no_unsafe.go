package reactmisc

import (
	"sort"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/no-unsafe"] = noUnsafe
}

type unsafeMethod struct{ newMethod, details string }

const asyncRenderingDetails = "See https://reactjs.org/blog/2018/03/27/update-on-async-rendering.html."

// noUnsafe ports no-unsafe.
func noUnsafe(ctx *linter.RuleContext) linter.Listeners {
	checkAliases := truthy(ctx.ObjectOption(0)["checkAliases"])
	if !reactutil.TestReactVersion(ctx, ">= 16.3.0") {
		return linter.Listeners{}
	}
	unsafe := map[string]unsafeMethod{
		"UNSAFE_componentWillMount":        {"componentDidMount", asyncRenderingDetails},
		"UNSAFE_componentWillReceiveProps": {"getDerivedStateFromProps", asyncRenderingDetails},
		"UNSAFE_componentWillUpdate":       {"componentDidUpdate", asyncRenderingDetails},
	}
	if checkAliases {
		unsafe["componentWillMount"] = unsafe["UNSAFE_componentWillMount"]
		unsafe["componentWillReceiveProps"] = unsafe["UNSAFE_componentWillReceiveProps"]
		unsafe["componentWillUpdate"] = unsafe["UNSAFE_componentWillUpdate"]
	}
	check := func(n ast.Node) {
		if !reactutil.IsES5Component(ctx, n) && !reactutil.IsES6Component(ctx, n) {
			return
		}
		properties := reactutil.GetComponentProperties(n)
		var methods []string
		for _, p := range properties {
			methods = append(methods, reactutil.GetPropertyName(p))
		}
		// Reports are sorted by location, so the order of upstream's
		// localeCompare sort does not show.
		sort.Strings(methods)
		for _, method := range methods {
			meta, ok := unsafe[method]
			if !ok {
				continue
			}
			var propertyNode ast.Node
			for _, p := range properties {
				if reactutil.GetPropertyName(p) == method {
					propertyNode = p
					break
				}
			}
			ctx.Report(linter.ReportDescriptor{Node: propertyNode, MessageID: "unsafeMethod", Data: map[string]any{
				"method": method, "newMethod": meta.newMethod, "details": meta.details,
			}})
		}
	}
	return linter.Listeners{"ClassDeclaration": check, "ClassExpression": check, "ObjectExpression": check}
}
