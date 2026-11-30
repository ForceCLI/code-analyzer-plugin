package tseslint

import (
	"slices"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-base-to-string", noBaseToString) }

// usefulness is no-base-to-string's Usefulness, whose values are the words
// of the message.
type usefulness string

const (
	usefulnessAlways    usefulness = "always"
	usefulnessNever     usefulness = "will"
	usefulnessSometimes usefulness = "may"
)

type noBaseToStringOptions struct {
	CheckUnknown     bool     `json:"checkUnknown"`
	IgnoredTypeNames []string `json:"ignoredTypeNames"`
}

// canHaveTypeParameters reports whether a declaration is a type alias,
// interface or class declaration.
func canHaveTypeParameters(declaration *tsapi.Node) bool {
	switch declaration.Kind {
	case tsapi.KindTypeAliasDeclaration, tsapi.KindInterfaceDeclaration, tsapi.KindClassDeclaration:
		return true
	}
	return false
}

// noBaseToString ports no-base-to-string.
func noBaseToString(ctx *linter.RuleContext) linter.Listeners {
	var options noBaseToStringOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	services := tu.GetParserServices(ctx)
	program := services.Program
	checker := services.Checker()
	ignoredTypeNames := options.IgnoredTypeNames
	sc := ctx.SourceCode

	collectUnionTypeCertainty := func(t *tsapi.Type, collect func(*tsapi.Type) usefulness) usefulness {
		var certainties []usefulness
		for _, sub := range t.Types() {
			certainties = append(certainties, collect(sub))
		}
		allNever, allAlways := true, true
		for _, certainty := range certainties {
			allNever = allNever && certainty == usefulnessNever
			allAlways = allAlways && certainty == usefulnessAlways
		}
		switch {
		case allNever:
			return usefulnessNever
		case allAlways:
			return usefulnessAlways
		}
		return usefulnessSometimes
	}
	collectIntersectionTypeCertainty := func(t *tsapi.Type, collect func(*tsapi.Type) usefulness) usefulness {
		for _, sub := range t.Types() {
			if collect(sub) == usefulnessAlways {
				return usefulnessAlways
			}
		}
		return usefulnessNever
	}

	isSymbolToPrimitiveMethod := func(node *tsapi.Node) bool {
		if node.Kind != tsapi.KindMethodSignature {
			return false
		}
		name := node.Name()
		if name == nil || name.Kind != tsapi.KindComputedPropertyName {
			return false
		}
		access := name.Expression()
		if access.Kind != tsapi.KindPropertyAccessExpression {
			return false
		}
		object := access.Expression()
		property := access.Name()
		return object.Kind == tsapi.KindIdentifier && object.Text() == "Symbol" &&
			property.Kind == tsapi.KindIdentifier && property.Text() == "toPrimitive" &&
			tu.IsSymbolFromDefaultLibrary(program, checker.GetSymbolAtLocation(object))
	}

	// isToStringLikeFromObject gives 1 when the type's conversion to a
	// string is Object's, 0 when the type declares its own, and -1 when it
	// has none of the methods (unknown, any).
	isToStringLikeFromObject := func(t *tsapi.Type) int {
		// An explicit [Symbol.toPrimitive] declaration is user-defined.
		for _, property := range checker.GetPropertiesOfType(t) {
			if property.ValueDeclaration != nil && isSymbolToPrimitiveMethod(property.ValueDeclaration) {
				return 0
			}
		}
		// A method used in conversions that is declared other than on
		// Object is user-defined; failing that, one declared on Object.
		foundFallbackOnObject := false
		for _, propertyName := range []string{"toLocaleString", "toString", "valueOf"} {
			candidate := checker.GetPropertyOfType(t, propertyName)
			if candidate == nil || len(candidate.Declarations) == 0 {
				continue
			}
			for _, declaration := range candidate.Declarations {
				parent := declaration.Parent
				if !(parent != nil && parent.Kind == tsapi.KindInterfaceDeclaration && parent.Name().Text() == "Object") {
					return 0
				}
			}
			foundFallbackOnObject = true
		}
		if foundFallbackOnObject {
			return 1
		}
		return -1
	}

	var collectToStringCertainty func(t *tsapi.Type, visited map[*tsapi.Type]bool) usefulness
	collectTupleCertainty := func(t *tsapi.Type, visited map[*tsapi.Type]bool) usefulness {
		var certainties []usefulness
		for _, argument := range checker.GetTypeArguments(t) {
			certainties = append(certainties, collectToStringCertainty(argument, visited))
		}
		if slices.Contains(certainties, usefulnessNever) {
			return usefulnessNever
		}
		if slices.Contains(certainties, usefulnessSometimes) {
			return usefulnessSometimes
		}
		return usefulnessAlways
	}
	collectArrayCertainty := func(t *tsapi.Type, visited map[*tsapi.Type]bool) usefulness {
		element := checker.GetNumberIndexType(t)
		if element == nil {
			panic(linter.TypeError("array should have number index type"))
		}
		return collectToStringCertainty(element, visited)
	}
	with := func(visited map[*tsapi.Type]bool, t *tsapi.Type) map[*tsapi.Type]bool {
		next := map[*tsapi.Type]bool{t: true}
		for v := range visited {
			next[v] = true
		}
		return next
	}
	var collectJoinCertainty func(t *tsapi.Type, visited map[*tsapi.Type]bool) usefulness
	collectJoinCertainty = func(t *tsapi.Type, visited map[*tsapi.Type]bool) usefulness {
		collect := func(sub *tsapi.Type) usefulness { return collectJoinCertainty(sub, visited) }
		switch {
		case t.Flags()&tsapi.TypeFlagsUnion != 0:
			return collectUnionTypeCertainty(t, collect)
		case t.Flags()&tsapi.TypeFlagsIntersection != 0:
			return collectIntersectionTypeCertainty(t, collect)
		case tsapi.IsTupleType(t):
			return collectTupleCertainty(t, visited)
		case checker.IsArrayType(t):
			return collectArrayCertainty(t, visited)
		}
		return usefulnessAlways
	}
	collectToStringCertainty = func(t *tsapi.Type, visited map[*tsapi.Type]bool) usefulness {
		// A self-referencing array or tuple type is not reported.
		if visited[t] {
			return usefulnessAlways
		}
		if tu.IsTypeParameter(t) {
			if constraint := checker.GetBaseConstraintOfType(t); constraint != nil {
				return collectToStringCertainty(constraint, visited)
			}
			// An unconstrained type parameter is unknown.
			if options.CheckUnknown {
				return usefulnessSometimes
			}
			return usefulnessAlways
		}
		// The Boolean interface does not declare toString.
		if tu.HasTypeFlags(t, tsapi.TypeFlagsBoolean) || tu.HasTypeFlags(t, tsapi.TypeFlagsBooleanLiteral) {
			return usefulnessAlways
		}
		symbol := tu.AliasSymbol(t)
		if symbol == nil {
			symbol = t.Symbol()
		}
		if symbol != nil && len(symbol.Declarations) > 0 {
			decl := symbol.Declarations[0]
			if canHaveTypeParameters(decl) && decl.TypeParameterList() != nil && slices.Contains(ignoredTypeNames, symbol.Name) {
				return usefulnessAlways
			}
		}
		if tu.MatchesTypeOrBaseType(checker, func(sub *tsapi.Type) bool { return slices.Contains(ignoredTypeNames, tu.GetTypeName(checker, sub)) }, t) {
			return usefulnessAlways
		}
		collect := func(sub *tsapi.Type) usefulness { return collectToStringCertainty(sub, visited) }
		switch {
		case t.Flags()&tsapi.TypeFlagsIntersection != 0:
			return collectIntersectionTypeCertainty(t, collect)
		case t.Flags()&tsapi.TypeFlagsUnion != 0:
			return collectUnionTypeCertainty(t, collect)
		case tsapi.IsTupleType(t):
			return collectTupleCertainty(t, with(visited, t))
		case checker.IsArrayType(t):
			return collectArrayCertainty(t, with(visited, t))
		}
		switch isToStringLikeFromObject(t) {
		case 1:
			return usefulnessNever
		case 0:
			return usefulnessAlways
		}
		if options.CheckUnknown && t.Flags() == tsapi.TypeFlagsUnknown {
			return usefulnessSometimes
		}
		// any
		return usefulnessAlways
	}

	checkExpression := func(node ast.Node, t *tsapi.Type) {
		if node.Type() == "Literal" {
			return
		}
		if t == nil {
			t = services.GetTypeAtLocation(node)
		}
		certainty := collectToStringCertainty(t, map[*tsapi.Type]bool{})
		if certainty == usefulnessAlways {
			return
		}
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "baseToString", Data: map[string]any{"name": sc.GetText(node), "certainty": string(certainty)}})
	}
	checkExpressionForArrayJoin := func(node ast.Node, t *tsapi.Type) {
		certainty := collectJoinCertainty(t, map[*tsapi.Type]bool{})
		if certainty == usefulnessAlways {
			return
		}
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "baseArrayJoin", Data: map[string]any{"name": sc.GetText(node), "certainty": string(certainty)}})
	}
	isBuiltInStringCall := func(node *ast.CallExpression) bool {
		callee, ok := node.Callee.(*ast.Identifier)
		if !ok || callee.Name != "String" || len(node.Arguments) == 0 {
			return false
		}
		variable := astutils.FindVariable(sc.GetScope(node), "String")
		return variable == nil || len(variable.Defs) == 0
	}

	return linter.Listeners{
		`AssignmentExpression[operator = "+="], BinaryExpression[operator = "+"]`: func(n ast.Node) {
			var left, right ast.Node
			switch node := n.(type) {
			case *ast.AssignmentExpression:
				left, right = node.Left, node.Right
			case *ast.BinaryExpression:
				left, right = node.Left, node.Right
			}
			leftType := services.GetTypeAtLocation(left)
			rightType := services.GetTypeAtLocation(right)
			if tu.GetTypeName(checker, leftType) == "string" {
				checkExpression(right, rightType)
			} else if left.Type() != "PrivateIdentifier" && tu.GetTypeName(checker, rightType) == "string" {
				checkExpression(left, leftType)
			}
		},
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			if isBuiltInStringCall(node) && node.Arguments[0].Type() != "SpreadElement" {
				checkExpression(node.Arguments[0], nil)
			}
		},
		`CallExpression > MemberExpression.callee > Identifier[name = "join"].property`: func(n ast.Node) {
			memberExpr := n.GetParent().(*ast.MemberExpression)
			checkExpressionForArrayJoin(memberExpr.Object, tu.GetConstrainedTypeAtLocation(services, memberExpr.Object))
		},
		`CallExpression > MemberExpression.callee > Identifier[name = /^(toLocaleString|toString)$/].property`: func(n ast.Node) {
			checkExpression(n.GetParent().(*ast.MemberExpression).Object, nil)
		},
		"TemplateLiteral": func(n ast.Node) {
			if n.GetParent().Type() == "TaggedTemplateExpression" {
				return
			}
			for _, expression := range n.(*ast.TemplateLiteral).Expressions {
				checkExpression(expression, nil)
			}
		},
	}
}
