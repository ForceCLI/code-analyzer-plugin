package tseslint

import (
	"math"
	"math/big"
	"slices"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-unnecessary-condition", noUnnecessaryCondition) }

type noUnnecessaryConditionOptions struct {
	AllowConstantLoopConditions                            any  `json:"allowConstantLoopConditions"`
	AllowRuleToRunWithoutStrictNullChecksIKnowWhatIAmDoing bool `json:"allowRuleToRunWithoutStrictNullChecksIKnowWhatIAmDoing"`
	CheckTypePredicates                                    bool `json:"checkTypePredicates"`
}

const nullishFlag = tsapi.TypeFlagsUndefined | tsapi.TypeFlagsNull

func isNullishType(t *tsapi.Type) bool {
	return tu.HasTypeFlags(t, nullishFlag)
}

func isAlwaysNullish(t *tsapi.Type) bool {
	for _, part := range tu.UnionConstituents(t) {
		if !isNullishType(part) {
			return false
		}
	}
	return true
}

// isPossiblyNullish differs from tu.IsNullableType in that any and
// unknown do not count as nullable.
func isPossiblyNullish(t *tsapi.Type) bool {
	return slices.ContainsFunc(tu.UnionConstituents(t), func(part *tsapi.Type) bool {
		return isNullishType(part) || tu.IsTypeFlagSet(part, tsapi.TypeFlagsVoid)
	})
}

// isPossiblyNonNullish reports whether a constituent of the type is
// neither nullish nor void; any and unknown count as non-nullish.
func isPossiblyNonNullish(t *tsapi.Type) bool {
	return slices.ContainsFunc(tu.UnionConstituents(t), func(part *tsapi.Type) bool {
		return !isNullishType(part) && !tu.IsTypeFlagSet(part, tsapi.TypeFlagsVoid)
	})
}

// isOnlyUsedForTruthiness reports whether the value of an expression is
// only tested for truthiness: the test of a condition or loop, the left
// operand of && (or a logical expression whose value is), or the operand
// of !.
func isOnlyUsedForTruthiness(node ast.Node) bool {
	switch parent := node.GetParent().(type) {
	case *ast.ConditionalExpression:
		return parent.Test == node
	case *ast.DoWhileStatement:
		return parent.Test == node
	case *ast.ForStatement:
		return parent.Test == node
	case *ast.IfStatement:
		return parent.Test == node
	case *ast.WhileStatement:
		return parent.Test == node
	case *ast.LogicalExpression:
		return parent.Operator == "&&" && parent.Left == node || isOnlyUsedForTruthiness(parent)
	case *ast.UnaryExpression:
		return parent.Operator == "!"
	}
	return false
}

// toStaticValue returns the value of a boolean, undefined, null, string,
// number or bigint literal type: a bool, jsvalue.Undefined, nil, a
// string, a float64 or a *big.Int.
func toStaticValue(t *tsapi.Type) (any, bool) {
	if tu.IsBooleanLiteralType(t) {
		return tu.IsTrueLiteralType(t), true
	}
	if t.Flags() == tsapi.TypeFlagsUndefined {
		return jsvalue.Undefined, true
	}
	if t.Flags() == tsapi.TypeFlagsNull {
		return nil, true
	}
	if tu.IsLiteral(t) {
		return tu.LiteralValue(t), true
	}
	return nil, false
}

// jsToNumeric is JavaScript's ToNumeric of the values of toStaticValue:
// a float64 or a *big.Int.
func jsToNumeric(v any) any {
	switch x := v.(type) {
	case *big.Int, float64:
		return x
	case bool:
		if x {
			return 1.0
		}
		return 0.0
	case nil:
		return 0.0
	case string:
		return jsvalue.StringToNumber(x)
	}
	return math.NaN()
}

// jsStringToBigInt is JavaScript's StringToBigInt, or nil when the string
// is not an integer: decimal digits with an optional sign, or the digits
// of a 0x, 0o or 0b literal without a sign.
func jsStringToBigInt(s string) *big.Int {
	s = jsvalue.Trim(s)
	if s == "" {
		return new(big.Int)
	}
	base, digits := 10, s
	if len(s) > 2 && s[0] == '0' {
		switch s[1] {
		case 'x', 'X':
			base, digits = 16, s[2:]
		case 'o', 'O':
			base, digits = 8, s[2:]
		case 'b', 'B':
			base, digits = 2, s[2:]
		}
	}
	if base != 10 && (digits[0] == '+' || digits[0] == '-') {
		return nil
	}
	// With a base other than 0, SetString takes one sign and no
	// underscores.
	n, ok := new(big.Int).SetString(digits, base)
	if !ok {
		return nil
	}
	return n
}

// compareNumeric compares two numeric values; ok is false when one is
// NaN.
func compareNumeric(a, b any) (int, bool) {
	af, aFloat := a.(float64)
	bf, bFloat := b.(float64)
	if (aFloat && math.IsNaN(af)) || (bFloat && math.IsNaN(bf)) {
		return 0, false
	}
	if aFloat && bFloat {
		switch {
		case af < bf:
			return -1, true
		case af > bf:
			return 1, true
		}
		return 0, true
	}
	toFloat := func(v any) *big.Float {
		switch x := v.(type) {
		case float64:
			return new(big.Float).SetFloat64(x)
		case *big.Int:
			return new(big.Float).SetInt(x)
		}
		return nil
	}
	if aFloat && math.IsInf(af, 0) {
		return int(math.Copysign(1, af)), true
	}
	if bFloat && math.IsInf(bf, 0) {
		return -int(math.Copysign(1, bf)), true
	}
	return toFloat(a).Cmp(toFloat(b)), true
}

// jsLess is JavaScript's abstract relational comparison a < b of the
// values of toStaticValue; defined is false when the result is
// undefined, which makes every relational operator give false.
func jsLess(a, b any) (less, defined bool) {
	as, aString := a.(string)
	bs, bString := b.(string)
	if aString && bString {
		return jsvalue.CompareUTF16(as, bs) < 0, true
	}
	if _, ok := a.(*big.Int); ok && bString {
		n := jsStringToBigInt(bs)
		if n == nil {
			return false, false
		}
		return a.(*big.Int).Cmp(n) < 0, true
	}
	if _, ok := b.(*big.Int); ok && aString {
		n := jsStringToBigInt(as)
		if n == nil {
			return false, false
		}
		return n.Cmp(b.(*big.Int)) < 0, true
	}
	c, ok := compareNumeric(jsToNumeric(a), jsToNumeric(b))
	return c < 0, ok
}

func jsStrictEqual(a, b any) bool {
	switch x := a.(type) {
	case *big.Int:
		y, ok := b.(*big.Int)
		return ok && x.Cmp(y) == 0
	case float64:
		y, ok := b.(float64)
		return ok && x == y
	}
	return a == b
}

// jsLooseEqual is JavaScript's IsLooselyEqual of the values of
// toStaticValue.
func jsLooseEqual(a, b any) bool {
	nullish := func(v any) bool { return v == nil || v == jsvalue.Undefined }
	if nullish(a) || nullish(b) {
		return nullish(a) && nullish(b)
	}
	switch x := a.(type) {
	case bool:
		return jsLooseEqual(jsToNumeric(x), b)
	case string:
		switch y := b.(type) {
		case string:
			return x == y
		case *big.Int:
			n := jsStringToBigInt(x)
			return n != nil && n.Cmp(y) == 0
		}
	}
	switch y := b.(type) {
	case bool:
		return jsLooseEqual(a, jsToNumeric(y))
	case string:
		if n, ok := a.(*big.Int); ok {
			m := jsStringToBigInt(y)
			return m != nil && n.Cmp(m) == 0
		}
	}
	c, ok := compareNumeric(jsToNumeric(a), jsToNumeric(b))
	return ok && c == 0
}

// literalComparison evaluates a comparison of two literal values as
// JavaScript does.
func literalComparison(left any, operator string, right any) bool {
	switch operator {
	case "!=":
		return !jsLooseEqual(left, right)
	case "!==":
		return !jsStrictEqual(left, right)
	case "<":
		less, defined := jsLess(left, right)
		return defined && less
	case "<=":
		less, defined := jsLess(right, left)
		return defined && !less
	case "==":
		return jsLooseEqual(left, right)
	case "===":
		return jsStrictEqual(left, right)
	case ">":
		less, defined := jsLess(right, left)
		return defined && less
	case ">=":
		less, defined := jsLess(left, right)
		return defined && !less
	}
	return false
}

var boolOperators = map[string]bool{"<": true, ">": true, "<=": true, ">=": true, "==": true, "===": true, "!=": true, "!==": true}

// noUnnecessaryCondition ports no-unnecessary-condition.
func noUnnecessaryCondition(ctx *linter.RuleContext) linter.Listeners {
	var options noUnnecessaryConditionOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	services := tu.GetParserServices(ctx)
	sc := ctx.SourceCode
	compilerOptions := services.Program.CompilerOptions()
	isStrictNullChecks := tu.IsStrictCompilerOptionEnabled(compilerOptions, "strictNullChecks")
	isNoUncheckedIndexedAccess := compilerOptions.NoUncheckedIndexedAccess == tsapi.TSTrue
	allowConstantLoopConditions := options.AllowConstantLoopConditions
	switch allowConstantLoopConditions {
	case true:
		allowConstantLoopConditions = "always"
	case false:
		allowConstantLoopConditions = "never"
	}
	if !isStrictNullChecks && !options.AllowRuleToRunWithoutStrictNullChecksIKnowWhatIAmDoing {
		reportNoStrictNullChecks(ctx)
	}
	checker := func() *tsapi.Checker { return services.Checker() }
	constrainedType := func(node ast.Node) *tsapi.Type { return tu.GetConstrainedTypeAtLocation(services, node) }

	nodeIsArrayType := func(node ast.Node) bool {
		return slices.ContainsFunc(tu.UnionConstituents(constrainedType(node)), checker().IsArrayType)
	}
	nodeIsTupleType := func(node ast.Node) bool {
		return slices.ContainsFunc(tu.UnionConstituents(constrainedType(node)), tsapi.IsTupleType)
	}
	isArrayIndexExpression := func(node ast.Node) bool {
		member, ok := node.(*ast.MemberExpression)
		if !ok || !member.Computed {
			return false
		}
		if nodeIsArrayType(member.Object) {
			return true
		}
		// A literal index into a tuple has a sound type.
		_, literal := member.Property.(*ast.Literal)
		return nodeIsTupleType(member.Object) && !literal
	}
	// isConditionalAlwaysNecessary reports whether a type involves any,
	// unknown or a naked type variable.
	isConditionalAlwaysNecessary := func(t *tsapi.Type) bool {
		return slices.ContainsFunc(tu.UnionConstituents(t), func(part *tsapi.Type) bool {
			return tu.IsTypeAnyType(part) || tu.IsTypeUnknownType(part) || tu.IsTypeFlagSet(part, tsapi.TypeFlagsTypeVariable|tsapi.TypeFlagsConditional)
		})
	}
	var isNullablePropertyType func(objType, propertyType *tsapi.Type) bool
	isNullablePropertyType = func(objType, propertyType *tsapi.Type) bool {
		if propertyType.Flags()&tsapi.TypeFlagsUnion != 0 {
			return slices.ContainsFunc(propertyType.Types(), func(t *tsapi.Type) bool { return isNullablePropertyType(objType, t) })
		}
		if propertyType.Flags()&(tsapi.TypeFlagsNumberLiteral|tsapi.TypeFlagsStringLiteral) != 0 {
			name := jsvalue.ToString(tu.LiteralValue(propertyType))
			if propType := tu.GetTypeOfPropertyOfName(checker(), objType, name); propType != nil {
				return tu.IsNullableType(propType)
			}
		}
		typeName := tu.GetTypeName(checker(), propertyType)
		return slices.ContainsFunc(checker().GetIndexInfosOfType(objType), func(info *tsapi.IndexInfo) bool {
			return tu.GetTypeName(checker(), info.KeyType()) == typeName
		})
	}
	isNullableMemberExpression := func(node *ast.MemberExpression) bool {
		objectType := services.GetTypeAtLocation(node.Object)
		if node.Computed {
			return isNullablePropertyType(objectType, services.GetTypeAtLocation(node.Property))
		}
		// The text of the property gives the name of a private property
		// (this.#prop).
		propertyName := sc.GetText(node.Property)
		for _, prop := range checker().GetPropertiesOfType(objectType) {
			if tu.SymbolName(prop) == propertyName {
				return prop.Flags&tsapi.SymbolFlagsOptional != 0
			}
		}
		return false
	}

	// checkNode reports a condition whose type is always truthy or always
	// falsy.
	var checkNode func(expression ast.Node, isUnaryNotArgument bool, node ast.Node)
	checkNode = func(expression ast.Node, isUnaryNotArgument bool, node ast.Node) {
		if node == nil {
			node = expression
		}
		if u, ok := expression.(*ast.UnaryExpression); ok && u.Operator == "!" {
			checkNode(u.Argument, !isUnaryNotArgument, node)
			return
		}
		// The types of array index signatures do not include out of bounds
		// accesses.
		if !isNoUncheckedIndexedAccess && isArrayIndexExpression(expression) {
			return
		}
		// The left side of a logical expression is checked by its listener,
		// and the right side only when the expression's value is used for
		// its truthiness; nullish coalescing is checked as a whole, since
		// `nullBool ?? true` often has a constant right side on purpose.
		if l, ok := expression.(*ast.LogicalExpression); ok && l.Operator != "??" {
			if isOnlyUsedForTruthiness(l) {
				checkNode(l.Right, false, nil)
			}
			return
		}
		t := constrainedType(expression)
		if isConditionalAlwaysNecessary(t) {
			return
		}
		messageID := ""
		switch {
		case tu.IsTypeFlagSet(t, tsapi.TypeFlagsNever):
			messageID = "never"
		case !tu.IsPossiblyTruthy(t):
			messageID = "alwaysFalsy"
			if isUnaryNotArgument {
				messageID = "alwaysTruthy"
			}
		case !tu.IsPossiblyFalsy(t):
			messageID = "alwaysTruthy"
			if isUnaryNotArgument {
				messageID = "alwaysFalsy"
			}
		}
		if messageID != "" {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID})
		}
	}
	// optionChainContainsOptionArrayIndex reports whether an optional
	// part of a chain indexes an array; the index makes the types of the
	// rest of the chain unsound.
	var optionChainContainsOptionArrayIndex func(node ast.Node) bool
	optionChainContainsOptionArrayIndex = func(node ast.Node) bool {
		var lhs ast.Node
		optional := false
		switch n := node.(type) {
		case *ast.CallExpression:
			lhs, optional = n.Callee, n.Optional
		case *ast.MemberExpression:
			lhs, optional = n.Object, n.Optional
		default:
			// Upstream reads node.object, which a node of another type
			// does not have.
			return false
		}
		if optional && isArrayIndexExpression(lhs) {
			return true
		}
		switch lhs.(type) {
		case *ast.MemberExpression, *ast.CallExpression:
			return optionChainContainsOptionArrayIndex(lhs)
		}
		return false
	}
	// getComputedMemberPropertyTypes is the types of the properties that a
	// computed member access with literal keys reads, or false when a key
	// is not a string or number literal or names no property.
	getComputedMemberPropertyTypes := func(node *ast.MemberExpression) ([]*tsapi.Type, bool) {
		if !node.Computed {
			return nil, false
		}
		objectType := constrainedType(node.Object)
		var propertyTypes []*tsapi.Type
		for _, keyType := range tu.UnionConstituents(constrainedType(node.Property)) {
			if keyType.Flags()&(tsapi.TypeFlagsStringLiteral|tsapi.TypeFlagsNumberLiteral) == 0 {
				return nil, false
			}
			selected := tu.GetTypeOfPropertyOfName(checker(), objectType, jsvalue.ToString(tu.LiteralValue(keyType)))
			if selected == nil {
				return nil, false
			}
			propertyTypes = append(propertyTypes, selected)
		}
		return propertyTypes, true
	}
	// hasPossiblyNonNullishComputedMemberProperty reports whether a
	// computed member access reads a property that may be other than
	// nullish (obj[key] with key 'a' | 'b' where one of them is not
	// nullish), which the type of the access as a whole does not show.
	hasPossiblyNonNullishComputedMemberProperty := func(node ast.Node) bool {
		member, ok := node.(*ast.MemberExpression)
		if !ok {
			return false
		}
		propertyTypes, ok := getComputedMemberPropertyTypes(member)
		return ok && slices.ContainsFunc(propertyTypes, isPossiblyNonNullish)
	}
	checkNodeForNullish := func(node ast.Node) {
		t := constrainedType(node)
		// any, unknown and naked type parameters make the condition
		// necessary.
		if tu.IsTypeFlagSet(t, tsapi.TypeFlagsAny|tsapi.TypeFlagsUnknown|tsapi.TypeFlagsTypeParameter|tsapi.TypeFlagsTypeVariable|tsapi.TypeFlagsConditional) {
			return
		}
		messageID := ""
		member, isMember := node.(*ast.MemberExpression)
		switch {
		case tu.IsTypeFlagSet(t, tsapi.TypeFlagsNever):
			messageID = "never"
		case !isPossiblyNullish(t) && !(isMember && isNullableMemberExpression(member)):
			chainIndexesArray := false
			if chain, ok := node.(*ast.ChainExpression); ok {
				if _, nonNull := chain.Expression.(*ast.TSNonNullExpression); !nonNull {
					chainIndexesArray = optionChainContainsOptionArrayIndex(chain.Expression)
				}
			}
			if isNoUncheckedIndexedAccess || (!isArrayIndexExpression(node) && !chainIndexesArray) {
				messageID = "neverNullish"
			}
		case isAlwaysNullish(t) && !hasPossiblyNonNullishComputedMemberProperty(node):
			messageID = "alwaysNullish"
		}
		if messageID != "" {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID})
		}
	}
	// checkIfBoolExpressionIsNecessaryConditional reports a comparison of
	// two literal types, and a comparison with null or undefined of a type
	// that does not overlap with them (TypeScript issue 37160).
	checkIfBoolExpressionIsNecessaryConditional := func(node, left, right ast.Node, operator string) {
		leftType := constrainedType(left)
		rightType := constrainedType(right)
		leftValue, leftOK := toStaticValue(leftType)
		rightValue, rightOK := toStaticValue(rightType)
		if leftOK && rightOK {
			trueOrFalse := "false"
			if literalComparison(leftValue, operator, rightValue) {
				trueOrFalse = "true"
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "comparisonBetweenLiteralTypes",
				Data: map[string]any{
					"left":        checker().TypeToString(leftType),
					"operator":    operator,
					"right":       checker().TypeToString(rightType),
					"trueOrFalse": trueOrFalse,
				},
			})
			return
		}
		if !isStrictNullChecks {
			return
		}
		const undefinedFlag, nullFlag, voidFlag = tsapi.TypeFlagsUndefined, tsapi.TypeFlagsNull, tsapi.TypeFlagsVoid
		isComparable := func(t *tsapi.Type, flag tsapi.TypeFlags) bool {
			// any, unknown and naked type parameters are comparable.
			flag |= tsapi.TypeFlagsAny | tsapi.TypeFlagsUnknown | tsapi.TypeFlagsTypeParameter | tsapi.TypeFlagsTypeVariable | tsapi.TypeFlagsConditional
			// A loose comparison with a nullish value is allowed.
			if operator == "==" || operator == "!=" {
				flag |= nullFlag | undefinedFlag | voidFlag
			}
			return tu.IsTypeFlagSet(t, flag)
		}
		if (leftType.Flags() == undefinedFlag && !isComparable(rightType, undefinedFlag|voidFlag)) ||
			(rightType.Flags() == undefinedFlag && !isComparable(leftType, undefinedFlag|voidFlag)) ||
			(leftType.Flags() == nullFlag && !isComparable(rightType, nullFlag)) ||
			(rightType.Flags() == nullFlag && !isComparable(leftType, nullFlag)) {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "noOverlapBooleanExpression"})
		}
	}
	checkIfLoopIsNecessaryConditional := func(test ast.Node) {
		if test == nil {
			return
		}
		if allowConstantLoopConditions == "only-allowed-literals" {
			if lit, ok := test.(*ast.Literal); ok {
				switch v := lit.Value.(type) {
				case bool:
					return
				case float64:
					if v == 0 || v == 1 {
						return
					}
				}
			}
		}
		if allowConstantLoopConditions == "always" && tu.IsTrueLiteralType(constrainedType(test)) {
			return
		}
		checkNode(test, false, nil)
	}
	checkCallExpression := func(node *ast.CallExpression) {
		if options.CheckTypePredicates {
			if argument := tu.FindTruthinessAssertedArgument(services, node); argument != nil {
				checkNode(argument, false, nil)
			}
			if guard := tu.FindTypeGuardAssertedArgument(services, node); guard != nil {
				typeOfArgument := constrainedType(guard.Argument)
				// A guard of any is a meaningful runtime check. The types
				// must be mutually assignable, or the predicate's type a
				// union of which the argument's type is a subtype; a
				// structural subtype whose extra members are optional in
				// the predicate's type is not reported.
				if !tu.HasTypeFlags(typeOfArgument, tsapi.TypeFlagsAny|tsapi.TypeFlagsUnknown) &&
					checker().IsTypeAssignableTo(typeOfArgument, guard.Type) &&
					(checker().IsTypeAssignableTo(guard.Type, typeOfArgument) || guard.Type.Flags()&tsapi.TypeFlagsUnion != 0) {
					kind := "type guard"
					if guard.Asserts {
						kind = "assertion function"
					}
					ctx.Report(linter.ReportDescriptor{
						Node:      guard.Argument,
						MessageID: "typeGuardAlreadyIsType",
						Data:      map[string]any{"typeGuardOrAssertionFunction": kind},
					})
				}
			}
		}
		if !tu.IsArrayMethodCallWithPredicate(sc, services, node) || len(node.Arguments) == 0 {
			return
		}
		callback := node.Arguments[0]
		var body ast.Node
		switch fn := callback.(type) {
		case *ast.ArrowFunctionExpression:
			body = fn.Body
		case *ast.FunctionExpression:
			body = fn.Body
		}
		if body != nil {
			block, ok := body.(*ast.BlockStatement)
			if !ok {
				checkNode(body, false, nil)
				return
			}
			if len(block.Body) == 1 {
				if ret, ok := block.Body[0].(*ast.ReturnStatement); ok && ret.Argument != nil {
					checkNode(ret.Argument, false, nil)
					return
				}
			}
		}
		var returnTypes []*tsapi.Type
		for _, signature := range tu.GetCallSignaturesOfType(checker(), constrainedType(callback)) {
			returnTypes = append(returnTypes, checker().GetReturnTypeOfSignature(signature))
		}
		if len(returnTypes) == 0 {
			// Not a callable function, such as any.
			return
		}
		hasFalsyReturnTypes, hasTruthyReturnTypes := false, false
		for _, t := range returnTypes {
			constraintType, _ := tu.GetConstraintInfo(checker(), t)
			if constraintType == nil || tu.IsTypeAnyType(constraintType) || tu.IsTypeUnknownType(constraintType) {
				return
			}
			if tu.IsPossiblyFalsy(constraintType) {
				hasFalsyReturnTypes = true
			}
			if tu.IsPossiblyTruthy(constraintType) {
				hasTruthyReturnTypes = true
			}
			if hasFalsyReturnTypes && hasTruthyReturnTypes {
				return
			}
		}
		if !hasFalsyReturnTypes {
			ctx.Report(linter.ReportDescriptor{Node: callback, MessageID: "alwaysTruthyFunc"})
			return
		}
		if !hasTruthyReturnTypes {
			ctx.Report(linter.ReportDescriptor{Node: callback, MessageID: "alwaysFalsyFunc"})
		}
	}
	// isMemberExpressionNullableOriginFromObject reports whether a member
	// expression is nullable only because its object is, whatever the
	// property's type (foo?.bar with foo: { bar: { baz: string } } | null).
	isMemberExpressionNullableOriginFromObject := func(node *ast.MemberExpression) bool {
		prevType := constrainedType(node.Object)
		property, isIdentifier := node.Property.(*ast.Identifier)
		if prevType.Flags()&tsapi.TypeFlagsUnion == 0 || !isIdentifier {
			return false
		}
		isOwnNullable := slices.ContainsFunc(prevType.Types(), func(t *tsapi.Type) bool {
			if node.Computed {
				return isNullablePropertyType(t, constrainedType(node.Property))
			}
			if propType := tu.GetTypeOfPropertyOfName(checker(), t, property.Name); propType != nil {
				return tu.IsNullableType(propType)
			}
			return slices.ContainsFunc(checker().GetIndexInfosOfType(t), func(info *tsapi.IndexInfo) bool {
				return tu.GetTypeName(checker(), info.KeyType()) == "string" && (isNoUncheckedIndexedAccess || tu.IsNullableType(info.ValueType()))
			})
		})
		return !isOwnNullable && tu.IsNullableType(prevType)
	}
	isCallExpressionNullableOriginFromCallee := func(node *ast.CallExpression) bool {
		prevType := constrainedType(node.Callee)
		if prevType.Flags()&tsapi.TypeFlagsUnion == 0 {
			return false
		}
		isOwnNullable := slices.ContainsFunc(prevType.Types(), func(t *tsapi.Type) bool {
			return slices.ContainsFunc(checker().GetCallSignatures(t), func(signature *tsapi.Signature) bool {
				return tu.IsNullableType(checker().GetReturnTypeOfSignature(signature))
			})
		})
		return !isOwnNullable && tu.IsNullableType(prevType)
	}
	isOptionableExpression := func(node ast.Node) bool {
		t := constrainedType(node)
		isOwnNullable := true
		switch n := node.(type) {
		case *ast.MemberExpression:
			isOwnNullable = !isMemberExpressionNullableOriginFromObject(n)
		case *ast.CallExpression:
			isOwnNullable = !isCallExpressionNullableOriginFromCallee(n)
		}
		return isConditionalAlwaysNecessary(t) || (isOwnNullable && tu.IsNullableType(t))
	}
	checkOptionalChain := func(node, nodeToCheck ast.Node, optional bool, fix string) {
		// Only an optional step of the chain is checked, not the steps
		// after it.
		if !optional {
			return
		}
		if !isNoUncheckedIndexedAccess && optionChainContainsOptionArrayIndex(node) {
			return
		}
		if isOptionableExpression(nodeToCheck) {
			return
		}
		questionDot := sc.GetTokenAfter(nodeToCheck, linter.Filter(func(t *linter.Token) bool { return t.Type == "Punctuator" && t.Value == "?." }))
		if questionDot == nil {
			panic(linter.TypeError("Expected to find a operator token for " + node.Type() + "."))
		}
		ctx.Report(linter.ReportDescriptor{
			Loc:       linter.LocOf(questionDot.Loc),
			Node:      node,
			MessageID: "neverOptionalChain",
			Suggest: []linter.SuggestionDescriptor{{
				MessageID: "suggestRemoveOptionalChain",
				Fix:       func(f *linter.RuleFixer) []linter.Fix { return linter.Fixes(f.ReplaceText(questionDot, fix)) },
			}},
		})
	}

	return linter.Listeners{
		"AssignmentExpression": func(n ast.Node) {
			// a ||= b is a || (a = b).
			node := n.(*ast.AssignmentExpression)
			switch node.Operator {
			case "&&=", "||=":
				checkNode(node.Left, false, nil)
			case "??=":
				checkNodeForNullish(node.Left)
			}
		},
		"BinaryExpression": func(n ast.Node) {
			node := n.(*ast.BinaryExpression)
			if boolOperators[node.Operator] {
				checkIfBoolExpressionIsNecessaryConditional(node, node.Left, node.Right, node.Operator)
			}
		},
		"CallExpression": func(n ast.Node) { checkCallExpression(n.(*ast.CallExpression)) },
		"CallExpression[optional = true]": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			checkOptionalChain(node, node.Callee, node.Optional, "")
		},
		"ConditionalExpression": func(n ast.Node) { checkNode(n.(*ast.ConditionalExpression).Test, false, nil) },
		"DoWhileStatement":      func(n ast.Node) { checkIfLoopIsNecessaryConditional(n.(*ast.DoWhileStatement).Test) },
		"ForStatement":          func(n ast.Node) { checkIfLoopIsNecessaryConditional(n.(*ast.ForStatement).Test) },
		"IfStatement":           func(n ast.Node) { checkNode(n.(*ast.IfStatement).Test, false, nil) },
		"LogicalExpression": func(n ast.Node) {
			// Only the left side is checked here; the right side may not be
			// a condition, and is checked where the logical expression is
			// used as one.
			node := n.(*ast.LogicalExpression)
			if node.Operator == "??" {
				checkNodeForNullish(node.Left)
				return
			}
			checkNode(node.Left, false, nil)
		},
		"MemberExpression[optional = true]": func(n ast.Node) {
			node := n.(*ast.MemberExpression)
			fix := "."
			if node.Computed {
				fix = ""
			}
			checkOptionalChain(node, node.Object, node.Optional, fix)
		},
		"SwitchCase": func(n ast.Node) {
			// Only case clauses are checked, not default.
			node := n.(*ast.SwitchCase)
			if node.Test != nil {
				checkIfBoolExpressionIsNecessaryConditional(node.Test, node.Parent.(*ast.SwitchStatement).Discriminant, node.Test, "===")
			}
		},
		"WhileStatement": func(n ast.Node) { checkIfLoopIsNecessaryConditional(n.(*ast.WhileStatement).Test) },
	}
}
