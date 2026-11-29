package js

import (
	"sort"
	"strings"
	"unicode/utf16"

	"github.com/octoberswimmer/skyfire/estree/ast"
)

// builder translates skyfire's ESTree into PMD's tree. The text regions
// are those Rhino's Parser gives its nodes: a node starts at its first
// token and ends after its last token, a statement includes its
// semicolon, and the exceptions are those of the Rhino parser that the
// methods below name.
type builder struct {
	doc      *document
	prog     *ast.Program
	toks     []ast.Token
	comments []ast.Comment
	quirks   bool
	module   bool
	// functionDepth counts the enclosing function bodies
	// (Parser.nestingOfFunction): ExpressionStatement's Result is set
	// outside functions.
	functionDepth int
	// commentNext is the index of the next comment not yet handed to a
	// statement list.
	commentNext int
	// jsdocNext is the index of the first comment that Rhino's parser
	// has not scanned at the last getAndResetJsDoc (jsdoc.go).
	jsdocNext int
}

func newBuilder(text string, prog *ast.Program, opts Options) *builder {
	b := &builder{doc: newDocument(text), prog: prog, toks: prog.Tokens, comments: prog.Comments, quirks: opts.RhinoQuirks}
	for _, s := range prog.Body {
		switch s.(type) {
		case *ast.ImportDeclaration, *ast.ExportNamedDeclaration, *ast.ExportDefaultDeclaration, *ast.ExportAllDeclaration:
			b.module = true
		}
	}
	return b
}

func (b *builder) allComments() []Comment {
	out := make([]Comment, len(b.comments))
	for i, c := range b.comments {
		out[i] = Comment{Line: c.Loc.Start.Line, Text: b.commentText(c), Pos: c.Range[0], End: c.Range[1]}
	}
	return out
}

// commentNode is the Comment node of a comment.
func (b *builder) commentNode(c ast.Comment) *Node {
	n := &Node{Kind: "Comment", Pos: c.Range[0], End: b.commentEnd(c), lineno: c.Loc.Start.Line}
	n.Value = b.doc.slice(n.Pos, n.End)
	return n
}

// commentEnd is the end of a comment. With quirks, a line comment that
// ends the file without a line break ends one character early, as
// TokenStream measures it.
func (b *builder) commentEnd(c ast.Comment) int {
	if b.quirks && c.Type == "Line" && c.Range[1] == b.doc.length() {
		return c.Range[1] - 1
	}
	return c.Range[1]
}

// commentText is the comment as Rhino records it, with its delimiters.
func (b *builder) commentText(c ast.Comment) string {
	return b.doc.slice(c.Range[0], c.Range[1])
}

func (b *builder) build() *Node {
	root := &Node{Kind: "AstRoot", Count: len(b.comments)}
	b.statements(root, b.prog.Body, 0, b.doc.length(), listRoot, 0)
	end := 0
	if len(root.Children) > 0 {
		end = root.Children[len(root.Children)-1].End
	}
	if len(b.comments) > 0 {
		end = max(end, b.commentEnd(b.comments[len(b.comments)-1]))
	}
	root.End = end
	finish(root, b)
	return root
}

// ---- tokens ----

// tokenFrom returns the index of the first token that starts at or after
// pos.
func (b *builder) tokenFrom(pos int) int {
	return sort.Search(len(b.toks), func(i int) bool { return b.toks[i].Range[0] >= pos })
}

// tokenBefore returns the index of the last token that ends at or before
// pos, or -1.
func (b *builder) tokenBefore(pos int) int {
	return sort.Search(len(b.toks), func(i int) bool { return b.toks[i].Range[1] > pos }) - 1
}

func (b *builder) tok(i int) (ast.Token, bool) {
	if i < 0 || i >= len(b.toks) {
		return ast.Token{}, false
	}
	return b.toks[i], true
}

func (b *builder) isPunct(i int, v string) bool {
	t, ok := b.tok(i)
	return ok && t.Type == "Punctuator" && t.Value == v
}

// punctFrom returns the first token at or after pos with the value v.
func (b *builder) punctFrom(pos int, v string) (ast.Token, bool) {
	for i := b.tokenFrom(pos); i < len(b.toks); i++ {
		if b.toks[i].Value == v && (b.toks[i].Type == "Punctuator" || b.toks[i].Type == "Keyword") {
			return b.toks[i], true
		}
	}
	return ast.Token{}, false
}

// commentBetween returns the start of the first comment after the token
// at index i and before pos.
func (b *builder) commentBetween(i, pos int) (ast.Comment, bool) {
	from := 0
	if t, ok := b.tok(i); ok {
		from = t.Range[1]
	}
	k := sort.Search(len(b.comments), func(j int) bool { return b.comments[j].Range[0] >= from })
	if k < len(b.comments) && b.comments[k].Range[1] <= pos {
		return b.comments[k], true
	}
	return ast.Comment{}, false
}

// nextTokenEnd is the end of the first token at or after pos, or the end
// of the text: ts.tokenEnd after Rhino's parser peeked the token that
// follows an expression.
func (b *builder) nextTokenEnd(pos int) int {
	if t, ok := b.tok(b.tokenFrom(pos)); ok {
		return t.Range[1]
	}
	return b.doc.length()
}

// endsWithSemicolon reports whether the node's last token is a semicolon.
func (b *builder) endsWithSemicolon(n ast.Node) bool {
	return b.isPunct(b.tokenBefore(n.GetRange()[1]), ";") && b.toks[b.tokenBefore(n.GetRange()[1])].Range[1] == n.GetRange()[1]
}

// tokenLine is Rhino's ts.lineno after scanning the token at pos: the line
// on which the token ends.
func (b *builder) tokenLine(pos int) int {
	if t, ok := b.tok(b.tokenFrom(pos)); ok {
		return t.Loc.End.Line
	}
	return b.doc.lineAt(pos)
}

func start(n ast.Node) int { return n.GetRange()[0] }
func end(n ast.Node) int   { return n.GetRange()[1] }

func utf16Len(s string) int { return len(utf16.Encode([]rune(s))) }

// ---- statement lists and comments ----

type listKind int

const (
	listRoot listKind = iota
	listFunctionBody
	listBlock
	listCase
)

// chainItem is one step of the way Rhino's parser treats the comments
// that follow a statement: either it skips all of them while it looks for
// a token (all), or one statement() call takes the next comment as the
// statement's inline comment when the comment starts on the statement's
// line.
type chainItem struct {
	all  bool
	line int
}

// statements translates a statement list and adds the comments that
// Rhino's parser makes statements of: Parser.parse and parseFunctionBody
// add each comment they meet between statements, statements() does so
// through statement(), and a switch case adds those that are not its
// inline comment. The comments that a statement's parse skips, and the
// inline comments that statement() takes, are not in the tree.
func (b *builder) statements(parent *Node, stmts []ast.Node, from, to int, kind listKind, caseLine int) {
	caseInline := false
	addComment := func(c ast.Comment) {
		if kind == listCase && !caseInline && c.Loc.Start.Line == caseLine {
			caseInline = true
			return
		}
		parent.add(b.commentNode(c))
	}
	gap := func(lo, hi int) []ast.Comment {
		for b.commentNext < len(b.comments) && b.comments[b.commentNext].Range[0] < lo {
			b.commentNext++
		}
		i := b.commentNext
		for b.commentNext < len(b.comments) && b.comments[b.commentNext].Range[1] <= hi {
			b.commentNext++
		}
		return b.comments[i:b.commentNext]
	}
	first := to
	if len(stmts) > 0 {
		first = start(stmts[0])
	}
	for _, c := range gap(from, first) {
		addComment(c)
	}
	for i, s := range stmts {
		if n := b.statement(s, kind); n != nil {
			parent.add(n)
		}
		chain := b.stmtChain(s, kind)
		next := to
		if i+1 < len(stmts) {
			next = start(stmts[i+1])
		}
		comments := gap(end(s), next)
		k := 0
		for _, item := range chain {
			if item.all {
				k = len(comments)
				break
			}
			if k < len(comments) && comments[k].Loc.Start.Line == item.line {
				k++
			}
		}
		for _, c := range comments[k:] {
			addComment(c)
		}
	}
}

// stmtChain is the comment handling after a statement of a list. The
// loops of Parser.parse and parseFunctionBody parse function declarations
// without statement(), so no inline comment is taken for them.
func (b *builder) stmtChain(s ast.Node, kind listKind) []chainItem {
	if _, ok := s.(*ast.FunctionDeclaration); ok && (kind == listRoot || kind == listFunctionBody) {
		return nil
	}
	return b.viaStatement(s)
}

// viaStatement is the comment handling of a statement parsed by
// Parser.statement: that of statementHelper, then the inline comment.
func (b *builder) viaStatement(s ast.Node) []chainItem {
	return append(b.helperChain(s), chainItem{line: b.lineno(s)})
}

// helperChain is the comment handling at the end of statementHelper's
// parse of a statement.
func (b *builder) helperChain(s ast.Node) []chainItem {
	all := []chainItem{{all: true}}
	switch s := s.(type) {
	case *ast.ExpressionStatement, *ast.VariableDeclaration, *ast.ThrowStatement, *ast.ImportDeclaration,
		*ast.ExportNamedDeclaration, *ast.ExportDefaultDeclaration, *ast.ExportAllDeclaration:
		if d, ok := s.(*ast.ExportNamedDeclaration); ok && d.Declaration != nil {
			return b.helperChain(d.Declaration)
		}
		if d, ok := s.(*ast.ExportDefaultDeclaration); ok {
			switch d.Declaration.(type) {
			case *ast.FunctionDeclaration, *ast.ClassDeclaration:
				return nil
			}
		}
		if b.endsWithSemicolon(s) {
			return nil
		}
		return all
	case *ast.ReturnStatement:
		if b.endsWithSemicolon(s) || s.Argument == nil {
			return nil
		}
		return all
	case *ast.IfStatement:
		if s.Alternate == nil {
			// ifStatement looks for "else" with matchToken(ELSE, true).
			return all
		}
		return b.viaStatement(s.Alternate)
	case *ast.ForStatement:
		return b.viaStatement(s.Body)
	case *ast.ForInStatement:
		return b.viaStatement(s.Body)
	case *ast.ForOfStatement:
		return b.viaStatement(s.Body)
	case *ast.WhileStatement:
		return b.viaStatement(s.Body)
	case *ast.WithStatement:
		return b.viaStatement(s.Body)
	case *ast.DoWhileStatement:
		// doLoop looks for the semicolon with matchToken(SEMI, true).
		if b.endsWithSemicolon(s) {
			return nil
		}
		return all
	case *ast.TryStatement:
		if s.Finalizer == nil {
			// tryStatement looks for "finally" with
			// matchToken(FINALLY, true).
			return all
		}
		return b.viaStatement(s.Finalizer)
	case *ast.LabeledStatement:
		inner := s.Body
		for {
			l, ok := inner.(*ast.LabeledStatement)
			if !ok {
				break
			}
			inner = l.Body
		}
		chain := b.helperChain(inner)
		if es, ok := inner.(*ast.ExpressionStatement); ok && b.startsWithName(es) {
			// nameOrLabel parses an expression statement that follows
			// the labels without taking an inline comment.
			return chain
		}
		return append(chain, chainItem{line: b.lineno(inner)})
	}
	return nil
}

func (b *builder) startsWithName(s *ast.ExpressionStatement) bool {
	t, ok := b.tok(b.tokenFrom(start(s)))
	return ok && t.Type == "Identifier"
}

// lineno is the line number Rhino records for a statement, which
// statement() compares with the line of the comment that follows.
func (b *builder) lineno(s ast.Node) int {
	switch s := s.(type) {
	case *ast.ExpressionStatement:
		if b.startsWithName(s) {
			return b.exprLineno(s.Expression)
		}
		return b.tokenLine(start(s))
	case *ast.SwitchStatement:
		if t, ok := b.punctFrom(start(s), "("); ok {
			return t.Loc.End.Line
		}
	case *ast.LabeledStatement:
		if t, ok := b.punctFrom(end(s.Label), ":"); ok {
			return t.Loc.End.Line
		}
	case *ast.ExportNamedDeclaration:
		if s.Declaration != nil {
			return b.lineno(s.Declaration)
		}
	}
	return b.tokenLine(start(s))
}

// exprLineno is the lineno field of the expression of a statement that
// starts with a name (Parser.nameOrLabel copies it to the statement).
func (b *builder) exprLineno(e ast.Node) int {
	switch e := e.(type) {
	case *ast.Identifier:
		return b.tokenLine(start(e))
	case *ast.AssignmentExpression:
		return b.exprLineno(e.Left)
	case *ast.BinaryExpression:
		return b.exprLineno(e.Left)
	case *ast.LogicalExpression:
		return b.exprLineno(e.Left)
	case *ast.SequenceExpression:
		return b.exprLineno(e.Expressions[0])
	case *ast.CallExpression:
		if t, ok := b.punctFrom(end(e.Callee), "("); ok {
			return t.Loc.End.Line
		}
	case *ast.MemberExpression:
		op := "."
		if e.Computed {
			op = "["
		}
		if t, ok := b.punctFrom(end(e.Object), op); ok {
			return t.Loc.End.Line
		}
	case *ast.ConditionalExpression:
		if t, ok := b.punctFrom(end(e.Test), "?"); ok {
			return t.Loc.End.Line
		}
	case *ast.UpdateExpression:
		return b.tokenLine(start(e))
	case *ast.TaggedTemplateExpression:
		return -1
	case *ast.ArrowFunctionExpression:
		if t, ok := b.punctFrom(start(e), "=>"); ok {
			return t.Loc.End.Line
		}
	case *ast.ChainExpression:
		return b.exprLineno(e.Expression)
	}
	return b.tokenLine(start(e))
}

// ---- statements ----

func (b *builder) semicolon(n *Node, s ast.Node) *Node {
	if b.endsWithSemicolon(s) {
		n.End = end(s)
	}
	return n
}

// statement translates a statement. It returns nil for statements that
// have no node (export lists).
func (b *builder) statement(s ast.Node, kind listKind) *Node {
	switch s := s.(type) {
	case *ast.ExpressionStatement:
		e := b.expr(s.Expression, 0)
		b.semicolonJSDoc(e, s.Expression)
		n := &Node{Kind: "ExpressionStatement", Pos: e.Pos, End: e.End}
		if b.functionDepth == 0 {
			n.flags |= flagResult
		}
		n.add(e)
		return b.semicolon(n, s)
	case *ast.VariableDeclaration:
		return b.semicolon(b.varDecl(s), s)
	case *ast.FunctionDeclaration:
		return b.function(s, s.ID, s.Params, s.Body, false, true)
	case *ast.ClassDeclaration:
		return b.class(s, s.ID, s.SuperClass, s.Body, s.Decorators, true)
	case *ast.ReturnStatement:
		n := &Node{Kind: "ReturnStatement", Pos: start(s), End: start(s) + len("return")}
		if s.Argument != nil {
			a := b.expr(s.Argument, 0)
			b.semicolonJSDoc(a, s.Argument)
			n.add(a)
			n.End = a.End
			n.flags |= flagResult
		}
		return b.semicolon(n, s)
	case *ast.ThrowStatement:
		a := b.expr(s.Argument, 0)
		b.semicolonJSDoc(a, s.Argument)
		n := &Node{Kind: "ThrowStatement", Pos: start(s), End: a.End}
		if b.quirks {
			// ThrowStatement(pos, expr) takes the expression's length.
			n.End = n.Pos + a.End - a.Pos
		}
		n.add(a)
		return b.semicolon(n, s)
	case *ast.BreakStatement:
		return b.semicolon(b.jump("BreakStatement", s, s.Label, "break"), s)
	case *ast.ContinueStatement:
		return b.semicolon(b.jump("ContinueStatement", s, s.Label, "continue"), s)
	case *ast.EmptyStatement:
		return &Node{Kind: "EmptyStatement", Pos: start(s), End: end(s)}
	case *ast.DebuggerStatement:
		n := &Node{Kind: "KeywordLiteral", Literal: "debugger", Pos: start(s), End: start(s) + len("debugger")}
		return b.semicolon(n, s)
	case *ast.BlockStatement:
		return b.block("Scope", s, listBlock)
	case *ast.IfStatement:
		n := &Node{Kind: "IfStatement", Pos: start(s)}
		n.add(b.expr(s.Test, 1))
		then := b.statement(s.Consequent, listBlock)
		n.add(then)
		n.End = then.End
		if s.Alternate != nil {
			els := b.statement(s.Alternate, listBlock)
			n.add(els)
			n.End = els.End
			n.flags |= flagElse
		}
		return n
	case *ast.ForStatement:
		return b.forLoop(s)
	case *ast.ForInStatement:
		return b.forIn(s, s.Left, s.Right, s.Body, false)
	case *ast.ForOfStatement:
		return b.forIn(s, s.Left, s.Right, s.Body, true)
	case *ast.WhileStatement:
		n := &Node{Kind: "WhileLoop", Pos: start(s)}
		n.add(b.expr(s.Test, 1))
		body := b.statement(s.Body, listBlock)
		n.add(body)
		n.End = body.End
		return n
	case *ast.DoWhileStatement:
		n := &Node{Kind: "DoLoop", Pos: start(s)}
		body := b.statement(s.Body, listBlock)
		n.add(body)
		n.add(b.expr(s.Test, 1))
		switch {
		case b.endsWithSemicolon(s):
			n.End = end(s)
		case b.quirks:
			// doLoop ends the loop at its body without a semicolon.
			n.End = body.End
		default:
			n.End = end(s)
		}
		return n
	case *ast.SwitchStatement:
		return b.switchStatement(s)
	case *ast.TryStatement:
		return b.tryStatement(s)
	case *ast.LabeledStatement:
		n := &Node{Kind: "LabeledStatement", Pos: start(s)}
		var inner ast.Node = s
		for {
			l, ok := inner.(*ast.LabeledStatement)
			if !ok {
				break
			}
			colon, _ := b.punctFrom(end(l.Label), ":")
			id := l.Label.(*ast.Identifier)
			n.add(&Node{Kind: "Label", Pos: start(l.Label), End: colon.Range[1], Value: id.Name})
			n.Count++
			inner = l.Body
		}
		body := b.statement(inner, listBlock)
		n.add(body)
		n.End = body.End
		return n
	case *ast.WithStatement:
		n := &Node{Kind: "WithStatement", Pos: start(s)}
		b.setJSDoc(n, start(s)+len("with"))
		n.add(b.expr(s.Object, 1))
		body := b.statement(s.Body, listBlock)
		n.add(body)
		n.End = body.End
		return n
	case *ast.ImportDeclaration:
		return b.importDecl(s)
	case *ast.ExportNamedDeclaration:
		if s.Declaration != nil {
			return b.statement(s.Declaration, kind)
		}
		return nil
	case *ast.ExportDefaultDeclaration:
		switch d := s.Declaration.(type) {
		case *ast.FunctionDeclaration:
			return b.function(d, d.ID, d.Params, d.Body, false, true)
		case *ast.ClassDeclaration:
			return b.class(d, d.ID, d.SuperClass, d.Body, d.Decorators, true)
		}
		e := b.expr(s.Declaration, 0)
		b.semicolonJSDoc(e, s.Declaration)
		n := &Node{Kind: "ExpressionStatement", Pos: start(s), End: e.End}
		if b.functionDepth == 0 {
			n.flags |= flagResult
		}
		n.add(e)
		return b.semicolon(n, s)
	case *ast.ExportAllDeclaration:
		return nil
	}
	return &Node{Kind: "EmptyStatement", Pos: start(s), End: end(s)}
}

func (b *builder) jump(kind string, s ast.Node, label ast.Node, keyword string) *Node {
	n := &Node{Kind: kind, Pos: start(s), End: start(s) + len(keyword)}
	if label != nil {
		l := b.name(label)
		n.add(l)
		n.End = l.End
		n.flags |= flagLabel
	}
	return n
}

// block translates a block statement as a Scope (Parser.block) or a
// function body as a Block (parseFunctionBody).
func (b *builder) block(kind string, s *ast.BlockStatement, list listKind) *Node {
	n := &Node{Kind: kind, Pos: start(s), End: end(s)}
	b.statements(n, s.Body, start(s)+1, end(s)-1, list, 0)
	return n
}

func (b *builder) varDecl(s *ast.VariableDeclaration) *Node {
	n := &Node{Kind: "VariableDeclaration", Pos: start(s)}
	switch s.Kind {
	case "let":
		n.flags |= flagLet
	case "const", "using", "await using":
		n.flags |= flagConst
	default:
		n.flags |= flagVar
	}
	n.End = n.Pos + utf16Len(s.Kind)
	if s.Kind == "let" {
		// The let statement peeks the token after "let" before
		// variables() starts.
		b.setJSDoc(n, b.peekFrontier(n.End))
	} else {
		b.setJSDoc(n, n.End)
	}
	for _, d := range s.Declarations {
		d := d.(*ast.VariableDeclarator)
		vi := &Node{Kind: "VariableInitializer"}
		target := b.pattern(d.ID, true)
		vi.add(target)
		vi.Pos, vi.End = target.Pos, target.End
		if b.quirks {
			// variables() takes the start of the token it peeks after
			// "var" or the comma, which is a comment when one comes
			// first.
			if c, ok := b.commentBetween(b.tokenBefore(start(d.ID)), start(d.ID)); ok {
				vi.Pos = c.Range[0]
				if _, name := d.ID.(*ast.Identifier); name {
					// It also ends the initializer of a name at the
					// end of that comment.
					vi.End = c.Range[1]
				}
			}
		}
		if target.Kind != "Name" {
			vi.flags |= flagDestructuring
		}
		b.setJSDoc(vi, end(d.ID))
		if d.Init != nil {
			init := b.expr(d.Init, 0)
			b.semicolonJSDoc(init, d.Init)
			vi.add(init)
			vi.End = init.End
		}
		n.add(vi)
		n.End = vi.End
	}
	return n
}

func (b *builder) importDecl(s *ast.ImportDeclaration) *Node {
	n := &Node{Kind: "VariableDeclaration", Pos: start(s), End: end(s), flags: flagConst}
	for _, sp := range s.Specifiers {
		var local ast.Node
		switch sp := sp.(type) {
		case *ast.ImportSpecifier:
			local = sp.Local
		case *ast.ImportDefaultSpecifier:
			local = sp.Local
		case *ast.ImportNamespaceSpecifier:
			local = sp.Local
		}
		if local == nil {
			continue
		}
		name := b.name(local)
		vi := &Node{Kind: "VariableInitializer", Pos: name.Pos, End: name.End}
		vi.add(name)
		n.add(vi)
	}
	return n
}

func (b *builder) forLoop(s *ast.ForStatement) *Node {
	n := &Node{Kind: "ForLoop", Pos: start(s)}
	lp, _ := b.punctFrom(start(s), "(")
	semi1Pos := lp.Range[1]
	if s.Init != nil {
		semi1Pos = end(s.Init)
		if v, ok := s.Init.(*ast.VariableDeclaration); ok {
			n.add(b.varDecl(v))
		} else {
			init := b.expr(s.Init, 0)
			b.semicolonJSDoc(init, s.Init)
			n.add(init)
		}
	}
	semi1, _ := b.punctFrom(semi1Pos, ";")
	if s.Init == nil {
		n.add(&Node{Kind: "EmptyExpression", Pos: semi1.Range[0], End: semi1.Range[0] + 1})
	}
	semi2Pos := semi1.Range[1]
	if s.Test != nil {
		test := b.expr(s.Test, 0)
		b.semicolonJSDoc(test, s.Test)
		n.add(test)
		semi2Pos = end(s.Test)
	}
	semi2, _ := b.punctFrom(semi2Pos, ";")
	if s.Test == nil {
		n.add(&Node{Kind: "EmptyExpression", Pos: semi2.Range[0], End: semi2.Range[0] + 1})
	}
	if s.Update != nil {
		n.add(b.expr(s.Update, 0))
	} else {
		n.add(&Node{Kind: "EmptyExpression", Pos: semi2.Range[1], End: semi2.Range[1] + 1})
	}
	body := b.statement(s.Body, listBlock)
	n.add(body)
	n.End = body.End
	return n
}

func (b *builder) forIn(s, left, right, body ast.Node, of bool) *Node {
	n := &Node{Kind: "ForInLoop", Pos: start(s)}
	if of {
		n.flags |= flagForOf
	}
	if v, ok := left.(*ast.VariableDeclaration); ok {
		n.add(b.varDecl(v))
	} else {
		n.add(b.pattern(left, true))
	}
	n.add(b.expr(right, 0))
	bn := b.statement(body, listBlock)
	n.add(bn)
	n.End = bn.End
	return n
}

func (b *builder) switchStatement(s *ast.SwitchStatement) *Node {
	n := &Node{Kind: "SwitchStatement", Pos: start(s), End: end(s), Count: len(s.Cases)}
	n.add(b.expr(s.Discriminant, 1))
	for i, c := range s.Cases {
		c := c.(*ast.SwitchCase)
		// The comments up to the next case, or to the closing brace,
		// belong to the case.
		caseEnd := end(s) - 1
		if i+1 < len(s.Cases) {
			caseEnd = start(s.Cases[i+1])
		}
		cn := &Node{Kind: "SwitchCase", Pos: start(c)}
		colonFrom := start(c)
		if c.Test != nil {
			cn.add(b.expr(c.Test, 0))
			colonFrom = end(c.Test)
		} else {
			cn.flags |= flagDefault
		}
		colon, _ := b.punctFrom(colonFrom, ":")
		cn.End = colon.Range[1]
		if b.quirks {
			// switchStatement measures the case from the switch.
			cn.End = cn.Pos + colon.Range[1] - n.Pos
		}
		before := len(cn.Children)
		b.statements(cn, c.Consequent, colon.Range[1], caseEnd, listCase, b.tokenLine(start(c)))
		if len(cn.Children) > before {
			// SwitchCase.addStatement ends the case at its last
			// statement.
			cn.End = cn.Children[len(cn.Children)-1].End
		}
		cn.Count = len(cn.Children) - before
		n.add(cn)
	}
	return n
}

func (b *builder) tryStatement(s *ast.TryStatement) *Node {
	n := &Node{Kind: "TryStatement", Pos: start(s)}
	b.setJSDoc(n, start(s)+len("try"))
	tb := b.block("Scope", s.Block.(*ast.BlockStatement), listBlock)
	n.add(tb)
	n.End = tb.End
	if s.Handler != nil {
		h := s.Handler.(*ast.CatchClause)
		body := h.Body.(*ast.BlockStatement)
		cc := &Node{Kind: "CatchClause", Pos: start(h), End: end(h)}
		if h.Param != nil {
			pn := b.pattern(h.Param, true)
			if _, ok := h.Param.(*ast.Identifier); ok {
				b.setJSDoc(pn, end(h.Param))
			}
			cc.add(pn)
		}
		sc := &Node{Kind: "Scope", Pos: start(body), End: end(body)}
		if b.quirks {
			// The catch block is the Scope created at "catch", and
			// statements() measures it from "{" to "}".
			sc.Pos = start(h)
			sc.End = sc.Pos + (end(body) - 1 - start(body))
		}
		b.statements(sc, body.Body, start(body)+1, end(body)-1, listBlock, 0)
		cc.add(sc)
		n.add(cc)
		n.Count = 1
		n.flags |= flagCatch
		n.End = cc.End
	}
	if s.Finalizer != nil {
		f := b.block("Scope", s.Finalizer.(*ast.BlockStatement), listBlock)
		n.add(f)
		n.End = f.End
		n.flags |= flagFinally
	}
	return n
}

// ---- functions and classes ----

// function translates a function declaration or expression, an arrow
// function or a method. Rhino's FunctionNode starts at "function", and
// the node of an arrow function at its parameters.
func (b *builder) function(f ast.Node, id ast.Node, params []ast.Node, body ast.Node, arrow, declaration bool) *Node {
	n := &Node{Kind: "FunctionNode", Pos: start(f), End: end(f)}
	if b.quirks && !arrow {
		// function() starts a generator at the "*" it matched.
		if t, ok := b.tok(b.tokenFrom(start(f))); ok && t.Value == "function" && b.isPunct(b.tokenFrom(start(f))+1, "*") {
			n.Pos = b.toks[b.tokenFrom(start(f))+1].Range[0]
		}
	}
	if declaration {
		n.flags |= flagDeclaration
	}
	if arrow {
		n.flags |= flagArrow
	}
	if id != nil {
		n.add(b.name(id))
		n.flags |= flagNamed
	}
	if arrow {
		b.arrowParams(n, f, params, body)
	} else {
		b.functionJSDoc(n, start(f))
		b.params(n, params, true)
	}
	b.functionDepth++
	defer func() { b.functionDepth-- }()
	if bs, ok := body.(*ast.BlockStatement); ok {
		n.add(b.block("Block", bs, listFunctionBody))
		b.takeJSDoc(end(bs))
		return n
	}
	// An expression closure: parseFunctionBody wraps the expression in a
	// ReturnStatement in a Block.
	e := b.expr(body, 0)
	b.semicolonJSDoc(e, body)
	b.takeJSDoc(b.tokenFrontier(b.outerEnd(body)))
	n.flags |= flagClosure
	blk := &Node{Kind: "Block", Pos: e.Pos, End: e.End}
	ret := &Node{Kind: "ReturnStatement", Pos: e.Pos, End: e.End, flags: flagResult}
	ret.add(e)
	blk.add(ret)
	n.add(blk)
	if b.quirks {
		// The Block and the function end at ts.tokenEnd, the end of the
		// token after the expression that the parser has peeked.
		blk.End = b.nextTokenEnd(e.End)
		n.End = blk.End
	} else {
		n.End = e.End
	}
	return n
}

// arrowParams adds the parameters of an arrow function. Rhino parses
// parenthesized parameters as a parenthesized expression (parenExpr),
// and arrowFunction gives the FunctionNode the JSDoc comment pending after
// "=>".
func (b *builder) arrowParams(n *Node, f ast.Node, params []ast.Node, body ast.Node) {
	arrow := b.tokenBefore(start(body))
	for arrow >= 0 && !b.isPunct(arrow, "=>") {
		arrow--
	}
	lp := b.tokenFrom(start(f))
	if t, ok := b.tok(lp); ok && t.Value == "async" {
		lp++
	}
	parens := b.isPunct(lp, "(")
	if parens {
		b.takeJSDoc(b.toks[lp].Range[1])
	}
	b.params(n, params, false)
	if arrow < 0 {
		return
	}
	if parens {
		if len(params) == 0 {
			// parenExpr peeks "=>" after "()".
			b.takeJSDoc(b.toks[arrow].Range[0] + 1)
		} else if rp := b.tokenBefore(b.toks[arrow].Range[0]); rp >= 0 {
			b.takeJSDoc(b.toks[rp].Range[1])
		}
	}
	b.setJSDoc(n, b.toks[arrow].Range[1])
}

// param translates a function parameter. A rest parameter is its name, as
// in Rhino; a default value is an Assignment.
func (b *builder) param(p ast.Node) *Node {
	switch p := p.(type) {
	case *ast.RestElement:
		return b.pattern(p.Argument, true)
	case *ast.TSParameterProperty:
		return b.param(p.Parameter)
	case *ast.ObjectPattern, *ast.ArrayPattern:
		// Parentheses around the only parameter are those of the
		// parameter list: Rhino's arrowFunction unwraps them.
		return b.destructuring(p, true)
	}
	return b.pattern(p, true)
}

// class maps a class to a FunctionNode named by the class, whose Block
// holds the members: a method, accessor or constructor is a FunctionNode
// named by its key, a field is an ObjectProperty of its key and value
// with the operator "=", a static block is a FunctionNode without a name.
// The superclass expression is a child between the name and the Block,
// and decorators are ExpressionStatements before what they decorate.
func (b *builder) class(c ast.Node, id, super, body ast.Node, decorators []ast.Node, declaration bool) *Node {
	n := &Node{Kind: "FunctionNode", Pos: b.afterDecorators(c, decorators), End: end(c), flags: flagClass}
	if declaration {
		n.flags |= flagDeclaration
	}
	b.functionDepth++
	var decorated []*Node
	for _, d := range decorators {
		decorated = append(decorated, b.decorator(d))
	}
	b.functionDepth--
	if id != nil {
		n.add(b.name(id))
		n.flags |= flagNamed
	}
	if super != nil {
		n.add(b.expr(super, 0))
	}
	cb := body.(*ast.ClassBody)
	blk := &Node{Kind: "Block", Pos: start(cb), End: end(cb)}
	b.functionDepth++
	defer func() { b.functionDepth-- }()
	for _, d := range decorated {
		blk.add(d)
	}
	b.classMembers(blk, cb.Body, start(cb)+1, end(cb)-1)
	n.add(blk)
	return n
}

func (b *builder) decorator(d ast.Node) *Node {
	e := b.expr(d.(*ast.Decorator).Expression, 0)
	s := &Node{Kind: "ExpressionStatement", Pos: e.Pos, End: e.End}
	s.add(e)
	return s
}

// afterDecorators is the start of a class or member without its
// decorators.
func (b *builder) afterDecorators(n ast.Node, decorators []ast.Node) int {
	pos := start(n)
	for _, d := range decorators {
		if end(d) > pos {
			pos = end(d)
		}
	}
	if pos != start(n) {
		if t, ok := b.tok(b.tokenFrom(pos)); ok {
			return t.Range[0]
		}
	}
	return pos
}

// classMembers adds the members of a class body; the comments between
// them become Comment nodes, as in a block.
func (b *builder) classMembers(blk *Node, members []ast.Node, from, to int) {
	for b.commentNext < len(b.comments) && b.comments[b.commentNext].Range[0] < from {
		b.commentNext++
	}
	flushComments := func(hi int) {
		for b.commentNext < len(b.comments) && b.comments[b.commentNext].Range[1] <= hi {
			c := b.comments[b.commentNext]
			blk.add(b.commentNode(c))
			b.commentNext++
		}
	}
	for _, m := range members {
		flushComments(start(m))
		for _, mn := range b.member(m) {
			blk.add(mn)
		}
		for b.commentNext < len(b.comments) && b.comments[b.commentNext].Range[0] < end(m) {
			b.commentNext++
		}
	}
	flushComments(to)
}

func (b *builder) member(m ast.Node) []*Node {
	var out []*Node
	decorate := func(ds []ast.Node) {
		for _, d := range ds {
			out = append(out, b.decorator(d))
		}
	}
	switch m := m.(type) {
	case *ast.MethodDefinition:
		decorate(m.Decorators)
		fe := m.Value.(*ast.FunctionExpression)
		fn := &Node{Kind: "FunctionNode", Pos: b.afterDecorators(m, m.Decorators), End: end(m)}
		if m.Computed {
			out = append(out, b.keyStatement(m.Key))
		} else {
			fn.add(b.propertyKeyName(m.Key))
			fn.flags |= flagNamed
		}
		switch m.Kind {
		case "get":
			fn.flags |= flagGetter
		case "set":
			fn.flags |= flagSetter
		}
		b.functionJSDoc(fn, end(m.Key))
		b.params(fn, fe.Params, true)
		if bs, ok := fe.Body.(*ast.BlockStatement); ok {
			b.functionDepth++
			fn.add(b.block("Block", bs, listFunctionBody))
			b.functionDepth--
			b.takeJSDoc(end(bs))
		}
		out = append(out, fn)
	case *ast.PropertyDefinition:
		decorate(m.Decorators)
		out = append(out, b.field(m, m.Key, m.Value, m.Computed, m.Decorators))
	case *ast.AccessorProperty:
		decorate(m.Decorators)
		out = append(out, b.field(m, m.Key, m.Value, m.Computed, m.Decorators))
	case *ast.StaticBlock:
		fn := &Node{Kind: "FunctionNode", Pos: start(m), End: end(m)}
		lb, _ := b.punctFrom(start(m), "{")
		blk := &Node{Kind: "Block", Pos: lb.Range[0], End: end(m)}
		b.functionDepth++
		b.statements(blk, m.Body, lb.Range[1], end(m)-1, listFunctionBody, 0)
		b.functionDepth--
		fn.add(blk)
		out = append(out, fn)
	}
	return out
}

func (b *builder) field(m ast.Node, key, value ast.Node, computed bool, decorators []ast.Node) *Node {
	p := &Node{Kind: "ObjectProperty", Pos: b.afterDecorators(m, decorators), End: end(m), Operator: "="}
	if computed {
		p.add(b.expr(key, 0))
	} else {
		p.add(b.propertyKeyName(key))
	}
	if value != nil {
		p.add(b.expr(value, 0))
	}
	return p
}

func (b *builder) keyStatement(key ast.Node) *Node {
	e := b.expr(key, 0)
	s := &Node{Kind: "ExpressionStatement", Pos: e.Pos, End: e.End}
	s.add(e)
	return s
}

// propertyKeyName is the Name of a member key; string and numeric keys
// become Names of their value.
func (b *builder) propertyKeyName(k ast.Node) *Node {
	switch k := k.(type) {
	case *ast.Identifier, *ast.PrivateIdentifier:
		return b.name(k)
	case *ast.Literal:
		return &Node{Kind: "Name", Identifier: literalKeyString(k), Pos: start(k), End: end(k)}
	}
	return b.expr(k, 0)
}

func literalKeyString(l *ast.Literal) string {
	switch v := l.Value.(type) {
	case string:
		return v
	}
	return l.Raw
}

// ---- names and patterns ----

func (b *builder) name(id ast.Node) *Node {
	var s string
	switch id := id.(type) {
	case *ast.Identifier:
		s = id.Name
	case *ast.PrivateIdentifier:
		s = "#" + id.Name
	case *ast.JSXIdentifier:
		s = id.Name
	default:
		return b.expr(id, 0)
	}
	// Name(pos, identifier) measures the identifier.
	return &Node{Kind: "Name", Identifier: s, Pos: start(id), End: start(id) + utf16Len(s)}
}

// pattern translates a binding or assignment target. top marks the
// pattern that Rhino's markDestructuring flags.
func (b *builder) pattern(p ast.Node, top bool) *Node {
	switch p := p.(type) {
	case *ast.Identifier:
		return b.name(p)
	case *ast.ObjectPattern, *ast.ArrayPattern:
		return b.parens(p, func() *Node { return b.destructuring(p, top) }, 0)
	case *ast.AssignmentPattern:
		l := b.pattern(p.Left, false)
		r := b.expr(p.Right, 0)
		n := &Node{Kind: "Assignment", Operator: "=", Pos: l.Pos, End: r.End}
		n.add(l)
		n.add(r)
		return n
	case *ast.RestElement:
		a := b.pattern(p.Argument, false)
		n := &Node{Kind: "UnaryExpression", Operator: "...", Pos: start(p), End: a.End}
		n.add(a)
		return n
	}
	return b.expr(p, 0)
}

// destructuring translates an object or array pattern without the
// parentheses around it.
func (b *builder) destructuring(p ast.Node, top bool) *Node {
	var n *Node
	switch p := p.(type) {
	case *ast.ObjectPattern:
		n = b.objectLike(p, p.Properties, true)
	case *ast.ArrayPattern:
		n = b.arrayLike(p, p.Elements, true)
	}
	if top {
		n.flags |= flagDestructuring
	}
	return n
}

// ---- expressions ----

// expr translates an expression and wraps it in a ParenthesizedExpression
// for each pair of parentheses around it. reserved is the number of
// those pairs that belong to the enclosing syntax (the parentheses of an
// if condition or of the only argument of a call).
func (b *builder) expr(e ast.Node, reserved int) *Node {
	if e == nil {
		return nil
	}
	return b.parens(e, func() *Node { return b.exprInner(e) }, reserved)
}

// parens translates an expression with inner and wraps it in a
// ParenthesizedExpression for each pair of parentheses around it but the
// reserved outer pairs. parenExpr takes the pending JSDoc comment after
// "(", before it parses the expression, or else after ")".
func (b *builder) parens(e ast.Node, inner func() *Node, reserved int) *Node {
	before := b.tokenBefore(start(e))
	after := b.tokenFrom(end(e))
	layers := 0
	for b.isPunct(before-layers, "(") && b.isPunct(after+layers, ")") {
		layers++
	}
	layers -= reserved
	type doc struct {
		text string
		ok   bool
	}
	docs := make([]doc, max(layers, 0))
	for i := layers - 1; i >= 0; i-- {
		docs[i].text, docs[i].ok = b.takeJSDoc(b.toks[before-i].Range[1])
	}
	n := inner()
	for i := 0; i < layers; i++ {
		open := b.toks[before-i]
		closeTok := b.toks[after+i]
		p := &Node{Kind: "ParenthesizedExpression", Pos: open.Range[0], End: closeTok.Range[1]}
		if !docs[i].ok {
			docs[i].text, docs[i].ok = b.takeJSDoc(closeTok.Range[1])
		}
		p.JsDoc, p.hasJsDoc = docs[i].text, docs[i].ok
		p.add(n)
		n = p
	}
	return n
}

func (b *builder) exprInner(e ast.Node) *Node {
	switch e := e.(type) {
	case *ast.Identifier:
		return b.name(e)
	case *ast.PrivateIdentifier:
		return b.name(e)
	case *ast.Literal:
		return b.literal(e)
	case *ast.ThisExpression:
		return &Node{Kind: "KeywordLiteral", Literal: "this", Pos: start(e), End: end(e)}
	case *ast.Super:
		return &Node{Kind: "KeywordLiteral", Literal: "super", Pos: start(e), End: end(e)}
	case *ast.TemplateLiteral:
		return b.template(e)
	case *ast.TaggedTemplateExpression:
		tag := b.expr(e.Tag, 0)
		n := &Node{Kind: "TaggedTemplateLiteral", Pos: tag.Pos, End: end(e)}
		if b.quirks {
			// taggedTemplateLiteral creates the node without bounds.
			n.Pos, n.End = -1, 0
		}
		n.add(tag)
		n.add(b.template(e.Quasi.(*ast.TemplateLiteral)))
		return n
	case *ast.ArrayExpression:
		return b.arrayLike(e, e.Elements, false)
	case *ast.ObjectExpression:
		return b.objectLike(e, e.Properties, false)
	case *ast.FunctionExpression:
		return b.function(e, e.ID, e.Params, e.Body, false, false)
	case *ast.ArrowFunctionExpression:
		return b.function(e, nil, e.Params, e.Body, true, false)
	case *ast.ClassExpression:
		return b.class(e, e.ID, e.SuperClass, e.Body, e.Decorators, false)
	case *ast.MemberExpression:
		obj := b.expr(e.Object, 0)
		if e.Computed {
			prop := b.expr(e.Property, 0)
			n := &Node{Kind: "ElementGet", Pos: obj.Pos, End: end(e)}
			n.add(obj)
			n.add(prop)
			return n
		}
		prop := b.name(e.Property)
		n := &Node{Kind: "PropertyGet", Pos: obj.Pos, End: prop.End, NullOperator: true}
		n.add(obj)
		n.add(prop)
		return n
	case *ast.ChainExpression:
		return b.exprInner(e.Expression)
	case *ast.CallExpression:
		callee := b.expr(e.Callee, 0)
		n := &Node{Kind: "FunctionCall", Pos: callee.Pos, End: end(e), Count: len(e.Arguments)}
		n.add(callee)
		b.arguments(n, e.Arguments)
		return n
	case *ast.NewExpression:
		n := &Node{Kind: "NewExpression", Pos: start(e), End: end(e), Count: len(e.Arguments)}
		n.add(b.expr(e.Callee, 0))
		b.arguments(n, e.Arguments)
		return n
	case *ast.ImportExpression:
		n := &Node{Kind: "FunctionCall", Pos: start(e), End: end(e)}
		n.add(&Node{Kind: "Name", Identifier: "import", Pos: start(e), End: start(e) + len("import")})
		args := []ast.Node{e.Source}
		if e.Options != nil {
			args = append(args, e.Options)
		}
		n.Count = len(args)
		b.arguments(n, args)
		return n
	case *ast.UnaryExpression:
		a := b.expr(e.Argument, 0)
		n := &Node{Kind: "UnaryExpression", Operator: e.Operator, Pos: start(e), End: a.End}
		if b.quirks {
			// UnaryExpression(operator, position, operand) starts the
			// node at its operand.
			n.Pos = a.Pos
		}
		n.add(a)
		return n
	case *ast.AwaitExpression:
		a := b.expr(e.Argument, 0)
		n := &Node{Kind: "UnaryExpression", Operator: "await", Pos: start(e), End: a.End}
		n.add(a)
		return n
	case *ast.SpreadElement:
		a := b.expr(e.Argument, 0)
		n := &Node{Kind: "UnaryExpression", Operator: "...", Pos: start(e), End: a.End}
		n.add(a)
		return n
	case *ast.UpdateExpression:
		a := b.expr(e.Argument, 0)
		n := &Node{Kind: "UpdateExpression", Operator: e.Operator}
		if e.Prefix {
			n.Pos, n.End = start(e), a.End
		} else {
			n.Pos, n.End = a.Pos, end(e)
			n.flags |= flagPostfix
		}
		n.add(a)
		return n
	case *ast.BinaryExpression:
		return b.infix("InfixExpression", e.Operator, b.expr(e.Left, 0), b.expr(e.Right, 0))
	case *ast.LogicalExpression:
		if e.Operator == "&&" || e.Operator == "||" {
			return b.rightAssociative(e)
		}
		return b.infix("InfixExpression", e.Operator, b.expr(e.Left, 0), b.expr(e.Right, 0))
	case *ast.AssignmentExpression:
		var left *Node
		switch e.Left.(type) {
		case *ast.ObjectPattern, *ast.ArrayPattern:
			left = b.pattern(e.Left, true)
		default:
			left = b.expr(e.Left, 0)
		}
		doc, ok := b.takeJSDoc(b.tokenFrontier(b.outerEnd(e.Left)))
		right := b.expr(e.Right, 0)
		b.semicolonJSDoc(right, e.Right)
		n := b.infix("Assignment", e.Operator, left, right)
		n.JsDoc, n.hasJsDoc = doc, ok
		return n
	case *ast.SequenceExpression:
		n := b.expr(e.Expressions[0], 0)
		for _, x := range e.Expressions[1:] {
			n = b.infix("InfixExpression", ",", n, b.expr(x, 0))
		}
		return n
	case *ast.ConditionalExpression:
		t := b.expr(e.Test, 0)
		c := b.expr(e.Consequent, 0)
		f := b.expr(e.Alternate, 0)
		b.semicolonJSDoc(f, e.Alternate)
		n := &Node{Kind: "ConditionalExpression", Pos: t.Pos, End: f.End}
		n.add(t)
		n.add(c)
		n.add(f)
		return n
	case *ast.YieldExpression:
		n := &Node{Kind: "Yield", Pos: start(e), End: end(e)}
		if e.Argument != nil {
			a := b.expr(e.Argument, 0)
			n.add(a)
			n.End = a.End
		}
		return n
	case *ast.MetaProperty:
		m := b.name(e.Meta)
		p := b.name(e.Property)
		n := &Node{Kind: "PropertyGet", Pos: m.Pos, End: p.End, NullOperator: true}
		n.add(m)
		n.add(p)
		return n
	case *ast.JSXElement, *ast.JSXFragment:
		return b.jsx(e)
	case *ast.ObjectPattern, *ast.ArrayPattern, *ast.AssignmentPattern, *ast.RestElement:
		return b.pattern(e, false)
	case *ast.TSAsExpression:
		return b.expr(e.Expression, 0)
	case *ast.TSNonNullExpression:
		return b.expr(e.Expression, 0)
	}
	return &Node{Kind: "EmptyExpression", Pos: start(e), End: end(e)}
}

// rightAssociative translates a chain of "&&" or "||" operators as
// Rhino's orExpr and andExpr parse it, from the right: a || b || c is
// a || (b || c).
func (b *builder) rightAssociative(e *ast.LogicalExpression) *Node {
	operands := []ast.Node{e.Right}
	var left ast.Node = e.Left
	for {
		l, ok := left.(*ast.LogicalExpression)
		if !ok || l.Operator != e.Operator || b.parenthesized(l) {
			break
		}
		operands = append(operands, l.Right)
		left = l.Left
	}
	operands = append(operands, left)
	// Translate the operands in source order, so that the comments of
	// their statement lists are taken in order.
	nodes := make([]*Node, len(operands))
	for i := len(operands) - 1; i >= 0; i-- {
		nodes[i] = b.expr(operands[i], 0)
	}
	n := nodes[0]
	for _, o := range nodes[1:] {
		n = b.infix("InfixExpression", e.Operator, o, n)
	}
	return n
}

// parenthesized reports whether an expression is in parentheses.
func (b *builder) parenthesized(e ast.Node) bool {
	return b.isPunct(b.tokenBefore(start(e)), "(") && b.isPunct(b.tokenFrom(end(e)), ")")
}

func (b *builder) infix(kind, op string, l, r *Node) *Node {
	n := &Node{Kind: kind, Operator: op, Pos: l.Pos, End: r.End}
	n.add(l)
	n.add(r)
	return n
}

// arguments adds the arguments of a call. The parentheses of a call with
// one argument belong to the call.
func (b *builder) arguments(n *Node, args []ast.Node) {
	reserved := 0
	if len(args) == 1 {
		reserved = 1
	}
	for _, a := range args {
		n.add(b.expr(a, reserved))
	}
}

func (b *builder) literal(l *ast.Literal) *Node {
	pos := start(l)
	switch {
	case l.Regex != nil:
		return &Node{Kind: "RegExpLiteral", Pos: pos, End: end(l), Value: l.Regex.Pattern, Flags: l.Regex.Flags}
	case l.Bigint != "":
		v := lowerPrefix(l.Raw)
		return &Node{Kind: "BigIntLiteral", Pos: pos, End: pos + utf16Len(v), Value: v}
	}
	switch v := l.Value.(type) {
	case string:
		q := '"'
		if raw := l.Raw; len(raw) > 0 {
			q = rune(raw[0])
		}
		return &Node{Kind: "StringLiteral", Pos: pos, End: end(l), Value: v, Quote: q}
	case bool:
		lit := "false"
		if v {
			lit = "true"
		}
		return &Node{Kind: "KeywordLiteral", Literal: lit, Pos: pos, End: end(l)}
	case nil:
		return &Node{Kind: "KeywordLiteral", Literal: "null", Pos: pos, End: end(l)}
	case float64:
		s := lowerPrefix(l.Raw)
		return &Node{Kind: "NumberLiteral", Pos: pos, End: pos + utf16Len(s), Value: s, Number: v}
	}
	return &Node{Kind: "KeywordLiteral", Literal: "null", Pos: pos, End: end(l)}
}

// lowerPrefix writes the radix prefix of a numeric literal in lower case,
// as Rhino's createNumericLiteral prepends "0x", "0o" or "0b".
func lowerPrefix(raw string) string {
	if len(raw) > 1 && raw[0] == '0' {
		switch raw[1] {
		case 'X', 'O', 'B':
			return "0" + strings.ToLower(raw[1:2]) + raw[2:]
		}
	}
	return raw
}

func (b *builder) template(t *ast.TemplateLiteral) *Node {
	n := &Node{Kind: "TemplateLiteral", Pos: start(t), End: end(t)}
	for i, q := range t.Quasis {
		q := q.(*ast.TemplateElement)
		// The characters start after "`" or "}".
		p := start(q) + 1
		c := &Node{Kind: "TemplateCharacters", Pos: p, End: p + utf16Len(q.Value.Raw)}
		if q.Value.Cooked == nil {
			c.NullValue = true
		} else {
			c.Value = *q.Value.Cooked
		}
		n.add(c)
		if i < len(t.Expressions) {
			n.add(b.expr(t.Expressions[i], 0))
		}
	}
	return n
}

// arrayLike translates an array literal or pattern. A hole is an
// EmptyExpression at the comma that follows it.
func (b *builder) arrayLike(e ast.Node, elems []ast.Node, pattern bool) *Node {
	n := &Node{Kind: "ArrayLiteral", Pos: start(e), End: end(e)}
	pos := start(e) + 1
	for _, el := range elems {
		if el == nil {
			comma, _ := b.punctFrom(pos, ",")
			n.add(&Node{Kind: "EmptyExpression", Pos: comma.Range[0], End: comma.Range[0] + 1})
			pos = comma.Range[1]
			continue
		}
		if pattern {
			n.add(b.pattern(el, false))
		} else {
			n.add(b.expr(el, 0))
		}
		pos = end(el)
		if comma, ok := b.tok(b.tokenFrom(pos)); ok && comma.Value == "," {
			pos = comma.Range[1]
		}
	}
	if b.isPunct(b.tokenBefore(end(e)-1), ",") {
		n.flags |= flagTrailingComma
	}
	return n
}

func (b *builder) objectLike(e ast.Node, props []ast.Node, pattern bool) *Node {
	n := &Node{Kind: "ObjectLiteral", Pos: start(e), End: end(e)}
	b.setJSDoc(n, start(e)+1)
	// objectLiteral takes the pending JSDoc comment for each property
	// after it peeks the token or comment that follows "{" or ",", and
	// again after the property.
	from := start(e) + 1
	for _, p := range props {
		doc, ok := b.takeJSDoc(b.peekFrontier(from))
		op := b.property(p, pattern)
		if pr, isProp := p.(*ast.Property); isProp && op.Kind == "ObjectProperty" && len(op.Children) > 0 {
			key := op.Children[0]
			key.JsDoc, key.hasJsDoc = doc, ok
			if pr.Method || pr.Kind == "get" || pr.Kind == "set" {
				b.takeJSDoc(end(p))
			} else {
				b.takeJSDoc(b.tokenFrontier(end(p)))
			}
		} else {
			b.takeJSDoc(b.tokenFrontier(end(p)))
		}
		n.add(op)
		from = end(p)
		if t, ok := b.tok(b.tokenFrom(from)); ok && t.Value == "," {
			from = t.Range[1]
		}
	}
	if len(props) == 0 || b.isPunct(b.tokenBefore(end(e)-1), ",") {
		// The loop peeks "}" once more.
		b.takeJSDoc(b.peekFrontier(from))
	}
	if b.isPunct(b.tokenBefore(end(e)-1), ",") {
		n.flags |= flagTrailingComma
	}
	return n
}

func (b *builder) value(v ast.Node, pattern bool) *Node {
	if pattern {
		return b.pattern(v, false)
	}
	return b.expr(v, 0)
}

func (b *builder) property(p ast.Node, pattern bool) *Node {
	switch p := p.(type) {
	case *ast.Property:
		var key *Node
		if p.Computed {
			key = b.expr(p.Key, 0)
		} else {
			key = b.propertyKey(p.Key)
		}
		switch {
		case p.Kind == "get" || p.Kind == "set" || p.Method:
			fe := p.Value.(*ast.FunctionExpression)
			op := &Node{Kind: "ObjectProperty", Pos: start(p), End: end(p)}
			fn := &Node{Kind: "FunctionNode", Pos: start(fe), End: end(fe)}
			switch p.Kind {
			case "get":
				op.flags |= flagGetter
				op.NullOperator = true
				fn.flags |= flagGetter
				// function() starts the getter at the token it last
				// scanned, the property name.
				fn.Pos = key.Pos
			case "set":
				op.flags |= flagSetter
				op.NullOperator = true
				fn.flags |= flagSetter
				fn.Pos = key.Pos
			default:
				if lp, ok := b.punctFrom(end(p.Key), "("); ok {
					fn.Pos = lp.Range[0]
				}
			}
			b.functionJSDoc(fn, end(p.Key))
			b.params(fn, fe.Params, true)
			if bs, ok := fe.Body.(*ast.BlockStatement); ok {
				b.functionDepth++
				fn.add(b.block("Block", bs, listFunctionBody))
				b.functionDepth--
				b.takeJSDoc(end(bs))
			}
			op.add(key)
			op.add(fn)
			return op
		case p.Shorthand:
			op := &Node{Kind: "ObjectProperty", Operator: ":", Pos: key.Pos, End: key.End}
			op.add(key)
			if ap, ok := p.Value.(*ast.AssignmentPattern); ok {
				v := b.pattern(ap, false)
				op.add(v)
				op.End = v.End
			} else {
				op.add(&Node{Kind: "Name", Identifier: key.Identifier, Pos: key.Pos, End: key.End})
			}
			return op
		default:
			v := b.value(p.Value, pattern)
			op := &Node{Kind: "ObjectProperty", Operator: ":", Pos: key.Pos, End: v.End}
			op.add(key)
			op.add(v)
			return op
		}
	case *ast.SpreadElement:
		u := b.exprInner(p)
		op := &Node{Kind: "ObjectProperty", Operator: "...", Pos: u.Pos, End: u.End}
		op.add(u)
		return op
	case *ast.RestElement:
		u := b.pattern(p, false)
		op := &Node{Kind: "ObjectProperty", Operator: "...", Pos: u.Pos, End: u.End}
		op.add(u)
		return op
	}
	return b.expr(p, 0)
}

// propertyKey is the key of an object literal property: a Name, a
// StringLiteral or a NumberLiteral (Parser.objliteralProperty).
func (b *builder) propertyKey(k ast.Node) *Node {
	switch k := k.(type) {
	case *ast.Identifier, *ast.PrivateIdentifier:
		return b.name(k)
	case *ast.Literal:
		return b.literal(k)
	}
	return b.expr(k, 0)
}

// jsx maps a JSX element to an XmlLiteral: XmlString nodes for the text
// between the expressions in braces, and an XmlExpression for each of
// them, as Rhino represents an E4X literal.
func (b *builder) jsx(e ast.Node) *Node {
	n := &Node{Kind: "XmlLiteral", Pos: start(e), End: end(e)}
	type hole struct {
		node ast.Node
		attr bool
	}
	var holes []hole
	var walk func(x ast.Node, attr bool)
	walk = func(x ast.Node, attr bool) {
		switch x := x.(type) {
		case *ast.JSXExpressionContainer, *ast.JSXSpreadAttribute, *ast.JSXSpreadChild:
			holes = append(holes, hole{x, attr})
			return
		case *ast.JSXAttribute:
			if x.Value != nil {
				walk(x.Value, true)
			}
			return
		}
		x.EachChild(func(c ast.Node) { walk(c, attr) })
	}
	walk(e, false)
	pos := start(e)
	for _, h := range holes {
		if start(h.node) > pos {
			n.add(&Node{Kind: "XmlString", Pos: pos, End: start(h.node), Value: b.doc.slice(pos, start(h.node))})
		}
		x := &Node{Kind: "XmlExpression", Pos: start(h.node), End: end(h.node)}
		if h.attr {
			x.flags |= flagXMLAttribute
		}
		switch hn := h.node.(type) {
		case *ast.JSXExpressionContainer:
			if _, empty := hn.Expression.(*ast.JSXEmptyExpression); empty {
				x.add(&Node{Kind: "EmptyExpression", Pos: start(hn) + 1, End: end(hn) - 1})
			} else {
				x.add(b.expr(hn.Expression, 0))
			}
		case *ast.JSXSpreadAttribute:
			a := b.expr(hn.Argument, 0)
			u := &Node{Kind: "UnaryExpression", Operator: "...", Pos: start(hn) + 1, End: a.End}
			u.add(a)
			x.add(u)
		case *ast.JSXSpreadChild:
			x.add(b.expr(hn.Expression, 0))
		}
		n.add(x)
		pos = end(h.node)
	}
	if end(e) > pos {
		n.add(&Node{Kind: "XmlString", Pos: pos, End: end(e), Value: b.doc.slice(pos, end(e))})
	}
	return n
}

const (
	flagDeclaration nodeFlags = 1 << 28
	flagArrow       nodeFlags = 1 << 29
	flagClass       nodeFlags = 1 << 30
)
