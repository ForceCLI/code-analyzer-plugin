package reactutil

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// IsCreateElement reports whether a call is <pragma>.createElement(...)
// or createElement(...) where createElement comes from the pragma.
func IsCreateElement(ctx *linter.RuleContext, node ast.Node) bool {
	callee := Child(node, "callee")
	if callee == nil {
		return false
	}
	if m, ok := callee.(*ast.MemberExpression); ok && NameIs(m.Property, "createElement") && m.Object != nil && NameIs(m.Object, GetFromContext(ctx)) {
		return true
	}
	if NameIs(callee, "createElement") && IsDestructuredFromPragmaImport(ctx, node, "createElement") {
		return true
	}
	return false
}

// IsDestructuredFromPragmaImport reports whether the variable called name
// in node's scope comes from the pragma: pragma.name, a destructuring of
// the pragma or of require('<pragma in lower case>'), or an import from
// that module.
func IsDestructuredFromPragmaImport(ctx *linter.RuleContext, node ast.Node, name string) bool {
	pragma := GetFromContext(ctx)
	variable := GetVariableFromContext(ctx, node, name)
	if variable == nil {
		return false
	}
	latestDef := GetLatestVariableDefinition(variable)
	if latestDef == nil {
		return false
	}
	if d, ok := latestDef.Node.(*ast.VariableDeclarator); ok && d.Init != nil {
		init := d.Init
		if m, ok := init.(*ast.MemberExpression); ok && Is(m.Object, "Identifier") && NameIs(m.Object, pragma) {
			return true
		}
		if Is(init, "Identifier") && NameIs(init, pragma) {
			return true
		}
		var requireExpression *ast.CallExpression
		if c, ok := init.(*ast.CallExpression); ok {
			requireExpression = c
		}
		if m, ok := init.(*ast.MemberExpression); ok && requireExpression == nil {
			if c, ok := m.Object.(*ast.CallExpression); ok {
				requireExpression = c
			}
		}
		if requireExpression != nil && requireExpression.Callee != nil && NameIs(requireExpression.Callee, "require") &&
			len(requireExpression.Arguments) > 0 {
			if lit, ok := requireExpression.Arguments[0].(*ast.Literal); ok {
				if s, ok := lit.Value.(string); ok && s == strings.ToLower(pragma) {
					return true
				}
			}
		}
		return false
	}
	if imp, ok := latestDef.Parent.(*ast.ImportDeclaration); ok {
		if lit, ok := imp.Source.(*ast.Literal); ok {
			if s, ok := lit.Value.(string); ok && s == strings.ToLower(pragma) {
				return true
			}
		}
	}
	return false
}

// IsCreateContext reports whether a declarator or expression statement
// assigns the result of createContext() or <object>.createContext().
func IsCreateContext(node ast.Node) bool {
	isCreateContextCallee := func(callee ast.Node) bool {
		if NameIs(callee, "createContext") {
			return true
		}
		m, ok := callee.(*ast.MemberExpression)
		return ok && m.Property != nil && NameIs(m.Property, "createContext")
	}
	if init := Child(node, "init"); init != nil {
		if callee := Child(init, "callee"); callee != nil {
			if IsCallExpression(init) && NameIs(callee, "createContext") {
				return true
			}
			if m, ok := callee.(*ast.MemberExpression); ok && m.Property != nil && NameIs(m.Property, "createContext") {
				return true
			}
		}
	}
	if a, ok := Child(node, "expression").(*ast.AssignmentExpression); ok && a.Operator == "=" {
		if right, ok := a.Right.(*ast.CallExpression); ok && right.Callee != nil {
			return isCreateContextCallee(right.Callee)
		}
	}
	return false
}

var leadingUnderscores = regexp.MustCompile(`^_+`)

// IsFirstLetterCapitalized reports whether the first character after
// leading underscores is its own upper case.
func IsFirstLetterCapitalized(word string) bool {
	if word == "" {
		return false
	}
	rest := leadingUnderscores.ReplaceAllString(word, "")
	first := firstCodeUnit(rest)
	return jsToUpper(first) == first
}

// firstCodeUnit is JavaScript's charAt(0): the first UTF-16 code unit as a
// string (a lone surrogate for characters outside the BMP).
func firstCodeUnit(s string) string {
	for _, r := range s {
		if r >= 0x10000 {
			return string(rune(0xD800 + ((r - 0x10000) >> 10)))
		}
		return string(r)
	}
	return ""
}

func jsToUpper(s string) string {
	return strings.ToUpper(s)
}

// LinkComponent is a component and the attributes that hold its URL.
type LinkComponent struct {
	Name       string
	Attributes []string
}

func componentList(defaults []string, defaultAttribute, attributeKey string, setting any) []LinkComponent {
	var out []LinkComponent
	add := func(name string, attributes []string) {
		for i, c := range out {
			if c.Name == name {
				out[i].Attributes = attributes
				return
			}
		}
		out = append(out, LinkComponent{Name: name, Attributes: attributes})
	}
	for _, d := range defaults {
		add(d, []string{defaultAttribute})
	}
	var items []any
	switch s := setting.(type) {
	case []any:
		items = s
	case nil:
	default:
		items = []any{s}
	}
	for _, item := range items {
		switch v := item.(type) {
		case string:
			add(v, []string{defaultAttribute})
		case map[string]any:
			name := jsvalue.ToString(v["name"])
			if _, ok := v["name"]; !ok {
				name = "undefined"
			}
			var attributes []string
			switch a := v[attributeKey].(type) {
			case []any:
				for _, x := range a {
					attributes = append(attributes, jsvalue.ToString(x))
				}
			case nil:
				if _, ok := v[attributeKey]; ok {
					attributes = []string{"null"}
				} else {
					attributes = []string{"undefined"}
				}
			default:
				attributes = []string{jsvalue.ToString(a)}
			}
			add(name, attributes)
		}
	}
	return out
}

// GetFormComponents returns "form" with "action" and the components of
// settings.formComponents.
func GetFormComponents(ctx *linter.RuleContext) []LinkComponent {
	return componentList([]string{"form"}, "action", "formAttribute", ctx.Settings["formComponents"])
}

// GetLinkComponents returns "a" with "href" and the components of
// settings.linkComponents.
func GetLinkComponents(ctx *linter.RuleContext) []LinkComponent {
	return componentList([]string{"a"}, "href", "linkAttribute", ctx.Settings["linkComponents"])
}

// InstanceLifecycleMethods are lifecycleMethods.js's instance methods.
var InstanceLifecycleMethods = []string{
	"getDefaultProps", "getInitialState", "getChildContext", "componentWillMount", "UNSAFE_componentWillMount",
	"componentDidMount", "componentWillReceiveProps", "UNSAFE_componentWillReceiveProps", "shouldComponentUpdate",
	"componentWillUpdate", "UNSAFE_componentWillUpdate", "getSnapshotBeforeUpdate", "componentDidUpdate",
	"componentDidCatch", "componentWillUnmount", "render",
}

// StaticLifecycleMethods are lifecycleMethods.js's static methods.
var StaticLifecycleMethods = []string{"getDerivedStateFromProps"}

// IsPropTypesDeclaration reports whether node declares propTypes (or a
// Flow annotated props class property).
func IsPropTypesDeclaration(node ast.Node) bool {
	if Is(node, "ClassProperty") || Is(node, "PropertyDefinition") {
		if Child(node, "typeAnnotation") != nil && NameIs(Child(node, "key"), "props") {
			return true
		}
	}
	return GetPropertyName(node) == "propTypes"
}

// IsContextTypesDeclaration reports whether node declares contextTypes.
func IsContextTypesDeclaration(node ast.Node) bool {
	if Is(node, "ClassProperty") || Is(node, "PropertyDefinition") {
		if Child(node, "typeAnnotation") != nil && NameIs(Child(node, "key"), "context") {
			return true
		}
	}
	return GetPropertyName(node) == "contextTypes"
}

// IsContextTypeDeclaration reports whether node declares contextType.
func IsContextTypeDeclaration(node ast.Node) bool {
	return GetPropertyName(node) == "contextType"
}

// IsChildContextTypesDeclaration reports whether node declares
// childContextTypes.
func IsChildContextTypesDeclaration(node ast.Node) bool {
	return GetPropertyName(node) == "childContextTypes"
}

// IsDefaultPropsDeclaration reports whether node declares defaultProps
// or getDefaultProps.
func IsDefaultPropsDeclaration(node ast.Node) bool {
	name := GetPropertyName(node)
	return name == "defaultProps" || name == "getDefaultProps"
}

// IsDisplayNameDeclaration reports whether node declares displayName.
func IsDisplayNameDeclaration(node ast.Node) bool {
	switch n := node.(type) {
	case *ast.PropertyDefinition:
		return n.Key != nil && NameIs(n.Key, "displayName")
	case *ast.Identifier:
		return n.Name == "displayName"
	case *ast.Literal:
		s, ok := n.Value.(string)
		return ok && s == "displayName"
	}
	if Is(node, "ClassProperty") {
		return NameIs(Child(node, "key"), "displayName")
	}
	return false
}

// IsRequiredPropType reports whether a prop type expression ends with
// .isRequired.
func IsRequiredPropType(node ast.Node) bool {
	m, ok := node.(*ast.MemberExpression)
	return ok && NameIs(m.Property, "isRequired")
}

// GetTypeArguments returns the typeArguments of a node, or its
// typeParameters when it has no typeArguments property.
func GetTypeArguments(node ast.Node) ast.Node {
	if v, ok := node.Prop("typeArguments"); ok {
		n, _ := v.(ast.Node)
		return n
	}
	return Child(node, "typeParameters")
}

// GetSuperTypeArguments returns the superTypeArguments of a class, or its
// superTypeParameters when it has no superTypeArguments property.
func GetSuperTypeArguments(node ast.Node) ast.Node {
	if v, ok := node.Prop("superTypeArguments"); ok {
		n, _ := v.(ast.Node)
		return n
	}
	return Child(node, "superTypeParameters")
}

// IsAnnotatedFunctionPropsDeclaration reports whether the first parameter
// of a function has a type annotation and is a destructuring or is called
// props.
func IsAnnotatedFunctionPropsDeclaration(ctx *linter.RuleContext, node ast.Node) bool {
	params := Children(node, "params")
	if node == nil || len(params) == 0 {
		return false
	}
	typeNode := params[0]
	if a, ok := typeNode.(*ast.AssignmentPattern); ok {
		typeNode = a.Left
	}
	tokens := ctx.SourceCode.GetFirstTokens(typeNode, linter.Count(2))
	isAnnotated := Child(typeNode, "typeAnnotation") != nil
	isDestructuredProps := Is(typeNode, "ObjectPattern")
	isProps := (len(tokens) > 0 && tokens[0].Value == "props") || (len(tokens) > 1 && tokens[1].Value == "props")
	return isAnnotated && (isDestructuredProps || isProps)
}
