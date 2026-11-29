package pmd

import (
	"fmt"
	"os"
	"path/filepath"

	pmdxml "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/xml"
	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/xpath"
)

// runXMLFile runs the rules on one XML file and returns the violations,
// and the processing errors PMD would report. PMD suppresses no violation
// of XML files with NOPMD comments: the XML parser records none and XML
// has no annotations.
func runXMLFile(file string, rules []*rule) (violations []pmdViolation, perrs []processingError) {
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
	root, err := pmdxml.Parse(decodeUTF8(data))
	if err != nil {
		return nil, []processingError{{File: file, Message: "ParseException: Parse exception: " + err.Error()}}
	}
	var doc *xpath.Document[*pmdxml.Node]
	document := func() *xpath.Document[*pmdxml.Node] {
		if doc == nil {
			doc = pmdxml.NewXPathDocument(root, filepath.Base(file))
		}
		return doc
	}
	for _, r := range rules {
		var ruleViolations []pmdViolation
		errNode := ""
		add := func(n *pmdxml.Node, pattern string, args []string) error {
			message, err := r.format(pattern, args)
			if err != nil {
				errNode = n.XPathName()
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
		var ruleErr error
		if r.query == nil {
			// ProtectSensitiveData reports its own messages on the root
			// node (RuleContext.addViolationWithMessage).
			for _, m := range detectSecretsInCustomObjects(file, root) {
				if ruleErr = add(root, m, nil); ruleErr != nil {
					break
				}
			}
		} else {
			nodes, err := xpath.Select(r.query, document())
			if err != nil {
				ruleErr = fmt.Errorf("PmdXPathException: rule %s: %v", r.info.Name, err)
			}
			for _, n := range nodes {
				if ruleErr = add(n, "", []string{xmlMessageArg(n)}); ruleErr != nil {
					break
				}
			}
		}
		if ruleErr != nil {
			perrs = append(perrs, r.ruleError(file, root.XPathName(), errNode, ruleErr))
			continue
		}
		violations = append(violations, ruleViolations...)
	}
	return violations, perrs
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
