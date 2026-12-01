package jest

import (
	"sort"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// isStringLiteral ports isStringLiteral of utils/accessors.js.
func isStringLiteral(n ast.Node, value *string) bool {
	lit, ok := n.(*ast.Literal)
	if !ok {
		return false
	}
	s, ok := lit.Value.(string)
	return ok && (value == nil || s == *value)
}

// isTemplateLiteral ports isTemplateLiteral: a template with one quasi,
// compared by its raw text.
func isTemplateLiteral(n ast.Node, value *string) bool {
	t, ok := n.(*ast.TemplateLiteral)
	if !ok || len(t.Quasis) != 1 {
		return false
	}
	return value == nil || t.Quasis[0].(*ast.TemplateElement).Value.Raw == *value
}

func isStringNode(n ast.Node, value *string) bool {
	return n != nil && (isStringLiteral(n, value) || isTemplateLiteral(n, value))
}

// getStringValue returns the raw text of a template with one quasi and
// the value of a string literal.
func getStringValue(n ast.Node) string {
	if isTemplateLiteral(n, nil) {
		return n.(*ast.TemplateLiteral).Quasis[0].(*ast.TemplateElement).Value.Raw
	}
	s, _ := n.(*ast.Literal).Value.(string)
	return s
}

func isIdentifier(n ast.Node, name *string) bool {
	id, ok := n.(*ast.Identifier)
	return ok && (name == nil || id.Name == *name)
}

func isSupportedAccessor(n ast.Node, value *string) bool {
	return n != nil && (isIdentifier(n, value) || isStringNode(n, value))
}

func is(n ast.Node, value string) bool { return isSupportedAccessor(n, &value) }

// getAccessorValue returns the name of an identifier or the value of a
// string node.
func getAccessorValue(n ast.Node) string {
	if id, ok := n.(*ast.Identifier); ok {
		return id.Name
	}
	return getStringValue(n)
}

// getNodeName ports getNodeName of utils/misc.js.
func getNodeName(n ast.Node) (string, bool) {
	if isSupportedAccessor(n, nil) {
		return getAccessorValue(n), true
	}
	switch node := n.(type) {
	case *ast.TaggedTemplateExpression:
		return getNodeName(node.Tag)
	case *ast.MemberExpression:
		a, ok1 := getNodeName(node.Object)
		b, ok2 := getNodeName(node.Property)
		if ok1 && ok2 && a != "" && b != "" {
			return a + "." + b, true
		}
	case *ast.NewExpression:
		return getNodeName(node.Callee)
	case *ast.CallExpression:
		return getNodeName(node.Callee)
	}
	return "", false
}

func isFunction(n ast.Node) bool {
	if n == nil {
		return false
	}
	t := n.Type()
	return t == "FunctionExpression" || t == "ArrowFunctionExpression"
}

func functionParams(n ast.Node) []ast.Node {
	switch f := n.(type) {
	case *ast.FunctionExpression:
		return f.Params
	case *ast.ArrowFunctionExpression:
		return f.Params
	}
	return nil
}

func functionAsync(n ast.Node) bool {
	switch f := n.(type) {
	case *ast.FunctionExpression:
		return f.Async
	case *ast.ArrowFunctionExpression:
		return f.Async
	}
	return false
}

func functionBody(n ast.Node) ast.Node {
	switch f := n.(type) {
	case *ast.FunctionExpression:
		return f.Body
	case *ast.ArrowFunctionExpression:
		return f.Body
	}
	return nil
}

func typeOf(n ast.Node) string {
	if n == nil {
		return ""
	}
	return n.Type()
}

// findTopMostCallExpression ports findTopMostCallExpression.
func findTopMostCallExpression(n ast.Node) ast.Node {
	top := n
	parent := n.GetParent()
	for parent != nil {
		if parent.Type() == "CallExpression" {
			top = parent
			parent = parent.GetParent()
			continue
		}
		if parent.Type() != "MemberExpression" {
			break
		}
		parent = parent.GetParent()
	}
	return top
}

var describeAliases = map[string]bool{"describe": true, "fdescribe": true, "xdescribe": true}
var testCaseNames = map[string]bool{"fit": true, "it": true, "test": true, "xit": true, "xtest": true}
var hookNames = map[string]bool{"beforeAll": true, "beforeEach": true, "afterAll": true, "afterEach": true}
var modifierNames = map[string]bool{"not": true, "rejects": true, "resolves": true}

var validJestFnCallChains = func() map[string]bool {
	m := map[string]bool{}
	for _, c := range []string{"afterAll", "afterEach", "beforeAll", "beforeEach", "describe", "describe.each", "describe.only", "describe.only.each", "describe.skip", "describe.skip.each", "fdescribe", "fdescribe.each", "xdescribe", "xdescribe.each", "it", "it.concurrent", "it.concurrent.failing", "it.concurrent.each", "it.concurrent.failing.each", "it.concurrent.failing.only.each", "it.concurrent.failing.skip.each", "it.concurrent.only.each", "it.concurrent.skip.each", "it.each", "it.failing", "it.failing.each", "it.only", "it.only.each", "it.only.failing", "it.only.failing.each", "it.skip", "it.skip.each", "it.skip.failing", "it.skip.failing.each", "it.todo", "fit", "fit.each", "fit.failing", "fit.failing.each", "xit", "xit.each", "xit.failing", "xit.failing.each", "test", "test.concurrent", "test.concurrent.failing", "test.concurrent.each", "test.concurrent.failing.each", "test.concurrent.failing.only.each", "test.concurrent.failing.skip.each", "test.concurrent.only.each", "test.concurrent.skip.each", "test.each", "test.failing", "test.failing.each", "test.only", "test.only.each", "test.only.failing", "test.only.failing.each", "test.skip", "test.skip.each", "test.skip.failing", "test.skip.failing.each", "test.todo", "xtest", "xtest.each", "xtest.failing", "xtest.failing.each"} {
		m[c] = true
	}
	return m
}()

// jestFnCall is the result of parseJestFnCall.
type jestFnCall struct {
	name string
	head struct {
		original *string
		local    string
		// kind is "import" or "global".
		kind string
		node ast.Node
	}
	members []ast.Node
	// kind is "expect", "jest", "describe", "test", "hook" or "unknown".
	kind string
	// matcher, args and modifiers are set for expect calls.
	matcher   ast.Node
	args      []ast.Node
	modifiers []ast.Node
}

// parseResult is a parsed call or the reason an expect call is invalid
// ("matcher-not-found", "matcher-not-called", "modifier-unknown").
type parseResult struct {
	call   *jestFnCall
	reason string
}

// parser parses the jest function calls of a file for a rule, caching the
// result of each node as upstream does.
type parser struct {
	ctx   *linter.RuleContext
	cache map[ast.Node]parseResult
}

func newParser(ctx *linter.RuleContext) *parser {
	return &parser{ctx: ctx, cache: map[ast.Node]parseResult{}}
}

// getNodeChain ports getNodeChain of utils/parseJestFnCall.js.
func getNodeChain(n ast.Node) ([]ast.Node, bool) {
	if isSupportedAccessor(n, nil) {
		return []ast.Node{n}, true
	}
	switch node := n.(type) {
	case *ast.TaggedTemplateExpression:
		return getNodeChain(node.Tag)
	case *ast.MemberExpression:
		a, ok1 := getNodeChain(node.Object)
		b, ok2 := getNodeChain(node.Property)
		if ok1 && ok2 {
			return append(append([]ast.Node{}, a...), b...), true
		}
	case *ast.CallExpression:
		return getNodeChain(node.Callee)
	}
	return nil, false
}

func determineJestFnType(name string) string {
	switch {
	case name == "expect":
		return "expect"
	case name == "jest":
		return "jest"
	case describeAliases[name]:
		return "describe"
	case testCaseNames[name]:
		return "test"
	case hookNames[name]:
		return "hook"
	}
	return "unknown"
}

// parse ports parseJestFnCall: the call, or nil.
func (p *parser) parse(n ast.Node) *jestFnCall {
	return p.parseWithReason(n).call
}

func (p *parser) isType(n ast.Node, kinds ...string) bool {
	call := p.parse(n)
	if call == nil {
		return false
	}
	for _, k := range kinds {
		if call.kind == k {
			return true
		}
	}
	return false
}

// parseWithReason ports parseJestFnCallWithReason.
func (p *parser) parseWithReason(n ast.Node) parseResult {
	if r, ok := p.cache[n]; ok {
		return r
	}
	r := p.parseInner(n.(*ast.CallExpression))
	p.cache[n] = r
	return r
}

func (p *parser) parseInner(node *ast.CallExpression) parseResult {
	chain, ok := getNodeChain(node)
	if !ok || len(chain) == 0 {
		return parseResult{}
	}
	first, rest := chain[0], chain[1:]
	lastLink := getAccessorValue(chain[len(chain)-1])
	calleeType := typeOf(node.Callee)
	if lastLink == "each" && calleeType != "CallExpression" && calleeType != "TaggedTemplateExpression" {
		return parseResult{}
	}
	if calleeType == "TaggedTemplateExpression" && lastLink != "each" {
		return parseResult{}
	}
	resolved := p.resolveToJestFn(first)
	if resolved == nil {
		return parseResult{}
	}
	name := resolved.local
	if resolved.original != nil {
		name = *resolved.original
	}
	links := []string{name}
	for _, link := range rest {
		links = append(links, getAccessorValue(link))
	}
	if name != "jest" && name != "expect" && !validJestFnCallChains[strings.Join(links, ".")] {
		return parseResult{}
	}
	call := &jestFnCall{name: name, members: rest}
	call.head.original = resolved.original
	call.head.local = resolved.local
	call.head.kind = resolved.kind
	call.head.node = first
	call.kind = determineJestFnType(name)
	if call.kind == "expect" {
		reason := findModifiersAndMatcher(call)
		if reason != "" && findTopMostCallExpression(node) != ast.Node(node) {
			return parseResult{}
		}
		if reason == "matcher-not-found" && typeOf(node.GetParent()) == "MemberExpression" {
			return parseResult{reason: "matcher-not-called"}
		}
		if reason != "" {
			return parseResult{reason: reason}
		}
		return parseResult{call: call}
	}
	for _, link := range chain[:len(chain)-1] {
		if typeOf(link.GetParent()) != "MemberExpression" {
			return parseResult{}
		}
	}
	if pt := typeOf(node.GetParent()); pt == "CallExpression" || pt == "MemberExpression" {
		return parseResult{}
	}
	return parseResult{call: call}
}

// findModifiersAndMatcher ports findModifiersAndMatcher: it sets the
// matcher, arguments and modifiers of an expect call, or returns the
// reason the chain is invalid.
func findModifiersAndMatcher(call *jestFnCall) string {
	var modifiers []ast.Node
	for _, member := range call.members {
		if typeOf(member.GetParent().GetParent()) == "CallExpression" {
			call.matcher = member
			call.args = member.GetParent().GetParent().(*ast.CallExpression).Arguments
			call.modifiers = modifiers
			return ""
		}
		name := getAccessorValue(member)
		switch len(modifiers) {
		case 0:
			if !modifierNames[name] {
				return "modifier-unknown"
			}
		case 1:
			if name != "not" {
				return "modifier-unknown"
			}
			first := getAccessorValue(modifiers[0])
			if first != "resolves" && first != "rejects" {
				return "modifier-unknown"
			}
		default:
			return "modifier-unknown"
		}
		modifiers = append(modifiers, member)
	}
	return "matcher-not-found"
}

// importDetails describes a definition that imports a name.
type importDetails struct {
	source, imported, local string
}

// scopeResult is the result of resolveScope: nothing (the name is a
// global or undeclared), "local", or an import.
type scopeResult struct {
	local    bool
	imported *importDetails
}

func (r scopeResult) found() bool { return r.local || r.imported != nil }

func describeImportDefAsImport(def *scope.Definition) *importDetails {
	if typeOf(def.Parent) == "TSImportEqualsDeclaration" {
		return nil
	}
	specifier, ok := def.Node.(*ast.ImportSpecifier)
	if !ok {
		return nil
	}
	decl, _ := def.Parent.(*ast.ImportDeclaration)
	if decl == nil || decl.ImportKind == "type" {
		return nil
	}
	source, _ := decl.Source.(*ast.Literal).Value.(string)
	imported := ""
	switch im := specifier.Imported.(type) {
	case *ast.Identifier:
		imported = im.Name
	case *ast.Literal:
		imported, _ = im.Value.(string)
	}
	local := ""
	if id, ok := specifier.Local.(*ast.Identifier); ok {
		local = id.Name
	}
	return &importDetails{source: source, imported: imported, local: local}
}

func findImportSourceNode(n ast.Node) ast.Node {
	switch node := n.(type) {
	case *ast.AwaitExpression:
		if ie, ok := node.Argument.(*ast.ImportExpression); ok {
			return ie.Source
		}
	case *ast.CallExpression:
		if is(node.Callee, "require") && node.Callee.Type() == "Identifier" {
			if len(node.Arguments) > 0 {
				return node.Arguments[0]
			}
		}
	}
	return nil
}

func describeVariableDefAsImport(def *scope.Definition) *importDetails {
	declarator, ok := def.Node.(*ast.VariableDeclarator)
	if !ok || declarator.Init == nil {
		return nil
	}
	source := findImportSourceNode(declarator.Init)
	if source == nil || !isStringNode(source, nil) {
		return nil
	}
	property, ok := def.Name.GetParent().(*ast.Property)
	if !ok || !isSupportedAccessor(property.Key, nil) {
		return nil
	}
	local := ""
	if id, ok := def.Name.(*ast.Identifier); ok {
		local = id.Name
	}
	return &importDetails{source: getStringValue(source), imported: getAccessorValue(property.Key), local: local}
}

// resolveScope ports resolveScope of utils/parseJestFnCall.js.
func resolveScope(s *scope.Scope, identifier string) scopeResult {
	for current := s; current != nil; current = current.Upper {
		v, ok := current.Set[identifier]
		if !ok || len(v.Defs) == 0 {
			continue
		}
		def := v.Defs[len(v.Defs)-1]
		var details *importDetails
		switch def.Type {
		case scope.DefVariable:
			details = describeVariableDefAsImport(def)
		case scope.DefImportBinding:
			details = describeImportDefAsImport(def)
		}
		if details != nil && details.local == identifier {
			return scopeResult{imported: details}
		}
		return scopeResult{local: true}
	}
	return scopeResult{}
}

type resolvedFn struct {
	original *string
	local    string
	kind     string
}

func (p *parser) resolveToJestFn(accessor ast.Node) *resolvedFn {
	identifier := getAccessorValue(accessor)
	result := resolveScope(p.ctx.SourceCode.GetScope(accessor), identifier)
	if result.local {
		return nil
	}
	if result.imported != nil {
		globalPackage := "@jest/globals"
		if jest, ok := p.ctx.Settings["jest"].(map[string]any); ok {
			if gp, ok := jest["globalPackage"].(string); ok {
				globalPackage = gp
			}
		}
		if result.imported.source == globalPackage {
			original := result.imported.imported
			return &resolvedFn{original: &original, local: result.imported.local, kind: "import"}
		}
		return nil
	}
	return &resolvedFn{original: p.aliasedGlobal(identifier), local: identifier, kind: "global"}
}

// aliasedGlobal ports resolvePossibleAliasedGlobal: the global that the
// "jest.globalAliases" setting makes an alias of the name.
func (p *parser) aliasedGlobal(name string) *string {
	jest, ok := p.ctx.Settings["jest"].(map[string]any)
	if !ok {
		return nil
	}
	aliases, ok := jest["globalAliases"].(map[string]any)
	if !ok {
		return nil
	}
	keys := make([]string, 0, len(aliases))
	for k := range aliases {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		list, _ := aliases[k].([]any)
		for _, a := range list {
			if a == name {
				key := k
				return &key
			}
		}
	}
	return nil
}

// testCallsOfDeclaredVariables ports
// getTestCallExpressionsFromDeclaredVariables.
func (p *parser) testCallsOfDeclaredVariables(vars []*scope.Variable) []ast.Node {
	var result []ast.Node
	for _, v := range vars {
		for _, r := range v.References {
			parent := r.Identifier.GetParent()
			if typeOf(parent) == "CallExpression" && p.isType(parent, "test") {
				result = append(result, parent)
			}
		}
	}
	return result
}

// replaceAccessorFixer ports replaceAccessorFixer.
func replaceAccessorFixer(fixer *linter.RuleFixer, n ast.Node, text string) linter.Fix {
	if n.Type() == "Identifier" {
		return fixer.ReplaceText(n, text)
	}
	return fixer.ReplaceText(n, "'"+text+"'")
}

// followTypeAssertionChain ports followTypeAssertionChain: the expression
// inside `as` expressions and `<T>` type assertions.
func followTypeAssertionChain(n ast.Node) ast.Node {
	for {
		switch e := n.(type) {
		case *ast.TSAsExpression:
			n = e.Expression
		case *ast.TSTypeAssertion:
			n = e.Expression
		default:
			return n
		}
	}
}

// getFirstMatcherArg ports getFirstMatcherArg: the first argument of an
// expect call's matcher, outside its type assertions.
func getFirstMatcherArg(call *jestFnCall) ast.Node {
	first := call.args[0]
	if first.Type() == "SpreadElement" {
		return first
	}
	return followTypeAssertionChain(first)
}

// isBooleanLiteral ports isBooleanLiteral.
func isBooleanLiteral(n ast.Node) bool {
	lit, ok := n.(*ast.Literal)
	if !ok {
		return false
	}
	_, ok = lit.Value.(bool)
	return ok
}

// removeExtraArgumentsFixer ports removeExtraArgumentsFixer: it removes
// the arguments of a call from index from, with the comma after the last.
func removeExtraArgumentsFixer(fixer *linter.RuleFixer, ctx *linter.RuleContext, call *ast.CallExpression, from int) linter.Fix {
	firstArg := call.Arguments[from]
	lastArg := call.Arguments[len(call.Arguments)-1]
	tokenAfterLastParam := ctx.SourceCode.GetTokenAfter(lastArg)
	if tokenAfterLastParam.Value == "," {
		tokenAfterLastParam = ctx.SourceCode.GetTokenAfter(tokenAfterLastParam)
	}
	return fixer.RemoveRange(ast.Range{firstArg.GetRange()[0], tokenAfterLastParam.GetRange()[0]})
}
