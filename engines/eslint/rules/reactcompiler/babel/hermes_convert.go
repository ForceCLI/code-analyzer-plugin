package babel

import (
	"fmt"
	"math/big"
	"sort"
	"strings"

	"github.com/octoberswimmer/skyfire/estree/ast"
)

// hermesConv converts skyfire's ESTree (FlavorBabel) to the AST that
// hermes-parser gives with babel: true. hermes-parser makes that AST in
// three steps (dist/HermesToESTreeAdapter.js, dist/estree/*.js,
// dist/babel/TransformESTreeToBabel.js); the comments below name the step
// that decides each property.
type hermesConv struct {
	tokens   []ast.Token
	comments []ast.Comment
	src      *sourceText
	lines    *hermesLines
	filename string
}

func newHermesConv(source, filename string) *hermesConv {
	src := newSourceText(source)
	return &hermesConv{src: src, lines: newHermesLines(src.units), filename: filename}
}

// loc returns the location of a UTF-16 range.
func (c *hermesConv) loc(start, end int) *SourceLocation {
	return &SourceLocation{Start: c.lines.position(start), End: c.lines.position(end)}
}

// make returns a node of the given type at a UTF-16 range.
func (c *hermesConv) make(typ string, start, end int) *Node {
	return &Node{Type: typ, Start: start, End: end, HasOffsets: true, Loc: c.loc(start, end)}
}

// at returns a node of the given type at the range of an ESTree node.
func (c *hermesConv) at(typ string, n ast.Node) *Node {
	r := n.GetRange()
	return c.make(typ, r[0], r[1])
}

func (c *hermesConv) raw(n ast.Node) string {
	r := n.GetRange()
	return c.src.slice(r[0], r[1])
}

// file converts the Program. shebang is the #! line of the source, if any.
func (c *hermesConv) file(p *ast.Program, shebang string) *Node {
	c.tokens = p.Tokens
	c.comments = p.Comments
	var comments []*Node
	for i, cm := range p.Comments {
		if i == 0 && shebang != "" && cm.Range[0] == 0 {
			continue
		}
		typ := "CommentBlock"
		if cm.Type != "Block" {
			typ = "CommentLine"
		}
		n := c.make(typ, cm.Range[0], cm.Range[1])
		n.Props = []Prop{{"value", cm.Value}}
		comments = append(comments, n)
	}
	// hermes's Program ends at its last statement, or at the end of the
	// source when it has none; mapProgram extends it to the end of the last
	// comment.
	end := len(c.src.units)
	if len(p.Body) > 0 {
		end = p.Body[len(p.Body)-1].GetRange()[1]
	}
	if len(comments) > 0 && comments[len(comments)-1].End > end {
		end = comments[len(comments)-1].End
	}
	loc := &SourceLocation{Start: Position{Line: 1}, End: c.lines.position(end)}
	directives, body := c.directivesAndBody(p.Body)
	program := &Node{Type: "Program", Start: 0, End: end, HasOffsets: true, Loc: loc}
	var interpreter any
	if shebang != "" {
		// The interpreter directive keeps the location of hermes's ESTree,
		// whose source is the sourceFilename option: TransformESTreeToBabel
		// does not visit it.
		var filename any
		if c.filename != "" {
			filename = c.filename
		}
		n16 := UTF16Length(shebang)
		pos := c.lines.position(n16)
		interpreter = &Node{Type: "InterpreterDirective", Props: []Prop{
			{"loc", NewObject("source", filename, "start", NewObject("line", float64(1), "column", float64(0)),
				"end", NewObject("line", float64(pos.Line), "column", float64(pos.Column)))},
			{"value", shebang[2:]},
			{"range", []any{float64(0), float64(n16)}},
		}}
	}
	program.Props = []Prop{
		{"body", body},
		{"directives", directives},
		{"sourceType", "module"},
		{"interpreter", interpreter},
	}
	fileLoc := *loc
	file := &Node{Type: "File", Start: 0, End: end, HasOffsets: true, Loc: &fileLoc}
	if comments == nil {
		comments = []*Node{}
	}
	file.Props = []Prop{{"program", program}, {"comments", comments}}
	return file
}

// directivesAndBody splits the directive prologue from a list of
// statements (mapNodeWithDirectives). hermes-parser does not make a string
// a directive when it has an escape sequence, or when it ends by automatic
// semicolon insertion at a line break that is only inside a comment and
// another statement follows; such a string ends the prologue.
func (c *hermesConv) directivesAndBody(stmts []ast.Node) ([]*Node, []*Node) {
	directives := []*Node{}
	i := 0
	for ; i < len(stmts); i++ {
		es, ok := stmts[i].(*ast.ExpressionStatement)
		if !ok || es.Directive == nil || strings.Contains(c.raw(es.Expression), "\\") {
			break
		}
		if i+1 < len(stmts) && !c.lineBreakBefore(stmts[i+1].GetRange()[0], es.GetRange()[1]) && !strings.HasSuffix(c.raw(es), ";") {
			break
		}
		lit := c.at("DirectiveLiteral", es.Expression)
		raw := ""
		if _, ok := es.Expression.(*ast.Literal); ok {
			raw = c.raw(es.Expression)
		}
		lit.Props = []Prop{
			{"value", *es.Directive},
			{"extra", NewObject("rawValue", *es.Directive, "raw", raw)},
		}
		d := c.at("Directive", es)
		d.Props = []Prop{{"value", lit}}
		directives = append(directives, d)
	}
	body := make([]*Node, 0, len(stmts)-i)
	for _, s := range stmts[i:] {
		body = append(body, c.node(s))
	}
	return directives, body
}

// lineBreakBefore reports whether the source between from and to has a line
// terminator outside comments.
func (c *hermesConv) lineBreakBefore(to, from int) bool {
	for i := from; i < to; i++ {
		switch c.src.units[i] {
		case '\n', '\r', 0x2028, 0x2029:
			if !c.inComment(i) {
				return true
			}
		}
	}
	return false
}

func (c *hermesConv) inComment(offset int) bool {
	i := sort.Search(len(c.comments), func(i int) bool { return c.comments[i].Range[1] > offset })
	return i < len(c.comments) && c.comments[i].Range[0] <= offset
}

func (c *hermesConv) nodes(list []ast.Node) []*Node {
	out := make([]*Node, len(list))
	for i, n := range list {
		if n != nil {
			out[i] = c.node(n)
		}
	}
	return out
}

// opt converts a child that may be absent, as a property value.
func (c *hermesConv) opt(n ast.Node) any {
	if n == nil {
		return nil
	}
	return c.node(n)
}

func (c *hermesConv) node(n ast.Node) *Node {
	switch n := n.(type) {
	case *ast.Identifier:
		out := c.at("Identifier", n)
		out.Loc.IdentifierName = n.Name
		out.Props = []Prop{{"name", n.Name}}
		return out
	case *ast.Literal:
		return c.literal(n)
	case *ast.ExpressionStatement:
		out := c.at("ExpressionStatement", n)
		out.Props = []Prop{{"expression", c.node(n.Expression)}}
		return out
	case *ast.BlockStatement:
		out := c.at("BlockStatement", n)
		directives, body := c.directivesAndBody(n.Body)
		out.Props = []Prop{{"body", body}, {"directives", directives}}
		return out
	case *ast.StaticBlock:
		panic(fmt.Sprintf("hermes: unexpected %s", n.Type()))
	case *ast.EmptyStatement, *ast.DebuggerStatement, *ast.ThisExpression, *ast.Super,
		*ast.JSXEmptyExpression, *ast.JSXOpeningFragment, *ast.JSXClosingFragment:
		return c.at(n.Type(), n)
	case *ast.VariableDeclaration:
		declarations := c.nodes(n.Declarations)
		r := n.GetRange()
		end := r[1]
		if len(declarations) > 0 && declarations[len(declarations)-1].End > end {
			end = declarations[len(declarations)-1].End
		}
		out := c.make("VariableDeclaration", r[0], end)
		out.Props = []Prop{{"kind", n.Kind}, {"declarations", declarations}}
		return out
	case *ast.VariableDeclarator:
		out := c.at("VariableDeclarator", n)
		out.Props = []Prop{{"init", c.opt(n.Init)}, {"id", c.node(n.ID)}}
		return out
	case *ast.ReturnStatement:
		return c.simple(n, "argument", n.Argument)
	case *ast.ThrowStatement:
		return c.simple(n, "argument", n.Argument)
	case *ast.BreakStatement:
		return c.simple(n, "label", n.Label)
	case *ast.ContinueStatement:
		return c.simple(n, "label", n.Label)
	case *ast.IfStatement:
		out := c.at("IfStatement", n)
		out.Props = []Prop{{"test", c.node(n.Test)}, {"consequent", c.node(n.Consequent)}, {"alternate", c.opt(n.Alternate)}}
		return out
	case *ast.LabeledStatement:
		out := c.at("LabeledStatement", n)
		out.Props = []Prop{{"label", c.node(n.Label)}, {"body", c.node(n.Body)}}
		return out
	case *ast.WhileStatement:
		out := c.at("WhileStatement", n)
		out.Props = []Prop{{"test", c.node(n.Test)}, {"body", c.node(n.Body)}}
		return out
	case *ast.DoWhileStatement:
		out := c.at("DoWhileStatement", n)
		out.Props = []Prop{{"body", c.node(n.Body)}, {"test", c.node(n.Test)}}
		return out
	case *ast.ForStatement:
		out := c.at("ForStatement", n)
		out.Props = []Prop{{"init", c.opt(n.Init)}, {"test", c.opt(n.Test)}, {"update", c.opt(n.Update)}, {"body", c.node(n.Body)}}
		return out
	case *ast.ForInStatement:
		out := c.at("ForInStatement", n)
		out.Props = []Prop{{"left", c.node(n.Left)}, {"right", c.node(n.Right)}, {"body", c.node(n.Body)}}
		return out
	case *ast.ForOfStatement:
		out := c.at("ForOfStatement", n)
		out.Props = []Prop{{"left", c.node(n.Left)}, {"right", c.node(n.Right)}, {"body", c.node(n.Body)}, {"await", n.Await}}
		return out
	case *ast.TryStatement:
		out := c.at("TryStatement", n)
		out.Props = []Prop{{"block", c.node(n.Block)}, {"handler", c.opt(n.Handler)}, {"finalizer", c.opt(n.Finalizer)}}
		return out
	case *ast.CatchClause:
		out := c.at("CatchClause", n)
		out.Props = []Prop{{"param", c.opt(n.Param)}, {"body", c.node(n.Body)}}
		return out
	case *ast.SwitchStatement:
		out := c.at("SwitchStatement", n)
		out.Props = []Prop{{"discriminant", c.node(n.Discriminant)}, {"cases", c.nodes(n.Cases)}}
		return out
	case *ast.SwitchCase:
		out := c.at("SwitchCase", n)
		out.Props = []Prop{{"test", c.opt(n.Test)}, {"consequent", c.nodes(n.Consequent)}}
		return out
	case *ast.WithStatement:
		out := c.at("WithStatement", n)
		out.Props = []Prop{{"object", c.node(n.Object)}, {"body", c.node(n.Body)}}
		return out
	case *ast.FunctionDeclaration:
		out := c.at("FunctionDeclaration", n)
		out.Props = []Prop{{"id", c.opt(n.ID)}, {"params", c.nodes(n.Params)}, {"body", c.node(n.Body)},
			{"generator", n.Generator}, {"async", n.Async}}
		return out
	case *ast.FunctionExpression:
		out := c.at("FunctionExpression", n)
		out.Props = []Prop{{"id", c.opt(n.ID)}, {"params", c.nodes(n.Params)}, {"body", c.node(n.Body)},
			{"generator", n.Generator}, {"async", n.Async}}
		return out
	case *ast.ArrowFunctionExpression:
		// hermes's arrow functions have no generator property.
		out := c.at("ArrowFunctionExpression", n)
		out.Props = []Prop{{"id", nil}, {"params", c.nodes(n.Params)}, {"body", c.node(n.Body)}, {"async", n.Async}}
		return out
	case *ast.ClassDeclaration:
		out := c.at("ClassDeclaration", n)
		out.Props = []Prop{{"id", c.opt(n.ID)}, {"superClass", c.opt(n.SuperClass)}, {"body", c.node(n.Body)}}
		return out
	case *ast.ClassExpression:
		out := c.at("ClassExpression", n)
		out.Props = []Prop{{"id", c.opt(n.ID)}, {"superClass", c.opt(n.SuperClass)}, {"body", c.node(n.Body)}}
		return out
	case *ast.ClassBody:
		out := c.at("ClassBody", n)
		out.Props = []Prop{{"body", c.nodes(n.Body)}}
		return out
	case *ast.MethodDefinition:
		return c.method(n)
	case *ast.PropertyDefinition:
		return c.classProperty(n)
	case *ast.PrivateIdentifier:
		return c.privateName(n)
	case *ast.ArrayExpression:
		out := c.at("ArrayExpression", n)
		out.Props = []Prop{{"elements", c.nodes(n.Elements)}}
		return out
	case *ast.ObjectExpression:
		out := c.at("ObjectExpression", n)
		out.Props = []Prop{{"properties", c.nodes(n.Properties)}}
		return out
	case *ast.Property:
		return c.property(n)
	case *ast.SpreadElement:
		return c.simple(n, "argument", n.Argument)
	case *ast.RestElement:
		out := c.at("RestElement", n)
		out.Props = []Prop{{"argument", c.node(n.Argument)}}
		return out
	case *ast.AssignmentPattern:
		out := c.at("AssignmentPattern", n)
		out.Props = []Prop{{"left", c.node(n.Left)}, {"right", c.node(n.Right)}}
		return out
	case *ast.ArrayPattern:
		out := c.at("ArrayPattern", n)
		out.Props = []Prop{{"elements", c.nodes(n.Elements)}}
		return out
	case *ast.ObjectPattern:
		out := c.at("ObjectPattern", n)
		out.Props = []Prop{{"properties", c.nodes(n.Properties)}}
		return out
	case *ast.TemplateLiteral:
		out := c.at("TemplateLiteral", n)
		out.Props = []Prop{{"quasis", c.nodes(n.Quasis)}, {"expressions", c.nodes(n.Expressions)}}
		return out
	case *ast.TemplateElement:
		return c.templateElement(n)
	case *ast.TaggedTemplateExpression:
		out := c.at("TaggedTemplateExpression", n)
		out.Props = []Prop{{"tag", c.node(n.Tag)}, {"quasi", c.node(n.Quasi)}}
		return out
	case *ast.UnaryExpression:
		out := c.at("UnaryExpression", n)
		out.Props = []Prop{{"operator", n.Operator}, {"argument", c.node(n.Argument)}, {"prefix", n.Prefix}}
		return out
	case *ast.UpdateExpression:
		out := c.at("UpdateExpression", n)
		out.Props = []Prop{{"operator", n.Operator}, {"argument", c.node(n.Argument)}, {"prefix", n.Prefix}}
		return out
	case *ast.BinaryExpression:
		out := c.at("BinaryExpression", n)
		out.Props = []Prop{{"left", c.node(n.Left)}, {"right", c.node(n.Right)}, {"operator", n.Operator}}
		return out
	case *ast.LogicalExpression:
		out := c.at("LogicalExpression", n)
		out.Props = []Prop{{"left", c.node(n.Left)}, {"right", c.node(n.Right)}, {"operator", n.Operator}}
		return out
	case *ast.AssignmentExpression:
		out := c.at("AssignmentExpression", n)
		out.Props = []Prop{{"operator", n.Operator}, {"left", c.node(n.Left)}, {"right", c.node(n.Right)}}
		return out
	case *ast.ConditionalExpression:
		out := c.at("ConditionalExpression", n)
		out.Props = []Prop{{"test", c.node(n.Test)}, {"alternate", c.node(n.Alternate)}, {"consequent", c.node(n.Consequent)}}
		return out
	case *ast.SequenceExpression:
		out := c.at("SequenceExpression", n)
		out.Props = []Prop{{"expressions", c.nodes(n.Expressions)}}
		return out
	case *ast.YieldExpression:
		out := c.at("YieldExpression", n)
		out.Props = []Prop{{"argument", c.opt(n.Argument)}, {"delegate", n.Delegate}}
		return out
	case *ast.AwaitExpression:
		return c.simple(n, "argument", n.Argument)
	case *ast.MetaProperty:
		out := c.at("MetaProperty", n)
		out.Props = []Prop{{"meta", c.node(n.Meta)}, {"property", c.node(n.Property)}}
		return out
	case *ast.NewExpression:
		out := c.at("NewExpression", n)
		out.Props = []Prop{{"callee", c.node(n.Callee)}, {"typeArguments", nil}, {"arguments", c.nodes(n.Arguments)}}
		return out
	case *ast.CallExpression:
		out := c.at("CallExpression", n)
		out.Props = []Prop{{"callee", c.node(n.Callee)}, {"arguments", c.nodes(n.Arguments)}}
		return out
	case *ast.MemberExpression:
		out := c.at("MemberExpression", n)
		out.Props = []Prop{{"object", c.node(n.Object)}, {"property", c.node(n.Property)}, {"computed", n.Computed}}
		return out
	case *ast.ChainExpression:
		return c.chainInner(n.Expression)
	case *ast.ImportExpression:
		// mapImportExpression: import(source) is a call of an Import node,
		// and any options argument is dropped.
		r := n.GetRange()
		callee := c.make("Import", r[0], r[0]+len("import"))
		out := c.at("CallExpression", n)
		out.Props = []Prop{{"callee", callee}, {"arguments", []*Node{c.node(n.Source)}}}
		return out
	case *ast.ImportDeclaration:
		out := c.at("ImportDeclaration", n)
		kind := n.ImportKind
		if kind == "" {
			kind = "value"
		}
		out.Props = []Prop{{"specifiers", c.nodes(n.Specifiers)}, {"source", c.node(n.Source)}, {"importKind", kind}}
		return out
	case *ast.ImportSpecifier:
		out := c.at("ImportSpecifier", n)
		out.Props = []Prop{{"imported", c.node(n.Imported)}, {"local", c.node(n.Local)}, {"importKind", nil}}
		return out
	case *ast.ImportDefaultSpecifier:
		return c.simple(n, "local", n.Local)
	case *ast.ImportNamespaceSpecifier:
		return c.simple(n, "local", n.Local)
	case *ast.ExportNamedDeclaration:
		out := c.at("ExportNamedDeclaration", n)
		if n.Declaration != nil {
			out.Props = append(out.Props, Prop{"declaration", c.node(n.Declaration)})
		}
		out.Props = append(out.Props, Prop{"specifiers", c.nodes(n.Specifiers)}, Prop{"source", c.opt(n.Source)}, Prop{"exportKind", "value"})
		return out
	case *ast.ExportSpecifier:
		out := c.at("ExportSpecifier", n)
		out.Props = []Prop{{"exported", c.node(n.Exported)}, {"local", c.node(n.Local)}}
		return out
	case *ast.ExportDefaultDeclaration:
		return c.simple(n, "declaration", n.Declaration)
	case *ast.ExportAllDeclaration:
		r := n.GetRange()
		if n.Exported != nil {
			// mapExportAllDeclaration: export * as x is an
			// ExportNamedDeclaration whose specifier starts "export ".length
			// after the statement.
			exported := c.node(n.Exported)
			spec := c.make("ExportNamespaceSpecifier", r[0]+len("export "), exported.End)
			spec.Props = []Prop{{"exported", exported}}
			out := c.at("ExportNamedDeclaration", n)
			out.Props = []Prop{{"specifiers", []*Node{spec}}, {"source", c.node(n.Source)}, {"exportKind", "value"}}
			return out
		}
		out := c.at("ExportAllDeclaration", n)
		out.Props = []Prop{{"source", c.node(n.Source)}, {"exportKind", "value"}}
		return out
	case *ast.JSXElement:
		out := c.at("JSXElement", n)
		out.Props = []Prop{{"openingElement", c.node(n.OpeningElement)}, {"children", c.nodes(n.Children)}, {"closingElement", c.opt(n.ClosingElement)}}
		return out
	case *ast.JSXOpeningElement:
		out := c.at("JSXOpeningElement", n)
		out.Props = []Prop{{"name", c.node(n.Name)}, {"attributes", c.nodes(n.Attributes)}, {"selfClosing", n.SelfClosing}}
		return out
	case *ast.JSXClosingElement:
		return c.simple(n, "name", n.Name)
	case *ast.JSXFragment:
		out := c.at("JSXFragment", n)
		out.Props = []Prop{{"openingFragment", c.node(n.OpeningFragment)}, {"children", c.nodes(n.Children)}, {"closingFragment", c.node(n.ClosingFragment)}}
		return out
	case *ast.JSXAttribute:
		out := c.at("JSXAttribute", n)
		out.Props = []Prop{{"name", c.node(n.Name)}, {"value", c.opt(n.Value)}}
		return out
	case *ast.JSXSpreadAttribute:
		return c.simple(n, "argument", n.Argument)
	case *ast.JSXExpressionContainer:
		return c.simple(n, "expression", n.Expression)
	case *ast.JSXSpreadChild:
		return c.simple(n, "expression", n.Expression)
	case *ast.JSXText:
		value := hermesJSXText(n.Raw)
		out := c.at("JSXText", n)
		out.Props = []Prop{{"value", value}, {"extra", NewObject("rawValue", value, "raw", n.Raw)}}
		return out
	case *ast.JSXIdentifier:
		out := c.at("JSXIdentifier", n)
		out.Props = []Prop{{"name", n.Name}}
		return out
	case *ast.JSXMemberExpression:
		out := c.at("JSXMemberExpression", n)
		out.Props = []Prop{{"object", c.node(n.Object)}, {"property", c.node(n.Property)}}
		return out
	case *ast.JSXNamespacedName:
		out := c.at("JSXNamespacedName", n)
		out.Props = []Prop{{"namespace", c.node(n.Namespace)}, {"name", c.node(n.Name)}}
		return out
	}
	panic(fmt.Sprintf("hermes: unexpected %s", n.Type()))
}

// simple converts a node with one child property.
func (c *hermesConv) simple(n ast.Node, key string, child ast.Node) *Node {
	out := c.at(n.Type(), n)
	out.Props = []Prop{{key, c.opt(child)}}
	return out
}

// literal follows mapLiteral.
func (c *hermesConv) literal(n *ast.Literal) *Node {
	raw := c.raw(n)
	switch {
	case n.Regex != nil:
		out := c.at("RegExpLiteral", n)
		out.Props = []Prop{{"extra", NewObject("raw", raw)}, {"pattern", n.Regex.Pattern}, {"flags", n.Regex.Flags}}
		return out
	case n.Bigint != "" || strings.HasSuffix(raw, "n") && isNumericStart(raw):
		// getBigIntLiteralValue removes the "n" and the first "_" of the
		// raw text; the result is the value, in the radix of the source.
		// With a second "_", BigInt() of that text throws, which makes
		// hermes-parser reject the file. The port removes every "_": see
		// TestHermes_accepts_a_bigint_with_two_numeric_separators.
		value := strings.ReplaceAll(strings.TrimSuffix(raw, "n"), "_", "")
		out := c.at("BigIntLiteral", n)
		out.Props = []Prop{{"value", value}, {"extra", NewObject("rawValue", value, "raw", raw)}}
		return out
	}
	switch v := n.Value.(type) {
	case nil:
		return c.at("NullLiteral", n)
	case bool:
		out := c.at("BooleanLiteral", n)
		out.Props = []Prop{{"value", v}}
		return out
	case float64:
		out := c.at("NumericLiteral", n)
		out.Props = []Prop{{"value", v}, {"extra", NewObject("rawValue", v, "raw", raw)}}
		return out
	case string:
		out := c.at("StringLiteral", n)
		out.Props = []Prop{{"value", v}, {"extra", NewObject("rawValue", v, "raw", raw)}}
		return out
	case *big.Int:
		value := strings.ReplaceAll(strings.TrimSuffix(raw, "n"), "_", "")
		out := c.at("BigIntLiteral", n)
		out.Props = []Prop{{"value", value}, {"extra", NewObject("rawValue", value, "raw", raw)}}
		return out
	}
	panic(fmt.Sprintf("hermes: unexpected literal value %T", n.Value))
}

func isNumericStart(s string) bool {
	return s != "" && s[0] >= '0' && s[0] <= '9'
}

// templateElement follows mapTemplateElement: the element covers the
// text between the delimiters.
func (c *hermesConv) templateElement(n *ast.TemplateElement) *Node {
	r := n.GetRange()
	start, end := r[0], r[1]
	// skyfire's elements include the delimiters (` or } before, ` or ${
	// after), as ESTree's do.
	if start < len(c.src.units) && (c.src.units[start] == '`' || c.src.units[start] == '}') {
		start++
	}
	if n.Tail {
		end--
	} else {
		end -= 2
	}
	out := c.make("TemplateElement", start, end)
	var cooked any
	if n.Value.Cooked != nil {
		cooked = *n.Value.Cooked
	}
	out.Props = []Prop{{"tail", n.Tail}, {"value", NewObject("cooked", cooked, "raw", n.Value.Raw)}}
	return out
}

// property follows mapProperty.
func (c *hermesConv) property(n *ast.Property) *Node {
	if n.Method || n.Kind != "init" {
		fn, ok := n.Value.(*ast.FunctionExpression)
		if !ok {
			panic("hermes: method property without a function")
		}
		out := c.at("ObjectMethod", n)
		kind, method := n.Kind, false
		if n.Kind == "init" {
			kind, method = "method", true
		}
		out.Props = []Prop{
			{"kind", kind}, {"method", method}, {"computed", n.Computed}, {"key", c.node(n.Key)}, {"id", nil},
			{"params", c.nodes(fn.Params)}, {"body", c.node(fn.Body)}, {"async", fn.Async}, {"generator", fn.Generator},
		}
		if n.Kind != "init" {
			out.Props = append(out.Props, Prop{"variance", nil})
		}
		return out
	}
	out := c.at("ObjectProperty", n)
	out.Props = []Prop{
		{"computed", n.Computed}, {"key", c.node(n.Key)}, {"value", c.node(n.Value)},
		{"method", n.Method}, {"shorthand", n.Shorthand},
	}
	return out
}

// method follows mapMethodDefinition.
func (c *hermesConv) method(n *ast.MethodDefinition) *Node {
	fn, ok := n.Value.(*ast.FunctionExpression)
	if !ok {
		panic("hermes: method without a function")
	}
	if key, private := n.Key.(*ast.PrivateIdentifier); private {
		out := c.at("ClassPrivateMethod", n)
		out.Props = []Prop{
			{"kind", n.Kind}, {"static", n.Static}, {"key", c.privateNameFrom(key, c.memberStart(n, n.Static))}, {"id", nil},
			{"params", c.nodes(fn.Params)}, {"body", c.node(fn.Body)}, {"async", fn.Async}, {"generator", fn.Generator},
		}
		return out
	}
	out := c.at("ClassMethod", n)
	out.Props = []Prop{
		{"kind", n.Kind}, {"computed", n.Computed}, {"static", n.Static}, {"key", c.node(n.Key)}, {"id", nil},
		{"params", c.nodes(fn.Params)}, {"body", c.node(fn.Body)}, {"async", fn.Async}, {"generator", fn.Generator},
	}
	return out
}

// classProperty follows mapPropertyDefinition and the ClassProperty case
// of transformNode, which removes declare and optional when they are false
// and typeAnnotation when it is null.
func (c *hermesConv) classProperty(n *ast.PropertyDefinition) *Node {
	if key, private := n.Key.(*ast.PrivateIdentifier); private {
		// hermes-parser starts a static private field after "static".
		start := c.memberStart(n, n.Static)
		out := c.make("ClassPrivateProperty", start, n.GetRange()[1])
		out.Props = []Prop{{"key", c.privateNameFrom(key, start)}, {"value", c.opt(n.Value)}, {"static", n.Static}, {"variance", nil}}
		return out
	}
	out := c.at("ClassProperty", n)
	out.Props = []Prop{{"key", c.node(n.Key)}, {"value", c.opt(n.Value)}, {"static", n.Static}, {"variance", nil}, {"computed", n.Computed}}
	return out
}

// privateName follows mapPrivateIdentifier: the identifier starts after
// the "#".
func (c *hermesConv) privateName(n *ast.PrivateIdentifier) *Node {
	return c.privateNameFrom(n, n.GetRange()[0])
}

// privateNameFrom is privateName for the key of a class member, which
// hermes-parser starts at start: the first token of the member after
// "static", which is a get, set, async or * before the name of a method.
// The identifier inside starts one code unit later, as mapPrivateIdentifier
// computes it.
func (c *hermesConv) privateNameFrom(n *ast.PrivateIdentifier, start int) *Node {
	end := n.GetRange()[1]
	id := c.make("Identifier", start+1, end)
	id.Loc.IdentifierName = n.Name
	id.Props = []Prop{{"name", n.Name}}
	out := c.make("PrivateName", start, end)
	out.Props = []Prop{{"id", id}}
	return out
}

// memberStart returns the start of a class member, after its "static"
// keyword when it is static.
func (c *hermesConv) memberStart(n ast.Node, static bool) int {
	start := n.GetRange()[0]
	if !static {
		return start
	}
	i := sort.Search(len(c.tokens), func(i int) bool { return c.tokens[i].Range[0] >= start })
	if i+1 < len(c.tokens) && c.tokens[i].Value == "static" {
		return c.tokens[i+1].Range[0]
	}
	return start
}

// chainInner follows mapChainExpressionInnerNode: the links of an
// optional chain become OptionalMemberExpression and
// OptionalCallExpression nodes from the first optional link outwards.
func (c *hermesConv) chainInner(n ast.Node) *Node {
	switch n := n.(type) {
	case *ast.MemberExpression:
		object := c.chainInner(n.Object)
		if !n.Optional && !isOptionalChainNode(object) {
			out := c.at("MemberExpression", n)
			out.Props = []Prop{{"object", object}, {"property", c.node(n.Property)}, {"computed", n.Computed}}
			return out
		}
		out := c.at("OptionalMemberExpression", n)
		out.Props = []Prop{{"object", object}, {"property", c.node(n.Property)}, {"computed", n.Computed}, {"optional", n.Optional}}
		return out
	case *ast.CallExpression:
		callee := c.chainInner(n.Callee)
		if !n.Optional && !isOptionalChainNode(callee) {
			out := c.at("CallExpression", n)
			out.Props = []Prop{{"callee", callee}, {"arguments", c.nodes(n.Arguments)}}
			return out
		}
		out := c.at("OptionalCallExpression", n)
		out.Props = []Prop{{"callee", callee}, {"optional", n.Optional}, {"arguments", c.nodes(n.Arguments)}}
		return out
	}
	return c.node(n)
}

func isOptionalChainNode(n *Node) bool {
	return n.Type == "OptionalMemberExpression" || n.Type == "OptionalCallExpression"
}
