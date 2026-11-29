package pmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/js"
	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/xpath"
)

// consistentReturnClass is the class of PMD's one Java rule of
// JavaScript, which js.ConsistentReturn ports.
const consistentReturnClass = "net.sourceforge.pmd.lang.ecmascript.rule.bestpractices.ConsistentReturnRule"

// runJSFile runs the rules on one JavaScript file and returns the
// violations that are not suppressed, or the processing error.
//
// PMD analyzes the tree Rhino builds even when Rhino reports syntax
// errors; the port reports a file that skyfire cannot parse as a
// processing error (see "Upstream bugs not reproduced" in PORT_NOTES.md).
func runJSFile(file string, rules []*rule) (violations []pmdViolation, perrs []processingError) {
	defer func() {
		if r := recover(); r != nil {
			violations = nil
			perrs = []processingError{{File: file, Message: fmt.Sprintf("Exception: %v", r)}}
		}
	}()
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, []processingError{{File: file, Message: "IOException: " + err.Error()}}
	}
	tree, err := js.Parse(decodeUTF8(data), js.Options{})
	if err != nil {
		return nil, []processingError{{File: file, Message: "ParseException: Parse exception: " + err.Error()}}
	}
	nopmd := jsSuppressionLines(tree)
	var doc *xpath.Document[*js.Node]
	document := func() *xpath.Document[*js.Node] {
		if doc == nil {
			doc = js.NewXPathDocument(tree.Root, filepath.Base(file))
		}
		return doc
	}
	for _, r := range rules {
		var ruleViolations []pmdViolation
		errNode := ""
		add := func(n *js.Node, arg string) error {
			if nopmd[n.BeginLine] {
				return nil
			}
			message, err := r.message([]string{arg})
			if err != nil {
				errNode = n.Kind
				return err
			}
			suppressed, err := r.suppressedByProperties(message, func(q *xpath.Query) (bool, error) {
				return xpath.Matches(q, document(), n)
			})
			if err != nil || suppressed {
				return err
			}
			ruleViolations = append(ruleViolations, pmdViolation{
				Rule:        r.info.Name,
				Message:     message,
				File:        file,
				BeginLine:   n.BeginLine,
				BeginColumn: n.BeginColumn,
				EndLine:     n.EndLine,
				EndColumn:   n.EndColumn,
			})
			return nil
		}
		var nodes []*js.Node
		var ruleErr error
		if r.query == nil {
			// ConsistentReturnRule adds its violations with the
			// rule's message and no argument.
			nodes = js.ConsistentReturn(tree.Root)
		} else if nodes, err = xpath.Select(r.query, document()); err != nil {
			ruleErr = fmt.Errorf("PmdXPathException: rule %s: %v", r.info.Name, err)
		}
		for _, n := range nodes {
			if ruleErr = add(n, jsMessageArg(n)); ruleErr != nil {
				break
			}
		}
		if ruleErr != nil {
			perrs = append(perrs, r.ruleError(file, tree.Root.Kind, errNode, ruleErr))
			continue
		}
		violations = append(violations, ruleViolations...)
	}
	return violations, perrs
}

// jsSuppressionLines returns the lines of the comments that contain the
// suppression marker NOPMD anywhere in their text (EcmascriptParser.parse);
// a violation that begins on such a line is suppressed.
func jsSuppressionLines(tree *js.Tree) map[int]bool {
	lines := map[int]bool{}
	for _, c := range tree.Comments {
		if strings.Contains(c.Text, "NOPMD") {
			lines[c.Line] = true
		}
	}
	return lines
}

// jsMessageArg is the argument XPathRule gives a rule's message: the
// node's image, which ECMAScript nodes do not have, or else the first of
// its Name, SimpleName, MethodName and Value attributes (a Label's Name,
// a literal's Value), or "null". For a Name node the port gives its
// identifier, where PMD gives null (see "Upstream bugs not reproduced").
func jsMessageArg(n *js.Node) string {
	if n.Kind == "Name" {
		return n.Identifier
	}
	for _, a := range n.XPathAttributes() {
		switch a.Name {
		case "Name", "SimpleName", "MethodName", "Value":
			if a.Type == xpath.Untyped {
				return "null"
			}
			return a.Value
		}
	}
	return "null"
}
