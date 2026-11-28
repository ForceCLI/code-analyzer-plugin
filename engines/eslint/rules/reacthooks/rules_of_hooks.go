package reacthooks

import (
	"math/big"
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/codepath"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react-hooks/rules-of-hooks"] = rulesOfHooks
}

var (
	hookNamePattern      = regexp.MustCompile(`^use[A-Z0-9]`)
	pascalCasePattern    = regexp.MustCompile(`^[A-Z]`)
	componentNamePattern = regexp.MustCompile(`^[A-Z]`)
)

func isHookName(s string) bool {
	return s == "use" || hookNamePattern.MatchString(s)
}

// isHook reports whether a callee is a hook: useX, or Namespace.useX with
// a PascalCase namespace.
func isHook(node ast.Node) bool {
	switch n := node.(type) {
	case *ast.Identifier:
		return isHookName(n.Name)
	case *ast.MemberExpression:
		if n.Computed || !isHook(n.Property) {
			return false
		}
		obj, ok := n.Object.(*ast.Identifier)
		return ok && pascalCasePattern.MatchString(obj.Name)
	}
	return false
}

func isComponentName(node ast.Node) bool {
	id, ok := node.(*ast.Identifier)
	return ok && componentNamePattern.MatchString(id.Name)
}

// nameOf returns the string name property of a node, and false for nodes
// without one.
func nameOf(node ast.Node) (string, bool) {
	switch n := node.(type) {
	case *ast.Identifier:
		return n.Name, true
	case *ast.JSXIdentifier:
		return n.Name, true
	case *ast.PrivateIdentifier:
		return n.Name, true
	}
	return "", false
}

// isReactFunction reports whether node is functionName or
// React.functionName.
func isReactFunction(node ast.Node, functionName string) bool {
	if name, ok := nameOf(node); ok && name == functionName {
		return true
	}
	m, ok := node.(*ast.MemberExpression)
	if !ok {
		return false
	}
	object, ok := nameOf(m.Object)
	if !ok || object != "React" {
		return false
	}
	property, ok := nameOf(m.Property)
	return ok && property == functionName
}

func calleeOf(node ast.Node) ast.Node {
	switch n := node.(type) {
	case *ast.CallExpression:
		return n.Callee
	case *ast.NewExpression:
		return n.Callee
	}
	return nil
}

func isForwardRefCallback(node ast.Node) bool {
	callee := calleeOf(node.GetParent())
	return callee != nil && isReactFunction(callee, "forwardRef")
}

func isMemoCallback(node ast.Node) bool {
	callee := calleeOf(node.GetParent())
	return callee != nil && isReactFunction(callee, "memo")
}

// getFunctionName returns the node that names a function: its id, or the
// variable, assignment target, property key or parameter it initializes.
func getFunctionName(node ast.Node) ast.Node {
	switch n := node.(type) {
	case *ast.FunctionDeclaration:
		return n.ID
	case *ast.FunctionExpression:
		if n.ID != nil {
			return n.ID
		}
	case *ast.ArrowFunctionExpression:
	default:
		return nil
	}
	switch p := node.GetParent().(type) {
	case *ast.VariableDeclarator:
		if p.Init == node {
			return p.ID
		}
	case *ast.AssignmentExpression:
		if p.Right == node && p.Operator == "=" {
			return p.Left
		}
	case *ast.Property:
		if p.Value == node && !p.Computed {
			return p.Key
		}
	case *ast.AssignmentPattern:
		if p.Right == node {
			return p.Left
		}
	}
	return nil
}

func isInsideComponentOrHook(node ast.Node) bool {
	for ; node != nil; node = node.GetParent() {
		if name := getFunctionName(node); name != nil {
			if isComponentName(name) || isHook(name) {
				return true
			}
		}
		if isForwardRefCallback(node) || isMemoCallback(node) {
			return true
		}
	}
	return false
}

func isInside(node ast.Node, types ...string) bool {
	for ; node != nil; node = node.GetParent() {
		for _, t := range types {
			if node.Type() == t {
				return true
			}
		}
	}
	return false
}

func getNodeWithoutReactNamespace(node ast.Node) ast.Node {
	if m, ok := node.(*ast.MemberExpression); ok && !m.Computed {
		if obj, ok := m.Object.(*ast.Identifier); ok && obj.Name == "React" {
			if _, ok := m.Property.(*ast.Identifier); ok {
				return m.Property
			}
		}
	}
	return node
}

func isEffectIdentifier(node ast.Node, additionalHooks *jsRegExp) bool {
	id, ok := node.(*ast.Identifier)
	if !ok {
		return false
	}
	if id.Name == "useEffect" || id.Name == "useLayoutEffect" || id.Name == "useInsertionEffect" {
		return true
	}
	return additionalHooks != nil && additionalHooks.test(id.Name)
}

func isUseEffectEventIdentifier(node ast.Node) bool {
	id, ok := node.(*ast.Identifier)
	return ok && id.Name == "useEffectEvent"
}

func useEffectEventError(fn string, hasFn, called bool) string {
	if !hasFn {
		return `React Hook "useEffectEvent" can only be called at the top level of your component. It cannot be passed down.`
	}
	message := "`" + fn + "` is a function created with React Hook \"useEffectEvent\", and can only be called from Effects and Effect Events in the same component."
	if !called {
		message += " It cannot be assigned to a variable or passed down."
	}
	return message
}

func isUseIdentifier(node ast.Node) bool {
	return isReactFunction(node, "use")
}

// segmentHooks are the hook callees found in a code path segment, in
// order of the segments' first hook.
type segmentHooks struct {
	segments []*codepath.CodePathSegment
	hooks    map[*codepath.CodePathSegment][]ast.Node
}

func (s *segmentHooks) add(segment *codepath.CodePathSegment, hook ast.Node) {
	if _, ok := s.hooks[segment]; !ok {
		s.segments = append(s.segments, segment)
	}
	s.hooks[segment] = append(s.hooks[segment], hook)
}

// rulesOfHooks ports rules-of-hooks.
func rulesOfHooks(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	additionalEffectHooks := additionalEffectHooksFromSettings(ctx.Settings)
	var lastEffect ast.Node
	var hooksMapStack []*segmentHooks
	var segmentStack []*codepath.CodePathSegment
	useEffectEventFunctions := map[ast.Node]bool{}

	recordAllUseEffectEventFunctions := func(s *scope.Scope) {
		for _, reference := range s.References {
			d, ok := reference.Identifier.GetParent().(*ast.VariableDeclarator)
			if !ok || d.Init == nil {
				continue
			}
			call, ok := d.Init.(*ast.CallExpression)
			if !ok || call.Callee == nil || !isUseEffectEventIdentifier(call.Callee) || reference.Resolved == nil {
				continue
			}
			for _, ref := range reference.Resolved.References {
				if ref != reference {
					useEffectEventFunctions[ref.Identifier] = true
				}
			}
		}
	}

	hasFlowSuppression := func(node ast.Node, suppression string) bool {
		for _, comment := range sc.GetAllComments() {
			if strings.Contains(comment.Value, "$FlowFixMe["+suppression+"]") && comment.Loc.End.Line == node.GetLoc().Start.Line-1 {
				return true
			}
		}
		return false
	}

	report := func(node ast.Node, message string) {
		ctx.Report(linter.ReportDescriptor{Node: node, Message: message})
	}

	onCodePathEnd := func(codePath *codepath.CodePath, codePathNode ast.Node) {
		reactHooksMap := hooksMapStack[len(hooksMapStack)-1]
		hooksMapStack = hooksMapStack[:len(hooksMapStack)-1]
		if len(reactHooksMap.segments) == 0 {
			return
		}
		cyclic := map[string]bool{}
		thrown := map[*codepath.CodePathSegment]bool{}
		for _, s := range codePath.ThrownSegments() {
			thrown[s] = true
		}
		markCyclic := func(pathHistory []string, id string) {
			for i, p := range pathHistory {
				if p == id {
					for _, c := range pathHistory[i+1:] {
						cyclic[c] = true
					}
					return
				}
			}
		}
		contains := func(list []string, id string) bool {
			for _, p := range list {
				if p == id {
					return true
				}
			}
			return false
		}

		fromStartCache := map[string]*big.Int{}
		var countPathsFromStart func(segment *codepath.CodePathSegment, pathHistory []string) *big.Int
		countPathsFromStart = func(segment *codepath.CodePathSegment, pathHistory []string) *big.Int {
			paths, cached := fromStartCache[segment.ID]
			if contains(pathHistory, segment.ID) {
				markCyclic(pathHistory, segment.ID)
				return big.NewInt(0)
			}
			pathList := append(append([]string{}, pathHistory...), segment.ID)
			if cached {
				return paths
			}
			switch {
			case thrown[segment]:
				paths = big.NewInt(0)
			case len(segment.PrevSegments) == 0:
				paths = big.NewInt(1)
			default:
				paths = big.NewInt(0)
				for _, prev := range segment.PrevSegments {
					paths = new(big.Int).Add(paths, countPathsFromStart(prev, pathList))
				}
			}
			if segment.Reachable && paths.Sign() == 0 {
				delete(fromStartCache, segment.ID)
			} else {
				fromStartCache[segment.ID] = paths
			}
			return paths
		}

		toEndCache := map[string]*big.Int{}
		var countPathsToEnd func(segment *codepath.CodePathSegment, pathHistory []string) *big.Int
		countPathsToEnd = func(segment *codepath.CodePathSegment, pathHistory []string) *big.Int {
			paths, cached := toEndCache[segment.ID]
			if contains(pathHistory, segment.ID) {
				markCyclic(pathHistory, segment.ID)
				return big.NewInt(0)
			}
			pathList := append(append([]string{}, pathHistory...), segment.ID)
			if cached {
				return paths
			}
			switch {
			case thrown[segment]:
				paths = big.NewInt(0)
			case len(segment.NextSegments) == 0:
				paths = big.NewInt(1)
			default:
				paths = big.NewInt(0)
				for _, next := range segment.NextSegments {
					paths = new(big.Int).Add(paths, countPathsToEnd(next, pathList))
				}
			}
			toEndCache[segment.ID] = paths
			return paths
		}

		// shortestCache holds -1 while a segment is being computed
		// (upstream's null), which counts as Infinity.
		const infinity = int(^uint(0) >> 1)
		shortestCache := map[string]int{}
		var shortestPathLengthToStart func(segment *codepath.CodePathSegment) int
		shortestPathLengthToStart = func(segment *codepath.CodePathSegment) int {
			if length, ok := shortestCache[segment.ID]; ok {
				if length == -1 {
					return infinity
				}
				return length
			}
			shortestCache[segment.ID] = -1
			length := 1
			if len(segment.PrevSegments) > 0 {
				length = infinity
				for _, prev := range segment.PrevSegments {
					if l := shortestPathLengthToStart(prev); l < length {
						length = l
					}
				}
				if length != infinity {
					length++
				}
			}
			shortestCache[segment.ID] = length
			return length
		}

		allPathsFromStartToEnd := countPathsToEnd(codePath.InitialSegment(), nil)
		codePathFunctionName := getFunctionName(codePathNode)
		isSomewhereInsideComponentOrHook := isInsideComponentOrHook(codePathNode)
		var isDirectlyInsideComponentOrHook bool
		if codePathFunctionName != nil {
			isDirectlyInsideComponentOrHook = isComponentName(codePathFunctionName) || isHook(codePathFunctionName)
		} else {
			isDirectlyInsideComponentOrHook = isForwardRefCallback(codePathNode) || isMemoCallback(codePathNode)
		}
		shortestFinalPathLength := infinity
		for _, finalSegment := range codePath.FinalSegments() {
			if !finalSegment.Reachable {
				continue
			}
			if l := shortestPathLengthToStart(finalSegment); l < shortestFinalPathLength {
				shortestFinalPathLength = l
			}
		}
		for _, segment := range reactHooksMap.segments {
			// A hook in unreachable code at the top level has no current
			// segment; upstream throws reading its reachable property.
			if segment == nil || !segment.Reachable {
				continue
			}
			var possiblyHasEarlyReturn bool
			if len(segment.NextSegments) == 0 {
				possiblyHasEarlyReturn = shortestFinalPathLength <= shortestPathLengthToStart(segment)
			} else {
				possiblyHasEarlyReturn = shortestFinalPathLength < shortestPathLengthToStart(segment)
			}
			pathsFromStartToEnd := new(big.Int).Mul(countPathsFromStart(segment, nil), countPathsToEnd(segment, nil))
			cycled := cyclic[segment.ID]
			for _, hook := range reactHooksMap.hooks[segment] {
				if hasFlowSuppression(hook, "react-rule-hook") {
					continue
				}
				text := sc.GetText(hook)
				if isUseIdentifier(hook) && isInside(hook, "TryStatement", "CatchClause") {
					report(hook, `React Hook "`+text+`" cannot be called in a try/catch block.`)
				}
				if (cycled || isInside(hook, "DoWhileStatement")) && !isUseIdentifier(hook) {
					report(hook, `React Hook "`+text+`" may be executed more than once. Possibly because it is called in a loop. React Hooks must be called in the exact same order in every component render.`)
				}
				if isDirectlyInsideComponentOrHook {
					if async, _ := codePathNode.Prop("async"); async == true {
						report(hook, `React Hook "`+text+`" cannot be called in an async function.`)
					}
					if !cycled && pathsFromStartToEnd.Cmp(allPathsFromStartToEnd) != 0 && !isUseIdentifier(hook) && !isInside(hook, "DoWhileStatement") {
						message := `React Hook "` + text + `" is called conditionally. React Hooks must be called in the exact same order in every component render.`
						if possiblyHasEarlyReturn {
							message += " Did you accidentally call a React Hook after an early return?"
						}
						report(hook, message)
					}
				} else if parent := codePathNode.GetParent(); parent != nil && isClassMemberValue(parent, codePathNode) {
					report(hook, `React Hook "`+text+`" cannot be called in a class component. React Hooks must be called in a React function component or a custom React Hook function.`)
				} else if codePathFunctionName != nil {
					report(hook, `React Hook "`+text+`" is called in function "`+sc.GetText(codePathFunctionName)+`" that is neither a React function component nor a custom React Hook function. React component names must start with an uppercase letter. React Hook names must start with the word "use".`)
				} else if codePathNode.Type() == "Program" {
					report(hook, `React Hook "`+text+`" cannot be called at the top level. React Hooks must be called in a React function component or a custom React Hook function.`)
				} else if isSomewhereInsideComponentOrHook && !isUseIdentifier(hook) {
					report(hook, `React Hook "`+text+`" cannot be called inside a callback. React Hooks must be called in a React function component or a custom React Hook function.`)
				}
			}
		}
	}

	recordInComponentOrHook := func(n ast.Node) {
		if isInsideComponentOrHook(n) {
			recordAllUseEffectEventFunctions(sc.GetScope(n))
		}
	}

	return linter.Listeners{
		"onCodePathSegmentStart": func(segment *codepath.CodePathSegment) {
			segmentStack = append(segmentStack, segment)
		},
		"onCodePathSegmentEnd": func() {
			if len(segmentStack) > 0 {
				segmentStack = segmentStack[:len(segmentStack)-1]
			}
		},
		"onCodePathStart": func() {
			hooksMapStack = append(hooksMapStack, &segmentHooks{hooks: map[*codepath.CodePathSegment][]ast.Node{}})
		},
		"onCodePathEnd": onCodePathEnd,
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			if isHook(node.Callee) {
				var segment *codepath.CodePathSegment
				if len(segmentStack) > 0 {
					segment = segmentStack[len(segmentStack)-1]
				}
				hooksMapStack[len(hooksMapStack)-1].add(segment, node.Callee)
			}
			nodeWithoutNamespace := getNodeWithoutReactNamespace(node.Callee)
			if (isEffectIdentifier(nodeWithoutNamespace, additionalEffectHooks) || isUseEffectEventIdentifier(nodeWithoutNamespace)) && len(node.Arguments) > 0 {
				lastEffect = node
			}
			if isUseEffectEventIdentifier(nodeWithoutNamespace) {
				switch node.GetParent().(type) {
				case *ast.VariableDeclarator, *ast.ExpressionStatement:
				default:
					report(node, useEffectEventError("", false, false))
				}
			}
		},
		"Identifier": func(n ast.Node) {
			if lastEffect == nil && useEffectEventFunctions[n] {
				_, called := n.GetParent().(*ast.CallExpression)
				report(n, useEffectEventError(sc.GetText(n), true, called))
			}
		},
		"CallExpression:exit": func(n ast.Node) {
			if n == lastEffect {
				lastEffect = nil
			}
		},
		"FunctionDeclaration":     recordInComponentOrHook,
		"ArrowFunctionExpression": recordInComponentOrHook,
	}
}

func isClassMemberValue(parent, node ast.Node) bool {
	switch p := parent.(type) {
	case *ast.MethodDefinition:
		return p.Value == node
	case *ast.PropertyDefinition:
		return p.Value == node
	}
	if parent.Type() == "ClassProperty" {
		v, _ := parent.Prop("value")
		return v == node
	}
	return false
}
