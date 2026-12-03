package pmd

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex/rules"
	pmdxml "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/xml"
)

// This file ports how PMD 7.29.0 loads rulesets (RuleSetLoader,
// RuleSetFactory, RuleFactory and RuleSetReferenceId of pmd-core) with the
// reporter that code-analyzer-pmd-engine's describe command installs
// (PmdErrorListener): every warning and error PMD reports about a ruleset
// fails the load, except the warnings about rules scheduled for removal,
// which are passed on.

// ruleSetLoadException is a RuleSetLoadException: its message is "Cannot
// load ruleset <reference>: <cause>".
type ruleSetLoadException struct{ message string }

func (e *ruleSetLoadException) Error() string { return e.message }

// runtimeException is another exception thrown while a ruleset is loaded:
// the RuntimeException of PmdErrorListener ("PMD threw an unexpected
// exception: ...") or an IllegalArgumentException of PMD.
type runtimeException struct{ message string }

func (e *runtimeException) Error() string { return e.message }

// unexpected is the RuntimeException PmdErrorListener throws for a
// message.
func unexpected(message string) error {
	return &runtimeException{message: "PMD threw an unexpected exception:\n" + message}
}

// refID is RuleSetReferenceId: a reference to a ruleset (a file, URL or
// classpath resource), to a rule of a ruleset, or to a rule by its name
// alone.
type refID struct {
	ruleSetReference string
	absolute         bool
	ruleName         string
	hasRuleName      bool
	originalRef      string
}

func isFullRuleSetName(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), ".xml")
}

// newRefID parses a reference as new RuleSetReferenceId(id) does.
func newRefID(id string) refID {
	ref := javaTrim(id)
	r := refID{originalRef: ref}
	var tempRuleName string
	hasTemp := false
	if i := max(strings.LastIndex(ref, "/"), strings.LastIndex(ref, `\`)); i >= 0 && i != len(ref)-1 {
		tempRuleName = ref[i+1:]
		hasTemp = true
	}
	tempRuleSet := ""
	if hasTemp {
		tempRuleSet = ref[:len(ref)-len(tempRuleName)-1]
	}
	switch {
	case isFullRuleSetName(ref):
		r.ruleSetReference, r.absolute = ref, true
	case hasTemp && isFullRuleSetName(tempRuleSet):
		r.ruleSetReference, r.absolute = tempRuleSet, true
		r.ruleName, r.hasRuleName = tempRuleName, true
	case !strings.ContainsAny(ref, `/\`):
		r.ruleName, r.hasRuleName = ref, true
	default:
		r.ruleSetReference, r.absolute = ref, true
	}
	return r
}

// newRefIDIn is new RuleSetReferenceId(name, parent): the rule of the name
// in the parent's ruleset.
func newRefIDIn(name string, parent refID) refID {
	return refID{ruleSetReference: parent.ruleSetReference, absolute: true, ruleName: javaTrim(name), hasRuleName: true, originalRef: javaTrim(name)}
}

func (r refID) allRules() bool { return !r.hasRuleName }

// resolveSibling is RuleSetReferenceId.resolveSibling (PMD 7.28.0): a
// reference to a ruleset file by a relative path is resolved against the
// folder of the referencing ruleset when that gives an existing file;
// otherwise it is returned unchanged, to be resolved as a file, a URL or a
// class path resource. Java's File resolves a relative folder against the
// folder Java runs in, the engine's installation folder, where no ruleset
// of the user is, so only an absolute folder is used.
func resolveSibling(parent, ref refID) refID {
	if !parent.absolute || !ref.absolute || filepath.IsAbs(ref.ruleSetReference) {
		return ref
	}
	dir, ok := javaParentFile(parent.ruleSetReference)
	if !ok || !filepath.IsAbs(dir) {
		return ref
	}
	sibling := javaFileChild(dir, ref.ruleSetReference)
	if info, err := os.Stat(sibling); err != nil || !info.Mode().IsRegular() {
		return ref
	}
	return refID{ruleSetReference: sibling, absolute: true, ruleName: ref.ruleName, hasRuleName: ref.hasRuleName, originalRef: sibling}
}

// javaNormalize is the path normalization of Java's File on Unix:
// repeated separators are joined and a trailing separator is removed.
func javaNormalize(p string) string {
	var b strings.Builder
	prev := byte(0)
	for i := 0; i < len(p); i++ {
		if p[i] == '/' && prev == '/' {
			continue
		}
		b.WriteByte(p[i])
		prev = p[i]
	}
	out := b.String()
	if len(out) > 1 && strings.HasSuffix(out, "/") {
		out = out[:len(out)-1]
	}
	return out
}

// javaParentFile is new File(p).getParent(): the path before the last
// separator, "/" for a file in the root folder, and false for a path
// without a separator.
func javaParentFile(p string) (string, bool) {
	p = javaNormalize(p)
	i := strings.LastIndexByte(p, '/')
	switch {
	case i < 0:
		return "", false
	case i == 0:
		if len(p) > 1 {
			return "/", true
		}
		return "", false
	}
	return p[:i], true
}

// javaFileChild is new File(dir, child).getPath(), which does not resolve
// "." and ".." segments.
func javaFileChild(dir, child string) string {
	child = javaNormalize(child)
	if dir == "/" {
		return "/" + strings.TrimPrefix(child, "/")
	}
	return dir + "/" + strings.TrimPrefix(child, "/")
}

func (r refID) String() string {
	if !r.absolute {
		return r.ruleName
	}
	if r.allRules() {
		return r.ruleSetReference
	}
	return r.ruleSetReference + "/" + r.ruleName
}

// parseRefs is RuleSetReferenceId.parse: a ref attribute may list several
// references, separated by commas.
func parseRefs(ref string) []refID {
	if strings.TrimSpace(ref) == "" {
		return nil
	}
	if !strings.Contains(ref, ",") {
		return []refID{newRefID(ref)}
	}
	var out []refID
	for _, part := range strings.Split(ref, ",") {
		out = append(out, newRefID(javaTrim(part)))
	}
	return out
}

// rulesetLoader is a RuleSetFactory with the reporter of the describe
// command.
type rulesetLoader struct {
	resources                       *resources
	warn                            func(string)
	warnDeprecated                  bool
	includeDeprecatedRuleReferences bool
}

// newRulesetLoader returns the loader of RuleSetLoader.fromPmdConfig.
// warn receives the warnings about rules scheduled for removal.
func newRulesetLoader(res *resources, warn func(string)) *rulesetLoader {
	if warn == nil {
		warn = func(string) {}
	}
	return &rulesetLoader{resources: res, warn: warn, warnDeprecated: true}
}

// nested is the factory RuleSetFactory creates to load a referenced
// ruleset: the same, without warnings about deprecated rules.
func (l *rulesetLoader) nested() *rulesetLoader {
	c := *l
	c.warnDeprecated = false
	return &c
}

// loadFromResource is RuleSetLoader.loadFromResource: an exception other
// than a RuleSetLoadException becomes one of this ruleset.
func (l *rulesetLoader) loadFromResource(path string) (*ruleset, error) {
	id := newRefID(path)
	rs, err := l.createRuleSet(id, l.includeDeprecatedRuleReferences)
	if err != nil {
		if _, ok := err.(*ruleSetLoadException); ok {
			return nil, err
		}
		return nil, &ruleSetLoadException{message: "Cannot load ruleset " + id.String() + ": " + err.Error()}
	}
	return rs, nil
}

// embeddedRulesets caches the rulesets read from rulesetFiles, which do
// not change: the key is the reference and the loader's settings.
var embeddedRulesets struct {
	sync.Mutex
	byKey map[string]*ruleset
}

// createRuleSet is RuleSetFactory.readDocument. With a rule name, the
// reference loads only the rule elements of that name.
func (l *rulesetLoader) createRuleSet(id refID, withDeprecatedRuleReferences bool) (*ruleset, error) {
	if !id.absolute {
		return nil, &runtimeException{message: "Cannot resolve rule/ruleset reference '" + id.String() + "' - reference is not absolute"}
	}
	data, source := l.resources.open(id.ruleSetReference)
	switch source {
	case resourceNotFound:
		return nil, &ruleSetLoadException{message: "Cannot load ruleset " + id.String() + ": Cannot resolve rule/ruleset reference '" + id.originalRef +
			"'.  Make sure the resource is a valid file or URL and is on the CLASSPATH. Use --debug (or a fine log level) to see the current classpath."}
	case resourceDirectory:
		// Reading a folder fails with the IOException "Is a directory".
		return nil, &ruleSetLoadException{message: "Cannot load ruleset " + id.String() + ": Is a directory"}
	}
	key := fmt.Sprintf("%s|%v|%v|%v", id.String(), withDeprecatedRuleReferences, l.warnDeprecated, l.includeDeprecatedRuleReferences)
	if source == resourceEmbedded {
		embeddedRulesets.Lock()
		rs, ok := embeddedRulesets.byKey[key]
		embeddedRulesets.Unlock()
		if ok {
			return rs, nil
		}
	}
	doc, message, ok := parseRulesetDocument(decodeUTF8(data), id.ruleSetReference)
	if !ok {
		return nil, unexpected(message)
	}
	rep := &xmlReporter{doc: doc, warn: l.warn}
	rs := &ruleset{File: id.ruleSetReference}
	if err := l.parseRulesetNode(id, withDeprecatedRuleReferences, doc, rs, rep); err != nil {
		return nil, err
	}
	if source == resourceEmbedded {
		embeddedRulesets.Lock()
		if embeddedRulesets.byKey == nil {
			embeddedRulesets.byKey = map[string]*ruleset{}
		}
		embeddedRulesets.byKey[key] = rs
		embeddedRulesets.Unlock()
	}
	return rs, nil
}

// createRule is RuleSetFactory.createRule: the rule of the name in its
// ruleset, or nil.
func (l *rulesetLoader) createRule(id refID, withDeprecatedRuleReferences bool) (*ruleDef, error) {
	rs, err := l.createRuleSet(id, withDeprecatedRuleReferences)
	if err != nil {
		return nil, err
	}
	return rs.ruleByName(id.ruleName), nil
}

// xmlReporter is PmdXmlReporterImpl with PmdErrorListener behind it.
type xmlReporter struct {
	doc  *rulesetDocument
	warn func(string)
}

// error reports an error at an element, or at its attribute when
// attrName is not empty, and returns the exception PmdErrorListener throws.
func (r *xmlReporter) error(n *pmdxml.Node, attrName, message string) error {
	return unexpected(r.doc.pos.format(xmlError, r.doc.pos.position(n, attrName), message))
}

// warning reports a warning. A warning about a rule scheduled for removal
// is passed on and the load goes on; every other warning fails the load.
func (r *xmlReporter) warning(n *pmdxml.Node, attrName, message string) error {
	full := r.doc.pos.format(xmlWarning, r.doc.pos.position(n, attrName), message)
	if strings.Contains(full, "Discontinue using Rule ") {
		r.warn(full)
		return nil
	}
	return unexpected(full)
}

// cause reports an error caused by an exception: PmdErrorListener throws
// with the exception's message.
func (r *xmlReporter) cause(message string) error {
	return unexpected(message)
}

func (l *rulesetLoader) parseRulesetNode(id refID, withDeprecatedRuleReferences bool, doc *rulesetDocument, rs *ruleset, rep *xmlReporter) error {
	root := doc.root.DocumentElement()
	if name, ok := attr(root, "name"); ok {
		rs.Name = name
	} else {
		if err := rep.warning(root, "", "RuleSet name is missing. Future versions of PMD will require it."); err != nil {
			return err
		}
		rs.Name = "Missing RuleSet Name"
	}
	rulesetReferences := map[string]bool{}
	hasDescription := false
	for _, node := range elementChildren(root) {
		text := parseTextNode(node)
		switch node.Name {
		case "description":
			rs.Description = text
			hasDescription = true
		case "include-pattern", "exclude-pattern":
			re, err := rules.CompileRegex(text)
			if err != nil {
				return rep.cause(err.Error())
			}
			if node.Name == "include-pattern" {
				rs.IncludePatterns = append(rs.IncludePatterns, re)
			} else {
				rs.ExcludePatterns = append(rs.ExcludePatterns, re)
			}
		case "rule":
			if err := l.parseRuleNode(id, rs, node, withDeprecatedRuleReferences, rulesetReferences, rep); err != nil {
				return err
			}
		default:
			return rep.error(node, "", fmt.Sprintf("Unexpected element '%s' in ruleset", node.Name))
		}
	}
	if !hasDescription {
		if err := rep.warning(root, "", "RuleSet description is missing. Future versions of PMD will require it."); err != nil {
			return err
		}
		rs.Description = "Missing description"
	}
	return nil
}

func (l *rulesetLoader) parseRuleNode(id refID, rs *ruleset, node *pmdxml.Node, withDeprecatedRuleReferences bool, rulesetReferences map[string]bool, rep *xmlReporter) error {
	if ref, ok := attr(node, "ref"); ok {
		refs := parseRefs(ref)
		if len(refs) > 1 && l.warnDeprecated {
			if err := rep.warning(node, "ref", "Using a comma separated list as a ref attribute is deprecated. All references but the first are ignored."); err != nil {
				return err
			}
		} else if len(refs) == 0 {
			if err := rep.warning(node, "ref", "Empty ref attribute"); err != nil {
				return err
			}
		}
		if len(refs) > 0 {
			other := resolveSibling(id, refs[0])
			if other.allRules() {
				return l.parseRuleSetReferenceNode(rs, node, ref, other, rulesetReferences, rep)
			}
			return l.parseRuleReferenceNode(id, rs, node, ref, other, withDeprecatedRuleReferences, rep)
		}
	}
	return l.parseSingleRuleNode(id, rs, node, rep)
}

// parseRuleSetReferenceNode adds the rules of a referenced ruleset, except
// the excluded ones and, unless all are, the deprecated ones.
func (l *rulesetLoader) parseRuleSetReferenceNode(rs *ruleset, node *pmdxml.Node, ref string, refID refID, rulesetReferences map[string]bool, rep *xmlReporter) error {
	priority := 0
	type exclude struct {
		name string
		elt  *pmdxml.Node
	}
	var excludes []exclude
	excluded := map[string]bool{}
	for _, child := range elementChildren(node) {
		switch child.Name {
		case "exclude":
			name, ok := attr(child, "name")
			if !ok {
				return rep.error(child, "", "Required attribute 'name' is missing")
			}
			if !excluded[name] {
				excludes = append(excludes, exclude{name, child})
			}
			excluded[name] = true
		case "priority":
			p, err := parsePriority(child, rep)
			if err != nil {
				return err
			}
			priority = p
		default:
			if err := rep.warning(child, "", fmt.Sprintf("Unexpected element '%s' in %s, expecting one of 'exclude', 'priority', this will be ignored", child.Name, node.Name)); err != nil {
				return err
			}
		}
	}
	other, err := l.nested().createRuleSet(refID, l.includeDeprecatedRuleReferences)
	if err != nil {
		return err
	}
	matched := map[string]bool{}
	var potential []*ruleDef
	countDeprecated := 0
	for _, r := range other.Rules {
		matched[r.Name] = true
		if excluded[r.Name] {
			continue
		}
		rr := r.reference(ref)
		if priority != 0 && priority != rr.Priority {
			rr.Priority = priority
			rr.Reference.Overridden = true
		}
		if r.Deprecated {
			countDeprecated++
		}
		potential = append(potential, rr)
	}
	deprecated := len(potential) > 0 && len(potential) == countDeprecated
	if deprecated {
		if err := rep.warning(node, "ref", fmt.Sprintf("The RuleSet %s has been deprecated and will be removed in PMD 8.0.0", ref)); err != nil {
			return err
		}
	}
	for _, rr := range potential {
		if deprecated || !rr.Reference.Rule.Deprecated {
			rs.addRuleIfNotExists(rr)
		}
	}
	for _, e := range excludes {
		if !matched[e.name] {
			if err := rep.warning(e.elt, "", fmt.Sprintf("Exclude pattern '%s' did not match any rule in ruleset '%s'", e.name, ref)); err != nil {
				return err
			}
		}
	}
	if rulesetReferences[ref] {
		if err := rep.warning(node, "", fmt.Sprintf("The ruleset %s is referenced multiple times in ruleset '%s'", ref, rs.Name)); err != nil {
			return err
		}
	}
	rulesetReferences[ref] = true
	return nil
}

// isRuleName reports whether a rule element gives the rule of the name.
func isRuleName(node *pmdxml.Node, name string) bool {
	if v, ok := attr(node, "name"); ok {
		return v == name
	}
	if v, ok := attr(node, "ref"); ok {
		refs := parseRefs(v)
		return len(refs) > 0 && refs[0].hasRuleName && refs[0].ruleName == name
	}
	return false
}

// loadsOneRule reports whether a reference loads only the rule elements
// of its rule name.
func (r refID) loadsOneRule() bool {
	return r.hasRuleName && strings.TrimSpace(r.ruleName) != ""
}

func (l *rulesetLoader) parseSingleRuleNode(id refID, rs *ruleset, node *pmdxml.Node, rep *xmlReporter) error {
	if id.loadsOneRule() && !isRuleName(node, id.ruleName) {
		return nil
	}
	r, err := l.buildRule(node, rep)
	if err != nil {
		return err
	}
	r.RuleSet = rs
	// RuleSetBuilder.addRule logs a rule of a name and language the
	// ruleset already has with slf4j, which Code Analyzer discards, and
	// adds it.
	rs.Rules = append(rs.Rules, r)
	return nil
}

func (l *rulesetLoader) parseRuleReferenceNode(id refID, rs *ruleset, node *pmdxml.Node, ref string, other refID, withDeprecatedRuleReferences bool, rep *xmlReporter) error {
	if id.loadsOneRule() && !isRuleName(node, id.ruleName) {
		return nil
	}
	nested := l.nested()
	sameRuleSet := false
	if !other.absolute {
		contains, err := l.containsRule(id, other.ruleName)
		if err != nil {
			return err
		}
		if contains {
			other = newRefIDIn(ref, id)
			sameRuleSet = true
		}
	} else if other.ruleSetReference == id.ruleSetReference {
		other = newRefIDIn(other.ruleName, id)
		sameRuleSet = true
	}
	referenced, err := nested.createRule(other, true)
	if err != nil {
		return err
	}
	if referenced == nil {
		return rep.error(node, "", fmt.Sprintf("Unable to find rule '%s' in ruleset '%s' (PMD %s). Check the spelling and whether the rule is available in this PMD version.",
			other.ruleName, other.ruleSetReference, PMDVersion))
	}
	if l.warnDeprecated && referenced.Deprecated {
		var message string
		if referenced.Reference != nil {
			message = fmt.Sprintf("Use Rule name %s/%s instead of the deprecated Rule name %s. PMD 8.0.0 will remove support for this deprecated Rule name usage.",
				referenced.Reference.RuleSetFileName, referenced.originalName(), other.String())
		} else {
			message = fmt.Sprintf("Discontinue using Rule name %s as it is scheduled for removal from PMD. PMD 8.0.0 will remove support for this Rule.", other.String())
		}
		if err := rep.warning(node, "", message); err != nil {
			return err
		}
	}
	rr, err := l.decorateRule(referenced, other.ruleSetReference, node, rep)
	if err != nil {
		return err
	}
	if l.warnDeprecated && rr.Deprecated && !sameRuleSet {
		message := fmt.Sprintf("Use Rule name %s/%s instead of the deprecated Rule name %s/%s. PMD 8.0.0 will remove support for this deprecated Rule name usage.",
			rr.Reference.RuleSetFileName, rr.originalName(), id.ruleSetReference, rr.Name)
		if err := rep.warning(node, "", message); err != nil {
			return err
		}
	}
	if withDeprecatedRuleReferences || !sameRuleSet || !rr.Deprecated {
		if existing := rs.existingRule(rr); existing != nil && existing.Reference != nil &&
			(existing.Reference.Overridden || !rr.Reference.Overridden) {
			message := fmt.Sprintf("The rule %s is referenced multiple times in ruleset '%s'. Only the last rule configuration is used.", rr.Name, rs.Name)
			if err := rep.warning(node, "", message); err != nil {
				return err
			}
		}
		rs.addRuleReplaceIfExists(rr)
	}
	return nil
}

// containsRule is RuleSetFactory.containsRule: whether a rule element of
// the ruleset, at any depth, has the name.
func (l *rulesetLoader) containsRule(id refID, name string) (bool, error) {
	data, source := l.resources.open(id.ruleSetReference)
	if source == resourceNotFound || source == resourceDirectory {
		return false, &ruleSetLoadException{message: "Cannot load ruleset " + id.String() + ": Cannot resolve rule/ruleset reference '" + id.originalRef +
			"'.  Make sure the resource is a valid file or URL and is on the CLASSPATH. Use --debug (or a fine log level) to see the current classpath."}
	}
	doc, message, ok := parseRulesetDocument(decodeUTF8(data), id.ruleSetReference)
	if !ok {
		return false, &ruleSetLoadException{message: "Cannot load ruleset " + id.String() + ": " + message}
	}
	found := false
	var walk func(*pmdxml.Node)
	walk = func(n *pmdxml.Node) {
		for _, c := range elementChildren(n) {
			if c.Name == "rule" {
				if v, ok := attr(c, "name"); ok && v == name {
					found = true
				}
			}
			walk(c)
		}
	}
	walk(doc.root.DocumentElement())
	return found, nil
}

var javaWhitespaceRun = regexp.MustCompile(`[ \t\n\x0B\f\r]+`)

// isSame is StringUtil.isSame(s1, s2, true, false, true): equal after
// trimming and replacing white space runs by a space.
func isSame(s1, s2 string) bool {
	norm := func(s string) string { return javaWhitespaceRun.ReplaceAllString(javaTrim(s), " ") }
	return norm(s1) == norm(s2)
}

// decorateRule is RuleFactory.decorateRule: a reference to the rule with
// the attributes and elements of the rule element applied.
func (l *rulesetLoader) decorateRule(referenced *ruleDef, ruleSetFileName string, node *pmdxml.Node, rep *xmlReporter) (*ruleDef, error) {
	rr := referenced.reference(ruleSetFileName)
	if v, ok := attr(node, "deprecated"); ok && parseBoolean(v) {
		rr.Deprecated = true
		rr.Reference.Overridden = true
	}
	if v, ok := attr(node, "name"); ok && !isSame(v, referenced.Name) {
		rr.Name = v
		rr.Reference.Overridden = true
	}
	if v, ok := attr(node, "message"); ok && (!referenced.HasMessage || !isSame(v, referenced.Message)) {
		rr.Message, rr.HasMessage = v, true
		rr.Reference.Overridden = true
	}
	if v, ok := attr(node, "externalInfoUrl"); ok && !isSame(v, referenced.ExternalInfoURL) {
		rr.ExternalInfoURL = v
		rr.Reference.Overridden = true
	}
	for _, child := range elementChildren(node) {
		switch child.Name {
		case "description":
			if text := parseTextNode(child); !isSame(text, referenced.Description) {
				rr.Description = text
				rr.Reference.Overridden = true
			}
		case "example":
		case "priority":
			p, err := parsePriority(child, rep)
			if err != nil {
				return nil, err
			}
			if p != rr.Priority {
				rr.Priority = p
				rr.Reference.Overridden = true
			}
		case "properties":
			if err := l.setPropertyValues(rr, child, rep); err != nil {
				return nil, err
			}
		default:
			if err := rep.error(child, "", fmt.Sprintf("Unexpected element '%s' in rule %s", child.Name, rr.Name)); err != nil {
				return nil, err
			}
		}
	}
	return rr, nil
}

// parseBoolean is Boolean.parseBoolean.
func parseBoolean(s string) bool {
	return strings.EqualFold(s, "true")
}

// parsePriority is RuleFactory.parsePriority: an integer from 1 to 5,
// written without white space.
func parsePriority(node *pmdxml.Node, rep *xmlReporter) (int, error) {
	text := parseTextNode(node)
	n, ok := javaParseInt(text)
	if !ok || n < 1 || n > 5 {
		return 0, rep.error(node, "", fmt.Sprintf("Not a valid priority: '%s', expected a number in [1,5]", text))
	}
	return int(n), nil
}

// nonBlankAttribute is SchemaConstant.getNonBlankAttribute.
func nonBlankAttribute(node *pmdxml.Node, name string, rep *xmlReporter) (string, error) {
	v, ok := attr(node, name)
	if !ok {
		return "", rep.error(node, "", fmt.Sprintf("Required attribute '%s' is missing", name))
	}
	if strings.TrimSpace(v) == "" {
		return "", rep.error(node, name, fmt.Sprintf("Attribute %s may not be blank", name))
	}
	return v, nil
}

// nonBlankAttributeOrThrow is SchemaConstant.getNonBlankAttributeOrThrow.
func nonBlankAttributeOrThrow(node *pmdxml.Node, name string, rep *xmlReporter) (string, error) {
	v, ok := attr(node, name)
	if !ok {
		return "", rep.error(node, "", fmt.Sprintf("Required attribute '%s' is missing", name))
	}
	if strings.TrimSpace(v) == "" {
		return "", rep.error(node, "", fmt.Sprintf("Required attribute '%s' is blank", name))
	}
	return v, nil
}

// buildRule is RuleFactory.buildRule: a rule defined by a rule element.
func (l *rulesetLoader) buildRule(node *pmdxml.Node, rep *xmlReporter) (*ruleDef, error) {
	class, err := nonBlankAttribute(node, "class", rep)
	if err != nil {
		return nil, err
	}
	if !l.resources.classExists(class) {
		// The ClassNotFoundException's message is the class name.
		return nil, rep.cause(class)
	}
	r := &ruleDef{Class: class, JarClass: l.resources.jarClass(class), Priority: 5}
	if r.Name, err = nonBlankAttribute(node, "name", rep); err != nil {
		return nil, err
	}
	langID, err := nonBlankAttribute(node, "language", rep)
	if err != nil {
		return nil, err
	}
	lang := pmdLanguageByID(langID)
	if lang == nil {
		return nil, rep.error(node, "language", fmt.Sprintf("Invalid language '%s', possible values are %s", langID, pmdLanguageList()))
	}
	r.Language = lang.id
	minIdx, maxIdx := -1, -1
	for _, a := range []struct {
		name    string
		version *string
		idx     *int
	}{{"minimumLanguageVersion", &r.MinimumLanguageVersion, &minIdx}, {"maximumLanguageVersion", &r.MaximumLanguageVersion, &maxIdx}} {
		v, ok := attr(node, a.name)
		if !ok {
			continue
		}
		idx := lang.versionIndex(v)
		if idx < 0 {
			if len(lang.versions) == 0 {
				return nil, rep.error(node, a.name, fmt.Sprintf("Invalid language version '%s' for language '%s', the language has no named versions", v, lang.id))
			}
			return nil, rep.error(node, a.name, fmt.Sprintf("Invalid language version '%s' for language '%s', supported versions are %s", v, lang.id, lang.versionList()))
		}
		*a.version = lang.versions[idx]
		*a.idx = idx
	}
	if minIdx >= 0 && maxIdx >= 0 && minIdx > maxIdx {
		return nil, rep.error(node, "minimumLanguageVersion", fmt.Sprintf("Invalid language version range, minimum version '%s+version:%s' is greater than maximum version '%s+version:%s'",
			lang.id, r.MinimumLanguageVersion, lang.id, r.MaximumLanguageVersion))
	}
	if v, ok := attr(node, "message"); ok {
		r.Message, r.HasMessage = v, true
	}
	r.ExternalInfoURL = attrValue(node, "externalInfoUrl")
	if v, ok := attr(node, "deprecated"); ok {
		r.Deprecated = parseBoolean(v)
	}
	for _, child := range elementChildren(node) {
		switch child.Name {
		case "description":
			r.Description = parseTextNode(child)
		case "example":
		case "priority":
			p, err := parsePriority(child, rep)
			if err != nil {
				return nil, err
			}
			r.Priority = p
		case "properties":
			if err := l.parsePropertiesForDefinitions(r, child, rep); err != nil {
				return nil, err
			}
			if err := l.setPropertyValues(r, child, rep); err != nil {
				return nil, err
			}
		default:
			// PMD reports this error with the arguments of
			// ERR__UNEXPECTED_ELEMENT_IN shifted ("Unexpected element
			// 'rule <name>' in {1}"); see PORT_NOTES.md.
			return nil, rep.error(child, "", fmt.Sprintf("Unexpected element '%s' in rule %s", child.Name, r.Name))
		}
	}
	return r, nil
}

// propertyChildren returns the property elements of a properties
// element; any other element is a warning.
func propertyChildren(props *pmdxml.Node, rep *xmlReporter) ([]*pmdxml.Node, error) {
	var out []*pmdxml.Node
	for _, c := range elementChildren(props) {
		if c.Name != "property" {
			if err := rep.warning(c, "", fmt.Sprintf("Unexpected element '%s' in 'property', this will be ignored", c.Name)); err != nil {
				return nil, err
			}
			continue
		}
		out = append(out, c)
	}
	return out, nil
}

// parsePropertiesForDefinitions defines the properties of the property
// elements with a type.
func (l *rulesetLoader) parsePropertiesForDefinitions(r *ruleDef, props *pmdxml.Node, rep *xmlReporter) error {
	children, err := propertyChildren(props, rep)
	if err != nil {
		return err
	}
	for _, child := range children {
		typ, ok := attr(child, "type")
		if !ok {
			continue
		}
		pt := propertyTypeByName(typ)
		if pt == nil {
			return rep.error(child, "type", fmt.Sprintf("Unsupported property type '%s'", typ))
		}
		name, err := nonBlankAttributeOrThrow(child, "name", rep)
		if err != nil {
			return err
		}
		if _, err := nonBlankAttributeOrThrow(child, "description", rep); err != nil {
			return err
		}
		if _, ok := attr(child, "delimiter"); ok {
			if err := rep.warning(child, "delimiter", "Delimiter attribute is not supported anymore, values are always comma-separated."); err != nil {
				return err
			}
		}
		p := ruleProperty{Name: name, Type: pt.name, Defined: true}
		var minValue, maxValue any
		for _, bound := range []struct {
			attr  string
			value *string
			typed *any
		}{{"min", &p.Min, &minValue}, {"max", &p.Max, &maxValue}} {
			v, ok := attr(child, bound.attr)
			if !ok {
				continue
			}
			typed, err := pt.parse(v)
			if err != nil {
				return rep.cause(err.Error())
			}
			if !pt.comparable {
				return rep.error(child, bound.attr, "Object is not comparable")
			}
			*bound.value = v
			*bound.typed = typed
		}
		if minValue != nil && maxValue != nil && compareNumbers(minValue, maxValue) > 0 {
			return rep.error(child, "min", "Minimum value should be lower than maximum value")
		}
		value, err := parsePropertyValue(child, pt, nil, rep)
		if err != nil {
			return err
		}
		p.Value = value
		if l.declaresProperty(r, name) != nil {
			return &runtimeException{message: fmt.Sprintf("There is already a PropertyDescriptor with name '%s' defined on rule %s.", name, r.Name)}
		}
		r.Properties = append(r.Properties, p)
	}
	return nil
}

// propertyDescriptor is what the port knows of a property a rule has:
// its type (nil when the port does not know the rule class) and the
// bounds of a defined property.
type propertyDescriptor struct {
	typ      *propertyType
	min, max string
	defined  bool
}

// declaresProperty returns the descriptor of the rule's property of the
// name, or nil when the rule has none.
func (l *rulesetLoader) declaresProperty(r *ruleDef, name string) *propertyDescriptor {
	if p := r.property(name); p != nil && p.Defined {
		return &propertyDescriptor{typ: propertyTypeByName(p.Type), min: p.Min, max: p.Max, defined: true}
	}
	switch name {
	case violationSuppressRegexProperty:
		return &propertyDescriptor{typ: propertyTypeByName("Regex")}
	case violationSuppressXPathProperty:
		return &propertyDescriptor{typ: propertyTypeByName("String")}
	}
	declared, known := classProperties(r.Class)
	if !known {
		return &propertyDescriptor{}
	}
	if typ, ok := declared[name]; ok {
		return &propertyDescriptor{typ: propertyTypeByName(typ)}
	}
	return nil
}

// classProperties returns the properties a rule class declares besides
// those of every rule, with their types, and whether the port knows the
// class.
func classProperties(class string) (map[string]string, bool) {
	switch class {
	case xpathRuleClass:
		return map[string]string{"xpath": "String"}, true
	case domXPathRuleClass:
		return map[string]string{"xpath": "String", "defaultNsUri": "String"}, true
	}
	if def := rules.Lookup(class); def != nil {
		m := map[string]string{}
		for _, p := range def.Properties {
			m[p.Name] = p.Type
		}
		return m, true
	}
	if knownRuleClasses()[class] {
		// PMD's and sfca-pmd-rules' other rule classes declare no
		// properties.
		return map[string]string{}, true
	}
	return nil, false
}

// setPropertyValues is RuleFactory.setPropertyValues: the values of the
// property elements, for properties the rule defines or declares.
func (l *rulesetLoader) setPropertyValues(r *ruleDef, props *pmdxml.Node, rep *xmlReporter) error {
	children, err := propertyChildren(props, rep)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, child := range children {
		name, ok := attr(child, "name")
		if !ok {
			return rep.error(child, "", "Required attribute 'name' is missing")
		}
		if seen[name] {
			if err := rep.warning(child, "", fmt.Sprintf("Duplicate property tag with name '%s', this will be ignored", name)); err != nil {
				return err
			}
			continue
		}
		seen[name] = true
		desc := l.declaresProperty(r, name)
		if desc == nil {
			return rep.error(child, "", fmt.Sprintf("Cannot set non-existent property '%s' on rule %s", name, r.Name))
		}
		value, err := parsePropertyValue(child, desc.typ, desc, rep)
		if err != nil {
			return err
		}
		l.setProperty(r, name, desc, value)
	}
	return nil
}

// setProperty sets a property value of a rule: the xpath and suppression
// properties in their fields, the others in Properties. A reference that
// sets a value other than the rule's overrides the rule.
func (l *rulesetLoader) setProperty(r *ruleDef, name string, desc *propertyDescriptor, value string) {
	changed := false
	switch {
	case name == "xpath" && (r.Class == xpathRuleClass || r.Class == domXPathRuleClass):
		v := javaTrim(value)
		changed = v != r.XPath
		r.XPath = v
	case name == violationSuppressRegexProperty:
		changed = value != r.SuppressRegex
		r.SuppressRegex = value
	case name == violationSuppressXPathProperty:
		v := javaTrim(value)
		changed = v != r.SuppressXPath
		r.SuppressXPath = v
	default:
		if p := r.property(name); p != nil {
			changed = p.Value != value
			p.Value = value
		} else {
			typ := ""
			if desc.typ != nil {
				typ = desc.typ.name
			}
			r.Properties = append(r.Properties, ruleProperty{Name: name, Type: typ, Value: value})
			changed = true
		}
	}
	if changed && r.Reference != nil {
		r.Reference.Overridden = true
	}
}

// parsePropertyValue is RuleFactory.parsePropertyValue: the value
// attribute, or the text of the value element, checked against the type
// and the bounds.
func parsePropertyValue(child *pmdxml.Node, typ *propertyType, desc *propertyDescriptor, rep *xmlReporter) (string, error) {
	valueAttr, hasAttr := attr(child, "value")
	var valueElts []*pmdxml.Node
	for _, c := range elementChildren(child) {
		if c.Name == "value" {
			valueElts = append(valueElts, c)
		}
	}
	for _, extra := range valueElts[min(1, len(valueElts)):] {
		if err := rep.warning(extra, "", "Duplicated child with name 'value', this will be ignored"); err != nil {
			return "", err
		}
	}
	var value string
	switch {
	case len(valueElts) > 0:
		if hasAttr {
			if err := rep.warning(child, "value", "Both a 'value' attribute and a child element are present, the attribute will be ignored"); err != nil {
				return "", err
			}
		}
		value = textContent(valueElts[0])
	case hasAttr:
		value = valueAttr
	default:
		return "", rep.error(child, "", "Required child element named 'value' is missing")
	}
	if typ == nil {
		return value, nil
	}
	typed, err := typ.parse(value)
	if err != nil {
		return "", rep.cause(err.Error())
	}
	if desc != nil && desc.defined {
		if msg := typ.checkBounds(typed, desc.min, desc.max); msg != "" {
			return "", rep.cause(msg)
		}
	}
	return value, nil
}
