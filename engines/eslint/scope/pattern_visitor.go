package scope

import "github.com/octoberswimmer/skyfire/estree/ast"

// patternInfo is the information that the pattern visitor passes with each
// identifier.
type patternInfo struct {
	// topLevel is true when the identifier is the whole pattern.
	topLevel bool
	// rest is true when the identifier is the argument of a rest element.
	rest bool
	// assignments are the AssignmentPattern and AssignmentExpression nodes
	// that enclose the identifier, outermost first.
	assignments []ast.Node
}

// isPattern reports whether node may be a pattern (eslint-scope's
// PatternVisitor.isPattern).
func isPattern(node ast.Node) bool {
	if node == nil {
		return false
	}
	switch node.Type() {
	case "Identifier", "ObjectPattern", "ArrayPattern", "SpreadElement", "RestElement", "AssignmentPattern":
		return true
	}
	return false
}

// patternVisitor ports eslint-scope's PatternVisitor, the subclass of
// @babel/eslint-parser when babel is set, and the PatternVisitor of
// @typescript-eslint/scope-manager when ts is set.
type patternVisitor struct {
	keyVisitor
	babel          bool
	ts             bool
	rootPattern    ast.Node
	callback       func(ast.Node, patternInfo)
	assignments    []ast.Node
	rightHandNodes []ast.Node
	restElements   []*ast.RestElement
}

func newPatternVisitor(r *referencer, rootPattern ast.Node, callback func(ast.Node, patternInfo)) *patternVisitor {
	return &patternVisitor{
		keyVisitor:  r.keyVisitor,
		babel:       r.babel,
		rootPattern: rootPattern,
		callback:    callback,
	}
}

func (p *patternVisitor) visit(node ast.Node) {
	if node == nil {
		return
	}
	switch n := node.(type) {
	case *ast.Identifier:
		rest := false
		if len(p.restElements) > 0 {
			rest = p.restElements[len(p.restElements)-1].Argument == node
		}
		p.callback(node, patternInfo{
			topLevel:    node == p.rootPattern,
			rest:        rest,
			assignments: p.assignments,
		})
	case *ast.Property:
		// A computed key is a right hand node. The value is the pattern;
		// for a shorthand property it is the key itself, or an
		// AssignmentPattern whose left side is the key.
		if n.Computed {
			p.rightHandNodes = append(p.rightHandNodes, n.Key)
		}
		p.visit(n.Value)
	case *ast.ArrayPattern:
		for _, e := range n.Elements {
			p.visit(e)
		}
	case *ast.ObjectPattern:
		if p.babel {
			for _, e := range n.Properties {
				p.visit(e)
			}
		} else {
			p.eachChild(n, p.visit)
		}
	case *ast.AssignmentPattern:
		p.assignments = append(p.assignments, n)
		p.visit(n.Left)
		p.rightHandNodes = append(p.rightHandNodes, n.Right)
		p.assignments = p.assignments[:len(p.assignments)-1]
	case *ast.RestElement:
		p.restElements = append(p.restElements, n)
		p.visit(n.Argument)
		p.restElements = p.restElements[:len(p.restElements)-1]
	case *ast.MemberExpression:
		// The object is read; the write goes to its property.
		if n.Computed {
			p.rightHandNodes = append(p.rightHandNodes, n.Property)
		}
		p.rightHandNodes = append(p.rightHandNodes, n.Object)
	// ForInStatement.left and AssignmentExpression.left may also hold the
	// expression forms of patterns that old parsers produced.
	case *ast.SpreadElement:
		p.visit(n.Argument)
	case *ast.ArrayExpression:
		for _, e := range n.Elements {
			p.visit(e)
		}
	case *ast.AssignmentExpression:
		p.assignments = append(p.assignments, n)
		p.visit(n.Left)
		p.rightHandNodes = append(p.rightHandNodes, n.Right)
		p.assignments = p.assignments[:len(p.assignments)-1]
	case *ast.CallExpression:
		p.rightHandNodes = append(p.rightHandNodes, n.Arguments...)
		p.visit(n.Callee)
	case *ast.Decorator, *ast.TSTypeAnnotation:
		if !p.ts {
			p.eachChild(node, p.visit)
		}
	default:
		p.eachChild(node, p.visit)
	}
}
