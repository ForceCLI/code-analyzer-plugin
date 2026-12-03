package tseslint

import (
	"slices"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-nullish-coalescing", preferNullishCoalescing) }

type preferNullishCoalescingOptions struct {
	AllowRuleToRunWithoutStrictNullChecksIKnowWhatIAmDoing bool `json:"allowRuleToRunWithoutStrictNullChecksIKnowWhatIAmDoing"`
	IgnoreBooleanCoercion                                  bool `json:"ignoreBooleanCoercion"`
	IgnoreConditionalTests                                 bool `json:"ignoreConditionalTests"`
	IgnoreIfStatements                                     bool `json:"ignoreIfStatements"`
	IgnoreMixedLogicalExpressions                          bool `json:"ignoreMixedLogicalExpressions"`
	IgnorePrimitives                                       any  `json:"ignorePrimitives"`
	IgnoreTernaryTests                                     bool `json:"ignoreTernaryTests"`
}

func isMemberAccessLike(node ast.Node) bool {
	switch node.(type) {
	case *ast.ChainExpression, *ast.Identifier, *ast.MemberExpression:
		return true
	}
	return false
}

func isUndefinedIdentifier(node ast.Node) bool {
	id, ok := node.(*ast.Identifier)
	return ok && id.Name == "undefined"
}

func isNullLiteralOrUndefinedIdentifier(node ast.Node) bool {
	return astutils.IsNullLiteral(node) || isUndefinedIdentifier(node)
}

func isNodeNullishComparison(node *ast.BinaryExpression) bool {
	return isNullLiteralOrUndefinedIdentifier(node.Left) && isNullLiteralOrUndefinedIdentifier(node.Right)
}

func isLogicalOrOperator(node ast.Node) bool {
	l, ok := node.(*ast.LogicalExpression)
	return ok && l.Operator == "||"
}

// logicalParts returns the operator and operands of a logical expression
// or an assignment expression.
func logicalParts(node ast.Node) (operator string, left, right ast.Node, ok bool) {
	switch n := node.(type) {
	case *ast.LogicalExpression:
		return n.Operator, n.Left, n.Right, true
	case *ast.AssignmentExpression:
		return n.Operator, n.Left, n.Right, true
	}
	return "", nil, nil, false
}

// isMixedLogicalExpression reports whether a || or ||= expression is
// mixed with && (a || b || c && d).
func isMixedLogicalExpression(node ast.Node) bool {
	_, left, right, _ := logicalParts(node)
	seen := map[ast.Node]bool{}
	queue := []ast.Node{node.GetParent(), left, right}
	for i := 0; i < len(queue); i++ {
		current := queue[i]
		if seen[current] {
			continue
		}
		seen[current] = true
		if l, ok := current.(*ast.LogicalExpression); ok {
			if l.Operator == "&&" {
				return true
			}
			if l.Operator == "||" || l.Operator == "||=" {
				queue = append(queue, l.Parent, l.Left, l.Right)
			}
		}
	}
	return false
}

// areNodesSimilarMemberAccess reports whether two nodes access the same
// members in the same order, whatever their optional chaining (a.b.c,
// a?.b.c, (a?.b).c).
func areNodesSimilarMemberAccess(a, b ast.Node) bool {
	ma, aMember := a.(*ast.MemberExpression)
	mb, bMember := b.(*ast.MemberExpression)
	if aMember && bMember {
		if !areNodesSimilarMemberAccess(ma.Object, mb.Object) {
			return false
		}
		if ma.Computed == mb.Computed {
			return isNodeEqual(ma.Property, mb.Property)
		}
		if lit, ok := ma.Property.(*ast.Literal); ok {
			if id, ok := mb.Property.(*ast.Identifier); ok {
				return lit.Value == any(id.Name)
			}
		}
		if id, ok := ma.Property.(*ast.Identifier); ok {
			if lit, ok := mb.Property.(*ast.Literal); ok {
				return any(id.Name) == lit.Value
			}
		}
		return false
	}
	_, aChain := a.(*ast.ChainExpression)
	_, bChain := b.(*ast.ChainExpression)
	if aChain || bChain {
		return areNodesSimilarMemberAccess(astutils.SkipChainExpression(a), astutils.SkipChainExpression(b))
	}
	return isNodeEqual(a, b)
}

// getBranchNodes returns the branch of a conditional expression taken
// when the tested value is not nullish and the one taken when it is.
func getBranchNodes(node *ast.ConditionalExpression, operator string) (nonNullishBranch, nullishBranch ast.Node) {
	switch operator {
	case "", "!=", "!==":
		return node.Consequent, node.Alternate
	}
	return node.Alternate, node.Consequent
}

func getNonBinaryNodeOperator(node ast.Node) (string, bool) {
	u, ok := node.(*ast.UnaryExpression)
	if !ok {
		return "", true
	}
	if isMemberAccessLike(u.Argument) && u.Operator == "!" {
		return "!", true
	}
	return "", false
}

// getOperatorAndNodesInsideTestExpression returns the comparison
// operator of the test of a conditional expression or if statement and
// the operands of its comparisons; ok is false when the test is not a
// nullish check.
func getOperatorAndNodesInsideTestExpression(test ast.Node) (operator string, ok bool, nodesInsideTestExpression []ast.Node) {
	if _, unary := test.(*ast.UnaryExpression); isMemberAccessLike(test) || unary {
		operator, ok = getNonBinaryNodeOperator(test)
		return operator, ok, nil
	}
	switch t := test.(type) {
	case *ast.BinaryExpression:
		nodesInsideTestExpression = []ast.Node{t.Left, t.Right}
		switch t.Operator {
		case "==", "!=", "===", "!==":
			return t.Operator, true, nodesInsideTestExpression
		}
		return "", false, nodesInsideTestExpression
	case *ast.LogicalExpression:
		left, leftOK := t.Left.(*ast.BinaryExpression)
		right, rightOK := t.Right.(*ast.BinaryExpression)
		if !leftOK || !rightOK {
			return "", false, nil
		}
		if isNodeNullishComparison(left) || isNodeNullishComparison(right) {
			return "", false, nil
		}
		nodesInsideTestExpression = []ast.Node{left.Left, left.Right, right.Left, right.Right}
		either := func(op string) bool { return left.Operator == op || right.Operator == op }
		both := func(op string) bool { return left.Operator == op && right.Operator == op }
		switch t.Operator {
		case "||", "||=":
			if both("===") {
				return "===", true, nodesInsideTestExpression
			}
			if (either("===") && either("==")) || both("==") {
				return "==", true, nodesInsideTestExpression
			}
		case "&&":
			if both("!==") {
				return "!==", true, nodesInsideTestExpression
			}
			if (either("!==") && either("!=")) || both("!=") {
				return "!=", true, nodesInsideTestExpression
			}
		}
		return "", false, nodesInsideTestExpression
	}
	return "", false, nil
}

func formatComments(comments []*linter.Token, separator string) string {
	var b strings.Builder
	for _, c := range comments {
		if c.Type == "Line" {
			b.WriteString("//" + c.Value + separator)
		} else {
			b.WriteString("/*" + c.Value + "*/" + separator)
		}
	}
	return b.String()
}

// preferNullishCoalescing ports prefer-nullish-coalescing.
func preferNullishCoalescing(ctx *linter.RuleContext) linter.Listeners {
	var options preferNullishCoalescingOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	services := tu.GetParserServices(ctx)
	sc := ctx.SourceCode
	if !tu.IsStrictCompilerOptionEnabled(services.Program.CompilerOptions(), "strictNullChecks") && !options.AllowRuleToRunWithoutStrictNullChecksIKnowWhatIAmDoing {
		reportNoStrictNullChecks(ctx)
	}
	var ignorableFlags tsapi.TypeFlags
	ignore := func(name string) bool {
		if options.IgnorePrimitives == true {
			return true
		}
		primitives, _ := options.IgnorePrimitives.(map[string]any)
		return primitives[name] == true
	}
	for _, primitive := range []struct {
		name  string
		flags tsapi.TypeFlags
	}{
		{"bigint", tsapi.TypeFlagsBigIntLike},
		{"boolean", tsapi.TypeFlagsBooleanLike},
		{"number", tsapi.TypeFlagsNumberLike},
		{"string", tsapi.TypeFlagsStringLike},
	} {
		if ignore(primitive.name) {
			ignorableFlags |= primitive.flags
		}
	}

	// isTypeEligibleForPreferNullish reports whether a type tested for
	// truthiness may be tested for nullishness instead.
	isTypeEligibleForPreferNullish := func(t *tsapi.Type) bool {
		if !tu.IsNullableType(t) {
			return false
		}
		if ignorableFlags == 0 {
			return true
		}
		// any and unknown may be any primitive, though their flags are not
		// set.
		if tu.HasTypeFlags(t, tsapi.TypeFlagsAny|tsapi.TypeFlagsUnknown) {
			return false
		}
		for _, part := range tu.TypeConstituents(t) {
			for _, sub := range tu.IntersectionConstituents(part) {
				if tu.HasTypeFlags(sub, ignorableFlags) {
					return false
				}
			}
		}
		return true
	}
	isBuiltInBooleanCall := func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpression)
		if !ok {
			return false
		}
		callee, ok := call.Callee.(*ast.Identifier)
		if !ok || callee.Name != "Boolean" || len(call.Arguments) == 0 {
			return false
		}
		variable := astutils.FindVariable(sc.GetScope(call), callee.Name)
		return variable == nil || len(variable.Defs) == 0
	}
	var isBooleanConstructorContext func(node ast.Node) bool
	isBooleanConstructorContext = func(node ast.Node) bool {
		switch parent := node.GetParent().(type) {
		case nil:
			return false
		case *ast.LogicalExpression:
			return isBooleanConstructorContext(parent)
		case *ast.ConditionalExpression:
			if parent.Consequent == node || parent.Alternate == node {
				return isBooleanConstructorContext(parent)
			}
		case *ast.SequenceExpression:
			if parent.Expressions[len(parent.Expressions)-1] == node {
				return isBooleanConstructorContext(parent)
			}
		}
		return isBuiltInBooleanCall(node.GetParent())
	}
	// isTruthinessCheckEligibleForPreferNullish reports whether node, which
	// tests the truthiness of testNode, may use ?? in its syntactic
	// context and for the type of testNode.
	isTruthinessCheckEligibleForPreferNullish := func(node, testNode ast.Node) bool {
		if options.IgnoreConditionalTests && tsutil.IsConditionalTest(node) {
			return false
		}
		if options.IgnoreBooleanCoercion && isBooleanConstructorContext(node) {
			_, conditional := node.(*ast.ConditionalExpression)
			_, inCall := node.GetParent().(*ast.CallExpression)
			if !(conditional && inCall) {
				return false
			}
		}
		return isTypeEligibleForPreferNullish(services.GetTypeAtLocation(testNode))
	}
	checkAndFixWithPreferNullishOverOr := func(node ast.Node, description, equals string) {
		operator, left, right, _ := logicalParts(node)
		if !isTruthinessCheckEligibleForPreferNullish(node, left) {
			return
		}
		if options.IgnoreMixedLogicalExpressions && isMixedLogicalExpression(node) {
			return
		}
		barBarOperator := sc.GetTokenAfter(left, linter.Filter(func(t *linter.Token) bool { return t.Type == "Punctuator" && t.Value == operator }))
		if barBarOperator == nil {
			panic(linter.TypeError("Expected to find a operator token for " + node.Type() + "."))
		}
		fix := func(f *linter.RuleFixer) []linter.Fix {
			var fixes []linter.Fix
			if isLogicalOrOperator(node.GetParent()) {
				// && and ?? cannot be mixed without parentheses (a && b ?? c).
				if l, ok := left.(*ast.LogicalExpression); ok && !isLogicalOrOperator(l.Left) {
					fixes = append(fixes, f.InsertTextBefore(l.Right, "("))
				} else {
					fixes = append(fixes, f.InsertTextBefore(left, "("))
				}
				fixes = append(fixes, f.InsertTextAfter(right, ")"))
			}
			return append(fixes, f.ReplaceText(barBarOperator, strings.Replace(operator, "||", "??", 1)))
		}
		ctx.Report(linter.ReportDescriptor{
			Node:      barBarOperator,
			MessageID: "preferNullishOverOr",
			Data:      map[string]any{"description": description, "equals": equals},
			Suggest:   []linter.SuggestionDescriptor{{MessageID: "suggestNullish", Data: map[string]any{"equals": equals}, Fix: fix}},
		})
	}
	// getNullishCoalescingParams returns the left operand of the ?? that
	// replaces node, or nil when node cannot be replaced.
	getNullishCoalescingParams := func(node, test, nonNullishNode ast.Node, nodesInsideTestExpression []ast.Node, operator string) ast.Node {
		var nullishCoalescingLeftNode ast.Node
		hasTruthinessCheck := false
		hasNullCheckWithoutTruthinessCheck := false
		hasUndefinedCheckWithoutTruthinessCheck := false
		if len(nodesInsideTestExpression) == 0 {
			hasTruthinessCheck = true
			nullishCoalescingLeftNode = test
			if u, ok := test.(*ast.UnaryExpression); ok {
				nullishCoalescingLeftNode = u.Argument
			}
			if !areNodesSimilarMemberAccess(nullishCoalescingLeftNode, nonNullishNode) {
				return nil
			}
		} else {
			// The test may hold only null, undefined and the tested
			// expression.
			for _, testNode := range nodesInsideTestExpression {
				switch {
				case astutils.IsNullLiteral(testNode):
					hasNullCheckWithoutTruthinessCheck = true
				case isUndefinedIdentifier(testNode):
					hasUndefinedCheckWithoutTruthinessCheck = true
				case areNodesSimilarMemberAccess(testNode, nonNullishNode):
					// The first expression of the test is evaluated first
					// and has at least the optional chaining operators that
					// the later ones need (a?.b?.c !== undefined && a.b.c !==
					// null ? a.b.c : 'foo').
					if nullishCoalescingLeftNode == nil {
						nullishCoalescingLeftNode = testNode
					}
				default:
					return nil
				}
			}
		}
		if nullishCoalescingLeftNode == nil {
			return nil
		}
		isFixable := func() bool {
			if hasTruthinessCheck {
				return isTruthinessCheckEligibleForPreferNullish(node, nullishCoalescingLeftNode)
			}
			// Both null and undefined are checked, or neither.
			if hasUndefinedCheckWithoutTruthinessCheck == hasNullCheckWithoutTruthinessCheck {
				return hasUndefinedCheckWithoutTruthinessCheck
			}
			// A loose check of null or undefined checks both.
			if operator == "==" || operator == "!=" {
				return true
			}
			leftType := services.GetTypeAtLocation(nullishCoalescingLeftNode)
			var flags tsapi.TypeFlags
			for _, part := range tu.UnionConstituents(leftType) {
				flags |= part.Flags()
			}
			// A generic type (T, NoInfer<T>, T[K]) may be null or undefined
			// unless its constraint rules that out.
			for _, part := range tu.UnionConstituents(leftType) {
				if !tu.IsTypeFlagSet(part, tsapi.TypeFlagsInstantiable) {
					continue
				}
				constraint := services.Checker().GetBaseConstraintOfType(part)
				if constraint == nil {
					return false
				}
				for _, constraintPart := range tu.UnionConstituents(constraint) {
					flags |= constraintPart.Flags()
				}
			}
			if flags&(tsapi.TypeFlagsAny|tsapi.TypeFlagsUnknown) != 0 {
				return false
			}
			hasNullType := flags&tsapi.TypeFlagsNull != 0
			// A check of undefined suffices when the type has no null.
			if hasUndefinedCheckWithoutTruthinessCheck && !hasNullType {
				return true
			}
			// A check of null suffices when the type has no undefined.
			hasUndefinedType := flags&tsapi.TypeFlagsUndefined != 0
			return hasNullCheckWithoutTruthinessCheck && !hasUndefinedType
		}()
		if !isFixable {
			return nil
		}
		return nullishCoalescingLeftNode
	}

	return linter.Listeners{
		`AssignmentExpression[operator = "||="]`: func(n ast.Node) {
			checkAndFixWithPreferNullishOverOr(n, "assignment", "=")
		},
		"ConditionalExpression": func(n ast.Node) {
			if options.IgnoreTernaryTests {
				return
			}
			node := n.(*ast.ConditionalExpression)
			operator, ok, nodesInsideTestExpression := getOperatorAndNodesInsideTestExpression(node.Test)
			if !ok {
				return
			}
			nonNullishBranch, nullishBranch := getBranchNodes(node, operator)
			leftNode := getNullishCoalescingParams(node, node.Test, nonNullishBranch, nodesInsideTestExpression, operator)
			if leftNode == nil {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "preferNullishOverTernary",
				Data:      map[string]any{"equals": ""},
				Suggest: []linter.SuggestionDescriptor{{
					MessageID: "suggestNullish",
					Data:      map[string]any{"equals": ""},
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						nullishBranchText := tsutil.GetTextWithParentheses(sc, nullishBranch)
						rightOperandReplacement := nullishBranchText
						if !tsutil.IsParenthesized(nullishBranch, sc) && tsutil.GetOperatorPrecedenceForNode(nullishBranch) <= tsutil.PrecedenceCoalesce {
							rightOperandReplacement = "(" + nullishBranchText + ")"
						}
						return linter.Fixes(f.ReplaceText(node, tsutil.GetTextWithParentheses(sc, leftNode)+" ?? "+rightOperandReplacement))
					},
				}},
			})
		},
		"IfStatement": func(n ast.Node) {
			node := n.(*ast.IfStatement)
			if options.IgnoreIfStatements || node.Alternate != nil {
				return
			}
			var expression ast.Node
			switch consequent := node.Consequent.(type) {
			case *ast.BlockStatement:
				if len(consequent.Body) == 1 {
					if statement, ok := consequent.Body[0].(*ast.ExpressionStatement); ok {
						expression = statement.Expression
					}
				}
			case *ast.ExpressionStatement:
				expression = consequent.Expression
			}
			assignment, ok := expression.(*ast.AssignmentExpression)
			if !ok || !isMemberAccessLike(assignment.Left) {
				return
			}
			operator, ok, nodesInsideTestExpression := getOperatorAndNodesInsideTestExpression(node.Test)
			if !ok || !slices.Contains([]string{"!", "==", "==="}, operator) {
				return
			}
			leftNode := getNullishCoalescingParams(node, node.Test, assignment.Left, nodesInsideTestExpression, operator)
			if leftNode == nil {
				return
			}
			_, isBlock := node.Consequent.(*ast.BlockStatement)
			separator := " "
			if isBlock {
				separator = "\n"
			}
			commentsBefore := formatComments(sc.GetCommentsBefore(assignment), separator)
			commentsAfter := ""
			if isBlock {
				commentsAfter = formatComments(sc.GetCommentsAfter(assignment.Parent), "\n")
			}
			right := assignment.Right
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "preferNullishOverAssignment",
				Data:      map[string]any{"equals": "="},
				Suggest: []linter.SuggestionDescriptor{{
					MessageID: "suggestNullish",
					Data:      map[string]any{"equals": "="},
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						var fixes []linter.Fix
						if commentsBefore != "" {
							fixes = append(fixes, f.InsertTextBefore(node, commentsBefore))
						}
						fixes = append(fixes, f.ReplaceText(node, tsutil.GetTextWithParentheses(sc, assignment.Left)+" ??= "+tsutil.GetTextWithParentheses(sc, right)+";"))
						if commentsAfter != "" {
							fixes = append(fixes, f.InsertTextAfter(node, " "+commentsAfter[:len(commentsAfter)-1]))
						}
						return fixes
					},
				}},
			})
		},
		`LogicalExpression[operator = "||"]`: func(n ast.Node) {
			checkAndFixWithPreferNullishOverOr(n, "or", "")
		},
	}
}
