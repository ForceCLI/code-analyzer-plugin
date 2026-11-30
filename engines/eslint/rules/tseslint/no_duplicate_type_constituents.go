package tseslint

import (
	"reflect"
	"slices"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-duplicate-type-constituents", noDuplicateTypeConstituents) }

type noDuplicateTypeConstituentsOptions struct {
	IgnoreIntersections bool `json:"ignoreIntersections"`
	IgnoreUnions        bool `json:"ignoreUnions"`
}

var astBaseType = reflect.TypeFor[ast.Base]()

// isSameAstNode is the rule's isSameAstNode: two nodes are the same when
// they have the same type and the same properties apart from their
// location and parent.
func isSameAstNode(a, b ast.Node) bool {
	return sameASTValue(reflect.ValueOf(a), reflect.ValueOf(b))
}

func sameASTValue(a, b reflect.Value) bool {
	if a.Kind() == reflect.Interface {
		if a.IsNil() || b.IsNil() {
			return a.IsNil() && b.IsNil()
		}
		a, b = a.Elem(), b.Elem()
	}
	if a.Type() != b.Type() {
		return false
	}
	switch a.Kind() {
	case reflect.Pointer:
		if a.IsNil() || b.IsNil() {
			return a.IsNil() && b.IsNil()
		}
		if a.Pointer() == b.Pointer() {
			return true
		}
		return sameASTValue(a.Elem(), b.Elem())
	case reflect.Struct:
		for i := range a.NumField() {
			if a.Type().Field(i).Type == astBaseType {
				continue
			}
			if !sameASTValue(a.Field(i), b.Field(i)) {
				return false
			}
		}
		return true
	case reflect.Slice:
		if a.Len() != b.Len() {
			return false
		}
		for i := range a.Len() {
			if !sameASTValue(a.Index(i), b.Index(i)) {
				return false
			}
		}
		return true
	case reflect.Map:
		return reflect.DeepEqual(a.Interface(), b.Interface())
	}
	if a.Type().Comparable() {
		return a.Interface() == b.Interface()
	}
	return reflect.DeepEqual(a.Interface(), b.Interface())
}

// noDuplicateTypeConstituents ports no-duplicate-type-constituents.
func noDuplicateTypeConstituents(ctx *linter.RuleContext) linter.Listeners {
	var options noDuplicateTypeConstituentsOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	services := tu.GetParserServices(ctx)
	sc := ctx.SourceCode

	report := func(messageID string, constituentNode ast.Node, data map[string]any) {
		parentRange := constituentNode.GetParent().GetRange()
		filter := linter.Filter(func(t *linter.Token) bool {
			return (t.Value == "&" || t.Value == "|") && parentRange[0] <= t.Range[0] && t.Range[1] <= parentRange[1]
		})
		var beforeToken, afterToken *linter.Token
		if tokens := sc.GetTokensBefore(constituentNode, filter); len(tokens) > 0 {
			beforeToken = tokens[len(tokens)-1]
		}
		var bracketBeforeTokens, bracketAfterTokens []*linter.Token
		if beforeToken != nil {
			bracketBeforeTokens = sc.GetTokensBetween(beforeToken, constituentNode)
			bracketAfterTokens = sc.GetTokensAfter(constituentNode, linter.Count(len(bracketBeforeTokens)))
		} else {
			tokens := sc.GetTokensAfter(constituentNode, filter)
			if len(tokens) == 0 {
				panic(linter.TypeError("Expected to find a union or intersection token for duplicate type constituent."))
			}
			afterToken = tokens[0]
			bracketAfterTokens = sc.GetTokensBetween(constituentNode, afterToken)
			bracketBeforeTokens = sc.GetTokensBefore(constituentNode, linter.Count(len(bracketAfterTokens)))
		}
		end := constituentNode.GetLoc().End
		if len(bracketAfterTokens) > 0 {
			end = bracketAfterTokens[len(bracketAfterTokens)-1].Loc.End
		}
		ctx.Report(linter.ReportDescriptor{
			Node:      constituentNode,
			Loc:       &linter.ReportLoc{Start: constituentNode.GetLoc().Start, End: &end},
			MessageID: messageID,
			Data:      data,
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				var fixes []linter.Fix
				if beforeToken != nil {
					fixes = append(fixes, f.Remove(beforeToken))
				}
				for _, t := range bracketBeforeTokens {
					fixes = append(fixes, f.Remove(t))
				}
				fixes = append(fixes, f.Remove(constituentNode))
				for _, t := range bracketAfterTokens {
					fixes = append(fixes, f.Remove(t))
				}
				if afterToken != nil {
					fixes = append(fixes, f.Remove(afterToken))
				}
				return fixes
			},
		})
	}

	var checkDuplicateRecursively func(unionOrIntersection string, constituentNode ast.Node, uniqueConstituents *[]ast.Node, cachedTypeMap map[*tsapi.Type]ast.Node, forEachNodeType func(*tsapi.Type, ast.Node))
	checkDuplicateRecursively = func(unionOrIntersection string, constituentNode ast.Node, uniqueConstituents *[]ast.Node, cachedTypeMap map[*tsapi.Type]ast.Node, forEachNodeType func(*tsapi.Type, ast.Node)) {
		reportDuplicate := func(previous ast.Node) {
			report("duplicate", constituentNode, map[string]any{"type": unionOrIntersection, "previous": sc.GetText(previous)})
		}
		if i := slices.IndexFunc(*uniqueConstituents, func(n ast.Node) bool { return isSameAstNode(n, constituentNode) }); i >= 0 {
			reportDuplicate((*uniqueConstituents)[i])
			return
		}
		t := services.GetTypeAtLocation(constituentNode)
		if tu.IsIntrinsicErrorType(t) {
			return
		}
		if previous, ok := cachedTypeMap[t]; ok {
			reportDuplicate(previous)
			return
		}
		if forEachNodeType != nil {
			forEachNodeType(t, constituentNode)
		}
		cachedTypeMap[t] = constituentNode
		*uniqueConstituents = append(*uniqueConstituents, constituentNode)
		switch n := constituentNode.(type) {
		case *ast.TSUnionType:
			if unionOrIntersection == "Union" {
				for _, constituent := range n.Types {
					checkDuplicateRecursively(unionOrIntersection, constituent, uniqueConstituents, cachedTypeMap, forEachNodeType)
				}
			}
		case *ast.TSIntersectionType:
			if unionOrIntersection == "Intersection" {
				for _, constituent := range n.Types {
					checkDuplicateRecursively(unionOrIntersection, constituent, uniqueConstituents, cachedTypeMap, forEachNodeType)
				}
			}
		}
	}
	checkDuplicate := func(node ast.Node, types []ast.Node, forEachNodeType func(*tsapi.Type, ast.Node)) {
		cachedTypeMap := map[*tsapi.Type]ast.Node{}
		var uniqueConstituents []ast.Node
		unionOrIntersection := "Union"
		if node.Type() == "TSIntersectionType" {
			unionOrIntersection = "Intersection"
		}
		for _, t := range types {
			checkDuplicateRecursively(unionOrIntersection, t, &uniqueConstituents, cachedTypeMap, forEachNodeType)
		}
	}

	listeners := linter.Listeners{}
	if !options.IgnoreIntersections {
		listeners["TSIntersectionType"] = func(n ast.Node) {
			node := n.(*ast.TSIntersectionType)
			if node.Parent.Type() == "TSIntersectionType" {
				return
			}
			checkDuplicate(node, node.Types, nil)
		}
	}
	if !options.IgnoreUnions {
		listeners["TSUnionType"] = func(n ast.Node) {
			node := n.(*ast.TSUnionType)
			if node.Parent.Type() == "TSUnionType" {
				return
			}
			checkDuplicate(node, node.Types, func(constituentNodeType *tsapi.Type, constituentNode ast.Node) {
				annotation, ok := node.Parent.(*ast.TSTypeAnnotation)
				if !ok {
					return
				}
				id, ok := annotation.Parent.(*ast.Identifier)
				if !ok || !id.Optional {
					return
				}
				fn := id.Parent
				if tsutil.IsFunctionOrFunctionType(fn) && slices.Contains(paramsOfFunction(fn), ast.Node(id)) && tu.HasTypeFlags(constituentNodeType, tsapi.TypeFlagsUndefined) {
					report("unnecessary", constituentNode, nil)
				}
			})
		}
	}
	return listeners
}

// paramsOfFunction returns the params of a function or function type node.
func paramsOfFunction(fn ast.Node) []ast.Node {
	if v, ok := fn.Prop("params"); ok {
		if params, ok := v.([]ast.Node); ok {
			return params
		}
	}
	return nil
}
