package js

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var (
	restPropertyType       = regexp.MustCompile(`^(?:RestElement|(?:Experimental)?RestProperty)$`)
	unusedVarStatementType = regexp.MustCompile(`(?:Statement|Declaration)$`)
)

// nodeProp returns the node in a property of node, or nil.
func nodeProp(node ast.Node, name string) ast.Node {
	if node == nil {
		return nil
	}
	v, _ := node.Prop(name)
	n, _ := v.(ast.Node)
	return n
}

// jsPattern is a JavaScript regular expression of a rule option, compiled
// with the u flag.
type jsPattern struct {
	re *jsregex.RegExp
}

func newJSPattern(source string) *jsPattern {
	re, err := jsregex.New(source, "u")
	if err != nil {
		// new RegExp() throws a SyntaxError, which stops the rule.
		panic(linter.SyntaxError("Invalid regular expression: /" + source + "/u: " + err.Error()))
	}
	return &jsPattern{re: re}
}

func (p *jsPattern) test(s string) bool {
	if p == nil {
		return false
	}
	ok, err := p.re.Test(jsregex.TextFromString(s))
	return err == nil && ok
}

func (p *jsPattern) String() string { return p.re.String() }

// identName returns the name of an Identifier or JSXIdentifier, or "".
func identName(node ast.Node) string {
	switch id := node.(type) {
	case *ast.Identifier:
		return id.Name
	case *ast.JSXIdentifier:
		return id.Name
	}
	return ""
}

// noUnusedVars ports no-unused-vars.
func noUnusedVars(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	config := struct {
		vars, args, caughtErrors                                                          string
		ignoreRestSiblings, ignoreClassWithStaticInitBlock                                bool
		ignoreUsingDeclarations, reportUsedIgnorePattern                                  bool
		varsIgnorePattern, argsIgnorePattern, caughtErrorsIgnorePattern, destructuredPatt *jsPattern
	}{vars: "all", args: "after-used", caughtErrors: "all"}
	switch first := ctx.Option(0).(type) {
	case string:
		if first != "" {
			config.vars = first
		}
	case map[string]any:
		str := func(key string) string { s, _ := first[key].(string); return s }
		flag := func(key string) bool { b, _ := first[key].(bool); return b }
		if s := str("vars"); s != "" {
			config.vars = s
		}
		if s := str("args"); s != "" {
			config.args = s
		}
		if s := str("caughtErrors"); s != "" {
			config.caughtErrors = s
		}
		config.ignoreRestSiblings = flag("ignoreRestSiblings")
		config.ignoreClassWithStaticInitBlock = flag("ignoreClassWithStaticInitBlock")
		config.ignoreUsingDeclarations = flag("ignoreUsingDeclarations")
		config.reportUsedIgnorePattern = flag("reportUsedIgnorePattern")
		if s := str("varsIgnorePattern"); s != "" {
			config.varsIgnorePattern = newJSPattern(s)
		}
		if s := str("argsIgnorePattern"); s != "" {
			config.argsIgnorePattern = newJSPattern(s)
		}
		if s := str("caughtErrorsIgnorePattern"); s != "" {
			config.caughtErrorsIgnorePattern = newJSPattern(s)
		}
		if s := str("destructuredArrayIgnorePattern"); s != "" {
			config.destructuredPatt = newJSPattern(s)
		}
	}

	defToVariableType := func(def *scope.Definition) string {
		// An array destructuring element is described with the
		// destructuredArrayIgnorePattern option when it is set.
		if config.destructuredPatt != nil && def.Name.GetParent().Type() == "ArrayPattern" {
			return "array-destructure"
		}
		switch def.Type {
		case scope.DefCatchClause:
			return "catch-clause"
		case scope.DefParameter:
			return "parameter"
		}
		return "variable"
	}
	getVariableDescription := func(variableType string) (string, *jsPattern) {
		switch variableType {
		case "array-destructure":
			return "elements of array destructuring", config.destructuredPatt
		case "catch-clause":
			return "caught errors", config.caughtErrorsIgnorePattern
		case "parameter":
			return "args", config.argsIgnorePattern
		}
		return "vars", config.varsIgnorePattern
	}
	messageData := func(unusedVar *scope.Variable, action string) map[string]any {
		additional := ""
		if len(unusedVar.Defs) > 0 {
			description, pattern := getVariableDescription(defToVariableType(unusedVar.Defs[0]))
			if pattern != nil {
				additional = ". Allowed unused " + description + " must match " + pattern.String()
			}
		}
		return map[string]any{"varName": unusedVar.Name, "action": action, "additional": additional}
	}
	usedIgnoredMessageData := func(variable *scope.Variable, variableType string) map[string]any {
		description, pattern := getVariableDescription(variableType)
		additional := ""
		if pattern != nil {
			additional = ". Used " + description + " must not match " + pattern.String()
		}
		return map[string]any{"varName": variable.Name, "additional": additional}
	}

	isExported := func(variable *scope.Variable) bool {
		if len(variable.Defs) == 0 {
			return false
		}
		definition := variable.Defs[0]
		node := definition.Node
		if node.Type() == "VariableDeclarator" {
			node = node.GetParent()
		} else if definition.Type == scope.DefParameter {
			return false
		}
		return strings.HasPrefix(node.GetParent().Type(), "Export")
	}
	usesExplicitResourceManagement := func(variable *scope.Variable) bool {
		if len(variable.Defs) == 0 || variable.Defs[0].Type != scope.DefVariable {
			return false
		}
		d, ok := variable.Defs[0].Parent.(*ast.VariableDeclaration)
		return ok && (d.Kind == "using" || d.Kind == "await using")
	}
	hasRestSibling := func(node ast.Node) bool {
		if node.Type() != "Property" {
			return false
		}
		pattern, ok := node.GetParent().(*ast.ObjectPattern)
		return ok && restPropertyType.MatchString(pattern.Properties[len(pattern.Properties)-1].Type())
	}
	hasRestSpreadSibling := func(variable *scope.Variable) bool {
		if !config.ignoreRestSiblings {
			return false
		}
		for _, def := range variable.Defs {
			if hasRestSibling(def.Name.GetParent()) {
				return true
			}
		}
		for _, ref := range variable.References {
			if hasRestSibling(ref.Identifier.GetParent()) {
				return true
			}
		}
		return false
	}
	isSelfReference := func(ref *scope.Reference, nodes []ast.Node) bool {
		for s := ref.From; s != nil; s = s.Upper {
			for _, n := range nodes {
				if s.Block == n {
					return true
				}
			}
		}
		return false
	}
	getFunctionDefinitions := func(variable *scope.Variable) []ast.Node {
		var result []ast.Node
		for _, def := range variable.Defs {
			if def.Type == scope.DefFunctionName {
				result = append(result, def.Node)
			}
			if def.Type == scope.DefVariable {
				if d, ok := def.Node.(*ast.VariableDeclarator); ok && d.Init != nil &&
					(d.Init.Type() == "FunctionExpression" || d.Init.Type() == "ArrowFunctionExpression") {
					result = append(result, d.Init)
				}
			}
		}
		return result
	}
	isInside := func(inner, outer ast.Node) bool {
		return inner.GetRange()[0] >= outer.GetRange()[0] && inner.GetRange()[1] <= outer.GetRange()[1]
	}
	var isUnusedExpression func(node ast.Node) bool
	isUnusedExpression = func(node ast.Node) bool {
		switch parent := node.GetParent().(type) {
		case *ast.ExpressionStatement:
			return true
		case *ast.SequenceExpression:
			if parent.Expressions[len(parent.Expressions)-1] != node {
				return true
			}
			return isUnusedExpression(parent)
		}
		return false
	}
	getRhsNode := func(ref *scope.Reference, prevRhsNode ast.Node) ast.Node {
		id := ref.Identifier
		refScope := ref.From.VariableScope
		varScope := ref.Resolved.Scope.VariableScope
		canBeUsedLater := refScope != varScope || astutils.IsInLoop(id)
		// Inherits the previous node when the reference is inside it, as
		// in `a = a + (a = 1)`.
		if prevRhsNode != nil && isInside(id, prevRhsNode) {
			return prevRhsNode
		}
		if parent, ok := id.GetParent().(*ast.AssignmentExpression); ok && isUnusedExpression(parent) && id == parent.Left && !canBeUsedLater {
			return parent.Right
		}
		return nil
	}
	isStorableFunction := func(funcNode, rhsNode ast.Node) bool {
		node := funcNode
		parent := funcNode.GetParent()
		for parent != nil && isInside(parent, rhsNode) {
			switch p := parent.(type) {
			case *ast.SequenceExpression:
				if p.Expressions[len(p.Expressions)-1] != node {
					return false
				}
			case *ast.CallExpression:
				return p.Callee != node
			case *ast.NewExpression:
				return p.Callee != node
			case *ast.AssignmentExpression, *ast.TaggedTemplateExpression, *ast.YieldExpression:
				return true
			default:
				// A function in a statement or declaration of the
				// right side can be stored, as in `a = class { m() { a } }`.
				if unusedVarStatementType.MatchString(parent.Type()) {
					return true
				}
			}
			node = parent
			parent = parent.GetParent()
		}
		return false
	}
	isInsideOfStorableFunction := func(id, rhsNode ast.Node) bool {
		funcNode := astutils.GetUpperFunction(id)
		return funcNode != nil && isInside(funcNode, rhsNode) && isStorableFunction(funcNode, rhsNode)
	}
	isReadForItself := func(ref *scope.Reference, rhsNode ast.Node) bool {
		id := ref.Identifier
		if !ref.IsRead() {
			return false
		}
		switch parent := id.GetParent().(type) {
		case *ast.AssignmentExpression:
			if parent.Left == id && isUnusedExpression(parent) && !astutils.IsLogicalAssignmentOperator(parent.Operator) {
				return true
			}
		case *ast.UpdateExpression:
			if isUnusedExpression(parent) {
				return true
			}
		}
		return rhsNode != nil && isInside(id, rhsNode) && !isInsideOfStorableFunction(id, rhsNode)
	}
	isForInOfRef := func(ref *scope.Reference) bool {
		target := ref.Identifier.GetParent()
		if target.Type() == "VariableDeclarator" {
			target = target.GetParent().GetParent()
		}
		if target.Type() != "ForInStatement" && target.Type() != "ForOfStatement" {
			return false
		}
		body := nodeProp(target, "body")
		if b, ok := body.(*ast.BlockStatement); ok {
			if len(b.Body) == 0 {
				return false
			}
			body = b.Body[0]
		}
		return body != nil && body.Type() == "ReturnStatement"
	}
	isUsedVariable := func(variable *scope.Variable) bool {
		if variable.EslintUsed {
			return true
		}
		functionNodes := getFunctionDefinitions(variable)
		isFunctionDefinition := len(functionNodes) > 0
		var rhsNode ast.Node
		for _, ref := range variable.References {
			if isForInOfRef(ref) {
				return true
			}
			forItself := isReadForItself(ref, rhsNode)
			rhsNode = getRhsNode(ref, rhsNode)
			if ref.IsRead() && !forItself && !(isFunctionDefinition && isSelfReference(ref, functionNodes)) {
				return true
			}
		}
		return false
	}
	isAfterLastUsedArg := func(variable *scope.Variable) bool {
		params := sc.GetDeclaredVariables(variable.Defs[0].Node)
		index := -1
		for i, v := range params {
			if v == variable {
				index = i
			}
		}
		for _, v := range params[index+1:] {
			if len(v.References) > 0 || v.EslintUsed {
				return false
			}
		}
		return true
	}

	var collectUnusedVariables func(s *scope.Scope, unusedVars []*scope.Variable) []*scope.Variable
	collectUnusedVariables = func(s *scope.Scope, unusedVars []*scope.Variable) []*scope.Variable {
		reportUsedIgnored := func(variable *scope.Variable, def *scope.Definition, variableType string) {
			if config.reportUsedIgnorePattern && isUsedVariable(variable) {
				ctx.Report(linter.ReportDescriptor{Node: def.Name, MessageID: "usedIgnoredVar", Data: usedIgnoredMessageData(variable, variableType)})
			}
		}
		if s.Type != scope.TypeGlobal || config.vars == "all" {
		variables:
			for _, variable := range s.Variables {
				// The name of a class in its own scope.
				if s.Type == scope.TypeClass && len(variable.Identifiers) > 0 && astutils.FunctionID(s.Block) == variable.Identifiers[0] {
					continue
				}
				if s.FunctionExpressionScope {
					continue
				}
				if !config.reportUsedIgnorePattern && variable.EslintUsed {
					continue
				}
				// The implicit arguments variable.
				if s.Type == scope.TypeFunction && variable.Name == "arguments" && len(variable.Identifiers) == 0 {
					continue
				}
				if len(variable.Defs) > 0 {
					def := variable.Defs[0]
					refUsedInArrayPatterns := false
					for _, ref := range variable.References {
						if ref.Identifier.GetParent().Type() == "ArrayPattern" {
							refUsedInArrayPatterns = true
						}
					}
					if (def.Name.GetParent().Type() == "ArrayPattern" || refUsedInArrayPatterns) &&
						config.destructuredPatt != nil && config.destructuredPatt.test(identName(def.Name)) {
						reportUsedIgnored(variable, def, "array-destructure")
						continue
					}
					if def.Type == scope.DefClassName && config.ignoreClassWithStaticInitBlock {
						if body, ok := nodeProp(def.Node, "body").(*ast.ClassBody); ok {
							for _, member := range body.Body {
								if member.Type() == "StaticBlock" {
									continue variables
								}
							}
						}
					}
					switch def.Type {
					case scope.DefCatchClause:
						if config.caughtErrors == "none" {
							continue
						}
						if config.caughtErrorsIgnorePattern.test(identName(def.Name)) {
							reportUsedIgnored(variable, def, "catch-clause")
							continue
						}
					case scope.DefParameter:
						// Setter parameters.
						switch p := def.Node.GetParent().(type) {
						case *ast.Property:
							if p.Kind == "set" {
								continue
							}
						case *ast.MethodDefinition:
							if p.Kind == "set" {
								continue
							}
						}
						if config.args == "none" {
							continue
						}
						if config.argsIgnorePattern.test(identName(def.Name)) {
							reportUsedIgnored(variable, def, "parameter")
							continue
						}
						if config.args == "after-used" && astutils.IsFunction(def.Name.GetParent()) && !isAfterLastUsedArg(variable) {
							continue
						}
					default:
						if config.varsIgnorePattern.test(identName(def.Name)) {
							reportUsedIgnored(variable, def, "variable")
							continue
						}
					}
				}
				if !isUsedVariable(variable) && !isExported(variable) &&
					!(config.ignoreUsingDeclarations && usesExplicitResourceManagement(variable)) &&
					!hasRestSpreadSibling(variable) {
					unusedVars = append(unusedVars, variable)
				}
			}
		}
		for _, child := range s.ChildScopes {
			unusedVars = collectUnusedVariables(child, unusedVars)
		}
		return unusedVars
	}

	return linter.Listeners{
		"Program:exit": func(programNode ast.Node) {
			for _, unusedVar := range collectUnusedVariables(sc.GetScope(programNode), nil) {
				if len(unusedVar.Defs) > 0 {
					// Reports the last write in the scope of the variable.
					var referenceToReport *scope.Reference
					hasWrite := false
					for _, ref := range unusedVar.References {
						if ref.IsWrite() {
							hasWrite = true
							if ref.From.VariableScope == unusedVar.Scope.VariableScope {
								referenceToReport = ref
							}
						}
					}
					node := unusedVar.Identifiers[0]
					if referenceToReport != nil {
						node = referenceToReport.Identifier
					}
					action := "defined"
					if hasWrite {
						action = "assigned a value"
					}
					v := unusedVar
					ctx.Report(linter.ReportDescriptor{
						Node:      node,
						MessageID: "unusedVar",
						Data:      messageData(unusedVar, action),
						Suggest: []linter.SuggestionDescriptor{{
							MessageID: "removeVar",
							Data:      map[string]any{"varName": unusedVar.Name},
							Fix: func(f *linter.RuleFixer) []linter.Fix {
								fix, ok := unusedVarFix(sc, f, v)
								if !ok {
									return nil
								}
								return linter.Fixes(fix)
							},
						}},
					})
				} else if len(unusedVar.EslintExplicitGlobalComments) > 0 {
					c := unusedVar.EslintExplicitGlobalComments[0]
					comment := &linter.Token{Type: c.Type, Value: c.Value, Range: c.Range, Loc: c.Loc}
					ctx.Report(linter.ReportDescriptor{
						Node:      programNode,
						Loc:       linter.LocOf(astutils.GetNameLocationInGlobalDirectiveComment(sc, comment, unusedVar.Name)),
						MessageID: "unusedVar",
						Data:      messageData(unusedVar, "defined"),
					})
				}
			}
		},
	}
}

// unusedVarFix returns the fix of the removeVar suggestion of
// no-unused-vars (handleFixes), or false when there is none.
func unusedVarFix(sc *linter.SourceCode, fixer *linter.RuleFixer, unusedVar *scope.Variable) (linter.Fix, bool) {
	none := linter.Fix{}
	id := unusedVar.Identifiers[0]
	parent := id.GetParent()
	parentType := parent.Type()
	tokenBefore := sc.GetTokenBefore(id)
	tokenAfter := sc.GetTokenAfter(id)
	removeRange := func(start, end int) (linter.Fix, bool) { return fixer.RemoveRange(ast.Range{start, end}), true }
	getPreviousTokenStart := func(node ast.Node, skip int) int {
		return sc.GetTokenBefore(node, linter.Skip(skip)).Range[0]
	}
	getNextTokenEnd := func(node ast.Node) int { return sc.GetTokenAfter(node).Range[1] }
	tokenBeforeValue := func(node ast.Node) string { return sc.GetTokenBefore(node).Value }
	tokenAfterValue := func(node ast.Node) string { return sc.GetTokenAfter(node).Value }
	hasSingleElement := func(node ast.Node) bool {
		count := 0
		for _, e := range node.(*ast.ArrayPattern).Elements {
			if e != nil {
				count++
			}
		}
		return count == 1
	}
	hasImportOfCertainType := func(node ast.Node, typ string) bool {
		for _, s := range node.(*ast.ImportDeclaration).Specifiers {
			if s.Type() == typ {
				return true
			}
		}
		return false
	}
	isDeclarationNotSafeToRemove := func(nextToken, prevToken *linter.Token) bool {
		return nextToken.Type == "String" || (prevToken != nil && !astutils.IsSemicolonToken(prevToken) && !astutils.IsOpeningBraceToken(prevToken))
	}
	properties := func(node ast.Node) []ast.Node {
		if p, ok := node.(*ast.ObjectPattern); ok {
			return p.Properties
		}
		return nil
	}
	parentOf := func(node ast.Node, levels int) ast.Node {
		for i := 0; i < levels && node != nil; i++ {
			node = node.GetParent()
		}
		return node
	}
	typeOf := func(node ast.Node) string {
		if node == nil {
			return ""
		}
		return node.Type()
	}
	r := func(node ast.Node) ast.Range { return node.GetRange() }

	fixFunctionParameters := func(node ast.Node) (linter.Fix, bool) {
		parentNode := node.GetParent()
		if !astutils.IsFunction(parentNode) {
			return none, false
		}
		if len(astutils.FunctionParams(parentNode)) == 1 {
			return removeRange(r(node)[0], r(node)[1])
		}
		if tokenBeforeValue(node) == "(" && tokenAfterValue(node) == "," {
			return removeRange(r(node)[0], getNextTokenEnd(node))
		}
		return removeRange(getPreviousTokenStart(node, 0), r(node)[1])
	}

	var fixVariables, fixNestedObjectVariable, fixNestedArrayVariable, fixObjectWithValueSeparator, fixRestInPattern func(node ast.Node) (linter.Fix, bool)
	fixVariables = func(node ast.Node) (linter.Fix, bool) {
		parentNode := node.GetParent()
		if declarator, ok := parentNode.(*ast.VariableDeclarator); ok {
			declaration := declarator.GetParent().(*ast.VariableDeclaration)
			if astutils.IsLoop(declaration.GetParent()) {
				return none, false
			}
			if len(declaration.Declarations) == 1 {
				nextToken := sc.GetTokenAfter(declaration)
				prevToken := sc.GetTokenBefore(declaration)
				if nextToken != nil && isDeclarationNotSafeToRemove(nextToken, prevToken) {
					return none, false
				}
				return removeRange(r(declaration)[0], r(declaration)[1])
			}
			if tokenBeforeValue(declarator) == "," {
				return removeRange(getPreviousTokenStart(declarator, 0), r(declarator)[1])
			}
			return removeRange(r(declarator)[0], getNextTokenEnd(declarator))
		}
		if tokenBeforeValue(node) == ":" && typeOf(parentOf(parentNode, 1)) == "ObjectPattern" {
			return fixObjectWithValueSeparator(node)
		}
		return fixFunctionParameters(node)
	}
	fixNestedObjectVariable = func(node ast.Node) (linter.Fix, bool) {
		parentNode := node.GetParent()
		if typeOf(parentOf(parentNode, 3)) == "ObjectPattern" && len(properties(parentNode.GetParent())) == 1 {
			return fixNestedObjectVariable(parentNode.GetParent())
		}
		if parentNode.GetParent().Type() == "ObjectPattern" {
			if len(properties(parentNode.GetParent())) == 1 {
				return fixVariables(parentNode.GetParent())
			}
			if tokenBeforeValue(parentNode) == "{" {
				return removeRange(r(parentNode)[0], getNextTokenEnd(parentNode))
			}
			return removeRange(getPreviousTokenStart(parentNode, 0), r(parentNode)[1])
		}
		return none, false
	}
	fixNestedArrayVariable = func(node ast.Node) (linter.Fix, bool) {
		parentNode := node.GetParent()
		if parentNode.GetParent().Type() == "ArrayPattern" && hasSingleElement(parentNode) {
			return fixNestedArrayVariable(parentNode)
		}
		if hasSingleElement(parentNode) {
			if tokenBeforeValue(parentNode) == ":" {
				return fixVariables(parentNode)
			}
			if parentNode.GetParent().Type() == "RestElement" {
				return fixRestInPattern(parentNode.GetParent())
			}
			return fixVariables(parentNode)
		}
		if tokenBeforeValue(node) == "," && tokenAfterValue(node) == "]" {
			return removeRange(getPreviousTokenStart(node, 0), r(node)[1])
		}
		return removeRange(r(node)[0], r(node)[1])
	}
	fixObjectWithValueSeparator = func(node ast.Node) (linter.Fix, bool) {
		parentNode := node.GetParent().GetParent()
		if parentNode.GetParent().Type() == "ArrayPattern" && len(properties(parentNode)) == 1 {
			return fixNestedArrayVariable(parentNode)
		}
		return fixNestedObjectVariable(node)
	}
	fixRestInPattern = func(node ast.Node) (linter.Fix, bool) {
		parentNode := node.GetParent()
		if astutils.IsFunction(parentNode) {
			if len(astutils.FunctionParams(parentNode)) == 1 {
				return removeRange(r(node)[0], r(node)[1])
			}
			return removeRange(getPreviousTokenStart(node, 0), r(node)[1])
		}
		if parentNode.Type() == "ArrayPattern" {
			if hasSingleElement(parentNode) {
				if parentNode.GetParent().Type() == "ArrayPattern" {
					return fixNestedArrayVariable(parentNode)
				}
				return fixVariables(parentNode)
			}
			return removeRange(getPreviousTokenStart(node, 0), r(node)[1])
		}
		return none, false
	}

	// A write that would be left behind keeps the variable.
	for _, ref := range unusedVar.References {
		if ref.IsWrite() && r(ref.Identifier)[0] != r(id)[0] {
			return none, false
		}
	}

	if parentType == "VariableDeclarator" {
		declaration := parent.GetParent().(*ast.VariableDeclaration)
		grand := declaration.GetParent()
		if len(declaration.Declarations) == 1 {
			if astutils.IsLoop(grand) && nodeProp(grand, "body") != ast.Node(declaration) {
				return none, false
			}
			if grand.Type() == "IfStatement" || astutils.IsLoop(grand) ||
				(grand.Type() == "WithStatement" && nodeProp(grand, "body") == ast.Node(declaration)) {
				return fixer.ReplaceText(declaration, ";"), true
			}
			nextToken := sc.GetTokenAfter(declaration)
			prevToken := sc.GetTokenBefore(declaration)
			if nextToken != nil && isDeclarationNotSafeToRemove(nextToken, prevToken) {
				return none, false
			}
			return removeRange(r(declaration)[0], r(declaration)[1])
		}
		if tokenBefore.Value == "," {
			return removeRange(tokenBefore.Range[0], r(parent)[1])
		}
		return removeRange(r(parent)[0], getNextTokenEnd(parent))
	}

	if typeOf(parentOf(parent, 1)) == "ObjectPattern" {
		pattern := parent.GetParent()
		if len(properties(pattern)) == 1 {
			if pattern.GetParent().Type() == "RestElement" {
				return fixRestInPattern(pattern.GetParent())
			}
			if pattern.GetParent().Type() == "ArrayPattern" {
				return fixNestedArrayVariable(pattern)
			}
			return fixVariables(pattern)
		}
		if tokenBefore.Value == ":" {
			if tokenBeforeValue(parent) == "{" && tokenAfterValue(parent) == "," {
				return removeRange(r(parent)[0], getNextTokenEnd(parent))
			}
			return removeRange(getPreviousTokenStart(parent, 0), r(id)[1])
		}
	}

	if parentType == "ArrayPattern" {
		if hasSingleElement(parent) {
			if parent.GetParent().Type() == "RestElement" {
				return fixRestInPattern(parent.GetParent())
			}
			if parent.GetParent().Type() == "ArrayPattern" {
				return fixNestedArrayVariable(parent)
			}
			return fixVariables(parent)
		}
		if tokenBefore.Value == "," && tokenAfter.Value == "," {
			return removeRange(r(id)[0], r(id)[1])
		}
	}

	if parentType == "RestElement" {
		container := parent.GetParent()
		switch {
		case container.Type() == "ArrayPattern":
			if hasSingleElement(container) {
				if container.GetParent().Type() == "ArrayPattern" {
					return fixNestedArrayVariable(container)
				}
				return fixVariables(container)
			}
			return removeRange(getPreviousTokenStart(id, 1), r(id)[1])
		case container.Type() == "ObjectPattern":
			if len(properties(container)) == 1 {
				return fixVariables(container)
			}
			return removeRange(getPreviousTokenStart(id, 1), r(id)[1])
		case astutils.IsFunction(container):
			if len(astutils.FunctionParams(container)) == 1 {
				return removeRange(r(parent)[0], r(parent)[1])
			}
			return removeRange(getPreviousTokenStart(parent, 0), r(parent)[1])
		}
	}

	if parentType == "AssignmentPattern" {
		if parent.GetParent().Type() == "ArrayPattern" {
			return fixNestedArrayVariable(parent)
		}
		if typeOf(parentOf(parent, 2)) == "ObjectPattern" {
			property := parent.GetParent()
			pattern := property.GetParent()
			if len(properties(pattern)) == 1 {
				if pattern.GetParent().Type() == "ArrayPattern" {
					return fixNestedArrayVariable(pattern)
				}
				return fixVariables(pattern)
			}
			if tokenBeforeValue(property) == "{" && tokenAfterValue(property) == "," {
				return removeRange(r(property)[0], getNextTokenEnd(property))
			}
			return removeRange(getPreviousTokenStart(property, 0), r(property)[1])
		}
		if astutils.IsFunction(parent.GetParent()) {
			return fixFunctionParameters(parent)
		}
	}

	if fn, ok := parent.(*ast.FunctionDeclaration); ok && fn.ID == id {
		return removeRange(r(parent)[0], r(parent)[1])
	}

	if parentType == "ImportDefaultSpecifier" {
		declaration := parent.GetParent().(*ast.ImportDeclaration)
		if !hasImportOfCertainType(declaration, "ImportSpecifier") && !hasImportOfCertainType(declaration, "ImportNamespaceSpecifier") {
			return removeRange(r(parent)[0], r(declaration.Source)[0])
		}
		return removeRange(r(id)[0], tokenAfter.Range[1])
	}

	if parentType == "ImportSpecifier" {
		declaration := parent.GetParent().(*ast.ImportDeclaration)
		count := 0
		for _, s := range declaration.Specifiers {
			if s.Type() == "ImportSpecifier" {
				count++
			}
		}
		if count == 1 {
			if !hasImportOfCertainType(declaration, "ImportDefaultSpecifier") {
				return removeRange(r(declaration)[0], r(declaration)[1])
			}
			return removeRange(getPreviousTokenStart(parent, 1), tokenAfter.Range[1])
		}
		if tokenBeforeValue(parent) == "{" {
			return removeRange(r(parent)[0], getNextTokenEnd(parent))
		}
		return removeRange(getPreviousTokenStart(parent, 0), r(parent)[1])
	}

	if parentType == "ImportNamespaceSpecifier" {
		declaration := parent.GetParent().(*ast.ImportDeclaration)
		if hasImportOfCertainType(declaration, "ImportDefaultSpecifier") {
			return removeRange(getPreviousTokenStart(parent, 0), r(parent)[1])
		}
		return removeRange(r(parent)[0], r(declaration.Source)[0])
	}

	if parentType == "CatchClause" {
		return none, false
	}

	if parentType == "ClassDeclaration" {
		return removeRange(r(parent)[0], r(parent)[1])
	}

	if tokenBefore != nil && tokenBefore.Value == "," {
		return removeRange(tokenBefore.Range[0], r(id)[1])
	}

	if tokenAfter.Value == "," && tokenBefore != nil && (tokenBefore.Value == "(" || tokenBefore.Value == "{") {
		return removeRange(r(id)[0], tokenAfter.Range[1])
	}

	if arrow, ok := parent.(*ast.ArrowFunctionExpression); ok && len(arrow.Params) == 1 && (tokenAfter == nil || tokenAfter.Value != ")") {
		return fixer.ReplaceText(id, "()"), true
	}

	return removeRange(r(id)[0], r(id)[1])
}
