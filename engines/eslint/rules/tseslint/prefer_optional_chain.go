package tseslint

import (
	"slices"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/typeinfo"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-optional-chain", preferOptionalChain) }

type preferOptionalChainOptions struct {
	AllowPotentiallyUnsafeFixesThatModifyTheReturnTypeIKnowWhatImDoing bool `json:"allowPotentiallyUnsafeFixesThatModifyTheReturnTypeIKnowWhatImDoing"`
	CheckAny                                                           bool `json:"checkAny"`
	CheckBigInt                                                        bool `json:"checkBigInt"`
	CheckBoolean                                                       bool `json:"checkBoolean"`
	CheckNumber                                                        bool `json:"checkNumber"`
	CheckString                                                        bool `json:"checkString"`
	CheckUnknown                                                       bool `json:"checkUnknown"`
	RequireNullish                                                     bool `json:"requireNullish"`
}

// The kinds of operands of gatherLogicalOperands.
type operandValidity int

const (
	operandValid operandValidity = iota
	operandLast
	operandInvalid
)

type yoda int

const (
	yodaYes yoda = iota
	yodaNo
	yodaUnknown
)

type comparisonValueType int

const (
	comparisonValueNone comparisonValueType = iota
	comparisonValueNull
	comparisonValueUndefined
	comparisonValueUndefinedStringLiteral
)

// nullishComparisonType is the comparison of a valid operand; the
// comparison types of a last operand (Equal, NotEqual, StrictEqual,
// NotStrictEqual) follow them.
type nullishComparisonType int

const (
	nullishNotEqualNullOrUndefined nullishComparisonType = iota
	nullishEqualNullOrUndefined
	nullishNotStrictEqualNull
	nullishStrictEqualNull
	nullishNotStrictEqualUndefined
	nullishStrictEqualUndefined
	nullishNotBoolean
	nullishBoolean
	comparisonNotEqual
	comparisonEqual
	comparisonNotStrictEqual
	comparisonStrictEqual
)

// chainOperand is an operand of gatherLogicalOperands. A last operand
// has a comparison value and a yoda; a valid one has isYoda.
type chainOperand struct {
	validity        operandValidity
	comparedName    ast.Node
	comparisonType  nullishComparisonType
	comparisonValue ast.Node
	isYoda          bool
	yoda            yoda
	node            ast.Node
}

type nodeComparison int

const (
	nodeEqual nodeComparison = iota
	nodeSubset
	nodeInvalid
)

// chainNodeComparer is prefer-optional-chain's compareNodes, with its
// cache of results.
type chainNodeComparer map[[2]ast.Node]nodeComparison

func isNilNode(n ast.Node) bool {
	return n == nil || ast.IsAbsentValue(n)
}

// compare reports whether a is equal to b or a subset of it (a of a.b).
func (c chainNodeComparer) compare(a, b ast.Node) nodeComparison {
	if isNilNode(a) || isNilNode(b) {
		if isNilNode(a) != isNilNode(b) {
			return nodeInvalid
		}
		return nodeEqual
	}
	key := [2]ast.Node{a, b}
	if result, ok := c[key]; ok {
		return result
	}
	result := c.compareUncached(a, b)
	c[key] = result
	return result
}

func (c chainNodeComparer) compareArrays(a, b []ast.Node) nodeComparison {
	if len(a) != len(b) {
		return nodeInvalid
	}
	for i := range a {
		if isNilNode(a[i]) || isNilNode(b[i]) {
			if isNilNode(a[i]) != isNilNode(b[i]) {
				return nodeInvalid
			}
			continue
		}
		if c.compare(a[i], b[i]) != nodeEqual {
			return nodeInvalid
		}
	}
	return nodeEqual
}

// isValidChainExpressionToLookThrough reports whether a chain expression
// may be compared through: not when it is parenthesized as the object or
// callee of another member access or call ((a?.b).c).
func isValidChainExpressionToLookThrough(node ast.Node) bool {
	if _, ok := node.(*ast.ChainExpression); !ok {
		return false
	}
	switch p := node.GetParent().(type) {
	case *ast.MemberExpression:
		return p.Object != node
	case *ast.CallExpression:
		return p.Callee != node
	}
	return true
}

func literalsEqual(a, b *ast.Literal) bool {
	if a.Raw != b.Raw {
		return false
	}
	// A regular expression's value is a new object.
	if a.Regex != nil || b.Regex != nil {
		return a == b
	}
	if a.Bigint != "" || b.Bigint != "" {
		return a.Bigint == b.Bigint
	}
	return astutils.StrictEquals(a.Value, b.Value)
}

func cookedEqual(a, b ast.Node) bool {
	ca := a.(*ast.TemplateElement).Value.Cooked
	cb := b.(*ast.TemplateElement).Value.Cooked
	if ca == nil || cb == nil {
		return ca == nil && cb == nil
	}
	return *ca == *cb
}

func (c chainNodeComparer) compareByVisiting(a, b ast.Node) nodeComparison {
	keys, ok := ast.TSESTreeVisitorKeys[a.Type()]
	if !ok {
		return nodeInvalid
	}
	// Nodes without keys are constants such as keywords.
	for _, key := range keys {
		va, _ := a.Prop(key)
		vb, _ := b.Prop(key)
		switch x := va.(type) {
		case []ast.Node:
			y, _ := vb.([]ast.Node)
			if c.compareArrays(x, y) != nodeEqual {
				return nodeInvalid
			}
		default:
			na, _ := va.(ast.Node)
			nb, _ := vb.(ast.Node)
			if c.compare(na, nb) != nodeEqual {
				return nodeInvalid
			}
		}
	}
	return nodeEqual
}

func (c chainNodeComparer) compareUncached(a, b ast.Node) nodeComparison {
	if a.Type() != b.Type() {
		// A chain expression at the top only marks the end of an optional
		// chain (a?.b && a.b.c), except where its parentheses change the
		// meaning ((a?.b).c && a.b.c).
		if isValidChainExpressionToLookThrough(a) {
			return c.compare(a.(*ast.ChainExpression).Expression, b)
		}
		if isValidChainExpressionToLookThrough(b) {
			return c.compare(a, b.(*ast.ChainExpression).Expression)
		}
		// A non-null assertion may be replaced by an optional chain
		// (a.b! && a.b.c).
		if n, ok := a.(*ast.TSNonNullExpression); ok {
			return c.compare(n.Expression, b)
		}
		if n, ok := b.(*ast.TSNonNullExpression); ok {
			return c.compare(a, n.Expression)
		}
		// The shorter of a subset chain whose node types differ (a && a.b,
		// a && a(), a.b && a.b(), import.meta && import.meta.b).
		switch a.(type) {
		case *ast.CallExpression, *ast.Identifier, *ast.MemberExpression, *ast.MetaProperty:
			switch nb := b.(type) {
			case *ast.MemberExpression:
				// Private names are not allowed in optional chains.
				if _, private := nb.Property.(*ast.PrivateIdentifier); private {
					return nodeInvalid
				}
				if c.compare(a, nb.Object) != nodeInvalid {
					return nodeSubset
				}
				return nodeInvalid
			case *ast.CallExpression:
				if c.compare(a, nb.Callee) != nodeInvalid {
					return nodeSubset
				}
				return nodeInvalid
			}
		}
		return nodeInvalid
	}
	switch na := a.(type) {
	// These create a new value each time, and assignments and updates
	// change the value, so a chain of them cannot be compared.
	case *ast.ArrayExpression, *ast.ArrowFunctionExpression, *ast.ClassExpression, *ast.FunctionExpression, *ast.JSXElement,
		*ast.JSXFragment, *ast.NewExpression, *ast.ObjectExpression, *ast.AssignmentExpression, *ast.ArrayPattern,
		*ast.ObjectPattern, *ast.UpdateExpression, *ast.YieldExpression:
		return nodeInvalid
	case *ast.CallExpression:
		nb := b.(*ast.CallExpression)
		// foo() && foo()(bar): the arguments are not compared.
		if c.compare(a, nb.Callee) != nodeInvalid {
			return nodeSubset
		}
		if c.compare(na.Callee, nb.Callee) != nodeEqual {
			return nodeInvalid
		}
		// The optional flag is not compared: foo?.bar() && foo.bar?.()?.baz.
		if c.compareArrays(na.Arguments, nb.Arguments) != nodeEqual {
			return nodeInvalid
		}
		if c.compare(na.TypeArguments, nb.TypeArguments) == nodeEqual {
			return nodeEqual
		}
		return nodeInvalid
	case *ast.ChainExpression:
		return c.compare(a, b.(*ast.ChainExpression).Expression)
	case *ast.Identifier:
		if na.Name == b.(*ast.Identifier).Name {
			return nodeEqual
		}
		return nodeInvalid
	case *ast.PrivateIdentifier:
		if na.Name == b.(*ast.PrivateIdentifier).Name {
			return nodeEqual
		}
		return nodeInvalid
	case *ast.Literal:
		if literalsEqual(na, b.(*ast.Literal)) {
			return nodeEqual
		}
		return nodeInvalid
	case *ast.MemberExpression:
		nb := b.(*ast.MemberExpression)
		if _, private := nb.Property.(*ast.PrivateIdentifier); private {
			return nodeInvalid
		}
		// foo.bar && foo.bar.baz: the property is not compared.
		if c.compare(a, nb.Object) != nodeInvalid {
			return nodeSubset
		}
		if na.Computed != nb.Computed {
			return nodeInvalid
		}
		if c.compare(na.Object, nb.Object) != nodeEqual {
			return nodeInvalid
		}
		return c.compare(na.Property, nb.Property)
	case *ast.TemplateLiteral:
		nb := b.(*ast.TemplateLiteral)
		if len(na.Quasis) != len(nb.Quasis) {
			return nodeInvalid
		}
		for i := range na.Quasis {
			if !cookedEqual(na.Quasis[i], nb.Quasis[i]) {
				return nodeInvalid
			}
		}
		return nodeEqual
	case *ast.TSTemplateLiteralType:
		nb := b.(*ast.TSTemplateLiteralType)
		if len(na.Quasis) != len(nb.Quasis) {
			return nodeInvalid
		}
		for i := range na.Quasis {
			if !cookedEqual(na.Quasis[i], nb.Quasis[i]) {
				return nodeInvalid
			}
		}
		return nodeEqual
	case *ast.TemplateElement:
		if cookedEqual(a, b) {
			return nodeEqual
		}
		return nodeInvalid
	}
	return c.compareByVisiting(a, b)
}

// optionalChainChecker holds what the functions of prefer-optional-chain
// share for a file.
type optionalChainChecker struct {
	ctx      *linter.RuleContext
	sc       *linter.SourceCode
	services *typeinfo.Services
	options  preferOptionalChainOptions
	compare  chainNodeComparer
}

func (p *optionalChainChecker) isValidFalseBooleanCheckType(node ast.Node, disallowFalseyLiteral bool) bool {
	var parts []*tsapi.Type
	for _, t := range tu.UnionConstituents(p.services.GetTypeAtLocation(node)) {
		parts = append(parts, tu.IntersectionConstituents(t)...)
	}
	// false, '', 0 and 0n narrow out falsy values that are not nullish,
	// so an optional chain would not type check (x: false | {a: string};
	// x && x.a).
	if disallowFalseyLiteral && slices.ContainsFunc(parts, func(t *tsapi.Type) bool {
		switch {
		case tu.IsBooleanLiteralType(t):
			return tu.IntrinsicName(t) == "false"
		case t.Flags()&(tsapi.TypeFlagsStringLiteral|tsapi.TypeFlagsNumberLiteral|tsapi.TypeFlagsBigIntLiteral) != 0:
			return tu.IsFalsyType(t)
		}
		return false
	}) {
		return false
	}
	allowedFlags := tsapi.TypeFlagsNull | tsapi.TypeFlagsUndefined | tsapi.TypeFlagsObject
	for _, option := range []struct {
		on    bool
		flags tsapi.TypeFlags
	}{
		{p.options.CheckAny, tsapi.TypeFlagsAny},
		{p.options.CheckUnknown, tsapi.TypeFlagsUnknown},
		{p.options.CheckString, tsapi.TypeFlagsStringLike},
		{p.options.CheckNumber, tsapi.TypeFlagsNumberLike},
		{p.options.CheckBoolean, tsapi.TypeFlagsBooleanLike},
		{p.options.CheckBigInt, tsapi.TypeFlagsBigIntLike},
	} {
		if option.on {
			allowedFlags |= option.flags
		}
	}
	for _, t := range parts {
		if !tu.IsTypeFlagSet(t, allowedFlags) {
			return false
		}
	}
	return true
}

func getComparisonValueType(node ast.Node) comparisonValueType {
	switch n := node.(type) {
	case *ast.Literal:
		if n.Value == nil && n.Regex == nil && n.Bigint == "" && n.Raw == "null" {
			return comparisonValueNull
		}
		if n.Value == "undefined" {
			return comparisonValueUndefinedStringLiteral
		}
	case *ast.Identifier:
		if n.Name == "undefined" {
			return comparisonValueUndefined
		}
	}
	return comparisonValueNone
}

func isMemberBasedExpression(node ast.Node) bool {
	switch n := node.(type) {
	case *ast.MemberExpression:
		return true
	case *ast.CallExpression:
		_, ok := n.Callee.(*ast.MemberExpression)
		return ok
	}
	return false
}

// flattenLogicalOperands gives the operands of a chain of logical
// expressions of one operator in order, depth first, and the logical
// expressions of the chain.
func flattenLogicalOperands(node *ast.LogicalExpression) (newlySeenLogicals []ast.Node, operands []ast.Node) {
	newlySeenLogicals = []ast.Node{node}
	stack := []ast.Node{node.Right, node.Left}
	for len(stack) > 0 {
		current := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if l, ok := current.(*ast.LogicalExpression); ok && l.Operator == node.Operator {
			newlySeenLogicals = append(newlySeenLogicals, l)
			stack = append(stack, l.Right, l.Left)
		} else {
			operands = append(operands, current)
		}
	}
	return newlySeenLogicals, operands
}

func (p *optionalChainChecker) gatherLogicalOperands(node *ast.LogicalExpression) ([]ast.Node, []*chainOperand) {
	newlySeenLogicals, operands := flattenLogicalOperands(node)
	var result []*chainOperand
	invalid := &chainOperand{validity: operandInvalid}
	for i, operand := range operands {
		areMoreOperands := i != len(operands)-1 && operand != operands[len(operands)-1]
		switch o := operand.(type) {
		case *ast.BinaryExpression:
			// A yoda comparison is null != x.
			comparedExpression, comparedValue, isYoda := o.Left, getComparisonValueType(o.Right), false
			if comparedValue == comparisonValueNone {
				comparedExpression, comparedValue, isYoda = o.Right, getComparisonValueType(o.Left), true
			}
			negated := strings.HasPrefix(o.Operator, "!")
			if comparedValue == comparisonValueUndefinedStringLiteral {
				if u, ok := comparedExpression.(*ast.UnaryExpression); ok && u.Operator == "typeof" {
					// typeof window === 'undefined'
					if id, ok := u.Argument.(*ast.Identifier); ok && tsutil.IsReferenceToGlobalFunction(id.Name, id, p.sc) {
						result = append(result, invalid)
						continue
					}
					// typeof x.y === 'undefined'
					comparisonType := nullishStrictEqualUndefined
					if negated {
						comparisonType = nullishNotStrictEqualUndefined
					}
					result = append(result, &chainOperand{validity: operandValid, comparedName: u.Argument, comparisonType: comparisonType, isYoda: isYoda, node: o})
					continue
				}
				// y === 'undefined'
				result = append(result, invalid)
				continue
			}
			if negated != (node.Operator == "||") {
				switch o.Operator {
				case "!=", "==":
					if comparedValue == comparisonValueNull || comparedValue == comparisonValueUndefined {
						comparisonType := nullishEqualNullOrUndefined
						if negated {
							comparisonType = nullishNotEqualNullOrUndefined
						}
						result = append(result, &chainOperand{validity: operandValid, comparedName: comparedExpression, comparisonType: comparisonType, isYoda: isYoda, node: o})
						continue
					}
				case "!==", "===":
					switch comparedValue {
					case comparisonValueNull:
						comparisonType := nullishStrictEqualNull
						if negated {
							comparisonType = nullishNotStrictEqualNull
						}
						result = append(result, &chainOperand{validity: operandValid, comparedName: comparedExpression, comparisonType: comparisonType, isYoda: isYoda, node: o})
						continue
					case comparisonValueUndefined:
						comparisonType := nullishStrictEqualUndefined
						if negated {
							comparisonType = nullishNotStrictEqualUndefined
						}
						result = append(result, &chainOperand{validity: operandValid, comparedName: comparedExpression, comparisonType: comparisonType, isYoda: isYoda, node: o})
						continue
					}
				}
			}
			// x == something, x === something, x != something, x !== something
			isLeftMember, isRightMember := isMemberBasedExpression(o.Left), isMemberBasedExpression(o.Right)
			var comparedName, value ast.Node
			var y yoda
			switch {
			case isLeftMember && !isRightMember:
				comparedName, value, y = o.Left, o.Right, yodaNo
			case !isLeftMember && isRightMember:
				comparedName, value, y = o.Right, o.Left, yodaYes
			case isLeftMember && isRightMember:
				comparedName, value, y = o.Left, o.Right, yodaUnknown
			}
			if comparedName != nil {
				var comparisonType nullishComparisonType
				ok := true
				switch o.Operator {
				case "==":
					comparisonType = comparisonEqual
				case "===":
					comparisonType = comparisonStrictEqual
				case "!=":
					comparisonType = comparisonNotEqual
				case "!==":
					comparisonType = comparisonNotStrictEqual
				default:
					ok = false
				}
				if ok {
					result = append(result, &chainOperand{validity: operandLast, comparedName: comparedName, comparisonType: comparisonType, comparisonValue: value, node: o, yoda: y})
					continue
				}
			}
			result = append(result, invalid)
		case *ast.UnaryExpression:
			if o.Operator == "!" && (!areMoreOperands || p.isValidFalseBooleanCheckType(o.Argument, node.Operator == "||")) {
				result = append(result, &chainOperand{validity: operandValid, comparedName: o.Argument, comparisonType: nullishNotBoolean, node: o})
				continue
			}
			result = append(result, invalid)
		case *ast.LogicalExpression:
			// Mixed logical expressions are not looked at.
			result = append(result, invalid)
		default:
			if !areMoreOperands || p.isValidFalseBooleanCheckType(operand, node.Operator == "&&") {
				result = append(result, &chainOperand{validity: operandValid, comparedName: operand, comparisonType: nullishBoolean, node: operand})
			} else {
				result = append(result, invalid)
			}
		}
	}
	return newlySeenLogicals, result
}

func (p *optionalChainChecker) includesType(node ast.Node, flags tsapi.TypeFlags) bool {
	flags |= tsapi.TypeFlagsAny | tsapi.TypeFlagsUnknown
	return slices.ContainsFunc(tu.UnionConstituents(p.services.GetTypeAtLocation(node)), func(t *tsapi.Type) bool { return tu.IsTypeFlagSet(t, flags) })
}

func (p *optionalChainChecker) typesOf(node ast.Node) []*tsapi.Type {
	return tu.UnionConstituents(p.services.GetTypeAtLocation(node))
}

func someTypeHas(types []*tsapi.Type, flags tsapi.TypeFlags) bool {
	return slices.ContainsFunc(types, func(t *tsapi.Type) bool { return tu.IsTypeFlagSet(t, flags) })
}

func everyTypeHas(types []*tsapi.Type, flags tsapi.TypeFlags) bool {
	for _, t := range types {
		if !tu.IsTypeFlagSet(t, flags) {
			return false
		}
	}
	return true
}

// maybeUndefinedFlags are the flags of a type that may be undefined: any,
// unknown, a generic type, undefined and void.
const maybeUndefinedFlags = tsapi.TypeFlagsAny | tsapi.TypeFlagsUnknown | tsapi.TypeFlagsInstantiableNonPrimitive | tsapi.TypeFlagsUndefined | tsapi.TypeFlagsVoid

// constrainedTypesOf is the constituents of the constrained type at node.
func (p *optionalChainChecker) constrainedTypesOf(node ast.Node) []*tsapi.Type {
	return tu.UnionConstituents(tu.GetConstrainedTypeAtLocation(p.services, node))
}

func (p *optionalChainChecker) isValidAndLastChainOperand(value ast.Node, comparisonType nullishComparisonType) bool {
	types := p.constrainedTypesOf(value)
	switch comparisonType {
	case comparisonEqual:
		return !someTypeHas(types, maybeUndefinedFlags|tsapi.TypeFlagsNull)
	case comparisonStrictEqual:
		return !someTypeHas(types, maybeUndefinedFlags)
	case comparisonNotStrictEqual:
		return everyTypeHas(types, tsapi.TypeFlagsUndefined)
	case comparisonNotEqual:
		return everyTypeHas(types, tsapi.TypeFlagsUndefined|tsapi.TypeFlagsNull)
	}
	return false
}

func (p *optionalChainChecker) isValidOrLastChainOperand(value ast.Node, comparisonType nullishComparisonType) bool {
	types := p.constrainedTypesOf(value)
	switch comparisonType {
	case comparisonNotEqual:
		return !someTypeHas(types, maybeUndefinedFlags|tsapi.TypeFlagsNull)
	case comparisonNotStrictEqual:
		return !someTypeHas(types, maybeUndefinedFlags)
	case comparisonEqual:
		return everyTypeHas(types, tsapi.TypeFlagsUndefined|tsapi.TypeFlagsNull)
	case comparisonStrictEqual:
		return everyTypeHas(types, tsapi.TypeFlagsUndefined)
	}
	return false
}

// analyzeOperand returns the operands of a chain that form one logical
// unit with the operand at index (x !== null && x !== undefined), or nil
// when the operand cannot be part of an optional chain.
func (p *optionalChainChecker) analyzeOperand(operator string, operand *chainOperand, index int, chain []*chainOperand) []*chainOperand {
	var next *chainOperand
	if index+1 < len(chain) {
		next = chain[index+1]
	}
	pairs := func(with nullishComparisonType) bool {
		return next != nil && next.comparisonType == with && p.compare.compare(operand.comparedName, next.comparedName) == nodeEqual
	}
	if operator == "&&" {
		switch operand.comparisonType {
		case nullishBoolean, nullishNotEqualNullOrUndefined:
			return []*chainOperand{operand}
		case nullishNotStrictEqualNull:
			// x !== null && x !== undefined
			if pairs(nullishNotStrictEqualUndefined) {
				return []*chainOperand{operand, next}
			}
			// The next operand does not check undefined; when this one's
			// type has no undefined, an optional chain keeps the runtime
			// behavior.
			if next != nil && !p.includesType(operand.comparedName, tsapi.TypeFlagsUndefined) {
				return []*chainOperand{operand}
			}
			return nil
		case nullishNotStrictEqualUndefined:
			// x !== undefined && x !== null
			if pairs(nullishNotStrictEqualNull) {
				return []*chainOperand{operand, next}
			}
			// The next operand does not check null, and an optional chain
			// would change the runtime behavior when the type has null.
			if p.includesType(operand.comparedName, tsapi.TypeFlagsNull) {
				return nil
			}
			return []*chainOperand{operand}
		}
		return nil
	}
	switch operand.comparisonType {
	case nullishNotBoolean, nullishEqualNullOrUndefined:
		return []*chainOperand{operand}
	case nullishStrictEqualNull:
		// x === null || x === undefined
		if pairs(nullishStrictEqualUndefined) {
			return []*chainOperand{operand, next}
		}
		if p.includesType(operand.comparedName, tsapi.TypeFlagsUndefined) {
			return nil
		}
		return []*chainOperand{operand}
	case nullishStrictEqualUndefined:
		// x === undefined || x === null
		if pairs(nullishStrictEqualNull) {
			return []*chainOperand{operand, next}
		}
		if p.includesType(operand.comparedName, tsapi.TypeFlagsNull) {
			return nil
		}
		return []*chainOperand{operand}
	}
	return nil
}

// resolveOperandSubset resolves which side of the last operand's
// comparison continues the chain.
func (p *optionalChainChecker) resolveOperandSubset(previous, last *chainOperand) (comparedName, comparisonValue ast.Node, isSubset, isYoda bool) {
	isNameSubset := p.compare.compare(previous.comparedName, last.comparedName) == nodeSubset
	if last.yoda != yodaUnknown {
		return last.comparedName, last.comparisonValue, isNameSubset, last.yoda == yodaYes
	}
	isValueSubset := p.compare.compare(previous.comparedName, last.comparisonValue) == nodeSubset
	if isNameSubset && !isValueSubset {
		return last.comparedName, last.comparisonValue, true, false
	}
	if !isNameSubset && isValueSubset {
		return last.comparisonValue, last.comparedName, true, true
	}
	return last.comparisonValue, last.comparisonValue, false, true
}

// getReportRange returns the range of the chain, widened by the
// parentheses around it within boundary.
func (p *optionalChainChecker) getReportRange(chain []*chainOperand, boundary ast.Range) ast.Range {
	leftMost := p.sc.GetFirstToken(chain[0].node)
	rightMost := p.sc.GetLastToken(chain[len(chain)-1].node)
	for leftMost.Range[0] > boundary[0] {
		token := p.sc.GetTokenBefore(leftMost)
		if token == nil || !astutils.IsOpeningParenToken(token) || token.Range[0] < boundary[0] {
			break
		}
		leftMost = token
	}
	for rightMost.Range[1] < boundary[1] {
		token := p.sc.GetTokenAfter(rightMost)
		if token == nil || !astutils.IsClosingParenToken(token) || token.Range[1] > boundary[1] {
			break
		}
		rightMost = token
	}
	return ast.Range{leftMost.Range[0], rightMost.Range[1]}
}

// chainPart is a part of a flattened chain: a name, a member access or
// call arguments.
type chainPart struct {
	nonNull     bool
	optional    bool
	precedence  int
	requiresDot bool
	text        string
}

func (p *optionalChainChecker) flattenChainExpression(node ast.Node) []*chainPart {
	switch n := node.(type) {
	case *ast.ChainExpression:
		return p.flattenChainExpression(n.Expression)
	case *ast.CallExpression:
		closingParen := p.sc.GetLastToken(n)
		var before ast.Node = n.Callee
		if n.TypeArguments != nil {
			before = n.TypeArguments
		}
		openingParen := p.sc.GetFirstTokenBetween(before, closingParen, linter.Filter(astutils.IsOpeningParenToken))
		argumentsText := p.sc.Slice(openingParen.Range[0], closingParen.Range[1])
		typeArgumentsText := ""
		if n.TypeArguments != nil {
			typeArgumentsText = p.sc.GetText(n.TypeArguments)
		}
		return append(p.flattenChainExpression(n.Callee), &chainPart{
			optional:   n.Optional,
			precedence: tsutil.PrecedenceInvalid,
			text:       typeArgumentsText + argumentsText,
		})
	case *ast.MemberExpression:
		propertyText := p.sc.GetText(n.Property)
		_, nonNull := n.Object.(*ast.TSNonNullExpression)
		part := &chainPart{nonNull: nonNull, optional: n.Optional, requiresDot: !n.Computed}
		if n.Computed {
			// A computed property is already in brackets.
			part.precedence = tsutil.PrecedenceInvalid
			part.text = "[" + propertyText + "]"
		} else {
			part.precedence = tsutil.GetOperatorPrecedenceForNode(n.Property)
			part.text = propertyText
		}
		return append(p.flattenChainExpression(n.Object), part)
	case *ast.TSNonNullExpression:
		return p.flattenChainExpression(n.Expression)
	}
	return []*chainPart{{precedence: tsutil.GetOperatorPrecedenceForNode(node), text: p.sc.GetText(node)}}
}

func (p *optionalChainChecker) getReportDescriptor(node *ast.LogicalExpression, operator string, subChain []*chainOperand, lastChain *chainOperand) linter.ReportDescriptor {
	chain := subChain
	if lastChain != nil {
		chain = append(slices.Clone(subChain), lastChain)
	}
	lastOperand := chain[len(chain)-1]
	var useSuggestionFixer bool
	switch {
	case p.options.AllowPotentiallyUnsafeFixesThatModifyTheReturnTypeIKnowWhatImDoing:
		useSuggestionFixer = false
	case lastChain != nil:
		// An optional chain adds undefined to the type of the result, which
		// changes the type unless an operand includes undefined.
		useSuggestionFixer = true
	case lastOperand.comparisonType == nullishEqualNullOrUndefined || lastOperand.comparisonType == nullishNotEqualNullOrUndefined ||
		lastOperand.comparisonType == nullishStrictEqualUndefined || lastOperand.comparisonType == nullishNotStrictEqualUndefined ||
		(operator == "||" && lastOperand.comparisonType == nullishNotBoolean):
		// The last operand is an equality check, which gives the same
		// result whatever the type.
		useSuggestionFixer = false
	default:
		useSuggestionFixer = true
		for _, operand := range chain {
			if p.includesType(operand.node, tsapi.TypeFlagsUndefined) {
				useSuggestionFixer = false
				break
			}
		}
	}
	// Each operand adds what it has beyond the previous ones, with ?.
	// before its first new part, so that only the needed ?. are added
	// (foo && foo.bar && foo.bar.baz?.bam && foo.bar.baz.bam() gives
	// foo?.bar?.baz?.bam?.()).
	var parts []*chainPart
	for _, current := range chain {
		next := p.flattenChainExpression(current.comparedName)
		if len(next) > len(parts) {
			diff := next[len(parts):]
			if len(parts) > 0 {
				diff[0].optional = true
			}
			parts = append(parts, diff...)
		}
	}
	var b strings.Builder
	for _, part := range parts {
		if part.optional {
			b.WriteString("?.")
		} else {
			if part.nonNull {
				b.WriteString("!")
			}
			if part.requiresDot {
				b.WriteString(".")
			}
		}
		if part.precedence != tsutil.PrecedenceInvalid && part.precedence < tsutil.PrecedenceMember {
			b.WriteString("(" + part.text + ")")
		} else {
			b.WriteString(part.text)
		}
	}
	newCode := b.String()
	if binary, ok := lastOperand.node.(*ast.BinaryExpression); ok {
		// The comparison at the end is kept (x && x.a != null, x && typeof
		// x.a !== 'undefined').
		var left, right string
		if lastOperand.isYoda {
			unaryOperator := ""
			if u, ok := binary.Right.(*ast.UnaryExpression); ok {
				unaryOperator = u.Operator + " "
			}
			left, right = p.sc.GetText(binary.Left), unaryOperator+newCode
		} else {
			unaryOperator := ""
			if u, ok := binary.Left.(*ast.UnaryExpression); ok {
				unaryOperator = u.Operator + " "
			}
			left, right = unaryOperator+newCode, p.sc.GetText(binary.Right)
		}
		newCode = left + " " + binary.Operator + " " + right
	} else if lastOperand.comparisonType == nullishNotBoolean {
		newCode = "!" + newCode
	}
	reportRange := p.getReportRange(chain, node.Range)
	fix := func(f *linter.RuleFixer) []linter.Fix {
		unclosedParens := 0
		for _, token := range p.sc.GetTokens(node, linter.Filter(func(t *linter.Token) bool {
			return t.Range[0] >= reportRange[0] && t.Range[1] <= reportRange[1]
		})) {
			if astutils.IsOpeningParenToken(token) {
				unclosedParens++
			} else if astutils.IsClosingParenToken(token) {
				unclosedParens--
			}
		}
		if unclosedParens > 0 && reportRange[1] < node.Range[1] {
			var openParensOutsideRange, unmatchedCloseParens []int
			for _, token := range p.sc.GetTokens(node, linter.Filter(func(t *linter.Token) bool { return t.Range[1] > reportRange[1] })) {
				if astutils.IsOpeningParenToken(token) {
					openParensOutsideRange = append(openParensOutsideRange, token.Range[0])
				}
				if astutils.IsClosingParenToken(token) {
					if len(openParensOutsideRange) > 0 {
						openParensOutsideRange = openParensOutsideRange[:len(openParensOutsideRange)-1]
					} else {
						unmatchedCloseParens = append(unmatchedCloseParens, token.Range[0])
					}
				}
			}
			// The text after the report range, without the closing
			// parentheses whose opening ones the replaced text holds. Upstream
			// takes the offsets in the file as offsets in the text of the
			// node, which gives a wrong fix when the node does not start the
			// file; the port subtracts the start of the node.
			start := node.Range[0]
			leftCode := utf16Units(p.sc.GetText(node))
			slices.Reverse(unmatchedCloseParens)
			for _, index := range unmatchedCloseParens {
				leftCode = jsStringSlice(leftCode, index-start, index-start+1)
			}
			leftCode = sliceUTF16From(leftCode, reportRange[1]-start)
			return linter.Fixes(f.ReplaceTextRange(node.Range, newCode+utf16String(leftCode)))
		}
		return linter.Fixes(f.ReplaceTextRange(reportRange, newCode))
	}
	start := p.sc.GetLocFromIndex(reportRange[0])
	end := p.sc.GetLocFromIndex(reportRange[1])
	fixOrSuggest := "fix"
	if useSuggestionFixer {
		fixOrSuggest = "suggest"
	}
	return getFixOrSuggest(linter.ReportDescriptor{
		Loc:       &linter.ReportLoc{Start: start, End: &end},
		MessageID: "preferOptionalChain",
	}, fixOrSuggest, linter.SuggestionDescriptor{MessageID: "optionalChainSuggest", Fix: fix})
}

// jsStringSlice is s.slice(0, a) + s.slice(b) for UTF-16 code units, with
// JavaScript's clamping of the indexes.
func jsStringSlice(s []uint16, a, b int) []uint16 {
	clamp := func(i int) int { return min(max(i, 0), len(s)) }
	out := slices.Clone(s[:clamp(a)])
	return append(out, s[clamp(b):]...)
}

func sliceUTF16From(s []uint16, from int) []uint16 {
	return s[min(max(from, 0), len(s)):]
}

func (p *optionalChainChecker) checkNullishAndReport(maybeNullishNodes []ast.Node, descriptor linter.ReportDescriptor) {
	if !p.options.RequireNullish || slices.ContainsFunc(maybeNullishNodes, func(n ast.Node) bool {
		return someTypeHas(p.typesOf(n), tsapi.TypeFlagsNull|tsapi.TypeFlagsUndefined)
	}) {
		p.ctx.Report(descriptor)
	}
}

func (p *optionalChainChecker) analyzeChain(node *ast.LogicalExpression, operator string, chain []*chainOperand, lastChainOperand *chainOperand) {
	// A chain has at least 2 operands.
	count := len(chain)
	if lastChainOperand != nil {
		count++
	}
	if count <= 1 || operator == "??" {
		return
	}
	// x !== null && x !== undefined are two operands of one logical unit,
	// which an element of subChain holds together.
	var subChain [][]*chainOperand
	var lastChain *chainOperand
	flat := func() []*chainOperand {
		var all []*chainOperand
		for _, group := range subChain {
			all = append(all, group...)
		}
		return all
	}
	maybeReportThenReset := func(newChainSeed []*chainOperand) {
		count := len(subChain)
		if lastChain != nil {
			count++
		}
		if count > 1 {
			subChainFlat := flat()
			var maybeNullishNodes []ast.Node
			nodes := subChainFlat
			if lastChain == nil {
				nodes = subChainFlat[:len(subChainFlat)-1]
			}
			for _, operand := range nodes {
				maybeNullishNodes = append(maybeNullishNodes, operand.node)
			}
			p.checkNullishAndReport(maybeNullishNodes, p.getReportDescriptor(node, operator, subChainFlat, lastChain))
		}
		// The operand that ends a chain may start the next one (unrelated
		// != null && foo != null && foo.bar != null).
		subChain = nil
		if newChainSeed != nil {
			subChain = [][]*chainOperand{newChainSeed}
		}
		lastChain = nil
	}
	lastOf := func() *chainOperand {
		all := flat()
		if len(all) == 0 {
			return nil
		}
		return all[len(all)-1]
	}
	for i := 0; i < len(chain); i++ {
		lastOperand := lastOf()
		operand := chain[i]
		validatedOperands := p.analyzeOperand(operator, operand, i, chain)
		if validatedOperands == nil {
			// An operand that compares a superset of the chain with
			// undefined ends the chain as its last operand.
			if lastOperand != nil {
				comparisonResult := p.compare.compare(lastOperand.comparedName, operand.comparedName)
				switch operand.comparisonType {
				case nullishStrictEqualUndefined, nullishNotStrictEqualUndefined:
					if comparisonResult == nodeSubset {
						lastChain = operand
					}
				}
			}
			maybeReportThenReset(nil)
			continue
		}
		i += len(validatedOperands) - 1
		currentOperand := validatedOperands[0]
		if lastOperand != nil {
			// The last of the validated operands is compared, since the
			// ones before it do not matter (foo !== null && foo !==
			// undefined).
			switch p.compare.compare(lastOperand.comparedName, validatedOperands[len(validatedOperands)-1].comparedName) {
			case nodeSubset:
				// In an || chain with a === undefined guard, a lone === null
				// operand cannot join the chain: foo === undefined ||
				// foo.bar === null is not foo?.bar === null, since
				// undefined === null is false. A pair of === null and ===
				// undefined becomes == null and can.
				if operator == "||" && currentOperand.comparisonType == nullishStrictEqualNull && len(validatedOperands) == 1 &&
					slices.ContainsFunc(slices.Concat(subChain...), func(o *chainOperand) bool { return o.comparisonType == nullishStrictEqualUndefined }) {
					maybeReportThenReset(validatedOperands)
				} else {
					subChain = append(subChain, []*chainOperand{currentOperand})
				}
			case nodeInvalid:
				maybeReportThenReset(validatedOperands)
			default:
				// An equal operand does nothing (foo && foo) and is not added.
			}
		} else {
			subChain = append(subChain, []*chainOperand{currentOperand})
		}
	}
	if lastOperand := lastOf(); lastOperand != nil && lastChainOperand != nil {
		isValid := p.isValidAndLastChainOperand
		if operator != "&&" {
			isValid = p.isValidOrLastChainOperand
		}
		comparedName, comparisonValue, isSubset, isYoda := p.resolveOperandSubset(lastOperand, lastChainOperand)
		if isSubset && isValid(comparisonValue, lastChainOperand.comparisonType) {
			merged := *lastChainOperand
			merged.comparedName, merged.comparisonValue, merged.isYoda = comparedName, comparisonValue, isYoda
			lastChain = &merged
		}
	}
	maybeReportThenReset(nil)
}

// preferOptionalChain ports prefer-optional-chain.
func preferOptionalChain(ctx *linter.RuleContext) linter.Listeners {
	var options preferOptionalChainOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	p := &optionalChainChecker{ctx: ctx, sc: ctx.SourceCode, services: tu.GetParserServices(ctx), options: options, compare: chainNodeComparer{}}
	seenLogicals := map[ast.Node]bool{}
	return linter.Listeners{
		`LogicalExpression[operator!="??"]`: func(n ast.Node) {
			node := n.(*ast.LogicalExpression)
			if seenLogicals[node] {
				return
			}
			newlySeenLogicals, operands := p.gatherLogicalOperands(node)
			for _, logical := range newlySeenLogicals {
				seenLogicals[logical] = true
			}
			var currentChain []*chainOperand
			for _, operand := range operands {
				switch operand.validity {
				case operandInvalid:
					p.analyzeChain(node, node.Operator, currentChain, nil)
					currentChain = nil
				case operandLast:
					p.analyzeChain(node, node.Operator, currentChain, operand)
					currentChain = nil
				default:
					currentChain = append(currentChain, operand)
				}
			}
			if len(currentChain) > 0 {
				p.analyzeChain(node, node.Operator, currentChain, nil)
			}
		},
		// (foo ?? {}).bar and (foo || {}).bar
		`LogicalExpression[operator="||"], LogicalExpression[operator="??"]`: func(n ast.Node) {
			node := n.(*ast.LogicalExpression)
			object, ok := node.Right.(*ast.ObjectExpression)
			parent, isMember := node.Parent.(*ast.MemberExpression)
			if !ok || len(object.Properties) != 0 || !isMember || parent.Optional {
				return
			}
			seenLogicals[node] = true
			leftNode := node.Left
			isLeftSideLowerPrecedence := func() bool {
				logicalTSNode := p.services.ESTreeNodeToTSNode(node)
				leftTSNode := p.services.ESTreeNodeToTSNode(leftNode)
				leftPrecedence := tsutil.GetOperatorPrecedence(leftTSNode.Kind, logicalTSNode.AsBinaryExpression().OperatorToken.Kind, false)
				return leftPrecedence < tsutil.PrecedenceLeftHandSide
			}
			p.checkNullishAndReport([]ast.Node{leftNode}, linter.ReportDescriptor{
				Node:      parent,
				MessageID: "preferOptionalChain",
				Suggest: []linter.SuggestionDescriptor{{
					MessageID: "optionalChainSuggest",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						leftNodeText := p.sc.GetText(leftNode)
						// A left side whose operator has a lower precedence
						// than a member access is parenthesized.
						if isLeftSideLowerPrecedence() {
							leftNodeText = "(" + leftNodeText + ")"
						}
						property := p.sc.GetText(parent.Property)
						if parent.Computed {
							property = "[" + property + "]"
						}
						return linter.Fixes(f.ReplaceTextRange(parent.Range, leftNodeText+"?."+property))
					},
				}},
			})
		},
	}
}
