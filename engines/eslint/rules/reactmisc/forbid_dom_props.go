package reactmisc

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/forbid-dom-props"] = forbidDOMProps
}

type forbiddenDOMProp struct {
	hasDisallowList bool
	disallowList    []string
	message         string
}

// forbidDOMProps ports forbid-dom-props.
func forbidDOMProps(ctx *linter.RuleContext) linter.Listeners {
	forbid := map[string]forbiddenDOMProp{}
	list, _ := ctx.ObjectOption(0)["forbid"].([]any)
	for _, value := range list {
		switch v := value.(type) {
		case string:
			forbid[v] = forbiddenDOMProp{}
		case map[string]any:
			propName, ok := v["propName"].(string)
			if !ok {
				continue
			}
			entry := forbiddenDOMProp{}
			if d, ok := v["disallowedFor"]; ok && truthy(d) {
				entry.hasDisallowList = true
				entry.disallowList = stringList(d)
			}
			entry.message, _ = v["message"].(string)
			forbid[propName] = entry
		}
	}
	return linter.Listeners{
		"JSXAttribute": func(n ast.Node) {
			node := n.(*ast.JSXAttribute)
			opening, ok := node.GetParent().(*ast.JSXOpeningElement)
			if !ok {
				return
			}
			tag, ok := reactutil.Name(opening.Name)
			if !ok || tag == "" || !firstUnitIsLowerCase(tag) {
				return
			}
			prop, ok := reactutil.Name(node.Name)
			if !ok {
				return
			}
			options, ok := forbid[prop]
			if !ok || (options.hasDisallowList && !contains(options.disallowList, tag)) {
				return
			}
			if options.message != "" {
				ctx.Report(linter.ReportDescriptor{Node: node, Message: options.message, Data: map[string]any{"prop": prop}})
				return
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "propIsForbidden", Data: map[string]any{"prop": prop}})
		},
	}
}
