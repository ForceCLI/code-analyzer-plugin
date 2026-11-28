package esquery

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// Options are the options of esquery's matches function.
type Options struct {
	// VisitorKeys gives, for each node type, the properties that hold child
	// nodes. Nodes of a type that is not listed use ast.TSESTreeVisitorKeys.
	VisitorKeys map[string][]string
	// MatchClass decides class selectors such as ":statement". Without it
	// the classes of esquery are used.
	MatchClass func(name string, node Node, ancestry []Node) bool
	// Property returns the value of a property of a node or of another
	// value, or jsvalue.Undefined. Without it Property of this package is
	// used.
	Property func(value any, key string) any
	// NodeList returns the nodes of a property value that is a list of
	// nodes. Without it lists of ESTree nodes are recognized.
	NodeList func(value any) ([]Node, bool)
}

// Node is a node of a syntax tree: an ESTree node of skyfire's estree/ast
// or a node of another language, whose properties and children Options
// give.
type Node interface {
	Type() string
}

func (o *Options) nodeList(value any) ([]Node, bool) {
	if o.NodeList != nil {
		return o.NodeList(value)
	}
	if list, ok := value.([]ast.Node); ok {
		nodes := make([]Node, len(list))
		for i, n := range list {
			if n != nil {
				nodes[i] = n
			}
		}
		return nodes, true
	}
	return nil, false
}

func isNilNode(n any) bool {
	if n == nil {
		return true
	}
	if a, ok := n.(ast.Node); ok {
		return a == nil || jsvalue.IsNullish(a)
	}
	return jsvalue.IsNullish(n)
}

type matcher func(node Node, ancestry []Node, opts *Options) bool

// Matches reports whether node matches selector. ancestry lists the
// ancestors of node from its parent to the root.
func Matches(node Node, selector *Selector, ancestry []Node, opts *Options) bool {
	if selector == nil {
		return true
	}
	if node == nil {
		return false
	}
	if opts == nil {
		opts = &Options{}
	}
	return getMatcher(selector)(node, ancestry, opts)
}

// Compile compiles the matcher of a selector and of the selectors inside
// it. A compiled selector can be matched from several goroutines.
func Compile(selector *Selector) {
	getMatcher(selector)
	for _, s := range subjects(selector, nil) {
		getMatcher(s)
	}
}

func getMatcher(selector *Selector) matcher {
	if selector == nil {
		return func(Node, []Node, *Options) bool { return true }
	}
	if selector.matcher == nil {
		selector.matcher = generateMatcher(selector)
	}
	return selector.matcher
}

func getMatchers(selectors []*Selector) []matcher {
	matchers := make([]matcher, len(selectors))
	for i, s := range selectors {
		matchers[i] = getMatcher(s)
	}
	return matchers
}

func (o *Options) property(value any, key string) any {
	if o.Property != nil {
		return o.Property(value, key)
	}
	return Property(value, key)
}

func (o *Options) visitorKeys(node Node) []string {
	if keys, ok := o.VisitorKeys[node.Type()]; ok {
		return keys
	}
	return ast.TSESTreeVisitorKeys[node.Type()]
}

func getPath(obj any, keys []string, opts *Options) any {
	for _, key := range keys {
		if jsvalue.IsNullish(obj) {
			return obj
		}
		obj = opts.property(obj, key)
	}
	return obj
}

func inPath(node Node, ancestor any, path []string, from int, opts *Options) bool {
	current := ancestor
	for i := from; i < len(path); i++ {
		if jsvalue.IsNullish(current) {
			return false
		}
		field := opts.property(current, path[i])
		if list, ok := opts.nodeList(field); ok {
			for _, element := range list {
				if element != nil && inPath(node, element, path, i+1, opts) {
					return true
				}
			}
			return false
		}
		current = field
	}
	n, ok := current.(Node)
	return ok && n == node
}

func generateMatcher(selector *Selector) matcher {
	switch selector.Type {
	case TypeWildcard:
		return func(Node, []Node, *Options) bool { return true }

	case TypeIdentifier:
		value := strings.ToLower(selector.Value)
		return func(node Node, _ []Node, _ *Options) bool {
			return value == strings.ToLower(node.Type())
		}

	case TypeExactNode:
		return func(_ Node, ancestry []Node, _ *Options) bool {
			return len(ancestry) == 0
		}

	case TypeField:
		path := strings.Split(selector.Name, ".")
		return func(node Node, ancestry []Node, opts *Options) bool {
			if len(path)-1 >= len(ancestry) {
				return false
			}
			return inPath(node, ancestry[len(path)-1], path, 0, opts)
		}

	case TypeMatches:
		matchers := getMatchers(selector.Selectors)
		return func(node Node, ancestry []Node, opts *Options) bool {
			for _, m := range matchers {
				if m(node, ancestry, opts) {
					return true
				}
			}
			return false
		}

	case TypeCompound:
		matchers := getMatchers(selector.Selectors)
		return func(node Node, ancestry []Node, opts *Options) bool {
			for _, m := range matchers {
				if !m(node, ancestry, opts) {
					return false
				}
			}
			return true
		}

	case TypeNot:
		matchers := getMatchers(selector.Selectors)
		return func(node Node, ancestry []Node, opts *Options) bool {
			for _, m := range matchers {
				if m(node, ancestry, opts) {
					return false
				}
			}
			return true
		}

	case TypeHas:
		matchers := getMatchers(selector.Selectors)
		return func(node Node, _ []Node, opts *Options) bool {
			// esquery walks the subtree of node with estraverse, node
			// included, with the ancestors below node as ancestry.
			var a []Node
			var visit func(n Node) bool
			visit = func(n Node) bool {
				for _, m := range matchers {
					if m(n, a, opts) {
						return true
					}
				}
				a = append([]Node{n}, a...)
				found := false
				for _, child := range children(n, opts) {
					if visit(child) {
						found = true
						break
					}
				}
				a = a[1:]
				return found
			}
			return visit(node)
		}

	case TypeChild:
		left, right := getMatcher(selector.Left), getMatcher(selector.Right)
		return func(node Node, ancestry []Node, opts *Options) bool {
			if len(ancestry) > 0 && right(node, ancestry, opts) {
				return left(ancestry[0], ancestry[1:], opts)
			}
			return false
		}

	case TypeDescendant:
		left, right := getMatcher(selector.Left), getMatcher(selector.Right)
		return func(node Node, ancestry []Node, opts *Options) bool {
			if right(node, ancestry, opts) {
				for i := range ancestry {
					if left(ancestry[i], ancestry[i+1:], opts) {
						return true
					}
				}
			}
			return false
		}

	case TypeAttribute:
		return attributeMatcher(selector)

	case TypeSibling:
		left, right := getMatcher(selector.Left), getMatcher(selector.Right)
		return func(node Node, ancestry []Node, opts *Options) bool {
			return right(node, ancestry, opts) && sibling(node, left, ancestry, true, opts) ||
				selector.Left.Subject && left(node, ancestry, opts) && sibling(node, right, ancestry, false, opts)
		}

	case TypeAdjacent:
		left, right := getMatcher(selector.Left), getMatcher(selector.Right)
		return func(node Node, ancestry []Node, opts *Options) bool {
			return right(node, ancestry, opts) && adjacent(node, left, ancestry, true, opts) ||
				selector.Right.Subject && left(node, ancestry, opts) && adjacent(node, right, ancestry, false, opts)
		}

	case TypeNthChild:
		nth := selector.Index
		right := getMatcher(selector.Right)
		return func(node Node, ancestry []Node, opts *Options) bool {
			return right(node, ancestry, opts) && nthChild(node, ancestry, nth, opts)
		}

	case TypeNthLastChild:
		nth := -selector.Index
		right := getMatcher(selector.Right)
		return func(node Node, ancestry []Node, opts *Options) bool {
			return right(node, ancestry, opts) && nthChild(node, ancestry, nth, opts)
		}

	case TypeClass:
		name := strings.ToLower(selector.Name)
		return func(node Node, ancestry []Node, opts *Options) bool {
			if opts.MatchClass != nil {
				return opts.MatchClass(selector.Name, node, ancestry)
			}
			return MatchClass(name, node, ancestry)
		}
	}
	panic(fmt.Errorf("Unknown selector type: %s", selector.Type))
}

// MatchClass decides the class selectors of esquery: statement,
// declaration, pattern, expression and function. It panics for other
// names, as esquery throws.
func MatchClass(name string, node Node, ancestry []Node) bool {
	typ := node.Type()
	switch strings.ToLower(name) {
	case "statement":
		if strings.HasSuffix(typ, "Statement") {
			return true
		}
		return strings.HasSuffix(typ, "Declaration")
	case "declaration":
		return strings.HasSuffix(typ, "Declaration")
	case "pattern":
		if strings.HasSuffix(typ, "Pattern") {
			return true
		}
		return isExpressionClass(typ, ancestry)
	case "expression":
		return isExpressionClass(typ, ancestry)
	case "function":
		return typ == "FunctionDeclaration" || typ == "FunctionExpression" || typ == "ArrowFunctionExpression"
	}
	panic(fmt.Errorf("Unknown class name: %s", name))
}

func isExpressionClass(typ string, ancestry []Node) bool {
	return strings.HasSuffix(typ, "Expression") ||
		strings.HasSuffix(typ, "Literal") ||
		(typ == "Identifier" && (len(ancestry) == 0 || ancestry[0].Type() != "MetaProperty")) ||
		typ == "MetaProperty"
}

func attributeMatcher(selector *Selector) matcher {
	path := strings.Split(selector.Name, ".")
	value := selector.AttrValue
	switch selector.Operator {
	case "":
		return func(node Node, _ []Node, opts *Options) bool {
			return !jsvalue.IsNullish(getPath(node, path, opts))
		}
	case "=", "!=":
		negate := selector.Operator == "!="
		switch value.Type {
		case "regexp":
			return func(node Node, _ []Node, opts *Options) bool {
				p := getPath(node, path, opts)
				if negate {
					return !regexpTest(value.Regexp, jsvalue.ToString(p))
				}
				s, ok := p.(string)
				return ok && regexpTest(value.Regexp, s)
			}
		case "literal":
			literal := jsvalue.ToString(value.Literal)
			return func(node Node, _ []Node, opts *Options) bool {
				return (literal == jsvalue.ToString(getPath(node, path, opts))) != negate
			}
		case "type":
			return func(node Node, _ []Node, opts *Options) bool {
				return (value.TypeName == jsvalue.TypeOf(getPath(node, path, opts))) != negate
			}
		}
		panic(fmt.Errorf("Unknown selector value type: %s", value.Type))
	case "<=":
		return func(node Node, _ []Node, opts *Options) bool {
			return jsvalue.LessOrEqual(getPath(node, path, opts), value.Literal)
		}
	case "<":
		return func(node Node, _ []Node, opts *Options) bool {
			return jsvalue.LessThan(getPath(node, path, opts), value.Literal)
		}
	case ">":
		return func(node Node, _ []Node, opts *Options) bool {
			return jsvalue.GreaterThan(getPath(node, path, opts), value.Literal)
		}
	case ">=":
		return func(node Node, _ []Node, opts *Options) bool {
			return jsvalue.GreaterOrEqual(getPath(node, path, opts), value.Literal)
		}
	}
	panic(fmt.Errorf("Unknown operator: %s", selector.Operator))
}

// regexpTest runs RegExp.prototype.test. The regular expressions of
// selectors have no g or y flag, so test does not depend on lastIndex.
func regexpTest(re *jsregex.RegExp, s string) bool {
	ok, err := re.Test(jsregex.TextFromString(s))
	return err == nil && ok
}

func children(node Node, opts *Options) []Node {
	var result []Node
	if _, ok := opts.VisitorKeys[node.Type()]; !ok {
		if n, ok := node.(ast.Node); ok {
			n.EachChild(func(c ast.Node) { result = append(result, c) })
		}
		return result
	}
	for _, key := range opts.visitorKeys(node) {
		v := opts.property(node, key)
		if list, ok := opts.nodeList(v); ok {
			for _, c := range list {
				if c != nil {
					result = append(result, c)
				}
			}
			continue
		}
		if n, ok := v.(Node); ok && !isNilNode(n) {
			result = append(result, n)
		}
	}
	return result
}

func listProps(parent Node, opts *Options) [][]Node {
	var lists [][]Node
	for _, key := range opts.visitorKeys(parent) {
		if list, ok := opts.nodeList(opts.property(parent, key)); ok {
			lists = append(lists, list)
		}
	}
	return lists
}

func indexOf(list []Node, node Node) int {
	for i, n := range list {
		if n == node {
			return i
		}
	}
	return -1
}

func sibling(node Node, m matcher, ancestry []Node, leftSide bool, opts *Options) bool {
	if len(ancestry) == 0 {
		return false
	}
	for _, list := range listProps(ancestry[0], opts) {
		start := indexOf(list, node)
		if start < 0 {
			continue
		}
		lower, upper := start+1, len(list)
		if leftSide {
			lower, upper = 0, start
		}
		for k := lower; k < upper; k++ {
			if list[k] != nil && m(list[k], ancestry, opts) {
				return true
			}
		}
	}
	return false
}

func adjacent(node Node, m matcher, ancestry []Node, leftSide bool, opts *Options) bool {
	if len(ancestry) == 0 {
		return false
	}
	for _, list := range listProps(ancestry[0], opts) {
		idx := indexOf(list, node)
		if idx < 0 {
			continue
		}
		if leftSide && idx > 0 && list[idx-1] != nil && m(list[idx-1], ancestry, opts) {
			return true
		}
		if !leftSide && idx < len(list)-1 && list[idx+1] != nil && m(list[idx+1], ancestry, opts) {
			return true
		}
	}
	return false
}

func nthChild(node Node, ancestry []Node, nth int, opts *Options) bool {
	if nth == 0 || len(ancestry) == 0 {
		return false
	}
	for _, list := range listProps(ancestry[0], opts) {
		idx := nth - 1
		if nth < 0 {
			idx = len(list) + nth
		}
		if idx >= 0 && idx < len(list) && list[idx] == node {
			return true
		}
	}
	return false
}

// Property returns the value of a property of an ESTree node or of a value
// inside one (a range, a location, a list, a string), as JavaScript's
// obj[key] does, or jsvalue.Undefined.
func Property(value any, key string) any {
	switch v := value.(type) {
	case ast.Node:
		if v == nil {
			return jsvalue.Undefined
		}
		switch key {
		case "type":
			return v.Type()
		case "range":
			return v.GetRange()
		case "loc":
			return v.GetLoc()
		case "parent":
			if p := v.GetParent(); p != nil {
				return p
			}
			return jsvalue.Undefined
		}
		p, ok := v.Prop(key)
		if !ok {
			return jsvalue.Undefined
		}
		return NormalizeValue(p)
	case ast.Range:
		switch key {
		case "0":
			return float64(v[0])
		case "1":
			return float64(v[1])
		case "length":
			return float64(2)
		}
	case ast.SourceLocation:
		switch key {
		case "start":
			return v.Start
		case "end":
			return v.End
		}
	case ast.Position:
		switch key {
		case "line":
			return float64(v.Line)
		case "column":
			return float64(v.Column)
		}
	case []ast.Node:
		if key == "length" {
			return float64(len(v))
		}
		if i, err := strconv.Atoi(key); err == nil && i >= 0 && i < len(v) {
			if v[i] == nil {
				return nil
			}
			return v[i]
		}
	case string:
		if key == "length" {
			return float64(jsvalue.UTF16Len(v))
		}
	case *ast.RegExpInfo:
		if v == nil {
			return jsvalue.Undefined
		}
		switch key {
		case "pattern":
			return v.Pattern
		case "flags":
			return v.Flags
		}
	case jsvalue.RegExp:
		switch key {
		case "source":
			return v.Pattern
		case "flags":
			return v.Flags
		}
	case ast.TemplateValue:
		switch key {
		case "raw":
			return v.Raw
		case "cooked":
			if v.Cooked == nil {
				return nil
			}
			return *v.Cooked
		}
	}
	return jsvalue.Undefined
}

// NormalizeValue turns the Go value of a property into the value
// JavaScript sees: nil pointers and nil nodes become null.
func NormalizeValue(v any) any {
	switch x := v.(type) {
	case nil:
		return nil
	case ast.Node:
		if x == nil || jsvalue.IsNullish(x) {
			return nil
		}
	case *ast.RegExpInfo:
		if x == nil {
			return nil
		}
	case *string:
		if x == nil {
			return nil
		}
		return *x
	}
	return v
}

// subjects returns the selectors marked with "!" inside selector, each
// with the selector whose matches it applies to (esquery's subjects).
func subjects(selector *Selector, ancestor *Selector) []*Selector {
	if selector == nil {
		return nil
	}
	if ancestor == nil {
		ancestor = selector
	}
	var results []*Selector
	if selector.Subject {
		results = append(results, ancestor)
	}
	// esquery walks the keys of the selector object in their order:
	// selectors, then left and right.
	for _, s := range selector.Selectors {
		results = append(results, subjects(s, ancestor)...)
	}
	if selector.Left != nil {
		results = append(results, subjects(selector.Left, selector.Left)...)
	}
	if selector.Right != nil {
		results = append(results, subjects(selector.Right, ancestor)...)
	}
	return results
}

// Match returns the nodes of the tree below root (root included) that
// selector matches, in traversal order, as esquery.match does.
func Match(root ast.Node, selector *Selector, opts *Options) []ast.Node {
	var results []ast.Node
	if selector == nil {
		return results
	}
	if opts == nil {
		opts = &Options{}
	}
	m := getMatcher(selector)
	var altSubjects []matcher
	for _, s := range subjects(selector, nil) {
		altSubjects = append(altSubjects, getMatcher(s))
	}
	var ancestry []Node
	var visit func(n ast.Node)
	visit = func(n ast.Node) {
		if m(n, ancestry, opts) {
			if len(altSubjects) > 0 {
				for _, alt := range altSubjects {
					if alt(n, ancestry, opts) {
						results = append(results, n)
					}
					for k := range ancestry {
						if alt(ancestry[k], ancestry[k+1:], opts) {
							results = append(results, ancestry[k].(ast.Node))
						}
					}
				}
			} else {
				results = append(results, n)
			}
		}
		ancestry = append([]Node{n}, ancestry...)
		for _, c := range children(n, opts) {
			visit(c.(ast.Node))
		}
		ancestry = ancestry[1:]
	}
	visit(root)
	return results
}
