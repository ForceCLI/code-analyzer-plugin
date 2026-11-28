package rules

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// NOPMDLines returns the lines of the file that have a NOPMD comment. PMD
// suppresses a violation whose begin line is one of them
// (ViolationSuppressor.NOPMD_COMMENT_SUPPRESSOR).
func NOPMDLines(root *apex.Node) map[int]bool {
	lines := map[int]bool{}
	for _, c := range root.SuppressionComments() {
		lines[c.Line] = true
	}
	return lines
}

// Suppressed reports whether PMD suppresses a violation of the rule on the
// node at the line: by a NOPMD comment on the line or by a
// @SuppressWarnings annotation.
func Suppressed(n *apex.Node, line int, nopmd map[int]bool, ruleName string) bool {
	return nopmd[line] || SuppressedByAnnotation(n, ruleName)
}

// SuppressedByAnnotation is ApexAnnotationSuppressor: a @SuppressWarnings
// annotation on the node or an enclosing declaration, with a value that
// lists "PMD", "PMD.<rule name>" or "all", suppresses the violation. For
// the root node, the annotations of its children count too.
func SuppressedByAnnotation(n *apex.Node, ruleName string) bool {
	if suppressesRule(n, ruleName) {
		return true
	}
	if n.Parent == nil {
		for _, c := range n.Children {
			if suppressesRule(c, ruleName) {
				return true
			}
		}
	}
	for p := n.Parent; p != nil; p = p.Parent {
		if suppressesRule(p, ruleName) {
			return true
		}
	}
	return false
}

func suppressesRule(n *apex.Node, ruleName string) bool {
	for _, modifiers := range n.Children {
		if modifiers.Kind != "ModifierNode" {
			continue
		}
		for _, annotation := range modifiers.Children {
			if annotation.Kind != "Annotation" {
				continue
			}
			if !strings.EqualFold(annotation.Attr("Name"), "SuppressWarnings") {
				continue
			}
			for _, param := range annotation.Children {
				if param.Kind != "AnnotationParameter" {
					continue
				}
				for _, part := range strings.Split(param.Attr("Value"), ",") {
					part = JavaTrim(part)
					if part == "PMD" || part == "PMD."+ruleName || part == "all" {
						return true
					}
				}
			}
		}
	}
	return false
}

// JavaTrim removes the leading and trailing characters up to U+0020, as
// String.trim does.
func JavaTrim(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return r <= ' ' })
}

// Run applies the rule to the file's tree and returns the violations PMD
// reports, without the suppressed ones.
func Run(root *apex.Node, r Rule, file, ruleName string) []Violation {
	ctx := NewContext(file, ruleName)
	r.Apply(root, ctx)
	nopmd := NOPMDLines(root)
	var out []Violation
	for _, v := range ctx.violations {
		if Suppressed(v.Node, v.BeginLine, nopmd, ruleName) {
			continue
		}
		out = append(out, v)
	}
	return out
}
