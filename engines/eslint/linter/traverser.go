package linter

import (
	"fmt"
	"github.com/octoberswimmer/skyfire/csstree"
	"github.com/octoberswimmer/skyfire/eshtml"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/esquery"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// StepKind is the kind of a traversal step.
type StepKind int

const (
	// StepVisit enters or exits a node.
	StepVisit StepKind = 1
	// StepCall calls the listeners of a method, such as a code path event.
	StepCall StepKind = 2
)

// Phase is the phase of a visit step.
type Phase int

const (
	PhaseEnter Phase = 1
	PhaseExit  Phase = 2
)

// Step is a step of ESLint's traversal (VisitNodeStep and CallMethodStep
// of @eslint/plugin-kit).
type Step struct {
	Kind StepKind
	// Target and Phase are those of a visit step. Target is an ESTree node
	// (ast.Node) for JavaScript and a csstree or eshtml node for CSS and
	// HTML.
	Target esquery.Node
	Phase  Phase
	// Method and Args are those of a call step: the code path event name
	// and its arguments.
	Method string
	Args   []any
}

// ParsedSelector is a port of ESLint's ESQueryParsedSelector: a listener
// key parsed with esquery, with what ESLint uses to order selectors.
type ParsedSelector struct {
	Source string
	IsExit bool
	Root   *esquery.Selector
	// NodeTypes are the node types the selector can match, or nil when it
	// can match any type.
	NodeTypes       []string
	AttributeCount  int
	IdentifierCount int
}

// Compare orders selectors by specificity: fewer attributes, then fewer
// identifiers, then by source text.
func (s *ParsedSelector) Compare(other *ParsedSelector) int {
	if d := s.AttributeCount - other.AttributeCount; d != 0 {
		return d
	}
	if d := s.IdentifierCount - other.IdentifierCount; d != 0 {
		return d
	}
	if jsvalue.CompareUTF16(s.Source, other.Source) <= 0 {
		return -1
	}
	return 1
}

var (
	selectorCacheMu sync.Mutex
	selectorCache   = map[string]*ParsedSelector{}
	simpleSelector  = regexp.MustCompile(`^[a-zA-Z]+$`)
)

func union(lists ...[]string) []string {
	var result []string
	seen := map[string]bool{}
	for _, l := range lists {
		for _, x := range l {
			if !seen[x] {
				seen[x] = true
				result = append(result, x)
			}
		}
	}
	return result
}

func intersection(lists ...[]string) []string {
	if len(lists) == 0 {
		return []string{}
	}
	result := union(lists[0])
	for _, l := range lists[1:] {
		var kept []string
		for _, x := range result {
			for _, y := range l {
				if x == y {
					kept = append(kept, x)
					break
				}
			}
		}
		result = kept
	}
	if result == nil {
		result = []string{}
	}
	return result
}

func analyzeParsedSelector(root *esquery.Selector) ([]string, int, int) {
	attributeCount, identifierCount := 0, 0
	var analyze func(s *esquery.Selector) []string
	analyze = func(s *esquery.Selector) []string {
		switch s.Type {
		case esquery.TypeIdentifier:
			identifierCount++
			return []string{s.Value}
		case esquery.TypeNot:
			for _, sub := range s.Selectors {
				analyze(sub)
			}
			return nil
		case esquery.TypeMatches:
			var lists [][]string
			all := true
			for _, sub := range s.Selectors {
				types := analyze(sub)
				if types == nil {
					all = false
				}
				lists = append(lists, types)
			}
			if all {
				return union(lists...)
			}
			return nil
		case esquery.TypeCompound:
			var lists [][]string
			for _, sub := range s.Selectors {
				if types := analyze(sub); types != nil {
					lists = append(lists, types)
				}
			}
			if len(lists) == 0 {
				return nil
			}
			return intersection(lists...)
		case esquery.TypeAttribute, esquery.TypeField, esquery.TypeNthChild, esquery.TypeNthLastChild:
			attributeCount++
			return nil
		case esquery.TypeChild, esquery.TypeDescendant, esquery.TypeSibling, esquery.TypeAdjacent:
			analyze(s.Left)
			return analyze(s.Right)
		case esquery.TypeClass:
			if s.Name == "function" {
				return []string{"FunctionDeclaration", "FunctionExpression", "ArrowFunctionExpression"}
			}
			return nil
		}
		return nil
	}
	types := analyze(root)
	return types, attributeCount, identifierCount
}

// ParseSelector parses a listener key as ESLint's esquery.js does: a
// trailing ":exit" marks an exit selector, and simple type names are not
// given to esquery's parser.
func ParseSelector(source string) (*ParsedSelector, error) {
	selectorCacheMu.Lock()
	cached, ok := selectorCache[source]
	selectorCacheMu.Unlock()
	if ok {
		return cached, nil
	}
	clean := strings.TrimSuffix(source, ":exit")
	var root *esquery.Selector
	switch {
	case clean == "*":
		root = &esquery.Selector{Type: esquery.TypeWildcard, Value: "*"}
	case simpleSelector.MatchString(clean):
		root = &esquery.Selector{Type: esquery.TypeIdentifier, Value: clean}
	default:
		var err error
		root, err = esquery.Parse(clean)
		if err != nil {
			if se, ok := err.(*esquery.SyntaxError); ok {
				return nil, fmt.Errorf("Syntax error in selector \"%s\" at position %d: %s", clean, se.Offset, se.Message)
			}
			return nil, err
		}
		if root == nil {
			return nil, fmt.Errorf("Syntax error in selector \"%s\": empty selector", clean)
		}
	}
	types, attributes, identifiers := analyzeParsedSelector(root)
	result := &ParsedSelector{
		Source:          source,
		IsExit:          strings.HasSuffix(source, ":exit"),
		Root:            root,
		NodeTypes:       types,
		AttributeCount:  attributes,
		IdentifierCount: identifiers,
	}
	// Compile the matcher before the selector is shared: esquery's
	// matchers are compiled on first use.
	esquery.Compile(root)
	selectorCacheMu.Lock()
	if cached, ok := selectorCache[source]; ok {
		result = cached
	} else {
		selectorCache[source] = result
	}
	selectorCacheMu.Unlock()
	return result, nil
}

// visitor is a port of ESLint's SourceCodeVisitor: the listeners of all
// rules by name, in the order they were added.
type visitor struct {
	names     []string
	functions map[string][]any
}

func newVisitor() *visitor {
	return &visitor{functions: map[string][]any{}}
}

func (v *visitor) add(name string, f any) {
	if _, ok := v.functions[name]; !ok {
		v.names = append(v.names, name)
	}
	v.functions[name] = append(v.functions[name], f)
}

func (v *visitor) call(name string, args []any) {
	for _, f := range v.functions[name] {
		callListener(f, args)
	}
}

func callListener(f any, args []any) {
	switch fn := f.(type) {
	case func(csstree.Node):
		var node csstree.Node
		if len(args) > 0 {
			node, _ = args[0].(csstree.Node)
		}
		fn(node)
		return
	case func(eshtml.Node):
		var node eshtml.Node
		if len(args) > 0 {
			node, _ = args[0].(eshtml.Node)
		}
		fn(node)
		return
	case func(ast.Node):
		var node ast.Node
		if len(args) > 0 {
			node, _ = args[0].(ast.Node)
		}
		fn(node)
		return
	case func():
		fn()
		return
	case func(...any):
		fn(args...)
		return
	}
	fv := reflect.ValueOf(f)
	ft := fv.Type()
	in := make([]reflect.Value, ft.NumIn())
	for i := range in {
		pt := ft.In(i)
		if i < len(args) && args[i] != nil {
			av := reflect.ValueOf(args[i])
			if av.Type().AssignableTo(pt) {
				in[i] = av
				continue
			}
		}
		in[i] = reflect.Zero(pt)
	}
	fv.Call(in)
}

// esqueryHelper is a port of the ESQueryHelper of ESLint's
// source-code-traverser.js: the selectors of the listeners, grouped by the
// node types they can match and sorted by specificity.
type esqueryHelper struct {
	options              *esquery.Options
	enterByNodeType      map[string][]*ParsedSelector
	exitByNodeType       map[string][]*ParsedSelector
	anyTypeEnterSelector []*ParsedSelector
	anyTypeExitSelector  []*ParsedSelector
}

func newESQueryHelper(v *visitor, options *esquery.Options) (*esqueryHelper, error) {
	h := &esqueryHelper{
		options:         options,
		enterByNodeType: map[string][]*ParsedSelector{},
		exitByNodeType:  map[string][]*ParsedSelector{},
	}
	for _, raw := range v.names {
		selector, err := ParseSelector(raw)
		if err != nil {
			return nil, err
		}
		if selector.NodeTypes != nil {
			typeMap := h.enterByNodeType
			if selector.IsExit {
				typeMap = h.exitByNodeType
			}
			for _, nodeType := range selector.NodeTypes {
				typeMap[nodeType] = append(typeMap[nodeType], selector)
			}
			continue
		}
		if selector.IsExit {
			h.anyTypeExitSelector = append(h.anyTypeExitSelector, selector)
		} else {
			h.anyTypeEnterSelector = append(h.anyTypeEnterSelector, selector)
		}
	}
	bySpecificity := func(list []*ParsedSelector) {
		sort.SliceStable(list, func(i, j int) bool { return list[i].Compare(list[j]) < 0 })
	}
	bySpecificity(h.anyTypeEnterSelector)
	bySpecificity(h.anyTypeExitSelector)
	for _, list := range h.enterByNodeType {
		bySpecificity(list)
	}
	for _, list := range h.exitByNodeType {
		bySpecificity(list)
	}
	return h, nil
}

// calculateSelectors returns the selectors that match node, merging the
// selectors of its type and those of any type in order of specificity.
func (h *esqueryHelper) calculateSelectors(node esquery.Node, ancestry []esquery.Node, isExit bool) []string {
	var byType, anyType []*ParsedSelector
	if isExit {
		byType, anyType = h.exitByNodeType[node.Type()], h.anyTypeExitSelector
	} else {
		byType, anyType = h.enterByNodeType[node.Type()], h.anyTypeEnterSelector
	}
	var selectors []string
	i, j := 0, 0
	for i < len(byType) || j < len(anyType) {
		hasMoreByType := i < len(byType)
		hasMoreAnyType := j < len(anyType)
		anyTypeLessSpecific := hasMoreAnyType && hasMoreByType && anyType[j].Compare(byType[i]) < 0
		if !hasMoreByType || anyTypeLessSpecific {
			if esquery.Matches(node, anyType[j].Root, ancestry, h.options) {
				selectors = append(selectors, anyType[j].Source)
			}
			j++
		} else {
			if esquery.Matches(node, byType[i].Root, ancestry, h.options) {
				selectors = append(selectors, byType[i].Source)
			}
			i++
		}
	}
	return selectors
}

// traversalError is a panic in a listener, with the node being visited.
type traversalError struct {
	err         any
	currentNode esquery.Node
}

// traverse runs the steps, calling the listeners of v: the matching
// selectors for visit steps and the listeners of the method for call
// steps.
func traverse(sc *SourceCode, v *visitor, steps []Step) error {
	helper, err := newESQueryHelper(v, sc.esqueryOptions())
	if err != nil {
		return err
	}
	var ancestry []esquery.Node
	for _, step := range steps {
		switch step.Kind {
		case StepVisit:
			func() {
				defer func() {
					if r := recover(); r != nil {
						if _, ok := r.(traversalError); ok {
							panic(r)
						}
						panic(traversalError{err: r, currentNode: step.Target})
					}
				}()
				args := step.Args
				if args == nil {
					args = []any{step.Target}
				}
				if step.Phase == PhaseEnter {
					for _, selector := range helper.calculateSelectors(step.Target, ancestry, false) {
						v.call(selector, args)
					}
					ancestry = append([]esquery.Node{step.Target}, ancestry...)
				} else {
					ancestry = ancestry[1:]
					for _, selector := range helper.calculateSelectors(step.Target, ancestry, true) {
						v.call(selector, args)
					}
				}
			}()
		case StepCall:
			v.call(step.Method, step.Args)
		default:
			return fmt.Errorf("Invalid traversal step found: \"%d\".", step.Kind)
		}
	}
	return nil
}
