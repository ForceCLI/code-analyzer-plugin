package pmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex/summit"
	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/xpath"
)

// pmdViolation is a violation as PMD reports it: the rule's PMD name, the
// formatted message and the location of the node.
type pmdViolation struct {
	Rule        string
	Message     string
	File        string
	BeginLine   int
	BeginColumn int
	EndLine     int
	EndColumn   int
}

// processingError is a file PMD could not analyze, with PMD's message.
type processingError struct {
	File    string
	Message string
}

// rule is a rule ready to run: an XPath rule with its compiled
// expression, or a Java rule that the port implements in Go.
type rule struct {
	info *ruleInfo
	// query is the compiled expression of an XPath rule, nil for a Java
	// rule.
	query *xpath.Query
	// propertyStrings are the rule's property values as String.valueOf
	// gives them, for "${name}" in messages.
	propertyStrings map[string]string
}

// isPortedRule reports whether the port runs the rule: the XPath rules of
// Apex, which run on the tree of engines/pmd/apex, and the XPath rules and
// the Java rule ProtectSensitiveData of XML, which run on the tree of
// engines/pmd/xml.
func isPortedRule(info *ruleInfo) bool {
	switch info.LanguageID {
	case LanguageApex:
		return info.Def.IsXPath()
	case LanguageXML:
		return info.Def.IsXPath() || info.Def.Class == detectSecretsInCustomObjectsClass
	}
	return false
}

// compileRule prepares a ported rule.  The expression of an XPath rule is
// compiled with the rule's properties as variables, converted as PMD's
// DomainConversion converts them.
func compileRule(info *ruleInfo) (*rule, error) {
	vars := map[string]any{}
	strs := map[string]string{}
	for _, p := range info.Def.Properties {
		value, str, err := propertyValue(p)
		if err != nil {
			return nil, fmt.Errorf("rule %s: %w", info.Name, err)
		}
		vars[p.Name] = value
		strs[p.Name] = str
	}
	if !info.Def.IsXPath() {
		return &rule{info: info, propertyStrings: strs}, nil
	}
	strs["xpath"] = info.Def.XPath
	q, err := xpath.Compile(info.Def.XPath, vars)
	if err != nil {
		return nil, fmt.Errorf("rule %s: %w", info.Name, err)
	}
	return &rule{info: info, query: q, propertyStrings: strs}, nil
}

// propertyValue converts the value of a property of a ruleset to its Go
// value for XPath and to its string value.
func propertyValue(p ruleProperty) (any, string, error) {
	v := p.Value
	switch p.Type {
	case "Boolean":
		b := strings.TrimSpace(v) == "true"
		return b, strconv.FormatBool(b), nil
	case "Integer", "Long":
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return nil, "", fmt.Errorf("property %s: %q is not an integer", p.Name, v)
		}
		return n, strconv.Itoa(n), nil
	case "Double":
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return nil, "", fmt.Errorf("property %s: %q is not a number", p.Name, v)
		}
		return f, v, nil
	case "List[String]":
		items := []string{}
		for _, item := range strings.Split(v, ",") {
			if item = strings.TrimSpace(item); item != "" {
				items = append(items, item)
			}
		}
		return items, "[" + strings.Join(items, ", ") + "]", nil
	}
	// String, Regex (an xs:string in XPath) and the properties that set a
	// value of a property the rule class declares.
	return v, v, nil
}

// runApexFile runs the rules on one Apex file and returns the violations
// that are not suppressed, or the processing error PMD would report.
func runApexFile(file string, rules []*rule) (violations []pmdViolation, perr *processingError) {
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
	root, err := apex.ParseWithOptions(decodeUTF8(data), file, apex.ParseOptions{SuppressMarker: apex.DefaultSuppressMarker})
	if err != nil {
		return nil, &processingError{File: file, Message: "ParseException: " + apexParseErrorMessage(err)}
	}
	nopmdLines := map[int]bool{}
	for _, c := range root.SuppressionComments() {
		nopmdLines[c.Line] = true
	}
	doc := apex.NewXPathDocument(root, filepath.Base(file))
	for _, r := range rules {
		nodes, err := xpath.Select(r.query, doc)
		if err != nil {
			return nil, &processingError{File: file, Message: fmt.Sprintf("PmdXPathException: rule %s: %v", r.info.Name, err)}
		}
		for _, n := range nodes {
			if nopmdLines[n.BeginLine] || suppressedByAnnotation(n, r.info.Name) {
				continue
			}
			message, err := r.message([]string{messageArg(n)})
			if err != nil {
				return nil, &processingError{File: file, Message: err.Error()}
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
		}
	}
	return violations, nil
}

// message formats the rule's message with the arguments as PMD's
// RuleContext.makeMessage does.
func (r *rule) message(args []string) (string, error) {
	return r.format(r.info.Def.Message, args)
}

// format formats a message with the arguments and the rule's
// properties.
func (r *rule) format(message string, args []string) (string, error) {
	return makeMessage(message, args, func(name string) (string, bool) {
		s, ok := r.propertyStrings[name]
		return s, ok
	})
}

// apexParseErrorMessage gives the message of the exception PMD throws for
// an Apex file that does not parse.
func apexParseErrorMessage(err error) string {
	var parseErr *summit.ParseError
	if errors.As(err, &parseErr) {
		return "Parse exception: com.google.summit.SummitAST$ParseException: " + parseErr.Error()
	}
	return err.Error()
}

// messageArg is the argument XPathRule gives the rule's message: the
// node's image, or else the first of its Name, SimpleName, MethodName and
// Value attributes.  "null" stands for no value, as MessageFormat writes a
// null argument.
func messageArg(n *apex.Node) string {
	if image, ok := n.Attribute("Image"); ok && image != "" {
		return image
	}
	for _, a := range n.Attributes() {
		switch a.Name {
		case "Name", "SimpleName", "MethodName", "Value":
			return a.Value
		}
	}
	return "null"
}

// suppressedByAnnotation is ApexAnnotationSuppressor: a @SuppressWarnings
// annotation on the node or an enclosing declaration, with a value that
// lists "PMD", "PMD.<rule name>" or "all", suppresses the violation.  For
// the root node, the annotations of its children count too.
func suppressedByAnnotation(n *apex.Node, ruleName string) bool {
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
			if name, _ := annotation.Attribute("Name"); !strings.EqualFold(name, "SuppressWarnings") {
				continue
			}
			for _, param := range annotation.Children {
				if param.Kind != "AnnotationParameter" {
					continue
				}
				value, _ := param.Attribute("Value")
				for _, part := range strings.Split(value, ",") {
					part = javaTrim(part)
					if part == "PMD" || part == "PMD."+ruleName || part == "all" {
						return true
					}
				}
			}
		}
	}
	return false
}
