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
func runJSFile(file string, rules []*rule) (violations []pmdViolation, perr *processingError) {
	defer func() {
		if r := recover(); r != nil {
			violations = nil
			perr = &processingError{File: file, Message: fmt.Sprintf("Exception: %v", r)}
		}
	}()
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, &processingError{File: file, Message: "IOException: " + err.Error()}
	}
	tree, err := js.Parse(decodeUTF8(data), js.Options{})
	if err != nil {
		return nil, &processingError{File: file, Message: "ParseException: Parse exception: " + err.Error()}
	}
	nopmd := jsSuppressionLines(tree)
	var doc *xpath.Document[*js.Node]
	add := func(r *rule, n *js.Node, arg string) *processingError {
		if nopmd[n.BeginLine] {
			return nil
		}
		message, err := r.message([]string{arg})
		if err != nil {
			return &processingError{File: file, Message: err.Error()}
		}
		violations = append(violations, pmdViolation{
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
	for _, r := range rules {
		var nodes []*js.Node
		if r.query == nil {
			// ConsistentReturnRule adds its violations with the
			// rule's message and no argument.
			nodes = js.ConsistentReturn(tree.Root)
		} else {
			if doc == nil {
				doc = js.NewXPathDocument(tree.Root, filepath.Base(file))
			}
			nodes, err = xpath.Select(r.query, doc)
			if err != nil {
				return nil, &processingError{File: file, Message: fmt.Sprintf("PmdXPathException: rule %s: %v", r.info.Name, err)}
			}
		}
		for _, n := range nodes {
			if perr := add(r, n, jsMessageArg(n)); perr != nil {
				return nil, perr
			}
		}
	}
	return violations, nil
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
