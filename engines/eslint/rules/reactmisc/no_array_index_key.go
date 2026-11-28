package reactmisc

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/no-array-index-key"] = noArrayIndexKey
}

var iteratorIndexParamPosition = map[string]int{
	"every": 1, "filter": 1, "find": 1, "findIndex": 1, "flatMap": 1, "forEach": 1, "map": 1,
	"reduce": 2, "reduceRight": 2, "some": 1,
}

// noArrayIndexKey ports no-array-index-key.
func noArrayIndexKey(ctx *linter.RuleContext) linter.Listeners {
	var indexParamNames []string
	isArrayIndex := func(n ast.Node) bool {
		id, ok := n.(*ast.Identifier)
		return ok && contains(indexParamNames, id.Name)
	}
	isCreateCloneElement := func(n ast.Node) bool {
		switch c := n.(type) {
		case *ast.MemberExpression:
			name, _ := reactutil.Name(c.Property)
			return c.Object != nil && reactutil.NameIs(c.Object, reactutil.GetFromContext(ctx)) && (name == "createElement" || name == "cloneElement")
		case *ast.Identifier:
			v := reactutil.FindVariableByName(ctx, c, c.Name)
			if spec, ok := v.(*ast.ImportSpecifier); ok {
				if imp, ok := spec.GetParent().(*ast.ImportDeclaration); ok {
					s, ok := stringValue(imp.Source)
					return ok && s == "react"
				}
			}
		}
		return false
	}
	isUsingReactChildren := func(call *ast.CallExpression) bool {
		m, ok := call.Callee.(*ast.MemberExpression)
		if !ok {
			return false
		}
		name, _ := reactutil.Name(m.Property)
		if name != "map" && name != "forEach" {
			return false
		}
		if reactutil.NameIs(m.Object, "Children") {
			return true
		}
		return reactutil.NameIs(reactutil.Child(m.Object, "object"), reactutil.GetFromContext(ctx))
	}
	getMapIndexParamName := func(call *ast.CallExpression) (string, bool) {
		m, ok := call.Callee.(*ast.MemberExpression)
		if !ok {
			return "", false
		}
		property, ok := m.Property.(*ast.Identifier)
		if !ok {
			return "", false
		}
		position, ok := iteratorIndexParamPosition[property.Name]
		if !ok {
			return "", false
		}
		index := 0
		if isUsingReactChildren(call) {
			index = 1
		}
		if index >= len(call.Arguments) {
			return "", false
		}
		callback := call.Arguments[index]
		if !reactutil.IsFunctionLikeExpression(callback) {
			return "", false
		}
		params := reactutil.Children(callback, "params")
		if len(params) < position+1 {
			return "", false
		}
		name, ok := reactutil.Name(params[position])
		return name, ok && name != ""
	}
	var identifiersFromBinary func(side ast.Node) []ast.Node
	identifiersFromBinary = func(side ast.Node) []ast.Node {
		switch s := side.(type) {
		case *ast.Identifier:
			return []ast.Node{s}
		case *ast.BinaryExpression:
			return append(identifiersFromBinary(s.Left), identifiersFromBinary(s.Right)...)
		}
		return nil
	}
	report := func(n ast.Node) {
		ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "noArrayIndex"})
	}
	checkPropValue := func(n ast.Node) {
		if isArrayIndex(n) {
			report(n)
			return
		}
		switch v := n.(type) {
		case *ast.TemplateLiteral:
			for _, e := range v.Expressions {
				if isArrayIndex(e) {
					report(n)
				}
			}
			return
		case *ast.BinaryExpression:
			for _, id := range identifiersFromBinary(v) {
				if isArrayIndex(id) {
					report(n)
				}
			}
			return
		case *ast.CallExpression:
			if m, ok := v.Callee.(*ast.MemberExpression); ok && m.Object != nil && isArrayIndex(m.Object) && reactutil.Is(m.Property, "Identifier") && reactutil.NameIs(m.Property, "toString") {
				report(n)
				return
			}
			if id, ok := v.Callee.(*ast.Identifier); ok && id.Name == "String" && len(v.Arguments) > 0 && isArrayIndex(v.Arguments[0]) {
				report(v.Arguments[0])
			}
		}
	}
	popIndex := func(n ast.Node) {
		if _, ok := getMapIndexParamName(n.(*ast.CallExpression)); ok {
			indexParamNames = indexParamNames[:len(indexParamNames)-1]
		}
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			call := n.(*ast.CallExpression)
			if isCreateCloneElement(call.Callee) && len(call.Arguments) > 1 {
				if len(indexParamNames) == 0 {
					return
				}
				props, ok := call.Arguments[1].(*ast.ObjectExpression)
				if !ok {
					return
				}
				for _, p := range props.Properties {
					key := reactutil.Child(p, "key")
					if key == nil || !reactutil.NameIs(key, "key") {
						continue
					}
					checkPropValue(reactutil.Child(p, "value"))
				}
				return
			}
			if name, ok := getMapIndexParamName(call); ok {
				indexParamNames = append(indexParamNames, name)
			}
		},
		"JSXAttribute": func(n ast.Node) {
			attr := n.(*ast.JSXAttribute)
			if !reactutil.NameIs(attr.Name, "key") || !reactutil.Is(attr.Name, "JSXIdentifier") || len(indexParamNames) == 0 {
				return
			}
			container, ok := attr.Value.(*ast.JSXExpressionContainer)
			if !ok {
				return
			}
			checkPropValue(container.Expression)
		},
		"CallExpression:exit": popIndex,
	}
}
