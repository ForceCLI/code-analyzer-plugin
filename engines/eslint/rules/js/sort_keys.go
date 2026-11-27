package js

import (
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// naturalCompare ports natural-compare 1.4.0: it compares strings by
// character, with runs of digits that do not start with 0 compared as
// numbers.
func naturalCompare(a, b string) int {
	if a == b {
		return 0
	}
	ua, ub := utf16.Encode([]rune(a)), utf16.Encode([]rune(b))
	i := 0
	charCode := func(s []uint16, pos int) float64 {
		code := 0
		if pos < len(s) {
			code = int(s[pos])
		}
		switch {
		case code < 45 || code > 127:
			return float64(code)
		case code < 46:
			return 65
		case code < 48:
			return float64(code - 1)
		case code < 58:
			return float64(code + 18)
		case code < 65:
			return float64(code - 11)
		case code < 91:
			return float64(code + 11)
		case code < 97:
			return float64(code - 37)
		case code < 123:
			return float64(code + 5)
		}
		return float64(code - 63)
	}
	number := func(s []uint16, pos int) float64 {
		for i = pos; ; i++ {
			if c := charCode(s, i); !(c < 76 && c > 65) {
				break
			}
		}
		f, _ := strconv.ParseFloat(string(utf16.Decode(s[pos-1:i])), 64)
		return f
	}
	posA, posB := 0, 0
	for codeB := 1.0; codeB != 0; {
		codeA := charCode(ua, posA)
		posA++
		codeB = charCode(ub, posB)
		posB++
		if codeA < 76 && codeB < 76 && codeA > 66 && codeB > 66 {
			codeA = number(ua, posA)
			posA = i
			codeB = number(ub, posB)
			posB = i
		}
		if codeA != codeB {
			if codeA < codeB {
				return -1
			}
			return 1
		}
	}
	return 0
}

// sortKeys ports sort-keys.
func sortKeys(ctx *linter.RuleContext) linter.Listeners {
	order, _ := ctx.Option(0).(string)
	if order == "" {
		order = "asc"
	}
	options := ctx.ObjectOption(1)
	insensitive := !optionBool(options, "caseSensitive", true)
	natural := optionBool(options, "natural", false)
	minKeys := 2.0
	if v, ok := options["minKeys"].(float64); ok {
		minKeys = v
	}
	allowLineSeparatedGroups := optionBool(options, "allowLineSeparatedGroups", false)
	ignoreComputedKeys := optionBool(options, "ignoreComputedKeys", false)
	compare := func(a, b string) int {
		if insensitive {
			a, b = strings.ToLower(a), strings.ToLower(b)
		}
		if natural {
			return naturalCompare(a, b)
		}
		return jsvalue.CompareUTF16(a, b)
	}
	isValidOrder := func(prev, this string) bool {
		if order == "desc" {
			return compare(this, prev) <= 0
		}
		return compare(prev, this) <= 0
	}
	sc := ctx.SourceCode
	type objectInfo struct {
		upper         *objectInfo
		prevNode      ast.Node
		prevBlankLine bool
		prevName      *string
		numKeys       int
	}
	var stack *objectInfo
	propertyName := func(node *ast.Property) *string {
		if name, ok := astutils.GetStaticPropertyName(node); ok {
			return &name
		}
		if id, ok := node.Key.(*ast.Identifier); ok && id.Name != "" {
			return &id.Name
		}
		return nil
	}
	return linter.Listeners{
		"ObjectExpression": func(n ast.Node) {
			stack = &objectInfo{upper: stack, numKeys: len(n.(*ast.ObjectExpression).Properties)}
		},
		"ObjectExpression:exit": func(ast.Node) { stack = stack.upper },
		"SpreadElement": func(n ast.Node) {
			if n.GetParent().Type() == "ObjectExpression" {
				stack.prevName = nil
			}
		},
		"Property": func(n ast.Node) {
			node := n.(*ast.Property)
			if node.GetParent().Type() == "ObjectPattern" {
				return
			}
			if ignoreComputedKeys && node.Computed {
				stack.prevName = nil
				return
			}
			prevName := stack.prevName
			numKeys := stack.numKeys
			thisName := propertyName(node)
			isBlankLineBetweenNodes := stack.prevBlankLine
			if stack.prevNode != nil {
				tokens := sc.GetTokensBetween(stack.prevNode, node, linter.IncludeComments())
				for i := 1; i < len(tokens); i++ {
					if tokens[i].Loc.Start.Line-tokens[i-1].Loc.End.Line > 1 {
						isBlankLineBetweenNodes = true
					}
				}
				if len(tokens) > 0 {
					if !isBlankLineBetweenNodes && node.GetLoc().Start.Line-tokens[len(tokens)-1].Loc.End.Line > 1 {
						isBlankLineBetweenNodes = true
					}
					if !isBlankLineBetweenNodes && tokens[0].Loc.Start.Line-stack.prevNode.GetLoc().End.Line > 1 {
						isBlankLineBetweenNodes = true
					}
				}
			}
			stack.prevNode = node
			if thisName != nil {
				stack.prevName = thisName
			}
			if allowLineSeparatedGroups && isBlankLineBetweenNodes {
				stack.prevBlankLine = thisName == nil
				return
			}
			if prevName == nil || thisName == nil || float64(numKeys) < minKeys {
				return
			}
			if isValidOrder(*prevName, *thisName) {
				return
			}
			data := map[string]any{"thisName": *thisName, "prevName": *prevName, "order": order, "insensitive": "", "natural": ""}
			if insensitive {
				data["insensitive"] = "insensitive "
			}
			if natural {
				data["natural"] = "natural "
			}
			ctx.Report(linter.ReportDescriptor{Node: node, Loc: linter.LocOf(node.Key.GetLoc()), MessageID: "sortKeys", Data: data})
		},
	}
}
