package js

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// The rules of this file are the Node.js rules that ESLint 7.0.0
// deprecated in favor of eslint-plugin-n.

// noNewRequire ports no-new-require.
func noNewRequire(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"NewExpression": func(n ast.Node) {
			node := n.(*ast.NewExpression)
			if id, ok := node.Callee.(*ast.Identifier); ok && id.Name == "require" {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "noNewRequire"})
			}
		},
	}
}

// noProcessExit ports no-process-exit.
func noProcessExit(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"CallExpression > MemberExpression.callee[object.name = 'process'][property.name = 'exit']": func(n ast.Node) {
			ctx.Report(linter.ReportDescriptor{Node: n.GetParent(), MessageID: "noProcessExit"})
		},
	}
}

// noProcessEnv ports no-process-env.
func noProcessEnv(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"MemberExpression": func(n ast.Node) {
			node := n.(*ast.MemberExpression)
			object, ok := node.Object.(*ast.Identifier)
			if !ok || object.Name != "process" || node.Computed {
				return
			}
			if property, ok := node.Property.(*ast.Identifier); ok && property.Name == "env" {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unexpectedProcessEnv"})
			}
		},
	}
}

// noBufferConstructor ports no-buffer-constructor.
func noBufferConstructor(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"CallExpression[callee.name='Buffer'], NewExpression[callee.name='Buffer']": func(n ast.Node) {
			expr := "new Buffer()"
			if _, ok := n.(*ast.CallExpression); ok {
				expr = "Buffer()"
			}
			ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "deprecated", Data: map[string]any{"expr": expr}})
		},
	}
}

var noPathConcatMatcher = regexp.MustCompile(`^__(?:dir|file)name$`)

// noPathConcat ports no-path-concat.
func noPathConcat(ctx *linter.RuleContext) linter.Listeners {
	matches := func(n ast.Node) bool {
		id, ok := n.(*ast.Identifier)
		return ok && noPathConcatMatcher.MatchString(id.Name)
	}
	return linter.Listeners{
		"BinaryExpression": func(n ast.Node) {
			node := n.(*ast.BinaryExpression)
			if node.Operator == "+" && (matches(node.Left) || matches(node.Right)) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "usePathFunctions"})
			}
		},
	}
}

// noSync ports no-sync.
func noSync(ctx *linter.RuleContext) linter.Listeners {
	selector := "MemberExpression[property.name=/.*Sync$/]"
	if optionBool(ctx.ObjectOption(0), "allowAtRootLevel", false) {
		selector = ":function MemberExpression[property.name=/.*Sync$/]"
	}
	return linter.Listeners{
		selector: func(n ast.Node) {
			node := n.(*ast.MemberExpression)
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "noSync", Data: map[string]any{"propertyName": node.Property.(*ast.Identifier).Name}})
		},
	}
}

// globalRequireAcceptableParents are the types of the ancestors a call of
// require may have.
var globalRequireAcceptableParents = map[string]bool{
	"AssignmentExpression":  true,
	"VariableDeclarator":    true,
	"MemberExpression":      true,
	"ExpressionStatement":   true,
	"CallExpression":        true,
	"ConditionalExpression": true,
	"Program":               true,
	"VariableDeclaration":   true,
	"ChainExpression":       true,
}

// globalRequire ports global-require.
func globalRequire(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	// isShadowed reports whether the reference of the identifier in the
	// scope resolves to a declared variable.
	isShadowed := func(s *scope.Scope, node ast.Node) bool {
		var found *scope.Reference
		count := 0
		for _, ref := range s.References {
			if ref.Identifier.GetRange() == node.GetRange() {
				found = ref
				count++
			}
		}
		return count == 1 && found.Resolved != nil && len(found.Resolved.Defs) > 0
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			callee, ok := node.Callee.(*ast.Identifier)
			if !ok || callee.Name != "require" || isShadowed(sc.GetScope(node), callee) {
				return
			}
			for _, parent := range sc.GetAncestors(node) {
				if !globalRequireAcceptableParents[parent.Type()] {
					ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unexpected"})
					return
				}
			}
		},
	}
}

// callbackReturn ports callback-return.
func callbackReturn(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	callbacks := []string{"callback", "cb", "next"}
	if list, ok := ctx.Option(0).([]any); ok {
		callbacks = nil
		for _, c := range list {
			if s, ok := c.(string); ok {
				callbacks = append(callbacks, s)
			}
		}
	}
	findClosestParentOfType := func(node ast.Node, types ...string) ast.Node {
		for parent := node.GetParent(); parent != nil; parent = parent.GetParent() {
			for _, t := range types {
				if parent.Type() == t {
					return parent
				}
			}
		}
		return nil
	}
	var containsOnlyIdentifiers func(node ast.Node) bool
	containsOnlyIdentifiers = func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.Identifier:
			return true
		case *ast.MemberExpression:
			switch n.Object.(type) {
			case *ast.Identifier:
				return true
			case *ast.MemberExpression:
				return containsOnlyIdentifiers(n.Object)
			}
		}
		return false
	}
	isCallback := func(node *ast.CallExpression) bool {
		if !containsOnlyIdentifiers(node.Callee) {
			return false
		}
		text := sc.GetText(node.Callee)
		for _, c := range callbacks {
			if c == text {
				return true
			}
		}
		return false
	}
	// isCallbackExpression reports whether the statement is the call, or
	// ends in the call as the right operand of a binary or logical
	// expression (cb && cb()).
	isCallbackExpression := func(node ast.Node, statement ast.Node) bool {
		parent, ok := statement.(*ast.ExpressionStatement)
		if !ok {
			return false
		}
		if parent.Expression == node {
			return true
		}
		switch e := parent.Expression.(type) {
		case *ast.BinaryExpression:
			return e.Right == node
		case *ast.LogicalExpression:
			return e.Right == node
		}
		return false
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			if !isCallback(node) {
				return
			}
			closestBlock := findClosestParentOfType(node, "BlockStatement", "ReturnStatement", "ArrowFunctionExpression")
			switch block := closestBlock.(type) {
			case *ast.ReturnStatement, *ast.ArrowFunctionExpression:
				return
			case *ast.BlockStatement:
				lastItem := block.Body[len(block.Body)-1]
				if isCallbackExpression(node, lastItem) {
					switch block.GetParent().(type) {
					case *ast.FunctionExpression, *ast.FunctionDeclaration, *ast.ArrowFunctionExpression:
						return
					}
				}
				if _, ok := lastItem.(*ast.ReturnStatement); ok && len(block.Body) >= 2 && isCallbackExpression(node, block.Body[len(block.Body)-2]) {
					return
				}
			}
			if findClosestParentOfType(node, "FunctionDeclaration", "FunctionExpression", "ArrowFunctionExpression") != nil {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "missingReturn"})
			}
		},
	}
}

// noMixedRequiresBuiltinModules are the core modules of Node.js 0.12
// that no-mixed-requires knows.
var noMixedRequiresBuiltinModules = map[string]bool{
	"assert": true, "buffer": true, "child_process": true, "cluster": true, "crypto": true,
	"dgram": true, "dns": true, "domain": true, "events": true, "fs": true, "http": true,
	"https": true, "net": true, "os": true, "path": true, "punycode": true, "querystring": true,
	"readline": true, "repl": true, "smalloc": true, "stream": true, "string_decoder": true,
	"tls": true, "tty": true, "url": true, "util": true, "v8": true, "vm": true, "zlib": true,
}

var noMixedRequiresFilePattern = regexp.MustCompile(`^\.{0,2}/`)

// noMixedRequires ports no-mixed-requires.
func noMixedRequires(ctx *linter.RuleContext) linter.Listeners {
	var grouping, allowCall bool
	switch o := ctx.Option(0).(type) {
	case map[string]any:
		grouping, _ = o["grouping"].(bool)
		allowCall, _ = o["allowCall"].(bool)
	case bool:
		grouping = o
	}
	var getDeclarationType func(init ast.Node) string
	getDeclarationType = func(init ast.Node) string {
		switch e := init.(type) {
		case nil:
			return "uninitialized"
		case *ast.CallExpression:
			if id, ok := e.Callee.(*ast.Identifier); ok && id.Name == "require" {
				return "require"
			}
			if _, ok := e.Callee.(*ast.CallExpression); ok && allowCall {
				return getDeclarationType(e.Callee)
			}
		case *ast.MemberExpression:
			return getDeclarationType(e.Object)
		}
		return "other"
	}
	var inferModuleType func(init ast.Node) string
	inferModuleType = func(init ast.Node) string {
		if m, ok := init.(*ast.MemberExpression); ok {
			return inferModuleType(m.Object)
		}
		call := init.(*ast.CallExpression)
		if len(call.Arguments) == 0 {
			return "computed"
		}
		arg, ok := call.Arguments[0].(*ast.Literal)
		if !ok {
			return "computed"
		}
		value, ok := arg.Value.(string)
		switch {
		case !ok:
			return "computed"
		case noMixedRequiresBuiltinModules[value]:
			return "core"
		case noMixedRequiresFilePattern.MatchString(value):
			return "file"
		}
		return "module"
	}
	return linter.Listeners{
		"VariableDeclaration": func(n ast.Node) {
			node := n.(*ast.VariableDeclaration)
			contains := map[string]bool{}
			found := map[string]bool{}
			for _, d := range node.Declarations {
				init := d.(*ast.VariableDeclarator).Init
				t := getDeclarationType(init)
				contains[t] = true
				if t == "require" {
					found[inferModuleType(init)] = true
				}
			}
			if contains["require"] && (contains["uninitialized"] || contains["other"]) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "noMixRequire"})
			} else if grouping && len(found) > 1 {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "noMixCoreModuleFileComputed"})
			}
		},
	}
}

// noRestrictedModulesTrim is String.prototype.trim: it removes
// ECMAScript white space and line terminators from both ends.
func noRestrictedModulesTrim(s string) string {
	return strings.TrimFunc(s, func(r rune) bool {
		switch r {
		case '\t', '\v', '\f', ' ', '\u00a0', '\ufeff', '\n', '\r', '\u2028', '\u2029':
			return true
		}
		return unicode.Is(unicode.Zs, r)
	})
}

// noRestrictedModules ports no-restricted-modules.
func noRestrictedModules(ctx *linter.RuleContext) linter.Listeners {
	var restrictedPaths []any
	var restrictedPatterns []string
	first, isObject := ctx.Option(0).(map[string]any)
	_, hasPaths := first["paths"]
	_, hasPatterns := first["patterns"]
	if isObject && (hasPaths || hasPatterns) {
		restrictedPaths, _ = first["paths"].([]any)
		patterns, _ := first["patterns"].([]any)
		for _, p := range patterns {
			if s, ok := p.(string); ok {
				restrictedPatterns = append(restrictedPatterns, s)
			}
		}
	} else {
		restrictedPaths = ctx.Options
	}
	// restrictedPathMessages maps each restricted name to its custom
	// message, which is empty when there is none. Upstream collects the
	// names as the keys of a plain object, on which the key __proto__
	// sets the prototype instead of adding a key.
	restrictedPathMessages := map[string]string{}
	for _, p := range restrictedPaths {
		var name, message string
		switch v := p.(type) {
		case string:
			name = v
		case map[string]any:
			name, _ = v["name"].(string)
			message, _ = v["message"].(string)
		}
		if name == "__proto__" {
			continue
		}
		restrictedPathMessages[name] = message
	}
	if len(restrictedPaths) == 0 && len(restrictedPatterns) == 0 {
		return linter.Listeners{}
	}
	matcher := newIgnoreMatcher(true)
	matcher.add(restrictedPatterns)
	getFirstArgumentString := func(node ast.Node) string {
		if lit, ok := node.(*ast.Literal); ok {
			if s, ok := lit.Value.(string); ok {
				return noRestrictedModulesTrim(s)
			}
		}
		if astutils.IsStaticTemplateLiteral(node) {
			if cooked := node.(*ast.TemplateLiteral).Quasis[0].(*ast.TemplateElement).Value.Cooked; cooked != nil {
				return noRestrictedModulesTrim(*cooked)
			}
		}
		return ""
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			callee, ok := node.Callee.(*ast.Identifier)
			if !ok || callee.Name != "require" || len(node.Arguments) == 0 {
				return
			}
			name := getFirstArgumentString(node.Arguments[0])
			if name == "" {
				return
			}
			if message, ok := restrictedPathMessages[name]; ok {
				if message != "" {
					ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "customMessage", Data: map[string]any{"name": name, "customMessage": message}})
				} else {
					ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "defaultMessage", Data: map[string]any{"name": name}})
				}
			}
			if len(restrictedPatterns) > 0 && matcher.ignores(name) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "patternMessage", Data: map[string]any{"name": name}})
			}
		},
	}
}

// noCatchShadow ports no-catch-shadow.
func noCatchShadow(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	return linter.Listeners{
		"CatchClause[param!=null]": func(n ast.Node) {
			node := n.(*ast.CatchClause)
			s := sc.GetScope(node)
			// From ES2015 on, a catch clause has its own scope; the search
			// starts at the scope around it.
			if s.Block == node {
				s = s.Upper
			}
			// A destructuring parameter has no name, and upstream finds
			// no variable for it.
			id, ok := node.Param.(*ast.Identifier)
			if ok && astutils.GetVariableByName(s, id.Name) != nil {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "mutable", Data: map[string]any{"name": id.Name}})
			}
		},
	}
}

// noNativeReassign ports no-native-reassign.
func noNativeReassign(ctx *linter.RuleContext) linter.Listeners {
	exceptions := map[string]bool{}
	if list, ok := ctx.ObjectOption(0)["exceptions"].([]any); ok {
		for _, e := range list {
			if s, ok := e.(string); ok {
				exceptions[s] = true
			}
		}
	}
	return linter.Listeners{
		"Program": func(node ast.Node) {
			for _, v := range ctx.SourceCode.GetScope(node).Variables {
				if v.Writeable == nil || *v.Writeable || exceptions[v.Name] {
					continue
				}
				for i, ref := range v.References {
					if !ref.Init && ref.IsWrite() && (i == 0 || v.References[i-1].Identifier != ref.Identifier) {
						ctx.Report(linter.ReportDescriptor{Node: ref.Identifier, MessageID: "nativeReassign", Data: map[string]any{"name": ref.Name()}})
					}
				}
			}
		},
	}
}

// preferReflectExistingNames are the names of the methods that
// prefer-reflect reports, by property name.
var preferReflectExistingNames = map[string]string{
	"apply":                    "Function.prototype.apply",
	"call":                     "Function.prototype.call",
	"defineProperty":           "Object.defineProperty",
	"getOwnPropertyDescriptor": "Object.getOwnPropertyDescriptor",
	"getPrototypeOf":           "Object.getPrototypeOf",
	"setPrototypeOf":           "Object.setPrototypeOf",
	"isExtensible":             "Object.isExtensible",
	"getOwnPropertyNames":      "Object.getOwnPropertyNames",
	"preventExtensions":        "Object.preventExtensions",
}

// preferReflectSubstitutes are the Reflect methods that replace them.
var preferReflectSubstitutes = map[string]string{
	"apply":                    "Reflect.apply",
	"call":                     "Reflect.apply",
	"defineProperty":           "Reflect.defineProperty",
	"getOwnPropertyDescriptor": "Reflect.getOwnPropertyDescriptor",
	"getPrototypeOf":           "Reflect.getPrototypeOf",
	"setPrototypeOf":           "Reflect.setPrototypeOf",
	"isExtensible":             "Reflect.isExtensible",
	"getOwnPropertyNames":      "Reflect.getOwnPropertyNames",
	"preventExtensions":        "Reflect.preventExtensions",
}

// preferReflect ports prefer-reflect.
func preferReflect(ctx *linter.RuleContext) linter.Listeners {
	exceptions := map[string]bool{}
	if list, ok := ctx.ObjectOption(0)["exceptions"].([]any); ok {
		for _, e := range list {
			if s, ok := e.(string); ok {
				exceptions[s] = true
			}
		}
	}
	report := func(node ast.Node, existing, substitute string) {
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "preferReflect", Data: map[string]any{"existing": existing, "substitute": substitute}})
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			member, ok := node.Callee.(*ast.MemberExpression)
			if !ok {
				return
			}
			// Upstream reads the name of the property and of the object,
			// which only identifiers have; a private name has its name
			// without the #.
			var methodName string
			switch p := member.Property.(type) {
			case *ast.Identifier:
				methodName = p.Name
			case *ast.PrivateIdentifier:
				methodName = p.Name
			default:
				return
			}
			substitute, ok := preferReflectSubstitutes[methodName]
			if !ok || exceptions[methodName] {
				return
			}
			if object, ok := member.Object.(*ast.Identifier); ok && object.Name == "Reflect" {
				return
			}
			report(node, preferReflectExistingNames[methodName], substitute)
		},
		"UnaryExpression": func(n ast.Node) {
			node := n.(*ast.UnaryExpression)
			if _, ok := node.Argument.(*ast.Identifier); node.Operator == "delete" && !ok && !exceptions["delete"] {
				report(node, "the delete keyword", "Reflect.deleteProperty")
			}
		},
	}
}

// idBlacklist ports id-blacklist, the former name of id-denylist, as
// ESLint 7.5.0 left it.
func idBlacklist(ctx *linter.RuleContext) linter.Listeners {
	denyList := map[string]bool{}
	for _, o := range ctx.Options {
		if s, ok := o.(string); ok {
			denyList[s] = true
		}
	}
	reported := map[ast.Range]bool{}
	sc := ctx.SourceCode
	var globalScope *scope.Scope
	isRenamedInDestructuring := func(node ast.Node) bool {
		parent, ok := node.GetParent().(*ast.Property)
		return ok && !parent.Computed && parent.GetParent().Type() == "ObjectPattern" && parent.Value != node && parent.Key == node
	}
	isShorthandPropertyDefinition := func(node ast.Node) bool {
		parent, ok := node.GetParent().(*ast.Property)
		return ok && parent.GetParent().Type() == "ObjectExpression" && parent.Shorthand
	}
	shouldCheck := func(node ast.Node) bool {
		parent := node.GetParent()
		if m, ok := parent.(*ast.MemberExpression); ok && m.Property == node && !m.Computed {
			return isAssignmentTarget(parent)
		}
		return parent.Type() != "CallExpression" && parent.Type() != "NewExpression" &&
			!isRenamedImport(node) && !isRenamedInDestructuring(node) &&
			!(isReferenceToUndeclaredGlobal(globalScope, node) && !isShorthandPropertyDefinition(node))
	}
	return linter.Listeners{
		"Program": func(node ast.Node) { globalScope = sc.GetScope(node) },
		"Identifier": func(n ast.Node) {
			node := n.(*ast.Identifier)
			if !denyList[node.Name] || !shouldCheck(node) || reported[node.Range] {
				return
			}
			reported[node.Range] = true
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "restricted", Data: map[string]any{"name": node.Name}})
		},
	}
}
