package react

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/sort-prop-types"] = sortPropTypes
}

// sortPropTypesKey is sort-prop-types' getKey: a literal key's value when
// it is truthy, otherwise the text of the key or of a spread's argument.
func sortPropTypesKey(sc *linter.SourceCode, node ast.Node) any {
	key := reactutil.Child(node, "key")
	if lit, ok := key.(*ast.Literal); ok {
		if v := literalValue(lit); truthy(v) {
			return v
		}
	}
	if key == nil {
		key = reactutil.Child(node, "argument")
	}
	return sc.GetText(key)
}

// sortPropTypes ports sort-prop-types. The rule's Flow branches are left
// out: no parser of code analyzer produces Flow types.
func sortPropTypes(ctx *linter.RuleContext) linter.Listeners {
	option := ctx.ObjectOption(0)
	o := propTypesSortOptions{
		requiredFirst:        truthy(option["requiredFirst"]),
		callbacksLast:        truthy(option["callbacksLast"]),
		ignoreCase:           truthy(option["ignoreCase"]),
		noSortAlphabetically: truthy(option["noSortAlphabetically"]),
		sortShapeProp:        truthy(option["sortShapeProp"]),
		checkTypes:           truthy(option["checkTypes"]),
	}
	sc := ctx.SourceCode
	typeAnnotations := map[string][]ast.Node{}
	checkSorted := func(declarations []ast.Node) {
		if len(declarations) == 0 {
			return
		}
		fix := func(fixer *linter.RuleFixer) []linter.Fix {
			return linter.Fixes(fixPropTypesSort(sc, fixer, declarations, o))
		}
		callbackPropsLastSeen := map[ast.Node]bool{}
		requiredPropsFirstSeen := map[ast.Node]bool{}
		propsNotSortedSeen := map[ast.Node]bool{}
		prev := declarations[0]
		for idx, curr := range declarations {
			if curr.Type() == "ExperimentalSpreadProperty" || curr.Type() == "SpreadElement" {
				if idx+1 < len(declarations) {
					prev = declarations[idx+1]
				}
				continue
			}
			prevPropName, currentPropName := sortPropTypesKey(sc, prev), sortPropTypesKey(sc, curr)
			previousIsRequired, currentIsRequired := isRequiredPropTypeProp(prev), isRequiredPropTypeProp(curr)
			previousIsCallback, currentIsCallback := isCallbackPropName(prevPropName), isCallbackPropName(currentPropName)
			if o.ignoreCase {
				prevPropName = strings.ToLower(jsvalue.ToString(prevPropName))
				currentPropName = strings.ToLower(jsvalue.ToString(currentPropName))
			}
			if o.requiredFirst {
				if previousIsRequired && !currentIsRequired {
					prev = curr
					continue
				}
				if !previousIsRequired && currentIsRequired {
					if !requiredPropsFirstSeen[curr] {
						requiredPropsFirstSeen[curr] = true
						ctx.Report(linter.ReportDescriptor{Node: curr, MessageID: "requiredPropsFirst", Fix: fix})
					}
					prev = curr
					continue
				}
			}
			if o.callbacksLast {
				if !previousIsCallback && currentIsCallback {
					prev = curr
					continue
				}
				if previousIsCallback && !currentIsCallback {
					if !callbackPropsLastSeen[prev] {
						callbackPropsLastSeen[prev] = true
						ctx.Report(linter.ReportDescriptor{Node: prev, MessageID: "callbackPropsLast", Fix: fix})
					}
					continue
				}
			}
			if !o.noSortAlphabetically && jsvalue.LessThan(currentPropName, prevPropName) {
				if !propsNotSortedSeen[curr] {
					propsNotSortedSeen[curr] = true
					ctx.Report(linter.ReportDescriptor{Node: curr, MessageID: "propsNotSorted", Fix: fix})
				}
				continue
			}
			prev = curr
		}
	}
	var checkNode func(node ast.Node)
	checkNode = func(node ast.Node) {
		switch n := node.(type) {
		case *ast.ObjectExpression:
			checkSorted(n.Properties)
		case *ast.Identifier:
			if obj := reactutil.FindVariableByName(ctx, n, n.Name); obj != nil {
				if props := reactutil.Children(obj, "properties"); props != nil {
					checkSorted(props)
				}
			}
		case *ast.CallExpression:
			if len(n.Arguments) > 0 {
				if name, ok := reactutil.Name(n.Callee); ok && reactutil.IsPropWrapperFunction(ctx, name) {
					checkNode(n.Arguments[0])
				}
			}
		}
	}
	handleFunctionComponent := func(n ast.Node) {
		params := reactutil.Children(n, "params")
		if len(params) == 0 {
			return
		}
		firstArg := reactutil.Child(reactutil.Child(params[0], "typeAnnotation"), "typeAnnotation")
		switch a := firstArg.(type) {
		case *ast.TSTypeReference:
			if list := typeAnnotations[nameOf(a.TypeName)]; len(list) > 0 {
				if members := reactutil.Children(list[0], "members"); members != nil {
					checkSorted(members)
				}
			}
		case *ast.TSTypeLiteral:
			checkSorted(a.Members)
		}
	}
	listeners := linter.Listeners{
		"CallExpression": func(n ast.Node) {
			call := n.(*ast.CallExpression)
			if !o.sortShapeProp || !isShapeProp(n) || len(call.Arguments) == 0 {
				return
			}
			firstArg := call.Arguments[0]
			if props, ok := firstArg.Prop("properties"); ok {
				if list, _ := props.([]ast.Node); list != nil {
					checkSorted(list)
				}
			} else if firstArg.Type() == "Identifier" {
				if v := reactutil.FindVariableByName(ctx, n, nameOf(firstArg)); v != nil {
					if props := reactutil.Children(v, "properties"); props != nil {
						checkSorted(props)
					}
				}
			}
		},
		"ClassProperty, PropertyDefinition": func(n ast.Node) {
			if reactutil.IsPropTypesDeclaration(n) {
				checkNode(reactutil.Child(n, "value"))
			}
		},
		"MemberExpression": func(n ast.Node) {
			if reactutil.IsPropTypesDeclaration(n) {
				checkNode(reactutil.Child(n.GetParent(), "right"))
			}
		},
		"ObjectExpression": func(n ast.Node) {
			for _, property := range n.(*ast.ObjectExpression).Properties {
				if reactutil.Child(property, "key") == nil || !reactutil.IsPropTypesDeclaration(property) {
					continue
				}
				if obj, ok := reactutil.Child(property, "value").(*ast.ObjectExpression); ok {
					checkSorted(obj.Properties)
				}
			}
		},
	}
	if o.checkTypes {
		listeners["TSTypeLiteral"] = func(n ast.Node) {
			if id := reactutil.Child(n.GetParent(), "id"); id != nil {
				name := nameOf(id)
				typeAnnotations[name] = append(typeAnnotations[name], n)
			}
		}
		listeners["TSTypeAliasDeclaration"] = func(n ast.Node) {
			alias := n.(*ast.TSTypeAliasDeclaration)
			if alias.TypeAnnotation.Type() == "TSTypeLiteral" {
				name := nameOf(alias.ID)
				typeAnnotations[name] = append(typeAnnotations[name], alias.TypeAnnotation)
			}
		}
		listeners["FunctionDeclaration"] = handleFunctionComponent
		listeners["ArrowFunctionExpression"] = handleFunctionComponent
	}
	return listeners
}
