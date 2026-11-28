package reactmisc

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/minimatch"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/forbid-component-props"] = forbidComponentProps
}

type forbiddenComponentProp struct {
	prop                string
	allowList           []string
	allowPatternList    []string
	disallowList        []string
	disallowPatternList []string
	message             string
	isPattern           bool
}

// concatStrings is [].concat(value || []) for a string or a list of
// strings.
func concatStrings(v any) []string {
	switch x := v.(type) {
	case string:
		if x == "" {
			return []string{}
		}
		return []string{x}
	case []any:
		return stringList(x)
	}
	return []string{}
}

// minimatchMatch matches a name with a pattern. eslint-plugin-react uses
// minimatch 3.1.5; rules/minimatch ports minimatch 9, which matches
// component and prop names the same way.
func minimatchMatch(name, pattern string) bool {
	return minimatch.Match(name, pattern, minimatch.Options{})
}

// forbidComponentProps ports forbid-component-props.
func forbidComponentProps(ctx *linter.RuleContext) linter.Listeners {
	var forbid []*forbiddenComponentProp
	set := func(entry *forbiddenComponentProp) {
		for i, e := range forbid {
			if e.prop == entry.prop {
				forbid[i] = entry
				return
			}
		}
		forbid = append(forbid, entry)
	}
	list, ok := ctx.ObjectOption(0)["forbid"].([]any)
	if !ok || !truthy(ctx.ObjectOption(0)["forbid"]) {
		list = []any{"className", "style"}
	}
	for _, value := range list {
		switch v := value.(type) {
		case string:
			set(&forbiddenComponentProp{prop: v, allowList: []string{}, allowPatternList: []string{}, disallowList: []string{}, disallowPatternList: []string{}})
		case map[string]any:
			propName, _ := v["propName"].(string)
			pattern, _ := v["propNamePattern"].(string)
			prop := propName
			if prop == "" {
				prop = pattern
			}
			message, _ := v["message"].(string)
			set(&forbiddenComponentProp{
				prop:                prop,
				allowList:           concatStrings(v["allowedFor"]),
				allowPatternList:    concatStrings(v["allowedForPatterns"]),
				disallowList:        concatStrings(v["disallowedFor"]),
				disallowPatternList: concatStrings(v["disallowedForPatterns"]),
				message:             message,
				isPattern:           pattern != "",
			})
		}
	}
	getPropOptions := func(prop string) *forbiddenComponentProp {
		for _, e := range forbid {
			if e.prop == prop {
				return e
			}
		}
		for _, e := range forbid {
			if e.isPattern && minimatchMatch(prop, e.prop) {
				return e
			}
		}
		return nil
	}
	isForbidden := func(prop, tagName string) bool {
		options := getPropOptions(prop)
		if options == nil {
			return false
		}
		if len(options.disallowList) > 0 || len(options.disallowPatternList) > 0 {
			if contains(options.disallowList, tagName) {
				return true
			}
			for _, p := range options.disallowPatternList {
				if minimatchMatch(tagName, p) {
					return true
				}
			}
			return false
		}
		if contains(options.allowList, tagName) {
			return false
		}
		for _, p := range options.allowPatternList {
			if minimatchMatch(tagName, p) {
				return false
			}
		}
		return true
	}
	return linter.Listeners{
		"JSXAttribute": func(n ast.Node) {
			node := n.(*ast.JSXAttribute)
			opening, ok := node.GetParent().(*ast.JSXOpeningElement)
			if !ok {
				return
			}
			var tag, componentName string
			switch name := opening.Name.(type) {
			case *ast.JSXIdentifier:
				tag, componentName = name.Name, name.Name
			case *ast.JSXMemberExpression:
				objectName, ok := reactutil.Name(name.Object)
				if !ok {
					objectName = jsvalue.ToString(jsvalue.Undefined)
				}
				componentName, _ = reactutil.Name(name.Property)
				tag = objectName + "." + componentName
			default:
				// A namespaced name (<a:b>) is not a component.
				return
			}
			if firstUnitIsLowerCase(componentName) {
				return
			}
			prop, ok := reactutil.Name(node.Name)
			if !ok || !isForbidden(prop, tag) {
				return
			}
			if message := getPropOptions(prop).message; message != "" {
				ctx.Report(linter.ReportDescriptor{Node: node, Message: message, Data: map[string]any{"prop": prop}})
				return
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "propIsForbidden", Data: map[string]any{"prop": prop}})
		},
	}
}
