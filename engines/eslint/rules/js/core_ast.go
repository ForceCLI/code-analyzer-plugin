package js

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// This file ports non-Recommended rules that check the syntax tree alone.

// reportEach returns a listener that reports every node it is called
// with.
func reportEach(ctx *linter.RuleContext, messageID string) func(ast.Node) {
	return func(node ast.Node) {
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID})
	}
}

// defaultCaseLast ports default-case-last.
func defaultCaseLast(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"SwitchStatement": func(n ast.Node) {
			cases := n.(*ast.SwitchStatement).Cases
			for i, c := range cases {
				if c.(*ast.SwitchCase).Test == nil {
					if i != len(cases)-1 {
						ctx.Report(linter.ReportDescriptor{Node: c, MessageID: "notLast"})
					}
					return
				}
			}
		},
	}
}

// defaultParamLast ports default-param-last.
func defaultParamLast(ctx *linter.RuleContext) linter.Listeners {
	isRequiredParameter := func(node ast.Node) bool {
		if node.Type() == "AssignmentPattern" || node.Type() == "RestElement" {
			return false
		}
		optional, _ := node.Prop("optional")
		return optional != true
	}
	handle := func(node ast.Node) {
		params := astutils.FunctionParams(node)
		hasSeenRequiredParameter := false
		for i := len(params) - 1; i >= 0; i-- {
			current := params[i]
			param := current
			if p, ok := current.(*ast.TSParameterProperty); ok {
				param = p.Parameter
			}
			if isRequiredParameter(param) {
				hasSeenRequiredParameter = true
				continue
			}
			if hasSeenRequiredParameter {
				ctx.Report(linter.ReportDescriptor{Node: current, MessageID: "shouldBeLast"})
			}
		}
	}
	return linter.Listeners{"FunctionDeclaration": handle, "FunctionExpression": handle, "ArrowFunctionExpression": handle}
}

// guardForIn ports guard-for-in.
func guardForIn(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"ForInStatement": func(n ast.Node) {
			body := n.(*ast.ForInStatement).Body
			switch b := body.(type) {
			case *ast.EmptyStatement, *ast.IfStatement:
				return
			case *ast.BlockStatement:
				if len(b.Body) == 0 {
					return
				}
				if i, ok := b.Body[0].(*ast.IfStatement); ok {
					if len(b.Body) == 1 || i.Consequent.Type() == "ContinueStatement" {
						return
					}
					if c, ok := i.Consequent.(*ast.BlockStatement); ok && len(c.Body) == 1 && c.Body[0].Type() == "ContinueStatement" {
						return
					}
				}
			}
			ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "wrap"})
		},
	}
}

var calleeOrCallerPattern = regexp.MustCompile(`^calle[er]$`)

// noCaller ports no-caller.
func noCaller(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"MemberExpression": func(n ast.Node) {
			node := n.(*ast.MemberExpression)
			objectName, _ := node.Object.Prop("name")
			propertyName, _ := node.Property.Prop("name")
			name, _ := propertyName.(string)
			if objectName == "arguments" && !node.Computed && name != "" && calleeOrCallerPattern.MatchString(name) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unexpected", Data: map[string]any{"prop": name}})
			}
		},
	}
}

// noContinue ports no-continue.
func noContinue(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{"ContinueStatement": reportEach(ctx, "unexpected")}
}

// noEqNull ports no-eq-null.
func noEqNull(ctx *linter.RuleContext) linter.Listeners {
	isNullRaw := func(n ast.Node) bool {
		lit, ok := n.(*ast.Literal)
		return ok && lit.Raw == "null"
	}
	return linter.Listeners{
		"BinaryExpression": func(n ast.Node) {
			node := n.(*ast.BinaryExpression)
			if (node.Operator == "==" || node.Operator == "!=") && (isNullRaw(node.Right) || isNullRaw(node.Left)) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unexpected"})
			}
		},
	}
}

// reportStaticPropertyName returns a MemberExpression listener that
// reports accesses of the property name.
func reportStaticPropertyName(ctx *linter.RuleContext, name, messageID string) linter.Listeners {
	return linter.Listeners{
		"MemberExpression": func(node ast.Node) {
			if got, ok := astutils.GetStaticPropertyName(node); ok && got == name {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID})
			}
		},
	}
}

// noIterator ports no-iterator.
func noIterator(ctx *linter.RuleContext) linter.Listeners {
	return reportStaticPropertyName(ctx, "__iterator__", "noIterator")
}

// noProto ports no-proto.
func noProto(ctx *linter.RuleContext) linter.Listeners {
	return reportStaticPropertyName(ctx, "__proto__", "unexpectedProto")
}

// noLabels ports no-labels.
func noLabels(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	allowLoop, _ := options["allowLoop"].(bool)
	allowSwitch, _ := options["allowSwitch"].(bool)
	type scopeInfo struct {
		label, kind string
		upper       *scopeInfo
	}
	var info *scopeInfo
	bodyKind := func(node ast.Node) string {
		if astutils.IsLoop(node) {
			return "loop"
		}
		if node.Type() == "SwitchStatement" {
			return "switch"
		}
		return "other"
	}
	isAllowed := func(kind string) bool {
		switch kind {
		case "loop":
			return allowLoop
		case "switch":
			return allowSwitch
		}
		return false
	}
	kindOf := func(label string) string {
		for i := info; i != nil; i = i.upper {
			if i.label == label {
				return i.kind
			}
		}
		return "other"
	}
	checkJump := func(messageID string) func(ast.Node) {
		return func(node ast.Node) {
			if label := labelName(node); label != "" && !isAllowed(kindOf(label)) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID})
			}
		}
	}
	return linter.Listeners{
		"LabeledStatement": func(n ast.Node) {
			info = &scopeInfo{label: labelName(n), kind: bodyKind(n.(*ast.LabeledStatement).Body), upper: info}
		},
		"LabeledStatement:exit": func(n ast.Node) {
			if !isAllowed(info.kind) {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "unexpectedLabel"})
			}
			info = info.upper
		},
		"BreakStatement":    checkJump("unexpectedLabelInBreak"),
		"ContinueStatement": checkJump("unexpectedLabelInContinue"),
	}
}

// noMultiAssign ports no-multi-assign.
func noMultiAssign(ctx *linter.RuleContext) linter.Listeners {
	ignoreNonDeclaration, _ := ctx.ObjectOption(0)["ignoreNonDeclaration"].(bool)
	selectors := []string{"VariableDeclarator > AssignmentExpression.init", "PropertyDefinition > AssignmentExpression.value"}
	if !ignoreNonDeclaration {
		selectors = append(selectors, "AssignmentExpression > AssignmentExpression.right")
	}
	// ESLint uses the array of selectors as the key, which becomes the
	// selectors joined by commas.
	return linter.Listeners{strings.Join(selectors, ","): reportEach(ctx, "unexpectedChain")}
}

// noMultiStr ports no-multi-str.
func noMultiStr(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"Literal": func(n ast.Node) {
			node := n.(*ast.Literal)
			if astutils.LineBreakPattern.MatchString(node.Raw) && !strings.HasPrefix(node.GetParent().Type(), "JSX") {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "multilineString"})
			}
		},
	}
}

// noNegatedCondition ports no-negated-condition.
func noNegatedCondition(ctx *linter.RuleContext) linter.Listeners {
	isNegated := func(test ast.Node) bool {
		switch t := test.(type) {
		case *ast.UnaryExpression:
			return t.Operator == "!"
		case *ast.BinaryExpression:
			return t.Operator == "!=" || t.Operator == "!=="
		}
		return false
	}
	return linter.Listeners{
		"IfStatement": func(n ast.Node) {
			node := n.(*ast.IfStatement)
			if node.Alternate == nil || node.Alternate.Type() == "IfStatement" {
				return
			}
			if isNegated(node.Test) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unexpectedNegated"})
			}
		},
		"ConditionalExpression": func(n ast.Node) {
			if isNegated(n.(*ast.ConditionalExpression).Test) {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "unexpectedNegated"})
			}
		},
	}
}

// noNestedTernary ports no-nested-ternary.
func noNestedTernary(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"ConditionalExpression": func(n ast.Node) {
			node := n.(*ast.ConditionalExpression)
			if node.Alternate.Type() == "ConditionalExpression" || node.Consequent.Type() == "ConditionalExpression" {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "noNestedTernary"})
			}
		},
	}
}

// noNew ports no-new.
func noNew(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"ExpressionStatement > NewExpression": func(node ast.Node) {
			ctx.Report(linter.ReportDescriptor{Node: node.GetParent(), MessageID: "noNewStatement"})
		},
	}
}

// octalEscapeSequence returns the first octal escape sequence of a raw
// string literal, as
// /^(?:[^\\]|\\.)*?\\([0-3][0-7]{1,2}|[4-7][0-7]|0(?=[89])|[1-7])/su
// matches it.
func octalEscapeSequence(raw string) (string, bool) {
	isOctal := func(i int) bool { return i < len(raw) && raw[i] >= '0' && raw[i] <= '7' }
	for i := 0; i < len(raw); {
		if raw[i] != '\\' {
			_, size := utf8.DecodeRuneInString(raw[i:])
			i += size
			continue
		}
		j := i + 1
		if j >= len(raw) {
			break
		}
		c := raw[j]
		switch {
		case c >= '0' && c <= '3' && isOctal(j+1):
			end := j + 2
			if isOctal(end) {
				end++
			}
			return raw[j:end], true
		case c >= '4' && c <= '7' && isOctal(j+1):
			return raw[j : j+2], true
		case c == '0' && j+1 < len(raw) && (raw[j+1] == '8' || raw[j+1] == '9'):
			return "0", true
		case c >= '1' && c <= '7':
			return raw[j : j+1], true
		}
		_, size := utf8.DecodeRuneInString(raw[j:])
		i = j + size
	}
	return "", false
}

// noOctalEscape ports no-octal-escape.
func noOctalEscape(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"Literal": func(n ast.Node) {
			node := n.(*ast.Literal)
			if _, ok := node.Value.(string); !ok {
				return
			}
			if sequence, ok := octalEscapeSequence(node.Raw); ok {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "octalEscapeSequence", Data: map[string]any{"sequence": sequence}})
			}
		},
	}
}

// noScriptURL ports no-script-url.
func noScriptURL(ctx *linter.RuleContext) linter.Listeners {
	check := func(node ast.Node) {
		if value, ok := astutils.GetStaticStringValue(node); ok && strings.HasPrefix(strings.ToLower(value), "javascript:") {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unexpectedScriptURL"})
		}
	}
	return linter.Listeners{
		"Literal": func(n ast.Node) {
			if s, ok := n.(*ast.Literal).Value.(string); ok && s != "" {
				check(n)
			}
		},
		"TemplateLiteral": func(n ast.Node) {
			if parent := n.GetParent(); parent == nil || parent.Type() != "TaggedTemplateExpression" {
				check(n)
			}
		},
	}
}

var templateCurlyPattern = regexp.MustCompile(`\$\{[^}]+\}`)

// noTemplateCurlyInString ports no-template-curly-in-string.
func noTemplateCurlyInString(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"Literal": func(n ast.Node) {
			if s, ok := n.(*ast.Literal).Value.(string); ok && templateCurlyPattern.MatchString(s) {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "unexpectedTemplateExpression"})
			}
		},
	}
}

// noTernary ports no-ternary.
func noTernary(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{"ConditionalExpression": reportEach(ctx, "noTernaryOperator")}
}

// noVoid ports no-void.
func noVoid(ctx *linter.RuleContext) linter.Listeners {
	allowAsStatement, _ := ctx.ObjectOption(0)["allowAsStatement"].(bool)
	return linter.Listeners{
		`UnaryExpression[operator="void"]`: func(node ast.Node) {
			if allowAsStatement && node.GetParent() != nil && node.GetParent().Type() == "ExpressionStatement" {
				return
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "noVoid"})
		},
	}
}

// noAwaitInLoop ports no-await-in-loop.
func noAwaitInLoop(ctx *linter.RuleContext) linter.Listeners {
	isBoundary := func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.FunctionDeclaration, *ast.FunctionExpression, *ast.ArrowFunctionExpression:
			return true
		case *ast.ForOfStatement:
			// for await...of awaits in each iteration by design.
			return n.Await
		}
		return false
	}
	isLooped := func(node, parent ast.Node) bool {
		switch p := parent.(type) {
		case *ast.ForStatement:
			return node == p.Test || node == p.Update || node == p.Body
		case *ast.ForOfStatement:
			return node == p.Body || (node == p.Left && isAwaitUsing(node))
		case *ast.ForInStatement:
			return node == p.Body || (node == p.Left && isAwaitUsing(node))
		case *ast.WhileStatement:
			return node == p.Test || node == p.Body
		case *ast.DoWhileStatement:
			return node == p.Test || node == p.Body
		}
		return false
	}
	validate := func(awaitNode ast.Node) {
		switch n := awaitNode.(type) {
		case *ast.VariableDeclaration:
			if n.Kind != "await using" {
				return
			}
		case *ast.ForOfStatement:
			if !n.Await {
				return
			}
		}
		node, parent := awaitNode, awaitNode.GetParent()
		for parent != nil && !isBoundary(parent) {
			if isLooped(node, parent) {
				ctx.Report(linter.ReportDescriptor{Node: awaitNode, MessageID: "unexpectedAwait"})
				return
			}
			node, parent = parent, parent.GetParent()
		}
	}
	return linter.Listeners{"AwaitExpression": validate, "ForOfStatement": validate, "VariableDeclaration": validate}
}

func isAwaitUsing(node ast.Node) bool {
	d, ok := node.(*ast.VariableDeclaration)
	return ok && d.Kind == "await using"
}

// operatorOf returns the operator of an assignment, binary or unary
// expression.
func operatorOf(node ast.Node) string {
	v, _ := node.Prop("operator")
	s, _ := v.(string)
	return s
}

// noBitwise ports no-bitwise.
func noBitwise(ctx *linter.RuleContext) linter.Listeners {
	bitwise := map[string]bool{"^": true, "|": true, "&": true, "<<": true, ">>": true, ">>>": true, "^=": true, "|=": true, "&=": true, "<<=": true, ">>=": true, ">>>=": true, "~": true}
	options := ctx.ObjectOption(0)
	allowed := map[string]bool{}
	if list, ok := options["allow"].([]any); ok {
		for _, a := range list {
			if s, ok := a.(string); ok {
				allowed[s] = true
			}
		}
	}
	int32Hint, _ := options["int32Hint"].(bool)
	check := func(node ast.Node) {
		operator := operatorOf(node)
		if !bitwise[operator] || allowed[operator] {
			return
		}
		if b, ok := node.(*ast.BinaryExpression); ok && int32Hint && operator == "|" {
			if lit, ok := b.Right.(*ast.Literal); ok && lit.Value == float64(0) {
				return
			}
		}
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unexpected", Data: map[string]any{"operator": operator}})
	}
	return linter.Listeners{"AssignmentExpression": check, "BinaryExpression": check, "UnaryExpression": check}
}

// noPlusplus ports no-plusplus.
func noPlusplus(ctx *linter.RuleContext) linter.Listeners {
	allowForLoopAfterthoughts, _ := ctx.ObjectOption(0)["allowForLoopAfterthoughts"].(bool)
	var isForLoopAfterthought func(node ast.Node) bool
	isForLoopAfterthought = func(node ast.Node) bool {
		parent := node.GetParent()
		if parent.Type() == "SequenceExpression" {
			return isForLoopAfterthought(parent)
		}
		f, ok := parent.(*ast.ForStatement)
		return ok && f.Update == node
	}
	return linter.Listeners{
		"UpdateExpression": func(node ast.Node) {
			if allowForLoopAfterthoughts && isForLoopAfterthought(node) {
				return
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unexpectedUnaryOp", Data: map[string]any{"operator": operatorOf(node)}})
		},
	}
}

// noThrowLiteral ports no-throw-literal.
func noThrowLiteral(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"ThrowStatement": func(n ast.Node) {
			argument := n.(*ast.ThrowStatement).Argument
			if !astutils.CouldBeError(argument) {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "object"})
			} else if astutils.IsSpecificID(argument, "undefined") {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "undef"})
			}
		},
	}
}

// funcStyle ports func-style.
func funcStyle(ctx *linter.RuleContext) linter.Listeners {
	enforceDeclarations := ctx.Option(0) == "declaration"
	options := ctx.ObjectOption(1)
	allowArrowFunctions, _ := options["allowArrowFunctions"].(bool)
	allowTypeAnnotation, _ := options["allowTypeAnnotation"].(bool)
	overrides, _ := options["overrides"].(map[string]any)
	exportFunctionStyle, hasExportFunctionStyle := overrides["namedExports"].(string)
	var stack []bool
	idName := func(node ast.Node) string {
		v, _ := node.Prop("id")
		id, _ := v.(*ast.Identifier)
		if id == nil {
			return ""
		}
		return id.Name
	}
	isTSDeclareNamed := func(member ast.Node, name string) bool {
		return member != nil && member.Type() == "TSDeclareFunction" && idName(member) == name
	}
	isOverloadedFunction := func(node ast.Node) bool {
		functionName := idName(node)
		parent := node.GetParent()
		switch p := parent.(type) {
		case *ast.ExportNamedDeclaration:
			body, _ := p.GetParent().Prop("body")
			members, _ := body.([]ast.Node)
			for _, member := range members {
				if e, ok := member.(*ast.ExportNamedDeclaration); ok && isTSDeclareNamed(e.Declaration, functionName) {
					return true
				}
			}
			return false
		case *ast.SwitchCase:
			for _, c := range p.GetParent().(*ast.SwitchStatement).Cases {
				for _, member := range c.(*ast.SwitchCase).Consequent {
					if isTSDeclareNamed(member, functionName) {
						return true
					}
				}
			}
			return false
		}
		body, _ := parent.Prop("body")
		members, _ := body.([]ast.Node)
		for _, member := range members {
			if isTSDeclareNamed(member, functionName) {
				return true
			}
		}
		return false
	}
	hasTypeAnnotation := func(declarator *ast.VariableDeclarator) bool {
		v, _ := declarator.ID.Prop("typeAnnotation")
		n, _ := v.(ast.Node)
		return n != nil
	}
	grandparentType := func(node ast.Node) string {
		return parentType(node.GetParent().GetParent())
	}
	checkDeclarator := func(node ast.Node) {
		declarator, ok := node.GetParent().(*ast.VariableDeclarator)
		if !ok {
			return
		}
		inNamedExport := grandparentType(node) == "ExportNamedDeclaration"
		annotated := allowTypeAnnotation && hasTypeAnnotation(declarator)
		if enforceDeclarations && (!hasExportFunctionStyle || !inNamedExport) && !annotated {
			ctx.Report(linter.ReportDescriptor{Node: declarator, MessageID: "declaration"})
		}
		if inNamedExport && exportFunctionStyle == "declaration" && !annotated {
			ctx.Report(linter.ReportDescriptor{Node: declarator, MessageID: "declaration"})
		}
	}
	listeners := linter.Listeners{
		"FunctionDeclaration": func(node ast.Node) {
			stack = append(stack, false)
			parent := parentType(node)
			if !enforceDeclarations && parent != "ExportDefaultDeclaration" && (!hasExportFunctionStyle || parent != "ExportNamedDeclaration") && !isOverloadedFunction(node) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "expression"})
			}
			if parent == "ExportNamedDeclaration" && exportFunctionStyle == "expression" && !isOverloadedFunction(node) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "expression"})
			}
		},
		"FunctionDeclaration:exit": func(ast.Node) { stack = stack[:len(stack)-1] },
		"FunctionExpression": func(node ast.Node) {
			stack = append(stack, false)
			checkDeclarator(node)
		},
		"FunctionExpression:exit": func(ast.Node) { stack = stack[:len(stack)-1] },
		"ThisExpression, Super": func(ast.Node) {
			if len(stack) > 0 {
				stack[len(stack)-1] = true
			}
		},
	}
	if !allowArrowFunctions {
		listeners["ArrowFunctionExpression"] = func(ast.Node) { stack = append(stack, false) }
		listeners["ArrowFunctionExpression:exit"] = func(node ast.Node) {
			hasThisOrSuper := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if !hasThisOrSuper {
				checkDeclarator(node)
			}
		}
	}
	return listeners
}

// parentType returns the type of a node's parent, or "".
func parentType(node ast.Node) string {
	if node == nil || node.GetParent() == nil {
		return ""
	}
	return node.GetParent().Type()
}

// noExtendNative ports no-extend-native.
func noExtendNative(ctx *linter.RuleContext) linter.Listeners {
	exceptions := map[string]bool{}
	if list, ok := ctx.ObjectOption(0)["exceptions"].([]any); ok {
		for _, e := range list {
			if s, ok := e.(string); ok {
				exceptions[s] = true
			}
		}
	}
	var modifiedBuiltins []string
	for _, g := range scope.GlobalsForEcmaVersion(linter.LatestEcmaVersion) {
		if first := g.Name[:1]; strings.ToUpper(first) == first && !exceptions[g.Name] {
			modifiedBuiltins = append(modifiedBuiltins, g.Name)
		}
	}
	definePropertyPattern := regexp.MustCompile(`^definePropert(?:y|ies)$`)
	objectPattern := regexp.MustCompile(`^Object$`)
	check := func(identifier ast.Node, builtin string) {
		member, ok := identifier.GetParent().(*ast.MemberExpression)
		if !ok || member.Object != identifier {
			return
		}
		if name, ok := astutils.GetStaticPropertyName(member); !ok || name != "prototype" {
			return
		}
		// The prototype may be accessed with optional chaining:
		// Object?.prototype.
		var prototypeNode ast.Node = member
		if member.GetParent().Type() == "ChainExpression" {
			prototypeNode = member.GetParent()
		}
		parent := prototypeNode.GetParent()
		if m, ok := parent.(*ast.MemberExpression); ok && m.Object == prototypeNode {
			if a, ok := m.GetParent().(*ast.AssignmentExpression); ok && a.Left == ast.Node(m) {
				ctx.Report(linter.ReportDescriptor{Node: a, MessageID: "unexpected", Data: map[string]any{"builtin": builtin}})
			}
			return
		}
		if call, ok := parent.(*ast.CallExpression); ok && len(call.Arguments) > 0 && call.Arguments[0] == prototypeNode &&
			astutils.IsSpecificMemberAccessMatch(call.Callee, objectPattern, definePropertyPattern) {
			ctx.Report(linter.ReportDescriptor{Node: call, MessageID: "unexpected", Data: map[string]any{"builtin": builtin}})
		}
	}
	return linter.Listeners{
		"Program:exit": func(node ast.Node) {
			globalScope := ctx.SourceCode.GetScope(node)
			for _, builtin := range modifiedBuiltins {
				if v := globalScope.Set[builtin]; v != nil {
					for _, ref := range v.References {
						check(ref.Identifier, builtin)
					}
				}
			}
		},
	}
}

var (
	safeTokensBefore = regexp.MustCompile(`^[:;{]$`)
	unsafeCharsAfter = regexp.MustCompile("^[-\\[(/+`]")
)

// noConsole ports no-console.
func noConsole(ctx *linter.RuleContext) linter.Listeners {
	var allowed []string
	if list, ok := ctx.ObjectOption(0)["allow"].([]any); ok {
		for _, a := range list {
			if s, ok := a.(string); ok {
				allowed = append(allowed, s)
			}
		}
	}
	sc := ctx.SourceCode
	isAllowed := func(node ast.Node) bool {
		name, ok := astutils.GetStaticPropertyName(node)
		if !ok || name == "" {
			return false
		}
		for _, a := range allowed {
			if a == name {
				return true
			}
		}
		return false
	}
	maybeAsiHazard := func(node ast.Node) bool {
		before, after := sc.GetTokenBefore(node), sc.GetTokenAfter(node)
		return after != nil && unsafeCharsAfter.MatchString(after.Value) && after.Value != "++" && after.Value != "--" &&
			before != nil && !safeTokensBefore.MatchString(before.Value)
	}
	canProvideSuggestions := func(node *ast.MemberExpression) bool {
		call, ok := node.GetParent().(*ast.CallExpression)
		if !ok || call.Callee != ast.Node(node) {
			return false
		}
		statement, ok := call.GetParent().(*ast.ExpressionStatement)
		return ok && astutils.StatementListParents[parentType(statement)] && !maybeAsiHazard(statement)
	}
	messageID := "unexpected"
	if len(allowed) > 0 {
		messageID = "limited"
	}
	report := func(ref *scope.Reference) {
		node := ref.Identifier.GetParent().(*ast.MemberExpression)
		var suggest []linter.SuggestionDescriptor
		if canProvideSuggestions(node) {
			statement := node.GetParent().GetParent()
			s := linter.SuggestionDescriptor{Fix: func(f *linter.RuleFixer) []linter.Fix { return linter.Fixes(f.Remove(statement)) }}
			if node.Computed {
				s.MessageID = "removeMethodCall"
			} else {
				name, _ := node.Property.Prop("name")
				s.MessageID = "removeConsole"
				s.Data = map[string]any{"propertyName": name}
			}
			suggest = append(suggest, s)
		}
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID, Data: map[string]any{"allowed": strings.Join(allowed, ", ")}, Suggest: suggest})
	}
	return linter.Listeners{
		"Program:exit": func(node ast.Node) {
			s := sc.GetScope(node)
			consoleVar := astutils.GetVariableByName(s, "console")
			if consoleVar != nil && len(consoleVar.Defs) > 0 {
				return
			}
			var references []*scope.Reference
			if consoleVar != nil {
				references = consoleVar.References
			} else {
				for _, ref := range s.Through {
					if astutils.IsSpecificID(ref.Identifier, "console") {
						references = append(references, ref)
					}
				}
			}
			for _, ref := range references {
				id := ref.Identifier
				if m, ok := id.GetParent().(*ast.MemberExpression); ok && m.Object == id && !isAllowed(m) {
					report(ref)
				}
			}
		},
	}
}

// noEval ports no-eval.
func noEval(ctx *linter.RuleContext) linter.Listeners {
	allowIndirect, _ := ctx.ObjectOption(0)["allowIndirect"].(bool)
	sc := ctx.SourceCode
	isMember := func(node ast.Node, name string) bool { return astutils.IsSpecificMemberAccess(node, "", name) }
	type funcInfo struct {
		upper                                                *funcInfo
		node                                                 ast.Node
		strict, isTopLevelOfScript, defaultThis, initialized bool
	}
	var info *funcInfo
	enter := func(node ast.Node) {
		strict := sc.GetScope(node).IsStrict
		info = &funcInfo{upper: info, node: node, strict: strict, initialized: strict}
	}
	exit := func(ast.Node) { info = info.upper }
	report := func(node ast.Node) {
		locationNode := node
		if m, ok := node.(*ast.MemberExpression); ok {
			locationNode = m.Property
		}
		reportNode := node
		if call, ok := node.GetParent().(*ast.CallExpression); ok && call.Callee == node {
			reportNode = call
		}
		ctx.Report(linter.ReportDescriptor{Node: reportNode, Loc: linter.LocOf(locationNode.GetLoc()), MessageID: "unexpected"})
	}
	if allowIndirect {
		return linter.Listeners{
			"CallExpression:exit": func(n ast.Node) {
				node := n.(*ast.CallExpression)
				if !node.Optional && astutils.IsSpecificID(node.Callee, "eval") {
					report(node.Callee)
				}
			},
		}
	}
	return linter.Listeners{
		"CallExpression:exit": func(n ast.Node) {
			if callee := n.(*ast.CallExpression).Callee; astutils.IsSpecificID(callee, "eval") {
				report(callee)
			}
		},
		"Program": func(n ast.Node) {
			node := n.(*ast.Program)
			s := sc.GetScope(node)
			features, _ := ctx.ParserOptions["ecmaFeatures"].(map[string]any)
			globalReturn, _ := features["globalReturn"].(bool)
			strict := s.IsStrict || node.SourceType == "module" || (globalReturn && len(s.ChildScopes) > 0 && s.ChildScopes[0].IsStrict)
			info = &funcInfo{node: node, strict: strict, isTopLevelOfScript: node.SourceType != "module" && !globalReturn, defaultThis: true, initialized: true}
		},
		"Program:exit": func(node ast.Node) {
			globalScope := sc.GetScope(node)
			exit(node)
			if v := astutils.GetVariableByName(globalScope, "eval"); v != nil {
				for _, ref := range v.References {
					if id := ref.Identifier; astutils.IsSpecificID(id, "eval") && !astutils.IsCallee(id) {
						report(id)
					}
				}
			}
			for _, name := range []string{"global", "window", "globalThis"} {
				v := astutils.GetVariableByName(globalScope, name)
				if v == nil {
					continue
				}
				for _, ref := range v.References {
					node := ref.Identifier.GetParent()
					for isMember(node, name) {
						node = node.GetParent()
					}
					if isMember(node, "eval") {
						report(node)
					}
				}
			}
		},
		"FunctionDeclaration":               enter,
		"FunctionDeclaration:exit":          exit,
		"FunctionExpression":                enter,
		"FunctionExpression:exit":           exit,
		"PropertyDefinition > *.value":      enter,
		"PropertyDefinition > *.value:exit": exit,
		"StaticBlock":                       enter,
		"StaticBlock:exit":                  exit,
		"ThisExpression": func(node ast.Node) {
			if !isMember(node.GetParent(), "eval") {
				return
			}
			// Whether this is the global object is determined on the
			// first use.
			if !info.initialized {
				info.initialized = true
				info.defaultThis = astutils.IsDefaultThisBinding(info.node, sc, true)
			}
			if info.isTopLevelOfScript || (!info.strict && info.defaultThis) {
				report(node.GetParent())
			}
		},
	}
}

// noDuplicateImports ports no-duplicate-imports.
func noDuplicateImports(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	includeExports, _ := options["includeExports"].(bool)
	allowSeparateTypeImports, _ := options["allowSeparateTypeImports"].(bool)
	isNamed := func(t string) bool { return t == "ImportSpecifier" || t == "ExportSpecifier" }
	isNamespace := func(t string) bool { return t == "ImportNamespaceSpecifier" || t == "ExportNamespaceSpecifier" }
	stringProp := func(node ast.Node, name string) string {
		v, _ := node.Prop(name)
		s, _ := v.(string)
		return s
	}
	isType := func(node ast.Node) bool {
		return stringProp(node, "importKind") == "type" || stringProp(node, "exportKind") == "type"
	}
	importExportType := func(node ast.Node) string {
		v, _ := node.Prop("specifiers")
		specifiers, _ := v.([]ast.Node)
		if len(specifiers) > 0 {
			for _, s := range specifiers {
				if isNamed(s.Type()) || isNamespace(s.Type()) {
					return s.Type()
				}
			}
			return specifiers[0].Type()
		}
		if e, ok := node.(*ast.ExportAllDeclaration); ok {
			if e.Exported != nil {
				return "ExportNamespaceSpecifier"
			}
			return "ExportAll"
		}
		return "SideEffectImport"
	}
	canBeMerged := func(node1, node2 ast.Node) bool {
		t1, t2 := importExportType(node1), importExportType(node2)
		if isType(node1) && isType(node2) {
			if (t1 == "ImportDefaultSpecifier" && isNamed(t2)) || (t2 == "ImportDefaultSpecifier" && isNamed(t1)) {
				return false
			}
		}
		if (t1 == "ExportAll" && t2 != "ExportAll" && t2 != "SideEffectImport") || (t1 != "ExportAll" && t1 != "SideEffectImport" && t2 == "ExportAll") {
			return false
		}
		if (isNamespace(t1) && isNamed(t2)) || (isNamespace(t2) && isNamed(t1)) {
			return false
		}
		return true
	}
	shouldReport := func(node ast.Node, previous []ast.Node) bool {
		for _, p := range previous {
			if allowSeparateTypeImports && isType(node) != isType(p) {
				continue
			}
			if canBeMerged(node, p) {
				return true
			}
		}
		return false
	}
	moduleOf := func(node ast.Node) string {
		v, _ := node.Prop("source")
		if lit, ok := v.(*ast.Literal); ok {
			if s, ok := lit.Value.(string); ok && s != "" {
				return jsvalue.Trim(s)
			}
		}
		return ""
	}
	type entry struct {
		node            ast.Node
		declarationType string
	}
	modules := map[string][]entry{}
	byType := func(entries []entry, t string) []ast.Node {
		var nodes []ast.Node
		for _, e := range entries {
			if e.declarationType == t {
				nodes = append(nodes, e.node)
			}
		}
		return nodes
	}
	handle := func(declarationType string) func(ast.Node) {
		return func(node ast.Node) {
			module := moduleOf(node)
			if module == "" {
				return
			}
			if previous, ok := modules[module]; ok {
				var messageIDs []string
				importNodes := byType(previous, "import")
				exportNodes := byType(previous, "export")
				if declarationType == "import" {
					if shouldReport(node, importNodes) {
						messageIDs = append(messageIDs, "import")
					}
					if includeExports && shouldReport(node, exportNodes) {
						messageIDs = append(messageIDs, "importAs")
					}
				} else {
					if shouldReport(node, exportNodes) {
						messageIDs = append(messageIDs, "export")
					}
					if shouldReport(node, importNodes) {
						messageIDs = append(messageIDs, "exportAs")
					}
				}
				for _, id := range messageIDs {
					ctx.Report(linter.ReportDescriptor{Node: node, MessageID: id, Data: map[string]any{"module": module}})
				}
			}
			modules[module] = append(modules[module], entry{node, declarationType})
		}
	}
	listeners := linter.Listeners{"ImportDeclaration": handle("import")}
	if includeExports {
		listeners["ExportNamedDeclaration"] = handle("export")
		listeners["ExportAllDeclaration"] = handle("export")
	}
	return listeners
}
