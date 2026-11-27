package js

import (
	"strings"
	"unicode"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var jsdocCommentPattern = jsregex.MustNew(`^\s*\*`, "u")

// isConstructorName reports whether the first character of name that is
// not _, $ or a digit is upper case.
func isConstructorName(name string) bool {
	for _, r := range name {
		if r == '_' || r == '$' || (r >= '0' && r <= '9') {
			continue
		}
		return r == unicode.ToUpper(r)
	}
	return false
}

// objectShorthand ports object-shorthand.
func objectShorthand(ctx *linter.RuleContext) linter.Listeners {
	apply, _ := ctx.Option(0).(string)
	if apply == "" {
		apply = "always"
	}
	applyToMethods := apply == "methods" || apply == "always"
	applyToProps := apply == "properties" || apply == "always"
	applyNever := apply == "never"
	applyConsistent := apply == "consistent"
	applyConsistentAsNeeded := apply == "consistent-as-needed"
	params := ctx.ObjectOption(1)
	ignoreConstructors := optionBool(params, "ignoreConstructors", false)
	var methodsIgnorePattern *jsregex.RegExp
	if p, _ := params["methodsIgnorePattern"].(string); p != "" {
		methodsIgnorePattern = optionRegExp(p, "u")
	}
	avoidQuotes := optionBool(params, "avoidQuotes", false)
	avoidExplicitReturnArrows := optionBool(params, "avoidExplicitReturnArrows", false)
	sc := ctx.SourceCode

	isStringLiteralKey := func(node ast.Node) bool {
		lit, ok := node.(*ast.Literal)
		if !ok {
			return false
		}
		_, isString := lit.Value.(string)
		return isString
	}
	canHaveShorthand := func(p ast.Node) bool {
		prop, ok := p.(*ast.Property)
		return ok && prop.Kind != "set" && prop.Kind != "get"
	}
	isRedundant := func(p *ast.Property) bool {
		switch v := p.Value.(type) {
		case *ast.FunctionExpression:
			return v.ID == nil
		case *ast.Identifier:
			name, ok := astutils.GetStaticPropertyName(p)
			return ok && name == v.Name
		}
		return false
	}
	checkConsistency := func(node *ast.ObjectExpression, checkRedundancy bool) {
		var properties []*ast.Property
		for _, p := range node.Properties {
			if canHaveShorthand(p) {
				properties = append(properties, p.(*ast.Property))
			}
		}
		if len(properties) == 0 {
			return
		}
		shorthand := 0
		for _, p := range properties {
			if p.Shorthand || p.Method {
				shorthand++
			}
		}
		if shorthand == len(properties) {
			return
		}
		if shorthand > 0 {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unexpectedMix"})
			return
		}
		if !checkRedundancy {
			return
		}
		for _, p := range properties {
			if !isRedundant(p) {
				return
			}
		}
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "expectedAllPropertiesShorthanded"})
	}
	makeFunctionShorthand := func(f *linter.RuleFixer, node *ast.Property) []linter.Fix {
		var firstKeyToken, lastKeyToken *linter.Token
		if node.Computed {
			firstKeyToken = sc.GetFirstToken(node, linter.Filter(astutils.IsOpeningBracketToken))
			lastKeyToken = sc.GetFirstTokenBetween(node.Key, node.Value, linter.Filter(astutils.IsClosingBracketToken))
		} else {
			firstKeyToken = sc.GetFirstToken(node.Key)
			lastKeyToken = sc.GetLastToken(node.Key)
		}
		keyText := sc.Slice(firstKeyToken.Range[0], lastKeyToken.Range[1])
		if sc.CommentsExistBetween(lastKeyToken, node.Value) {
			return nil
		}
		async, generator := astutils.FunctionFlags(node.Value)
		keyPrefix := ""
		if async {
			keyPrefix += "async "
		}
		if generator {
			keyPrefix += "*"
		}
		fixRange := ast.Range{firstKeyToken.Range[0], node.GetRange()[1]}
		methodPrefix := keyPrefix + keyText
		valueEnd := node.Value.GetRange()[1]
		if node.Value.Type() == "FunctionExpression" {
			var functionToken *linter.Token
			for _, t := range sc.GetTokens(node.Value) {
				if t.Type == "Keyword" && t.Value == "function" {
					functionToken = t
					break
				}
			}
			tokenBeforeParams := functionToken
			if generator {
				tokenBeforeParams = sc.GetTokenAfter(functionToken)
			}
			return linter.Fixes(f.ReplaceTextRange(fixRange, methodPrefix+sc.Slice(tokenBeforeParams.Range[1], valueEnd)))
		}
		arrow := node.Value.(*ast.ArrowFunctionExpression)
		arrowToken := sc.GetTokenBefore(arrow.Body, linter.Filter(astutils.IsArrowToken))
		fnBody := sc.Slice(arrowToken.Range[1], valueEnd)
		skip := 0
		if async {
			skip = 1
		}
		firstValueToken := sc.GetFirstToken(arrow, linter.Skip(skip))
		sliceStart := firstValueToken.Range[0]
		sliceEnd := sc.GetTokenBefore(arrowToken).Range[1]
		paramText := sc.Slice(sliceStart, sliceEnd)
		if len(arrow.Params) == 1 && arrow.Params[0].GetRange()[0] == sliceStart {
			paramText = "(" + paramText + ")"
		}
		return linter.Fixes(f.ReplaceTextRange(fixRange, methodPrefix+paramText+fnBody))
	}
	makeFunctionLongform := func(f *linter.RuleFixer, node *ast.Property) []linter.Fix {
		var firstKeyToken, lastKeyToken *linter.Token
		if node.Computed {
			for _, t := range sc.GetTokens(node) {
				if t.Value == "[" {
					firstKeyToken = t
					break
				}
			}
			for _, t := range sc.GetTokensBetween(node.Key, node.Value) {
				if t.Value == "]" {
					lastKeyToken = t
					break
				}
			}
		} else {
			firstKeyToken = sc.GetFirstToken(node.Key)
			lastKeyToken = sc.GetLastToken(node.Key)
		}
		keyText := sc.Slice(firstKeyToken.Range[0], lastKeyToken.Range[1])
		header := "function"
		async, generator := astutils.FunctionFlags(node.Value)
		if async {
			header = "async " + header
		}
		if generator {
			header += "*"
		}
		return linter.Fixes(f.ReplaceTextRange(ast.Range{node.GetRange()[0], lastKeyToken.Range[1]}, keyText+": "+header))
	}

	// Arrow functions that use this, super, new.target or arguments of
	// the enclosing function cannot become methods.
	var lexicalScopeStack []map[ast.Node]bool
	arrowsWithLexicalIdentifiers := map[ast.Node]bool{}
	argumentsIdentifiers := map[ast.Node]bool{}
	enterFunction := func(node ast.Node) {
		lexicalScopeStack = append(lexicalScopeStack, map[ast.Node]bool{})
		for _, v := range sc.GetScope(node).Variables {
			if v.Name == "arguments" {
				for _, ref := range v.References {
					argumentsIdentifiers[ref.Identifier] = true
				}
			}
		}
	}
	exitFunction := func(ast.Node) { lexicalScopeStack = lexicalScopeStack[:len(lexicalScopeStack)-1] }
	reportLexicalIdentifier := func(ast.Node) {
		for arrow := range lexicalScopeStack[len(lexicalScopeStack)-1] {
			arrowsWithLexicalIdentifiers[arrow] = true
		}
	}
	hasTypeComment := func(node ast.Node, jsdocTest func(string) bool) bool {
		for _, c := range sc.GetCommentsInside(node) {
			if c.Type == "Block" && jsdocTest(c.Value) && strings.Contains(c.Value, "@type") {
				return true
			}
		}
		return false
	}
	reportPropertyShorthand := func(node *ast.Property, name string) {
		ctx.Report(linter.ReportDescriptor{
			Node:      node,
			MessageID: "expectedPropertyShorthand",
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				if len(sc.GetCommentsInside(node)) > 0 {
					return nil
				}
				return linter.Fixes(f.ReplaceText(node, name))
			},
		})
	}

	return linter.Listeners{
		"Program":                      enterFunction,
		"FunctionDeclaration":          enterFunction,
		"FunctionExpression":           enterFunction,
		"Program:exit":                 exitFunction,
		"FunctionDeclaration:exit":     exitFunction,
		"FunctionExpression:exit":      exitFunction,
		"ArrowFunctionExpression":      func(n ast.Node) { lexicalScopeStack[len(lexicalScopeStack)-1][n] = true },
		"ArrowFunctionExpression:exit": func(n ast.Node) { delete(lexicalScopeStack[len(lexicalScopeStack)-1], n) },
		"ThisExpression":               reportLexicalIdentifier,
		"Super":                        reportLexicalIdentifier,
		"MetaProperty": func(n ast.Node) {
			node := n.(*ast.MetaProperty)
			if astutils.IsSpecificID(node.Meta, "new") && astutils.IsSpecificID(node.Property, "target") {
				reportLexicalIdentifier(n)
			}
		},
		"Identifier": func(n ast.Node) {
			if argumentsIdentifiers[n] {
				reportLexicalIdentifier(n)
			}
		},
		"ObjectExpression": func(n ast.Node) {
			if applyConsistent {
				checkConsistency(n.(*ast.ObjectExpression), false)
			} else if applyConsistentAsNeeded {
				checkConsistency(n.(*ast.ObjectExpression), true)
			}
		},
		"Property:exit": func(n ast.Node) {
			node := n.(*ast.Property)
			isConcise := node.Method || node.Shorthand
			if node.GetParent().Type() == "ObjectPattern" || node.Kind == "get" || node.Kind == "set" {
				return
			}
			valueType := node.Value.Type()
			isFunctionValue := valueType == "FunctionExpression" || valueType == "ArrowFunctionExpression"
			if node.Computed && !isFunctionValue {
				return
			}
			if isConcise {
				if node.Method && (applyNever || (avoidQuotes && isStringLiteralKey(node.Key))) {
					messageID := "expectedLiteralMethodLongform"
					if applyNever {
						messageID = "expectedMethodLongform"
					}
					ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID, Fix: func(f *linter.RuleFixer) []linter.Fix { return makeFunctionLongform(f, node) }})
				} else if applyNever {
					name := ""
					if id, ok := node.Key.(*ast.Identifier); ok {
						name = id.Name
					}
					ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "expectedPropertyLongform", Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.InsertTextAfter(node.Key, ": "+name))
					}})
				}
				return
			}
			valueID := astutils.FunctionID(node.Value)
			if applyToMethods && valueID == nil && isFunctionValue {
				if id, ok := node.Key.(*ast.Identifier); ok && ignoreConstructors && isConstructorName(id.Name) {
					return
				}
				if methodsIgnorePattern != nil {
					if name, ok := astutils.GetStaticPropertyName(node); ok && jsTest(methodsIgnorePattern, name) {
						return
					}
				}
				if avoidQuotes && isStringLiteralKey(node.Key) {
					return
				}
				if arrow, ok := node.Value.(*ast.ArrowFunctionExpression); valueType == "FunctionExpression" ||
					(ok && arrow.Body.Type() == "BlockStatement" && avoidExplicitReturnArrows && !arrowsWithLexicalIdentifiers[arrow]) {
					ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "expectedMethodShorthand", Fix: func(f *linter.RuleFixer) []linter.Fix { return makeFunctionShorthand(f, node) }})
				}
				return
			}
			value, isIdentifier := node.Value.(*ast.Identifier)
			if !isIdentifier || !applyToProps {
				return
			}
			if key, ok := node.Key.(*ast.Identifier); ok && key.Name == value.Name {
				if hasTypeComment(node, func(s string) bool { return jsTest(jsdocCommentPattern, s) }) {
					return
				}
				reportPropertyShorthand(node, value.Name)
				return
			}
			if key, ok := node.Key.(*ast.Literal); ok && key.Value == any(value.Name) {
				if avoidQuotes || hasTypeComment(node, func(s string) bool { return strings.HasPrefix(s, "*") }) {
					return
				}
				reportPropertyShorthand(node, value.Name)
			}
		},
	}
}
