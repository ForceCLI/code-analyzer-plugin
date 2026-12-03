package tseslint

import (
	"math"
	"slices"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-unnecessary-type-parameters", noUnnecessaryTypeParameters) }

var unnecessaryTypeParametersFunctionSelector = strings.Join([]string{
	"ArrowFunctionExpression[typeParameters]",
	"FunctionDeclaration[typeParameters]",
	"FunctionExpression[typeParameters]",
	"TSCallSignatureDeclaration[typeParameters]",
	"TSConstructorType[typeParameters]",
	"TSDeclareFunction[typeParameters]",
	"TSEmptyBodyFunctionExpression[typeParameters]",
	"TSFunctionType[typeParameters]",
	"TSMethodSignature[typeParameters]",
}, ", ")

// presentPropNode returns the node of an ESTree property, or nil.
func presentPropNode(n ast.Node, name string) ast.Node {
	if node := propNode(n, name); !isNilNode(node) {
		return node
	}
	return nil
}

// noUnnecessaryTypeParameters ports no-unnecessary-type-parameters.
func noUnnecessaryTypeParameters(ctx *linter.RuleContext) linter.Listeners {
	services := tu.GetParserServices(ctx)
	sc := ctx.SourceCode

	checkNode := func(node ast.Node, descriptor string) {
		tsNode := services.ESTreeNodeToTSNode(node)
		checker := services.Checker()
		var counts map[*tsapi.Node]int
		sc := sc
		declScope := sc.GetScope(node)
		startOfBody := math.MaxInt
		if body := presentPropNode(node, "body"); body != nil {
			startOfBody = body.GetRange()[0]
		} else if returnType := presentPropNode(node, "returnType"); returnType != nil {
			startOfBody = returnType.GetRange()[1]
		}
		for _, typeParameter := range tsNode.TypeParameters() {
			esTypeParameter := services.TSNodeToESTreeNode(typeParameter).(*ast.TSTypeParameter)
			name := esTypeParameter.Name.(*ast.Identifier).Name
			variable := declScope.Set[name]
			if variable == nil || !variable.IsTypeVariable() {
				panic(linter.TypeError("Non-null Assertion Failed: Type parameter should be present in scope's variables."))
			}
			if isTypeParameterRepeatedInAST(esTypeParameter, name, variable.References, startOfBody) {
				continue
			}
			if counts == nil {
				counts = countTypeParameterUsage(checker, tsNode)
			}
			identifierCounts := counts[typeParameter.Name()]
			if identifierCounts == 0 || identifierCounts > 2 {
				continue
			}
			uses := "used only once"
			if identifierCounts == 1 {
				uses = "never used"
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      esTypeParameter,
				MessageID: "sole",
				Data:      map[string]any{"name": typeParameter.Name().Text(), "descriptor": descriptor, "uses": uses},
				Suggest: []linter.SuggestionDescriptor{{
					MessageID: "replaceUsagesWithConstraint",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return replaceTypeParameterWithConstraint(f, sc, node, esTypeParameter, variable)
					},
				}},
			})
		}
	}
	return linter.Listeners{
		unnecessaryTypeParametersFunctionSelector: func(n ast.Node) { checkNode(n, "function") },
		"ClassDeclaration[typeParameters], ClassExpression[typeParameters]": func(n ast.Node) {
			checkNode(n, "class")
		},
	}
}

// replaceTypeParameterWithConstraint is the fix of the suggestion
// replaceUsagesWithConstraint.
func replaceTypeParameterWithConstraint(f *linter.RuleFixer, sc *linter.SourceCode, node ast.Node, esTypeParameter *ast.TSTypeParameter, variable *scope.Variable) []linter.Fix {
	var fixes []linter.Fix
	constraint := esTypeParameter.Constraint
	constraintText := "unknown"
	if constraint != nil {
		if _, isAny := constraint.(*ast.TSAnyKeyword); !isAny {
			constraintText = sc.GetText(constraint)
		}
	}
	// A constraint whose operators bind more weakly than the type around
	// the reference is parenthesized: T[] with T extends () => number gives
	// (() => number)[].
	isWeakPrecedenceConstraint := false
	switch constraint.(type) {
	case *ast.TSUnionType, *ast.TSIntersectionType, *ast.TSConditionalType, *ast.TSTypeOperator, *ast.TSFunctionType, *ast.TSConstructorType:
		isWeakPrecedenceConstraint = true
	}
	for _, reference := range variable.References {
		if !reference.IsTypeReference {
			continue
		}
		referenceNode := reference.Identifier
		grandparent := referenceNode.GetParent().GetParent()
		if grandparent == nil {
			panic(linter.TypeError("Expected node to have a parent."))
		}
		isWeakPrecedenceTypeParent := false
		switch grandparent.(type) {
		case *ast.TSArrayType, *ast.TSIndexedAccessType, *ast.TSIntersectionType, *ast.TSUnionType, *ast.TSConditionalType, *ast.TSTypeOperator, *ast.TSOptionalType:
			isWeakPrecedenceTypeParent = true
		}
		if isWeakPrecedenceConstraint && isWeakPrecedenceTypeParent {
			fixes = append(fixes, f.ReplaceText(referenceNode.GetParent(), "("+constraintText+")"))
		} else {
			fixes = append(fixes, f.ReplaceText(referenceNode.GetParent(), constraintText))
		}
	}
	typeParamsNode, _ := presentPropNode(node, "typeParameters").(*ast.TSTypeParameterDeclaration)
	if typeParamsNode == nil {
		panic(linter.TypeError("Non-null Assertion Failed: node should have type parameters"))
	}
	if len(typeParamsNode.Params) == 1 {
		return append(fixes, f.Remove(typeParamsNode))
	}
	isComma := linter.Filter(func(t *linter.Token) bool { return t.Value == "," })
	if slices.Index(typeParamsNode.Params, ast.Node(esTypeParameter)) == 0 {
		commaAfter := sc.GetTokenAfter(esTypeParameter, isComma)
		if commaAfter == nil {
			panic(linter.TypeError("Non-null Assertion Failed: Expected to find a comma for the type parameter list."))
		}
		tokenAfterComma := sc.GetTokenAfter(commaAfter, linter.IncludeComments())
		if tokenAfterComma == nil {
			panic(linter.TypeError("Non-null Assertion Failed: Expected to find a token for the type parameter list."))
		}
		return append(fixes, f.RemoveRange(ast.Range{esTypeParameter.GetRange()[0], tokenAfterComma.Range[0]}))
	}
	commaBefore := sc.GetTokenBefore(esTypeParameter, isComma)
	if commaBefore == nil {
		panic(linter.TypeError("Non-null Assertion Failed: Expected to find a comma for the type parameter list."))
	}
	return append(fixes, f.RemoveRange(ast.Range{commaBefore.Range[0], esTypeParameter.GetRange()[1]}))
}

func isTypeParameterRepeatedInAST(node *ast.TSTypeParameter, name string, references []*scope.Reference, startOfBody int) bool {
	total := 0
	r := node.GetRange()
	for _, reference := range references {
		ir := reference.Identifier.GetRange()
		// References inside the type parameter's definition don't count,
		// nor those outside the declaring signature.
		if ir[0] < r[1] && ir[1] > r[0] {
			continue
		}
		if ir[0] > startOfBody {
			continue
		}
		if id, ok := reference.Identifier.(*ast.Identifier); !reference.IsTypeReference || !ok || id.Name != name {
			continue
		}
		// A type parameter used as a type argument is reused, except as
		// the element type of Array and ReadonlyArray, which the
		// type-aware phase checks.
		if ref, ok := reference.Identifier.GetParent().(*ast.TSTypeReference); ok {
			grandparent := skipConstituentsUpward(ref.GetParent())
			if inst, ok := grandparent.(*ast.TSTypeParameterInstantiation); ok && slices.Contains(inst.Params, ast.Node(ref)) {
				isArray := false
				if outer, ok := inst.GetParent().(*ast.TSTypeReference); ok {
					if id, ok := outer.TypeName.(*ast.Identifier); ok && (id.Name == "Array" || id.Name == "ReadonlyArray") {
						isArray = true
					}
				}
				if !isArray {
					return true
				}
			}
		}
		total++
		if total >= 2 {
			return true
		}
	}
	return false
}

func skipConstituentsUpward(node ast.Node) ast.Node {
	switch node.(type) {
	case *ast.TSIntersectionType, *ast.TSUnionType:
		return skipConstituentsUpward(node.GetParent())
	}
	return node
}

// countTypeParameterUsage counts the uses of type parameters in the
// inferred types of a function, or of all members of a class, by the
// node of the type parameter's name.
func countTypeParameterUsage(checker *tsapi.Checker, node *tsapi.Node) map[*tsapi.Node]int {
	counts := map[*tsapi.Node]int{}
	if node.Kind == tsapi.KindClassDeclaration || node.Kind == tsapi.KindClassExpression {
		for _, typeParameter := range node.TypeParameters() {
			collectTypeParameterUsageCounts(checker, typeParameter, counts, true)
		}
		for _, member := range node.Members() {
			collectTypeParameterUsageCounts(checker, member, counts, true)
		}
	} else {
		collectTypeParameterUsageCounts(checker, node, counts, false)
	}
	return counts
}

func collectTypeParameterUsageCounts(checker *tsapi.Checker, node *tsapi.Node, foundIdentifierUsages map[*tsapi.Node]int, fromClass bool) {
	// visitedSymbolLists holds the property lists visited, by their
	// backing array: the checker returns the list it keeps for a type, and
	// upstream compares the lists by identity.
	type symbolList struct {
		first **tsapi.Symbol
		n     int
	}
	visitedSymbolLists := map[symbolList]bool{}
	nodeType := checker.GetTypeAtLocation(node)
	typeUsages := map[*tsapi.Type]int{}
	visitedConstraints := map[*tsapi.Node]bool{}
	functionLikeType := false
	visitedDefault := false

	incrementIdentifierCount := func(id *tsapi.Node, assumeMultipleUses bool) {
		if assumeMultipleUses {
			foundIdentifierUsages[id] += 2
		} else {
			foundIdentifierUsages[id]++
		}
	}
	var visitType func(t *tsapi.Type, assumeMultipleUses, isReturnType bool)
	visitSignature := func(signature *tsapi.Signature) {
		if signature == nil {
			return
		}
		if this := signature.ThisParameter(); this != nil {
			visitType(checker.GetTypeOfSymbol(this), false, false)
		}
		for _, parameter := range signature.Parameters() {
			visitType(checker.GetTypeOfSymbol(parameter), false, false)
		}
		for _, typeParameter := range signature.TypeParameters() {
			visitType(typeParameter, false, false)
		}
		var returned *tsapi.Type
		if predicate := checker.GetTypePredicateOfSignature(signature); predicate != nil {
			returned = predicate.Type()
		}
		if returned == nil {
			returned = checker.GetReturnTypeOfSignature(signature)
		}
		visitType(returned, false, true)
	}
	visitSymbolsListOnce := func(symbols []*tsapi.Symbol, assumeMultipleUses bool) {
		if len(symbols) == 0 {
			return
		}
		key := symbolList{&symbols[0], len(symbols)}
		if visitedSymbolLists[key] {
			return
		}
		visitedSymbolLists[key] = true
		for _, symbol := range symbols {
			visitType(checker.GetTypeOfSymbol(symbol), assumeMultipleUses, false)
		}
	}
	visitTypesList := func(types []*tsapi.Type, assumeMultipleUses bool) {
		for _, t := range types {
			visitType(t, assumeMultipleUses, false)
		}
	}
	visitType = func(t *tsapi.Type, assumeMultipleUses, isReturnType bool) {
		// Seeing the same type more than 9 times indicates a likely
		// recursive type.
		if t == nil {
			return
		}
		typeUsages[t]++
		if typeUsages[t] > 9 {
			return
		}
		flags := t.Flags()
		switch {
		case flags&tsapi.TypeFlagsTypeParameter != 0:
			symbol := t.Symbol()
			if symbol == nil || len(symbol.Declarations) == 0 {
				return
			}
			declaration := symbol.Declarations[0]
			if name := declaration.Name(); name != nil {
				incrementIdentifierCount(name, assumeMultipleUses)
			}
			if declaration.Kind != tsapi.KindTypeParameter {
				return
			}
			decl := declaration.AsTypeParameterDeclaration()
			if decl.Constraint != nil && !visitedConstraints[decl.Constraint] {
				visitedConstraints[decl.Constraint] = true
				visitType(checker.GetTypeAtLocation(decl.Constraint), false, false)
			}
			if decl.DefaultType != nil && !visitedDefault {
				visitedDefault = true
				visitType(checker.GetTypeAtLocation(decl.DefaultType), false, false)
			}
		case len(tu.AliasTypeArguments(t)) > 0:
			// The definition of the alias is not visited, so its type
			// arguments are assumed to be used multiple times.
			visitTypesList(tu.AliasTypeArguments(t), true)
		case flags&tsapi.TypeFlagsUnionOrIntersection != 0:
			visitTypesList(t.Types(), assumeMultipleUses)
		case flags&tsapi.TypeFlagsIndexedAccess != 0:
			visitType(t.AsIndexedAccessType().ObjectType(), assumeMultipleUses, false)
			visitType(t.AsIndexedAccessType().IndexType(), assumeMultipleUses, false)
		case tu.IsTypeReference(t):
			target := t.Target()
			for _, typeArgument := range checker.GetTypeArguments(t) {
				// Readonly arrays and tuples use the type parameter once;
				// mutable ones use it multiple times only when returned;
				// other type references always count as multiple uses.
				thisAssumeMultipleUses := fromClass || assumeMultipleUses
				if !thisAssumeMultipleUses {
					switch {
					case target.Flags()&tsapi.TypeFlagsObject != 0 && target.ObjectFlags()&tsapi.ObjectFlagsTuple != 0:
						thisAssumeMultipleUses = isReturnType && !target.AsTupleType().IsReadonly()
					case checker.IsArrayType(target):
						thisAssumeMultipleUses = isReturnType && t.Symbol() != nil && t.Symbol().Name == "Array"
					default:
						thisAssumeMultipleUses = true
					}
				}
				visitType(typeArgument, thisAssumeMultipleUses, isReturnType)
			}
		case flags&tsapi.TypeFlagsTemplateLiteral != 0:
			for _, subType := range t.Types() {
				visitType(subType, assumeMultipleUses, false)
			}
		case flags&tsapi.TypeFlagsConditional != 0:
			visitType(t.AsConditionalType().CheckType(), assumeMultipleUses, false)
			visitType(t.AsConditionalType().ExtendsType(), assumeMultipleUses, false)
		case flags&tsapi.TypeFlagsObject != 0:
			properties := checker.GetPropertiesOfType(t)
			visitSymbolsListOnce(properties, false)
			if t.ObjectFlags()&tsapi.ObjectFlagsMapped != 0 {
				// Upstream reads the fields the checker has set.
				mapped := t.AsMappedType()
				visitType(mapped.TypeParameterField(), false, false)
				if len(properties) == 0 {
					// An instantiated mapped type sets its template type
					// when it is first needed; building a type node for it,
					// as upstream's typeToTypeNode does, sets it.
					if mapped.TemplateTypeField() == nil {
						checker.TypeToString(t)
					}
					if template := mapped.TemplateTypeField(); template != nil {
						visitType(template, false, false)
					} else {
						visitType(mapped.ConstraintTypeField(), false, false)
					}
					// Once the template type is set, the instantiated
					// constraint is found only here; the type parameter's
					// declaration has the constraint before instantiation.
					if mapped.TemplateTypeField() != nil && mapped.ConstraintTypeField() != nil && mapped.ConstraintTypeField() != declaredConstraintType(checker, mapped.TypeParameterField()) {
						visitType(mapped.ConstraintTypeField(), false, false)
					}
				}
				// Getting the awaited type sets the name type of an
				// instantiated mapped type ({ [K in 'a' as T]: 0 }).
				if mapped.NameTypeField() == nil {
					checker.GetAwaitedType(t)
				}
				if nameType := mapped.NameTypeField(); nameType != nil {
					visitType(nameType, false, false)
				}
			}
			visitType(checker.GetNumberIndexType(t), true, false)
			visitType(checker.GetStringIndexType(t), true, false)
			for _, signature := range checker.GetSignaturesOfType(t, tsapi.SignatureKindCall) {
				functionLikeType = true
				visitSignature(signature)
			}
			for _, signature := range checker.GetSignaturesOfType(t, tsapi.SignatureKindConstruct) {
				functionLikeType = true
				visitSignature(signature)
			}
		case flags&(tsapi.TypeFlagsIndex|tsapi.TypeFlagsStringMapping) != 0:
			// Operator types like `keyof T` and `Uppercase<T>`
			// (upstream: a type with a `type` property).
			visitType(t.Target(), assumeMultipleUses, false)
		}
	}

	if node.Kind == tsapi.KindCallSignature || node.Kind == tsapi.KindConstructor {
		functionLikeType = true
		visitSignature(checker.GetSignatureFromDeclaration(node))
	}
	if !functionLikeType {
		visitType(nodeType, false, false)
	}
}

// declaredConstraintType is the type of the constraint in the declaration
// of a type parameter, or nil.
func declaredConstraintType(checker *tsapi.Checker, typeParameter *tsapi.Type) *tsapi.Type {
	if typeParameter == nil || typeParameter.Symbol() == nil {
		return nil
	}
	for _, declaration := range typeParameter.Symbol().Declarations {
		if declaration.Kind == tsapi.KindTypeParameter {
			if constraint := declaration.AsTypeParameterDeclaration().Constraint; constraint != nil {
				return checker.GetTypeAtLocation(constraint)
			}
			return nil
		}
	}
	return nil
}
