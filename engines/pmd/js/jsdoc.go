package js

import (
	"sort"
	"strings"

	"github.com/octoberswimmer/skyfire/estree/ast"
)

// The JsDoc attribute. Rhino's parser keeps the last JSDoc comment (a
// block comment that starts with "/**") that its token stream has scanned
// (Parser.recordComment) and hands it to the node it creates at some
// points of the parse (Parser.getAndResetJsDoc), which also forgets it.
// Comments are scanned when the parser peeks the token after them, so
// which comment a node gets depends on how far the parser has read when it
// creates the node. The builder calls takeJSDoc at the points where
// Rhino's parser calls getAndResetJsDoc, in the same order, with the
// position up to which Rhino has scanned the comments at that point:
//
//   - function(): the FunctionNode, after the "(" of the parameters;
//     each parameter name after the name (parseFunctionParams); and
//     nothing at the "}" of the body (parseFunctionBody)
//   - arrowFunction(): the FunctionNode, after "=>"
//   - variables(): the VariableDeclaration after "var" or "const" (after
//     the token that follows "let"), each VariableInitializer after its
//     name or pattern
//   - assignExpr(): the Assignment after its left side, or, for an
//     expression followed by ";", the expression (only when a comment is
//     pending)
//   - parenExpr(): the ParenthesizedExpression after "(", or else after
//     ")"
//   - objectLiteral(): the ObjectLiteral after "{", each property name
//     after the token or comment that follows "{" or ",", and nothing
//     after the property
//   - tryStatement(): the TryStatement after "try", the catch parameter
//     after its name; withStatement(): the WithStatement after "with"

// isJSDoc reports whether Rhino's TokenStream marks a comment as JSDoc.
func (b *builder) isJSDoc(c ast.Comment) bool {
	return c.Type == "Block" && strings.HasPrefix(b.commentText(c), "/**")
}

// takeJSDoc is Parser.getAndResetJsDoc when the comments that start before
// frontier have been scanned: the last JSDoc comment scanned since the
// previous call.
func (b *builder) takeJSDoc(frontier int) (string, bool) {
	doc, found := "", false
	for b.jsdocNext < len(b.comments) && b.comments[b.jsdocNext].Range[0] < frontier {
		c := b.comments[b.jsdocNext]
		if b.isJSDoc(c) {
			doc, found = b.commentText(c), true
		}
		b.jsdocNext++
	}
	return doc, found
}

// setJSDoc gives n the comment takeJSDoc returns.
func (b *builder) setJSDoc(n *Node, frontier int) {
	if doc, ok := b.takeJSDoc(frontier); ok {
		n.JsDoc, n.hasJsDoc = doc, true
	}
}

// peekFrontier is the scan position after the parser peeked the token
// after pos: Parser.peekToken stops at the first comment.
func (b *builder) peekFrontier(pos int) int {
	next := b.tokenFrontier(pos)
	k := sort.Search(len(b.comments), func(j int) bool { return b.comments[j].Range[0] >= pos })
	if k < len(b.comments) && b.comments[k].Range[0] < next {
		return b.comments[k].Range[0] + 1
	}
	return next
}

// tokenFrontier is the scan position after the parser read up to the
// first token after pos, past the comments before it.
func (b *builder) tokenFrontier(pos int) int {
	if t, ok := b.tok(b.tokenFrom(pos)); ok {
		return t.Range[0] + 1
	}
	return b.doc.length() + 1
}

// outerEnd is the end of an expression with the parentheses around it.
func (b *builder) outerEnd(e ast.Node) int {
	before, after := b.tokenBefore(start(e)), b.tokenFrom(end(e))
	layers := 0
	for b.isPunct(before-layers, "(") && b.isPunct(after+layers, ")") {
		layers++
	}
	if layers == 0 {
		return end(e)
	}
	return b.toks[after+layers-1].Range[1]
}

// semicolonJSDoc is the end of Parser.assignExpr for the expression e
// (translated to n) when it is not an assignment or an arrow function:
// when the token after it is ";", a pending JSDoc comment goes to the
// expression. Of a comma expression, assignExpr parses each operand.
func (b *builder) semicolonJSDoc(n *Node, e ast.Node) {
	if e == nil || n == nil {
		return
	}
	if !b.parenthesized(e) {
		switch e := e.(type) {
		case *ast.AssignmentExpression, *ast.ArrowFunctionExpression:
			return
		case *ast.SequenceExpression:
			if len(n.Children) == 2 {
				b.semicolonJSDoc(n.Children[1], e.Expressions[len(e.Expressions)-1])
			}
			return
		}
	}
	i := b.tokenFrom(b.outerEnd(e))
	if b.isPunct(i, ";") {
		b.setJSDoc(n, b.toks[i].Range[0]+1)
	}
}

// functionJSDoc gives a FunctionNode of function() the comment pending
// after the "(" of its parameters, at or after pos.
func (b *builder) functionJSDoc(n *Node, pos int) {
	if lp, ok := b.punctFrom(pos, "("); ok {
		b.setJSDoc(n, lp.Range[1])
	}
}

// params adds the parameters of a function. parseFunctionParams takes the
// pending JSDoc comment after each parameter name; arrowFunctionParams,
// for an arrow function, does not.
func (b *builder) params(n *Node, params []ast.Node, names bool) {
	for _, p := range params {
		pn := b.param(p)
		n.add(pn)
		if !names {
			continue
		}
		id := p
		switch q := p.(type) {
		case *ast.RestElement:
			id = q.Argument
		case *ast.AssignmentPattern:
			id = q.Left
		}
		if _, ok := id.(*ast.Identifier); ok {
			name := pn
			if _, ok := p.(*ast.AssignmentPattern); ok && len(pn.Children) > 0 {
				name = pn.Children[0]
			}
			b.setJSDoc(name, end(id))
		}
	}
	n.Count = len(params)
}
