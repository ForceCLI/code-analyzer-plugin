package lwc

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// isSSREscape ports util/ssr.js: an if statement or conditional expression
// whose test checks !import.meta.env.SSR or typeof window or document !==,
// alone or as an operand of &&.
func isSSREscape(n ast.Node) bool {
	switch v := n.(type) {
	case *ast.IfStatement:
		return checkSSRConditional(v.Test)
	case *ast.ConditionalExpression:
		return checkSSRConditional(v.Test)
	}
	return false
}

func checkSSRConditional(test ast.Node) bool {
	switch v := test.(type) {
	case *ast.UnaryExpression:
		return v.Operator == "!" && isMetaEnvCheck(v)
	case *ast.BinaryExpression:
		return v.Operator == "!==" && isWindowOrDocumentCheck(v)
	case *ast.LogicalExpression:
		return v.Operator == "&&" && (checkSSRConditional(v.Right) || checkSSRConditional(v.Left))
	}
	return false
}

// isMetaEnvCheck reports whether n is !import.meta.env.SSR.
func isMetaEnvCheck(n *ast.UnaryExpression) bool {
	ssr, ok := n.Argument.(*ast.MemberExpression)
	if !ok {
		return false
	}
	if name, isID := identifierName(ssr.Property); !isID || name != "SSR" {
		return false
	}
	env, ok := ssr.Object.(*ast.MemberExpression)
	if !ok {
		return false
	}
	if name, isID := identifierName(env.Property); !isID || name != "env" {
		return false
	}
	meta, ok := env.Object.(*ast.MetaProperty)
	if !ok {
		return false
	}
	if name, isID := identifierName(meta.Property); !isID || name != "meta" {
		return false
	}
	name, _ := nameProp(meta.Meta)
	return name == "import"
}

func isWindowOrDocumentCheck(n *ast.BinaryExpression) bool {
	left, ok := n.Left.(*ast.UnaryExpression)
	if !ok || left.Operator != "typeof" {
		return false
	}
	name, ok := identifierName(left.Argument)
	return ok && (name == "document" || name == "window")
}

// ssrModuleInfo is the part of analyze-component.js's module record that
// the SSR rules read.
type ssrModuleInfo struct {
	isLWC                                   bool
	methodsReachableDuringSSR               map[string]bool
	moduleScopedFunctionsReachableDuringSSR map[string]bool
}

// moduleScopedFunctions returns the names of the function declarations of
// the module's body and of its variable declarations of one identifier
// initialized with a function or arrow function expression.
func moduleScopedFunctions(program *ast.Program) map[string]bool {
	names := map[string]bool{}
	for _, statement := range program.Body {
		switch v := statement.(type) {
		case *ast.FunctionDeclaration:
			if name, _ := nameProp(v.ID); name != "" {
				names[name] = true
			}
		case *ast.VariableDeclaration:
			if len(v.Declarations) != 1 {
				continue
			}
			declarator := v.Declarations[0].(*ast.VariableDeclarator)
			id, ok := declarator.ID.(*ast.Identifier)
			if !ok || declarator.Init == nil {
				continue
			}
			if t := declarator.Init.Type(); (t == "ArrowFunctionExpression" || t == "FunctionExpression") && id.Name != "" {
				names[id.Name] = true
			}
		}
	}
	return names
}

func importsLightningElementClass(program *ast.Program) bool {
	for _, statement := range program.Body {
		decl, ok := statement.(*ast.ImportDeclaration)
		if !ok || !isStringLiteral(decl.Source, "lwc") {
			continue
		}
		for _, s := range decl.Specifiers {
			if specifier, ok := s.(*ast.ImportSpecifier); ok {
				if name, ok := identifierName(specifier.Imported); ok && name == "LightningElement" {
					return true
				}
			}
		}
	}
	return false
}

// lwcClassDeclaration returns the first class declaration of the module's
// body, exported as default or not, that extends an identifier named
// LightningElement.
func lwcClassDeclaration(program *ast.Program) *ast.ClassDeclaration {
	for _, statement := range program.Body {
		var class *ast.ClassDeclaration
		switch v := statement.(type) {
		case *ast.ClassDeclaration:
			class = v
		case *ast.ExportDefaultDeclaration:
			class, _ = v.Declaration.(*ast.ClassDeclaration)
		}
		if class == nil {
			continue
		}
		if name, ok := identifierName(class.SuperClass); ok && name == "LightningElement" {
			return class
		}
	}
	return nil
}

// methodInterdependencies returns the methods of the class with an
// identifier key, the methods that each one calls on this, and the names
// of the getters.
func methodInterdependencies(class *ast.ClassDeclaration) (map[string][]string, []string) {
	dependencies := map[string][]string{}
	var getters []string
	members := class.Body.(*ast.ClassBody).Body
	for _, member := range members {
		m, ok := member.(*ast.MethodDefinition)
		if !ok {
			continue
		}
		if name, ok := identifierName(m.Key); ok {
			dependencies[name] = []string{}
			if m.Kind == "get" {
				getters = append(getters, name)
			}
		}
	}
	for _, member := range members {
		m, ok := member.(*ast.MethodDefinition)
		if !ok {
			continue
		}
		// Upstream reads key.name, which is the name of a private method
		// too, and pushes to the dependencies of that name. It throws when
		// the class has no method with an identifier key of that name (a
		// key that is a string literal, or a private name that no public
		// method shares); the port does not record the calls of such a
		// method.
		methodName, hasName := nameProp(m.Key)
		_, known := dependencies[methodName]
		ast.Walk(nodeProp(m.Value, "body"), func(n ast.Node) bool {
			if member, ok := n.(*ast.MemberExpression); ok && member.Object.Type() == "ThisExpression" {
				if invoked, ok := identifierName(member.Property); ok && hasName && known {
					if _, isMethod := dependencies[invoked]; isMethod {
						dependencies[methodName] = append(dependencies[methodName], invoked)
					}
				}
			}
			return !isSSREscape(n)
		}, nil)
	}
	return dependencies, getters
}

// methodsReachableDuringSSR returns the methods that connectedCallback,
// the constructor, render and the getters call, directly or through
// other methods.
func methodsReachableDuringSSR(dependencies map[string][]string, getters []string) map[string]bool {
	reachable := map[string]bool{}
	var mark func(string)
	mark = func(name string) {
		if reachable[name] {
			return
		}
		invoked, ok := dependencies[name]
		if !ok {
			return
		}
		reachable[name] = true
		for _, m := range invoked {
			mark(m)
		}
	}
	for _, name := range append([]string{"connectedCallback", "constructor", "render"}, getters...) {
		mark(name)
	}
	return reachable
}

// functionsReachableDuringSSR returns the module scoped functions that the
// class calls outside of its methods that are not reachable.
func functionsReachableDuringSSR(reachableMethods, moduleFunctions map[string]bool, class *ast.ClassDeclaration) map[string]bool {
	reachable := map[string]bool{}
	ast.Walk(class, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.MethodDefinition:
			if name, ok := identifierName(v.Key); ok {
				return reachableMethods[name]
			}
		case *ast.CallExpression:
			if name, ok := identifierName(v.Callee); ok && moduleFunctions[name] {
				reachable[name] = true
			}
		}
		return true
	}, nil)
	return reachable
}

// analyzeSSR ports analyze of analyze-component.js.
func analyzeSSR(program *ast.Program) *ssrModuleInfo {
	info := &ssrModuleInfo{methodsReachableDuringSSR: map[string]bool{}, moduleScopedFunctionsReachableDuringSSR: map[string]bool{}}
	if !importsLightningElementClass(program) {
		return info
	}
	class := lwcClassDeclaration(program)
	if class == nil {
		return info
	}
	info.isLWC = true
	dependencies, getters := methodInterdependencies(class)
	info.methodsReachableDuringSSR = methodsReachableDuringSSR(dependencies, getters)
	info.moduleScopedFunctionsReachableDuringSSR = functionsReachableDuringSSR(info.methodsReachableDuringSSR, moduleScopedFunctions(program), class)
	return info
}

// ssrReachability ports reachableDuringSSRPartial of rule-helpers.js: the
// state of the traversal (the reachable function and method the traversal
// is in, and the SSR escape it is in) and the listeners that keep it. Each
// piece of state is one node, as upstream's is: the exit of a nested
// method, or of a nested SSR escape, clears it for the rest of the outer
// one.
type ssrReachability struct {
	info              *ssrModuleInfo
	reachableFunction ast.Node
	reachableMethod   ast.Node
	skippedBlock      ast.Node
	skippedCondition  ast.Node
}

func (r *ssrReachability) functionReachable(name string) bool {
	return !r.info.isLWC || r.info.moduleScopedFunctionsReachableDuringSSR[name]
}

func (r *ssrReachability) enterFunctionExpression(n ast.Node) {
	if r.reachableFunction != nil {
		return
	}
	declarator, ok := n.GetParent().(*ast.VariableDeclarator)
	if !ok {
		return
	}
	if name, ok := identifierName(declarator.ID); ok && r.functionReachable(name) {
		r.reachableFunction = n
	}
}

func (r *ssrReachability) exitFunction(n ast.Node) {
	if n == r.reachableFunction {
		r.reachableFunction = nil
	}
}

func (r *ssrReachability) listeners() linter.Listeners {
	return linter.Listeners{
		"Program": func(n ast.Node) {
			r.info = analyzeSSR(n.(*ast.Program))
		},
		"FunctionDeclaration": func(n ast.Node) {
			if r.reachableFunction != nil {
				return
			}
			if name, ok := identifierName(n.(*ast.FunctionDeclaration).ID); ok && r.functionReachable(name) {
				r.reachableFunction = n
			}
		},
		"FunctionDeclaration:exit":     r.exitFunction,
		"FunctionExpression":           r.enterFunctionExpression,
		"FunctionExpression:exit":      r.exitFunction,
		"ArrowFunctionExpression":      r.enterFunctionExpression,
		"ArrowFunctionExpression:exit": r.exitFunction,
		"MethodDefinition": func(n ast.Node) {
			name, ok := identifierName(n.(*ast.MethodDefinition).Key)
			if ok && (!r.info.isLWC || r.info.methodsReachableDuringSSR[name]) {
				r.reachableMethod = n
			}
		},
		"MethodDefinition:exit": func(ast.Node) {
			r.reachableMethod = nil
		},
		"IfStatement": func(n ast.Node) {
			if isSSREscape(n) {
				r.skippedBlock = n
			}
		},
		"IfStatement:exit": func(n ast.Node) {
			if r.skippedBlock == n {
				r.skippedBlock = nil
			}
		},
		"ConditionalExpression": func(n ast.Node) {
			if isSSREscape(n) {
				r.skippedCondition = n
			}
		},
		"ConditionalExpression:exit": func(n ast.Node) {
			if r.skippedCondition == n {
				r.skippedCondition = nil
			}
		},
	}
}

func (r *ssrReachability) insideSkippedBlock() bool {
	return r.skippedBlock != nil || r.skippedCondition != nil
}

// unreachable is the check of the rules that look at code reachable from
// a method or function reachable during SSR, or at module scope.
func (r *ssrReachability) unreachable(ctx *linter.RuleContext, n ast.Node) bool {
	return (r.reachableMethod == nil && r.reachableFunction == nil && !inModuleScope(ctx, n)) || r.insideSkippedBlock()
}

// inModuleScope reports whether no ancestor of n is a function.
func inModuleScope(ctx *linter.RuleContext, n ast.Node) bool {
	for _, a := range ctx.SourceCode.GetAncestors(n) {
		switch a.Type() {
		case "FunctionDeclaration", "FunctionExpression", "ArrowFunctionExpression":
			return false
		}
	}
	return true
}

// nameOrUndefined is node.name, or undefined for nodes without a name.
func nameOrUndefined(n ast.Node) any {
	if name, ok := nameProp(n); ok {
		return name
	}
	return jsvalue.Undefined
}

// noReferenceDuringSSR ports noReferenceDuringSSR of rule-helpers.js.
// Upstream also has an ExpressionStatement listener, which never reports:
// it looks up the reference of the statement node itself, which no
// reference has.
func noReferenceDuringSSR(ctx *linter.RuleContext, forbidden map[string]bool, messageID, globalMessageID string) linter.Listeners {
	r := &ssrReachability{}
	listeners := r.listeners()
	listeners["MemberExpression"] = func(n ast.Node) {
		if r.unreachable(ctx, n) {
			return
		}
		node := n.(*ast.MemberExpression)
		object, objectIsID := node.Object.(*ast.Identifier)
		property, propertyIsID := identifierName(node.Property)
		parentMember, parentIsMember := node.GetParent().(*ast.MemberExpression)
		parentCall, parentIsCall := node.GetParent().(*ast.CallExpression)
		isGlobal := func() bool {
			return isGlobalIdentifier(object, ctx.SourceCode.GetScope(node))
		}
		switch {
		case parentIsMember && objectIsID && ((object.Name == "globalThis" && !parentMember.Optional) || object.Name == "window") &&
			propertyIsID && forbidden[property] && isGlobal():
			// globalThis.document.addEventListener(...), window.location.href
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: globalMessageID,
				Data:      map[string]any{"identifier": property, "property": nameOrUndefined(parentMember.Property)},
			})
		case parentIsCall && !parentCall.Optional && objectIsID && object.Name == "globalThis" && propertyIsID && forbidden[property] && isGlobal():
			// globalThis.addEventListener(...)
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID, Data: map[string]any{"identifier": property}})
		case !parentIsMember && objectIsID && forbidden[object.Name] && isGlobal():
			// window.addEventListener(...), document?.addEventListener(...)
			var identifier any = object.Name
			if object.Name == "window" {
				identifier = nameOrUndefined(node.Property)
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID, Data: map[string]any{"identifier": identifier}})
		}
	}
	listeners["Identifier"] = func(n ast.Node) {
		if r.unreachable(ctx, n) {
			return
		}
		node := n.(*ast.Identifier)
		if !forbidden[node.Name] {
			return
		}
		report := false
		switch parent := node.GetParent().(type) {
		case *ast.CallExpression, *ast.ExpressionStatement, *ast.AssignmentExpression:
			// doSomethingWith(window)
			report = true
		case *ast.BinaryExpression:
			// value instanceof Element
			report = parent.Operator == "instanceof" && parent.Right == n
		}
		if report && isGlobalIdentifier(node, ctx.SourceCode.GetScope(node)) {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID, Data: map[string]any{"identifier": node.Name}})
		}
	}
	return listeners
}

// ssrNoRestrictedBrowserGlobals ports ssr-no-restricted-browser-globals.
func ssrNoRestrictedBrowserGlobals(ctx *linter.RuleContext) linter.Listeners {
	forbidden := make(map[string]bool, len(ssrForbiddenGlobalNames))
	for _, name := range ssrForbiddenGlobalNames {
		forbidden[name] = true
	}
	// Upstream reads Object.entries of the restricted-globals option and
	// throws when an option object has no restricted-globals; the port
	// reads such an object as one without restricted globals.
	restricted, _ := ctx.ObjectOption(0)["restricted-globals"].(map[string]any)
	for name, isRestricted := range restricted {
		if b, _ := isRestricted.(bool); b {
			forbidden[name] = true
		} else {
			delete(forbidden, name)
		}
	}
	return noReferenceDuringSSR(ctx, forbidden, "prohibitedBrowserAPIUsage", "prohibitedBrowserAPIUsageGlobal")
}

var ssrDisallowedProperties = map[string]bool{
	"attachInternals":        true,
	"children":               true,
	"childNodes":             true,
	"dispatchEvent":          true,
	"firstChild":             true,
	"firstElementChild":      true,
	"getBoundingClientRect":  true,
	"getElementsByClassName": true,
	"getElementsByTagName":   true,
	"lastChild":              true,
	"lastElementChild":       true,
	"ownerDocument":          true,
	"querySelector":          true,
	"querySelectorAll":       true,
}

// ssrNoUnsupportedProperties ports ssr-no-unsupported-properties
// (noPropertyAccessDuringSSR of rule-helpers.js), which looks only inside
// methods reachable during SSR.
func ssrNoUnsupportedProperties(ctx *linter.RuleContext) linter.Listeners {
	r := &ssrReachability{}
	listeners := r.listeners()
	listeners["MemberExpression"] = func(n ast.Node) {
		if r.reachableMethod == nil || r.insideSkippedBlock() {
			return
		}
		node := n.(*ast.MemberExpression)
		if node.Object.Type() != "ThisExpression" {
			return
		}
		switch node.GetParent().Type() {
		case "CallExpression", "MemberExpression":
		default:
			return
		}
		if name, ok := identifierName(node.Property); ok && ssrDisallowedProperties[name] {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "propertyAccessFound", Data: map[string]any{"identifier": name}})
		}
	}
	return listeners
}

// ssrNoNodeEnv ports ssr-no-node-env (noNodeEnvInSSR of rule-helpers.js).
func ssrNoNodeEnv(ctx *linter.RuleContext) linter.Listeners {
	r := &ssrReachability{}
	listeners := r.listeners()
	listeners["MemberExpression"] = func(n ast.Node) {
		if r.unreachable(ctx, n) {
			return
		}
		node := n.(*ast.MemberExpression)
		if name, ok := identifierName(node.Property); !ok || name != "NODE_ENV" {
			return
		}
		object, ok := node.Object.(*ast.MemberExpression)
		if !ok {
			return
		}
		process, isID := identifierName(object.Object)
		env, isEnvID := identifierName(object.Property)
		if isID && process == "process" && isEnvID && env == "env" {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "nodeEnvFound", Data: map[string]any{"identifier": "NODE_ENV"}})
		}
	}
	return listeners
}

var unsupportedNodeAPIs = map[string]bool{
	"require":             true,
	"fs":                  true,
	"node:fs":             true,
	"child_process":       true,
	"node:child_process":  true,
	"worker_threads":      true,
	"node:worker_threads": true,
	"perf_hooks":          true,
	"node:perf_hooks":     true,
}

// ssrNoUnsupportedNodeAPI ports ssr-no-unsupported-node-api.
func ssrNoUnsupportedNodeAPI(ctx *linter.RuleContext) linter.Listeners {
	r := &ssrReachability{}
	listeners := r.listeners()
	listeners["CallExpression"] = func(n ast.Node) {
		if r.unreachable(ctx, n) {
			return
		}
		node := n.(*ast.CallExpression)
		switch callee := node.Callee.(type) {
		case *ast.Identifier:
			if unsupportedNodeAPIs[callee.Name] {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unsupportedNodeApi"})
			}
		case *ast.MemberExpression:
			if name, ok := nameProp(callee.Object); ok && unsupportedNodeAPIs[name] {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unsupportedNodeApi"})
			}
		}
	}
	return listeners
}

// ssrNoHostMutationInConnectedCallback ports
// ssr-no-host-mutation-in-connected-callback. Its MethodDefinition listener
// replaces the one of reachableDuringSSRPartial, as upstream's object
// spread does, so the traversal is never inside a reachable method and
// the rule checks connectedCallback methods of classes in module scope or
// in reachable functions.
func ssrNoHostMutationInConnectedCallback(ctx *linter.RuleContext) linter.Listeners {
	r := &ssrReachability{}
	listeners := r.listeners()
	listeners["MethodDefinition"] = func(n ast.Node) {
		if r.unreachable(ctx, n) {
			return
		}
		node := n.(*ast.MethodDefinition)
		if name, ok := nameProp(node.Key); !ok || name != "connectedCallback" {
			return
		}
		body, ok := nodeProp(node.Value, "body").(*ast.BlockStatement)
		if !ok {
			return
		}
		for _, statement := range body.Body {
			if isHostMutationStatement(statement) {
				ctx.Report(linter.ReportDescriptor{Node: statement, MessageID: "noHostMutation"})
			}
		}
	}
	return listeners
}

// isHostMutationStatement reports whether the statement is a call of
// x.setAttribute(...) or x.classList.add(...).
func isHostMutationStatement(statement ast.Node) bool {
	expression, ok := statement.(*ast.ExpressionStatement)
	if !ok {
		return false
	}
	call, ok := expression.Expression.(*ast.CallExpression)
	if !ok {
		return false
	}
	callee, ok := call.Callee.(*ast.MemberExpression)
	if !ok {
		return false
	}
	method, _ := nameProp(callee.Property)
	if method == "setAttribute" {
		return true
	}
	object, _ := nameProp(nodeProp(callee.Object, "property"))
	return object == "classList" && method == "add"
}

var ssrDisallowedLWCAPIs = []string{"readonly"}

// ssrNoDisallowedLWCImports ports ssr-no-disallowed-lwc-imports.
func ssrNoDisallowedLWCImports(ctx *linter.RuleContext) linter.Listeners {
	disallowed := map[string]bool{}
	for _, name := range ssrDisallowedLWCAPIs {
		disallowed[name] = true
	}
	if list, ok := ctx.ObjectOption(0)["disallowlist"].([]any); ok {
		disallowed = map[string]bool{}
		for _, name := range list {
			if s, ok := name.(string); ok {
				disallowed[s] = true
			}
		}
	}
	return linter.Listeners{
		"ImportDeclaration": func(n ast.Node) {
			node := n.(*ast.ImportDeclaration)
			if !isStringLiteral(node.Source, "lwc") {
				return
			}
			for _, s := range node.Specifiers {
				specifier, ok := s.(*ast.ImportSpecifier)
				if !ok {
					continue
				}
				if name, ok := identifierName(specifier.Imported); ok && disallowed[name] {
					ctx.Report(linter.ReportDescriptor{Node: specifier, MessageID: "invalidImport", Data: map[string]any{"importName": name}})
				}
			}
		},
	}
}

// ssrNoFormFactor ports ssr-no-form-factor.
func ssrNoFormFactor(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"ImportDeclaration": func(n ast.Node) {
			if isStringLiteral(n.(*ast.ImportDeclaration).Source, "@salesforce/client/formFactor") {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "noFormFactorScopedImport"})
			}
		},
	}
}

var userScopedModulePrefixes = []string{"@salesforce/user/", "@salesforce/userPermission/", "@salesforce/customPermission/"}

// ssrNoStaticImportsOfUserSpecificScopedModules ports
// ssr-no-static-imports-of-user-specific-scoped-modules.
func ssrNoStaticImportsOfUserSpecificScopedModules(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"ImportDeclaration": func(n ast.Node) {
			source, _ := literalString(n.(*ast.ImportDeclaration).Source)
			for _, prefix := range userScopedModulePrefixes {
				if strings.HasPrefix(source, prefix) {
					ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "noStaticUserScopedImports"})
					return
				}
			}
		},
	}
}
