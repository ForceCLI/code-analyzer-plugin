package react

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/forbid-prop-types"] = forbidPropTypes
}

// forbidPropTypes ports forbid-prop-types.
func forbidPropTypes(ctx *linter.RuleContext) linter.Listeners {
	option := ctx.ObjectOption(0)
	checkContextTypes := truthy(option["checkContextTypes"])
	checkChildContextTypes := truthy(option["checkChildContextTypes"])
	forbid := []string{"any", "array", "object"}
	if list, ok := option["forbid"].([]any); ok {
		forbid = nil
		for _, v := range list {
			forbid = append(forbid, jsvalue.ToString(v))
		}
	}
	var propTypesPackageName, reactPackageName *string
	isForeignPropTypesPackage := false

	isPropTypesPackage := func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.Identifier:
			return (propTypesPackageName != nil && n.Name == *propTypesPackageName) || !isForeignPropTypesPackage
		case *ast.MemberExpression:
			name, ok := reactutil.Name(n.Object)
			return (ok && reactPackageName != nil && name == *reactPackageName) || !isForeignPropTypesPackage
		}
		return false
	}
	reportIfForbidden := func(name string, ok bool, declaration ast.Node) {
		if ok && contains(forbid, name) {
			ctx.Report(linter.ReportDescriptor{Node: declaration, MessageID: "forbiddenPropType", Data: map[string]any{"target": name}})
		}
	}
	shouldCheckContext := func(node ast.Node) bool {
		return (checkContextTypes && reactutil.IsContextTypesDeclaration(node)) ||
			(checkChildContextTypes && reactutil.IsChildContextTypesDeclaration(node))
	}
	checkProperties := func(declarations []ast.Node) {
		for _, declaration := range declarations {
			if declaration.Type() != "Property" {
				continue
			}
			value := reactutil.Child(declaration, "value")
			if m, ok := value.(*ast.MemberExpression); ok && nameOf(m.Property) == "isRequired" {
				value = m.Object
			}
			if call, ok := value.(*ast.CallExpression); ok {
				if !isPropTypesPackage(call.Callee) {
					continue
				}
				for _, arg := range call.Arguments {
					var name string
					var ok bool
					if m, isMember := arg.(*ast.MemberExpression); isMember {
						name, ok = reactutil.Name(m.Property)
					} else {
						name, ok = reactutil.Name(arg)
					}
					reportIfForbidden(name, ok, declaration)
				}
				value = call.Callee
			}
			if !isPropTypesPackage(value) {
				continue
			}
			if property := reactutil.Child(value, "property"); property != nil {
				name, ok := reactutil.Name(property)
				reportIfForbidden(name, ok, declaration)
			} else if id, ok := value.(*ast.Identifier); ok {
				reportIfForbidden(id.Name, true, declaration)
			}
		}
	}
	var checkNode func(node ast.Node)
	checkNode = func(node ast.Node) {
		switch n := node.(type) {
		case *ast.ObjectExpression:
			checkProperties(n.Properties)
		case *ast.Identifier:
			if obj := reactutil.FindVariableByName(ctx, n, n.Name); obj != nil {
				checkProperties(reactutil.Children(obj, "properties"))
			}
		case *ast.CallExpression:
			if len(n.Arguments) > 0 && reactutil.IsPropWrapperFunction(ctx, ctx.SourceCode.GetText(n.Callee)) {
				checkNode(n.Arguments[0])
			}
		}
	}
	isChecked := func(node ast.Node) bool {
		return reactutil.IsPropTypesDeclaration(node) || isPropTypesPackage(node) || shouldCheckContext(node)
	}
	return linter.Listeners{
		"ImportDeclaration": func(n ast.Node) {
			imp := n.(*ast.ImportDeclaration)
			source := literalValue(imp.Source.(*ast.Literal))
			switch source {
			case "prop-types":
				if len(imp.Specifiers) > 0 {
					name := nameOf(reactutil.Child(imp.Specifiers[0], "local"))
					propTypesPackageName = &name
				}
			case "react":
				if len(imp.Specifiers) > 0 {
					name := nameOf(reactutil.Child(imp.Specifiers[0], "local"))
					reactPackageName = &name
				}
				for _, s := range imp.Specifiers {
					if spec, ok := s.(*ast.ImportSpecifier); ok && spec.Imported != nil {
						if imported, ok := reactutil.Name(spec.Imported); ok && imported == "PropTypes" {
							name := nameOf(spec.Local)
							propTypesPackageName = &name
							break
						}
					}
				}
			default:
				for _, s := range imp.Specifiers {
					if nameOf(reactutil.Child(s, "local")) == "PropTypes" {
						isForeignPropTypesPackage = true
					}
				}
			}
		},
		"ClassProperty, PropertyDefinition": func(n ast.Node) {
			if isChecked(n) {
				checkNode(reactutil.Child(n, "value"))
			}
		},
		"MemberExpression": func(n ast.Node) {
			if isChecked(n) {
				checkNode(reactutil.Child(n.GetParent(), "right"))
			}
		},
		"CallExpression": func(n ast.Node) {
			call := n.(*ast.CallExpression)
			if m, ok := call.Callee.(*ast.MemberExpression); ok && m.Object != nil && !isPropTypesPackage(m.Object) && !reactutil.IsPropTypesDeclaration(m) {
				return
			}
			if len(call.Arguments) > 0 && (nameOf(call.Callee) == "shape" && call.Callee.Type() == "Identifier" || reactutil.GetPropertyName(call.Callee) == "shape") {
				checkProperties(reactutil.Children(call.Arguments[0], "properties"))
			}
		},
		"MethodDefinition": func(n ast.Node) {
			if !isChecked(n) {
				return
			}
			if ret, ok := reactutil.FindReturnStatement(n).(*ast.ReturnStatement); ok && ret.Argument != nil {
				checkNode(ret.Argument)
			}
		},
		"ObjectExpression": func(n ast.Node) {
			for _, property := range n.(*ast.ObjectExpression).Properties {
				if reactutil.Child(property, "key") == nil || !isChecked(property) {
					continue
				}
				if obj, ok := reactutil.Child(property, "value").(*ast.ObjectExpression); ok {
					checkProperties(obj.Properties)
				}
			}
		},
	}
}
