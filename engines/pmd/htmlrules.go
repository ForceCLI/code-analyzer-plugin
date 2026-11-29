package pmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/html"
	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/xpath"
)

// The Java rules of HTML: PMD's two rules of category/html/bestpractices
// (in package html) and the two AppExchange rules of
// sfca/rulesets/AppExchange_html.xml (below).
const (
	unnecessaryTypeAttributeClass         = "net.sourceforge.pmd.lang.html.rule.bestpractices.UnnecessaryTypeAttributeRule"
	useAltAttributeForImagesClass         = "net.sourceforge.pmd.lang.html.rule.bestpractices.UseAltAttributeForImagesRule"
	detectHardCodedCredentialsInAuraClass = "com.salesforce.security.pmd.html.DetectHardCodedCredentialsInAura"
	detectUnescapedHtmlInAuraClass        = "com.salesforce.security.pmd.html.DetectUnescapedHtmlInAura"
)

var htmlJavaRules = map[string]bool{
	unnecessaryTypeAttributeClass:         true,
	useAltAttributeForImagesClass:         true,
	detectHardCodedCredentialsInAuraClass: true,
	detectUnescapedHtmlInAuraClass:        true,
}

// htmlFinding is a node a Java rule reports, with the message it gives
// (RuleContext.addViolationWithMessage) or "" for the rule's message.
type htmlFinding struct {
	node    *html.Node
	message string
}

// runHTMLFile runs the rules on one HTML file and returns the violations
// and the processing errors of rules that fail. PMD suppresses no
// violation of HTML files with NOPMD comments: its HTML parser records
// none.
func runHTMLFile(file string, rules []*rule) (violations []pmdViolation, perrs []processingError) {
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
	root := html.Parse(decodeUTF8(data))
	var doc *xpath.Document[*html.Node]
	document := func() *xpath.Document[*html.Node] {
		if doc == nil {
			doc = html.NewXPathDocument(root, filepath.Base(file))
		}
		return doc
	}
	for _, r := range rules {
		var findings []htmlFinding
		var ruleErr error
		if r.query != nil {
			nodes, err := xpath.Select(r.query, document())
			if err != nil {
				ruleErr = fmt.Errorf("PmdXPathException: rule %s: %v", r.info.Name, err)
			}
			for _, n := range nodes {
				findings = append(findings, htmlFinding{node: n})
			}
		} else {
			findings = runHTMLJavaRule(r.info.Def.Class, root)
		}
		var ruleViolations []pmdViolation
		errNode := ""
		for _, f := range findings {
			var message string
			if f.message != "" {
				message, ruleErr = r.format(f.message, nil)
			} else {
				message, ruleErr = r.message([]string{htmlMessageArg(f.node)})
			}
			if ruleErr != nil {
				errNode = f.node.XPathName()
				break
			}
			n := f.node
			var suppressed bool
			suppressed, ruleErr = r.suppressedByProperties(message, func(q *xpath.Query) (bool, error) {
				return xpath.Matches(q, document(), n)
			})
			if ruleErr != nil {
				break
			}
			if suppressed {
				continue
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
		}
		if ruleErr != nil {
			perrs = append(perrs, r.ruleError(file, root.XPathName(), errNode, ruleErr))
			continue
		}
		violations = append(violations, ruleViolations...)
	}
	return violations, perrs
}

func runHTMLJavaRule(class string, root *html.Node) []htmlFinding {
	var nodes []*html.Node
	switch class {
	case unnecessaryTypeAttributeClass:
		nodes = html.UnnecessaryTypeAttribute(root)
	case useAltAttributeForImagesClass:
		nodes = html.UseAltAttributeForImages(root)
	case detectHardCodedCredentialsInAuraClass:
		return detectHardCodedCredentialsInAura(root)
	case detectUnescapedHtmlInAuraClass:
		nodes = detectUnescapedHtmlInAura(root)
	}
	findings := make([]htmlFinding, len(nodes))
	for i, n := range nodes {
		findings[i] = htmlFinding{node: n}
	}
	return findings
}

// htmlMessageArg is the argument XPathRule gives the rule's message: HTML
// nodes have no image, so it is the first of the node's Name, SimpleName,
// MethodName and Value attributes, or "null".
func htmlMessageArg(n *html.Node) string {
	for _, a := range n.XPathAttributes() {
		switch a.Name {
		case "Name", "SimpleName", "MethodName", "Value":
			return a.Value
		}
	}
	return "null"
}

// auraHardcodedSecretViolation is
// DetectHardCodedCredentialsInAura.AURA_HARDCODED_SECRET_VIOLATION, a
// String.format pattern. It names aura:attribute also for the attributes
// of a c: component, as upstream does.
const auraHardcodedSecretViolation = `Detected a potential hard coded secret in aura:attribute "%s"`

// detectHardCodedCredentialsInAura is DetectHardCodedCredentialsInAura
// (pmd-rules/src/main/java/com/salesforce/security/pmd/html/
// DetectHardCodedCredentialsInAura.java): an aura:attribute of type
// String or List (or without a type) with a default value and a name that
// is a potential secret, and each attribute of a c: component whose name
// is a potential secret. An aura:attribute without a name is not a secret,
// where upstream throws a NullPointerException (PORT_NOTES.md, "Upstream
// bugs not reproduced").
func detectHardCodedCredentialsInAura(root *html.Node) []htmlFinding {
	var out []htmlFinding
	for _, n := range html.Elements(root) {
		switch {
		case strings.EqualFold(n.Name, "aura:attribute"):
			attrName, hasName := n.Attribute("name")
			if typ, ok := n.Attribute("type"); ok && !strings.EqualFold(typ, "string") && !strings.EqualFold(typ, "list") {
				continue
			}
			if def, _ := n.Attribute("default"); def == "" {
				continue
			}
			if hasName && isAPotentialSecret(attrName) {
				out = append(out, htmlFinding{node: n, message: fmt.Sprintf(auraHardcodedSecretViolation, attrName)})
			}
		case strings.HasPrefix(javaUpperCase(n.Name), "C:"):
			for _, a := range n.Attrs {
				if isAPotentialSecret(a.Name) {
					out = append(out, htmlFinding{node: n, message: fmt.Sprintf(auraHardcodedSecretViolation, a.Name)})
				}
			}
		}
	}
	return out
}

// detectUnescapedHtmlInAura is DetectUnescapedHtmlInAura: each
// aura:unescapedHtml element, in any case.
func detectUnescapedHtmlInAura(root *html.Node) []*html.Node {
	var out []*html.Node
	for _, n := range html.Elements(root) {
		if strings.EqualFold(n.Name, "aura:unescapedHtml") {
			out = append(out, n)
		}
	}
	return out
}
