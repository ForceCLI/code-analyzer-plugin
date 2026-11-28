package pmd

import (
	"fmt"
	"os"
	"path/filepath"

	pmdxml "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/xml"
	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/xpath"
)

// runXMLFile runs the rules on one XML file and returns the violations, or
// the processing error PMD would report.  PMD suppresses no violation of
// XML files: the XML parser records no NOPMD comments and XML has no
// annotations.
func runXMLFile(file string, rules []*rule) (violations []pmdViolation, perr *processingError) {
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
	root, err := pmdxml.Parse(decodeUTF8(data))
	if err != nil {
		return nil, &processingError{File: file, Message: "ParseException: Parse exception: " + err.Error()}
	}
	var doc *xpath.Document[*pmdxml.Node]
	add := func(r *rule, n *pmdxml.Node, message string) {
		violations = append(violations, pmdViolation{
			Rule:        r.info.Name,
			Message:     message,
			File:        file,
			BeginLine:   n.BeginLine,
			BeginColumn: n.BeginColumn,
			EndLine:     n.EndLine,
			EndColumn:   n.EndColumn,
		})
	}
	for _, r := range rules {
		if r.query == nil {
			// ProtectSensitiveData reports its own messages on the root
			// node (RuleContext.addViolationWithMessage).
			for _, m := range detectSecretsInCustomObjects(file, root) {
				message, err := r.format(m, nil)
				if err != nil {
					return nil, &processingError{File: file, Message: err.Error()}
				}
				add(r, root, message)
			}
			continue
		}
		if doc == nil {
			doc = pmdxml.NewXPathDocument(root, filepath.Base(file))
		}
		nodes, err := xpath.Select(r.query, doc)
		if err != nil {
			return nil, &processingError{File: file, Message: fmt.Sprintf("PmdXPathException: rule %s: %v", r.info.Name, err)}
		}
		for _, n := range nodes {
			message, err := r.message([]string{xmlMessageArg(n)})
			if err != nil {
				return nil, &processingError{File: file, Message: err.Error()}
			}
			add(r, n, message)
		}
	}
	return violations, nil
}

// xmlMessageArg is the argument XPathRule gives the rule's message: XML
// nodes have no image, so it is the first of the node's Name, SimpleName,
// MethodName and Value attributes, or "null".
func xmlMessageArg(n *pmdxml.Node) string {
	for _, a := range n.XPathAttributes() {
		switch a.Name {
		case "Name", "SimpleName", "MethodName", "Value":
			return a.Value
		}
	}
	return "null"
}
