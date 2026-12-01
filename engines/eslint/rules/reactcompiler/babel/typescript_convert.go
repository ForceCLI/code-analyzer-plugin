package babel

import (
	"fmt"
	"strings"

	"github.com/octoberswimmer/skyfire/estree/ast"
)

const tsNoGrammar = -2

func tsRange(n ast.Node) (int, int) {
	r := n.GetRange()
	return r[0], r[1]
}

// statementList converts the statements of a program or a function body,
// turning the directive prologue into Directive nodes when directives is
// set.
func (c *tsConverter) statementList(stmts []ast.Node, directives bool) ([]*Node, []*Node) {
	body := []*Node{}
	dirs := []*Node{}
	prologue := directives
	for _, s := range stmts {
		if prologue {
			if es, ok := s.(*ast.ExpressionStatement); ok && es.Directive != nil {
				if lit, ok := es.Expression.(*ast.Literal); ok {
					dirs = append(dirs, c.directive(es, lit))
					continue
				}
			}
			prologue = false
		}
		body = append(body, c.statement(s))
	}
	return body, dirs
}

func (c *tsConverter) directive(es *ast.ExpressionStatement, lit *ast.Literal) *Node {
	d := c.at("Directive", es)
	start, end := tsRange(lit)
	v := c.mk("DirectiveLiteral", start, end)
	raw := c.text(start, end)
	val := raw[1 : len(raw)-1]
	expressionValue, _ := lit.Value.(string)
	v.Set("extra", NewObject("rawValue", val, "raw", raw, "expressionValue", expressionValue))
	v.Set("value", val)
	d.Set("value", v)
	return d
}

func (c *tsConverter) statements(stmts []ast.Node) []*Node {
	out := make([]*Node, 0, len(stmts))
	for _, s := range stmts {
		out = append(out, c.statement(s))
	}
	return out
}

func (c *tsConverter) optStatement(n ast.Node) any {
	if n == nil {
		return nil
	}
	return c.statement(n)
}

// block converts a BlockStatement; a function body has directives.
func (c *tsConverter) block(n ast.Node, functionBody bool) *Node {
	b := n.(*ast.BlockStatement)
	out := c.at("BlockStatement", b)
	body, dirs := c.statementList(b.Body, functionBody)
	out.Set("body", body)
	out.Set("directives", dirs)
	return out
}

func (c *tsConverter) statement(n ast.Node) *Node {
	switch n := n.(type) {
	case *ast.ExpressionStatement:
		out := c.at("ExpressionStatement", n)
		out.Set("expression", c.expr(n.Expression))
		return out
	case *ast.BlockStatement:
		return c.block(n, false)
	case *ast.EmptyStatement:
		return c.at("EmptyStatement", n)
	case *ast.DebuggerStatement:
		return c.at("DebuggerStatement", n)
	case *ast.WithStatement:
		out := c.at("WithStatement", n)
		start, _ := tsRange(n)
		out.Set("object", c.exprIn(n.Object, c.nextToken(start+4), tsNoGrammar))
		out.Set("body", c.statement(n.Body))
		return out
	case *ast.ReturnStatement:
		out := c.at("ReturnStatement", n)
		out.Set("argument", c.optExpr(n.Argument))
		return out
	case *ast.LabeledStatement:
		out := c.at("LabeledStatement", n)
		out.Set("body", c.statement(n.Body))
		out.Set("label", c.identifier(n.Label))
		return out
	case *ast.BreakStatement:
		out := c.at("BreakStatement", n)
		out.Set("label", c.optIdentifier(n.Label))
		return out
	case *ast.ContinueStatement:
		out := c.at("ContinueStatement", n)
		out.Set("label", c.optIdentifier(n.Label))
		return out
	case *ast.IfStatement:
		out := c.at("IfStatement", n)
		start, _ := tsRange(n)
		out.Set("test", c.exprIn(n.Test, c.nextToken(start+2), tsNoGrammar))
		out.Set("consequent", c.statement(n.Consequent))
		out.Set("alternate", c.optStatement(n.Alternate))
		return out
	case *ast.SwitchStatement:
		out := c.at("SwitchStatement", n)
		start, _ := tsRange(n)
		out.Set("discriminant", c.exprIn(n.Discriminant, c.nextToken(start+6), tsNoGrammar))
		cases := []*Node{}
		for _, sc := range n.Cases {
			sc := sc.(*ast.SwitchCase)
			cn := c.at("SwitchCase", sc)
			cn.Set("consequent", c.statements(sc.Consequent))
			cn.Set("test", c.optExpr(sc.Test))
			cases = append(cases, cn)
		}
		out.Set("cases", cases)
		return out
	case *ast.ThrowStatement:
		out := c.at("ThrowStatement", n)
		out.Set("argument", c.expr(n.Argument))
		return out
	case *ast.TryStatement:
		out := c.at("TryStatement", n)
		out.Set("block", c.block(n.Block, false))
		if n.Handler != nil {
			h := n.Handler.(*ast.CatchClause)
			hn := c.at("CatchClause", h)
			if h.Param != nil {
				hn.Set("param", c.pattern(h.Param, false))
			} else {
				hn.Set("param", nil)
			}
			hn.Set("body", c.block(h.Body, false))
			out.Set("handler", hn)
		} else {
			out.Set("handler", nil)
		}
		if n.Finalizer != nil {
			out.Set("finalizer", c.block(n.Finalizer, false))
		} else {
			out.Set("finalizer", nil)
		}
		return out
	case *ast.WhileStatement:
		out := c.at("WhileStatement", n)
		start, _ := tsRange(n)
		out.Set("test", c.exprIn(n.Test, c.nextToken(start+5), tsNoGrammar))
		out.Set("body", c.statement(n.Body))
		return out
	case *ast.DoWhileStatement:
		out := c.at("DoWhileStatement", n)
		out.Set("body", c.statement(n.Body))
		_, bodyEnd := tsRange(n.Body)
		while := c.nextToken(bodyEnd)
		out.Set("test", c.exprIn(n.Test, c.nextToken(while+5), tsNoGrammar))
		return out
	case *ast.ForStatement:
		out := c.at("ForStatement", n)
		switch init := n.Init.(type) {
		case nil:
			out.Set("init", nil)
		case *ast.VariableDeclaration:
			out.Set("init", c.statement(init))
		default:
			out.Set("init", c.expr(init))
		}
		out.Set("test", c.optExpr(n.Test))
		out.Set("update", c.optExpr(n.Update))
		out.Set("body", c.statement(n.Body))
		return out
	case *ast.ForInStatement:
		out := c.at("ForInStatement", n)
		out.Set("left", c.forLeft(n.Left))
		out.Set("right", c.expr(n.Right))
		out.Set("body", c.statement(n.Body))
		return out
	case *ast.ForOfStatement:
		out := c.at("ForOfStatement", n)
		if n.Await && c.fnDepth == 0 {
			c.topLevelAwait = true
		}
		out.Set("await", n.Await)
		out.Set("left", c.forLeft(n.Left))
		out.Set("right", c.expr(n.Right))
		out.Set("body", c.statement(n.Body))
		return out
	case *ast.VariableDeclaration:
		if n.Kind == "await using" && c.fnDepth == 0 {
			c.topLevelAwait = true
		}
		out := c.at("VariableDeclaration", n)
		decls := []*Node{}
		for _, d := range n.Declarations {
			d := d.(*ast.VariableDeclarator)
			dn := c.at("VariableDeclarator", d)
			dn.Set("id", c.pattern(d.ID, false))
			if d.Definite {
				dn.Set("definite", true)
			}
			dn.Set("init", c.optExpr(d.Init))
			decls = append(decls, dn)
		}
		if n.Declare {
			out.Set("declare", true)
		}
		out.Set("kind", n.Kind)
		out.Set("declarations", decls)
		return out
	case *ast.FunctionDeclaration:
		return c.function(n, "FunctionDeclaration", n.ID, n.Params, n.Body, n.TypeParameters, n.ReturnType, n.Async, n.Generator, n.Declare)
	case *ast.TSDeclareFunction:
		return c.function(n, "TSDeclareFunction", n.ID, n.Params, nil, n.TypeParameters, n.ReturnType, n.Async, n.Generator, n.Declare)
	case *ast.ClassDeclaration:
		return c.class(n, "ClassDeclaration", n.ID, n.SuperClass, n.SuperTypeArguments, n.TypeParameters, n.Implements, n.Body, n.Abstract, n.Declare)
	case *ast.ImportDeclaration:
		return c.importDeclaration(n)
	case *ast.ExportNamedDeclaration:
		return c.exportNamed(n)
	case *ast.ExportDefaultDeclaration:
		c.sawESM = true
		out := c.at("ExportDefaultDeclaration", n)
		out.Set("exportKind", "value")
		switch d := n.Declaration.(type) {
		case *ast.FunctionDeclaration, *ast.ClassDeclaration, *ast.TSInterfaceDeclaration, *ast.TSDeclareFunction, *ast.TSEnumDeclaration, *ast.TSModuleDeclaration, *ast.TSTypeAliasDeclaration:
			out.Set("declaration", c.statement(d))
		default:
			out.Set("declaration", c.expr(d))
		}
		return out
	case *ast.ExportAllDeclaration:
		c.sawESM = true
		if n.Exported != nil {
			out := c.at("ExportNamedDeclaration", n)
			start, _ := tsRange(n)
			_, expEnd := tsRange(n.Exported)
			spec := c.mk("ExportNamespaceSpecifier", c.nextToken(start+6), expEnd)
			spec.Set("exported", c.moduleExportName(n.Exported))
			out.Set("exportKind", tsExportKind(n.ExportKind))
			out.Set("specifiers", []*Node{spec})
			out.Set("source", c.literal(n.Source.(*ast.Literal)))
			out.Set("attributes", c.attributes(n.Attributes))
			return out
		}
		out := c.at("ExportAllDeclaration", n)
		out.Set("exportKind", tsExportKind(n.ExportKind))
		out.Set("source", c.literal(n.Source.(*ast.Literal)))
		out.Set("attributes", c.attributes(n.Attributes))
		return out
	}
	if out := c.tsStatement(n); out != nil {
		return out
	}
	panic(fmt.Sprintf("babel: unexpected statement %s", n.Type()))
}

func tsExportKind(k string) string {
	if k == "type" {
		return "type"
	}
	return "value"
}

func (c *tsConverter) forLeft(n ast.Node) *Node {
	if d, ok := n.(*ast.VariableDeclaration); ok {
		return c.statement(d)
	}
	return c.pattern(n, true)
}

func (c *tsConverter) attributes(attrs []ast.Node) []*Node {
	out := []*Node{}
	for _, a := range attrs {
		a := a.(*ast.ImportAttribute)
		an := c.at("ImportAttribute", a)
		if id, ok := a.Key.(*ast.Identifier); ok {
			an.Set("key", c.identifier(id))
		} else {
			an.Set("key", c.literal(a.Key.(*ast.Literal)))
		}
		an.Set("value", c.literal(a.Value.(*ast.Literal)))
		out = append(out, an)
	}
	return out
}

func (c *tsConverter) moduleExportName(n ast.Node) *Node {
	if lit, ok := n.(*ast.Literal); ok {
		return c.literal(lit)
	}
	return c.identifier(n)
}

func (c *tsConverter) importDeclaration(n *ast.ImportDeclaration) *Node {
	c.sawESM = true
	out := c.at("ImportDeclaration", n)
	out.Set("importKind", tsExportKind(n.ImportKind))
	if n.Phase != "" {
		out.Set("phase", n.Phase)
	}
	specs := []*Node{}
	for _, s := range n.Specifiers {
		switch s := s.(type) {
		case *ast.ImportDefaultSpecifier:
			sn := c.at("ImportDefaultSpecifier", s)
			sn.Set("local", c.identifier(s.Local))
			specs = append(specs, sn)
		case *ast.ImportNamespaceSpecifier:
			sn := c.at("ImportNamespaceSpecifier", s)
			sn.Set("local", c.identifier(s.Local))
			specs = append(specs, sn)
		case *ast.ImportSpecifier:
			sn := c.at("ImportSpecifier", s)
			sn.Set("imported", c.moduleExportName(s.Imported))
			sn.Set("local", c.identifier(s.Local))
			sn.Set("importKind", tsExportKind(s.ImportKind))
			specs = append(specs, sn)
		}
	}
	out.Set("specifiers", specs)
	out.Set("source", c.literal(n.Source.(*ast.Literal)))
	out.Set("attributes", c.attributes(n.Attributes))
	return out
}

func (c *tsConverter) exportNamed(n *ast.ExportNamedDeclaration) *Node {
	if ie, ok := n.Declaration.(*ast.TSImportEqualsDeclaration); ok {
		return c.importEquals(n, ie, true)
	}
	c.sawESM = true
	out := c.at("ExportNamedDeclaration", n)
	kind := tsExportKind(n.ExportKind)
	if n.Declaration != nil {
		switch d := n.Declaration.(type) {
		case *ast.TSInterfaceDeclaration, *ast.TSTypeAliasDeclaration:
			kind = "type"
		case *ast.VariableDeclaration:
			if d.Declare {
				kind = "type"
			}
		case *ast.TSDeclareFunction:
			if d.Declare {
				kind = "type"
			}
		case *ast.ClassDeclaration:
			if d.Declare {
				kind = "type"
			}
		case *ast.TSEnumDeclaration:
			if d.Declare {
				kind = "type"
			}
		case *ast.TSModuleDeclaration:
			if d.Declare {
				kind = "type"
			}
		}
	}
	out.Set("exportKind", kind)
	specs := []*Node{}
	for _, s := range n.Specifiers {
		s := s.(*ast.ExportSpecifier)
		sn := c.at("ExportSpecifier", s)
		sn.Set("local", c.moduleExportName(s.Local))
		sn.Set("exported", c.moduleExportName(s.Exported))
		sn.Set("exportKind", tsExportKind(s.ExportKind))
		specs = append(specs, sn)
	}
	out.Set("specifiers", specs)
	if n.Source != nil {
		out.Set("source", c.literal(n.Source.(*ast.Literal)))
	} else {
		out.Set("source", nil)
	}
	out.Set("attributes", c.attributes(n.Attributes))
	if n.Declaration != nil {
		out.Set("declaration", c.statement(n.Declaration))
	} else {
		out.Set("declaration", nil)
	}
	return out
}

func (c *tsConverter) optExpr(n ast.Node) any {
	if n == nil {
		return nil
	}
	return c.expr(n)
}

func (c *tsConverter) expr(n ast.Node) *Node {
	return c.exprIn(n, tsNoGrammar, tsNoGrammar)
}

// exprIn converts an expression whose parent wraps it in the parentheses
// at grammarOpen or grammarClose, and records the other parentheses
// around it as Babel does (extra.parenthesized and extra.parenStart).
func (c *tsConverter) exprIn(n ast.Node, grammarOpen, grammarClose int) *Node {
	out := c.expression(n)
	c.markParens(out, n, grammarOpen, grammarClose)
	return out
}

func (c *tsConverter) markParens(out *Node, n ast.Node, grammarOpen, grammarClose int) {
	start, end := tsRange(n)
	opens := c.parens(start, end, grammarOpen, grammarClose)
	if len(opens) == 0 {
		return
	}
	extra := out.Obj("extra")
	if extra == nil {
		extra = &Object{}
		out.Set("extra", extra)
	}
	extra.Set("parenthesized", true)
	extra.Set("parenStart", float64(opens[len(opens)-1]))
}

func (c *tsConverter) expressions(list []ast.Node) []*Node {
	out := make([]*Node, 0, len(list))
	for _, e := range list {
		if e == nil {
			out = append(out, nil)
			continue
		}
		out = append(out, c.expr(e))
	}
	return out
}

// arguments converts the arguments of a call that ends at end. A sole
// argument's parentheses are the call's when the closing one is the last
// character of the call.
func (c *tsConverter) arguments(args []ast.Node, end int) []*Node {
	out := make([]*Node, 0, len(args))
	for _, a := range args {
		if len(args) == 1 {
			out = append(out, c.exprIn(a, tsNoGrammar, end-1))
		} else {
			out = append(out, c.expr(a))
		}
	}
	return out
}

// trailingComma returns the offset of a comma just before the closing
// bracket at end-1, or -1.
func (c *tsConverter) trailingComma(end int) int {
	p := c.prevToken(end - 1)
	if p >= 0 && c.unit(p) == ',' {
		return p
	}
	return -1
}

func (c *tsConverter) setTrailingComma(out *Node, end int) {
	if p := c.trailingComma(end); p >= 0 {
		out.Set("extra", NewObject("trailingComma", float64(p)))
	}
}

func (c *tsConverter) expression(n ast.Node) *Node {
	switch n := n.(type) {
	case *ast.Identifier:
		return c.identifier(n)
	case *ast.Literal:
		return c.literal(n)
	case *ast.ThisExpression:
		return c.at("ThisExpression", n)
	case *ast.Super:
		return c.at("Super", n)
	case *ast.ArrayExpression:
		out := c.at("ArrayExpression", n)
		out.Set("elements", c.expressions(n.Elements))
		_, end := tsRange(n)
		c.setTrailingComma(out, end)
		return out
	case *ast.ObjectExpression:
		out := c.at("ObjectExpression", n)
		props := []*Node{}
		for _, p := range n.Properties {
			props = append(props, c.property(p, false))
		}
		out.Set("properties", props)
		_, end := tsRange(n)
		c.setTrailingComma(out, end)
		return out
	case *ast.FunctionExpression:
		return c.function(n, "FunctionExpression", n.ID, n.Params, n.Body, n.TypeParameters, n.ReturnType, n.Async, n.Generator, false)
	case *ast.ArrowFunctionExpression:
		return c.arrow(n)
	case *ast.ClassExpression:
		return c.class(n, "ClassExpression", n.ID, n.SuperClass, n.SuperTypeArguments, n.TypeParameters, n.Implements, n.Body, n.Abstract, n.Declare)
	case *ast.TemplateLiteral:
		return c.template(n)
	case *ast.TaggedTemplateExpression:
		out := c.at("TaggedTemplateExpression", n)
		out.Set("tag", c.expr(n.Tag))
		if n.TypeArguments != nil {
			out.Set("typeParameters", c.typeArgs(n.TypeArguments))
		}
		out.Set("quasi", c.template(n.Quasi.(*ast.TemplateLiteral)))
		return out
	case *ast.MemberExpression:
		return c.member(n, false)
	case *ast.CallExpression:
		return c.call(n, false)
	case *ast.ChainExpression:
		return c.chain(n.Expression)
	case *ast.NewExpression:
		out := c.at("NewExpression", n)
		out.Set("callee", c.expr(n.Callee))
		_, end := tsRange(n)
		if c.unit(end-1) == ')' {
			out.Set("arguments", c.arguments(n.Arguments, end))
		} else {
			out.Set("arguments", []*Node{})
		}
		if n.TypeArguments != nil {
			out.Set("typeParameters", c.typeArgs(n.TypeArguments))
		}
		return out
	case *ast.ImportExpression:
		out := c.at("CallExpression", n)
		start, end := tsRange(n)
		out.Set("callee", c.mk("Import", start, start+6))
		args := []ast.Node{n.Source}
		if n.Options != nil {
			args = append(args, n.Options)
		}
		out.Set("arguments", c.arguments(args, end))
		if p := c.trailingComma(end); p >= 0 {
			out.Set("extra", NewObject("trailingComma", float64(p)))
		}
		return out
	case *ast.MetaProperty:
		out := c.at("MetaProperty", n)
		meta := n.Meta.(*ast.Identifier)
		if meta.Name == "import" {
			c.sawESM = true
		}
		out.Set("meta", c.identifier(meta))
		out.Set("property", c.identifier(n.Property))
		return out
	case *ast.SequenceExpression:
		out := c.at("SequenceExpression", n)
		out.Set("expressions", c.expressions(n.Expressions))
		return out
	case *ast.UnaryExpression:
		out := c.at("UnaryExpression", n)
		out.Set("operator", n.Operator)
		out.Set("prefix", true)
		out.Set("argument", c.expr(n.Argument))
		return out
	case *ast.UpdateExpression:
		out := c.at("UpdateExpression", n)
		out.Set("operator", n.Operator)
		out.Set("prefix", n.Prefix)
		out.Set("argument", c.assignTarget(n.Argument))
		return out
	case *ast.BinaryExpression:
		out := c.at("BinaryExpression", n)
		if p, ok := n.Left.(*ast.PrivateIdentifier); ok {
			out.Set("left", c.privateName(p))
		} else {
			out.Set("left", c.expr(n.Left))
		}
		out.Set("operator", n.Operator)
		out.Set("right", c.expr(n.Right))
		return out
	case *ast.LogicalExpression:
		out := c.at("LogicalExpression", n)
		out.Set("left", c.expr(n.Left))
		out.Set("operator", n.Operator)
		out.Set("right", c.expr(n.Right))
		return out
	case *ast.AssignmentExpression:
		out := c.at("AssignmentExpression", n)
		out.Set("operator", n.Operator)
		out.Set("left", c.assignTarget(n.Left))
		out.Set("right", c.expr(n.Right))
		return out
	case *ast.ConditionalExpression:
		out := c.at("ConditionalExpression", n)
		out.Set("test", c.expr(n.Test))
		out.Set("consequent", c.expr(n.Consequent))
		out.Set("alternate", c.expr(n.Alternate))
		return out
	case *ast.YieldExpression:
		out := c.at("YieldExpression", n)
		out.Set("delegate", n.Delegate)
		out.Set("argument", c.optExpr(n.Argument))
		return out
	case *ast.AwaitExpression:
		if c.fnDepth == 0 {
			c.topLevelAwait = true
			if c.ambiguousAfterAwait(n) {
				c.ambiguousAwait = true
			} else {
				c.sawESM = true
			}
		}
		out := c.at("AwaitExpression", n)
		out.Set("argument", c.expr(n.Argument))
		return out
	case *ast.SpreadElement:
		out := c.at("SpreadElement", n)
		out.Set("argument", c.expr(n.Argument))
		return out
	case *ast.JSXElement, *ast.JSXFragment:
		return c.jsx(n)
	case *ast.ArrayPattern, *ast.ObjectPattern, *ast.AssignmentPattern, *ast.RestElement:
		return c.pattern(n, true)
	}
	if out := c.tsExpression(n); out != nil {
		return out
	}
	panic(fmt.Sprintf("babel: unexpected expression %s", n.Type()))
}

// ambiguousAfterAwait reports whether the token after a top-level await
// is one for which @babel/parser reads the file again as a script
// (isAmbiguousPrefixOrIdentifier).
func (c *tsConverter) ambiguousAfterAwait(n *ast.AwaitExpression) bool {
	start, _ := tsRange(n)
	p := c.nextToken(start + 5)
	for i := start + 5; i < p; i++ {
		if tsIsLineTerminator(c.units[i]) {
			return true
		}
		if end, ok := c.commentEnd[i]; ok {
			for j := i; j < end; j++ {
				if tsIsLineTerminator(c.units[j]) {
					return true
				}
			}
		}
	}
	switch c.unit(p) {
	case '[', '(', '+', '-', '`', '/':
		return true
	case 'o':
		return c.unit(p+1) == 'f' && !tsIsIdentifierPart(c.unit(p+2))
	}
	return false
}

func tsIsIdentifierPart(u uint16) bool {
	return u == '$' || u == '_' || u >= 'a' && u <= 'z' || u >= 'A' && u <= 'Z' || u >= '0' && u <= '9' || u > 0x7F
}

func (c *tsConverter) identifier(n ast.Node) *Node {
	id := n.(*ast.Identifier)
	out := c.at("Identifier", id)
	out.Loc.IdentifierName = id.Name
	out.Set("name", id.Name)
	if id.Optional {
		out.Set("optional", true)
	}
	if id.TypeAnnotation != nil {
		out.Set("typeAnnotation", c.typeAnnotation(id.TypeAnnotation))
	}
	return out
}

func (c *tsConverter) optIdentifier(n ast.Node) any {
	if n == nil {
		return nil
	}
	return c.identifier(n)
}

func (c *tsConverter) privateName(p *ast.PrivateIdentifier) *Node {
	start, end := tsRange(p)
	out := c.mk("PrivateName", start, end)
	id := c.mk("Identifier", start+1, end)
	id.Loc.IdentifierName = p.Name
	id.Set("name", p.Name)
	out.Set("id", id)
	return out
}

func (c *tsConverter) literal(n *ast.Literal) *Node {
	start, end := tsRange(n)
	raw := c.text(start, end)
	switch {
	case n.Regex != nil:
		out := c.at("RegExpLiteral", n)
		out.Set("extra", NewObject("raw", raw))
		out.Set("pattern", n.Regex.Pattern)
		out.Set("flags", n.Regex.Flags)
		return out
	case n.Bigint != "":
		out := c.at("BigIntLiteral", n)
		value := strings.NewReplacer("_", "", "n", "").Replace(raw)
		out.Set("extra", NewObject("rawValue", value, "raw", raw))
		out.Set("value", value)
		return out
	}
	switch v := n.Value.(type) {
	case string:
		out := c.at("StringLiteral", n)
		out.Set("extra", NewObject("rawValue", v, "raw", raw))
		out.Set("value", v)
		return out
	case float64:
		out := c.at("NumericLiteral", n)
		out.Set("extra", NewObject("rawValue", v, "raw", raw))
		out.Set("value", v)
		return out
	case bool:
		out := c.at("BooleanLiteral", n)
		out.Set("value", v)
		return out
	case nil:
		return c.at("NullLiteral", n)
	}
	panic(fmt.Sprintf("babel: unexpected literal %T", n.Value))
}

func (c *tsConverter) template(n *ast.TemplateLiteral) *Node {
	out := c.at("TemplateLiteral", n)
	exprs := []*Node{}
	for _, e := range n.Expressions {
		exprs = append(exprs, c.expr(e))
	}
	out.Set("expressions", exprs)
	out.Set("quasis", c.quasis(n.Quasis))
	return out
}

// quasis converts template elements. Babel's element excludes the
// delimiters (` and ${ or }) that typescript-estree's includes, and its raw
// value has line terminators \r\n and \r normalised to \n.
func (c *tsConverter) quasis(list []ast.Node) []*Node {
	out := []*Node{}
	for _, q := range list {
		q := q.(*ast.TemplateElement)
		start, end := tsRange(q)
		start++
		if q.Tail {
			end--
		} else {
			end -= 2
		}
		qn := c.mk("TemplateElement", start, end)
		raw := strings.ReplaceAll(strings.ReplaceAll(c.text(start, end), "\r\n", "\n"), "\r", "\n")
		var cooked any
		if q.Value.Cooked != nil {
			cooked = *q.Value.Cooked
		}
		qn.Set("value", NewObject("raw", raw, "cooked", cooked))
		qn.Set("tail", q.Tail)
		out = append(out, qn)
	}
	return out
}

func (c *tsConverter) member(n *ast.MemberExpression, optional bool) *Node {
	typ := "MemberExpression"
	if optional {
		typ = "OptionalMemberExpression"
	}
	out := c.at(typ, n)
	if optional {
		out.Set("object", c.chainPart(n.Object))
	} else {
		out.Set("object", c.expr(n.Object))
	}
	out.Set("computed", n.Computed)
	if p, ok := n.Property.(*ast.PrivateIdentifier); ok {
		out.Set("property", c.privateName(p))
	} else if n.Computed {
		out.Set("property", c.expr(n.Property))
	} else {
		out.Set("property", c.identifier(n.Property))
	}
	if optional {
		out.Set("optional", n.Optional)
	}
	return out
}

func (c *tsConverter) call(n *ast.CallExpression, optional bool) *Node {
	typ := "CallExpression"
	if optional {
		typ = "OptionalCallExpression"
	}
	out := c.at(typ, n)
	if optional {
		out.Set("callee", c.chainPart(n.Callee))
	} else {
		out.Set("callee", c.expr(n.Callee))
	}
	_, end := tsRange(n)
	out.Set("arguments", c.arguments(n.Arguments, end))
	if optional {
		out.Set("optional", n.Optional)
	}
	if n.TypeArguments != nil {
		out.Set("typeParameters", c.typeArgs(n.TypeArguments))
	}
	// Babel records the trailing comma of a call's arguments except for an
	// optional call and a call with type arguments, whose arguments the
	// TypeScript plugin parses without it.
	if !n.Optional && n.TypeArguments == nil {
		if p := c.trailingComma(end); p >= 0 {
			out.Set("extra", NewObject("trailingComma", float64(p)))
		}
	}
	return out
}

// chain converts the expression of a ChainExpression: the member and call
// expressions along its object and callee path are Babel's optional ones.
func (c *tsConverter) chain(n ast.Node) *Node {
	return c.chainPart(n)
}

func (c *tsConverter) chainPart(n ast.Node) *Node {
	if !c.inChain(n) {
		return c.expr(n)
	}
	var out *Node
	switch e := n.(type) {
	case *ast.MemberExpression:
		out = c.member(e, true)
	case *ast.CallExpression:
		out = c.call(e, true)
	case *ast.TSNonNullExpression:
		out = c.at("TSNonNullExpression", e)
		out.Set("expression", c.chainPart(e.Expression))
	}
	if out == nil {
		return c.expr(n)
	}
	return out
}

// inChain reports whether a node is part of an optional chain: a member
// or call expression, or a non-null assertion of one, with an optional
// link at or below it. Parentheses end a chain; typescript-estree puts a
// ChainExpression inside them.
func (c *tsConverter) inChain(n ast.Node) bool {
	for {
		switch e := n.(type) {
		case *ast.MemberExpression:
			if e.Optional {
				return true
			}
			n = e.Object
		case *ast.CallExpression:
			if e.Optional {
				return true
			}
			n = e.Callee
		case *ast.TSNonNullExpression:
			n = e.Expression
		default:
			return false
		}
	}
}

// assignTarget converts the left side of an assignment or the argument of
// an update expression, which Babel parses as an expression.
func (c *tsConverter) assignTarget(n ast.Node) *Node {
	out := c.pattern(n, true)
	c.markParens(out, n, tsNoGrammar, tsNoGrammar)
	return out
}

// pattern converts a binding or assignment pattern. fromExpression is set
// for patterns that Babel parses as expressions and converts (assignment
// targets, arrow parameters), which keep the extra properties of
// expressions.
func (c *tsConverter) pattern(n ast.Node, fromExpression bool) *Node {
	switch n := n.(type) {
	case *ast.Identifier:
		return c.identifier(n)
	case *ast.ArrayPattern:
		out := c.at("ArrayPattern", n)
		elems := []*Node{}
		for _, e := range n.Elements {
			if e == nil {
				elems = append(elems, nil)
				continue
			}
			en := c.pattern(e, fromExpression)
			if fromExpression {
				c.markParens(en, e, tsNoGrammar, tsNoGrammar)
			}
			elems = append(elems, en)
		}
		out.Set("elements", elems)
		if n.Optional {
			out.Set("optional", true)
		}
		if n.TypeAnnotation != nil {
			out.Set("typeAnnotation", c.typeAnnotation(n.TypeAnnotation))
		}
		if fromExpression {
			_, end := tsRange(n)
			if n.TypeAnnotation != nil {
				end, _ = tsRange(n.TypeAnnotation)
				end = c.prevToken(end) + 1
			}
			c.setTrailingComma(out, end)
		}
		return out
	case *ast.ObjectPattern:
		out := c.at("ObjectPattern", n)
		props := []*Node{}
		for _, p := range n.Properties {
			props = append(props, c.property(p, true))
		}
		out.Set("properties", props)
		if n.Optional {
			out.Set("optional", true)
		}
		if n.TypeAnnotation != nil {
			out.Set("typeAnnotation", c.typeAnnotation(n.TypeAnnotation))
		}
		_, end := tsRange(n)
		if n.TypeAnnotation != nil {
			end, _ = tsRange(n.TypeAnnotation)
			end = c.prevToken(end) + 1
		}
		c.setTrailingComma(out, end)
		return out
	case *ast.AssignmentPattern:
		out := c.at("AssignmentPattern", n)
		left := c.pattern(n.Left, fromExpression)
		if fromExpression {
			c.markParens(left, n.Left, tsNoGrammar, tsNoGrammar)
		}
		out.Set("left", left)
		out.Set("right", c.expr(n.Right))
		if n.Optional {
			out.Set("optional", true)
		}
		if n.TypeAnnotation != nil {
			out.Set("typeAnnotation", c.typeAnnotation(n.TypeAnnotation))
		}
		return out
	case *ast.RestElement:
		out := c.at("RestElement", n)
		arg := c.pattern(n.Argument, fromExpression)
		if fromExpression {
			c.markParens(arg, n.Argument, tsNoGrammar, tsNoGrammar)
		}
		out.Set("argument", arg)
		if n.Optional {
			out.Set("optional", true)
		}
		if n.TypeAnnotation != nil {
			out.Set("typeAnnotation", c.typeAnnotation(n.TypeAnnotation))
		}
		return out
	case *ast.TSParameterProperty:
		out := c.at("TSParameterProperty", n)
		if n.Accessibility != "" {
			out.Set("accessibility", n.Accessibility)
		}
		if n.Readonly {
			out.Set("readonly", true)
		}
		if n.Override {
			out.Set("override", true)
		}
		out.Set("parameter", c.pattern(n.Parameter, false))
		return out
	}
	return c.expression(n)
}

// property converts a Property of an object expression or pattern, or a
// RestElement or SpreadElement among them.
func (c *tsConverter) property(n ast.Node, isPattern bool) *Node {
	switch p := n.(type) {
	case *ast.SpreadElement:
		return c.expression(p)
	case *ast.RestElement:
		return c.pattern(p, true)
	}
	p := n.(*ast.Property)
	if p.Method || p.Kind == "get" || p.Kind == "set" {
		fn := p.Value.(*ast.FunctionExpression)
		out := c.at("ObjectMethod", p)
		kind := p.Kind
		if kind == "init" {
			kind = "method"
		}
		out.Set("method", kind == "method")
		out.Set("key", c.propertyKey(p.Key, p.Computed))
		out.Set("computed", p.Computed)
		out.Set("kind", kind)
		c.functionParts(out, nil, fn.Params, fn.Body, fn.TypeParameters, fn.ReturnType, fn.Async, fn.Generator)
		return out
	}
	out := c.at("ObjectProperty", p)
	out.Set("method", false)
	out.Set("key", c.propertyKey(p.Key, p.Computed))
	out.Set("computed", p.Computed)
	out.Set("shorthand", p.Shorthand)
	if isPattern {
		value := c.pattern(p.Value, true)
		c.markParens(value, p.Value, tsNoGrammar, tsNoGrammar)
		out.Set("value", value)
	} else {
		out.Set("value", c.expr(p.Value))
	}
	if p.Shorthand {
		out.Set("extra", NewObject("shorthand", true))
	}
	return out
}

func (c *tsConverter) propertyKey(n ast.Node, computed bool) *Node {
	if computed {
		return c.expr(n)
	}
	switch k := n.(type) {
	case *ast.Identifier:
		return c.identifier(k)
	case *ast.Literal:
		return c.literal(k)
	case *ast.PrivateIdentifier:
		return c.privateName(k)
	}
	return c.expr(n)
}

// function converts a function declaration or expression.
func (c *tsConverter) function(n ast.Node, typ string, id ast.Node, params []ast.Node, body ast.Node, typeParams, returnType ast.Node, async, generator, declare bool) *Node {
	out := c.at(typ, n)
	if typ == "TSDeclareFunction" && declare {
		// typescript-estree's range starts at "declare", as Babel's does.
		out.Set("declare", true)
	}
	c.functionParts(out, id, params, body, typeParams, returnType, async, generator)
	if typ != "TSDeclareFunction" && declare {
		out.Set("declare", true)
	}
	return out
}

// functionParts sets id, generator, async, params, body, typeParameters
// and returnType.
func (c *tsConverter) functionParts(out *Node, id ast.Node, params []ast.Node, body ast.Node, typeParams, returnType ast.Node, async, generator bool) {
	if out.Type != "ObjectMethod" && out.Type != "ClassMethod" && out.Type != "ClassPrivateMethod" && out.Type != "TSDeclareMethod" {
		out.Set("id", c.optIdentifier(id))
	} else {
		out.Set("id", nil)
	}
	out.Set("generator", generator)
	out.Set("async", async)
	if typeParams != nil {
		out.Set("typeParameters", c.typeParamDecl(typeParams))
	}
	c.fnDepth++
	out.Set("params", c.params(params))
	if returnType != nil {
		out.Set("returnType", c.typeAnnotation(returnType))
	}
	if body != nil {
		out.Set("body", c.block(body, true))
	}
	c.fnDepth--
}

func (c *tsConverter) params(params []ast.Node) []*Node {
	out := []*Node{}
	for _, p := range params {
		out = append(out, c.pattern(p, false))
	}
	return out
}

func (c *tsConverter) arrow(n *ast.ArrowFunctionExpression) *Node {
	out := c.at("ArrowFunctionExpression", n)
	out.Set("id", nil)
	out.Set("generator", false)
	out.Set("async", n.Async)
	c.fnDepth++
	if n.ReturnType != nil {
		out.Set("returnType", c.typeAnnotation(n.ReturnType))
	}
	params := []*Node{}
	for _, p := range n.Params {
		params = append(params, c.pattern(p, true))
	}
	out.Set("params", params)
	if b, ok := n.Body.(*ast.BlockStatement); ok {
		out.Set("body", c.block(b, true))
	} else {
		out.Set("body", c.expr(n.Body))
	}
	c.fnDepth--
	if n.TypeParameters != nil {
		out.Set("typeParameters", c.typeParamDecl(n.TypeParameters))
	}
	return out
}

// class converts a class declaration or expression.
func (c *tsConverter) class(n ast.Node, typ string, id, superClass, superTypeArgs, typeParams ast.Node, implements []ast.Node, body ast.Node, abstract, declare bool) *Node {
	out := c.at(typ, n)
	if abstract {
		out.Set("abstract", true)
	}
	if declare {
		out.Set("declare", true)
	}
	// The TypeScript plugin's parseClassId returns without setting id
	// when a class without a name is followed by implements.
	if id != nil || superClass != nil || len(implements) == 0 {
		out.Set("id", c.optIdentifier(id))
	}
	if typeParams != nil {
		out.Set("typeParameters", c.typeParamDecl(typeParams))
	}
	if superClass != nil {
		out.Set("superClass", c.expr(superClass))
	} else {
		out.Set("superClass", nil)
	}
	if superTypeArgs != nil {
		out.Set("superTypeParameters", c.typeArgs(superTypeArgs))
	}
	if len(implements) > 0 {
		impls := []*Node{}
		for _, i := range implements {
			i := i.(*ast.TSClassImplements)
			impls = append(impls, c.heritage(i, i.Expression, i.TypeArguments))
		}
		out.Set("implements", impls)
	}
	b := body.(*ast.ClassBody)
	bn := c.at("ClassBody", b)
	members := []*Node{}
	for _, m := range b.Body {
		members = append(members, c.classMember(m))
	}
	bn.Set("body", members)
	out.Set("body", bn)
	return out
}

func (c *tsConverter) classMember(n ast.Node) *Node {
	switch m := n.(type) {
	case *ast.MethodDefinition:
		return c.method(m, m.Key, m.Value, m.Kind, m.Computed, m.Static, m.Accessibility, m.Override, m.Optional, false)
	case *ast.TSAbstractMethodDefinition:
		return c.method(m, m.Key, m.Value, m.Kind, m.Computed, m.Static, m.Accessibility, m.Override, m.Optional, true)
	case *ast.PropertyDefinition:
		return c.classProperty(m, m.Key, m.Value, m.TypeAnnotation, m.Computed, m.Static, m.Declare, m.Readonly, m.Optional, m.Definite, m.Override, m.Accessibility, false)
	case *ast.TSAbstractPropertyDefinition:
		return c.classProperty(m, m.Key, m.Value, m.TypeAnnotation, m.Computed, m.Static, m.Declare, m.Readonly, m.Optional, m.Definite, m.Override, m.Accessibility, true)
	case *ast.StaticBlock:
		out := c.at("StaticBlock", m)
		c.fnDepth++
		out.Set("body", c.statements(m.Body))
		c.fnDepth--
		return out
	case *ast.TSIndexSignature:
		return c.indexSignature(m)
	}
	panic(fmt.Sprintf("babel: unexpected class member %s", n.Type()))
}

func (c *tsConverter) setModifiers(out *Node, accessibility string, declare, override, abstract, readonly bool) {
	if accessibility != "" {
		out.Set("accessibility", accessibility)
	}
	if declare {
		out.Set("declare", true)
	}
	if override {
		out.Set("override", true)
	}
	if abstract {
		out.Set("abstract", true)
	}
	if readonly {
		out.Set("readonly", true)
	}
}

func (c *tsConverter) method(n ast.Node, key, value ast.Node, kind string, computed, static bool, accessibility string, override, optional, abstract bool) *Node {
	var typ string
	var params []ast.Node
	var body, typeParams, returnType ast.Node
	var async, generator bool
	switch f := value.(type) {
	case *ast.FunctionExpression:
		typ = "ClassMethod"
		params, body, typeParams, returnType, async, generator = f.Params, f.Body, f.TypeParameters, f.ReturnType, f.Async, f.Generator
	case *ast.TSEmptyBodyFunctionExpression:
		typ = "TSDeclareMethod"
		params, typeParams, returnType, async, generator = f.Params, f.TypeParameters, f.ReturnType, f.Async, f.Generator
	}
	_, private := key.(*ast.PrivateIdentifier)
	if private && typ == "ClassMethod" {
		typ = "ClassPrivateMethod"
	}
	out := c.at(typ, n)
	c.setModifiers(out, accessibility, false, override, abstract, false)
	out.Set("static", static)
	out.Set("key", c.propertyKey(key, computed))
	// Babel sets computed when it parses a property name. A private name
	// does not set it, so a private method has computed only when get, set
	// or async came first and was parsed as a name.
	if !private || kind == "get" || kind == "set" || async {
		out.Set("computed", computed)
	}
	out.Set("kind", kind)
	if optional {
		out.Set("optional", true)
	}
	c.functionParts(out, nil, params, body, typeParams, returnType, async, generator)
	return out
}

func (c *tsConverter) classProperty(n ast.Node, key, value, typeAnnotation ast.Node, computed, static, declare, readonly, optional, definite, override bool, accessibility string, abstract bool) *Node {
	_, private := key.(*ast.PrivateIdentifier)
	typ := "ClassProperty"
	if private {
		typ = "ClassPrivateProperty"
	}
	out := c.at(typ, n)
	c.setModifiers(out, accessibility, declare, override, abstract, readonly)
	out.Set("static", static)
	out.Set("key", c.propertyKey(key, computed))
	if !private {
		out.Set("computed", computed)
	}
	if optional {
		out.Set("optional", true)
	}
	if definite {
		out.Set("definite", true)
	}
	if typeAnnotation != nil {
		out.Set("typeAnnotation", c.typeAnnotation(typeAnnotation))
	}
	c.fnDepth++
	out.Set("value", c.optExpr(value))
	c.fnDepth--
	return out
}
