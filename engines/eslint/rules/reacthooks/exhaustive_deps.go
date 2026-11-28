package reacthooks

import (
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react-hooks/exhaustive-deps"] = exhaustiveDeps
}

// errUnsupportedNode is analyzePropertyChain's "Unsupported node type"
// error.
var errUnsupportedNode = errors.New("Unsupported node type")

// orderedSet is a JavaScript Set of strings: insertion ordered.
type orderedSet struct {
	items []string
	index map[string]bool
}

func newOrderedSet() *orderedSet { return &orderedSet{index: map[string]bool{}} }

func (s *orderedSet) add(v string) {
	if !s.index[v] {
		s.index[v] = true
		s.items = append(s.items, v)
	}
}

func (s *orderedSet) has(v string) bool { return s.index[v] }

func (s *orderedSet) size() int { return len(s.items) }

// dependency is an entry of the dependencies map: whether the value is
// stable and the references that read it.
type dependency struct {
	isStable   bool
	references []*scope.Reference
}

// dependencyMap is a JavaScript Map from dependency paths to dependency
// entries: insertion ordered.
type dependencyMap struct {
	keys    []string
	entries map[string]*dependency
}

func (m *dependencyMap) get(key string) *dependency { return m.entries[key] }

func (m *dependencyMap) set(key string, d *dependency) {
	if _, ok := m.entries[key]; !ok {
		m.keys = append(m.keys, key)
	}
	m.entries[key] = d
}

type declaredDependency struct {
	key  string
	node ast.Node
}

// depTree is a node of collectRecommendations' dependency tree.
type depTree struct {
	isUsed, isSatisfiedRecursively, isSubtreeUsed bool
	keys                                          []string
	children                                      map[string]*depTree
}

func newDepTree() *depTree { return &depTree{children: map[string]*depTree{}} }

func (t *depTree) getOrCreate(path string) *depTree {
	node := t
	for _, key := range strings.Split(path, ".") {
		child, ok := node.children[key]
		if !ok {
			child = newDepTree()
			node.children[key] = child
			node.keys = append(node.keys, key)
		}
		node = child
	}
	return node
}

func (t *depTree) markAllParents(path string, fn func(*depTree)) {
	node := t
	for _, key := range strings.Split(path, ".") {
		child, ok := node.children[key]
		if !ok {
			return
		}
		fn(child)
		node = child
	}
}

type recommendations struct {
	suggested   []string
	unnecessary *orderedSet
	duplicate   *orderedSet
	missing     *orderedSet
}

func collectRecommendations(dependencies *dependencyMap, declared []declaredDependency, stable *orderedSet, external *orderedSet, isEffect bool) recommendations {
	tree := newDepTree()
	for _, key := range dependencies.keys {
		tree.getOrCreate(key).isUsed = true
		tree.markAllParents(key, func(parent *depTree) { parent.isSubtreeUsed = true })
	}
	for _, d := range declared {
		tree.getOrCreate(d.key).isSatisfiedRecursively = true
	}
	for _, key := range stable.items {
		tree.getOrCreate(key).isSatisfiedRecursively = true
	}
	missing := newOrderedSet()
	satisfying := newOrderedSet()
	var scan func(node *depTree, keyToPath func(string) string)
	scan = func(node *depTree, keyToPath func(string) string) {
		for _, key := range node.keys {
			child := node.children[key]
			path := keyToPath(key)
			if child.isSatisfiedRecursively {
				if child.isSubtreeUsed {
					satisfying.add(path)
				}
				continue
			}
			if child.isUsed {
				missing.add(path)
				continue
			}
			scan(child, func(childKey string) string { return path + "." + childKey })
		}
	}
	scan(tree, func(key string) string { return key })
	r := recommendations{unnecessary: newOrderedSet(), duplicate: newOrderedSet(), missing: missing}
	indexOf := func(key string) int {
		for i, s := range r.suggested {
			if s == key {
				return i
			}
		}
		return -1
	}
	for _, d := range declared {
		key := d.key
		if satisfying.has(key) {
			if indexOf(key) == -1 {
				r.suggested = append(r.suggested, key)
			} else {
				r.duplicate.add(key)
			}
		} else if isEffect && !strings.HasSuffix(key, ".current") && !external.has(key) {
			if indexOf(key) == -1 {
				r.suggested = append(r.suggested, key)
			}
		} else {
			r.unnecessary.add(key)
		}
	}
	r.suggested = append(r.suggested, missing.items...)
	return r
}

// isRegExpLiteral reports whether a Literal's value is a RegExp.
func isRegExpLiteral(n *ast.Literal) bool { return n.Regex != nil }

// literalValueIsNull reports whether a Literal's value is null.
func literalValueIsNull(n *ast.Literal) bool {
	return n.Value == nil && n.Regex == nil && n.Bigint == ""
}

func isNullLiteral(n ast.Node) bool {
	lit, ok := n.(*ast.Literal)
	return ok && literalValueIsNull(lit)
}

func getConstructionExpressionType(node ast.Node) string {
	switch n := node.(type) {
	case *ast.ObjectExpression:
		return "object"
	case *ast.ArrayExpression:
		return "array"
	case *ast.ArrowFunctionExpression, *ast.FunctionExpression:
		return "function"
	case *ast.ClassExpression:
		return "class"
	case *ast.ConditionalExpression:
		if getConstructionExpressionType(n.Consequent) != "" || getConstructionExpressionType(n.Alternate) != "" {
			return "conditional"
		}
		return ""
	case *ast.LogicalExpression:
		if getConstructionExpressionType(n.Left) != "" || getConstructionExpressionType(n.Right) != "" {
			return "logical expression"
		}
		return ""
	case *ast.JSXFragment:
		return "JSX fragment"
	case *ast.JSXElement:
		return "JSX element"
	case *ast.AssignmentExpression:
		if getConstructionExpressionType(n.Right) != "" {
			return "assignment expression"
		}
		return ""
	case *ast.NewExpression:
		return "object construction"
	case *ast.Literal:
		if isRegExpLiteral(n) {
			return "regular expression"
		}
		return ""
	case *ast.TSAsExpression:
		return getConstructionExpressionType(n.Expression)
	}
	return ""
}

type construction struct {
	def                 *scope.Definition
	depType             string
	isUsedOutsideOfHook bool
}

func isAncestorNodeOf(a, b ast.Node) bool {
	ra, rb := a.GetRange(), b.GetRange()
	return ra[0] <= rb[0] && ra[1] >= rb[1]
}

func scanForConstructions(declared []declaredDependency, declaredDependenciesNode ast.Node, componentScope, s *scope.Scope) []construction {
	var constructions []construction
	isUsedOutsideOfHook := func(ref *scope.Variable) bool {
		foundWriteExpr := false
		for _, reference := range ref.References {
			if reference.WriteExpr != nil {
				if foundWriteExpr {
					return true
				}
				foundWriteExpr = true
				continue
			}
			current := reference.From
			for current != s && current != nil {
				current = current.Upper
			}
			if current != s && !isAncestorNodeOf(declaredDependenciesNode, reference.Identifier) {
				return true
			}
		}
		return false
	}
	for _, d := range declared {
		var ref *scope.Variable
		for _, v := range componentScope.Variables {
			if v.Name == d.key {
				ref = v
				break
			}
		}
		if ref == nil || len(ref.Defs) == 0 {
			continue
		}
		def := ref.Defs[0]
		depType := ""
		if decl, ok := def.Node.(*ast.VariableDeclarator); ok && def.Type == scope.DefVariable {
			if _, isID := decl.ID.(*ast.Identifier); isID && decl.Init != nil {
				depType = getConstructionExpressionType(decl.Init)
			}
		}
		if depType == "" && def.Type == scope.DefFunctionName && def.Node.Type() == "FunctionDeclaration" {
			depType = "function"
		}
		if depType == "" && def.Type == scope.DefClassName && def.Node.Type() == "ClassDeclaration" {
			depType = "class"
		}
		if depType == "" {
			continue
		}
		constructions = append(constructions, construction{def: def, depType: depType, isUsedOutsideOfHook: isUsedOutsideOfHook(ref)})
	}
	return constructions
}

func isMemberLike(n ast.Node) bool {
	return n != nil && (n.Type() == "MemberExpression" || n.Type() == "OptionalMemberExpression")
}

func memberParts(n ast.Node) (object, property ast.Node, computed bool) {
	if m, ok := n.(*ast.MemberExpression); ok {
		return m.Object, m.Property, m.Computed
	}
	o, _ := n.Prop("object")
	p, _ := n.Prop("property")
	c, _ := n.Prop("computed")
	object, _ = o.(ast.Node)
	property, _ = p.(ast.Node)
	computed, _ = c.(bool)
	return
}

func getDependency(node ast.Node) ast.Node {
	parent := node.GetParent()
	if isMemberLike(parent) {
		object, property, computed := memberParts(parent)
		name, hasName := nameOf(property)
		grand := parent.GetParent()
		isCallee := false
		if grand != nil && (grand.Type() == "CallExpression" || grand.Type() == "OptionalCallExpression") {
			callee, _ := grand.Prop("callee")
			isCallee = callee == ast.Node(parent)
		}
		// A private member (a.#b) ends the chain: upstream continues it and
		// then throws on the PrivateIdentifier in analyzePropertyChain.
		isPrivate := property != nil && property.Type() == "PrivateIdentifier"
		if object == node && hasName && name != "current" && !computed && !isCallee && !isPrivate {
			return getDependency(parent)
		}
	}
	if m, ok := node.(*ast.MemberExpression); ok {
		if a, ok := parent.(*ast.AssignmentExpression); ok && a.Left == node {
			return m.Object
		}
	}
	return node
}

func markNode(node ast.Node, optionalChains map[string]bool, result string) {
	if optionalChains == nil {
		return
	}
	optional, _ := node.Prop("optional")
	if optional == true {
		if _, ok := optionalChains[result]; !ok {
			optionalChains[result] = true
		}
	} else {
		optionalChains[result] = false
	}
}

func analyzePropertyChain(node ast.Node, optionalChains map[string]bool) (string, error) {
	switch n := node.(type) {
	case *ast.Identifier:
		if optionalChains != nil {
			optionalChains[n.Name] = false
		}
		return n.Name, nil
	case *ast.JSXIdentifier:
		if optionalChains != nil {
			optionalChains[n.Name] = false
		}
		return n.Name, nil
	case *ast.MemberExpression:
		if !n.Computed {
			return analyzeMember(n, n.Object, n.Property, optionalChains)
		}
	case *ast.ChainExpression:
		if n.Expression.Type() == "CallExpression" {
			return "", errUnsupportedNode
		}
		object, property, _ := memberParts(n.Expression)
		if object == nil || property == nil {
			return "", errUnsupportedNode
		}
		return analyzeMember(n.Expression, object, property, optionalChains)
	}
	return "", errUnsupportedNode
}

func analyzeMember(node, objectNode, propertyNode ast.Node, optionalChains map[string]bool) (string, error) {
	object, err := analyzePropertyChain(objectNode, optionalChains)
	if err != nil {
		return "", err
	}
	property, err := analyzePropertyChain(propertyNode, nil)
	if err != nil {
		return "", err
	}
	result := object + "." + property
	markNode(node, optionalChains, result)
	return result, nil
}

func getNodeWithoutReactNamespaceDeps(node ast.Node) ast.Node {
	return getNodeWithoutReactNamespace(node)
}

type exhaustiveDepsOptions struct {
	additionalHooks                   *jsRegExp
	experimentalAutoDependenciesHooks []string
	enableDangerousAutofix            bool
	requireExplicitEffectDeps         bool
}

func getReactiveHookCallbackIndex(calleeNode ast.Node, options exhaustiveDepsOptions) int {
	node := getNodeWithoutReactNamespaceDeps(calleeNode)
	id, ok := node.(*ast.Identifier)
	if !ok {
		return -1
	}
	switch id.Name {
	case "useEffect", "useLayoutEffect", "useCallback", "useMemo":
		return 0
	case "useImperativeHandle":
		return 1
	}
	if node == calleeNode && options.additionalHooks != nil {
		if options.additionalHooks.test(id.Name) {
			return 0
		}
	}
	return -1
}

func joinEnglish(arr []string) string {
	var b strings.Builder
	for i, s := range arr {
		b.WriteString(s)
		switch {
		case i == 0 && len(arr) == 2:
			b.WriteString(" and ")
		case i == len(arr)-2 && len(arr) > 2:
			b.WriteString(", and ")
		case i < len(arr)-1:
			b.WriteString(", ")
		}
	}
	return b.String()
}

func sortJS(list []string) {
	sort.SliceStable(list, func(i, j int) bool { return jsvalue.CompareUTF16(list[i], list[j]) < 0 })
}

func getUnknownDependenciesMessage(reactiveHookName string) string {
	return "React Hook " + reactiveHookName + " received a function whose dependencies are unknown. Pass an inline function instead."
}

var effectNamePattern = regexp.MustCompile(`Effect($|[^a-z])`)

// exhaustiveDeps ports exhaustive-deps.
func exhaustiveDeps(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	raw, hasRaw := ctx.Option(0).(map[string]any)
	var options exhaustiveDepsOptions
	if hasRaw && jsTruthy(raw["additionalHooks"]) {
		options.additionalHooks = newJSRegExp(jsvalue.ToString(raw["additionalHooks"]))
	} else {
		options.additionalHooks = additionalEffectHooksFromSettings(ctx.Settings)
	}
	if hasRaw {
		options.enableDangerousAutofix = jsTruthy(raw["enableDangerousAutofixThisMayCauseInfiniteLoops"])
		if list, ok := raw["experimental_autoDependenciesHooks"].([]any); ok {
			for _, item := range list {
				if s, ok := item.(string); ok {
					options.experimentalAutoDependenciesHooks = append(options.experimentalAutoDependenciesHooks, s)
				}
			}
		}
		options.requireExplicitEffectDeps = jsTruthy(raw["requireExplicitEffectDeps"])
	}

	reportProblem := func(d linter.ReportDescriptor) {
		if options.enableDangerousAutofix && len(d.Suggest) > 0 && d.Suggest[0].Fix != nil {
			d.Fix = d.Suggest[0].Fix
		}
		ctx.Report(d)
	}

	scopeManager := sc.ScopeManager()
	setStateCallSites := map[ast.Node]ast.Node{}
	stateVariables := map[ast.Node]bool{}
	stableKnownValueCache := map[*scope.Variable]bool{}
	functionWithoutCapturedValueCache := map[*scope.Variable]bool{}
	useEffectEventVariables := map[ast.Node]bool{}

	visitFunctionWithDependencies := func(node ast.Node, declaredDependenciesNode ast.Node, reactiveHook ast.Node, reactiveHookName string, isEffect, isAutoDepsHook bool) {
		if async, _ := node.Prop("async"); isEffect && async == true {
			reportProblem(linter.ReportDescriptor{Node: node, Message: "Effect callbacks are synchronous to prevent race conditions. Put the async function inside:\n\n" +
				"useEffect(() => {\n" +
				"  async function fetchData() {\n" +
				"    // You can await here\n" +
				"    const response = await MyAPI.getData(someId);\n" +
				"    // ...\n" +
				"  }\n" +
				"  fetchData();\n" +
				"}, [someId]); // Or [] if effect doesn't need props or state\n\n" +
				"Learn more about data fetching with Hooks: https://react.dev/link/hooks-data-fetching"})
		}
		fnScope := scopeManager.Acquire(node, false)
		if fnScope == nil {
			panic(errors.New("Unable to acquire scope for the current node. This is a bug in eslint-plugin-react-hooks, please file an issue."))
		}
		pureScopes := map[*scope.Scope]bool{}
		var componentScope *scope.Scope
		for current := fnScope.Upper; current != nil; current = current.Upper {
			pureScopes[current] = true
			if current.Type == scope.TypeFunction || current.Type == "hook" || current.Type == "component" {
				componentScope = current
				break
			}
		}
		if componentScope == nil {
			return
		}

		var isStableKnownHookValue func(resolved *scope.Variable) bool
		isStableKnownHookValue = func(resolved *scope.Variable) bool {
			if v, ok := stableKnownValueCache[resolved]; ok {
				return v
			}
			result := stableKnownHookValue(resolved, setStateCallSites, stateVariables, useEffectEventVariables)
			stableKnownValueCache[resolved] = result
			return result
		}
		isFunctionWithoutCapturedValues := func(resolved *scope.Variable) bool {
			if v, ok := functionWithoutCapturedValueCache[resolved]; ok {
				return v
			}
			result := func() bool {
				if len(resolved.Defs) == 0 {
					return false
				}
				def := resolved.Defs[0]
				if def.Node == nil || childNode(def.Node, "id") == nil {
					return false
				}
				fnNode := def.Node
				var fnScope *scope.Scope
				for _, childScope := range componentScope.ChildScopes {
					block := childScope.Block
					if (fnNode.Type() == "FunctionDeclaration" && block == fnNode) ||
						(fnNode.Type() == "VariableDeclarator" && block.GetParent() == fnNode) {
						fnScope = childScope
						break
					}
				}
				if fnScope == nil {
					return false
				}
				for _, ref := range fnScope.Through {
					if ref.Resolved == nil {
						continue
					}
					if pureScopes[ref.Resolved.Scope] && !isStableKnownHookValue(ref.Resolved) {
						return false
					}
				}
				return true
			}()
			functionWithoutCapturedValueCache[resolved] = result
			return result
		}

		type cleanupRef struct {
			reference      *scope.Reference
			dependencyNode ast.Node
		}
		var cleanupKeys []string
		currentRefsInEffectCleanup := map[string]cleanupRef{}
		isInsideEffectCleanup := func(reference *scope.Reference) bool {
			isInReturnedFunction := false
			for cur := reference.From; cur != nil && cur.Block != node; cur = cur.Upper {
				if cur.Type == scope.TypeFunction {
					isInReturnedFunction = cur.Block.GetParent() != nil && cur.Block.GetParent().Type() == "ReturnStatement"
				}
			}
			return isInReturnedFunction
		}

		dependencies := &dependencyMap{entries: map[string]*dependency{}}
		optionalChains := map[string]bool{}
		var gather func(current *scope.Scope)
		gather = func(current *scope.Scope) {
			for _, reference := range current.References {
				if reference.Resolved == nil || !pureScopes[reference.Resolved.Scope] {
					continue
				}
				if !isAncestorNodeOf(node, reference.Identifier) {
					continue
				}
				dependencyNode := getDependency(reference.Identifier)
				dep, err := analyzePropertyChain(dependencyNode, optionalChains)
				if err != nil {
					continue
				}
				parent := dependencyNode.GetParent()
				if isEffect && dependencyNode.Type() == "Identifier" && isMemberLike(parent) {
					_, property, computed := memberParts(parent)
					if !computed && property != nil && property.Type() == "Identifier" && property.(*ast.Identifier).Name == "current" && isInsideEffectCleanup(reference) {
						if _, ok := currentRefsInEffectCleanup[dep]; !ok {
							cleanupKeys = append(cleanupKeys, dep)
						}
						currentRefsInEffectCleanup[dep] = cleanupRef{reference: reference, dependencyNode: dependencyNode}
					}
				}
				if parent != nil && (parent.Type() == "TSTypeQuery" || parent.Type() == "TSTypeReference") {
					continue
				}
				if len(reference.Resolved.Defs) == 0 {
					continue
				}
				def := reference.Resolved.Defs[0]
				if def.Node != nil {
					if init := childNode(def.Node, "init"); init != nil && init == node.GetParent() {
						continue
					}
				}
				if def.Type == "TypeParameter" || (parent != nil && parent.Type() == "GenericTypeAnnotation") {
					continue
				}
				if existing := dependencies.get(dep); existing == nil {
					isStable := isStableKnownHookValue(reference.Resolved) || isFunctionWithoutCapturedValues(reference.Resolved)
					dependencies.set(dep, &dependency{isStable: isStable, references: []*scope.Reference{reference}})
				} else {
					existing.references = append(existing.references, reference)
				}
			}
			for _, child := range current.ChildScopes {
				gather(child)
			}
		}
		gather(fnScope)

		for _, dep := range cleanupKeys {
			entry := currentRefsInEffectCleanup[dep]
			foundCurrentAssignment := false
			if entry.reference.Resolved != nil {
				for _, ref := range entry.reference.Resolved.References {
					m, ok := ref.Identifier.GetParent().(*ast.MemberExpression)
					if !ok || m.Computed || !isIdentifierNamed(m.Property, "current") {
						continue
					}
					if a, ok := m.GetParent().(*ast.AssignmentExpression); ok && a.Left == ast.Node(m) {
						foundCurrentAssignment = true
						break
					}
				}
			}
			if foundCurrentAssignment {
				continue
			}
			_, property, _ := memberParts(entry.dependencyNode.GetParent())
			reportProblem(linter.ReportDescriptor{Node: property, Message: "The ref value '" + dep + ".current' will likely have changed by the time this effect cleanup function runs. If this ref points to a node rendered by React, copy '" + dep + ".current' to a variable inside the effect, and use that variable in the cleanup function."})
		}

		staleAssignments := newOrderedSet()
		stableDependencies := newOrderedSet()
		for _, key := range dependencies.keys {
			d := dependencies.get(key)
			if d.isStable {
				stableDependencies.add(key)
			}
			for _, reference := range d.references {
				if reference.WriteExpr != nil && !staleAssignments.has(key) {
					staleAssignments.add(key)
					hookText := sc.GetText(reactiveHook)
					reportProblem(linter.ReportDescriptor{Node: reference.WriteExpr, Message: "Assignments to the '" + key + "' variable from inside React Hook " +
						hookText + " will be lost after each render. To preserve the value over time, store it in a useRef Hook and keep the mutable value in the '.current' property. Otherwise, you can move this variable directly inside " + hookText + "."})
				}
			}
		}
		if staleAssignments.size() > 0 {
			return
		}

		if declaredDependenciesNode == nil {
			if isAutoDepsHook {
				return
			}
			setStateInsideEffectWithoutDeps := ""
			for _, key := range dependencies.keys {
				if setStateInsideEffectWithoutDeps != "" {
					break
				}
				for _, reference := range dependencies.get(key).references {
					if setStateInsideEffectWithoutDeps != "" {
						break
					}
					if _, isSetState := setStateCallSites[reference.Identifier]; !isSetState {
						continue
					}
					fn := reference.From
					for fn != nil && fn.Type != scope.TypeFunction {
						fn = fn.Upper
					}
					if fn != nil && fn.Block == node {
						setStateInsideEffectWithoutDeps = key
					}
				}
			}
			if setStateInsideEffectWithoutDeps != "" {
				suggested := collectRecommendations(dependencies, nil, stableDependencies, newOrderedSet(), true).suggested
				list := strings.Join(suggested, ", ")
				reportProblem(linter.ReportDescriptor{
					Node: reactiveHook,
					Message: "React Hook " + reactiveHookName + " contains a call to '" + setStateInsideEffectWithoutDeps + "'. " +
						"Without a list of dependencies, this can lead to an infinite chain of updates. To fix this, pass [" + list + "] as a second argument to the " + reactiveHookName + " Hook.",
					Suggest: []linter.SuggestionDescriptor{{
						Desc: "Add dependencies array: [" + list + "]",
						Fix: func(fixer *linter.RuleFixer) []linter.Fix {
							return linter.Fixes(fixer.InsertTextAfter(node, ", ["+list+"]"))
						},
					}},
				})
			}
			return
		}
		if isAutoDepsHook && isNullLiteral(declaredDependenciesNode) {
			return
		}

		var declared []declaredDependency
		externalDependencies := newOrderedSet()
		_, isArrayExpression := declaredDependenciesNode.(*ast.ArrayExpression)
		isTSAsArrayExpression := false
		if as, ok := declaredDependenciesNode.(*ast.TSAsExpression); ok {
			_, isTSAsArrayExpression = as.Expression.(*ast.ArrayExpression)
		}
		if !isArrayExpression && !isTSAsArrayExpression {
			reportProblem(linter.ReportDescriptor{Node: declaredDependenciesNode, Message: "React Hook " + sc.GetText(reactiveHook) + " was passed a dependency list that is not an array literal. This means we can't statically verify whether you've passed the correct dependencies."})
		} else {
			arrayExpression := declaredDependenciesNode
			if isTSAsArrayExpression {
				arrayExpression = declaredDependenciesNode.(*ast.TSAsExpression).Expression
			}
			for _, element := range arrayExpression.(*ast.ArrayExpression).Elements {
				if element == nil {
					continue
				}
				if element.Type() == "SpreadElement" {
					reportProblem(linter.ReportDescriptor{Node: element, Message: "React Hook " + sc.GetText(reactiveHook) + " has a spread element in its dependency array. This means we can't statically verify whether you've passed the correct dependencies."})
					continue
				}
				if useEffectEventVariables[element] {
					text := sc.GetText(element)
					el := element
					reportProblem(linter.ReportDescriptor{
						Node:    element,
						Message: "Functions returned from `useEffectEvent` must not be included in the dependency array. Remove `" + text + "` from the list.",
						Suggest: []linter.SuggestionDescriptor{{
							Desc: "Remove the dependency `" + text + "`",
							Fix: func(fixer *linter.RuleFixer) []linter.Fix {
								return linter.Fixes(fixer.RemoveRange(el.GetRange()))
							},
						}},
					})
				}
				key, err := analyzePropertyChain(element, nil)
				if err != nil {
					if lit, ok := element.(*ast.Literal); ok {
						value := rawLiteralValue(lit)
						s, isString := value.(string)
						if jsTruthy(value) && isString && dependencies.get(s) != nil {
							reportProblem(linter.ReportDescriptor{Node: element, Message: "The " + lit.Raw + " literal is not a valid dependency because it never changes. Did you mean to include " + s + " in the array instead?"})
						} else {
							reportProblem(linter.ReportDescriptor{Node: element, Message: "The " + lit.Raw + " literal is not a valid dependency because it never changes. You can safely remove it."})
						}
					} else {
						reportProblem(linter.ReportDescriptor{Node: element, Message: "React Hook " + sc.GetText(reactiveHook) + " has a complex expression in the dependency array. Extract it to a separate variable so it can be statically checked."})
					}
					continue
				}
				maybeID := element
				for maybeID != nil && (isMemberLike(maybeID) || maybeID.Type() == "ChainExpression") {
					if c, ok := maybeID.(*ast.ChainExpression); ok {
						maybeID, _, _ = memberParts(c.Expression)
					} else {
						maybeID, _, _ = memberParts(maybeID)
					}
				}
				isDeclaredInComponent := true
				for _, ref := range componentScope.Through {
					if ref.Identifier == maybeID {
						isDeclaredInComponent = false
						break
					}
				}
				declared = append(declared, declaredDependency{key: key, node: element})
				if !isDeclaredInComponent {
					externalDependencies.add(key)
				}
			}
		}

		rec := collectRecommendations(dependencies, declared, stableDependencies, externalDependencies, isEffect)
		suggestedDeps := rec.suggested
		problemCount := rec.duplicate.size() + rec.missing.size() + rec.unnecessary.size()
		if problemCount == 0 {
			for _, c := range scanForConstructions(declared, declaredDependenciesNode, componentScope, fnScope) {
				wrapperHook, constructionType := "useMemo", "initialization"
				if c.depType == "function" {
					wrapperHook, constructionType = "useCallback", "definition"
				}
				name, _ := nameOf(c.def.Name)
				defaultAdvice := "wrap the " + constructionType + " of '" + name + "' in its own " + wrapperHook + "() Hook."
				advice := "Move it inside the " + reactiveHookName + " callback. Alternatively, " + defaultAdvice
				if c.isUsedOutsideOfHook {
					advice = "To fix this, " + defaultAdvice
				}
				causation := "makes"
				if c.depType == "conditional" || c.depType == "logical expression" {
					causation = "could make"
				}
				message := "The '" + name + "' " + c.depType + " " + causation + " the dependencies of " + reactiveHookName +
					" Hook (at line " + strconv.Itoa(declaredDependenciesNode.GetLoc().Start.Line) + ") change on every render. " + advice
				var suggest []linter.SuggestionDescriptor
				if c.isUsedOutsideOfHook && c.def.Type == scope.DefVariable && c.depType == "function" {
					init := childNode(c.def.Node, "init")
					suggest = []linter.SuggestionDescriptor{{
						Desc: "Wrap the " + constructionType + " of '" + name + "' in its own " + wrapperHook + "() Hook.",
						Fix: func(fixer *linter.RuleFixer) []linter.Fix {
							return linter.Fixes(fixer.InsertTextBefore(init, "useCallback("), fixer.InsertTextAfter(init, ")"))
						},
					}}
				}
				reportProblem(linter.ReportDescriptor{Node: c.def.Node, Message: message, Suggest: suggest})
			}
			return
		}
		if !isEffect && rec.missing.size() > 0 {
			suggestedDeps = collectRecommendations(dependencies, nil, stableDependencies, externalDependencies, isEffect).suggested
		}
		declaredKeys := make([]string, len(declared))
		for i, d := range declared {
			declaredKeys[i] = d.key
		}
		sortedKeys := append([]string{}, declaredKeys...)
		sortJS(sortedKeys)
		if strings.Join(declaredKeys, ",") == strings.Join(sortedKeys, ",") {
			sortJS(suggestedDeps)
		}
		formatDependency := func(path string) string {
			members := strings.Split(path, ".")
			var b strings.Builder
			for i, member := range members {
				if i != 0 {
					if optionalChains[strings.Join(members[:i+1], ".")] {
						b.WriteString("?.")
					} else {
						b.WriteString(".")
					}
				}
				b.WriteString(member)
			}
			return b.String()
		}
		getWarningMessage := func(deps *orderedSet, singlePrefix, label, fixVerb string) string {
			if deps.size() == 0 {
				return ""
			}
			names := append([]string{}, deps.items...)
			sortJS(names)
			for i, name := range names {
				names[i] = "'" + formatDependency(name) + "'"
			}
			prefix, noun, pronoun := singlePrefix+" ", "dependency", "it"
			if deps.size() > 1 {
				prefix, noun, pronoun = "", "dependencies", "them"
			}
			return prefix + label + " " + noun + ": " + joinEnglish(names) + ". Either " + fixVerb + " " + pronoun + " or remove the dependency array."
		}

		extraWarning := ""
		if rec.unnecessary.size() > 0 {
			badRef := ""
			for _, key := range rec.unnecessary.items {
				if strings.HasSuffix(key, ".current") {
					badRef = key
					break
				}
			}
			if badRef != "" {
				extraWarning = " Mutable values like '" + badRef + "' aren't valid dependencies because mutating them doesn't re-render the component."
			} else if externalDependencies.size() > 0 {
				dep := externalDependencies.items[0]
				if _, ok := fnScope.Set[dep]; !ok {
					extraWarning = " Outer scope values like '" + dep + "' aren't valid dependencies because mutating them doesn't re-render the component."
				}
			}
		}
		if extraWarning == "" && rec.missing.has("props") {
			propDep := dependencies.get("props")
			if propDep == nil {
				return
			}
			isPropsOnlyUsedInMembers := true
			for _, ref := range propDep.references {
				if !isAncestorNodeOf(componentScope.Block, ref.Identifier) {
					isPropsOnlyUsedInMembers = false
					break
				}
				parent := ref.Identifier.GetParent()
				if parent == nil || !isMemberLike(parent) {
					isPropsOnlyUsedInMembers = false
					break
				}
			}
			if isPropsOnlyUsedInMembers {
				extraWarning = " However, 'props' will change when *any* prop changes, so the preferred fix is to destructure the 'props' object outside of the " +
					reactiveHookName + " call and refer to those specific props inside " + sc.GetText(reactiveHook) + "."
			}
		}
		if extraWarning == "" && rec.missing.size() > 0 {
			missingCallbackDep := ""
			for _, missingDep := range rec.missing.items {
				if missingCallbackDep != "" {
					break
				}
				topScopeRef := componentScope.Set[missingDep]
				usedDep := dependencies.get(missingDep)
				if usedDep == nil || len(usedDep.references) == 0 || usedDep.references[0].Resolved != topScopeRef || topScopeRef == nil {
					continue
				}
				if len(topScopeRef.Defs) == 0 {
					continue
				}
				def := topScopeRef.Defs[0]
				if def == nil || def.Name == nil || def.Type != scope.DefParameter {
					continue
				}
				isFunctionCall := false
				for _, reference := range usedDep.references {
					id := reference.Identifier
					if p := id.GetParent(); p != nil && (p.Type() == "CallExpression" || p.Type() == "OptionalCallExpression") && childNode(p, "callee") == id {
						isFunctionCall = true
						break
					}
				}
				if isFunctionCall {
					missingCallbackDep = missingDep
				}
			}
			if missingCallbackDep != "" {
				extraWarning = " If '" + missingCallbackDep + "' changes too often, find the parent component that defines it and wrap that definition in useCallback."
			}
		}
		if extraWarning == "" && rec.missing.size() > 0 {
			var setter, missing, form string
			found := false
			for _, missingDep := range rec.missing.items {
				if found {
					break
				}
				usedDep := dependencies.get(missingDep)
				for _, reference := range usedDep.references {
					id := reference.Identifier
					for maybeCall := id.GetParent(); maybeCall != nil && maybeCall != componentScope.Block; maybeCall = maybeCall.GetParent() {
						call, ok := maybeCall.(*ast.CallExpression)
						if !ok {
							continue
						}
						stateVariable, isCallSite := setStateCallSites[call.Callee]
						if !isCallSite || stateVariable == nil {
							continue
						}
						calleeName, _ := nameOf(call.Callee)
						if name, ok := nameOf(stateVariable); ok && name == missingDep {
							setter, missing, form, found = calleeName, missingDep, "updater", true
						} else if stateVariables[id] {
							setter, missing, form, found = calleeName, missingDep, "reducer", true
						} else if reference.Resolved != nil && len(reference.Resolved.Defs) > 0 && reference.Resolved.Defs[0].Type == scope.DefParameter {
							setter, missing, form, found = calleeName, missingDep, "inlineReducer", true
						}
						break
					}
					if found {
						break
					}
				}
			}
			if found {
				switch form {
				case "reducer":
					extraWarning = " You can also replace multiple useState variables with useReducer if '" + setter + "' needs the current value of '" + missing + "'."
				case "inlineReducer":
					extraWarning = " If '" + setter + "' needs the current value of '" + missing + "', you can also switch to useReducer instead of useState and read '" + missing + "' in the reducer."
				case "updater":
					extraWarning = " You can also do a functional update '" + setter + "(" + firstCodeUnit(missing) + " => ...)' if you only need '" + missing + "' in the '" + setter + "' call."
				}
			}
		}
		message := getWarningMessage(rec.missing, "a", "missing", "include")
		if message == "" {
			message = getWarningMessage(rec.unnecessary, "an", "unnecessary", "exclude")
		}
		if message == "" {
			message = getWarningMessage(rec.duplicate, "a", "duplicate", "omit")
		}
		formatted := make([]string, len(suggestedDeps))
		for i, d := range suggestedDeps {
			formatted[i] = formatDependency(d)
		}
		list := strings.Join(formatted, ", ")
		depsNode := declaredDependenciesNode
		reportProblem(linter.ReportDescriptor{
			Node:    declaredDependenciesNode,
			Message: "React Hook " + sc.GetText(reactiveHook) + " has " + message + extraWarning,
			Suggest: []linter.SuggestionDescriptor{{
				Desc: "Update the dependencies array to be: [" + list + "]",
				Fix: func(fixer *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(fixer.ReplaceText(depsNode, "["+list+"]"))
				},
			}},
		})
	}

	visitCallExpression := func(n ast.Node) {
		node := n.(*ast.CallExpression)
		callbackIndex := getReactiveHookCallbackIndex(node.Callee, options)
		if callbackIndex == -1 {
			return
		}
		var callback ast.Node
		if callbackIndex < len(node.Arguments) {
			callback = node.Arguments[callbackIndex]
		}
		reactiveHook := node.Callee
		reactiveHookName, _ := nameOf(getNodeWithoutReactNamespaceDeps(reactiveHook))
		var maybeNode, declaredDependenciesNode ast.Node
		if callbackIndex+1 < len(node.Arguments) {
			maybeNode = node.Arguments[callbackIndex+1]
		}
		if maybeNode != nil && !isIdentifierNamed(maybeNode, "undefined") {
			declaredDependenciesNode = maybeNode
		}
		isEffect := effectNamePattern.MatchString(reactiveHookName)
		if callback == nil {
			reportProblem(linter.ReportDescriptor{Node: reactiveHook, Message: "React Hook " + reactiveHookName + " requires an effect callback. Did you forget to pass a callback to the hook?"})
			return
		}
		if maybeNode == nil && isEffect && options.requireExplicitEffectDeps {
			reportProblem(linter.ReportDescriptor{Node: reactiveHook, Message: "React Hook " + reactiveHookName + " always requires dependencies. Please add a dependency array or an explicit `undefined`"})
		}
		isAutoDepsHook := false
		for _, h := range options.experimentalAutoDependenciesHooks {
			if h == reactiveHookName {
				isAutoDepsHook = true
			}
		}
		noDeps := declaredDependenciesNode == nil || (isAutoDepsHook && isNullLiteral(declaredDependenciesNode))
		if noDeps && !isEffect {
			if reactiveHookName == "useMemo" || reactiveHookName == "useCallback" {
				reportProblem(linter.ReportDescriptor{Node: reactiveHook, Message: "React Hook " + reactiveHookName + " does nothing when called with only one argument. Did you forget to pass an array of dependencies?"})
			}
			return
		}
		for {
			as, ok := callback.(*ast.TSAsExpression)
			if !ok {
				break
			}
			callback = as.Expression
		}
		switch cb := callback.(type) {
		case *ast.FunctionExpression, *ast.ArrowFunctionExpression:
			visitFunctionWithDependencies(cb, declaredDependenciesNode, reactiveHook, reactiveHookName, isEffect, isAutoDepsHook)
			return
		case *ast.Identifier:
			if noDeps {
				return
			}
			if array, ok := declaredDependenciesNode.(*ast.ArrayExpression); ok {
				for _, el := range array.Elements {
					if isIdentifierNamed(el, cb.Name) {
						return
					}
				}
			}
			variable := sc.GetScope(cb).Set[cb.Name]
			if variable == nil {
				return
			}
			if len(variable.Defs) > 0 && variable.Defs[0].Node != nil {
				def := variable.Defs[0]
				if def.Type == scope.DefParameter {
					reportProblem(linter.ReportDescriptor{Node: reactiveHook, Message: getUnknownDependenciesMessage(reactiveHookName)})
					return
				}
				if def.Type == scope.DefVariable || def.Type == scope.DefFunctionName {
					switch d := def.Node.(type) {
					case *ast.FunctionDeclaration:
						visitFunctionWithDependencies(d, declaredDependenciesNode, reactiveHook, reactiveHookName, isEffect, isAutoDepsHook)
						return
					case *ast.VariableDeclarator:
						switch d.Init.(type) {
						case *ast.ArrowFunctionExpression, *ast.FunctionExpression:
							visitFunctionWithDependencies(d.Init, declaredDependenciesNode, reactiveHook, reactiveHookName, isEffect, isAutoDepsHook)
							return
						}
					}
				}
			}
			name := cb.Name
			depsNode := declaredDependenciesNode
			reportProblem(linter.ReportDescriptor{
				Node:    reactiveHook,
				Message: "React Hook " + reactiveHookName + " has a missing dependency: '" + name + "'. Either include it or remove the dependency array.",
				Suggest: []linter.SuggestionDescriptor{{
					Desc: "Update the dependencies array to be: [" + name + "]",
					Fix: func(fixer *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(fixer.ReplaceText(depsNode, "["+name+"]"))
					},
				}},
			})
		default:
			reportProblem(linter.ReportDescriptor{Node: reactiveHook, Message: getUnknownDependenciesMessage(reactiveHookName)})
		}
	}

	return linter.Listeners{"CallExpression": visitCallExpression}
}

// stableKnownHookValue ports isStableKnownHookValue: whether a variable
// holds a value that never changes between renders (a ref, a setState or
// dispatch function, a useEffectEvent function, a constant literal). It
// records setState call sites, state variables and useEffectEvent
// references as it goes, as upstream does.
func stableKnownHookValue(resolved *scope.Variable, setStateCallSites map[ast.Node]ast.Node, stateVariables, useEffectEventVariables map[ast.Node]bool) bool {
	if len(resolved.Defs) == 0 {
		return false
	}
	def := resolved.Defs[0]
	defNode, ok := def.Node.(*ast.VariableDeclarator)
	if !ok || defNode.Init == nil {
		return false
	}
	init := defNode.Init
	for {
		as, ok := init.(*ast.TSAsExpression)
		if !ok {
			break
		}
		init = as.Expression
	}
	if declaration, ok := defNode.GetParent().(*ast.VariableDeclaration); ok && declaration.Kind == "const" {
		if lit, ok := init.(*ast.Literal); ok && lit.Regex == nil && lit.Bigint == "" {
			switch lit.Value.(type) {
			case string, float64, nil:
				return true
			}
		}
	}
	call, ok := init.(*ast.CallExpression)
	if !ok {
		return false
	}
	callee := call.Callee
	if m, ok := callee.(*ast.MemberExpression); ok && !m.Computed && m.Property != nil {
		if name, ok := nameOf(m.Object); ok && name == "React" {
			callee = m.Property
		}
	}
	calleeID, ok := callee.(*ast.Identifier)
	if !ok {
		return false
	}
	id := defNode.ID
	_, idIsIdentifier := id.(*ast.Identifier)
	name := calleeID.Name
	var firstIdentifier ast.Node
	if len(resolved.Identifiers) > 0 {
		firstIdentifier = resolved.Identifiers[0]
	}
	switch {
	case name == "useRef" && idIsIdentifier:
		return true
	case name == "useEffectEvent" && idIsIdentifier:
		for _, ref := range resolved.References {
			useEffectEventVariables[ref.Identifier] = true
		}
		return true
	case name == "useState" || name == "useReducer" || name == "useActionState":
		pattern, ok := id.(*ast.ArrayPattern)
		if !ok || len(pattern.Elements) != 2 {
			return false
		}
		if pattern.Elements[1] != nil && pattern.Elements[1] == firstIdentifier {
			if name == "useState" {
				writeCount := 0
				for _, reference := range resolved.References {
					if reference.IsWrite() {
						writeCount++
					}
					if writeCount > 1 {
						return false
					}
					setStateCallSites[reference.Identifier] = pattern.Elements[0]
				}
			}
			return true
		}
		if pattern.Elements[0] != nil && pattern.Elements[0] == firstIdentifier {
			if name == "useState" {
				for _, reference := range resolved.References {
					stateVariables[reference.Identifier] = true
				}
			}
			return false
		}
	case name == "useTransition":
		pattern, ok := id.(*ast.ArrayPattern)
		if ok && len(pattern.Elements) == 2 && pattern.Elements[1] != nil && pattern.Elements[1] == firstIdentifier {
			return true
		}
	}
	return false
}

func childNode(n ast.Node, name string) ast.Node {
	v, ok := n.Prop(name)
	if !ok {
		return nil
	}
	child, _ := v.(ast.Node)
	return child
}

func isIdentifierNamed(n ast.Node, name string) bool {
	id, ok := n.(*ast.Identifier)
	return ok && id.Name == name
}

func rawLiteralValue(n *ast.Literal) any {
	if n.Regex != nil {
		return &jsvalue.RegExp{Pattern: n.Regex.Pattern, Flags: n.Regex.Flags}
	}
	if n.Bigint != "" {
		return n.Bigint + "n"
	}
	return n.Value
}

func jsTruthy(v any) bool {
	switch x := v.(type) {
	case nil, jsvalue.UndefinedType:
		return false
	case bool:
		return x
	case float64:
		return x != 0 && x == x
	case string:
		return x != ""
	}
	return true
}

// firstCodeUnit is JavaScript's slice(0, 1): the first UTF-16 code unit.
func firstCodeUnit(s string) string {
	for _, r := range s {
		if r >= 0x10000 {
			return string(rune(0xD800 + ((r - 0x10000) >> 10)))
		}
		return string(r)
	}
	return ""
}
