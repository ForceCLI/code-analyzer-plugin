package pmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex/rules"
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
	// apexRule is the Go port of a Java rule of Apex, nil for other rules.
	apexRule rules.Rule
	// propertyStrings are the rule's property values as String.valueOf
	// gives them, for "${name}" in messages.
	propertyStrings map[string]string
}

// isPortedRule reports whether the port runs the rule: the XPath rules of
// Apex and the Java rules of Apex that package rules ports, which run on
// the tree of engines/pmd/apex, the XPath rules and the Java rule
// ProtectSensitiveData of XML, which run on the tree of engines/pmd/xml,
// the XPath rules and the Java rule ConsistentReturn of JavaScript, which
// run on the tree of engines/pmd/js, and the XPath rule and the four Java
// rules of HTML, which run on the tree of engines/pmd/html.
func isPortedRule(info *ruleInfo) bool {
	switch info.LanguageID {
	case LanguageApex:
		return info.Def.IsXPath() || rules.Lookup(info.Def.Class) != nil
	case LanguageXML:
		return info.Def.IsXPath() || info.Def.Class == detectSecretsInCustomObjectsClass
	case "ecmascript":
		return info.Def.IsXPath() || info.Def.Class == consistentReturnClass
	case LanguageHTML:
		return info.Def.IsXPath() || htmlJavaRules[info.Def.Class]
	}
	return false
}

// compileRule prepares a ported rule.  The expression of an XPath rule is
// compiled with the rule's properties as variables, converted as PMD's
// DomainConversion converts them.
func compileRule(info *ruleInfo) (*rule, error) {
	if info.LanguageID == LanguageApex && !info.Def.IsXPath() {
		return compileApexRule(info)
	}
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
	q, err := xpath.Compile(ruleXPath(info.Def), vars)
	if err != nil {
		return nil, fmt.Errorf("rule %s: %w", info.Name, err)
	}
	return &rule{info: info, query: q, propertyStrings: strs}, nil
}

// compileApexRule creates the Go port of a Java rule of Apex with the
// properties the ruleset sets and the class's defaults for the others.
func compileApexRule(info *ruleInfo) (*rule, error) {
	def := rules.Lookup(info.Def.Class)
	values := map[string]string{}
	for _, p := range info.Def.Properties {
		values[p.Name] = p.Value
	}
	props, strs, err := def.ResolveProperties(values)
	if err != nil {
		return nil, fmt.Errorf("rule %s: %w", info.Name, err)
	}
	r, err := def.New(props)
	if err != nil {
		return nil, fmt.Errorf("rule %s: %w", info.Name, err)
	}
	return &rule{info: info, apexRule: r, propertyStrings: strs}, nil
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
func runApexFile(file string, apexRules []*rule) (violations []pmdViolation, perr *processingError) {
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
	nopmdLines := rules.NOPMDLines(root)
	var doc *xpath.Document[*apex.Node]
	for _, r := range apexRules {
		if r.apexRule != nil {
			ctx := rules.NewContext(file, r.info.Name)
			r.apexRule.Apply(root, ctx)
			for _, v := range ctx.Violations() {
				if rules.Suppressed(v.Node, v.BeginLine, nopmdLines, r.info.Name) {
					continue
				}
				pattern := v.Message
				if pattern == "" {
					pattern = r.info.Def.Message
				}
				message, err := r.format(pattern, v.Args)
				if err != nil {
					return nil, &processingError{File: file, Message: err.Error()}
				}
				violations = append(violations, pmdViolation{
					Rule:        r.info.Name,
					Message:     message,
					File:        file,
					BeginLine:   v.BeginLine,
					BeginColumn: v.BeginColumn,
					EndLine:     v.EndLine,
					EndColumn:   v.EndColumn,
				})
			}
			continue
		}
		if doc == nil {
			doc = apex.NewXPathDocument(root, filepath.Base(file))
		}
		nodes, err := xpath.Select(r.query, doc)
		if err != nil {
			return nil, &processingError{File: file, Message: fmt.Sprintf("PmdXPathException: rule %s: %v", r.info.Name, err)}
		}
		for _, n := range nodes {
			if rules.Suppressed(n, n.BeginLine, nopmdLines, r.info.Name) {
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
