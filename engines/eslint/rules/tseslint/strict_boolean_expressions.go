package tseslint

import (
	"slices"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("strict-boolean-expressions", strictBooleanExpressions) }

type strictBooleanExpressionsOptions struct {
	AllowAny                                               bool `json:"allowAny"`
	AllowNullableBoolean                                   bool `json:"allowNullableBoolean"`
	AllowNullableEnum                                      bool `json:"allowNullableEnum"`
	AllowNullableNumber                                    bool `json:"allowNullableNumber"`
	AllowNullableObject                                    bool `json:"allowNullableObject"`
	AllowNullableString                                    bool `json:"allowNullableString"`
	AllowNumber                                            bool `json:"allowNumber"`
	AllowRuleToRunWithoutStrictNullChecksIKnowWhatIAmDoing bool `json:"allowRuleToRunWithoutStrictNullChecksIKnowWhatIAmDoing"`
	AllowString                                            bool `json:"allowString"`
}

// variantTypes is the set of the kinds of the constituents of a type
// that strict-boolean-expressions tells apart.
type variantTypes map[string]bool

// is reports whether the set has exactly the given kinds.
func (v variantTypes) is(kinds ...string) bool {
	if len(v) != len(kinds) {
		return false
	}
	for _, k := range kinds {
		if !v[k] {
			return false
		}
	}
	return true
}

func isLogicalNegationExpression(node ast.Node) bool {
	u, ok := node.(*ast.UnaryExpression)
	return ok && u.Operator == "!"
}

// isBrandedBoolean reports whether a type is an intersection with a
// boolean (boolean & { __brand: 'Foo' }).
func isBrandedBoolean(t *tsapi.Type) bool {
	return t.Flags()&tsapi.TypeFlagsIntersection != 0 && slices.ContainsFunc(t.Types(), func(sub *tsapi.Type) bool {
		return tu.HasTypeFlags(sub, tsapi.TypeFlagsBoolean|tsapi.TypeFlagsBooleanLiteral)
	})
}

// strictBooleanExpressions ports strict-boolean-expressions.
func strictBooleanExpressions(ctx *linter.RuleContext) linter.Listeners {
	var options strictBooleanExpressionsOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	services := tu.GetParserServices(ctx)
	sc := ctx.SourceCode
	if !tu.IsStrictCompilerOptionEnabled(services.Program.CompilerOptions(), "strictNullChecks") && !options.AllowRuleToRunWithoutStrictNullChecksIKnowWhatIAmDoing {
		reportNoStrictNullChecks(ctx)
	}
	traversedNodes := map[ast.Node]bool{}

	inspectVariantTypes := func(types []*tsapi.Type) variantTypes {
		variants := variantTypes{}
		has := func(flags tsapi.TypeFlags) []*tsapi.Type {
			var matching []*tsapi.Type
			for _, t := range types {
				if tu.HasTypeFlags(t, flags) {
					matching = append(matching, t)
				}
			}
			return matching
		}
		if len(has(tsapi.TypeFlagsNull|tsapi.TypeFlagsUndefined|tsapi.TypeFlagsVoidLike)) > 0 {
			variants["nullish"] = true
		}
		// A boolean type is the union of true and false, which are two
		// constituents.
		switch booleans := has(tsapi.TypeFlagsBooleanLike); len(booleans) {
		case 1:
			if tu.IsTrueLiteralType(booleans[0]) {
				variants["truthy boolean"] = true
			} else {
				variants["boolean"] = true
			}
		case 2:
			variants["boolean"] = true
		}
		if strings := has(tsapi.TypeFlagsStringLike); len(strings) > 0 {
			truthy := true
			for _, t := range strings {
				if t.Flags()&tsapi.TypeFlagsStringLiteral == 0 || tu.LiteralValue(t) == "" {
					truthy = false
				}
			}
			if truthy {
				variants["truthy string"] = true
			} else {
				variants["string"] = true
			}
		}
		if numbers := has(tsapi.TypeFlagsNumberLike | tsapi.TypeFlagsBigIntLike); len(numbers) > 0 {
			truthy := true
			for _, t := range numbers {
				if t.Flags()&tsapi.TypeFlagsNumberLiteral == 0 || tu.LiteralValue(t) == 0.0 {
					truthy = false
				}
			}
			if truthy {
				variants["truthy number"] = true
			} else {
				variants["number"] = true
			}
		}
		if len(has(tsapi.TypeFlagsEnumLike)) > 0 {
			variants["enum"] = true
		}
		other := tsapi.TypeFlagsNull | tsapi.TypeFlagsUndefined | tsapi.TypeFlagsVoidLike | tsapi.TypeFlagsBooleanLike | tsapi.TypeFlagsStringLike |
			tsapi.TypeFlagsNumberLike | tsapi.TypeFlagsBigIntLike | tsapi.TypeFlagsTypeParameter | tsapi.TypeFlagsAny | tsapi.TypeFlagsUnknown | tsapi.TypeFlagsNever
		if slices.ContainsFunc(types, func(t *tsapi.Type) bool { return !tu.HasTypeFlags(t, other) }) {
			if slices.ContainsFunc(types, isBrandedBoolean) {
				variants["boolean"] = true
			} else {
				variants["object"] = true
			}
		}
		if len(has(tsapi.TypeFlagsTypeParameter|tsapi.TypeFlagsAny|tsapi.TypeFlagsUnknown)) > 0 {
			variants["any"] = true
		}
		if len(has(tsapi.TypeFlagsNever)) > 0 {
			variants["never"] = true
		}
		return variants
	}
	determineReportType := func(types variantTypes) string {
		is := types.is
		unless := func(allowed bool, messageID string) string {
			if allowed {
				return ""
			}
			return messageID
		}
		switch {
		case is("boolean") || is("truthy boolean"), is("never"):
			return ""
		case is("nullish"):
			return "conditionErrorNullish"
		// true and nullish values are always valid boolean expressions.
		case is("nullish", "truthy boolean"):
			return ""
		case is("nullish", "boolean"):
			return unless(options.AllowNullableBoolean, "conditionErrorNullableBoolean")
		// Truthy primitives and nullish values are always valid boolean
		// expressions.
		case (options.AllowNumber && is("nullish", "truthy number")) || (options.AllowString && is("nullish", "truthy string")):
			return ""
		case is("string") || is("truthy string"):
			return unless(options.AllowString, "conditionErrorString")
		case is("nullish", "string"):
			return unless(options.AllowNullableString, "conditionErrorNullableString")
		case is("number") || is("truthy number"):
			return unless(options.AllowNumber, "conditionErrorNumber")
		case is("nullish", "number"):
			return unless(options.AllowNullableNumber, "conditionErrorNullableNumber")
		case is("object"):
			return "conditionErrorObject"
		case is("nullish", "object"):
			return unless(options.AllowNullableObject, "conditionErrorNullableObject")
		case is("nullish", "number", "enum") || is("nullish", "string", "enum") ||
			is("nullish", "truthy number", "enum") || is("nullish", "truthy string", "enum") ||
			// mixed enums
			is("nullish", "truthy number", "truthy string", "enum") || is("nullish", "truthy number", "string", "enum") ||
			is("nullish", "truthy string", "number", "enum") || is("nullish", "number", "string", "enum"):
			return unless(options.AllowNullableEnum, "conditionErrorNullableEnum")
		case is("any"):
			return unless(options.AllowAny, "conditionErrorAny")
		}
		return "conditionErrorOther"
	}
	// wrap is getWrappingFixer of node, or of outer with node inside it.
	wrap := func(outer, node ast.Node, wrapper func(code string) string) func(*linter.RuleFixer) []linter.Fix {
		params := tsutil.WrappingFixer{Node: outer, Wrap: func(codes ...string) string { return wrapper(codes[0]) }}
		if outer != node {
			params.InnerNodes = []ast.Node{node}
		}
		return tsutil.GetWrappingFixer(sc, params)
	}
	suggestion := func(messageID string, outer, node ast.Node, wrapper func(code string) string) linter.SuggestionDescriptor {
		return linter.SuggestionDescriptor{MessageID: messageID, Fix: wrap(outer, node, wrapper)}
	}
	isArrayLengthExpression := func(node ast.Node) bool {
		member, ok := node.(*ast.MemberExpression)
		if !ok || member.Computed {
			return false
		}
		if id, ok := member.Property.(*ast.Identifier); !ok || id.Name != "length" {
			return false
		}
		return tu.IsTypeArrayTypeOrUnionOfArrayTypes(tu.GetConstrainedTypeAtLocation(services, member.Object), services.Checker())
	}
	getSuggestionsForConditionError := func(node ast.Node, conditionError string) []linter.SuggestionDescriptor {
		parent := node.GetParent()
		negated := isLogicalNegationExpression(parent)
		switch conditionError {
		case "conditionErrorAny":
			return []linter.SuggestionDescriptor{
				suggestion("conditionFixCastBoolean", node, node, func(code string) string { return "Boolean(" + code + ")" }),
			}
		case "conditionErrorNullableBoolean":
			if negated {
				return []linter.SuggestionDescriptor{
					suggestion("conditionFixDefaultFalse", node, node, func(code string) string { return code + " ?? false" }),
					suggestion("conditionFixCompareFalse", parent, node, func(code string) string { return code + " === false" }),
				}
			}
			return []linter.SuggestionDescriptor{
				suggestion("conditionFixDefaultFalse", node, node, func(code string) string { return code + " ?? false" }),
				suggestion("conditionFixCompareTrue", node, node, func(code string) string { return code + " === true" }),
			}
		case "conditionErrorNullableEnum":
			if negated {
				return []linter.SuggestionDescriptor{
					suggestion("conditionFixCompareNullish", parent, node, func(code string) string { return code + " == null" }),
				}
			}
			return []linter.SuggestionDescriptor{
				suggestion("conditionFixCompareNullish", node, node, func(code string) string { return code + " != null" }),
			}
		case "conditionErrorNullableNumber":
			if negated {
				return []linter.SuggestionDescriptor{
					suggestion("conditionFixCompareNullish", parent, node, func(code string) string { return code + " == null" }),
					suggestion("conditionFixDefaultZero", node, node, func(code string) string { return code + " ?? 0" }),
					suggestion("conditionFixCastBoolean", parent, node, func(code string) string { return "!Boolean(" + code + ")" }),
				}
			}
			return []linter.SuggestionDescriptor{
				suggestion("conditionFixCompareNullish", node, node, func(code string) string { return code + " != null" }),
				suggestion("conditionFixDefaultZero", node, node, func(code string) string { return code + " ?? 0" }),
				suggestion("conditionFixCastBoolean", node, node, func(code string) string { return "Boolean(" + code + ")" }),
			}
		case "conditionErrorNullableObject":
			if negated {
				return []linter.SuggestionDescriptor{
					suggestion("conditionFixCompareNullish", parent, node, func(code string) string { return code + " == null" }),
				}
			}
			return []linter.SuggestionDescriptor{
				suggestion("conditionFixCompareNullish", node, node, func(code string) string { return code + " != null" }),
			}
		case "conditionErrorNullableString":
			if negated {
				return []linter.SuggestionDescriptor{
					suggestion("conditionFixCompareNullish", parent, node, func(code string) string { return code + " == null" }),
					suggestion("conditionFixDefaultEmptyString", node, node, func(code string) string { return code + ` ?? ""` }),
					suggestion("conditionFixCastBoolean", parent, node, func(code string) string { return "!Boolean(" + code + ")" }),
				}
			}
			return []linter.SuggestionDescriptor{
				suggestion("conditionFixCompareNullish", node, node, func(code string) string { return code + " != null" }),
				suggestion("conditionFixDefaultEmptyString", node, node, func(code string) string { return code + ` ?? ""` }),
				suggestion("conditionFixCastBoolean", node, node, func(code string) string { return "Boolean(" + code + ")" }),
			}
		case "conditionErrorNumber":
			if isArrayLengthExpression(node) {
				if negated {
					return []linter.SuggestionDescriptor{
						suggestion("conditionFixCompareArrayLengthZero", parent, node, func(code string) string { return code + " === 0" }),
					}
				}
				return []linter.SuggestionDescriptor{
					suggestion("conditionFixCompareArrayLengthNonzero", node, node, func(code string) string { return code + " > 0" }),
				}
			}
			if negated {
				return []linter.SuggestionDescriptor{
					suggestion("conditionFixCompareZero", parent, node, func(code string) string { return code + " === 0" }),
					suggestion("conditionFixCompareNaN", parent, node, func(code string) string { return "Number.isNaN(" + code + ")" }),
					suggestion("conditionFixCastBoolean", parent, node, func(code string) string { return "!Boolean(" + code + ")" }),
				}
			}
			return []linter.SuggestionDescriptor{
				suggestion("conditionFixCompareZero", node, node, func(code string) string { return code + " !== 0" }),
				suggestion("conditionFixCompareNaN", node, node, func(code string) string { return "!Number.isNaN(" + code + ")" }),
				suggestion("conditionFixCastBoolean", node, node, func(code string) string { return "Boolean(" + code + ")" }),
			}
		case "conditionErrorString":
			if negated {
				return []linter.SuggestionDescriptor{
					suggestion("conditionFixCompareStringLength", parent, node, func(code string) string { return code + ".length === 0" }),
					suggestion("conditionFixCompareEmptyString", parent, node, func(code string) string { return code + ` === ""` }),
					suggestion("conditionFixCastBoolean", parent, node, func(code string) string { return "!Boolean(" + code + ")" }),
				}
			}
			return []linter.SuggestionDescriptor{
				suggestion("conditionFixCompareStringLength", node, node, func(code string) string { return code + ".length > 0" }),
				suggestion("conditionFixCompareEmptyString", node, node, func(code string) string { return code + ` !== ""` }),
				suggestion("conditionFixCastBoolean", node, node, func(code string) string { return "Boolean(" + code + ")" }),
			}
		}
		return nil
	}
	checkNode := func(node ast.Node) {
		t := tu.GetConstrainedTypeAtLocation(services, node)
		reportType := determineReportType(inspectVariantTypes(tu.UnionConstituents(t)))
		if reportType != "" {
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: reportType,
				Data:      map[string]any{"context": "conditional"},
				Suggest:   getSuggestionsForConditionError(node, reportType),
			})
		}
	}
	var traverseNode func(node ast.Node, isCondition bool)
	// traverseLogicalExpression checks the operands of && and ||: the
	// left is always a condition, and the right only when the logical
	// expression is one; otherwise it is used for its side effects.
	traverseLogicalExpression := func(node *ast.LogicalExpression, isCondition bool) {
		traverseNode(node.Left, true)
		traverseNode(node.Right, isCondition)
	}
	traverseNode = func(node ast.Node, isCondition bool) {
		if traversedNodes[node] {
			return
		}
		traversedNodes[node] = true
		if logical, ok := node.(*ast.LogicalExpression); ok && logical.Operator != "??" {
			traverseLogicalExpression(logical, isCondition)
			return
		}
		if !isCondition {
			return
		}
		checkNode(node)
	}
	traverseTestExpression := func(test ast.Node) {
		if test != nil {
			traverseNode(test, true)
		}
	}
	checkArrayMethodCallPredicate := func(predicateNode ast.Node) {
		isFunctionExpression := false
		var body, returnType ast.Node
		var params []ast.Node
		switch fn := predicateNode.(type) {
		case *ast.ArrowFunctionExpression:
			isFunctionExpression = true
			if fn.Async {
				ctx.Report(linter.ReportDescriptor{Node: predicateNode, MessageID: "predicateCannotBeAsync"})
				return
			}
			body, returnType, params = fn.Body, fn.ReturnType, fn.Params
		case *ast.FunctionExpression:
			isFunctionExpression = true
			if fn.Async {
				ctx.Report(linter.ReportDescriptor{Node: predicateNode, MessageID: "predicateCannotBeAsync"})
				return
			}
			body, returnType, params = fn.Body, fn.ReturnType, fn.Params
		case *ast.FunctionDeclaration:
			isFunctionExpression = true
			if fn.Async {
				ctx.Report(linter.ReportDescriptor{Node: predicateNode, MessageID: "predicateCannotBeAsync"})
				return
			}
			body, returnType, params = fn.Body, fn.ReturnType, fn.Params
		}
		checker := services.Checker()
		var flattenTypes []*tsapi.Type
		for _, signature := range checker.GetCallSignatures(services.GetTypeAtLocation(predicateNode)) {
			t := checker.GetReturnTypeOfSignature(signature)
			if tu.IsTypeParameter(t) {
				if constraint := checker.GetBaseConstraintOfType(t); constraint != nil {
					t = constraint
				}
			}
			for _, part := range tu.UnionConstituents(t) {
				if !slices.Contains(flattenTypes, part) {
					flattenTypes = append(flattenTypes, part)
				}
			}
		}
		reportType := determineReportType(inspectVariantTypes(flattenTypes))
		if reportType == "" {
			return
		}
		var suggestions []linter.SuggestionDescriptor
		if isFunctionExpression {
			if _, block := body.(*ast.BlockStatement); !block {
				suggestions = append(suggestions, getSuggestionsForConditionError(body, reportType)...)
			}
		}
		if isFunctionExpression && returnType == nil {
			suggestions = append(suggestions, linter.SuggestionDescriptor{
				MessageID: "explicitBooleanReturnType",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					if arrow, ok := predicateNode.(*ast.ArrowFunctionExpression); ok && tsutil.IsParenlessArrowFunction(arrow, sc) {
						return linter.Fixes(f.InsertTextBefore(arrow.Params[0], "("), f.InsertTextAfter(arrow.Params[0], "): boolean"))
					}
					closingParen := linter.Filter(func(t *linter.Token) bool { return t.Value == ")" })
					if len(params) == 0 {
						return linter.Fixes(f.InsertTextAfter(sc.GetFirstToken(predicateNode, closingParen), ": boolean"))
					}
					return linter.Fixes(f.InsertTextAfter(sc.GetTokenAfter(params[len(params)-1], closingParen), ": boolean"))
				},
			})
		}
		ctx.Report(linter.ReportDescriptor{
			Node:      predicateNode,
			MessageID: reportType,
			Data:      map[string]any{"context": "array predicate return type"},
			Suggest:   suggestions,
		})
	}

	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			if argument := tu.FindTruthinessAssertedArgument(services, node); argument != nil {
				traverseNode(argument, true)
			}
			if tu.IsArrayMethodCallWithPredicate(sc, services, node) && len(node.Arguments) > 0 {
				checkArrayMethodCallPredicate(node.Arguments[0])
			}
		},
		"ConditionalExpression":             func(n ast.Node) { traverseTestExpression(n.(*ast.ConditionalExpression).Test) },
		"DoWhileStatement":                  func(n ast.Node) { traverseTestExpression(n.(*ast.DoWhileStatement).Test) },
		"ForStatement":                      func(n ast.Node) { traverseTestExpression(n.(*ast.ForStatement).Test) },
		"IfStatement":                       func(n ast.Node) { traverseTestExpression(n.(*ast.IfStatement).Test) },
		`LogicalExpression[operator!="??"]`: func(n ast.Node) { traverseLogicalExpression(n.(*ast.LogicalExpression), false) },
		`UnaryExpression[operator="!"]`:     func(n ast.Node) { traverseNode(n.(*ast.UnaryExpression).Argument, true) },
		"WhileStatement":                    func(n ast.Node) { traverseTestExpression(n.(*ast.WhileStatement).Test) },
	}
}
