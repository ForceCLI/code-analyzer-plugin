package rules

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/dlclark/regexp2"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// This file ports ApexCRUDViolationRule (category security): a DML
// statement, a DML method of Database or a SOQL query whose object type is
// not checked for the operation before it (Schema describe calls, ESAPI,
// or the configured authorization methods), unless it runs in user or
// system mode or uses WITH SECURITY_ENFORCED.

const (
	crudIsCreateable  = "isCreateable"
	crudIsDeletable   = "isDeletable"
	crudIsUndeletable = "isUndeletable"
	crudIsUpdateable  = "isUpdateable"
	crudIsMergeable   = "isMergeable"
	crudIsAccessible  = "isAccessible"
	crudAny           = "ANY"
	crudSObjectType   = "sObjectType"
	crudGetDescribe   = "getDescribe"
	crudGetSObject    = "getSObjectType"
	crudAccessLevel   = "AccessLevel"
)

var (
	esapiIsAuthorizedToView   = []string{"ESAPI", "accessController", "isAuthorizedToView"}
	esapiIsAuthorizedToCreate = []string{"ESAPI", "accessController", "isAuthorizedToCreate"}
	esapiIsAuthorizedToUpdate = []string{"ESAPI", "accessController", "isAuthorizedToUpdate"}
	esapiIsAuthorizedToDelete = []string{"ESAPI", "accessController", "isAuthorizedToDelete"}
	reservedKeysFLS           = []string{"Schema", crudSObjectType}
)

var (
	// selectFromPattern is SELECT_FROM_PATTERN, "[\S|\s]+?FROM[\s]+?(\w+)"
	// with CASE_INSENSITIVE, used with Matcher.find.
	selectFromPattern = regexp.MustCompile(`(?s).+?` + asciiFold("FROM") + javaSpace + `+?(\w+)`)
	// extractSimpleTypePattern is EXTRACT_SIMPLE_TYPE_PATTERN,
	// "^(?:list<)?list<(\S+?)>>?$" with CASE_INSENSITIVE.
	extractSimpleTypePattern = regexp.MustCompile(`^(?:` + asciiFold("list") + `<)?` + asciiFold("list") + `<([^ \t\n\x0B\f\r]+?)>>?$`)
	// withSecurityEnforced, withUserMode and withSystemMode are
	// "(?is).*[^']\s*WITH\s+<MODE>\s*[^']*", used with Matcher.matches.
	withSecurityEnforced = modePattern("SECURITY_ENFORCED")
	withUserMode         = modePattern("USER_MODE")
	withSystemMode       = modePattern("SYSTEM_MODE")
)

func modePattern(mode string) *regexp.Regexp {
	return regexp.MustCompile(`^(?s).*[^']` + javaSpace + `*` + asciiFold("WITH") + javaSpace + `+` + asciiFold(mode) + javaSpace + `*[^']*$`)
}

// crudAuthOperations are the operations of the configurable authorization
// methods: the prefix of the properties <operation>AuthMethodPattern and
// <operation>AuthMethodTypeParamIndex and the DML check each stands for.
var crudAuthOperations = []struct {
	operation string
	check     string
}{
	{"create", crudIsCreateable},
	{"read", crudIsAccessible},
	{"update", crudIsUpdateable},
	{"delete", crudIsDeletable},
	{"undelete", crudIsUndeletable},
	{"merge", crudIsMergeable},
}

// crudAuthMethod is a configured authorization method pattern.
type crudAuthMethod struct {
	pattern        *regexp2.Regexp
	typeParamIndex int
	check          string
}

type apexCRUDViolation struct {
	authMethods []crudAuthMethod
}

func init() {
	var props []PropertyDescriptor
	for _, op := range crudAuthOperations {
		// The patterns are String properties, compiled case-insensitive.
		props = append(props,
			PropertyDescriptor{Name: op.operation + "AuthMethodPattern", Type: "String", Default: ""},
			PropertyDescriptor{Name: op.operation + "AuthMethodTypeParamIndex", Type: "Integer", Default: "0"})
	}
	Register(&Definition{
		Class:      "net.sourceforge.pmd.lang.apex.rule.security.ApexCRUDViolationRule",
		Properties: props,
		New:        newApexCRUDViolation,
	})
}

// newApexCRUDViolation compiles the authorization method patterns that are
// not blank. PMD compiles a pattern when the rule first meets a method
// call and fails the analysis of that file when it does not compile; the
// port fails when it creates the rule.
func newApexCRUDViolation(p Properties) (Rule, error) {
	r := &apexCRUDViolation{}
	for _, op := range crudAuthOperations {
		source := p.String(op.operation + "AuthMethodPattern")
		if strings.TrimSpace(source) == "" {
			continue
		}
		re, err := regexp2.Compile(`\A(?:`+source+`)\z`, regexp2.IgnoreCase)
		if err != nil {
			return nil, fmt.Errorf("%sAuthMethodPattern: %w", op.operation, err)
		}
		r.authMethods = append(r.authMethods, crudAuthMethod{
			pattern:        re,
			typeParamIndex: p.Int(op.operation + "AuthMethodTypeParamIndex"),
			check:          op.check,
		})
	}
	return r, nil
}

// crudState is the state ApexCRUDViolationRule keeps in fields, which
// start() creates anew for each file.
type crudState struct {
	rule *apexCRUDViolation
	ctx  *Context
	// varToType maps a qualified variable name to its simple type.
	varToType map[string]string
	// typeToDML maps a qualified type to the check methods called on its
	// describe result (a multimap of sets).
	typeToDML map[string][]string
	// esapiChecks maps a qualified type to the ESAPI check made for it.
	esapiChecks map[string]string
	// authChecks maps a qualified type to the checks made for it with the
	// configured authorization methods.
	authChecks map[string]map[string]bool
	// classMethods maps "<defining type>:<canonical name>:<arity>" to the
	// method.
	classMethods map[string]*apex.Node
	// classMethodOrder holds the keys of classMethods in insertion order.
	classMethodOrder []string
}

func (r *apexCRUDViolation) Apply(root *apex.Node, ctx *Context) {
	s := &crudState{
		rule:         r,
		ctx:          ctx,
		varToType:    map[string]string{},
		typeToDML:    map[string][]string{},
		esapiChecks:  map[string]string{},
		authChecks:   map[string]map[string]bool{},
		classMethods: map[string]*apex.Node{},
	}
	s.visit(root)
}

// visit is the rule's visitor: the visit methods that return without
// visiting the children end the descent.
func (s *crudState) visit(n *apex.Node) {
	switch n.Kind {
	case "UserClass":
		if isTestMethodOrClass(n) || isSystemLevelClass(n) {
			return
		}
		for _, m := range n.Descendants("Method") {
			key := fmt.Sprintf("%s:%s:%d", m.DefiningType(), m.Attr("CanonicalName"), m.IntAttr("Arity"))
			if _, ok := s.classMethods[key]; !ok {
				s.classMethodOrder = append(s.classMethodOrder, key)
			}
			s.classMethods[key] = m
		}
	case "MethodCallExpression":
		s.visitMethodCall(n)
		return
	case "DmlInsertStatement":
		if _, ok := n.RunAsMode(); !ok {
			s.checkForCRUD(n, crudIsCreateable)
		}
		return
	case "DmlDeleteStatement":
		if _, ok := n.RunAsMode(); !ok {
			s.checkForCRUD(n, crudIsDeletable)
		}
		return
	case "DmlUndeleteStatement":
		if _, ok := n.RunAsMode(); !ok {
			s.checkForCRUD(n, crudIsUndeletable)
		}
		return
	case "DmlUpdateStatement":
		if _, ok := n.RunAsMode(); !ok {
			s.checkForCRUD(n, crudIsUpdateable)
		}
		return
	case "DmlUpsertStatement":
		if _, ok := n.RunAsMode(); !ok {
			s.checkForCRUD(n, crudIsCreateable)
			s.checkForCRUD(n, crudIsUpdateable)
		}
		return
	case "DmlMergeStatement":
		if _, ok := n.RunAsMode(); !ok {
			s.checkForCRUD(n, crudIsMergeable)
		}
		return
	case "AssignmentExpression", "ReturnStatement":
		if soql := n.FirstDescendant("SoqlExpression"); soql != nil {
			s.checkForAccessibility(soql)
		}
		return
	case "VariableDeclaration":
		s.addVariableToMapping(fqVariableName(n), n.Attr("Type"))
		if soql := n.FirstDescendant("SoqlExpression"); soql != nil {
			s.checkForAccessibility(soql)
		}
		return
	case "Parameter":
		s.addVariableToMapping(fqVariableName(n), n.Attr("Type"))
		return
	case "FieldDeclaration":
		if field := n.FirstAncestor("FieldDeclarationStatements"); field != nil {
			s.addVariableToMapping(fqVariableName(n), field.Attr("TypeName"))
		}
		if soql := n.FirstDescendant("SoqlExpression"); soql != nil {
			s.checkForAccessibility(soql)
		}
		return
	case "Property":
		if field := n.FirstChild("Field"); field != nil {
			s.addVariableToMapping(fqVariableName(field), field.Attr("Type"))
		}
		return
	case "ForEachStatement":
		if soql := n.FirstChild("SoqlExpression"); soql != nil {
			s.checkForAccessibility(soql)
		}
	}
	for _, c := range n.Children {
		s.visit(c)
	}
}

func (s *crudState) visitMethodCall(n *apex.Node) {
	if !isAnyDatabaseMethodCall(n) {
		s.collectCRUDMethodLevelChecks(n)
		return
	}
	if hasAccessLevelArgument(n) {
		return
	}
	switch strings.ToLower(n.Attr("MethodName")) {
	case "insert", "insertasync", "insertimmediate":
		s.checkForCRUD(n, crudIsCreateable)
	case "update", "updateasync", "updateimmediate":
		s.checkForCRUD(n, crudIsUpdateable)
	case "delete", "deleteasync", "deleteimmediate":
		s.checkForCRUD(n, crudIsDeletable)
	case "undelete":
		s.checkForCRUD(n, crudIsUndeletable)
	case "upsert":
		s.checkForCRUD(n, crudIsCreateable)
		s.checkForCRUD(n, crudIsUpdateable)
	case "merge":
		s.checkForCRUD(n, crudIsMergeable)
	}
}

// hasAccessLevelArgument reports whether an argument of the Database call
// is AccessLevel.X or System.AccessLevel.X. Neither mode is reported.
func hasAccessLevelArgument(n *apex.Node) bool {
	for _, arg := range n.Children {
		if arg.Kind != "VariableExpression" {
			continue
		}
		ref := arg.FirstChild("ReferenceExpression")
		if ref == nil {
			continue
		}
		names := ref.ReferenceNames()
		if len(names) == 1 && strings.EqualFold(names[0], crudAccessLevel) {
			return true
		}
		if len(names) == 2 && strings.EqualFold(names[0], "System") && strings.EqualFold(names[1], crudAccessLevel) {
			return true
		}
	}
	return false
}

func (s *crudState) addVariableToMapping(name, typ string) {
	s.varToType[name] = crudSimpleType(typ)
}

// crudSimpleType is getSimpleType: the element type of List<X> and
// List<List<X>>; other types unchanged.
func crudSimpleType(typ string) string {
	if m := extractSimpleTypePattern.FindStringSubmatch(typ); m != nil {
		return m[1]
	}
	return typ
}

// addTypeCheck adds a check method to the checks of a type unless it is
// there (HashMultimap.put).
func (s *crudState) addTypeCheck(typ, method string) {
	if !slices.Contains(s.typeToDML[typ], method) {
		s.typeToDML[typ] = append(s.typeToDML[typ], method)
	}
}

func (s *crudState) collectCRUDMethodLevelChecks(n *apex.Node) {
	method := n.Attr("MethodName")
	ref := n.FirstChild("ReferenceExpression")
	if ref == nil {
		return
	}
	if names := ref.ReferenceNames(); len(names) > 0 {
		s.extractObjectAndFields(names, method, n.DefiningType())
	} else {
		if isMethodCallChain(n, esapiIsAuthorizedToView...) {
			s.extractObjectTypeFromESAPI(n, crudIsAccessible)
		}
		if isMethodCallChain(n, esapiIsAuthorizedToCreate...) {
			s.extractObjectTypeFromESAPI(n, crudIsCreateable)
		}
		if isMethodCallChain(n, esapiIsAuthorizedToUpdate...) {
			s.extractObjectTypeFromESAPI(n, crudIsUpdateable)
		}
		if isMethodCallChain(n, esapiIsAuthorizedToDelete...) {
			s.extractObjectTypeFromESAPI(n, crudIsDeletable)
		}
		if nested := ref.FirstChild("MethodCallExpression"); nested != nil {
			if isLastMethodName(nested, crudSObjectType, crudGetDescribe) {
				s.addTypeCheck(crudReceiverType(nested), method)
			} else if strings.EqualFold(nested.Attr("MethodName"), crudGetDescribe) {
				// CustomObject__c.getSObjectType().getDescribe().isXxx():
				// getSObjectType() is a child of the reference of
				// getDescribe().
				if refOfGetDescribe := nested.FirstChild("ReferenceExpression"); refOfGetDescribe != nil {
					call := refOfGetDescribe.FirstChild("MethodCallExpression")
					if call != nil && strings.EqualFold(call.Attr("MethodName"), crudGetSObject) {
						if objectRef := call.FirstChild("ReferenceExpression"); objectRef != nil {
							if names := objectRef.ReferenceNames(); len(names) > 0 {
								s.addTypeCheck(call.DefiningType()+":"+names[0], method)
							}
						}
					}
				}
			}
		}
	}
	for _, auth := range s.rule.authMethods {
		s.extractObjectTypeFromConfiguredMethodPatternInvocation(n, auth)
	}
}

// isLastMethodName reports whether the last name of the call's reference
// is className and the method is methodName, both in any case.
func isLastMethodName(call *apex.Node, className, methodName string) bool {
	ref := call.FirstChild("ReferenceExpression")
	if ref == nil {
		return false
	}
	names := ref.ReferenceNames()
	return len(names) > 0 && strings.EqualFold(names[len(names)-1], className) && isMethodName(call, methodName)
}

// crudReceiverType is getType: "<defining type>:<first name of the
// reference>", or "" when the reference has no names.
func crudReceiverType(call *apex.Node) string {
	ref := call.FirstChild("ReferenceExpression")
	if names := ref.ReferenceNames(); len(names) > 0 {
		return ref.DefiningType() + ":" + names[0]
	}
	return ""
}

// queryMatches reports whether the node is a SOQL expression whose query
// matches the pattern.
func queryMatches(n *apex.Node, re *regexp.Regexp) bool {
	return n.Kind == "SoqlExpression" && re.MatchString(n.Attr("Query"))
}

// extractObjectAndFields records a check made on Schema.sObjectType.<X>:
// the name after the last occurrence of Schema followed by sObjectType
// (compared case-sensitively, as List.equals compares).
func (s *crudState) extractObjectAndFields(names []string, method, definingType string) {
	index := -1
	for i := len(names) - len(reservedKeysFLS); i >= 0; i-- {
		if slices.Equal(names[i:i+len(reservedKeysFLS)], reservedKeysFLS) {
			index = i
			break
		}
	}
	if index == -1 {
		return
	}
	at := index + len(reservedKeysFLS)
	if at >= len(names) {
		// PMD fails with an IndexOutOfBoundsException here (see
		// PORT_NOTES.md); the reference names no object.
		return
	}
	s.addTypeCheck(definingType+":"+names[at], method)
}

func (s *crudState) checkForCRUD(n *apex.Node, crudMethod string) {
	for _, call := range s.previousMethodCalls(n) {
		s.collectCRUDMethodLevelChecks(call)
	}
	wrappingMethod := n.FirstAncestor("Method")
	wrappingClass := n.FirstAncestor("UserClass")
	if wrappingClass != nil && isTestMethodOrClass(wrappingClass) || wrappingMethod != nil && isTestMethodOrClass(wrappingMethod) {
		return
	}
	s.checkInlineObject(n, n, crudMethod)
	s.checkInlineNonArgsObject(n, n, crudMethod)
	if variable := n.FirstChild("VariableExpression"); variable != nil {
		if typ, ok := s.varToType[fqVariableName(variable)]; ok {
			s.validateCRUDCheckPresent(n, crudMethod, n.DefiningType()+":"+typ)
		}
	}
	if list := n.FirstChild("NewListLiteralExpression"); list != nil {
		s.checkInlineObject(list, list, crudMethod)
		s.checkInlineNonArgsObject(list, list, crudMethod)
	}
	if list := n.FirstChild("NewListInitExpression"); list != nil {
		s.checkInlineObject(list, list, crudMethod)
		s.checkInlineNonArgsObject(list, list, crudMethod)
	}
}

func (s *crudState) checkInlineObject(n, report *apex.Node, crudMethod string) {
	if obj := n.FirstChild("NewKeyValueObjectExpression"); obj != nil {
		s.validateCRUDCheckPresent(report, crudMethod, fqVariableName(obj))
	}
}

func (s *crudState) checkInlineNonArgsObject(n, report *apex.Node, crudMethod string) {
	if obj := n.FirstChild("NewObjectExpression"); obj != nil {
		s.validateCRUDCheckPresent(report, crudMethod, fqVariableName(obj))
	}
}

// callSet is a set of method calls that keeps the order of insertion.
type callSet struct {
	order []*apex.Node
	has   map[*apex.Node]bool
}

func (c *callSet) add(n *apex.Node) {
	if !c.has[n] {
		c.has[n] = true
		c.order = append(c.order, n)
	}
}

// previousMethodCalls is getPreviousMethodCalls: the method calls of the
// enclosing method before the node, the calls of the constructors and
// static initializers known so far, and the calls in the bodies of the
// methods of the file that these calls invoke.
func (s *crudState) previousMethodCalls(self *apex.Node) []*apex.Node {
	calls := &callSet{has: map[*apex.Node]bool{}}
	outer := self.FirstAncestor("Method")
	if outer == nil {
		return nil
	}
	s.recursivelyEvaluateCRUDMethodCalls(self, calls, outer.FirstChild("BlockStatement"))
	for _, key := range s.classMethodOrder {
		m := s.classMethods[key]
		if m.BoolAttr("Constructor") || m.BoolAttr("StaticInitializer") {
			for _, c := range m.Descendants("MethodCallExpression") {
				calls.add(c)
			}
		}
	}
	// PMD iterates a HashSet here and stops at the node itself, so which
	// calls it maps depends on identity hash codes; the port maps every
	// call except the node itself (see PORT_NOTES.md).
	snapshot := slices.Clone(calls.order)
	for _, c := range snapshot {
		if c == self {
			continue
		}
		s.mapCallToMethodDecl(c, calls)
	}
	return calls.order
}

// recursivelyEvaluateCRUDMethodCalls walks the statements of a block up to
// the statement that contains the node: the blocks of an if statement are
// walked first, and the first method call of each statement is mapped to
// the body of the method it calls.
func (s *crudState) recursivelyEvaluateCRUDMethodCalls(self *apex.Node, calls *callSet, block *apex.Node) {
	if block == nil {
		return
	}
	for _, n := range block.Children {
		if n.Kind == "IfElseBlockStatement" {
			for _, inner := range n.Descendants("BlockStatement") {
				s.recursivelyEvaluateCRUDMethodCalls(self, calls, inner)
			}
		}
		if n.FirstDescendant(self.Kind) == self {
			break
		}
		if call := n.FirstDescendant("MethodCallExpression"); call != nil && call != self {
			s.mapCallToMethodDecl(call, calls)
		}
	}
}

// mapCallToMethodDecl adds the method calls of the body of the method the
// call invokes when it is a method of the file, or else the call itself
// when it is a configured authorization method.
func (s *crudState) mapCallToMethodDecl(call *apex.Node, calls *callSet) {
	key := fmt.Sprintf("%s:%s:%d", call.DefiningType(), call.Attr("MethodName"), call.IntAttr("InputParametersSize"))
	if body, ok := s.classMethods[key]; ok {
		for _, c := range body.Descendants("MethodCallExpression") {
			calls.add(c)
		}
		return
	}
	if s.isAuthMethodInvocation(call) {
		calls.add(call)
	}
}

func (s *crudState) isProperESAPICheckForDML(typ, dmlOperation string) bool {
	checked, ok := s.esapiChecks[typ]
	if !ok {
		return false
	}
	return dmlOperation == crudAny || checked == dmlOperation
}

func (s *crudState) extractObjectTypeFromESAPI(n *apex.Node, dmlOperation string) {
	v := n.FirstChild("VariableExpression")
	if v == nil {
		return
	}
	ref := v.FirstChild("ReferenceExpression")
	if ref == nil {
		return
	}
	if names := ref.ReferenceNames(); len(names) == 1 {
		s.esapiChecks[n.DefiningType()+":"+names[0]] = dmlOperation
	}
}

// validateCRUDCheckPresent reports the node unless the type was checked
// for the operation, and returns whether it reported it.
func (s *crudState) validateCRUDCheckPresent(n *apex.Node, crudMethod, typ string) bool {
	checks, ok := s.typeToDML[typ]
	if !ok {
		if !s.isProperESAPICheckForDML(typ, crudMethod) && !s.isProperAuthPatternBasedCheckForDML(typ, crudMethod) &&
			!queryMatches(n, withSecurityEnforced) && !queryMatches(n, withUserMode) && !queryMatches(n, withSystemMode) {
			s.ctx.AddViolation(n)
			return true
		}
		return false
	}
	for _, op := range checks {
		if strings.EqualFold(op, crudMethod) || crudMethod == crudAny {
			return false
		}
	}
	s.ctx.AddViolation(n)
	return true
}

func (s *crudState) checkForAccessibility(soql *apex.Node) {
	typesFromSOQL := soqlTypes(soql)
	for _, call := range s.previousMethodCalls(soql) {
		s.collectCRUDMethodLevelChecks(call)
	}
	wrappingMethod := soql.FirstAncestor("Method")
	wrappingClass := soql.FirstAncestor("UserClass")
	if wrappingClass != nil && isTestMethodOrClass(wrappingClass) || wrappingMethod != nil && isTestMethodOrClass(wrappingMethod) {
		return
	}
	// returnType stays "" without an enclosing method; PMD uses null,
	// which no check is recorded for, and so is "".
	returnType := ""
	if wrappingMethod != nil {
		returnType = wrappingMethod.DefiningType() + ":" + wrappingMethod.Attr("ReturnType")
	}
	validate := func(fallback string) bool {
		if len(typesFromSOQL) == 0 {
			return s.validateCRUDCheckPresent(soql, crudAny, fallback)
		}
		added := false
		for _, t := range typesFromSOQL {
			if s.validateCRUDCheckPresent(soql, crudAny, t) {
				added = true
			}
		}
		return added
	}
	if decl := soql.FirstAncestor("VariableDeclaration"); decl != nil {
		if validate(decl.DefiningType() + ":" + crudSimpleType(decl.Attr("Type"))) {
			return
		}
	}
	if assignment := soql.FirstAncestor("AssignmentExpression"); assignment != nil {
		if variable := assignment.FirstChild("VariableExpression"); variable != nil {
			if typ, ok := s.varToType[fqVariableName(variable)]; ok {
				if validate(typ) {
					return
				}
			}
		}
	}
	if soql.FirstAncestor("ReturnStatement") != nil {
		if validate(returnType) {
			return
		}
	}
	if forEach := soql.FirstAncestor("ForEachStatement"); forEach != nil {
		if len(typesFromSOQL) == 0 {
			if decl := forEach.FirstAncestor("VariableDeclaration"); decl != nil {
				if s.validateCRUDCheckPresent(soql, crudAny, decl.DefiningType()+":"+crudSimpleType(decl.Attr("Type"))) {
					return
				}
			}
		} else if validate("") {
			return
		}
	}
	if fields := soql.FirstAncestor("FieldDeclarationStatements"); fields != nil {
		validate(fields.DefiningType() + ":" + crudSimpleType(fields.Attr("TypeName")))
	}
}

// soqlTypes is getTypesFromSOQLQuery: "<defining type>:<object>" for each
// FROM of the canonical query, without duplicates.
func soqlTypes(soql *apex.Node) []string {
	var out []string
	for _, m := range selectFromPattern.FindAllStringSubmatch(soql.Attr("CanonicalQuery"), -1) {
		t := soql.DefiningType() + ":" + m[1]
		if !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}

func (s *crudState) isAuthMethodInvocation(call *apex.Node) bool {
	for _, auth := range s.rule.authMethods {
		if auth.matches(call) {
			return true
		}
	}
	return false
}

func (a crudAuthMethod) matches(call *apex.Node) bool {
	ok, err := a.pattern.MatchString(call.Attr("FullMethodName"))
	return err == nil && ok
}

// extractObjectTypeFromConfiguredMethodPatternInvocation records the check
// of a configured authorization method whose argument at the configured
// index (counting the variable expression arguments) is
// sObjectType.<object>.
func (s *crudState) extractObjectTypeFromConfiguredMethodPatternInvocation(call *apex.Node, auth crudAuthMethod) {
	if !auth.matches(call) {
		return
	}
	if call.IntAttr("InputParametersSize") <= auth.typeParamIndex {
		return
	}
	var params []*apex.Node
	for _, c := range call.Children {
		if c.Kind == "VariableExpression" {
			params = append(params, c)
		}
	}
	if auth.typeParamIndex < 0 || auth.typeParamIndex >= len(params) {
		return
	}
	candidate := params[auth.typeParamIndex]
	if !strings.EqualFold(candidate.Image(), crudSObjectType) {
		return
	}
	ref := candidate.FirstChild("ReferenceExpression")
	if ref == nil {
		return
	}
	objectType := ref.Image()
	if strings.TrimSpace(objectType) == "" {
		return
	}
	typ := call.DefiningType() + ":" + objectType
	if s.authChecks[typ] == nil {
		s.authChecks[typ] = map[string]bool{}
	}
	s.authChecks[typ][auth.check] = true
}

func (s *crudState) isProperAuthPatternBasedCheckForDML(typ, dmlOperation string) bool {
	checks, ok := s.authChecks[typ]
	if !ok {
		return false
	}
	return dmlOperation == crudAny || checks[dmlOperation]
}
