package typeutil

import (
	"slices"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/typeinfo"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// checkableArguments are the arguments of a call before its first spread
// argument, about which an assertion function can be reasoned.
func checkableArguments(node *ast.CallExpression) []ast.Node {
	var arguments []ast.Node
	for _, argument := range node.Arguments {
		if _, ok := argument.(*ast.SpreadElement); ok {
			break
		}
		arguments = append(arguments, argument)
	}
	return arguments
}

// FindTruthinessAssertedArgument is the plugin's
// findTruthinessAssertedArgument: the argument that a call of an
// assertion function (asserts x) asserts to be truthy, or nil.
func FindTruthinessAssertedArgument(s *typeinfo.Services, node *ast.CallExpression) ast.Node {
	arguments := checkableArguments(node)
	if len(arguments) == 0 {
		return nil
	}
	signature := s.GetResolvedSignature(node)
	if signature == nil {
		return nil
	}
	predicate := s.Checker().GetTypePredicateOfSignature(signature)
	if predicate == nil || predicate.Kind() != tsapi.TypePredicateKindAssertsIdentifier || predicate.Type() != nil {
		return nil
	}
	index := int(predicate.ParameterIndex())
	if index >= len(arguments) {
		return nil
	}
	return arguments[index]
}

// TypeGuardAssertedArgument is the result of
// FindTypeGuardAssertedArgument.
type TypeGuardAssertedArgument struct {
	Argument ast.Node
	Asserts  bool
	Type     *tsapi.Type
}

// FindTypeGuardAssertedArgument is the plugin's
// findTypeGuardAssertedArgument: the argument that a call of a type guard
// (x is T) or an assertion function with a type (asserts x is T) narrows,
// whether the function asserts, and the type, or nil.
func FindTypeGuardAssertedArgument(s *typeinfo.Services, node *ast.CallExpression) *TypeGuardAssertedArgument {
	arguments := checkableArguments(node)
	if len(arguments) == 0 {
		return nil
	}
	signature := s.GetResolvedSignature(node)
	if signature == nil {
		return nil
	}
	predicate := s.Checker().GetTypePredicateOfSignature(signature)
	if predicate == nil {
		return nil
	}
	kind := predicate.Kind()
	if (kind != tsapi.TypePredicateKindAssertsIdentifier && kind != tsapi.TypePredicateKindIdentifier) || predicate.Type() == nil {
		return nil
	}
	index := int(predicate.ParameterIndex())
	if index >= len(arguments) {
		return nil
	}
	return &TypeGuardAssertedArgument{Argument: arguments[index], Asserts: kind == tsapi.TypePredicateKindAssertsIdentifier, Type: predicate.Type()}
}

var arrayPredicateFunctions = map[string]bool{
	"every": true, "filter": true, "find": true, "findIndex": true, "findLast": true, "findLastIndex": true, "some": true,
}

// IsArrayMethodCallWithPredicate is the plugin's
// isArrayMethodCallWithPredicate: whether a call is of an array method
// that takes a predicate (every, filter, find and the others) on an array
// or tuple.
func IsArrayMethodCallWithPredicate(sc *linter.SourceCode, s *typeinfo.Services, node *ast.CallExpression) bool {
	callee, ok := node.Callee.(*ast.MemberExpression)
	if !ok {
		return false
	}
	name, ok := tsutil.GetStaticMemberAccessValue(callee, sc)
	if !ok || !arrayPredicateFunctions[name] {
		return false
	}
	checker := s.Checker()
	t := GetConstrainedTypeAtLocation(s, callee.Object)
	for _, part := range UnionConstituents(t) {
		if slices.ContainsFunc(IntersectionConstituents(part), func(sub *tsapi.Type) bool { return checker.IsArrayType(sub) || tsapi.IsTupleType(sub) }) {
			return true
		}
	}
	return false
}

// IsTypeArrayTypeOrUnionOfArrayTypes is type-utils's
// isTypeArrayTypeOrUnionOfArrayTypes.
func IsTypeArrayTypeOrUnionOfArrayTypes(t *tsapi.Type, c *tsapi.Checker) bool {
	for _, part := range UnionConstituents(t) {
		if !c.IsArrayType(part) {
			return false
		}
	}
	return true
}
