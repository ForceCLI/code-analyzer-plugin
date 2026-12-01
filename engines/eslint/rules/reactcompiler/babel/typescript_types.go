package babel

import (
	"fmt"
	"strconv"

	"github.com/octoberswimmer/skyfire/estree/ast"
)

// typeAnnotation converts a TSTypeAnnotation.
func (c *tsConverter) typeAnnotation(n ast.Node) *Node {
	ta := n.(*ast.TSTypeAnnotation)
	out := c.at("TSTypeAnnotation", ta)
	out.Set("typeAnnotation", c.tsType(ta.TypeAnnotation))
	return out
}

func (c *tsConverter) typeArgs(n ast.Node) *Node {
	ti := n.(*ast.TSTypeParameterInstantiation)
	out := c.at("TSTypeParameterInstantiation", ti)
	params := []*Node{}
	for _, p := range ti.Params {
		params = append(params, c.tsType(p))
	}
	out.Set("params", params)
	return out
}

func (c *tsConverter) typeParamDecl(n ast.Node) *Node {
	td := n.(*ast.TSTypeParameterDeclaration)
	out := c.at("TSTypeParameterDeclaration", td)
	params := []*Node{}
	for _, p := range td.Params {
		params = append(params, c.typeParameter(p.(*ast.TSTypeParameter)))
	}
	out.Set("params", params)
	_, end := tsRange(td)
	c.setTrailingComma(out, end)
	return out
}

func (c *tsConverter) typeParameter(p *ast.TSTypeParameter) *Node {
	out := c.at("TSTypeParameter", p)
	if p.In {
		out.Set("in", true)
	}
	if p.Out {
		out.Set("out", true)
	}
	if p.Const {
		out.Set("const", true)
	}
	out.Set("name", p.Name.(*ast.Identifier).Name)
	if p.Constraint != nil {
		out.Set("constraint", c.tsType(p.Constraint))
	}
	if p.Default != nil {
		out.Set("default", c.tsType(p.Default))
	}
	return out
}

// entityName converts the expression of a heritage clause, which Babel
// parses as an entity name: a.b.c becomes nested TSQualifiedNames.
func (c *tsConverter) entityName(n ast.Node) *Node {
	switch e := n.(type) {
	case *ast.MemberExpression:
		start, end := tsRange(e)
		out := c.mk("TSQualifiedName", start, end)
		out.Set("left", c.entityName(e.Object))
		out.Set("right", c.identifier(e.Property))
		return out
	case *ast.TSQualifiedName:
		out := c.at("TSQualifiedName", e)
		out.Set("left", c.entityName(e.Left))
		out.Set("right", c.identifier(e.Right))
		return out
	case *ast.ThisExpression:
		// tsParseEntityName reads this as an identifier.
		out := c.at("Identifier", e)
		out.Loc.IdentifierName = "this"
		out.Set("name", "this")
		return out
	case *ast.Identifier:
		return c.identifier(e)
	}
	return c.expr(n)
}

func (c *tsConverter) heritage(n ast.Node, expression, typeArgs ast.Node) *Node {
	out := c.at("TSExpressionWithTypeArguments", n)
	out.Set("expression", c.entityName(expression))
	if typeArgs != nil {
		out.Set("typeParameters", c.typeArgs(typeArgs))
	}
	return out
}

func (c *tsConverter) signatureParams(params []ast.Node) []*Node {
	out := []*Node{}
	for _, p := range params {
		out = append(out, c.pattern(p, false))
	}
	return out
}

func (c *tsConverter) indexSignature(n *ast.TSIndexSignature) *Node {
	out := c.at("TSIndexSignature", n)
	if n.Static {
		out.Set("static", true)
	}
	if n.Readonly {
		out.Set("readonly", true)
	}
	out.Set("parameters", c.signatureParams(n.Parameters))
	if n.TypeAnnotation != nil {
		out.Set("typeAnnotation", c.typeAnnotation(n.TypeAnnotation))
	}
	return out
}

func (c *tsConverter) typeElement(n ast.Node) *Node {
	switch m := n.(type) {
	case *ast.TSPropertySignature:
		out := c.at("TSPropertySignature", m)
		if m.Readonly {
			out.Set("readonly", true)
		}
		out.Set("key", c.propertyKey(m.Key, m.Computed))
		if !c.isNewKey(m.Key, m.Computed) {
			out.Set("computed", m.Computed)
		}
		if m.Optional {
			out.Set("optional", true)
		}
		if m.TypeAnnotation != nil {
			out.Set("typeAnnotation", c.typeAnnotation(m.TypeAnnotation))
		}
		return out
	case *ast.TSMethodSignature:
		out := c.at("TSMethodSignature", m)
		out.Set("key", c.propertyKey(m.Key, m.Computed))
		if !c.isNewKey(m.Key, m.Computed) {
			out.Set("computed", m.Computed)
		}
		if m.Optional {
			out.Set("optional", true)
		}
		out.Set("kind", m.Kind)
		c.signature(out, m.TypeParameters, m.Params, m.ReturnType)
		return out
	case *ast.TSCallSignatureDeclaration:
		out := c.at("TSCallSignatureDeclaration", m)
		c.signature(out, m.TypeParameters, m.Params, m.ReturnType)
		return out
	case *ast.TSConstructSignatureDeclaration:
		out := c.at("TSConstructSignatureDeclaration", m)
		c.signature(out, m.TypeParameters, m.Params, m.ReturnType)
		return out
	case *ast.TSIndexSignature:
		return c.indexSignature(m)
	}
	panic(fmt.Sprintf("babel: unexpected type element %s", n.Type()))
}

// isNewKey reports whether a type member's key is the keyword new, which
// tsParseTypeMember turns into an identifier without parsing a property
// name, so the member has no computed property.
func (c *tsConverter) isNewKey(key ast.Node, computed bool) bool {
	if computed {
		return false
	}
	start, end := tsRange(key)
	_, ok := key.(*ast.Identifier)
	return ok && c.text(start, end) == "new"
}

// signature sets the typeParameters, parameters and typeAnnotation of a
// signature, which Babel 7 names so instead of params and returnType.
func (c *tsConverter) signature(out *Node, typeParams ast.Node, params []ast.Node, returnType ast.Node) {
	if typeParams != nil {
		out.Set("typeParameters", c.typeParamDecl(typeParams))
	}
	out.Set("parameters", c.signatureParams(params))
	if returnType != nil {
		out.Set("typeAnnotation", c.typeAnnotation(returnType))
	}
}

// tsType converts a type, wrapping it in a TSParenthesizedType for each
// pair of parentheses around it, as Babel does.
func (c *tsConverter) tsType(n ast.Node) *Node {
	out := c.tsTypeBare(n)
	start, end := tsRange(n)
	for _, open := range c.parens(start, end, tsNoGrammar, tsNoGrammar) {
		close := c.nextToken(end)
		p := c.mk("TSParenthesizedType", open, close+1)
		p.Set("typeAnnotation", out)
		out = p
		start, end = open, close+1
	}
	return out
}

func (c *tsConverter) types(list []ast.Node) []*Node {
	out := []*Node{}
	for _, t := range list {
		out = append(out, c.tsType(t))
	}
	return out
}

func (c *tsConverter) tsTypeBare(n ast.Node) *Node {
	switch t := n.(type) {
	case *ast.TSTypeReference:
		out := c.at("TSTypeReference", t)
		out.Set("typeName", c.entityName(t.TypeName))
		if t.TypeArguments != nil {
			out.Set("typeParameters", c.typeArgs(t.TypeArguments))
		}
		return out
	case *ast.TSQualifiedName:
		return c.entityName(t)
	case *ast.TSTypeQuery:
		out := c.at("TSTypeQuery", t)
		if imp, ok := t.ExprName.(*ast.TSImportType); ok {
			out.Set("exprName", c.tsTypeBare(imp))
		} else {
			out.Set("exprName", c.entityName(t.ExprName))
		}
		if t.TypeArguments != nil {
			out.Set("typeParameters", c.typeArgs(t.TypeArguments))
		}
		return out
	case *ast.TSImportType:
		out := c.at("TSImportType", t)
		switch s := t.Source.(type) {
		case *ast.Literal:
			out.Set("argument", c.literal(s))
		case *ast.TSLiteralType:
			out.Set("argument", c.literal(s.Literal.(*ast.Literal)))
		}
		if t.Options != nil {
			out.Set("options", c.expr(t.Options))
		} else {
			out.Set("options", nil)
		}
		if t.Qualifier != nil {
			out.Set("qualifier", c.entityName(t.Qualifier))
		}
		if t.TypeArguments != nil {
			out.Set("typeParameters", c.typeArgs(t.TypeArguments))
		}
		return out
	case *ast.TSFunctionType:
		out := c.at("TSFunctionType", t)
		c.signature(out, t.TypeParameters, t.Params, t.ReturnType)
		return out
	case *ast.TSConstructorType:
		out := c.at("TSConstructorType", t)
		c.signature(out, t.TypeParameters, t.Params, t.ReturnType)
		out.Set("abstract", t.Abstract)
		return out
	case *ast.TSTypeLiteral:
		out := c.at("TSTypeLiteral", t)
		members := []*Node{}
		for _, m := range t.Members {
			members = append(members, c.typeElement(m))
		}
		out.Set("members", members)
		return out
	case *ast.TSArrayType:
		out := c.at("TSArrayType", t)
		out.Set("elementType", c.tsType(t.ElementType))
		return out
	case *ast.TSTupleType:
		out := c.at("TSTupleType", t)
		out.Set("elementTypes", c.types(t.ElementTypes))
		return out
	case *ast.TSOptionalType:
		out := c.at("TSOptionalType", t)
		out.Set("typeAnnotation", c.tsType(t.TypeAnnotation))
		return out
	case *ast.TSRestType:
		out := c.at("TSRestType", t)
		out.Set("typeAnnotation", c.tsType(t.TypeAnnotation))
		return out
	case *ast.TSNamedTupleMember:
		out := c.at("TSNamedTupleMember", t)
		out.Set("optional", t.Optional)
		out.Set("label", c.identifier(t.Label))
		out.Set("elementType", c.tsType(t.ElementType))
		return out
	case *ast.TSUnionType:
		out := c.at("TSUnionType", t)
		out.Set("types", c.types(t.Types))
		return out
	case *ast.TSIntersectionType:
		out := c.at("TSIntersectionType", t)
		out.Set("types", c.types(t.Types))
		return out
	case *ast.TSConditionalType:
		out := c.at("TSConditionalType", t)
		out.Set("checkType", c.tsType(t.CheckType))
		out.Set("extendsType", c.tsType(t.ExtendsType))
		out.Set("trueType", c.tsType(t.TrueType))
		out.Set("falseType", c.tsType(t.FalseType))
		return out
	case *ast.TSInferType:
		out := c.at("TSInferType", t)
		out.Set("typeParameter", c.typeParameter(t.TypeParameter.(*ast.TSTypeParameter)))
		return out
	case *ast.TSTypeOperator:
		out := c.at("TSTypeOperator", t)
		out.Set("operator", t.Operator)
		out.Set("typeAnnotation", c.tsType(t.TypeAnnotation))
		return out
	case *ast.TSIndexedAccessType:
		out := c.at("TSIndexedAccessType", t)
		out.Set("objectType", c.tsType(t.ObjectType))
		out.Set("indexType", c.tsType(t.IndexType))
		return out
	case *ast.TSMappedType:
		return c.mappedType(t)
	case *ast.TSLiteralType:
		out := c.at("TSLiteralType", t)
		switch l := t.Literal.(type) {
		case *ast.Literal:
			out.Set("literal", c.literal(l))
		case *ast.TemplateLiteral:
			out.Set("literal", c.template(l))
		default:
			out.Set("literal", c.expr(l))
		}
		return out
	case *ast.TSTemplateLiteralType:
		out := c.at("TSLiteralType", t)
		lit := c.at("TemplateLiteral", t)
		lit.Set("expressions", c.types(t.Types))
		lit.Set("quasis", c.quasis(t.Quasis))
		out.Set("literal", lit)
		return out
	case *ast.TSTypePredicate:
		out := c.at("TSTypePredicate", t)
		switch p := t.ParameterName.(type) {
		case *ast.Identifier:
			out.Set("parameterName", c.identifier(p))
		default:
			out.Set("parameterName", c.tsTypeBare(p))
		}
		if t.TypeAnnotation != nil {
			ta := t.TypeAnnotation.(*ast.TSTypeAnnotation)
			ann := c.at("TSTypeAnnotation", ta)
			inner := c.tsType(ta.TypeAnnotation)
			ann.Start, ann.End, ann.Loc = inner.Start, inner.End, c.loc(inner.Start, inner.End)
			ann.Set("typeAnnotation", inner)
			out.Set("typeAnnotation", ann)
		} else {
			out.Set("typeAnnotation", nil)
		}
		out.Set("asserts", t.Asserts)
		return out
	case *ast.TSThisType:
		return c.at("TSThisType", t)
	}
	switch typ := n.Type(); typ {
	case "TSAnyKeyword", "TSBigIntKeyword", "TSBooleanKeyword", "TSIntrinsicKeyword", "TSNeverKeyword",
		"TSNullKeyword", "TSNumberKeyword", "TSObjectKeyword", "TSStringKeyword", "TSSymbolKeyword",
		"TSUndefinedKeyword", "TSUnknownKeyword", "TSVoidKeyword":
		return c.at(typ, n)
	}
	panic(fmt.Sprintf("babel: unexpected type %s", n.Type()))
}

func (c *tsConverter) mappedType(t *ast.TSMappedType) *Node {
	out := c.at("TSMappedType", t)
	switch r := t.Readonly.(type) {
	case bool:
		if r {
			out.Set("readonly", true)
		}
	case string:
		out.Set("readonly", r)
	}
	keyStart, _ := tsRange(t.Key)
	_, constraintEnd := tsRange(t.Constraint)
	tp := c.mk("TSTypeParameter", keyStart, constraintEnd)
	tp.Set("name", t.Key.(*ast.Identifier).Name)
	tp.Set("constraint", c.tsType(t.Constraint))
	out.Set("typeParameter", tp)
	if t.NameType != nil {
		out.Set("nameType", c.tsType(t.NameType))
	} else {
		out.Set("nameType", nil)
	}
	switch o := t.Optional.(type) {
	case bool:
		if o {
			out.Set("optional", true)
		}
	case string:
		out.Set("optional", o)
	}
	if t.TypeAnnotation != nil {
		out.Set("typeAnnotation", c.tsType(t.TypeAnnotation))
	}
	return out
}

// tsStatement converts the TypeScript declarations, or returns nil.
func (c *tsConverter) tsStatement(n ast.Node) *Node {
	switch d := n.(type) {
	case *ast.TSTypeAliasDeclaration:
		out := c.at("TSTypeAliasDeclaration", d)
		if d.Declare {
			out.Set("declare", true)
		}
		out.Set("id", c.identifier(d.ID))
		if d.TypeParameters != nil {
			out.Set("typeParameters", c.typeParamDecl(d.TypeParameters))
		}
		out.Set("typeAnnotation", c.tsType(d.TypeAnnotation))
		return out
	case *ast.TSInterfaceDeclaration:
		out := c.at("TSInterfaceDeclaration", d)
		if d.Declare {
			out.Set("declare", true)
		}
		out.Set("id", c.identifier(d.ID))
		if d.TypeParameters != nil {
			out.Set("typeParameters", c.typeParamDecl(d.TypeParameters))
		}
		if len(d.Extends) > 0 {
			ext := []*Node{}
			for _, e := range d.Extends {
				h := e.(*ast.TSInterfaceHeritage)
				ext = append(ext, c.heritage(h, h.Expression, h.TypeArguments))
			}
			out.Set("extends", ext)
		}
		b := d.Body.(*ast.TSInterfaceBody)
		bn := c.at("TSInterfaceBody", b)
		members := []*Node{}
		for _, m := range b.Body {
			members = append(members, c.typeElement(m))
		}
		bn.Set("body", members)
		out.Set("body", bn)
		return out
	case *ast.TSEnumDeclaration:
		out := c.at("TSEnumDeclaration", d)
		if d.Const {
			out.Set("const", true)
		}
		if d.Declare {
			out.Set("declare", true)
		}
		out.Set("id", c.identifier(d.ID))
		members := []*Node{}
		for _, m := range d.Body.(*ast.TSEnumBody).Members {
			m := m.(*ast.TSEnumMember)
			mn := c.at("TSEnumMember", m)
			if lit, ok := m.ID.(*ast.Literal); ok {
				mn.Set("id", c.literal(lit))
			} else {
				mn.Set("id", c.identifier(m.ID))
			}
			if m.Initializer != nil {
				mn.Set("initializer", c.expr(m.Initializer))
			}
			members = append(members, mn)
		}
		out.Set("members", members)
		return out
	case *ast.TSModuleDeclaration:
		return c.moduleDeclaration(d)
	case *ast.TSImportEqualsDeclaration:
		return c.importEquals(d, d, false)
	case *ast.TSExportAssignment:
		c.sawESM = true
		out := c.at("TSExportAssignment", d)
		out.Set("expression", c.expr(d.Expression))
		return out
	case *ast.TSNamespaceExportDeclaration:
		out := c.at("TSNamespaceExportDeclaration", d)
		out.Set("id", c.identifier(d.ID))
		return out
	}
	return nil
}

func (c *tsConverter) importEquals(rangeNode ast.Node, d *ast.TSImportEqualsDeclaration, isExport bool) *Node {
	out := c.at("TSImportEqualsDeclaration", rangeNode)
	out.Set("importKind", tsExportKind(d.ImportKind))
	out.Set("isExport", isExport)
	out.Set("id", c.identifier(d.ID))
	if ext, ok := d.ModuleReference.(*ast.TSExternalModuleReference); ok {
		c.sawESM = true
		en := c.at("TSExternalModuleReference", ext)
		en.Set("expression", c.literal(ext.Expression.(*ast.Literal)))
		out.Set("moduleReference", en)
	} else {
		out.Set("moduleReference", c.entityName(d.ModuleReference))
	}
	return out
}

func (c *tsConverter) moduleDeclaration(d *ast.TSModuleDeclaration) *Node {
	out := c.at("TSModuleDeclaration", d)
	kind := d.Kind
	out.Set("kind", kind)
	if kind == "global" {
		out.Set("global", true)
	}
	if d.Declare {
		out.Set("declare", true)
	}
	_, end := tsRange(d)
	// typescript-estree gives a.b.c as one TSQualifiedName; Babel nests a
	// TSModuleDeclaration for each name after the first.
	var names []ast.Node
	id := d.ID
	for {
		q, ok := id.(*ast.TSQualifiedName)
		if !ok {
			break
		}
		names = append([]ast.Node{q.Right}, names...)
		id = q.Left
	}
	if lit, ok := id.(*ast.Literal); ok {
		out.Set("id", c.literal(lit))
	} else {
		out.Set("id", c.identifier(id))
	}
	var body any
	if d.Body != nil {
		b := d.Body.(*ast.TSModuleBlock)
		bn := c.at("TSModuleBlock", b)
		bn.Set("body", c.statements(b.Body))
		body = bn
	}
	parent := out
	for _, name := range names {
		start, _ := tsRange(name)
		inner := c.mk("TSModuleDeclaration", start, end)
		inner.Set("id", c.identifier(name))
		parent.Set("body", inner)
		parent = inner
	}
	if body != nil {
		parent.Set("body", body)
	}
	return out
}

// tsExpression converts the TypeScript expressions, or returns nil.
func (c *tsConverter) tsExpression(n ast.Node) *Node {
	switch e := n.(type) {
	case *ast.TSAsExpression:
		out := c.at("TSAsExpression", e)
		out.Set("expression", c.expr(e.Expression))
		out.Set("typeAnnotation", c.tsType(e.TypeAnnotation))
		return out
	case *ast.TSSatisfiesExpression:
		out := c.at("TSSatisfiesExpression", e)
		out.Set("expression", c.expr(e.Expression))
		out.Set("typeAnnotation", c.tsType(e.TypeAnnotation))
		return out
	case *ast.TSTypeAssertion:
		out := c.at("TSTypeAssertion", e)
		out.Set("typeAnnotation", c.tsType(e.TypeAnnotation))
		out.Set("expression", c.expr(e.Expression))
		return out
	case *ast.TSNonNullExpression:
		if c.inChain(e) {
			return c.chainPart(e)
		}
		out := c.at("TSNonNullExpression", e)
		out.Set("expression", c.expr(e.Expression))
		return out
	case *ast.TSInstantiationExpression:
		out := c.at("TSInstantiationExpression", e)
		out.Set("expression", c.expr(e.Expression))
		out.Set("typeParameters", c.typeArgs(e.TypeArguments))
		return out
	}
	return nil
}

// jsx converts a JSX element or fragment.
func (c *tsConverter) jsx(n ast.Node) *Node {
	switch e := n.(type) {
	case *ast.JSXElement:
		out := c.at("JSXElement", e)
		o := e.OpeningElement.(*ast.JSXOpeningElement)
		on := c.at("JSXOpeningElement", o)
		on.Set("name", c.jsxName(o.Name))
		attrs := []*Node{}
		for _, a := range o.Attributes {
			attrs = append(attrs, c.jsxAttribute(a))
		}
		on.Set("attributes", attrs)
		on.Set("selfClosing", o.SelfClosing)
		if o.TypeArguments != nil {
			on.Set("typeParameters", c.typeArgs(o.TypeArguments))
		}
		out.Set("openingElement", on)
		if e.ClosingElement != nil {
			cl := e.ClosingElement.(*ast.JSXClosingElement)
			cn := c.at("JSXClosingElement", cl)
			cn.Set("name", c.jsxName(cl.Name))
			out.Set("closingElement", cn)
		} else {
			out.Set("closingElement", nil)
		}
		out.Set("children", c.jsxChildren(e.Children))
		return out
	case *ast.JSXFragment:
		out := c.at("JSXFragment", e)
		out.Set("openingFragment", c.at("JSXOpeningFragment", e.OpeningFragment))
		out.Set("closingFragment", c.at("JSXClosingFragment", e.ClosingFragment))
		out.Set("children", c.jsxChildren(e.Children))
		return out
	}
	panic(fmt.Sprintf("babel: unexpected JSX node %s", n.Type()))
}

func (c *tsConverter) jsxName(n ast.Node) *Node {
	switch e := n.(type) {
	case *ast.JSXIdentifier:
		out := c.at("JSXIdentifier", e)
		out.Set("name", e.Name)
		return out
	case *ast.JSXMemberExpression:
		out := c.at("JSXMemberExpression", e)
		out.Set("object", c.jsxName(e.Object))
		out.Set("property", c.jsxName(e.Property))
		return out
	case *ast.JSXNamespacedName:
		out := c.at("JSXNamespacedName", e)
		out.Set("namespace", c.jsxName(e.Namespace))
		out.Set("name", c.jsxName(e.Name))
		return out
	}
	panic(fmt.Sprintf("babel: unexpected JSX name %s", n.Type()))
}

func (c *tsConverter) jsxAttribute(n ast.Node) *Node {
	switch a := n.(type) {
	case *ast.JSXSpreadAttribute:
		out := c.at("JSXSpreadAttribute", a)
		out.Set("argument", c.expr(a.Argument))
		return out
	case *ast.JSXAttribute:
		out := c.at("JSXAttribute", a)
		out.Set("name", c.jsxName(a.Name))
		switch v := a.Value.(type) {
		case nil:
			out.Set("value", nil)
		case *ast.Literal:
			start, end := tsRange(v)
			raw := c.text(start, end)
			value := c.jsxDecode(start+1, end-1, false)
			sn := c.at("StringLiteral", v)
			sn.Set("extra", NewObject("rawValue", value, "raw", raw))
			sn.Set("value", value)
			out.Set("value", sn)
		default:
			out.Set("value", c.jsxChild(v))
		}
		return out
	}
	panic(fmt.Sprintf("babel: unexpected JSX attribute %s", n.Type()))
}

func (c *tsConverter) jsxChildren(list []ast.Node) []*Node {
	out := []*Node{}
	for _, ch := range list {
		out = append(out, c.jsxChild(ch))
	}
	return out
}

func (c *tsConverter) jsxChild(n ast.Node) *Node {
	switch e := n.(type) {
	case *ast.JSXText:
		start, end := tsRange(e)
		value := c.jsxDecode(start, end, true)
		out := c.at("JSXText", e)
		out.Set("extra", NewObject("rawValue", value, "raw", c.text(start, end)))
		out.Set("value", value)
		return out
	case *ast.JSXExpressionContainer:
		out := c.at("JSXExpressionContainer", e)
		if empty, ok := e.Expression.(*ast.JSXEmptyExpression); ok {
			out.Set("expression", c.at("JSXEmptyExpression", empty))
		} else {
			out.Set("expression", c.expr(e.Expression))
		}
		return out
	case *ast.JSXSpreadChild:
		out := c.at("JSXSpreadChild", e)
		out.Set("expression", c.expr(e.Expression))
		return out
	case *ast.JSXElement, *ast.JSXFragment:
		return c.jsx(e)
	}
	panic(fmt.Sprintf("babel: unexpected JSX child %s", n.Type()))
}

// jsxDecode returns the value of JSX text or of a JSX attribute string
// between two offsets, as @babel/parser's jsxReadToken and jsxReadString
// read it: entities are decoded, and in text \r\n becomes \n.
func (c *tsConverter) jsxDecode(start, end int, text bool) string {
	var out []uint16
	for i := start; i < end; {
		u := c.units[i]
		switch {
		case u == '&':
			decoded, next := c.jsxEntity(i, end)
			out = append(out, decoded...)
			i = next
		case u == '\r' && i+1 < end && c.units[i+1] == '\n':
			if text {
				out = append(out, '\n')
			} else {
				out = append(out, '\r', '\n')
			}
			i += 2
		default:
			out = append(out, u)
			i++
		}
	}
	return string(appendWTF8(nil, out))
}

// jsxEntity reads the entity at pos (an &) and returns its value and the
// offset after it, or & and pos+1 when it is not an entity.
func (c *tsConverter) jsxEntity(pos, end int) ([]uint16, int) {
	p := pos + 1
	if p < end && c.units[p] == '#' {
		p++
		radix := 10
		if p < end && c.units[p] == 'x' {
			radix = 16
			p++
		}
		digitsStart := p
		for p < end && tsIsRadixDigit(c.units[p], radix) {
			p++
		}
		if p > digitsStart && p < end && c.units[p] == ';' {
			v, err := strconv.ParseUint(string(appendWTF8(nil, c.units[digitsStart:p])), radix, 64)
			if err == nil && v <= 0x10FFFF {
				return tsCodePointUnits(rune(v)), p + 1
			}
			// String.fromCodePoint throws for a larger code point.
			if c.fatal == "" {
				c.fatal = "Invalid code point " + strconv.FormatUint(v, 10)
			}
		}
		return []uint16{'&'}, pos + 1
	}
	semi := false
	for count := 0; count < 10 && p < end; count++ {
		if c.units[p] == ';' {
			semi = true
			break
		}
		p++
	}
	if semi {
		name := string(appendWTF8(nil, c.units[pos+1:p]))
		if r, ok := tsJSXEntities[name]; ok {
			return tsCodePointUnits(r), p + 1
		}
	}
	return []uint16{'&'}, pos + 1
}

func tsCodePointUnits(r rune) []uint16 {
	if r >= 0x10000 {
		r -= 0x10000
		return []uint16{uint16(0xD800 + (r >> 10)), uint16(0xDC00 + (r & 0x3FF))}
	}
	return []uint16{uint16(r)}
}

func tsIsRadixDigit(u uint16, radix int) bool {
	if u >= '0' && u <= '9' {
		return true
	}
	if radix == 16 {
		l := u | 0x20
		return l >= 'a' && l <= 'f'
	}
	return false
}
