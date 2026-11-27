package codepath

import (
	"fmt"
	"math"
	"math/big"
	"regexp"

	"github.com/octoberswimmer/skyfire/estree/ast"
)

// Names of the code path events, which are the method names of call
// steps.
const (
	OnCodePathStart                   = "onCodePathStart"
	OnCodePathEnd                     = "onCodePathEnd"
	OnCodePathSegmentStart            = "onCodePathSegmentStart"
	OnCodePathSegmentEnd              = "onCodePathSegmentEnd"
	OnCodePathSegmentLoop             = "onCodePathSegmentLoop"
	OnUnreachableCodePathSegmentStart = "onUnreachableCodePathSegmentStart"
	OnUnreachableCodePathSegmentEnd   = "onUnreachableCodePathSegmentEnd"
)

// StepKind is the kind of a Step.
type StepKind int

const (
	// EnterNode visits a node before its children (ESLint's phase 1).
	EnterNode StepKind = iota + 1
	// ExitNode visits a node after its children (ESLint's phase 2).
	ExitNode
	// CallMethod calls the listeners of a code path event.
	CallMethod
)

// Step is one step of the traversal.
type Step struct {
	Kind StepKind
	// Node is the visited node for EnterNode and ExitNode, and the node
	// argument of the event for CallMethod.
	Node ast.Node
	// Method is the event name of a CallMethod step, such as
	// OnCodePathStart.
	Method string
	// CodePath is the code path of OnCodePathStart and OnCodePathEnd.
	CodePath *CodePath
	// Segment is the segment of the segment start and end events.
	Segment *CodePathSegment
	// FromSegment and ToSegment are the segments of OnCodePathSegmentLoop.
	FromSegment *CodePathSegment
	ToSegment   *CodePathSegment
}

// Args returns the arguments of a CallMethod step in the order ESLint
// passes them to listeners, or the node of a visit step.
func (s Step) Args() []any {
	switch s.Kind {
	case CallMethod:
		switch s.Method {
		case OnCodePathStart, OnCodePathEnd:
			return []any{s.CodePath, s.Node}
		case OnCodePathSegmentLoop:
			return []any{s.FromSegment, s.ToSegment, s.Node}
		default:
			return []any{s.Segment, s.Node}
		}
	default:
		return []any{s.Node}
	}
}

// ChildrenFunc calls f for each child of node in traversal order.
type ChildrenFunc func(node ast.Node, f func(child ast.Node))

// Option configures Steps.
type Option func(*options)

type options struct {
	children ChildrenFunc
}

// WithChildren makes Steps traverse the children that children reports
// instead of the ones ast.Node.EachChild reports (typescript-eslint visitor
// key order). Use it to traverse with other visitor keys, as ESLint does
// for a parser that provides its own.
func WithChildren(children ChildrenFunc) Option {
	return func(o *options) { o.children = children }
}

// WithVisitorKeys makes Steps traverse the children named by keys, a map
// from node type to property names such as a parser's visitorKeys. Node
// types that keys does not have are traversed with ast.Node.EachChild.
func WithVisitorKeys(keys map[string][]string) Option {
	return WithChildren(func(n ast.Node, f func(ast.Node)) {
		names, ok := keys[n.Type()]
		if !ok {
			n.EachChild(f)
			return
		}
		for _, name := range names {
			v, _ := n.Prop(name)
			switch v := v.(type) {
			case ast.Node:
				if v != nil {
					f(v)
				}
			case []ast.Node:
				for _, c := range v {
					if c != nil {
						f(c)
					}
				}
			}
		}
	})
}

// Steps traverses program and returns the steps of ESLint's
// SourceCode.traverse(). It returns an error where ESLint's analysis
// throws, which happens only for trees that a parser does not produce.
func Steps(program ast.Node, opts ...Option) (steps []Step, err error) {
	o := options{children: func(n ast.Node, f func(ast.Node)) { n.EachChild(f) }}
	for _, opt := range opts {
		opt(&o)
	}
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(error); ok {
				err = fmt.Errorf("code path analysis: %w", e)
			} else {
				err = fmt.Errorf("code path analysis: %v", r)
			}
			steps = nil
		}
	}()

	a := &analyzer{idGenerator: newIDGenerator("s")}
	analyze := program != nil && program.Type() == "Program"
	var walk func(node, parent ast.Node)
	walk = func(node, parent ast.Node) {
		if analyze {
			a.enterNode(node, parent)
		}
		a.steps = append(a.steps, Step{Kind: EnterNode, Node: node})
		if analyze {
			a.currentNode = nil
		}
		o.children(node, func(child ast.Node) {
			if child != nil {
				walk(child, node)
			}
		})
		if analyze {
			a.leaveNode(node, parent)
		} else {
			a.steps = append(a.steps, Step{Kind: ExitNode, Node: node})
		}
	}
	if program != nil {
		walk(program, nil)
	}
	return a.steps, nil
}

type analyzer struct {
	steps       []Step
	codePath    *CodePath
	idGenerator *idGenerator
	currentNode ast.Node
}

func (a *analyzer) emitPath(method string, cp *CodePath, node ast.Node) {
	a.steps = append(a.steps, Step{Kind: CallMethod, Method: method, CodePath: cp, Node: node})
}

func (a *analyzer) emitSegment(method string, s *CodePathSegment, node ast.Node) {
	a.steps = append(a.steps, Step{Kind: CallMethod, Method: method, Segment: s, Node: node})
}

func (a *analyzer) onLooped(from, to *CodePathSegment) {
	if from.Reachable && to.Reachable {
		a.steps = append(a.steps, Step{Kind: CallMethod, Method: OnCodePathSegmentLoop, FromSegment: from, ToSegment: to, Node: a.currentNode})
	}
}

// enterNode updates the state for the position of node in its parent and
// for node itself, emitting the code path events; the caller then adds the
// enter step.
func (a *analyzer) enterNode(node, parent ast.Node) {
	a.currentNode = node
	if parent != nil {
		a.preprocess(node, parent)
	}
	a.processCodePathToEnter(node, parent)
}

func (a *analyzer) leaveNode(node, parent ast.Node) {
	a.currentNode = node
	a.processCodePathToExit(node, parent)
	a.steps = append(a.steps, Step{Kind: ExitNode, Node: node})
	a.postprocess(node, parent)
	a.currentNode = nil
}

// forwardCurrentToHead makes the head segments of the fork context the
// current segments, emitting end events for the segments that stop being
// current and start events for the ones that become current.
func (a *analyzer) forwardCurrentToHead(node ast.Node) {
	state := a.codePath.state
	current := state.currentSegments
	head := state.headSegments()
	end := max(len(current), len(head))

	for i := 0; i < end; i++ {
		c, h := segmentAt(current, i), segmentAt(head, i)
		if c != h && c != nil {
			if c.Reachable {
				a.emitSegment(OnCodePathSegmentEnd, c, node)
			} else {
				a.emitSegment(OnUnreachableCodePathSegmentEnd, c, node)
			}
		}
	}

	state.currentSegments = head

	for i := 0; i < end; i++ {
		c, h := segmentAt(current, i), segmentAt(head, i)
		if c != h && h != nil {
			markUsed(h)
			if h.Reachable {
				a.emitSegment(OnCodePathSegmentStart, h, node)
			} else {
				a.emitSegment(OnUnreachableCodePathSegmentStart, h, node)
			}
		}
	}
}

func segmentAt(segments []*CodePathSegment, i int) *CodePathSegment {
	if i < len(segments) {
		return segments[i]
	}
	return nil
}

// leaveFromCurrentSegment ends the current segments at the end of a code
// path.
func (a *analyzer) leaveFromCurrentSegment(node ast.Node) {
	state := a.codePath.state
	for _, s := range state.currentSegments {
		if s.Reachable {
			a.emitSegment(OnCodePathSegmentEnd, s, node)
		} else {
			a.emitSegment(OnUnreachableCodePathSegmentEnd, s, node)
		}
	}
	state.currentSegments = []*CodePathSegment{}
}

// preprocess updates the code path for the position of node in parent;
// for example, the consequent of an if statement starts a fork.
func (a *analyzer) preprocess(node, parent ast.Node) {
	state := a.codePath.state

	switch p := parent.(type) {
	case *ast.CallExpression:
		if p.Optional && len(p.Arguments) >= 1 && p.Arguments[0] == node {
			state.makeOptionalRight()
		}
	case *ast.MemberExpression:
		if p.Optional && p.Property == node {
			state.makeOptionalRight()
		}
	case *ast.LogicalExpression:
		if p.Right == node && isHandledLogicalOperator(p.Operator) {
			state.makeLogicalRight()
		}
	case *ast.AssignmentExpression:
		if p.Right == node && isLogicalAssignmentOperator(p.Operator) {
			state.makeLogicalRight()
		}
	case *ast.ConditionalExpression:
		if p.Consequent == node {
			state.makeIfConsequent()
		} else if p.Alternate == node {
			state.makeIfAlternate()
		}
	case *ast.IfStatement:
		if p.Consequent == node {
			state.makeIfConsequent()
		} else if p.Alternate == node {
			state.makeIfAlternate()
		}
	case *ast.SwitchCase:
		if len(p.Consequent) > 0 && p.Consequent[0] == node {
			state.makeSwitchCaseBody(false, p.Test == nil)
		}
	case *ast.TryStatement:
		if p.Handler == node {
			state.makeCatchBlock()
		} else if p.Finalizer == node {
			state.makeFinallyBlock()
		}
	case *ast.WhileStatement:
		if p.Test == node {
			state.makeWhileTest(booleanValueIfSimpleConstant(node))
		} else {
			assert(p.Body == node, "WhileStatement body")
			state.makeWhileBody()
		}
	case *ast.DoWhileStatement:
		if p.Body == node {
			state.makeDoWhileBody()
		} else {
			assert(p.Test == node, "DoWhileStatement test")
			state.makeDoWhileTest(booleanValueIfSimpleConstant(node))
		}
	case *ast.ForStatement:
		if p.Test == node {
			state.makeForTest(booleanValueIfSimpleConstant(node))
		} else if p.Update == node {
			state.makeForUpdate()
		} else if p.Body == node {
			state.makeForBody()
		}
	case *ast.ForInStatement:
		a.preprocessForInOf(node, p.Left, p.Right, p.Body)
	case *ast.ForOfStatement:
		a.preprocessForInOf(node, p.Left, p.Right, p.Body)
	case *ast.AssignmentPattern:
		if p.Right == node {
			state.pushForkContext(false)
			state.forkBypassPath()
			state.forkPath()
		}
	}
}

func (a *analyzer) preprocessForInOf(node, left, right, body ast.Node) {
	state := a.codePath.state
	if left == node {
		state.makeForInOfLeft()
	} else if right == node {
		state.makeForInOfRight()
	} else {
		assert(body == node, "for-in/of body")
		state.makeForInOfBody()
	}
}

func (a *analyzer) startCodePath(origin string, node ast.Node) {
	if a.codePath != nil {
		a.forwardCurrentToHead(node)
	}
	a.codePath = newCodePath(a.idGenerator.next(), origin, a.codePath, a.onLooped)
	a.emitPath(OnCodePathStart, a.codePath, node)
}

// processCodePathToEnter updates the code path for the type of node when
// entering it.
func (a *analyzer) processCodePathToEnter(node, parent ast.Node) {
	// The value of a class field is a code path of its own. A value that
	// is also a function starts a second code path below.
	if isPropertyDefinitionValue(node, parent) {
		a.startCodePath(OriginClassFieldInitializer, node)
	}

	state := func() *codePathState { return a.codePath.state }

	switch n := node.(type) {
	case *ast.Program:
		a.startCodePath(OriginProgram, node)
	case *ast.FunctionDeclaration, *ast.FunctionExpression, *ast.ArrowFunctionExpression:
		a.startCodePath(OriginFunction, node)
	case *ast.StaticBlock:
		a.startCodePath(OriginClassStaticBlock, node)
	case *ast.ChainExpression:
		state().pushChainContext()
	case *ast.CallExpression:
		if n.Optional {
			state().makeOptionalNode()
		}
	case *ast.MemberExpression:
		if n.Optional {
			state().makeOptionalNode()
		}
	case *ast.LogicalExpression:
		if isHandledLogicalOperator(n.Operator) {
			state().pushChoiceContext(n.Operator, isForkingByTrueOrFalse(node, parent))
		}
	case *ast.AssignmentExpression:
		if isLogicalAssignmentOperator(n.Operator) {
			state().pushChoiceContext(n.Operator[:len(n.Operator)-1], isForkingByTrueOrFalse(node, parent))
		}
	case *ast.ConditionalExpression, *ast.IfStatement:
		state().pushChoiceContext("test", false)
	case *ast.SwitchStatement:
		hasCase := false
		for _, c := range n.Cases {
			if sc, ok := c.(*ast.SwitchCase); ok && sc.Test != nil {
				hasCase = true
				break
			}
		}
		state().pushSwitchContext(hasCase, labelOf(parent))
	case *ast.TryStatement:
		state().pushTryContext(n.Finalizer != nil)
	case *ast.SwitchCase:
		// A case after the first one is a fork, as an else block is. The
		// test of the case runs on the new path.
		p, ok := parent.(*ast.SwitchStatement)
		assert(ok, "SwitchCase parent")
		if p.Discriminant != node && (len(p.Cases) == 0 || p.Cases[0] != node) {
			state().forkPath()
		}
	case *ast.WhileStatement, *ast.DoWhileStatement, *ast.ForStatement, *ast.ForInStatement, *ast.ForOfStatement:
		state().pushLoopContext(node.Type(), labelOf(parent))
	case *ast.LabeledStatement:
		if !isBreakableType(n.Body) {
			state().pushBreakContext(false, identifierName(n.Label))
		}
	}

	a.forwardCurrentToHead(node)
}

// processCodePathToExit updates the code path for the type of node when
// leaving it.
func (a *analyzer) processCodePathToExit(node, parent ast.Node) {
	state := a.codePath.state
	dontForward := false

	switch n := node.(type) {
	case *ast.ChainExpression:
		state.popChainContext()
	case *ast.IfStatement, *ast.ConditionalExpression:
		state.popChoiceContext()
	case *ast.LogicalExpression:
		if isHandledLogicalOperator(n.Operator) {
			state.popChoiceContext()
		}
	case *ast.AssignmentExpression:
		if isLogicalAssignmentOperator(n.Operator) {
			state.popChoiceContext()
		}
	case *ast.SwitchStatement:
		state.popSwitchContext()
	case *ast.SwitchCase:
		// An empty case gets its body segment here, as a non-empty one
		// does when its first statement is entered.
		if len(n.Consequent) == 0 {
			state.makeSwitchCaseBody(true, n.Test == nil)
		}
		if state.forkContext.reachable() {
			dontForward = true
		}
	case *ast.TryStatement:
		state.popTryContext()
	case *ast.BreakStatement:
		a.forwardCurrentToHead(node)
		state.makeBreak(identifierName(n.Label))
		dontForward = true
	case *ast.ContinueStatement:
		a.forwardCurrentToHead(node)
		state.makeContinue(identifierName(n.Label))
		dontForward = true
	case *ast.ReturnStatement:
		a.forwardCurrentToHead(node)
		state.makeReturn()
		dontForward = true
	case *ast.ThrowStatement:
		a.forwardCurrentToHead(node)
		state.makeThrow()
		dontForward = true
	case *ast.Identifier:
		if isIdentifierReference(node, parent) {
			state.makeFirstThrowablePathInTryBlock()
			dontForward = true
		}
	case *ast.CallExpression, *ast.ImportExpression, *ast.MemberExpression, *ast.NewExpression, *ast.YieldExpression:
		state.makeFirstThrowablePathInTryBlock()
	case *ast.WhileStatement, *ast.DoWhileStatement, *ast.ForStatement, *ast.ForInStatement, *ast.ForOfStatement:
		state.popLoopContext()
	case *ast.AssignmentPattern:
		state.popForkContext()
	case *ast.LabeledStatement:
		if !isBreakableType(n.Body) {
			state.popBreakContext()
		}
	}

	if !dontForward {
		a.forwardCurrentToHead(node)
	}
}

// postprocess ends the code path of a program, function, static block or
// class field value after the exit step of its node.
func (a *analyzer) postprocess(node, parent ast.Node) {
	endCodePath := func() {
		cp := a.codePath
		cp.state.makeFinal()
		a.leaveFromCurrentSegment(node)
		a.emitPath(OnCodePathEnd, cp, node)
		a.codePath = cp.Upper
	}

	switch n := node.(type) {
	case *ast.Program, *ast.FunctionDeclaration, *ast.FunctionExpression, *ast.ArrowFunctionExpression, *ast.StaticBlock:
		endCodePath()
	case *ast.CallExpression:
		if n.Optional && len(n.Arguments) == 0 {
			a.codePath.state.makeOptionalRight()
		}
	}

	// This comes after the cases above so that for `class Foo { a = () => {} }`
	// the arrow function's code path ends before the field's.
	if isPropertyDefinitionValue(node, parent) {
		endCodePath()
	}
}

func assert(ok bool, what string) {
	if !ok {
		panic(assertionError(what))
	}
}

func isHandledLogicalOperator(op string) bool {
	return op == "&&" || op == "||" || op == "??"
}

func isLogicalAssignmentOperator(op string) bool {
	return op == "&&=" || op == "||=" || op == "??="
}

func isPropertyDefinitionValue(node, parent ast.Node) bool {
	p, ok := parent.(*ast.PropertyDefinition)
	return ok && p.Value == node
}

var breakableTypePattern = regexp.MustCompile(`^(?:(?:Do)?While|For(?:In|Of)?|Switch)Statement$`)

func isBreakableType(n ast.Node) bool {
	return n != nil && breakableTypePattern.MatchString(n.Type())
}

func identifierName(n ast.Node) string {
	if id, ok := n.(*ast.Identifier); ok {
		return id.Name
	}
	return ""
}

// labelOf returns the label of a statement whose parent is a
// LabeledStatement, or "".
func labelOf(parent ast.Node) string {
	if l, ok := parent.(*ast.LabeledStatement); ok {
		return identifierName(l.Label)
	}
	return ""
}

// isForkingByTrueOrFalse reports whether the true and false results of
// node take different paths: node is the test of a choice, or the left
// operand of a logical expression or logical assignment.
func isForkingByTrueOrFalse(node, parent ast.Node) bool {
	switch p := parent.(type) {
	case *ast.ConditionalExpression:
		return p.Test == node
	case *ast.IfStatement:
		return p.Test == node
	case *ast.WhileStatement:
		return p.Test == node
	case *ast.DoWhileStatement:
		return p.Test == node
	case *ast.ForStatement:
		return p.Test == node
	case *ast.LogicalExpression:
		return isHandledLogicalOperator(p.Operator)
	case *ast.AssignmentExpression:
		return isLogicalAssignmentOperator(p.Operator)
	}
	return false
}

// booleanValueIfSimpleConstant returns the truth value of a Literal node,
// with known false for other nodes. It detects loops such as
// `while (true) {}`.
func booleanValueIfSimpleConstant(node ast.Node) (known, value bool) {
	lit, ok := node.(*ast.Literal)
	if !ok {
		return false, false
	}
	if lit.Regex != nil {
		// The value of a regular expression literal is a RegExp object.
		return true, true
	}
	return true, truthy(lit.Value)
}

func truthy(v any) bool {
	switch v := v.(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != ""
	case float64:
		return v != 0 && !math.IsNaN(v)
	case *big.Int:
		return v.Sign() != 0
	}
	return true
}

// isIdentifierReference reports whether an Identifier is a reference to
// a variable. The first reference in a try block is where the path to the
// catch block starts.
func isIdentifierReference(node, parent ast.Node) bool {
	switch p := parent.(type) {
	case *ast.LabeledStatement, *ast.BreakStatement, *ast.ContinueStatement, *ast.ArrayPattern,
		*ast.RestElement, *ast.ImportSpecifier, *ast.ImportDefaultSpecifier, *ast.ImportNamespaceSpecifier,
		*ast.CatchClause:
		return false
	case *ast.FunctionDeclaration:
		return p.ID != node
	case *ast.FunctionExpression:
		return p.ID != node
	case *ast.ArrowFunctionExpression:
		return p.ID != node
	case *ast.ClassDeclaration:
		return p.ID != node
	case *ast.ClassExpression:
		return p.ID != node
	case *ast.VariableDeclarator:
		return p.ID != node
	case *ast.Property:
		return p.Key != node || p.Computed || p.Shorthand
	case *ast.PropertyDefinition:
		return p.Key != node || p.Computed
	case *ast.MethodDefinition:
		return p.Key != node || p.Computed
	case *ast.AssignmentPattern:
		// ESLint compares with parent.key, which an AssignmentPattern does
		// not have.
		return true
	}
	return true
}
