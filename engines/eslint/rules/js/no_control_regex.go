package js

import (
	"fmt"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils/regexpp"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// controlCharCollector collects the control characters of a pattern that
// are written literally or as \x or \u escapes.
type controlCharCollector struct {
	regexpp.NopHandler
	source       []uint16
	controlChars []string
}

func (c *controlCharCollector) OnPatternEnter(int) {
	// The validator parses some patterns twice.
	c.controlChars = nil
}

func (c *controlCharCollector) OnCharacter(start, end, cp int) {
	if cp < 0 || cp > 0x1f {
		return
	}
	raw := regexpp.FromUTF16(c.source[start:end])
	if codePointAt(c.source, start) == cp || strings.HasPrefix(raw, `\x`) || strings.HasPrefix(raw, `\u`) {
		c.controlChars = append(c.controlChars, fmt.Sprintf(`\x%02x`, cp))
	}
}

// codePointAt is String.prototype.codePointAt on UTF-16 code units.
func codePointAt(units []uint16, i int) int {
	if i < 0 || i >= len(units) {
		return -1
	}
	c := int(units[i])
	if c >= 0xd800 && c <= 0xdbff && i+1 < len(units) {
		if d := int(units[i+1]); d >= 0xdc00 && d <= 0xdfff {
			return (c-0xd800)*0x400 + (d - 0xdc00) + 0x10000
		}
	}
	return c
}

func collectControlChars(pattern string, flags *string) []string {
	c := &controlCharCollector{source: regexpp.ToUTF16(pattern)}
	uFlag := flags != nil && strings.Contains(*flags, "u")
	vFlag := flags != nil && strings.Contains(*flags, "v")
	_ = regexpp.NewValidator(regexpp.Options{}, c).ValidatePattern(pattern, &regexpp.PatternFlags{Unicode: uFlag, UnicodeSets: vFlag})
	return c.controlChars
}

// noControlRegex ports no-control-regex.
func noControlRegex(ctx *linter.RuleContext) linter.Listeners {
	getRegExp := func(node *ast.Literal) (pattern string, flags *string, ok bool) {
		if node.Regex != nil {
			f := node.Regex.Flags
			return node.Regex.Pattern, &f, true
		}
		value, isString := node.Value.(string)
		if !isString {
			return "", nil, false
		}
		var callee ast.Node
		var args []ast.Node
		switch p := node.GetParent().(type) {
		case *ast.NewExpression:
			callee, args = p.Callee, p.Arguments
		case *ast.CallExpression:
			callee, args = p.Callee, p.Arguments
		default:
			return "", nil, false
		}
		if id, isID := callee.(*ast.Identifier); !isID || id.Name != "RegExp" || len(args) == 0 || args[0] != ast.Node(node) {
			return "", nil, false
		}
		if len(args) > 1 {
			if lit, isLit := args[1].(*ast.Literal); isLit {
				if s, isStr := lit.Value.(string); isStr {
					flags = &s
				}
			}
		}
		return value, flags, true
	}
	return linter.Listeners{
		"Literal": func(n ast.Node) {
			node := n.(*ast.Literal)
			pattern, flags, ok := getRegExp(node)
			if !ok {
				return
			}
			if chars := collectControlChars(pattern, flags); len(chars) > 0 {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unexpected", Data: map[string]any{"controlChars": strings.Join(chars, ", ")}})
			}
		},
	}
}
