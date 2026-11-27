package js

import (
	"math"
	"math/big"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// jsParseInt converts a string as JavaScript's parseInt does with a radix
// of 2, 8 or 16.
func jsParseInt(s string, radix int) float64 {
	s = strings.TrimLeftFunc(s, jsvalue.IsWhiteSpaceOrLineTerminator)
	sign := 1.0
	if s != "" && (s[0] == '+' || s[0] == '-') {
		if s[0] == '-' {
			sign = -1
		}
		s = s[1:]
	}
	if radix == 16 && len(s) >= 2 && s[0] == '0' && (s[1] == 'x' || s[1] == 'X') {
		s = s[2:]
	}
	end := 0
	for end < len(s) {
		c := s[end]
		var d int
		switch {
		case c >= '0' && c <= '9':
			d = int(c - '0')
		case c >= 'a' && c <= 'z':
			d = int(c-'a') + 10
		case c >= 'A' && c <= 'Z':
			d = int(c-'A') + 10
		default:
			d = 99
		}
		if d >= radix {
			break
		}
		end++
	}
	if end == 0 {
		return math.NaN()
	}
	n, _ := new(big.Int).SetString(s[:end], radix)
	f, _ := new(big.Float).SetInt(n).Float64()
	return sign * f
}

// preferNumericLiterals ports prefer-numeric-literals.
func preferNumericLiterals(ctx *linter.RuleContext) linter.Listeners {
	radixes := map[float64][2]string{2: {"binary", "0b"}, 8: {"octal", "0o"}, 16: {"hexadecimal", "0x"}}
	sc := ctx.SourceCode
	return linter.Listeners{
		"CallExpression[arguments.length=2]": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			strNode, radixNode := node.Arguments[0], node.Arguments[1]
			str, ok := astutils.GetStaticStringValue(strNode)
			lit, isLiteral := radixNode.(*ast.Literal)
			if !ok || !astutils.IsStringLiteral(strNode) || !isLiteral {
				return
			}
			radix, isNumber := lit.Value.(float64)
			info, known := radixes[radix]
			if !isNumber || !known || !(astutils.IsSpecificID(node.Callee, "parseInt") || astutils.IsSpecificMemberAccess(node.Callee, "Number", "parseInt")) {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "useLiteral",
				Data:      map[string]any{"system": info[0], "functionName": sc.GetText(node.Callee)},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					if len(sc.GetCommentsInside(node)) > 0 {
						return nil
					}
					replacement := info[1] + str
					// The literal must have the value of the call.
					if jsvalue.StringToNumber(replacement) != jsParseInt(str, int(radix)) {
						return nil
					}
					before, after := sc.GetTokenBefore(node), sc.GetTokenAfter(node)
					prefix, suffix := "", ""
					if before != nil && before.Range[1] == node.GetRange()[0] {
						right, ok := astutils.FirstTokenOf(replacement)
						if !ok || !astutils.CanTokensBeAdjacent(astutils.TokenOf(before), right) {
							prefix = " "
						}
					}
					if after != nil && node.GetRange()[1] == after.Range[0] {
						left, ok := astutils.LastTokenOf(replacement)
						if !ok || !astutils.CanTokensBeAdjacent(left, astutils.TokenOf(after)) {
							suffix = " "
						}
					}
					return linter.Fixes(f.ReplaceText(node, prefix+replacement+suffix))
				},
			})
		},
	}
}
