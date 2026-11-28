package react

import (
	"regexp"
	"sort"
	"strings"
	"unicode/utf16"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// This file ports util/propTypesSort.js.

// isRequiredPropTypeProp reports whether a property's value ends with
// .isRequired (propTypesSort's isRequiredProp).
func isRequiredPropTypeProp(node ast.Node) bool {
	if node == nil || node.Type() != "Property" {
		return false
	}
	return nameOf(reactutil.Child(reactutil.Child(node, "value"), "property")) == "isRequired"
}

var callbackPropName = regexp.MustCompile(`^on[A-Z]`)

func isCallbackPropName(name any) bool {
	return callbackPropName.MatchString(jsvalue.ToString(name))
}

// isShapeProp reports whether node is a call of a shape function.
func isShapeProp(node ast.Node) bool {
	return nameOf(reactutil.Child(reactutil.Child(node, "callee"), "property")) == "shape"
}

func getShapeProperties(node ast.Node) []ast.Node {
	args := reactutil.Children(node, "arguments")
	if len(args) == 0 {
		return nil
	}
	return reactutil.Children(args[0], "properties")
}

// keyValueString is String(astUtil.getKeyValue(context, node)).
func keyValueString(sc *linter.SourceCode, node ast.Node) string {
	v, ok := reactutil.GetKeyValue(sc, node)
	if !ok {
		return "undefined"
	}
	return jsvalue.ToString(v)
}

type propTypesSortOptions struct {
	ignoreCase, requiredFirst, callbacksLast, noSortAlphabetically, sortShapeProp, checkTypes bool
}

func propTypesSorter(sc *linter.SourceCode, collator *collate.Collator, a, b ast.Node, o propTypesSortOptions) int {
	aKey, bKey := keyValueString(sc, a), keyValueString(sc, b)
	if o.requiredFirst {
		if isRequiredPropTypeProp(a) && !isRequiredPropTypeProp(b) {
			return -1
		}
		if !isRequiredPropTypeProp(a) && isRequiredPropTypeProp(b) {
			return 1
		}
	}
	if o.callbacksLast {
		if isCallbackPropName(aKey) && !isCallbackPropName(bKey) {
			return 1
		}
		if !isCallbackPropName(aKey) && isCallbackPropName(bKey) {
			return -1
		}
	}
	if !o.noSortAlphabetically {
		if o.ignoreCase {
			return collator.CompareString(aKey, bKey)
		}
		return jsvalue.CompareUTF16(aKey, bKey)
	}
	return 0
}

type commentRange struct {
	start, end int
}

// fixPropTypesSort returns the fix that sorts declarations, with the
// comments before and after each declaration moving with it.
func fixPropTypesSort(sc *linter.SourceCode, fixer *linter.RuleFixer, declarations []ast.Node, o propTypesSortOptions) linter.Fix {
	ranges := map[ast.Node]commentRange{}
	// A Collator is not safe for concurrent use; files are linted in
	// parallel, so each fix creates its own.
	collator := collate.New(language.English)
	text := utf16.Encode([]rune(sc.Text))
	var sortInSource func(allNodes []ast.Node, source []uint16) []uint16
	sortInSource = func(allNodes []ast.Node, source []uint16) []uint16 {
		originalSource := source
		for _, node := range allNodes {
			commentBefore := sc.GetCommentsBefore(node)
			commentAfter := sc.GetCommentsAfter(node)
			r := commentRange{}
			if len(commentAfter) == 0 || len(commentBefore) == 0 {
				r = commentRange{node.GetRange()[0], node.GetRange()[1]}
			}
			if len(commentBefore) > 0 {
				r.start = commentBefore[0].Range[0]
			}
			if len(commentAfter) > 0 {
				r.end = commentAfter[len(commentAfter)-1].Range[1]
			}
			ranges[node] = r
		}
		groups := [][]ast.Node{{}}
		for _, n := range allNodes {
			if n.Type() == "ExperimentalSpreadProperty" || n.Type() == "SpreadElement" {
				groups = append(groups, []ast.Node{})
			} else {
				groups[len(groups)-1] = append(groups[len(groups)-1], n)
			}
		}
		for _, nodes := range groups {
			sorted := append([]ast.Node{}, nodes...)
			sort.SliceStable(sorted, func(i, j int) bool { return propTypesSorter(sc, collator, sorted[i], sorted[j], o) < 0 })
			separator := ""
			acc := source
			for index := len(nodes) - 1; index >= 0; index-- {
				attr := nodes[index]
				sortedAttr := sorted[index]
				cr := ranges[sortedAttr]
				sortedAttrText := sliceUnits(text, cr.start, cr.end)
				if n := len(sortedAttrText); separator == "" && n > 0 && (sortedAttrText[n-1] == ';' || sortedAttrText[n-1] == ',') {
					separator = string(rune(sortedAttrText[n-1]))
				}
				if value := reactutil.Child(sortedAttr, "value"); o.sortShapeProp && isShapeProp(value) {
					if shape := getShapeProperties(value); shape != nil {
						attrSource := sortInSource(shape, originalSource)
						sortedAttrText = sliceUnits(attrSource, sortedAttr.GetRange()[0], sortedAttr.GetRange()[1])
					}
				}
				if o.checkTypes && !strings.HasSuffix(string(utf16.Decode(sortedAttrText)), separator) {
					sortedAttrText = append(append([]uint16{}, sortedAttrText...), utf16.Encode([]rune(separator))...)
				}
				ar := ranges[attr]
				next := append([]uint16{}, sliceUnits(acc, 0, ar.start)...)
				next = append(next, sortedAttrText...)
				next = append(next, sliceUnits(acc, ar.end, len(acc))...)
				acc = next
			}
			source = acc
		}
		return source
	}
	source := sortInSource(declarations, text)
	start := ranges[declarations[0]].start
	end := ranges[declarations[len(declarations)-1]].end
	return fixer.ReplaceTextRange(ast.Range{start, end}, string(utf16.Decode(sliceUnits(source, start, end))))
}

// sliceUnits is String.prototype.slice on UTF-16 code units.
func sliceUnits(s []uint16, start, end int) []uint16 {
	if start < 0 {
		start = 0
	}
	if end > len(s) {
		end = len(s)
	}
	if start >= end {
		return nil
	}
	return s[start:end]
}
