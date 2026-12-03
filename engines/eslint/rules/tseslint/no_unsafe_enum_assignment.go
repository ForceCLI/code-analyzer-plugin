package tseslint

import (
	"slices"
	"sort"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-unsafe-enum-assignment", noUnsafeEnumAssignment) }

var enumAssigningOperators = []string{"=", "&&=", "&=", "??=", "^=", "|=", "||="}

var enumBitwiseOperators = []string{"&", "^", "|"}

// maximumEnumAssignmentDepth is the depth to which type arguments, element
// types and properties are compared.
const maximumEnumAssignmentDepth = 5

// noUnsafeEnumAssignment ports no-unsafe-enum-assignment (typescript-eslint
// 8.74.0): a value of a number or string type that shares no enum type with
// the enum type of the location it is assigned, passed, returned or
// asserted to, or a mutation of an enum-typed location.
func noUnsafeEnumAssignment(ctx *linter.RuleContext) linter.Listeners {
	services := tu.GetParserServices(ctx)
	checker := services.Checker()
	a := &enumAssignmentAnalysis{
		checker:            checker,
		genericTypes:       map[*tsapi.Type]bool{},
		topLevelMismatches: map[[2]*tsapi.Type]bool{},
	}
	checkedNodes := map[ast.Node]bool{}

	report := func(node ast.Node, messageID string, receiverTypes []*tsapi.Type) {
		ctx.Report(linter.ReportDescriptor{
			Node:      node,
			MessageID: messageID,
			Data:      map[string]any{"enumNames": a.describeEnumTypes(receiverTypes)},
		})
	}

	// Literals inside a value that was reported are not reported again by
	// their own listeners: const value: T = [Fruit.Apple, 1] as const;
	var markChecked func(node ast.Node)
	markChecked = func(node ast.Node) {
		checkedNodes[node] = true
		switch n := node.(type) {
		case *ast.ArrayExpression:
			for _, element := range n.Elements {
				if element != nil {
					markChecked(element)
				}
			}
		case *ast.ConditionalExpression:
			markChecked(n.Consequent)
			markChecked(n.Alternate)
		case *ast.LogicalExpression:
			markChecked(n.Left)
			markChecked(n.Right)
		case *ast.ObjectExpression:
			for _, property := range n.Properties {
				markChecked(property)
			}
		case *ast.Property:
			markChecked(n.Value)
		case *ast.SpreadElement:
			markChecked(n.Argument)
		case *ast.TSAsExpression:
			markChecked(n.Expression)
		case *ast.TSNonNullExpression:
			markChecked(n.Expression)
		case *ast.TSSatisfiesExpression:
			markChecked(n.Expression)
		case *ast.TSTypeAssertion:
			markChecked(n.Expression)
		}
	}

	getContextualType := func(node ast.Node) *tsapi.Type {
		return checker.GetContextualType(services.ESTreeNodeToTSNode(node), tsapi.ContextFlagsNone)
	}

	// Bitwise combinations of an enum's own members are its bit flags:
	// const readWrite: Flags = Flags.Read | Flags.Write;
	var isSafeEnumBitwiseExpression func(node ast.Node, receiverType *tsapi.Type) bool
	isSafeEnumBitwiseExpression = func(node ast.Node, receiverType *tsapi.Type) bool {
		isSafeOperand := func(operand ast.Node) bool {
			return isSafeEnumBitwiseExpression(operand, receiverType) ||
				!a.isMismatchedEnumAssignmentTypes(services.GetTypeAtLocation(operand), receiverType)
		}
		switch n := node.(type) {
		case *ast.BinaryExpression:
			return slices.Contains(enumBitwiseOperators, n.Operator) && isSafeOperand(n.Left) && isSafeOperand(n.Right)
		case *ast.UnaryExpression:
			return n.Operator == "~" && isSafeOperand(n.Argument)
		}
		return false
	}

	isUnsafeAssignment := func(senderNode ast.Node, receiverType, senderType *tsapi.Type) bool {
		if senderType == nil {
			senderType = services.GetTypeAtLocation(senderNode)
		}
		return a.hasEnumAssignmentMismatch(senderType, receiverType) && !isSafeEnumBitwiseExpression(senderNode, receiverType)
	}

	// checkAssignment leaves object and array literals to the listeners of
	// their properties and elements: const box: { fruit: Fruit } = { fruit: 1 };
	checkAssignment := func(receiverType *tsapi.Type, senderNode, reportingNode ast.Node, messageID string, senderType *tsapi.Type) {
		switch senderNode.(type) {
		case *ast.ArrayExpression, *ast.ObjectExpression:
			return
		}
		if !isUnsafeAssignment(senderNode, receiverType, senderType) {
			return
		}
		report(reportingNode, messageID, []*tsapi.Type{receiverType})
		markChecked(senderNode)
	}

	checkArguments := func(node ast.Node, args []ast.Node) {
		signature := tu.NewFunctionSignature(checker, services.ESTreeNodeToTSNode(node))
		if _, ok := node.(*ast.TaggedTemplateExpression); ok {
			// The first parameter receives the template's strings.
			signature.GetNextParameterType()
		}
		for _, argument := range args {
			if spread, ok := argument.(*ast.SpreadElement); ok {
				spreadType := services.GetTypeAtLocation(spread.Argument)
				// takesFruits(...[Fruit.Apple, 1]);
				if tsapi.IsTupleType(spreadType) {
					var mismatched []*tsapi.Type
					for _, elementType := range checker.GetTypeArguments(spreadType) {
						parameterType := signature.GetNextParameterType()
						if parameterType != nil && a.hasEnumAssignmentMismatch(elementType, parameterType) {
							mismatched = append(mismatched, parameterType)
						}
					}
					if len(mismatched) > 0 {
						report(argument, "unsafeEnumArgument", mismatched)
					}
					var combinedFlags tsapi.ElementFlags
					for _, flags := range spreadType.Target().AsTupleType().ElementFlags() {
						combinedFlags |= flags
					}
					if combinedFlags&tsapi.ElementFlagsVariable != 0 {
						signature.ConsumeRemainingArguments()
					}
					continue
				}
			}
			// takesFruit(1); takesFruits(...numbers);
			if parameterType := signature.GetNextParameterType(); parameterType != nil {
				checkAssignment(parameterType, argument, argument, "unsafeEnumArgument", nil)
			}
		}
	}

	// getHeritageMemberTypes is the types of the members of the same name
	// of the class's base class and implemented interfaces.
	getHeritageMemberTypes := func(node ast.Node) []*tsapi.Type {
		memberName, ok := tsutil.GetStaticMemberAccessValue(node, ctx.SourceCode)
		if !ok {
			return nil
		}
		classNode := services.ESTreeNodeToTSNode(node).Parent
		var clauses *tsapi.NodeList
		switch classNode.Kind {
		case tsapi.KindClassDeclaration:
			clauses = classNode.AsClassDeclaration().HeritageClauses
		case tsapi.KindClassExpression:
			clauses = classNode.AsClassExpression().HeritageClauses
		}
		if clauses == nil {
			return nil
		}
		var types []*tsapi.Type
		for _, clause := range clauses.Nodes {
			for _, heritageType := range clause.AsHeritageClause().Types.Nodes {
				if memberSymbol := checker.GetPropertyOfType(checker.GetTypeAtLocation(heritageType), memberName); memberSymbol != nil {
					types = append(types, checker.GetTypeOfSymbol(memberSymbol))
				}
			}
		}
		return types
	}

	// Class members are not contextually typed by the members they
	// implement or override, so those types are checked as well:
	// class Basket implements HasFruit { fruit = 1; }
	checkClassMember := func(node, value ast.Node) {
		heritageMemberTypes := getHeritageMemberTypes(node)
		if len(heritageMemberTypes) > 0 && !slices.ContainsFunc(heritageMemberTypes, func(t *tsapi.Type) bool { return !isUnsafeAssignment(value, t, nil) }) {
			report(node, "unsafeEnumAssignment", heritageMemberTypes)
			markChecked(value)
			return
		}
		checkAssignment(services.GetTypeAtLocation(node), value, node, "unsafeEnumAssignment", nil)
	}

	checkMutation := func(targetNode, reportingNode ast.Node) {
		targetType := services.GetTypeAtLocation(targetNode)
		if len(getEnumTypes(checker, a.constraintType(targetType))) > 0 {
			report(reportingNode, "unsafeEnumMutation", []*tsapi.Type{targetType})
		}
	}

	checkReturn := func(returnNode, reportingNode ast.Node) {
		var functionNode ast.Node
		async := false
		for current := returnNode.GetParent(); current != nil && functionNode == nil; current = current.GetParent() {
			switch f := current.(type) {
			case *ast.ArrowFunctionExpression:
				functionNode, async = f, f.Async
			case *ast.FunctionDeclaration:
				functionNode, async = f, f.Async
			case *ast.FunctionExpression:
				functionNode, async = f, f.Async
			}
		}
		if functionNode == nil {
			// return 1;
			return
		}
		signature := checker.GetSignatureFromDeclaration(services.ESTreeNodeToTSNode(functionNode))
		if signature == nil {
			panic(linter.TypeError("Expected the function to have a signature."))
		}
		receiverType := checker.GetReturnTypeOfSignature(signature)
		senderType := services.GetTypeAtLocation(returnNode)
		// async function getFruit(): Promise<Fruit> { return Promise.resolve(1); }
		if async {
			receiverType = checker.GetAwaitedType(receiverType)
			senderType = checker.GetAwaitedType(senderType)
		}
		if receiverType != nil && senderType != nil {
			checkAssignment(receiverType, returnNode, reportingNode, "unsafeEnumReturn", senderType)
		}
	}

	checkTypeAssertion := func(node, expression, typeAnnotation ast.Node) {
		checkAssignment(services.GetTypeAtLocation(typeAnnotation), expression, node, "unsafeEnumAssertion", nil)
	}

	return linter.Listeners{
		"AccessorProperty[value != null]": func(n ast.Node) {
			checkClassMember(n, n.(*ast.AccessorProperty).Value)
		},
		"PropertyDefinition[value != null]": func(n ast.Node) {
			checkClassMember(n, n.(*ast.PropertyDefinition).Value)
		},
		"ArrayExpression": func(n ast.Node) {
			if checkedNodes[n] {
				return
			}
			// const fruits: Fruit[] = [1, ...numbers];
			for _, element := range n.(*ast.ArrayExpression).Elements {
				if element == nil {
					continue
				}
				if receiverType := getContextualType(element); receiverType != nil {
					checkAssignment(receiverType, element, element, "unsafeEnumAssignment", nil)
				}
			}
		},
		"ArrowFunctionExpression": func(n ast.Node) {
			node := n.(*ast.ArrowFunctionExpression)
			if _, ok := node.Body.(*ast.BlockStatement); !ok {
				checkReturn(node.Body, node.Body)
			}
		},
		"AssignmentExpression": func(n ast.Node) {
			node := n.(*ast.AssignmentExpression)
			if slices.Contains(enumAssigningOperators, node.Operator) {
				checkAssignment(services.GetTypeAtLocation(node.Left), node.Right, node, "unsafeEnumAssignment", nil)
			} else {
				checkMutation(node.Left, node)
			}
		},
		"AssignmentPattern": func(n ast.Node) {
			node := n.(*ast.AssignmentPattern)
			checkAssignment(services.GetTypeAtLocation(node.Left), node.Right, node, "unsafeEnumAssignment", nil)
		},
		"CallExpression": func(n ast.Node) {
			checkArguments(n, n.(*ast.CallExpression).Arguments)
		},
		"NewExpression": func(n ast.Node) {
			checkArguments(n, n.(*ast.NewExpression).Arguments)
		},
		"JSXAttribute > JSXExpressionContainer > :not(JSXEmptyExpression)": func(n ast.Node) {
			if receiverType := getContextualType(n); receiverType != nil {
				checkAssignment(receiverType, n, n, "unsafeEnumAssignment", nil)
			}
		},
		"MemberExpression[computed = true]": func(n ast.Node) {
			node := n.(*ast.MemberExpression)
			var receiverTypes []*tsapi.Type
			expression := services.ESTreeNodeToTSNode(node).AsElementAccessExpression().Expression
			if symbol := checker.GetSymbolAtLocation(expression); symbol != nil {
				for _, declaration := range symbol.Declarations {
					receiverTypes = append(receiverTypes, getMappedKeyConstraintTypes(checker, declaration)...)
				}
			}
			if !slices.ContainsFunc(receiverTypes, func(t *tsapi.Type) bool { return len(getEnumTypes(checker, t)) > 0 }) {
				return
			}
			// declare const foo: { [key in Fruit]: string }; foo[0];
			senderType := services.GetTypeAtLocation(node.Property)
			allMismatched := !slices.ContainsFunc(receiverTypes, func(receiverType *tsapi.Type) bool {
				return !(a.hasEnumAssignmentMismatch(senderType, receiverType) || !checker.IsTypeAssignableTo(senderType, receiverType))
			})
			if allMismatched {
				report(node.Property, "unsafeEnumAccess", receiverTypes)
			}
		},
		"ObjectExpression": func(n ast.Node) {
			if checkedNodes[n] {
				return
			}
			// const box: { fruit: Fruit } = { fruit: 1, ...source };
			for _, property := range n.(*ast.ObjectExpression).Properties {
				receiverNode, senderNode := ast.Node(nil), ast.Node(nil)
				switch p := property.(type) {
				case *ast.SpreadElement:
					receiverNode, senderNode = n, p.Argument
				case *ast.Property:
					receiverNode, senderNode = p.Value, p.Value
				default:
					continue
				}
				if receiverType := getContextualType(receiverNode); receiverType != nil {
					checkAssignment(receiverType, senderNode, property, "unsafeEnumAssignment", nil)
				}
			}
		},
		"ReturnStatement": func(n ast.Node) {
			if argument := n.(*ast.ReturnStatement).Argument; argument != nil {
				checkReturn(argument, n)
			}
		},
		"TaggedTemplateExpression": func(n ast.Node) {
			node := n.(*ast.TaggedTemplateExpression)
			checkArguments(node, node.Quasi.(*ast.TemplateLiteral).Expressions)
		},
		"TSAsExpression": func(n ast.Node) {
			node := n.(*ast.TSAsExpression)
			checkTypeAssertion(node, node.Expression, node.TypeAnnotation)
		},
		"TSTypeAssertion": func(n ast.Node) {
			node := n.(*ast.TSTypeAssertion)
			checkTypeAssertion(node, node.Expression, node.TypeAnnotation)
		},
		"UpdateExpression": func(n ast.Node) {
			checkMutation(n.(*ast.UpdateExpression).Argument, n)
		},
		"VariableDeclarator[init != null]": func(n ast.Node) {
			node := n.(*ast.VariableDeclarator)
			checkAssignment(services.GetTypeAtLocation(node.ID), node.Init, node, "unsafeEnumAssignment", nil)
		},
	}
}

// enumAssignmentAnalysis holds the checker and the memoized results of
// no-unsafe-enum-assignment's type comparisons, which upstream keeps in
// module-level WeakMaps keyed by type.
type enumAssignmentAnalysis struct {
	checker            *tsapi.Checker
	genericTypes       map[*tsapi.Type]bool
	topLevelMismatches map[[2]*tsapi.Type]bool
}

func (a *enumAssignmentAnalysis) constraintType(t *tsapi.Type) *tsapi.Type {
	if constraint := a.checker.GetBaseConstraintOfType(t); constraint != nil {
		return constraint
	}
	return t
}

func (a *enumAssignmentAnalysis) typeArguments(t *tsapi.Type) []*tsapi.Type {
	if tu.IsTypeReference(t) {
		return a.checker.GetTypeArguments(t)
	}
	return nil
}

func (a *enumAssignmentAnalysis) isGenericType(t *tsapi.Type) bool {
	if generic, ok := a.genericTypes[t]; ok {
		return generic
	}
	a.genericTypes[t] = false
	generic := tu.IsTypeFlagSet(t, tsapi.TypeFlagsInstantiable)
	if !generic {
		var parts []*tsapi.Type
		if t.Flags()&(tsapi.TypeFlagsUnion|tsapi.TypeFlagsIntersection) != 0 {
			parts = append(parts, t.Types()...)
		}
		parts = append(parts, tu.AliasTypeArguments(t)...)
		parts = append(parts, a.typeArguments(t)...)
		generic = slices.ContainsFunc(parts, a.isGenericType)
	}
	a.genericTypes[t] = generic
	return generic
}

func (a *enumAssignmentAnalysis) hasEnumAssignmentMismatch(senderType, receiverType *tsapi.Type) bool {
	key := [2]*tsapi.Type{senderType, receiverType}
	if mismatch, ok := a.topLevelMismatches[key]; ok {
		return mismatch
	}
	mismatch := a.hasDeepEnumAssignmentMismatch(senderType, receiverType, map[[2]*tsapi.Type]bool{}, 0, false)
	a.topLevelMismatches[key] = mismatch
	return mismatch
}

func (a *enumAssignmentAnalysis) hasDeepEnumAssignmentMismatch(senderType, receiverType *tsapi.Type, visited map[[2]*tsapi.Type]bool, depth int, withinGenericMembers bool) bool {
	if depth > maximumEnumAssignmentDepth {
		return false
	}
	sender := a.constraintType(senderType)
	receiver := a.constraintType(receiverType)
	if sender == receiver {
		return false
	}
	// Recursive types would otherwise be visited endlessly.
	key := [2]*tsapi.Type{sender, receiver}
	if visited[key] {
		return false
	}
	visited[key] = true

	if a.isMismatchedEnumAssignmentTypes(sender, receiver) {
		return true
	}

	// Set<number> -> Set<Fruit>
	senderTypeArguments := a.typeArguments(sender)
	receiverTypeArguments := a.typeArguments(receiver)
	if len(senderTypeArguments) == len(receiverTypeArguments) {
		for i, senderTypeArgument := range senderTypeArguments {
			if a.hasDeepEnumAssignmentMismatch(senderTypeArgument, receiverTypeArguments[i], visited, depth+1, withinGenericMembers) {
				return true
			}
		}
	}

	// Members of generic types can instantiate ever larger generic types.
	generic := a.isGenericType(sender) || a.isGenericType(receiver)
	if generic && withinGenericMembers {
		return false
	}

	// [number, Fruit] -> Fruit[]
	senderElementType := a.checker.GetNumberIndexType(sender)
	receiverElementType := a.checker.GetNumberIndexType(receiver)
	if senderElementType != nil && receiverElementType != nil &&
		a.hasDeepEnumAssignmentMismatch(senderElementType, receiverElementType, visited, depth+1, generic || withinGenericMembers) {
		return true
	}

	// { fruit: number } -> { fruit: Fruit }
	for _, receiverProperty := range a.checker.GetPropertiesOfType(receiver) {
		senderProperty := a.checker.GetPropertyOfType(sender, receiverProperty.Name)
		if senderProperty != nil && a.hasDeepEnumAssignmentMismatch(a.checker.GetTypeOfSymbol(senderProperty), a.checker.GetTypeOfSymbol(receiverProperty), visited, depth+1, generic || withinGenericMembers) {
			return true
		}
	}
	return false
}

// getMappedKeyConstraintTypes is the key types of a declaration's mapped
// type ({ [key in Fruit]: string } gives Fruit) or the computed keys of
// its type literal ({ [Fruit.Apple]: string } gives Fruit.Apple).
func getMappedKeyConstraintTypes(c *tsapi.Checker, declaration *tsapi.Node) []*tsapi.Type {
	switch declaration.Kind {
	case tsapi.KindGetAccessor, tsapi.KindParameter, tsapi.KindPropertyDeclaration, tsapi.KindPropertySignature, tsapi.KindVariableDeclaration:
	default:
		return nil
	}
	typeNode := declaration.Type()
	if typeNode == nil {
		return nil
	}
	switch typeNode.Kind {
	case tsapi.KindMappedType:
		constraint := typeNode.AsMappedTypeNode().TypeParameter.AsTypeParameterDeclaration().Constraint
		if constraint == nil {
			panic(linter.TypeError("Expected the mapped type parameter to have a constraint."))
		}
		return []*tsapi.Type{c.GetTypeFromTypeNode(constraint)}
	case tsapi.KindTypeLiteral:
		var types []*tsapi.Type
		for _, member := range typeNode.Members() {
			if name := member.Name(); name != nil && name.Kind == tsapi.KindComputedPropertyName {
				types = append(types, c.GetTypeAtLocation(name.AsComputedPropertyName().Expression))
			}
		}
		return types
	}
	return nil
}

// describeEnumTypes is the names of the enum types of the types, their
// type arguments, element types and properties, quoted, sorted and joined
// with ", " ([Fruit, Set<Vegetable>] gives 'Fruit', 'Vegetable').
func (a *enumAssignmentAnalysis) describeEnumTypes(types []*tsapi.Type) string {
	enumNames := map[string]bool{}
	visited := map[*tsapi.Type]bool{}
	var visit func(t *tsapi.Type)
	visit = func(t *tsapi.Type) {
		constrained := a.constraintType(t)
		if visited[constrained] {
			return
		}
		visited[constrained] = true
		for _, enumType := range getEnumTypes(a.checker, constrained) {
			enumNames[a.checker.TypeToString(enumType)] = true
		}
		for _, typeArgument := range a.typeArguments(constrained) {
			visit(typeArgument)
		}
		if elementType := a.checker.GetNumberIndexType(constrained); elementType != nil {
			visit(elementType)
		}
		for _, property := range a.checker.GetPropertiesOfType(constrained) {
			visit(a.checker.GetTypeOfSymbol(property))
		}
	}
	for _, t := range types {
		visit(t)
	}
	names := make([]string, 0, len(enumNames))
	for name := range enumNames {
		names = append(names, "'"+name+"'")
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

// getEnumValueType is enum-utils's getEnumValueType: the kind of an enum
// value's type (TypeFlagsNumber or TypeFlagsString), or 0.
func getEnumValueType(t *tsapi.Type) tsapi.TypeFlags {
	if !tu.HasTypeFlags(t, tsapi.TypeFlagsEnumLike) {
		return 0
	}
	if tu.HasTypeFlags(t, tsapi.TypeFlagsNumberLiteral) {
		return tsapi.TypeFlagsNumber
	}
	return tsapi.TypeFlagsString
}

func (a *enumAssignmentAnalysis) isMismatchedEnumAssignmentTypes(senderType, receiverType *tsapi.Type) bool {
	receiverEnumTypes := getEnumTypes(a.checker, receiverType)
	receiverParts := tu.UnionConstituents(receiverType)
	hasNumberEnum, hasStringEnum := false, false
	var receiverNonEnumParts []*tsapi.Type
	for _, part := range receiverParts {
		switch getEnumValueType(part) {
		case tsapi.TypeFlagsNumber:
			hasNumberEnum = true
		case tsapi.TypeFlagsString:
			hasStringEnum = true
		}
		if len(getEnumTypes(a.checker, part)) == 0 {
			receiverNonEnumParts = append(receiverNonEnumParts, part)
		}
	}
	return slices.ContainsFunc(tu.UnionConstituents(senderType), func(senderPart *tsapi.Type) bool {
		// const fruit: Fruit = 1;
		if !(hasNumberEnum && tu.IsNumberLike(senderPart) || hasStringEnum && tu.IsStringLike(senderPart)) {
			return false
		}
		// const fruit: Fruit = Fruit.Apple;
		senderEnumTypes := getEnumTypes(a.checker, senderPart)
		if slices.ContainsFunc(receiverEnumTypes, func(t *tsapi.Type) bool { return slices.Contains(senderEnumTypes, t) }) {
			return false
		}
		// const fruitOrNumber: Fruit | number = 1;
		return !slices.ContainsFunc(receiverNonEnumParts, func(part *tsapi.Type) bool { return a.checker.IsTypeAssignableTo(senderPart, part) })
	})
}
