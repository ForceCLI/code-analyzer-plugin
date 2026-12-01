package js

import (
	"slices"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noExtraParensBufferedReport is a report of no-extra-parens held back
// until the end of the init of a for statement.
type noExtraParensBufferedReport struct {
	node   ast.Node
	finish func()
}

// noExtraParensReportsBuffer holds the reports of the init of a for
// statement, which the end of the init can dismiss when removing the
// parentheses would turn an `in` expression into a for-in loop.
type noExtraParensReportsBuffer struct {
	upper             *noExtraParensReportsBuffer
	inExpressionNodes []ast.Node
	reports           []noExtraParensBufferedReport
}

// noExtraParens ports no-extra-parens.
func noExtraParens(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	tokensToIgnore := map[*linter.Token]bool{}
	precedence := astutils.GetPrecedence

	allNodes := ctx.Option(0) != "functions"
	var opts map[string]any
	if allNodes {
		opts = ctx.ObjectOption(1)
	}
	isFalse := func(key string) bool {
		v, ok := opts[key].(bool)
		return ok && !v
	}
	exceptCondAssign := isFalse("conditionalAssign")
	exceptCondTernary := isFalse("ternaryOperandBinaryExpressions")
	nestedBinary := isFalse("nestedBinaryExpressions")
	exceptReturnAssign := isFalse("returnAssign")
	ignoreJSX, _ := opts["ignoreJSX"].(string)
	ignoreArrowConditionals := isFalse("enforceForArrowConditionals")
	ignoreSequenceExpressions := isFalse("enforceForSequenceExpressions")
	ignoreNewInMemberExpr := isFalse("enforceForNewInMemberExpressions")
	ignoreFunctionPrototypeMethods := isFalse("enforceForFunctionPrototypeMethods")
	allowParensAfterCommentPattern, _ := opts["allowParensAfterCommentPattern"].(string)

	// The precedences of an assignment expression, of an update expression
	// and of a || expression.
	const precedenceOfAssignmentExpr = 1
	const precedenceOfUpdateExpr = 17
	const precedenceOfOrExpr = 4

	var reportsBuffer *noExtraParensReportsBuffer

	// isImmediateFunctionPrototypeMethodCall reports whether node is a call
	// of call or apply of a function expression: function(){}.call().
	isImmediateFunctionPrototypeMethodCall := func(node ast.Node) bool {
		callNode, ok := astutils.SkipChainExpression(node).(*ast.CallExpression)
		if !ok {
			return false
		}
		callee, ok := astutils.SkipChainExpression(callNode.Callee).(*ast.MemberExpression)
		if !ok {
			return false
		}
		if _, ok := callee.Object.(*ast.FunctionExpression); !ok {
			return false
		}
		name, ok := astutils.GetStaticPropertyName(callee)
		return ok && (name == "call" || name == "apply")
	}

	ruleApplies := func(node ast.Node) bool {
		switch node.(type) {
		case *ast.JSXElement, *ast.JSXFragment:
			loc := node.GetLoc()
			isSingleLine := loc.Start.Line == loc.End.Line
			switch ignoreJSX {
			case "all":
				return false
			case "multi-line":
				return isSingleLine
			case "single-line":
				return !isSingleLine
			}
		}
		if _, ok := node.(*ast.SequenceExpression); ok && ignoreSequenceExpressions {
			return false
		}
		if isImmediateFunctionPrototypeMethodCall(node) && ignoreFunctionPrototypeMethods {
			return false
		}
		switch node.(type) {
		case *ast.FunctionExpression, *ast.ArrowFunctionExpression:
			return true
		}
		return allNodes
	}

	isParenthesised := func(node ast.Node) bool { return astutils.IsParenthesized(1, node, sc) }
	isParenthesisedTwice := func(node ast.Node) bool { return astutils.IsParenthesized(2, node, sc) }
	hasExcessParens := func(node ast.Node) bool { return ruleApplies(node) && isParenthesised(node) }
	hasDoubleExcessParens := func(node ast.Node) bool { return ruleApplies(node) && isParenthesisedTwice(node) }
	hasExcessParensWithPrecedence := func(node ast.Node, precedenceLowerLimit int) bool {
		if ruleApplies(node) && isParenthesised(node) {
			if precedence(node) >= precedenceLowerLimit || isParenthesisedTwice(node) {
				return true
			}
		}
		return false
	}

	isCondAssignException := func(test ast.Node) bool {
		_, ok := test.(*ast.AssignmentExpression)
		return exceptCondAssign && ok
	}

	isInReturnStatement := func(node ast.Node) bool {
		for current := node; current != nil; current = current.GetParent() {
			switch n := current.(type) {
			case *ast.ReturnStatement:
				return true
			case *ast.ArrowFunctionExpression:
				if _, ok := n.Body.(*ast.BlockStatement); !ok {
					return true
				}
			}
		}
		return false
	}

	isNewExpressionWithParens := func(newExpression *ast.NewExpression) bool {
		lastToken := sc.GetLastToken(newExpression)
		penultimateToken := sc.GetTokenBefore(lastToken)
		// The expression must end with its own parentheses: new new foo()
		// is not a new expression with parentheses.
		return len(newExpression.Arguments) > 0 ||
			(astutils.IsOpeningParenToken(penultimateToken) &&
				astutils.IsClosingParenToken(lastToken) &&
				newExpression.Callee.GetRange()[1] < newExpression.Range[1])
	}

	isAssignment := func(v any) bool {
		_, ok := v.(*ast.AssignmentExpression)
		return ok
	}
	containsAssignment := func(node ast.Node) bool {
		if isAssignment(node) {
			return true
		}
		if c, ok := node.(*ast.ConditionalExpression); ok && (isAssignment(c.Consequent) || isAssignment(c.Alternate)) {
			return true
		}
		if left, ok := node.Prop("left"); ok && isAssignment(left) {
			return true
		}
		if right, ok := node.Prop("right"); ok && isAssignment(right) {
			return true
		}
		return false
	}

	isReturnAssignException := func(node ast.Node) bool {
		if !exceptReturnAssign || !isInReturnStatement(node) {
			return false
		}
		switch n := node.(type) {
		case *ast.ReturnStatement:
			return n.Argument != nil && containsAssignment(n.Argument)
		case *ast.ArrowFunctionExpression:
			if _, ok := n.Body.(*ast.BlockStatement); !ok {
				return containsAssignment(n.Body)
			}
		}
		return containsAssignment(node)
	}

	// hasExcessParensNoLineTerminator checks a node that follows a
	// [no LineTerminator here] restriction after token.
	hasExcessParensNoLineTerminator := func(token *linter.Token, node ast.Node) bool {
		if token.Loc.End.Line == node.GetLoc().Start.Line {
			return hasExcessParens(node)
		}
		return hasDoubleExcessParens(node)
	}

	requiresLeadingSpace := func(node ast.Node) bool {
		leftParenToken := sc.GetTokenBefore(node)
		tokenBeforeLeftParen := sc.GetTokenBefore(leftParenToken, linter.IncludeComments())
		tokenAfterLeftParen := sc.GetTokenAfter(leftParenToken, linter.IncludeComments())
		return tokenBeforeLeftParen != nil &&
			tokenBeforeLeftParen.Range[1] == leftParenToken.Range[0] &&
			leftParenToken.Range[1] == tokenAfterLeftParen.Range[0] &&
			!astutils.CanTokensBeAdjacent(astutils.TokenOf(tokenBeforeLeftParen), astutils.TokenOf(tokenAfterLeftParen))
	}

	requiresTrailingSpace := func(node ast.Node) bool {
		nextTwoTokens := sc.GetTokensAfter(node, linter.Count(2))
		if len(nextTwoTokens) < 2 {
			return false
		}
		rightParenToken, tokenAfterRightParen := nextTwoTokens[0], nextTwoTokens[1]
		tokenBeforeRightParen := sc.GetLastToken(node)
		return !sc.IsSpaceBetweenTokens(rightParenToken, tokenAfterRightParen) &&
			!astutils.CanTokensBeAdjacent(astutils.TokenOf(tokenBeforeRightParen), astutils.TokenOf(tokenAfterRightParen))
	}

	isIIFE := func(node ast.Node) bool {
		call, ok := astutils.SkipChainExpression(node).(*ast.CallExpression)
		if !ok {
			return false
		}
		_, ok = call.Callee.(*ast.FunctionExpression)
		return ok
	}

	// canBeAssignmentTarget avoids fixes of invalid syntax that parsers
	// accept, such as (a = b) = c.
	canBeAssignmentTarget := func(node ast.Node) bool {
		switch node.(type) {
		case *ast.Identifier, *ast.MemberExpression:
			return true
		}
		return false
	}

	// isFixable reports whether removing one pair of parentheses around
	// node cannot turn it into a directive.
	isFixable := func(node ast.Node) bool {
		lit, ok := node.(*ast.Literal)
		if !ok {
			return true
		}
		if _, ok := lit.Value.(string); !ok {
			return true
		}
		if isParenthesisedTwice(node) {
			return true
		}
		return !astutils.IsTopLevelExpressionStatement(node.GetParent())
	}

	var ignorePattern *jsregex.RegExp
	report := func(node ast.Node) {
		leftParenToken := sc.GetTokenBefore(node)
		rightParenToken := sc.GetTokenAfter(node)

		if !isParenthesisedTwice(node) {
			if tokensToIgnore[sc.GetFirstToken(node)] {
				return
			}
			if isIIFE(node) {
				var callee ast.Node
				if call, ok := node.(*ast.CallExpression); ok {
					callee = call.Callee
				}
				if !isParenthesised(callee) {
					return
				}
			}
			if allowParensAfterCommentPattern != "" {
				comments := sc.GetCommentsBefore(leftParenToken)
				if ignorePattern == nil {
					ignorePattern = optionRegExp(allowParensAfterCommentPattern, "u")
				}
				if len(comments) > 0 && jsTest(ignorePattern, comments[len(comments)-1].Value) {
					return
				}
			}
		}

		finishReport := func() {
			d := linter.ReportDescriptor{Node: node, Loc: linter.LocOf(leftParenToken.Loc), MessageID: "unexpected"}
			if isFixable(node) {
				d.Fix = func(f *linter.RuleFixer) []linter.Fix {
					text := sc.Slice(leftParenToken.Range[1], rightParenToken.Range[0])
					if requiresLeadingSpace(node) {
						text = " " + text
					}
					if requiresTrailingSpace(node) {
						text += " "
					}
					return linter.Fixes(f.ReplaceTextRange(ast.Range{leftParenToken.Range[0], rightParenToken.Range[1]}, text))
				}
			}
			ctx.Report(d)
		}

		if reportsBuffer != nil {
			reportsBuffer.reports = append(reportsBuffer.reports, noExtraParensBufferedReport{node: node, finish: finishReport})
			return
		}
		finishReport()
	}

	checkArgumentWithPrecedence := func(node, argument ast.Node) {
		if hasExcessParensWithPrecedence(argument, precedence(node)) {
			report(argument)
		}
	}

	doesMemberExpressionContainCallExpression := func(node *ast.MemberExpression) bool {
		current := node.Object
		for {
			m, ok := current.(*ast.MemberExpression)
			if !ok {
				break
			}
			current = m.Object
		}
		_, ok := current.(*ast.CallExpression)
		return ok
	}

	checkCallNew := func(n ast.Node) {
		var callee ast.Node
		var arguments []ast.Node
		var optional bool
		newNode, isNew := n.(*ast.NewExpression)
		if isNew {
			callee, arguments = newNode.Callee, newNode.Arguments
		} else {
			call := n.(*ast.CallExpression)
			callee, arguments, optional = call.Callee, call.Arguments, call.Optional
		}
		if hasExcessParensWithPrecedence(callee, precedence(n)) {
			allowed := isIIFE(n)
			// (new A)(); new (new A)();
			if calleeNew, ok := callee.(*ast.NewExpression); ok && !isNewExpressionWithParens(calleeNew) && !(isNew && !isNewExpressionWithParens(newNode)) {
				allowed = true
			}
			// new (a().b)(); new (a.b().c);
			if m, ok := callee.(*ast.MemberExpression); ok && isNew && doesMemberExpressionContainCallExpression(m) {
				allowed = true
			}
			// (a?.b)(); (a?.())();
			if _, ok := callee.(*ast.ChainExpression); ok && !optional {
				allowed = true
			}
			if hasDoubleExcessParens(callee) || !allowed {
				report(callee)
			}
		}
		for _, arg := range arguments {
			if hasExcessParensWithPrecedence(arg, precedenceOfAssignmentExpr) {
				report(arg)
			}
		}
	}

	isBinaryOrLogical := func(node ast.Node) bool {
		switch node.(type) {
		case *ast.BinaryExpression, *ast.LogicalExpression:
			return true
		}
		return false
	}

	checkBinaryLogical := func(node, left, right ast.Node, operator string) {
		prec := precedence(node)
		leftPrecedence := precedence(left)
		rightPrecedence := precedence(right)
		isExponentiation := operator == "**"
		shouldSkipLeft := nestedBinary && isBinaryOrLogical(left)
		shouldSkipRight := nestedBinary && isBinaryOrLogical(right)

		if !shouldSkipLeft && hasExcessParens(left) {
			isUnaryOrAwait := false
			switch left.(type) {
			case *ast.AwaitExpression, *ast.UnaryExpression:
				isUnaryOrAwait = true
			}
			if (!(isUnaryOrAwait && isExponentiation) &&
				!astutils.IsMixedLogicalAndCoalesceExpressions(left, node) &&
				(leftPrecedence > prec || (leftPrecedence == prec && !isExponentiation))) ||
				isParenthesisedTwice(left) {
				report(left)
			}
		}
		if !shouldSkipRight && hasExcessParens(right) {
			if (!astutils.IsMixedLogicalAndCoalesceExpressions(right, node) &&
				(rightPrecedence > prec || (rightPrecedence == prec && isExponentiation))) ||
				isParenthesisedTwice(right) {
				report(right)
			}
		}
	}

	checkClass := func(superClass ast.Node) {
		if superClass == nil {
			return
		}
		// Parentheses around a left-hand side expression are extra; other
		// expressions need them.
		var hasExtraParens bool
		if precedence(superClass) > precedenceOfUpdateExpr {
			hasExtraParens = hasExcessParens(superClass)
		} else {
			hasExtraParens = hasDoubleExcessParens(superClass)
		}
		if hasExtraParens {
			report(superClass)
		}
	}

	checkSpreadOperator := func(argument ast.Node) {
		if hasExcessParensWithPrecedence(argument, precedenceOfAssignmentExpr) {
			report(argument)
		}
	}

	notOpeningParen := linter.Filter(astutils.Not(astutils.IsOpeningParenToken))
	notClosingParen := linter.Filter(astutils.Not(astutils.IsClosingParenToken))

	// checkExpressionOrExportStatement checks the expression of an
	// expression statement or the declaration of an export default
	// declaration.
	checkExpressionOrExportStatement := func(node ast.Node) {
		var firstToken *linter.Token
		if isParenthesised(node) {
			firstToken = sc.GetTokenBefore(node)
		} else {
			firstToken = sc.GetFirstToken(node)
		}
		secondToken := sc.GetTokenAfter(firstToken, notOpeningParen)
		var thirdToken, tokenAfterClosingParens *linter.Token
		if secondToken != nil {
			thirdToken = sc.GetTokenAfter(secondToken)
			tokenAfterClosingParens = sc.GetTokenAfter(secondToken, notClosingParen)
		}
		if astutils.IsOpeningParenToken(firstToken) &&
			(astutils.IsOpeningBraceToken(secondToken) ||
				(secondToken.Type == "Keyword" &&
					(secondToken.Value == "function" ||
						secondToken.Value == "class" ||
						(secondToken.Value == "let" &&
							tokenAfterClosingParens != nil &&
							(astutils.IsOpeningBracketToken(tokenAfterClosingParens) || tokenAfterClosingParens.Type == "Identifier")))) ||
				(secondToken != nil && secondToken.Type == "Identifier" && secondToken.Value == "async" &&
					thirdToken != nil && thirdToken.Type == "Keyword" && thirdToken.Value == "function")) {
			tokensToIgnore[secondToken] = true
		}

		var hasExtraParens bool
		if _, ok := node.GetParent().(*ast.ExportDefaultDeclaration); ok {
			hasExtraParens = hasExcessParensWithPrecedence(node, precedenceOfAssignmentExpr)
		} else {
			hasExtraParens = hasExcessParens(node)
		}
		if hasExtraParens {
			report(node)
		}
	}

	// pathToDescendant returns the nodes from node down to descendant,
	// both included.
	pathToDescendant := func(node, descendant ast.Node) []ast.Node {
		path := []ast.Node{descendant}
		for current := descendant; current != node; {
			current = current.GetParent()
			if current == nil {
				panic("Nodes are not in the ancestor-descendant relationship.")
			}
			path = append(path, current)
		}
		slices.Reverse(path)
		return path
	}

	// isSafelyEnclosingInExpression reports whether the syntax of node, an
	// ancestor of an `in` expression in the init of a for statement, keeps
	// `in` from being read as the `in` of a for-in loop.
	isSafelyEnclosingInExpression := func(node, child ast.Node) bool {
		switch n := node.(type) {
		case *ast.ArrayExpression, *ast.ArrayPattern, *ast.BlockStatement, *ast.ObjectExpression, *ast.ObjectPattern, *ast.TemplateLiteral:
			return true
		case *ast.ArrowFunctionExpression:
			return slices.Contains(n.Params, child)
		case *ast.FunctionExpression:
			return slices.Contains(n.Params, child)
		case *ast.CallExpression:
			return slices.Contains(n.Arguments, child)
		case *ast.NewExpression:
			return slices.Contains(n.Arguments, child)
		case *ast.MemberExpression:
			return n.Computed && n.Property == child
		case *ast.ConditionalExpression:
			return n.Consequent == child
		}
		return false
	}

	startNewReportsBuffering := func() {
		reportsBuffer = &noExtraParensReportsBuffer{upper: reportsBuffer}
	}
	endCurrentReportsBuffering := func() {
		upper := reportsBuffer.upper
		if upper != nil {
			upper.inExpressionNodes = append(upper.inExpressionNodes, reportsBuffer.inExpressionNodes...)
			upper.reports = append(upper.reports, reportsBuffer.reports...)
		} else {
			for _, r := range reportsBuffer.reports {
				r.finish()
			}
		}
		reportsBuffer = upper
	}
	isInCurrentReportsBuffer := func(node ast.Node) bool {
		for _, r := range reportsBuffer.reports {
			if r.node == node {
				return true
			}
		}
		return false
	}
	removeFromCurrentReportsBuffer := func(node ast.Node) {
		reportsBuffer.reports = slices.DeleteFunc(reportsBuffer.reports, func(r noExtraParensBufferedReport) bool { return r.node == node })
	}

	var isMemberExpInNewCallee func(node ast.Node) bool
	isMemberExpInNewCallee = func(node ast.Node) bool {
		if _, ok := node.(*ast.MemberExpression); !ok {
			return false
		}
		if parent, ok := node.GetParent().(*ast.NewExpression); ok && parent.Callee == node {
			return true
		}
		parent, ok := node.GetParent().(*ast.MemberExpression)
		return ok && parent.Object == node && isMemberExpInNewCallee(parent)
	}

	// isAnonymousFunctionAssignmentException reports whether the left side
	// of an assignment is an identifier, the operator is =, &&=, ||= or ??=
	// and the right side is an anonymous class or function: the function
	// then takes the identifier's name, which it does not when the
	// identifier is parenthesized, so those parentheses are significant.
	isAnonymousFunctionAssignmentException := func(node *ast.AssignmentExpression) bool {
		if _, ok := node.Left.(*ast.Identifier); !ok {
			return false
		}
		switch node.Operator {
		case "=", "&&=", "||=", "??=":
		default:
			return false
		}
		switch right := node.Right.(type) {
		case *ast.ArrowFunctionExpression:
			return true
		case *ast.FunctionExpression:
			return right.ID == nil
		case *ast.ClassExpression:
			return right.ID == nil
		}
		return false
	}

	isRegexLiteral := func(node ast.Node) bool {
		lit, ok := node.(*ast.Literal)
		return ok && lit.Regex != nil
	}

	// checkForLetInLeft ignores the parentheses around the left side of a
	// for statement that starts with `let` and, when onlyBeforeBracket is
	// set, is followed by `[`: without them, the left side would be a
	// declaration.
	checkForLetInLeft := func(left ast.Node, onlyBeforeBracket bool) {
		if _, ok := left.(*ast.VariableDeclaration); ok {
			return
		}
		firstLeftToken := sc.GetFirstToken(left, notOpeningParen)
		if firstLeftToken.Value != "let" {
			return
		}
		if !onlyBeforeBracket || astutils.IsOpeningBracketToken(sc.GetTokenAfter(firstLeftToken, notClosingParen)) {
			tokensToIgnore[firstLeftToken] = true
		}
	}

	return linter.Listeners{
		"ArrayExpression": func(n ast.Node) {
			for _, e := range n.(*ast.ArrayExpression).Elements {
				if e != nil && hasExcessParensWithPrecedence(e, precedenceOfAssignmentExpr) {
					report(e)
				}
			}
		},
		"ArrayPattern": func(n ast.Node) {
			for _, e := range n.(*ast.ArrayPattern).Elements {
				if e != nil && canBeAssignmentTarget(e) && hasExcessParens(e) {
					report(e)
				}
			}
		},
		"ArrowFunctionExpression": func(n ast.Node) {
			node := n.(*ast.ArrowFunctionExpression)
			if isReturnAssignException(node) {
				return
			}
			if _, ok := node.Body.(*ast.ConditionalExpression); ok && ignoreArrowConditionals {
				return
			}
			if _, ok := node.Body.(*ast.BlockStatement); ok {
				return
			}
			firstBodyToken := sc.GetFirstToken(node.Body, notOpeningParen)
			tokenBeforeFirst := sc.GetTokenBefore(firstBodyToken)
			if astutils.IsOpeningParenToken(tokenBeforeFirst) && astutils.IsOpeningBraceToken(firstBodyToken) {
				tokensToIgnore[firstBodyToken] = true
			}
			if hasExcessParensWithPrecedence(node.Body, precedenceOfAssignmentExpr) {
				report(node.Body)
			}
		},
		"AssignmentExpression": func(n ast.Node) {
			node := n.(*ast.AssignmentExpression)
			if canBeAssignmentTarget(node.Left) && hasExcessParens(node.Left) &&
				(!isAnonymousFunctionAssignmentException(node) || isParenthesisedTwice(node.Left)) {
				report(node.Left)
			}
			if !isReturnAssignException(node) && hasExcessParensWithPrecedence(node.Right, precedence(node)) {
				report(node.Right)
			}
		},
		"BinaryExpression": func(n ast.Node) {
			node := n.(*ast.BinaryExpression)
			if reportsBuffer != nil && node.Operator == "in" {
				reportsBuffer.inExpressionNodes = append(reportsBuffer.inExpressionNodes, node)
			}
			checkBinaryLogical(node, node.Left, node.Right, node.Operator)
		},
		"CallExpression": checkCallNew,
		"ConditionalExpression": func(n ast.Node) {
			node := n.(*ast.ConditionalExpression)
			if isReturnAssignException(node) {
				return
			}
			if !(exceptCondTernary && isBinaryOrLogical(node.Test)) && !isCondAssignException(node.Test) &&
				hasExcessParensWithPrecedence(node.Test, precedenceOfOrExpr) {
				report(node.Test)
			}
			if !(exceptCondTernary && isBinaryOrLogical(node.Consequent)) &&
				hasExcessParensWithPrecedence(node.Consequent, precedenceOfAssignmentExpr) {
				report(node.Consequent)
			}
			if !(exceptCondTernary && isBinaryOrLogical(node.Alternate)) &&
				hasExcessParensWithPrecedence(node.Alternate, precedenceOfAssignmentExpr) {
				report(node.Alternate)
			}
		},
		"DoWhileStatement": func(n ast.Node) {
			node := n.(*ast.DoWhileStatement)
			if hasExcessParens(node.Test) && !isCondAssignException(node.Test) {
				report(node.Test)
			}
		},
		"ExportDefaultDeclaration": func(n ast.Node) {
			checkExpressionOrExportStatement(n.(*ast.ExportDefaultDeclaration).Declaration)
		},
		"ExpressionStatement": func(n ast.Node) {
			checkExpressionOrExportStatement(n.(*ast.ExpressionStatement).Expression)
		},
		"ForInStatement": func(n ast.Node) {
			node := n.(*ast.ForInStatement)
			// The left side of a for-in statement cannot start with `let[`.
			checkForLetInLeft(node.Left, true)
			if hasExcessParens(node.Left) {
				report(node.Left)
			}
			if hasExcessParens(node.Right) {
				report(node.Right)
			}
		},
		"ForOfStatement": func(n ast.Node) {
			node := n.(*ast.ForOfStatement)
			// The left side of a for-of statement cannot start with `let`.
			checkForLetInLeft(node.Left, false)
			if hasExcessParens(node.Left) {
				report(node.Left)
			}
			if hasExcessParensWithPrecedence(node.Right, precedenceOfAssignmentExpr) {
				report(node.Right)
			}
		},
		"ForStatement": func(n ast.Node) {
			node := n.(*ast.ForStatement)
			if node.Test != nil && hasExcessParens(node.Test) && !isCondAssignException(node.Test) {
				report(node.Test)
			}
			if node.Update != nil && hasExcessParens(node.Update) {
				report(node.Update)
			}
			if node.Init != nil {
				// The init of a for statement cannot start with `let[`.
				checkForLetInLeft(node.Init, true)
				startNewReportsBuffering()
				if hasExcessParens(node.Init) {
					report(node.Init)
				}
			}
		},
		// Removing the parentheses around an `in` expression in the init
		// of a for statement can turn it into an invalid for-in loop:
		// for (let a = (b in c); ;); becomes for (let a = b in c; ;);.
		"ForStatement > *.init:exit": func(node ast.Node) {
			if len(reportsBuffer.reports) > 0 {
				for _, inExpressionNode := range reportsBuffer.inExpressionNodes {
					path := pathToDescendant(node, inExpressionNode)
					var nodeToExclude ast.Node
					safe := false
					for i, pathNode := range path {
						if i < len(path)-1 && isSafelyEnclosingInExpression(pathNode, path[i+1]) {
							// The syntax of an ancestor ({}, [] and so on)
							// encloses the `in` expression.
							safe = true
							break
						}
						if isParenthesised(pathNode) {
							if isInCurrentReportsBuffer(pathNode) {
								// A node parenthesized twice keeps one pair
								// after a fix removes the other.
								if isParenthesisedTwice(pathNode) {
									safe = true
									break
								}
								// Only the outermost node is excluded; inner
								// parentheses can still enclose the
								// expression.
								if nodeToExclude == nil {
									nodeToExclude = pathNode
								}
							} else {
								// These parentheses stay and enclose the `in`
								// expression.
								safe = true
								break
							}
						}
					}
					if !safe {
						removeFromCurrentReportsBuffer(nodeToExclude)
					}
				}
			}
			endCurrentReportsBuffering()
		},
		"IfStatement": func(n ast.Node) {
			node := n.(*ast.IfStatement)
			if hasExcessParens(node.Test) && !isCondAssignException(node.Test) {
				report(node.Test)
			}
		},
		"ImportExpression": func(n ast.Node) {
			source := n.(*ast.ImportExpression).Source
			if _, ok := source.(*ast.SequenceExpression); ok {
				if hasDoubleExcessParens(source) {
					report(source)
				}
			} else if hasExcessParens(source) {
				report(source)
			}
		},
		"LogicalExpression": func(n ast.Node) {
			node := n.(*ast.LogicalExpression)
			checkBinaryLogical(node, node.Left, node.Right, node.Operator)
		},
		"MemberExpression": func(n ast.Node) {
			node := n.(*ast.MemberExpression)
			shouldAllowWrapOnce := isMemberExpInNewCallee(node) && doesMemberExpressionContainCallExpression(node)
			var nodeObjHasExcessParens bool
			if shouldAllowWrapOnce {
				nodeObjHasExcessParens = hasDoubleExcessParens(node.Object)
			} else {
				isPrototypeMethodCallee := false
				if call, ok := node.GetParent().(*ast.CallExpression); ok {
					isPrototypeMethodCallee = isImmediateFunctionPrototypeMethodCall(call) && call.Callee == ast.Node(node)
				}
				nodeObjHasExcessParens = hasExcessParens(node.Object) && !(isPrototypeMethodCallee && ignoreFunctionPrototypeMethods)
			}
			if nodeObjHasExcessParens && precedence(node.Object) >= precedence(node) &&
				(node.Computed || !(astutils.IsDecimalInteger(node.Object) || isRegexLiteral(node.Object))) {
				report(node.Object)
			}
			if _, ok := node.Object.(*ast.CallExpression); ok && nodeObjHasExcessParens {
				report(node.Object)
			}
			if newObject, ok := node.Object.(*ast.NewExpression); ok && nodeObjHasExcessParens && !ignoreNewInMemberExpr && isNewExpressionWithParens(newObject) {
				report(node.Object)
			}
			if _, ok := node.Object.(*ast.ChainExpression); ok && nodeObjHasExcessParens && node.Optional {
				report(node.Object)
			}
			if node.Computed && hasExcessParens(node.Property) {
				report(node.Property)
			}
		},
		"MethodDefinition[computed=true]": func(n ast.Node) {
			key := n.(*ast.MethodDefinition).Key
			if hasExcessParensWithPrecedence(key, precedenceOfAssignmentExpr) {
				report(key)
			}
		},
		"NewExpression": checkCallNew,
		"ObjectExpression": func(n ast.Node) {
			for _, p := range n.(*ast.ObjectExpression).Properties {
				property, ok := p.(*ast.Property)
				if ok && property.Value != nil && hasExcessParensWithPrecedence(property.Value, precedenceOfAssignmentExpr) {
					report(property.Value)
				}
			}
		},
		"ObjectPattern": func(n ast.Node) {
			for _, p := range n.(*ast.ObjectPattern).Properties {
				property, ok := p.(*ast.Property)
				if ok && canBeAssignmentTarget(property.Value) && hasExcessParens(property.Value) {
					report(property.Value)
				}
			}
		},
		"Property": func(n ast.Node) {
			node := n.(*ast.Property)
			if node.Computed && node.Key != nil && hasExcessParensWithPrecedence(node.Key, precedenceOfAssignmentExpr) {
				report(node.Key)
			}
		},
		"PropertyDefinition": func(n ast.Node) {
			node := n.(*ast.PropertyDefinition)
			if node.Computed && hasExcessParensWithPrecedence(node.Key, precedenceOfAssignmentExpr) {
				report(node.Key)
			}
			if node.Value != nil && hasExcessParensWithPrecedence(node.Value, precedenceOfAssignmentExpr) {
				report(node.Value)
			}
		},
		"RestElement": func(n ast.Node) {
			argument := n.(*ast.RestElement).Argument
			if canBeAssignmentTarget(argument) && hasExcessParens(argument) {
				report(argument)
			}
		},
		"ReturnStatement": func(n ast.Node) {
			node := n.(*ast.ReturnStatement)
			returnToken := sc.GetFirstToken(node)
			if isReturnAssignException(node) {
				return
			}
			// A regular expression literal may have parentheses (#1589).
			if node.Argument != nil && hasExcessParensNoLineTerminator(returnToken, node.Argument) && !isRegexLiteral(node.Argument) {
				report(node.Argument)
			}
		},
		"SequenceExpression": func(n ast.Node) {
			node := n.(*ast.SequenceExpression)
			precedenceOfNode := precedence(node)
			for _, e := range node.Expressions {
				if hasExcessParensWithPrecedence(e, precedenceOfNode) {
					report(e)
				}
			}
		},
		"SwitchCase": func(n ast.Node) {
			node := n.(*ast.SwitchCase)
			if node.Test != nil && hasExcessParens(node.Test) {
				report(node.Test)
			}
		},
		"SwitchStatement": func(n ast.Node) {
			node := n.(*ast.SwitchStatement)
			if hasExcessParens(node.Discriminant) {
				report(node.Discriminant)
			}
		},
		"ThrowStatement": func(n ast.Node) {
			node := n.(*ast.ThrowStatement)
			if hasExcessParensNoLineTerminator(sc.GetFirstToken(node), node.Argument) {
				report(node.Argument)
			}
		},
		"UnaryExpression": func(n ast.Node) {
			checkArgumentWithPrecedence(n, n.(*ast.UnaryExpression).Argument)
		},
		"UpdateExpression": func(n ast.Node) {
			node := n.(*ast.UpdateExpression)
			if node.Prefix {
				checkArgumentWithPrecedence(node, node.Argument)
				return
			}
			operatorToken := sc.GetLastToken(node)
			if node.Argument.GetLoc().End.Line == operatorToken.Loc.Start.Line {
				checkArgumentWithPrecedence(node, node.Argument)
			} else if hasDoubleExcessParens(node.Argument) {
				report(node.Argument)
			}
		},
		"AwaitExpression": func(n ast.Node) {
			checkArgumentWithPrecedence(n, n.(*ast.AwaitExpression).Argument)
		},
		"VariableDeclarator": func(n ast.Node) {
			node := n.(*ast.VariableDeclarator)
			// A regular expression literal may have parentheses (#1589).
			if node.Init != nil && hasExcessParensWithPrecedence(node.Init, precedenceOfAssignmentExpr) && !isRegexLiteral(node.Init) {
				report(node.Init)
			}
		},
		"WhileStatement": func(n ast.Node) {
			node := n.(*ast.WhileStatement)
			if hasExcessParens(node.Test) && !isCondAssignException(node.Test) {
				report(node.Test)
			}
		},
		"WithStatement": func(n ast.Node) {
			node := n.(*ast.WithStatement)
			if hasExcessParens(node.Object) {
				report(node.Object)
			}
		},
		"YieldExpression": func(n ast.Node) {
			node := n.(*ast.YieldExpression)
			if node.Argument == nil {
				return
			}
			yieldToken := sc.GetFirstToken(node)
			if (precedence(node.Argument) >= precedence(node) && hasExcessParensNoLineTerminator(yieldToken, node.Argument)) ||
				hasDoubleExcessParens(node.Argument) {
				report(node.Argument)
			}
		},
		"ClassDeclaration": func(n ast.Node) {
			checkClass(n.(*ast.ClassDeclaration).SuperClass)
		},
		"ClassExpression": func(n ast.Node) {
			checkClass(n.(*ast.ClassExpression).SuperClass)
		},
		"SpreadElement": func(n ast.Node) {
			checkSpreadOperator(n.(*ast.SpreadElement).Argument)
		},
		"TemplateLiteral": func(n ast.Node) {
			for _, e := range n.(*ast.TemplateLiteral).Expressions {
				if e != nil && hasExcessParens(e) {
					report(e)
				}
			}
		},
		"AssignmentPattern": func(n ast.Node) {
			node := n.(*ast.AssignmentPattern)
			if canBeAssignmentTarget(node.Left) && hasExcessParens(node.Left) {
				report(node.Left)
			}
			if node.Right != nil && hasExcessParensWithPrecedence(node.Right, precedenceOfAssignmentExpr) {
				report(node.Right)
			}
		},
	}
}
