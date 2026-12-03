package tseslint

import (
	"slices"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-unnecessary-type-assertion", noUnnecessaryTypeAssertion) }

type noUnnecessaryTypeAssertionOptions struct {
	CheckLiteralConstAssertions bool     `json:"checkLiteralConstAssertions"`
	TypesToIgnore               []string `json:"typesToIgnore"`
}

var conceptuallyLiteralTypes = map[string]bool{
	"Literal": true, "ArrayExpression": true, "ObjectExpression": true, "TemplateLiteral": true, "ClassExpression": true,
	"FunctionExpression": true, "ArrowFunctionExpression": true, "JSXElement": true, "JSXFragment": true,
}

// maxTypeContainsDepth is the depth of nested types past which the type
// walk of no-unnecessary-type-assertion stops: a recursive generic type
// gives a new instantiation at each level.
const maxTypeContainsDepth = 50

var assertionSkipParentTypes = map[string]bool{
	"TSAsExpression": true, "TSTypeAssertion": true, "SpreadElement": true, "TSSatisfiesExpression": true,
}

// assertion returns the expression and type annotation of a TSAsExpression
// or TSTypeAssertion.
func assertion(node ast.Node) (expression, typeAnnotation ast.Node, ok bool) {
	switch n := node.(type) {
	case *ast.TSAsExpression:
		return n.Expression, n.TypeAnnotation, true
	case *ast.TSTypeAssertion:
		return n.Expression, n.TypeAnnotation, true
	}
	return nil, nil, false
}

func callArguments(node ast.Node) ([]ast.Node, bool) {
	switch n := node.(type) {
	case *ast.CallExpression:
		return n.Arguments, true
	case *ast.NewExpression:
		return n.Arguments, true
	}
	return nil, false
}

// noUnnecessaryTypeAssertion ports no-unnecessary-type-assertion.
func noUnnecessaryTypeAssertion(ctx *linter.RuleContext) linter.Listeners {
	services := tu.GetParserServices(ctx)
	checker := services.Checker()
	compilerOptions := services.Program.CompilerOptions()
	sc := ctx.SourceCode
	var options noUnnecessaryTypeAssertionOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}

	// isPossiblyUsedBeforeAssigned reports whether a variable may be used
	// before a value is assigned to it.
	isPossiblyUsedBeforeAssigned := func(node ast.Node) bool {
		declaration := tu.GetDeclaration(services, node)
		if declaration == nil {
			return true
		}
		// Class properties are guarded at compile time, and parameters
		// cannot be used before they are defined.
		if !tu.IsStrictCompilerOptionEnabled(compilerOptions, "strictNullChecks") || declaration.Kind != tsapi.KindVariableDeclaration {
			return false
		}
		list := declaration.Parent
		if list.Kind == tsapi.KindVariableDeclarationList && list.Flags == tsapi.NodeFlagsNone {
			// A var declaration may be used before it is defined outside
			// the block that declares it.
			if declarator := services.TSNodeToESTreeNode(declaration); declarator != nil {
				scope := sc.GetScope(node)
				for parent := sc.GetScope(declarator).Upper; parent != nil; parent = parent.Upper {
					if parent == scope {
						return true
					}
				}
			}
		}
		decl := declaration.AsVariableDeclaration()
		if decl.Initializer == nil && decl.ExclamationToken == nil && decl.Type != nil {
			// The declared type has not been narrowed since an
			// assignment; declare is never narrowed.
			declarationType := checker.GetTypeFromTypeNode(decl.Type)
			t := tu.GetConstrainedTypeAtLocation(services, node)
			declared := list.Kind == tsapi.KindVariableDeclarationList && list.Parent.Kind == tsapi.KindVariableStatement && list.Parent.ModifierFlags()&tsapi.ModifierFlagsAmbient != 0
			if declarationType == t && !declared {
				return true
			}
		}
		return false
	}

	isConstAssertion := func(node ast.Node) bool {
		ref, ok := node.(*ast.TSTypeReference)
		if !ok {
			return false
		}
		id, ok := ref.TypeName.(*ast.Identifier)
		return ok && id.Name == "const"
	}
	isTemplateLiteralWithExpressions := func(node ast.Node) bool {
		t, ok := node.(*ast.TemplateLiteral)
		return ok && len(t.Expressions) != 0
	}
	isImplicitlyNarrowedLiteralDeclaration := func(node ast.Node) bool {
		expression, _, _ := assertion(node)
		// Template literals with expressions can be widened without an
		// assertion, even in const declarations.
		if isTemplateLiteralWithExpressions(expression) {
			return false
		}
		parent := node.GetParent()
		if declaration, ok := parent.GetParent().(*ast.VariableDeclaration); ok && declaration.Kind == "const" {
			return true
		}
		property, ok := parent.(*ast.PropertyDefinition)
		return ok && property.Readonly
	}

	typeArgumentsOf := func(t *tsapi.Type) []*tsapi.Type {
		if args := tu.AliasTypeArguments(t); args != nil {
			return args
		}
		if tu.IsTypeReference(t) {
			return checker.GetTypeArguments(t)
		}
		return nil
	}
	// typeContains walks type arguments and signatures depth first; a
	// branch deeper than maxTypeContainsDepth counts as not containing the
	// type.
	var typeContains func(t *tsapi.Type, predicate func(*tsapi.Type) bool, seen map[*tsapi.Type]bool, depth int) bool
	typeContains = func(t *tsapi.Type, predicate func(*tsapi.Type) bool, seen map[*tsapi.Type]bool, depth int) bool {
		if seen[t] || depth > maxTypeContainsDepth {
			return false
		}
		seen[t] = true
		if predicate(t) {
			return true
		}
		if t.Flags()&(tsapi.TypeFlagsUnion|tsapi.TypeFlagsIntersection) != 0 {
			for _, part := range t.Types() {
				if typeContains(part, predicate, seen, depth+1) {
					return true
				}
			}
			return false
		}
		nested := slices.Clone(typeArgumentsOf(t))
		for _, signature := range checker.GetCallSignatures(t) {
			nested = append(nested, checker.GetReturnTypeOfSignature(signature))
			for _, p := range signature.Parameters() {
				nested = append(nested, checker.GetTypeOfSymbol(p))
			}
		}
		for _, n := range nested {
			if typeContains(n, predicate, seen, depth+1) {
				return true
			}
		}
		return false
	}
	containsAny := func(t *tsapi.Type) bool {
		return typeContains(t, func(t *tsapi.Type) bool { return tu.IsTypeFlagSet(t, tsapi.TypeFlagsAny) }, map[*tsapi.Type]bool{}, 0)
	}
	containsTypeVariable := func(t *tsapi.Type) bool {
		return typeContains(t, func(t *tsapi.Type) bool { return tu.IsTypeFlagSet(t, tsapi.TypeFlagsTypeVariable|tsapi.TypeFlagsIndex) }, map[*tsapi.Type]bool{}, 0)
	}
	hasEnumConstituent := func(t *tsapi.Type) bool {
		return slices.ContainsFunc(tu.UnionConstituents(t), func(part *tsapi.Type) bool { return tu.IsTypeFlagSet(part, tsapi.TypeFlagsEnumLike) })
	}
	hasPlainNumberConstituent := func(t *tsapi.Type) bool {
		return slices.ContainsFunc(tu.UnionConstituents(t), func(part *tsapi.Type) bool {
			return tu.IsTypeFlagSet(part, tsapi.TypeFlagsNumberLike) && !tu.IsTypeFlagSet(part, tsapi.TypeFlagsEnumLike)
		})
	}
	// number and a numeric enum are assignable to each other, but the
	// assertion changes the type: values[+key as Color] compiles where
	// values[+key] does not.
	isNumberToEnumAssertion := func(uncast, cast *tsapi.Type) bool {
		return hasEnumConstituent(cast) && hasPlainNumberConstituent(uncast) ||
			hasEnumConstituent(uncast) && hasPlainNumberConstituent(cast)
	}
	isTypeLiteral := func(t *tsapi.Type) bool { return tu.IsLiteral(t) || tu.IsBooleanLiteralType(t) }
	hasIndexSignature := func(t *tsapi.Type) bool {
		for _, part := range tu.UnionConstituents(t) {
			if len(checker.GetIndexInfosOfType(part)) > 0 {
				return true
			}
		}
		return false
	}
	isEmptyObjectType := func(t *tsapi.Type) bool {
		return tu.IsTypeFlagSet(t, tsapi.TypeFlagsNonPrimitive) ||
			(len(checker.GetPropertiesOfType(t)) == 0 && len(checker.GetCallSignatures(t)) == 0 && len(checker.GetConstructSignatures(t)) == 0 &&
				checker.GetStringIndexType(t) == nil && checker.GetNumberIndexType(t) == nil)
	}
	hasPhantomTypeArguments := func(t *tsapi.Type) bool { return isEmptyObjectType(t) && len(typeArgumentsOf(t)) > 0 }
	hasTypeParams := func(s *tsapi.Signature) bool { return len(s.TypeParameters()) > 0 }
	genericsMismatch := func(uncast, contextual *tsapi.Type) bool {
		for _, prop := range checker.GetPropertiesOfType(contextual) {
			if !slices.ContainsFunc(checker.GetSignaturesOfType(checker.GetTypeOfSymbol(prop), tsapi.SignatureKindCall), hasTypeParams) {
				continue
			}
			uncastProp := checker.GetPropertyOfType(uncast, prop.Name)
			if uncastProp == nil {
				return true
			}
			if !slices.ContainsFunc(checker.GetSignaturesOfType(checker.GetTypeOfSymbol(uncastProp), tsapi.SignatureKindCall), hasTypeParams) {
				return true
			}
		}
		return false
	}
	hasSameProperties := func(uncast, cast *tsapi.Type) bool {
		uncastProps := checker.GetPropertiesOfType(uncast)
		castProps := checker.GetPropertiesOfType(cast)
		if len(uncastProps) != len(castProps) {
			return false
		}
		castPropsByName := map[string]*tsapi.Symbol{}
		for _, p := range castProps {
			castPropsByName[p.Name] = p
		}
		for _, p := range uncastProps {
			castProp := castPropsByName[p.Name]
			if castProp == nil || tu.IsPropertySymbolReadonlyInType(uncast, p, checker) != tu.IsPropertySymbolReadonlyInType(cast, castProp, checker) {
				return false
			}
		}
		return true
	}
	haveSameTypeArguments := func(uncast, cast *tsapi.Type) bool {
		a, b := typeArgumentsOf(uncast), typeArgumentsOf(cast)
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i] != b[i] {
				return false
			}
		}
		return true
	}
	areMutuallyAssignable := func(a, b *tsapi.Type) bool {
		return checker.IsTypeAssignableTo(a, b) && checker.IsTypeAssignableTo(b, a)
	}
	areUnionPartsEquivalentIgnoringUndefined := func(uncast, cast *tsapi.Type) bool {
		definedParts := func(t *tsapi.Type) []*tsapi.Type {
			var parts []*tsapi.Type
			for _, part := range tu.UnionConstituents(t) {
				if !tu.IsTypeFlagSet(part, tsapi.TypeFlagsUndefined) {
					parts = append(parts, part)
				}
			}
			return parts
		}
		uncastParts, castParts := definedParts(uncast), definedParts(cast)
		if len(uncastParts) != len(castParts) {
			return false
		}
		for _, part := range castParts {
			if !slices.Contains(uncastParts, part) {
				return false
			}
		}
		return true
	}

	isTypeUnchanged := func(node, expression ast.Node, uncast, cast *tsapi.Type) bool {
		if uncast == cast {
			return true
		}
		_, typeAnnotation, _ := assertion(node)
		if typeAnnotation.Type() == "TSIntersectionType" && containsTypeVariable(cast) {
			return false
		}
		if tu.IsTypeFlagSet(uncast, tsapi.TypeFlagsUndefined) && tu.IsTypeFlagSet(cast, tsapi.TypeFlagsUndefined) && tu.IsExactOptionalPropertyTypesEnabled(compilerOptions) {
			return areUnionPartsEquivalentIgnoringUndefined(uncast, cast)
		}
		if (tu.IsTypeFlagSet(uncast, tsapi.TypeFlagsNonPrimitive) && !tu.IsTypeFlagSet(cast, tsapi.TypeFlagsNonPrimitive)) ||
			hasIndexSignature(uncast) != hasIndexSignature(cast) ||
			isNumberToEnumAssertion(uncast, cast) ||
			containsAny(uncast) || containsAny(cast) ||
			(containsTypeVariable(cast) && !containsTypeVariable(uncast)) {
			return false
		}
		if conceptuallyLiteralTypes[expression.Type()] {
			object, isObject := expression.(*ast.ObjectExpression)
			if !isObject || len(object.Properties) == 0 || slices.ContainsFunc(checker.GetPropertiesOfType(cast), func(p *tsapi.Symbol) bool { return isTypeLiteral(checker.GetTypeOfSymbol(p)) }) {
				return false
			}
		}
		if cast.Flags()&tsapi.TypeFlagsIntersection != 0 && uncast.Flags()&tsapi.TypeFlagsIntersection == 0 {
			castParts := cast.Types()
			var otherPart *tsapi.Type
			for _, part := range castParts {
				if part != uncast {
					otherPart = part
					break
				}
			}
			if tu.IsTypeParameter(uncast) && len(castParts) == 2 && slices.Contains(castParts, uncast) && otherPart != nil && isEmptyObjectType(otherPart) && !containsTypeVariable(otherPart) {
				if constraint := checker.GetBaseConstraintOfType(uncast); constraint != nil && !tu.IsNullableType(constraint) {
					return true
				}
			}
			return false
		}
		if !hasSameProperties(uncast, cast) || !haveSameTypeArguments(uncast, cast) {
			return false
		}
		return areMutuallyAssignable(uncast, cast)
	}

	getOriginalExpression := func(node ast.Node) ast.Node {
		current, _, _ := assertion(node)
		for {
			inner, _, ok := assertion(current)
			if !ok {
				return current
			}
			current = inner
		}
	}
	isDoubleAssertionUnnecessary := func(node ast.Node, contextualType *tsapi.Type) string {
		inner, _, _ := assertion(node)
		if _, _, ok := assertion(inner); !ok {
			return ""
		}
		original := getOriginalExpression(node)
		originalType := services.GetTypeAtLocation(original)
		castType := services.GetTypeAtLocation(node)
		if isTypeUnchanged(node, inner, originalType, castType) && !tu.IsTypeFlagSet(castType, tsapi.TypeFlagsAny) {
			return "unnecessaryAssertion"
		}
		if contextualType != nil {
			intermediate := services.GetTypeAtLocation(inner)
			if (tu.IsTypeFlagSet(intermediate, tsapi.TypeFlagsAny) || tu.IsTypeFlagSet(intermediate, tsapi.TypeFlagsUnknown)) && checker.IsTypeAssignableTo(originalType, contextualType) {
				return "contextuallyUnnecessary"
			}
		}
		return ""
	}

	isIIFE := func(expression ast.Node) bool {
		call, ok := expression.(*ast.CallExpression)
		if !ok {
			return false
		}
		t := call.Callee.Type()
		return t == "ArrowFunctionExpression" || t == "FunctionExpression"
	}
	hasGenericCallSignature := func(t *tsapi.Type) bool {
		return slices.ContainsFunc(checker.GetCallSignatures(t), hasTypeParams)
	}
	// getInnermostCall is the call whose result the expression is, through
	// await, optional chains, non-null assertions and sequences.
	var getInnermostCall func(expression ast.Node) *ast.CallExpression
	getInnermostCall = func(expression ast.Node) *ast.CallExpression {
		switch e := expression.(type) {
		case *ast.AwaitExpression:
			return getInnermostCall(e.Argument)
		case *ast.CallExpression:
			return e
		case *ast.ChainExpression:
			return getInnermostCall(e.Expression)
		case *ast.TSNonNullExpression:
			return getInnermostCall(e.Expression)
		case *ast.SequenceExpression:
			if len(e.Expressions) == 0 {
				panic(linter.TypeError("Expected SequenceExpression to have at least one expression"))
			}
			return getInnermostCall(e.Expressions[len(e.Expressions)-1])
		}
		return nil
	}
	// A generic call whose type arguments are not given may infer them
	// from the assertion, so the assertion is not reported as unnecessary.
	isGenericCallWithInferredTypeArguments := func(expression ast.Node) bool {
		call := getInnermostCall(expression)
		return call != nil && call.TypeArguments == nil && hasGenericCallSignature(services.GetTypeAtLocation(call.Callee))
	}
	isArgumentToOverloadedFunction := func(node ast.Node) bool {
		parent := node.GetParent()
		args, ok := callArguments(parent)
		argIndex := slices.Index(args, node)
		if !ok || argIndex < 0 {
			return false
		}
		var callee ast.Node
		switch p := parent.(type) {
		case *ast.CallExpression:
			callee = p.Callee
		case *ast.NewExpression:
			callee = p.Callee
		}
		// An optional chained callee is typed `<method> | undefined`, and
		// a union has no call signatures.
		calleeType := checker.GetNonNullableType(services.GetTypeAtLocation(callee))
		signatures := checker.GetCallSignatures(calleeType)
		if len(signatures) <= 1 {
			return false
		}
		var paramTypes []*tsapi.Type
		for _, signature := range signatures {
			params := signature.Parameters()
			if argIndex >= len(params) {
				return true
			}
			param := params[argIndex]
			paramType := checker.GetTypeOfSymbol(param)
			if decl := param.ValueDeclaration; decl != nil && decl.Kind == tsapi.KindParameter && decl.AsParameterDeclaration().DotDotDotToken != nil {
				if typeArgs := typeArgumentsOf(paramType); len(typeArgs) > 0 {
					paramType = typeArgs[0]
				}
			}
			paramTypes = append(paramTypes, paramType)
		}
		first := paramTypes[0]
		if !slices.ContainsFunc(paramTypes, func(t *tsapi.Type) bool { return t != first }) {
			return false
		}
		expression, _, _ := assertion(node)
		uncastType := services.GetTypeAtLocation(expression)
		return slices.ContainsFunc(paramTypes, func(t *tsapi.Type) bool { return !checker.IsTypeAssignableTo(uncastType, t) })
	}
	isInDestructuringDeclaration := func(node ast.Node) bool {
		declarator, ok := node.GetParent().(*ast.VariableDeclarator)
		if !ok || declarator.Init != node {
			return false
		}
		t := declarator.ID.Type()
		return t == "ObjectPattern" || t == "ArrayPattern"
	}
	isPropertyInProblematicContext := func(node ast.Node) bool {
		property, ok := node.GetParent().(*ast.Property)
		if !ok || property.Value != node {
			return false
		}
		object, ok := property.GetParent().(*ast.ObjectExpression)
		if !ok {
			return false
		}
		if contextual := checker.GetContextualType(services.ESTreeNodeToTSNode(object), tsapi.ContextFlagsNone); contextual != nil && contextual.Flags()&tsapi.TypeFlagsUnion != 0 {
			propContextual := checker.GetContextualType(services.ESTreeNodeToTSNode(node), tsapi.ContextFlagsNone)
			if propContextual == nil {
				return true
			}
			nonNullable := checker.GetNonNullableType(propContextual)
			if nonNullable.Flags()&tsapi.TypeFlagsUnion != 0 {
				return true
			}
			expression, _, _ := assertion(node)
			return !checker.IsTypeAssignableTo(services.GetTypeAtLocation(expression), nonNullable)
		}
		objectParent := object.GetParent()
		if objectParent.Type() == "TSSatisfiesExpression" {
			return true
		}
		return objectParent.Type() == "CallExpression" && objectParent.GetParent().Type() == "TSSatisfiesExpression"
	}
	isAssignmentInNonStatementContext := func(node ast.Node) bool {
		assignment, ok := node.GetParent().(*ast.AssignmentExpression)
		if !ok || assignment.Right != node {
			return false
		}
		return assignment.GetParent().Type() != "ExpressionStatement"
	}
	isRightHandSideOfLogicalAssignment := func(node ast.Node) bool {
		assignment, ok := node.GetParent().(*ast.AssignmentExpression)
		return ok && assignment.Right == node && (assignment.Operator == "&&=" || assignment.Operator == "||=" || assignment.Operator == "??=")
	}
	isInGenericContext := func(node ast.Node) bool {
		seenFunction := false
		for current := node.GetParent(); current != nil; current = current.GetParent() {
			switch c := current.(type) {
			case *ast.FunctionDeclaration:
				return false
			case *ast.FunctionExpression:
				if c.Body.Type() == "BlockStatement" || seenFunction {
					return false
				}
				seenFunction = true
			case *ast.ArrowFunctionExpression:
				if c.Body.Type() == "BlockStatement" || seenFunction {
					return false
				}
				seenFunction = true
			}
			var callee, typeArguments ast.Node
			var args []ast.Node
			switch c := current.(type) {
			case *ast.CallExpression:
				callee, typeArguments, args = c.Callee, c.TypeArguments, c.Arguments
			case *ast.NewExpression:
				callee, typeArguments, args = c.Callee, c.TypeArguments, c.Arguments
			default:
				continue
			}
			if typeArguments != nil {
				continue
			}
			if current.Type() == "CallExpression" && callee.Type() == "MemberExpression" && slices.Contains(args, node) {
				continue
			}
			if hasGenericCallSignature(checker.GetTypeAtLocation(services.ESTreeNodeToTSNode(callee))) {
				return true
			}
		}
		return false
	}
	hasPhantomTypeArgumentMismatch := func(node ast.Node, uncast, contextual *tsapi.Type) bool {
		return isInGenericContext(node) && (hasPhantomTypeArguments(uncast) || hasPhantomTypeArguments(contextual)) && !haveSameTypeArguments(uncast, contextual)
	}
	shouldSkipContextualTypeFallback := func(node ast.Node, castIsAny bool) bool {
		parent := node.GetParent()
		if castIsAny {
			return parent.Type() == "LogicalExpression" || isInGenericContext(node)
		}
		expression, _, _ := assertion(node)
		// Interpolated template literals can be widened to string while
		// contextual typing accepts them.
		if isTemplateLiteralWithExpressions(expression) {
			return true
		}
		if assertionSkipParentTypes[parent.Type()] || expression.Type() == "ArrayExpression" || isInDestructuringDeclaration(node) ||
			isPropertyInProblematicContext(node) || isAssignmentInNonStatementContext(node) || isRightHandSideOfLogicalAssignment(node) ||
			isArgumentToOverloadedFunction(node) {
			return true
		}
		if isInGenericContext(node) {
			return !conceptuallyLiteralTypes[getOriginalExpression(node).Type()] && parent.Type() != "Property"
		}
		return false
	}
	getUncastType := func(node ast.Node) *tsapi.Type {
		expression, _, _ := assertion(node)
		if isIIFE(expression) {
			callee := expression.(*ast.CallExpression).Callee
			signatures := checker.GetCallSignatures(services.GetTypeAtLocation(callee))
			if len(signatures) > 0 {
				returnType := checker.GetReturnTypeOfSignature(signatures[0])
				// TypeScript gives () => {} the return type undefined;
				// without an annotation it is void.
				if functionReturnType(callee) == nil && tu.IsTypeFlagSet(returnType, tsapi.TypeFlagsUndefined) {
					return checker.GetVoidType()
				}
				return returnType
			}
		}
		return services.GetTypeAtLocation(expression)
	}
	createAssertionFixer := func(node ast.Node) func(*linter.RuleFixer) []linter.Fix {
		return func(f *linter.RuleFixer) []linter.Fix {
			expression, typeAnnotation, _ := assertion(node)
			if node.Type() == "TSTypeAssertion" {
				opening := sc.GetTokenBefore(typeAnnotation, linter.Filter(func(t *linter.Token) bool { return t.Type == "Punctuator" && t.Value == "<" }))
				closing := sc.GetTokenAfter(typeAnnotation, linter.Filter(func(t *linter.Token) bool { return t.Type == "Punctuator" && t.Value == ">" }))
				if opening == nil || closing == nil {
					panic(linter.TypeError("Expected to find a < for the type annotation."))
				}
				// The operand takes the assertion's place, so a leading {,
				// function or class at the start of an expression statement,
				// or { at the start of an arrow function's body, needs
				// parentheses to stay an expression.
				first := sc.GetTokenAfter(closing)
				if first == nil {
					panic(linter.TypeError("Expected to find a operand for the type assertion."))
				}
				needsParens := tsutil.IsStartOfExpressionStatementNeedingParentheses(node, first) ||
					tsutil.IsStartOfArrowFunctionBodyNeedingParentheses(node, first, sc)
				var fixes []linter.Fix
				if needsParens {
					fixes = append(fixes, f.InsertTextBefore(node, "("))
				}
				fixes = append(fixes, f.RemoveRange(ast.Range{opening.Range[0], closing.Range[1]}))
				if needsParens {
					fixes = append(fixes, f.InsertTextAfter(node, ")"))
				}
				return fixes
			}
			asToken := sc.GetTokenAfter(expression, linter.Filter(func(t *linter.Token) bool { return t.Type == "Identifier" && t.Value == "as" }))
			if asToken == nil {
				panic(linter.TypeError("Expected to find a > for the type annotation."))
			}
			before := sc.GetTokenBefore(asToken, linter.IncludeComments())
			if before == nil {
				panic(linter.TypeError("Expected to find a comment for the as."))
			}
			return linter.Fixes(f.RemoveRange(ast.Range{before.Range[1], node.GetRange()[1]}))
		}
	}
	reportDoubleAssertionIfUnnecessary := func(node ast.Node, contextualType *tsapi.Type) {
		messageID := isDoubleAssertionUnnecessary(node, contextualType)
		if messageID == "" {
			return
		}
		ctx.Report(linter.ReportDescriptor{
			Node:      node,
			MessageID: messageID,
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				original := getOriginalExpression(node)
				text := sc.GetText(original)
				if arrow, ok := node.GetParent().(*ast.ArrowFunctionExpression); ok && original.Type() == "ObjectExpression" && arrow.Body == node {
					text = "(" + text + ")"
				}
				return linter.Fixes(f.ReplaceText(node, text))
			},
		})
	}

	return linter.Listeners{
		"TSAsExpression, TSTypeAssertion": func(node ast.Node) {
			expression, typeAnnotation, _ := assertion(node)
			if slices.Contains(options.TypesToIgnore, sc.GetText(typeAnnotation)) {
				return
			}
			castType := services.GetTypeAtLocation(node)
			castTypeIsLiteral := isTypeLiteral(castType)
			annotationIsConst := isConstAssertion(typeAnnotation)
			if !options.CheckLiteralConstAssertions && castTypeIsLiteral && annotationIsConst {
				return
			}
			uncastType := getUncastType(node)
			typeIsUnchanged := isTypeUnchanged(node, expression, uncastType, castType)
			wouldSameTypeBeInferred := !annotationIsConst
			if castTypeIsLiteral {
				wouldSameTypeBeInferred = isImplicitlyNarrowedLiteralDeclaration(node)
			}
			if typeIsUnchanged && wouldSameTypeBeInferred {
				if isGenericCallWithInferredTypeArguments(expression) {
					ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "contextuallyInferredTypeArguments"})
				} else {
					ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unnecessaryAssertion", Fix: createAssertionFixer(node)})
				}
				return
			}
			originalNode := services.ESTreeNodeToTSNode(node)
			parent := node.GetParent()
			castIsAny := tu.IsTypeFlagSet(castType, tsapi.TypeFlagsAny) && !assertionSkipParentTypes[parent.Type()]
			var contextualType *tsapi.Type
			if !shouldSkipContextualTypeFallback(node, castIsAny) {
				contextualType = checker.GetContextualType(originalNode, tsapi.ContextFlagsNone)
			}
			if contextualType != nil {
				contextualIsAny := tu.IsTypeFlagSet(contextualType, tsapi.TypeFlagsAny)
				args, isCall := callArguments(parent)
				isCallArgument := isCall && slices.Contains(args, node)
				anyInvolved := !containsAny(contextualType)
				if contextualIsAny {
					anyInvolved = isCallArgument && !containsAny(castType)
				}
				isNullishLiteralToUnion := false
				if castType.Flags()&tsapi.TypeFlagsUnion != 0 {
					switch e := expression.(type) {
					case *ast.Literal:
						isNullishLiteralToUnion = e.Value == nil && e.Regex == nil && e.Bigint == ""
					case *ast.Identifier:
						isNullishLiteralToUnion = e.Name == "undefined"
					}
				}
				if !annotationIsConst && !containsAny(uncastType) && anyInvolved &&
					!hasPhantomTypeArgumentMismatch(node, uncastType, contextualType) &&
					(castIsAny || !genericsMismatch(uncastType, contextualType)) &&
					(contextualIsAny || checker.IsTypeAssignableTo(uncastType, contextualType)) &&
					!isNullishLiteralToUnion {
					ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "contextuallyUnnecessary", Fix: createAssertionFixer(node)})
					return
				}
			}
			reportDoubleAssertionIfUnnecessary(node, contextualType)
		},
		"TSNonNullExpression": func(n ast.Node) {
			node := n.(*ast.TSNonNullExpression)
			removeExclamation := func(f *linter.RuleFixer) []linter.Fix {
				token := sc.GetLastToken(node, linter.Filter(func(t *linter.Token) bool { return t.Value == "!" }))
				if token == nil {
					panic(linter.TypeError("Expected to find a exclamation mark for the non-null assertion."))
				}
				return linter.Fixes(f.RemoveRange(token.Range))
			}
			if assignment, ok := node.GetParent().(*ast.AssignmentExpression); ok && assignment.Operator == "=" {
				if assignment.Left == ast.Node(node) {
					ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "contextuallyUnnecessary", Fix: removeExclamation})
				}
				// Other non-null assertions in assignments can change the
				// type flow of the code that follows.
				return
			}
			originalNode := services.ESTreeNodeToTSNode(node)
			constrainedType := tu.GetConstrainedTypeAtLocation(services, node.Expression)
			actualType := services.GetTypeAtLocation(node.Expression)
			// A generic constraint such as any is nullable while the type
			// parameter is not.
			if !tu.IsNullableType(constrainedType) && !tu.IsNullableType(actualType) {
				if node.Expression.Type() == "Identifier" && isPossiblyUsedBeforeAssigned(node.Expression) {
					return
				}
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unnecessaryAssertion", Fix: removeExclamation})
				return
			}
			// The type is nullable: report the assertion when the
			// receiver accepts the same nullable types. TypeScript may
			// still require the assertion of an unresolved type parameter
			// whose constraint is nullable.
			if constrainedType != actualType {
				return
			}
			contextualType := tu.GetContextualType(checker, originalNode)
			if contextualType == nil {
				return
			}
			if tu.IsTypeFlagSet(constrainedType, tsapi.TypeFlagsUnknown) && !tu.IsTypeFlagSet(contextualType, tsapi.TypeFlagsUnknown) {
				return
			}
			validFor := func(flag tsapi.TypeFlags) bool {
				return !tu.IsTypeFlagSet(constrainedType, flag) || tu.IsTypeFlagSet(contextualType, flag)
			}
			if validFor(tsapi.TypeFlagsUndefined) && validFor(tsapi.TypeFlagsNull) && validFor(tsapi.TypeFlagsVoid) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "contextuallyUnnecessary", Fix: removeExclamation})
			}
		},
	}
}

// functionReturnType returns the return type annotation of a function
// expression or arrow function.
func functionReturnType(node ast.Node) ast.Node {
	switch n := node.(type) {
	case *ast.FunctionExpression:
		return n.ReturnType
	case *ast.ArrowFunctionExpression:
		return n.ReturnType
	}
	return nil
}
