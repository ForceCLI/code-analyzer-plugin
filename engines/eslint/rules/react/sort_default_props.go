package react

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/sort-default-props"] = sortDefaultProps
	// The deprecated jsx-sort-default-props has the same create function
	// as sort-default-props; it differs only in its metadata and in the
	// deprecation notice it logs once per process.
	Rules["react/jsx-sort-default-props"] = sortDefaultProps
}

var spreadTypePattern = regexp.MustCompile(`Spread(?:Property|Element)$`)

// findInitByName is the findVariableByName of sort-default-props and
// sort-prop-types: the initializer of the first definition of a
// variable (the right side of a Flow type alias), without the import
// case of reactutil.FindVariableByName.
func findInitByName(ctx *linter.RuleContext, node ast.Node, name string) ast.Node {
	variable := reactutil.GetVariableFromContext(ctx, node, name)
	if variable == nil || len(variable.Defs) == 0 || variable.Defs[0].Node == nil {
		return nil
	}
	if variable.Defs[0].Node.Type() == "TypeAlias" {
		return reactutil.Child(variable.Defs[0].Node, "right")
	}
	return reactutil.Child(variable.Defs[0].Node, "init")
}

// sortDefaultProps ports sort-default-props.
func sortDefaultProps(ctx *linter.RuleContext) linter.Listeners {
	ignoreCase := truthy(ctx.ObjectOption(0)["ignoreCase"])
	getPropertyName := func(node ast.Node) string {
		if key := reactutil.Child(node, "key"); key != nil || node.Type() == "MethodDefinition" || node.Type() == "Property" {
			name, _ := reactutil.Name(key)
			return name
		}
		if m, ok := node.(*ast.MemberExpression); ok {
			name, _ := reactutil.Name(m.Property)
			return name
		}
		return ""
	}
	isDefaultPropsDeclaration := func(node ast.Node) bool {
		name := getPropertyName(node)
		return name == "defaultProps" || name == "getDefaultProps"
	}
	getKey := func(node ast.Node) string {
		key := reactutil.Child(node, "key")
		if key == nil {
			key = reactutil.Child(node, "argument")
		}
		return ctx.SourceCode.GetText(key)
	}
	checkSorted := func(declarations []ast.Node) {
		if len(declarations) == 0 {
			return
		}
		prev := declarations[0]
		for idx, curr := range declarations {
			if spreadTypePattern.MatchString(curr.Type()) {
				if idx+1 < len(declarations) {
					prev = declarations[idx+1]
				} else {
					prev = nil
				}
				continue
			}
			prevName, currentName := getKey(prev), getKey(curr)
			if ignoreCase {
				prevName, currentName = strings.ToLower(prevName), strings.ToLower(currentName)
			}
			if jsvalue.CompareUTF16(currentName, prevName) < 0 {
				ctx.Report(linter.ReportDescriptor{Node: curr, MessageID: "propsNotSorted"})
				continue
			}
			prev = curr
		}
	}
	checkNode := func(node ast.Node) {
		switch n := node.(type) {
		case *ast.ObjectExpression:
			checkSorted(n.Properties)
		case *ast.Identifier:
			if obj := findInitByName(ctx, n, n.Name); obj != nil {
				if props := reactutil.Children(obj, "properties"); len(props) > 0 {
					checkSorted(props)
				}
			}
		}
	}
	return linter.Listeners{
		"ClassProperty, PropertyDefinition": func(n ast.Node) {
			if isDefaultPropsDeclaration(n) {
				checkNode(reactutil.Child(n, "value"))
			}
		},
		"MemberExpression": func(n ast.Node) {
			if isDefaultPropsDeclaration(n) {
				checkNode(reactutil.Child(n.GetParent(), "right"))
			}
		},
	}
}
