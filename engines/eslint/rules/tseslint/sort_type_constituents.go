package tseslint

import (
	"math"
	"sort"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

func init() { register("sort-type-constituents", sortTypeConstituents) }

// typeConstituentGroup is the getGroup of sort-type-constituents: the
// group of a constituent's node type, or empty for a type the rule does
// not name.
func typeConstituentGroup(node ast.Node) string {
	switch node.Type() {
	case "TSConditionalType":
		return "conditional"
	case "TSConstructorType", "TSFunctionType":
		return "function"
	case "TSImportType":
		return "import"
	case "TSIntersectionType":
		return "intersection"
	case "TSAnyKeyword", "TSBigIntKeyword", "TSBooleanKeyword", "TSNeverKeyword", "TSNumberKeyword", "TSObjectKeyword", "TSStringKeyword", "TSSymbolKeyword", "TSThisType", "TSUnknownKeyword", "TSIntrinsicKeyword":
		return "keyword"
	case "TSNullKeyword", "TSUndefinedKeyword", "TSVoidKeyword":
		return "nullish"
	case "TSLiteralType", "TSTemplateLiteralType":
		return "literal"
	case "TSArrayType", "TSIndexedAccessType", "TSInferType", "TSTypeReference", "TSQualifiedName":
		return "named"
	case "TSMappedType", "TSTypeLiteral":
		return "object"
	case "TSTypeOperator", "TSTypeQuery":
		return "operator"
	case "TSTupleType":
		return "tuple"
	case "TSUnionType":
		return "union"
	}
	return ""
}

// sortTypeConstituents ports the deprecated sort-type-constituents. Its
// case-insensitive order is Intl.Collator("en", {numeric: true,
// sensitivity: "base"}), which golang.org/x/text/collate's English
// collation with the Numeric and Loose options approximates.
func sortTypeConstituents(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	caseSensitive := truthy(options["caseSensitive"])
	var groupOrder []any
	if list, ok := options["groupOrder"].([]any); ok {
		groupOrder = list
	}
	indexOfGroup := func(group string) int {
		for i, g := range groupOrder {
			if s, ok := g.(string); ok && s == group && group != "" {
				return i
			}
		}
		return math.MaxInt
	}
	collator := collate.New(language.English, collate.Numeric, collate.Loose)
	sc := ctx.SourceCode
	type constituent struct {
		node  ast.Node
		group int
		text  string
	}
	checkSorting := func(node ast.Node, types []ast.Node) {
		sourceOrder := make([]constituent, len(types))
		for i, t := range types {
			sourceOrder[i] = constituent{node: t, group: indexOfGroup(typeConstituentGroup(t)), text: sc.GetText(t)}
		}
		expectedOrder := append([]constituent(nil), sourceOrder...)
		sort.SliceStable(expectedOrder, func(i, j int) bool {
			a, b := expectedOrder[i], expectedOrder[j]
			if a.group != b.group {
				return a.group < b.group
			}
			if caseSensitive {
				return jsvalue.CompareUTF16(a.text, b.text) < 0
			}
			if c := collator.CompareString(a.text, b.text); c != 0 {
				return c < 0
			}
			return jsvalue.CompareUTF16(a.text, b.text) < 0
		})
		hasComments := false
		for _, t := range types {
			if len(sc.GetCommentsBefore(t))+len(sc.GetCommentsAfter(t)) > 0 {
				hasComments = true
				break
			}
		}
		_, isIntersection := node.(*ast.TSIntersectionType)
		for i := range expectedOrder {
			if expectedOrder[i].node == sourceOrder[i].node {
				continue
			}
			messageID := "notSorted"
			data := map[string]any{"name": "", "type": "Union"}
			if isIntersection {
				data["type"] = "Intersection"
			}
			if alias, ok := node.GetParent().(*ast.TSTypeAliasDeclaration); ok {
				messageID = "notSortedNamed"
				data["name"] = alias.ID.(*ast.Identifier).Name
			}
			fix := func(f *linter.RuleFixer) []linter.Fix {
				sorted := ""
				for k, t := range expectedOrder {
					if k > 0 {
						if isIntersection {
							sorted += " & "
						} else {
							sorted += " | "
						}
					}
					if tsutil.TypeNodeRequiresParentheses(t.node, t.text) || (isIntersection && t.node.Type() == "TSUnionType") {
						sorted += "(" + t.text + ")"
					} else {
						sorted += t.text
					}
				}
				return linter.Fixes(f.ReplaceText(node, sorted))
			}
			d := linter.ReportDescriptor{Node: node, MessageID: messageID, Data: data}
			// Upstream does not fix constituents with comments, which the
			// fix would drop; it suggests the fix instead.
			if hasComments {
				d.Suggest = []linter.SuggestionDescriptor{{MessageID: "suggestFix", Fix: fix}}
			} else {
				d.Fix = fix
			}
			ctx.Report(d)
			return
		}
	}
	listeners := linter.Listeners{}
	if truthy(options["checkIntersections"]) {
		listeners["TSIntersectionType"] = func(n ast.Node) { checkSorting(n, n.(*ast.TSIntersectionType).Types) }
	}
	if truthy(options["checkUnions"]) {
		listeners["TSUnionType"] = func(n ast.Node) { checkSorting(n, n.(*ast.TSUnionType).Types) }
	}
	return listeners
}
