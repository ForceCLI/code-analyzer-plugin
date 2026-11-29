package pmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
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
	// suppressRegex and suppressXPath are the compiled values of the
	// properties violationSuppressRegex and violationSuppressXPath.
	suppressRegex *rules.Regex
	suppressXPath *xpath.Query
	// appliedNode is the name of the node PMD applies an XPath rule to when
	// its expression starts with "//Name" in every branch (the rule chain),
	// or "" for the root node.
	appliedNode string
}

// isPortedRule reports whether the port runs the rule: the XPath rules of
// Apex and the Java rules of Apex that package rules ports, which run on
// the tree of engines/pmd/apex, the XPath rules and the Java rule
// ProtectSensitiveData of XML, which run on the tree of engines/pmd/xml,
// the XPath rules and the Java rule ConsistentReturn of JavaScript, which
// run on the tree of engines/pmd/js, the XPath rule and the four Java
// rules of HTML, which run on the tree of engines/pmd/html, and the XPath
// rules and the nine Java rules of Visualforce, which run on the tree of
// engines/pmd/vf.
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
	case LanguageVisualforce:
		return info.Def.IsXPath() || vfJavaRules[info.Def.Class]
	}
	return false
}

// errMessageNull is the NullPointerException of RuleContext.addViolation
// for a rule without a message.
var errMessageNull = errors.New("java.lang.NullPointerException: Message was null")

// compileRule prepares a ported rule. The expression of an XPath rule is
// compiled with the rule's properties as variables, converted as PMD's
// DomainConversion converts them. An XPath rule without an expression, or
// whose expression does not compile, is not run: notRun gives the warning.
func compileRule(info *ruleInfo) (r *rule, notRun string, err error) {
	def := info.Def
	vars := map[string]any{}
	strs := map[string]string{}
	for _, p := range def.Properties {
		typ := propertyTypeByName(p.Type)
		if typ == nil {
			strs[p.Name] = p.Value
			continue
		}
		value, err := typ.parse(p.Value)
		if err != nil {
			return nil, "", fmt.Errorf("rule %s: property %s: %w", info.Name, p.Name, err)
		}
		vars[p.Name] = xpathValue(value)
		strs[p.Name] = propertyString(value)
	}
	if info.LanguageID == LanguageApex && !def.IsXPath() {
		r, err = compileApexRule(info)
		if err != nil {
			return nil, "", err
		}
	} else {
		r = &rule{info: info, propertyStrings: strs}
	}
	if def.SuppressRegex != "" {
		if r.suppressRegex, err = rules.CompileRegex(def.SuppressRegex); err != nil {
			return nil, "", fmt.Errorf("rule %s: property %s: %w", info.Name, violationSuppressRegexProperty, err)
		}
	}
	if def.SuppressXPath != "" {
		if r.suppressXPath, err = xpath.Compile(def.SuppressXPath, vars); err != nil {
			return nil, getMessage("RuleNotRunInvalidXPath", info.Name, err.Error()), nil
		}
	}
	if !def.IsXPath() {
		return r, "", nil
	}
	if strings.TrimSpace(def.XPath) == "" {
		return nil, getMessage("RuleNotRunMissingXPath", info.Name), nil
	}
	r.propertyStrings["xpath"] = def.XPath
	expr := ruleXPath(def)
	if r.query, err = xpath.Compile(expr, vars); err != nil {
		return nil, getMessage("RuleNotRunInvalidXPath", info.Name, err.Error()), nil
	}
	r.appliedNode = ruleChainNode(expr)
	return r, "", nil
}

var ruleChainBranch = regexp.MustCompile(`^\s*//\s*([A-Za-z_][\w.-]*)\s*(?:\[|/|$)`)

// ruleChainNode returns the name of the nodes PMD's rule chain applies an
// expression to: the name after "//" when every branch of a union starts
// with "//" and the same name, or "" (the root node).
func ruleChainNode(expr string) string {
	name := ""
	depth := 0
	start := 0
	branches := []string{}
	for i, c := range expr {
		switch c {
		case '[', '(':
			depth++
		case ']', ')':
			depth--
		case '|':
			if depth == 0 {
				branches = append(branches, expr[start:i])
				start = i + 1
			}
		}
	}
	branches = append(branches, expr[start:])
	for _, b := range branches {
		m := ruleChainBranch.FindStringSubmatch(b)
		if m == nil || (name != "" && m[1] != name) {
			return ""
		}
		name = m[1]
	}
	return name
}

// ruleError is the processing error of a rule that failed on a file. A
// rule without a message fails on the first violation it reports, with
// the node PMD applied the rule to: for an XPath rule the node its rule
// chain visits or the root node (rootName), for a Java rule the node of
// the violation (violationNode), which is the node of the rule's target
// selector for the ported rules.
func (r *rule) ruleError(file, rootName, violationNode string, err error) processingError {
	if !errors.Is(err, errMessageNull) {
		return processingError{File: file, Message: err.Error()}
	}
	node := violationNode
	if r.query != nil {
		node = r.appliedNode
		if node == "" {
			node = rootName
		}
	}
	return processingError{File: file, Message: "ContextedRuntimeException: " + errMessageNull.Error() +
		"\nException Context:\n\t[1:Rule applied on node=" + node + "]\n---------------------------------"}
}

// suppressedByProperties reports whether violationSuppressRegex matches
// the message or violationSuppressXPath selects anything from the node
// (ViolationSuppressor.REGEX_SUPPRESSOR and XPATH_SUPPRESSOR); matches
// evaluates the expression with the node as context item.
func (r *rule) suppressedByProperties(message string, matches func(*xpath.Query) (bool, error)) (bool, error) {
	if r.suppressRegex != nil && r.suppressRegex.Matches(message) {
		return true, nil
	}
	if r.suppressXPath != nil {
		return matches(r.suppressXPath)
	}
	return false, nil
}

// compileApexRule creates the Go port of a Java rule of Apex with the
// properties the ruleset sets and the class's defaults for the others.
func compileApexRule(info *ruleInfo) (*rule, error) {
	def := rules.Lookup(info.Def.Class)
	declared := map[string]bool{}
	for _, p := range def.Properties {
		declared[p.Name] = true
	}
	values := map[string]string{}
	for _, p := range info.Def.Properties {
		if declared[p.Name] && !p.Defined {
			values[p.Name] = p.Value
		}
	}
	props, strs, err := def.ResolveProperties(values)
	if err != nil {
		return nil, fmt.Errorf("rule %s: %w", info.Name, err)
	}
	for _, p := range info.Def.Properties {
		if !declared[p.Name] {
			strs[p.Name] = p.Value
			if typ := propertyTypeByName(p.Type); typ != nil {
				if v, err := typ.parse(p.Value); err == nil {
					strs[p.Name] = propertyString(v)
				}
			}
		}
	}
	r, err := def.New(props)
	if err != nil {
		return nil, fmt.Errorf("rule %s: %w", info.Name, err)
	}
	return &rule{info: info, apexRule: r, propertyStrings: strs}, nil
}

// runApexFile runs the rules on one Apex file and returns the violations
// that are not suppressed, and the processing errors PMD would report: one
// for a file that does not parse, or one for each rule that fails.
func runApexFile(file string, apexRules []*rule) (violations []pmdViolation, perrs []processingError) {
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
	root, err := apex.ParseWithOptions(decodeUTF8(data), file, apex.ParseOptions{SuppressMarker: apex.DefaultSuppressMarker})
	if err != nil {
		return nil, []processingError{{File: file, Message: "ParseException: " + apexParseErrorMessage(err)}}
	}
	nopmdLines := rules.NOPMDLines(root)
	var doc *xpath.Document[*apex.Node]
	document := func() *xpath.Document[*apex.Node] {
		if doc == nil {
			doc = apex.NewXPathDocument(root, filepath.Base(file))
		}
		return doc
	}
	for _, r := range apexRules {
		var ruleViolations []pmdViolation
		errNode := ""
		add := func(n *apex.Node, pattern string, args []string, beginLine, beginColumn, endLine, endColumn int) error {
			if rules.Suppressed(n, beginLine, nopmdLines, r.info.Name) {
				return nil
			}
			message, err := r.format(pattern, args)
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
				BeginLine:   beginLine,
				BeginColumn: beginColumn,
				EndLine:     endLine,
				EndColumn:   endColumn,
			})
			return nil
		}
		var ruleErr error
		if r.apexRule != nil {
			ctx := rules.NewContext(file, r.info.Name)
			r.apexRule.Apply(root, ctx)
			for _, v := range ctx.Violations() {
				if ruleErr = add(v.Node, v.Message, v.Args, v.BeginLine, v.BeginColumn, v.EndLine, v.EndColumn); ruleErr != nil {
					break
				}
			}
		} else {
			nodes, err := xpath.Select(r.query, document())
			if err != nil {
				ruleErr = fmt.Errorf("PmdXPathException: rule %s: %v", r.info.Name, err)
			}
			for _, n := range nodes {
				if ruleErr = add(n, "", []string{messageArg(n)}, n.BeginLine, n.BeginColumn, n.EndLine, n.EndColumn); ruleErr != nil {
					break
				}
			}
		}
		if ruleErr != nil {
			perrs = append(perrs, r.ruleError(file, root.Kind, errNode, ruleErr))
			continue
		}
		violations = append(violations, ruleViolations...)
	}
	return violations, perrs
}

// message formats the rule's message with the arguments as PMD's
// RuleContext.makeMessage does.
func (r *rule) message(args []string) (string, error) {
	return r.format("", args)
}

// format formats a message with the arguments and the rule's properties;
// an empty message stands for the rule's message.
func (r *rule) format(message string, args []string) (string, error) {
	if message == "" {
		if !r.info.Def.HasMessage {
			return "", errMessageNull
		}
		message = r.info.Def.Message
	}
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
