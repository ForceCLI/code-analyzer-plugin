package js

import (
	"encoding/json"
	"math"
	"regexp"
	"strings"
	"unicode/utf16"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// indentLegacyUndefined stands for an option that upstream leaves
// undefined, as opposed to one it sets to null (nil).
type indentLegacyUndefined struct{}

// indentLegacyNumber converts an option value to a number as JavaScript's
// arithmetic does: null is 0, a boolean 0 or 1, and undefined or a string
// that is not a number NaN.
func indentLegacyNumber(v any) float64 {
	switch x := v.(type) {
	case nil:
		return 0
	case float64:
		return x
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case json.Number:
		f, err := x.Float64()
		if err != nil {
			return math.NaN()
		}
		return f
	case bool:
		if x {
			return 1
		}
		return 0
	}
	return math.NaN()
}

// indentLegacyIsNumber reports whether an option value is a JavaScript
// number.
func indentLegacyIsNumber(v any) bool {
	switch v.(type) {
	case float64, int, int64, json.Number:
		return true
	}
	return false
}

// indentLegacyTruthy reports whether a number is truthy in JavaScript.
func indentLegacyTruthy(f float64) bool {
	return f != 0 && !math.IsNaN(f)
}

// indentLegacyRepeat is String.prototype.repeat with a count that
// JavaScript converts to an integer.
func indentLegacyRepeat(s string, count float64) string {
	if math.IsNaN(count) || count < 1 {
		return ""
	}
	return strings.Repeat(s, int(count))
}

// indentLegacyWrappedReturn is the pattern of a return statement whose
// argument is wrapped in parentheses, once the argument's text is removed.
var indentLegacyWrappedReturn = regexp.MustCompile(`^return[\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]*\([\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]*\)`)

// indentLegacyIndent is the indentation of a line: its leading spaces and
// tabs, and the counts of the configured and of the other character.
type indentLegacyIndent struct {
	space, tab, goodChar, badChar int
}

// indentLegacy ports indent-legacy.
func indentLegacy(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode

	indentType := "space"
	indentSize := 4.0
	switchCase := 0.0
	variableDeclarator := map[string]any{"var": 1.0, "let": 1.0, "const": 1.0}
	var outerIIFEBody any
	var memberExpression any = indentLegacyUndefined{}
	functionDeclaration := map[string]any{"parameters": nil, "body": 1.0}
	functionExpression := map[string]any{"parameters": nil, "body": 1.0}
	callExpression := map[string]any{"arguments": nil}
	elementOptions := map[string]any{"ArrayExpression": 1.0, "ObjectExpression": 1.0}

	if len(ctx.Options) > 0 {
		if ctx.Options[0] == "tab" {
			indentSize = 1
			indentType = "tab"
		} else if indentLegacyIsNumber(ctx.Options[0]) {
			indentSize = indentLegacyNumber(ctx.Options[0])
		}
		if opts, ok := ctx.Option(1).(map[string]any); ok {
			if v, ok := opts["SwitchCase"]; ok && indentLegacyTruthy(indentLegacyNumber(v)) {
				switchCase = indentLegacyNumber(v)
			}
			switch v := opts["VariableDeclarator"].(type) {
			case map[string]any:
				for k, value := range v {
					variableDeclarator[k] = value
				}
			default:
				if indentLegacyIsNumber(v) {
					variableDeclarator = map[string]any{"var": v, "let": v, "const": v}
				}
			}
			if indentLegacyIsNumber(opts["outerIIFEBody"]) {
				outerIIFEBody = opts["outerIIFEBody"]
			}
			if indentLegacyIsNumber(opts["MemberExpression"]) {
				memberExpression = opts["MemberExpression"]
			}
			for key, target := range map[string]map[string]any{
				"FunctionDeclaration": functionDeclaration,
				"FunctionExpression":  functionExpression,
				"CallExpression":      callExpression,
			} {
				if v, ok := opts[key].(map[string]any); ok {
					for k, value := range v {
						target[k] = value
					}
				}
			}
			for _, key := range []string{"ArrayExpression", "ObjectExpression"} {
				if v, ok := opts[key]; ok {
					if _, isString := v.(string); isString || indentLegacyIsNumber(v) {
						elementOptions[key] = v
					}
				}
			}
		}
	}

	variableDeclaratorIndent := func(kind string) float64 {
		v, ok := variableDeclarator[kind]
		if !ok {
			return math.NaN()
		}
		return indentLegacyNumber(v)
	}

	caseIndentStore := map[int]float64{}

	createErrorMessageData := func(expectedAmount float64, actualSpaces, actualTabs int) map[string]any {
		plural := func(n int) string {
			if n == 1 {
				return ""
			}
			return "s"
		}
		expectedStatement := jsvalue.NumberToString(expectedAmount) + " " + indentType
		if expectedAmount != 1 {
			expectedStatement += "s"
		}
		var foundStatement string
		switch {
		case actualSpaces > 0 && actualTabs > 0:
			foundStatement = jsvalue.NumberToString(float64(actualSpaces)) + " space" + plural(actualSpaces) + " and " + jsvalue.NumberToString(float64(actualTabs)) + " tab" + plural(actualTabs)
		case actualSpaces > 0:
			foundStatement = jsvalue.NumberToString(float64(actualSpaces))
			if indentType != "space" {
				foundStatement += " space" + plural(actualSpaces)
			}
		case actualTabs > 0:
			foundStatement = jsvalue.NumberToString(float64(actualTabs))
			if indentType != "tab" {
				foundStatement += " tab" + plural(actualTabs)
			}
		default:
			foundStatement = "0"
		}
		return map[string]any{"expected": expectedStatement, "actual": foundStatement}
	}

	// report reports a line's indentation. node is a node or a token, and
	// loc, when set, is the position the report starts at, without an
	// end.
	report := func(node linter.Locatable, needed float64, gottenSpaces, gottenTabs int, loc *ast.Position, isLastNodeCheck bool) {
		if gottenSpaces != 0 && gottenTabs != 0 {
			return
		}
		char := " "
		if indentType != "space" {
			char = "\t"
		}
		desiredIndent := indentLegacyRepeat(char, needed)
		var lineStart int
		if isLastNodeCheck {
			lineStart = node.GetRange()[1] - node.GetLoc().End.Column
		} else {
			lineStart = node.GetRange()[0] - node.GetLoc().Start.Column
		}
		textRange := ast.Range{lineStart, lineStart + gottenSpaces + gottenTabs}
		d := linter.ReportDescriptor{
			Node:      node,
			MessageID: "expected",
			Data:      createErrorMessageData(needed, gottenSpaces, gottenTabs),
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.ReplaceTextRange(textRange, desiredIndent))
			},
		}
		if loc != nil {
			d.Loc = linter.LocAt(*loc)
		}
		ctx.Report(d)
	}

	getNodeIndent := func(node linter.Ranged, byLastLine bool) indentLegacyIndent {
		var token *linter.Token
		if byLastLine {
			token = sc.GetLastToken(node)
		} else {
			token = sc.GetFirstToken(node)
		}
		units := utf16.Encode([]rune(sc.Slice(token.Range[0]-token.Loc.Start.Column, token.Range[1])))
		end := -1
		for i, u := range units {
			if u != ' ' && u != '\t' {
				end = i
				break
			}
		}
		// Upstream slices up to findIndex, which is -1 when every
		// character is a space or a tab, leaving out the last one.
		if end < 0 {
			end = len(units) - 1
		}
		var indent indentLegacyIndent
		for _, u := range units[:max(end, 0)] {
			if u == ' ' {
				indent.space++
			} else {
				indent.tab++
			}
		}
		if indentType == "space" {
			indent.goodChar, indent.badChar = indent.space, indent.tab
		} else {
			indent.goodChar, indent.badChar = indent.tab, indent.space
		}
		return indent
	}

	isNodeFirstInLine := func(node linter.Locatable, byEndLocation bool) bool {
		var firstToken *linter.Token
		var startLine int
		if byEndLocation {
			firstToken = sc.GetLastToken(node, linter.Skip(1))
			startLine = node.GetLoc().End.Line
		} else {
			firstToken = sc.GetTokenBefore(node)
			startLine = node.GetLoc().Start.Line
		}
		endLine := -1
		if firstToken != nil {
			endLine = firstToken.Loc.End.Line
		}
		return startLine != endLine
	}

	var checkNodeIndent func(node linter.Locatable, neededIndent float64)
	checkNodeIndent = func(node linter.Locatable, neededIndent float64) {
		actualIndent := getNodeIndent(node, false)
		_, isArray := node.(*ast.ArrayExpression)
		_, isObject := node.(*ast.ObjectExpression)
		if !isArray && !isObject &&
			(float64(actualIndent.goodChar) != neededIndent || actualIndent.badChar != 0) &&
			isNodeFirstInLine(node, false) {
			report(node, neededIndent, actualIndent.space, actualIndent.tab, nil, false)
		}
		switch n := node.(type) {
		case *ast.IfStatement:
			if n.Alternate != nil {
				checkNodeIndent(sc.GetTokenBefore(n.Alternate), neededIndent)
				if !isNodeFirstInLine(n.Alternate, false) {
					checkNodeIndent(n.Alternate, neededIndent)
				}
			}
		case *ast.TryStatement:
			if n.Handler != nil {
				checkNodeIndent(sc.GetFirstToken(n.Handler), neededIndent)
			}
			if n.Finalizer != nil {
				checkNodeIndent(sc.GetTokenBefore(n.Finalizer), neededIndent)
			}
		case *ast.DoWhileStatement:
			checkNodeIndent(sc.GetTokenAfter(n.Body), neededIndent)
		}
	}

	checkNodesIndent := func(nodes []ast.Node, indent float64) {
		for _, node := range nodes {
			checkNodeIndent(node, indent)
		}
	}

	checkLastNodeLineIndent := func(node ast.Node, lastLineIndent float64) {
		lastToken := sc.GetLastToken(node)
		endIndent := getNodeIndent(lastToken, true)
		if (float64(endIndent.goodChar) != lastLineIndent || endIndent.badChar != 0) && isNodeFirstInLine(node, true) {
			start := lastToken.Loc.Start
			report(node, lastLineIndent, endIndent.space, endIndent.tab, &start, true)
		}
	}

	checkLastReturnStatementLineIndent := func(node ast.Node, firstLineIndent float64) {
		lastToken := sc.GetLastToken(node, linter.Filter(astutils.IsClosingParenToken))
		before := sc.Slice(lastToken.Range[0]-lastToken.Loc.Start.Column, lastToken.Range[0])
		if jsvalue.Trim(before) != "" {
			return
		}
		endIndent := getNodeIndent(lastToken, true)
		if float64(endIndent.goodChar) != firstLineIndent {
			start := lastToken.Loc.Start
			report(node, firstLineIndent, endIndent.space, endIndent.tab, &start, true)
		}
	}

	checkFirstNodeLineIndent := func(node ast.Node, firstLineIndent float64) {
		startIndent := getNodeIndent(node, false)
		if (float64(startIndent.goodChar) != firstLineIndent || startIndent.badChar != 0) && isNodeFirstInLine(node, false) {
			start := node.GetLoc().Start
			report(node, firstLineIndent, startIndent.space, startIndent.tab, &start, false)
		}
	}

	getParentNodeByType := func(node ast.Node, typ string, stopAtList ...string) ast.Node {
		if stopAtList == nil {
			stopAtList = []string{"Program"}
		}
		parent := node.GetParent()
		stop := func(t string) bool {
			for _, s := range stopAtList {
				if s == t {
					return true
				}
			}
			return false
		}
		for parent.Type() != typ && !stop(parent.Type()) && parent.Type() != "Program" {
			parent = parent.GetParent()
		}
		if parent.Type() == typ {
			return parent
		}
		return nil
	}

	getVariableDeclaratorNode := func(node ast.Node) *ast.VariableDeclarator {
		if v, ok := getParentNodeByType(node, "VariableDeclarator").(*ast.VariableDeclarator); ok {
			return v
		}
		return nil
	}

	isNodeInVarOnTop := func(node ast.Node, varNode *ast.VariableDeclarator) bool {
		if varNode == nil {
			return false
		}
		declaration := varNode.GetParent().(*ast.VariableDeclaration)
		return declaration.Loc.Start.Line == node.GetLoc().Start.Line && len(declaration.Declarations) > 1
	}

	isArgBeforeCalleeNodeMultiline := func(node ast.Node) bool {
		parent, ok := node.GetParent().(*ast.CallExpression)
		if !ok {
			return false
		}
		if len(parent.Arguments) >= 2 && parent.Arguments[1] == node {
			return parent.Arguments[0].GetLoc().End.Line > parent.Arguments[0].GetLoc().Start.Line
		}
		return false
	}

	isOuterIIFE := func(node ast.Node) bool {
		parent, ok := node.GetParent().(*ast.CallExpression)
		if !ok || parent.Callee != node {
			return false
		}
		stmt := parent.GetParent()
		for {
			switch s := stmt.(type) {
			case *ast.UnaryExpression:
				if s.Operator == "!" || s.Operator == "~" || s.Operator == "+" || s.Operator == "-" {
					stmt = stmt.GetParent()
					continue
				}
			case *ast.AssignmentExpression, *ast.LogicalExpression, *ast.SequenceExpression, *ast.VariableDeclarator:
				stmt = stmt.GetParent()
				continue
			}
			break
		}
		switch stmt.(type) {
		case *ast.ExpressionStatement, *ast.VariableDeclaration:
			_, ok := stmt.GetParent().(*ast.Program)
			return ok
		}
		return false
	}

	checkIndentInFunctionBlock := func(node *ast.BlockStatement) {
		calleeNode := node.GetParent()
		indent := float64(getNodeIndent(calleeNode, false).goodChar)
		if calleeParent, ok := calleeNode.GetParent().(*ast.CallExpression); ok {
			switch calleeNode.(type) {
			case *ast.FunctionExpression, *ast.ArrowFunctionExpression:
				if isArgBeforeCalleeNodeMultiline(calleeNode) &&
					calleeParent.Callee.GetLoc().Start.Line == calleeParent.Callee.GetLoc().End.Line &&
					!isNodeFirstInLine(calleeNode, false) {
					indent = float64(getNodeIndent(calleeParent, false).goodChar)
				}
			default:
				if calleeParent.Loc.Start.Line < node.Loc.Start.Line {
					indent = float64(getNodeIndent(calleeParent, false).goodChar)
				}
			}
		}

		functionOffset := indentSize
		if outerIIFEBody != nil && isOuterIIFE(calleeNode) {
			functionOffset = indentLegacyNumber(outerIIFEBody) * indentSize
		} else if _, ok := calleeNode.(*ast.FunctionExpression); ok {
			functionOffset = indentLegacyNumber(functionExpression["body"]) * indentSize
		} else if _, ok := calleeNode.(*ast.FunctionDeclaration); ok {
			functionOffset = indentLegacyNumber(functionDeclaration["body"]) * indentSize
		}
		indent += functionOffset

		parentVarNode := getVariableDeclaratorNode(node)
		if parentVarNode != nil && isNodeInVarOnTop(node, parentVarNode) {
			indent += indentSize * variableDeclaratorIndent(parentVarNode.GetParent().(*ast.VariableDeclaration).Kind)
		}
		if len(node.Body) > 0 {
			checkNodesIndent(node.Body, indent)
		}
		checkLastNodeLineIndent(node, indent-functionOffset)
	}

	isSingleLineNode := func(node ast.Node) bool {
		return node.GetLoc().Start.Line == sc.GetLastToken(node).Loc.End.Line
	}

	elementsOf := func(node ast.Node) []ast.Node {
		if array, ok := node.(*ast.ArrayExpression); ok {
			return array.Elements
		}
		return node.(*ast.ObjectExpression).Properties
	}

	checkIndentInArrayOrObjectBlock := func(node ast.Node) {
		if isSingleLineNode(node) {
			return
		}
		var elements []ast.Node
		for _, element := range elementsOf(node) {
			if element != nil {
				elements = append(elements, element)
			}
		}

		var nodeIndent, elementsIndent float64
		parentVarNode := getVariableDeclaratorNode(node)
		varKindIndent := func() float64 {
			return variableDeclaratorIndent(parentVarNode.GetParent().(*ast.VariableDeclaration).Kind)
		}

		if isNodeFirstInLine(node, false) {
			parent := node.GetParent()
			nodeIndent = float64(getNodeIndent(parent, false).goodChar)
			if parentVarNode == nil || parentVarNode.Loc.Start.Line != node.GetLoc().Start.Line {
				_, parentIsDeclarator := parent.(*ast.VariableDeclarator)
				if !parentIsDeclarator || ast.Node(parentVarNode) == parentVarNode.GetParent().(*ast.VariableDeclaration).Declarations[0] {
					switch p := parent.(type) {
					case *ast.VariableDeclarator:
						if parentVarNode.Loc.Start.Line == p.Loc.Start.Line {
							nodeIndent += indentSize * varKindIndent()
						}
					case *ast.ObjectExpression, *ast.ArrayExpression:
						parentElements := elementsOf(parent)
						first := ast.Node(nil)
						if len(parentElements) > 0 {
							first = parentElements[0]
						}
						if first != nil &&
							first.GetLoc().Start.Line == parent.GetLoc().Start.Line &&
							first.GetLoc().End.Line != parent.GetLoc().Start.Line {
							// The first element of the parent spans several
							// lines from the parent's first line: the other
							// elements are not indented further.
						} else if option := elementOptions[parent.Type()]; indentLegacyIsNumber(option) {
							nodeIndent += indentLegacyNumber(option) * indentSize
						} else {
							nodeIndent = float64(first.GetLoc().Start.Column)
						}
					case *ast.CallExpression, *ast.NewExpression:
						arguments := callExpression["arguments"]
						if indentLegacyIsNumber(arguments) {
							nodeIndent += indentLegacyNumber(arguments) * indentSize
						} else if arguments == "first" {
							var args []ast.Node
							if call, ok := p.(*ast.CallExpression); ok {
								args = call.Arguments
							} else {
								args = p.(*ast.NewExpression).Arguments
							}
							for _, arg := range args {
								if arg == node {
									nodeIndent = float64(args[0].GetLoc().Start.Column)
									break
								}
							}
						} else {
							nodeIndent += indentSize
						}
					case *ast.LogicalExpression, *ast.ArrowFunctionExpression:
						nodeIndent += indentSize
					}
				}
			}
			checkFirstNodeLineIndent(node, nodeIndent)
		} else {
			nodeIndent = float64(getNodeIndent(node, false).goodChar)
		}

		if elementOptions[node.Type()] == "first" {
			if len(elements) > 0 {
				elementsIndent = float64(elements[0].GetLoc().Start.Column)
			}
		} else {
			elementsIndent = nodeIndent + indentSize*indentLegacyNumber(elementOptions[node.Type()])
		}

		if isNodeInVarOnTop(node, parentVarNode) {
			elementsIndent += indentSize * varKindIndent()
		}

		checkNodesIndent(elements, elementsIndent)

		if len(elements) > 0 && elements[len(elements)-1].GetLoc().End.Line == node.GetLoc().End.Line {
			return
		}

		lastIndent := nodeIndent
		if isNodeInVarOnTop(node, parentVarNode) {
			lastIndent += varKindIndent() * indentSize
		}
		checkLastNodeLineIndent(node, lastIndent)
	}

	isNodeBodyBlock := func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.BlockStatement, *ast.ClassBody:
			return true
		case *ast.IfStatement:
			_, ok := n.Consequent.(*ast.BlockStatement)
			return ok
		}
		_, ok := indentLegacyLoopBody(node).(*ast.BlockStatement)
		return ok
	}

	blockIndentationCheck := func(node ast.Node) {
		if isSingleLineNode(node) {
			return
		}
		parent := node.GetParent()
		switch parent.(type) {
		case *ast.FunctionExpression, *ast.FunctionDeclaration, *ast.ArrowFunctionExpression:
			checkIndentInFunctionBlock(node.(*ast.BlockStatement))
			return
		}

		var indent float64
		switch parent.(type) {
		case *ast.IfStatement, *ast.WhileStatement, *ast.ForStatement, *ast.ForInStatement, *ast.ForOfStatement, *ast.DoWhileStatement, *ast.ClassDeclaration, *ast.TryStatement:
			if isNodeBodyBlock(node) {
				indent = float64(getNodeIndent(parent, false).goodChar)
			} else {
				indent = float64(getNodeIndent(node, false).goodChar)
			}
		case *ast.CatchClause:
			indent = float64(getNodeIndent(parent.GetParent(), false).goodChar)
		default:
			indent = float64(getNodeIndent(node, false).goodChar)
		}

		var nodesToCheck []ast.Node
		switch n := node.(type) {
		case *ast.IfStatement:
			nodesToCheck = []ast.Node{n.Consequent}
		case *ast.BlockStatement:
			nodesToCheck = n.Body
		case *ast.ClassBody:
			nodesToCheck = n.Body
		default:
			nodesToCheck = []ast.Node{indentLegacyLoopBody(node)}
		}
		if len(nodesToCheck) > 0 {
			checkNodesIndent(nodesToCheck, indent+indentSize)
		}
		if _, ok := node.(*ast.BlockStatement); ok {
			checkLastNodeLineIndent(node, indent)
		}
	}

	filterOutSameLineVars := func(node *ast.VariableDeclaration) []ast.Node {
		var finalCollection []ast.Node
		for _, elem := range node.Declarations {
			var lastElem ast.Node
			if len(finalCollection) > 0 {
				lastElem = finalCollection[len(finalCollection)-1]
			}
			if (elem.GetLoc().Start.Line != node.Loc.Start.Line && lastElem == nil) ||
				(lastElem != nil && lastElem.GetLoc().Start.Line != elem.GetLoc().Start.Line) {
				finalCollection = append(finalCollection, elem)
			}
		}
		return finalCollection
	}

	checkIndentInVariableDeclarations := func(node *ast.VariableDeclaration) {
		elements := filterOutSameLineVars(node)
		nodeIndent := float64(getNodeIndent(node, false).goodChar)
		lastElement := elements[len(elements)-1]
		elementsIndent := nodeIndent + indentSize*variableDeclaratorIndent(node.Kind)

		checkNodesIndent(elements, elementsIndent)

		if sc.GetLastToken(node).Loc.End.Line <= lastElement.GetLoc().End.Line {
			return
		}
		tokenBeforeLastElement := sc.GetTokenBefore(lastElement)
		if tokenBeforeLastElement.Value == "," {
			checkLastNodeLineIndent(node, float64(getNodeIndent(tokenBeforeLastElement, false).goodChar))
		} else {
			checkLastNodeLineIndent(node, elementsIndent-indentSize)
		}
	}

	blockLessNodes := func(n ast.Node) {
		if _, ok := indentLegacyLoopBody(n).(*ast.BlockStatement); !ok {
			blockIndentationCheck(n)
		}
	}

	expectedCaseIndent := func(node ast.Node, providedSwitchIndent *float64) float64 {
		switchNode, ok := node.(*ast.SwitchStatement)
		if !ok {
			switchNode = node.GetParent().(*ast.SwitchStatement)
		}
		var switchIndent float64
		if providedSwitchIndent == nil {
			switchIndent = float64(getNodeIndent(switchNode, false).goodChar)
		} else {
			switchIndent = *providedSwitchIndent
		}
		if stored := caseIndentStore[switchNode.Loc.Start.Line]; indentLegacyTruthy(stored) {
			return stored
		}
		var caseIndent float64
		if len(switchNode.Cases) > 0 && switchCase == 0 {
			caseIndent = switchIndent
		} else {
			caseIndent = switchIndent + indentSize*switchCase
		}
		caseIndentStore[switchNode.Loc.Start.Line] = caseIndent
		return caseIndent
	}

	isWrappedInParenthesis := func(node *ast.ReturnStatement) bool {
		argumentText := sc.Text
		if node.Argument != nil {
			argumentText = sc.GetText(node.Argument)
		}
		return indentLegacyWrappedReturn.MatchString(strings.Replace(sc.GetText(node), argumentText, "", 1))
	}

	checkParameters := func(node ast.Node, params []ast.Node, parameters any) {
		if isSingleLineNode(node) {
			return
		}
		if parameters == "first" && len(params) > 0 {
			checkNodesIndent(params[1:], float64(params[0].GetLoc().Start.Column))
		} else if parameters != nil {
			checkNodesIndent(params, float64(getNodeIndent(node, false).goodChar)+indentSize*indentLegacyNumber(parameters))
		}
	}

	return linter.Listeners{
		"Program": func(n ast.Node) {
			node := n.(*ast.Program)
			if len(node.Body) > 0 {
				checkNodesIndent(node.Body, float64(getNodeIndent(node, false).goodChar))
			}
		},
		"ClassBody":        blockIndentationCheck,
		"BlockStatement":   blockIndentationCheck,
		"WhileStatement":   blockLessNodes,
		"ForStatement":     blockLessNodes,
		"ForInStatement":   blockLessNodes,
		"ForOfStatement":   blockLessNodes,
		"DoWhileStatement": blockLessNodes,
		"IfStatement": func(n ast.Node) {
			node := n.(*ast.IfStatement)
			if _, ok := node.Consequent.(*ast.BlockStatement); !ok && node.Consequent.GetLoc().Start.Line > node.Loc.Start.Line {
				blockIndentationCheck(node)
			}
		},
		"VariableDeclaration": func(n ast.Node) {
			node := n.(*ast.VariableDeclaration)
			if node.Declarations[len(node.Declarations)-1].GetLoc().Start.Line > node.Declarations[0].GetLoc().Start.Line {
				checkIndentInVariableDeclarations(node)
			}
		},
		"ObjectExpression": checkIndentInArrayOrObjectBlock,
		"ArrayExpression":  checkIndentInArrayOrObjectBlock,
		"MemberExpression": func(n ast.Node) {
			node := n.(*ast.MemberExpression)
			if _, undefined := memberExpression.(indentLegacyUndefined); undefined {
				return
			}
			if isSingleLineNode(node) {
				return
			}
			if getParentNodeByType(node, "VariableDeclarator", "FunctionExpression", "ArrowFunctionExpression") != nil {
				return
			}
			if getParentNodeByType(node, "AssignmentExpression", "FunctionExpression") != nil {
				return
			}
			propertyIndent := float64(getNodeIndent(node, false).goodChar) + indentSize*indentLegacyNumber(memberExpression)
			checkNodeIndent(node.Property, propertyIndent)
			if dot := sc.GetTokenBefore(node.Property); dot.Type == "Punctuator" && dot.Value == "." {
				checkNodeIndent(dot, propertyIndent)
			}
		},
		"SwitchStatement": func(n ast.Node) {
			node := n.(*ast.SwitchStatement)
			switchIndent := float64(getNodeIndent(node, false).goodChar)
			caseIndent := expectedCaseIndent(node, &switchIndent)
			checkNodesIndent(node.Cases, caseIndent)
			checkLastNodeLineIndent(node, switchIndent)
		},
		"SwitchCase": func(n ast.Node) {
			node := n.(*ast.SwitchCase)
			if isSingleLineNode(node) {
				return
			}
			checkNodesIndent(node.Consequent, expectedCaseIndent(node, nil)+indentSize)
		},
		"FunctionDeclaration": func(n ast.Node) {
			node := n.(*ast.FunctionDeclaration)
			checkParameters(node, node.Params, functionDeclaration["parameters"])
		},
		"FunctionExpression": func(n ast.Node) {
			node := n.(*ast.FunctionExpression)
			checkParameters(node, node.Params, functionExpression["parameters"])
		},
		"ReturnStatement": func(n ast.Node) {
			node := n.(*ast.ReturnStatement)
			if isSingleLineNode(node) {
				return
			}
			firstLineIndent := float64(getNodeIndent(node, false).goodChar)
			if isWrappedInParenthesis(node) {
				checkLastReturnStatementLineIndent(node, firstLineIndent)
			} else {
				checkNodeIndent(node, firstLineIndent)
			}
		},
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			checkParameters(node, node.Arguments, callExpression["arguments"])
		},
	}
}

// indentLegacyLoopBody returns the body of a loop statement, or nil.
func indentLegacyLoopBody(node ast.Node) ast.Node {
	switch n := node.(type) {
	case *ast.WhileStatement:
		return n.Body
	case *ast.ForStatement:
		return n.Body
	case *ast.ForInStatement:
		return n.Body
	case *ast.ForOfStatement:
		return n.Body
	case *ast.DoWhileStatement:
		return n.Body
	}
	return nil
}
