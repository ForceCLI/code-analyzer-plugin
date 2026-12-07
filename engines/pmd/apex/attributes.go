package apex

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex/summit"
)

// AttrType is the Java type of an attribute's getter, which decides how
// PMD's XPath engine compares the value.
type AttrType int

const (
	AttrString AttrType = iota
	AttrBoolean
	AttrInt
	// AttrEnum values are the toString() of a Java enum constant.
	AttrEnum
	// AttrList values are the toString() of a java.util.List.
	AttrList
)

// Attribute is an XPath attribute of a node. Value is the string PMD's
// Attribute.getStringValue returns: "" for null, "true"/"false" for
// booleans, the decimal number for integers, toString() otherwise.
type Attribute struct {
	Name  string
	Value string
	Type  AttrType
	// List holds the elements of a list attribute.
	List []string
}

// coordinateAttributes are the attributes PMD's XML dump leaves out unless
// renderCommonAttributes is set.
var coordinateAttributes = map[string]bool{
	"BeginLine":   true,
	"BeginColumn": true,
	"EndLine":     true,
	"EndColumn":   true,
}

type attrSet struct {
	attrs []Attribute
}

func (s *attrSet) str(name, v string) { s.attrs = append(s.attrs, Attribute{Name: name, Value: v}) }
func (s *attrSet) enum(name, v string) {
	s.attrs = append(s.attrs, Attribute{Name: name, Value: v, Type: AttrEnum})
}
func (s *attrSet) boolean(name string, v bool) {
	s.attrs = append(s.attrs, Attribute{Name: name, Value: strconv.FormatBool(v), Type: AttrBoolean})
}
func (s *attrSet) integer(name string, v int) {
	s.attrs = append(s.attrs, Attribute{Name: name, Value: strconv.Itoa(v), Type: AttrInt})
}
func (s *attrSet) list(name string, v []string) {
	s.attrs = append(s.attrs, Attribute{Name: name, Value: "[" + strings.Join(v, ", ") + "]", Type: AttrList, List: v})
}

// computeAttributes fills the attributes of every node. The getters are the
// public no-argument methods of the PMD node classes that return a
// primitive, a String, an enum or a List of those (see AttributeAxisIterator).
func computeAttributes(root *Node) {
	// s collects each node's attributes in turn; the node keeps a copy of
	// exactly their length.
	s := &attrSet{}
	root.Walk(func(n *Node) bool {
		s.attrs = s.attrs[:0]
		s.integer("BeginLine", n.BeginLine)
		s.integer("BeginColumn", n.BeginColumn)
		s.integer("EndLine", n.EndLine)
		s.integer("EndColumn", n.EndColumn)
		s.str("DefiningType", n.definingType())
		s.str("Image", n.image())
		s.boolean("RealLoc", n.RealLoc())
		n.kindAttributes(s)
		slices.SortStableFunc(s.attrs, func(a, b Attribute) int { return strings.Compare(a.Name, b.Name) })
		n.attributes = slices.Clone(s.attrs)
		return true
	})
}

// caseNormalizedTypeIfPrimitive mirrors
// AbstractApexNode.caseNormalizedTypeIfPrimitive.
func caseNormalizedTypeIfPrimitive(name string) string {
	for _, p := range []string{"Blob", "Boolean", "Currency", "Date", "Datetime", "Decimal", "Double", "Id", "Integer", "Long", "Object", "String", "Time"} {
		if strings.EqualFold(p, name) {
			return p
		}
	}
	return name
}

// literalToString mirrors AbstractApexNode.literalToString.
func literalToString(l *summit.LiteralExpression) string {
	switch l.Kind {
	case summit.LiteralString:
		return l.StringValue
	case summit.LiteralNull:
		return ""
	}
	return l.AsCodeString()
}

// qualifiedName mirrors BaseApexClass.getQualifiedName and
// ApexQualifiedName.toString, which prints at most two class names.
func (n *Node) qualifiedName() string {
	var classes []string
	cur := n
	for {
		classes = append([]string{cur.simpleName()}, classes...)
		parent := cur.firstAncestor(func(a *Node) bool { return a.Kind == "UserClass" })
		if parent == nil {
			break
		}
		cur = parent
	}
	s := classes[0]
	if len(classes) > 1 {
		s += "." + classes[1]
	}
	return s
}

func (n *Node) simpleName() string {
	return n.single.(summit.TypeDeclaration).GetID().String
}

// definingType mirrors AbstractApexNode.getDefiningType.
func (n *Node) definingType() string {
	switch n.Kind {
	case "EmptyReferenceExpression":
		return ""
	case "ApexFile":
		if c := n.firstChildMatching((*Node).isBaseApexClass); c != nil {
			return c.qualifiedName()
		}
		return ""
	}
	if n.isBaseApexClass() {
		return n.qualifiedName()
	}
	if c := n.firstAncestor((*Node).isBaseApexClass); c != nil {
		return c.qualifiedName()
	}
	return ""
}

func (n *Node) firstChildMatching(match func(*Node) bool) *Node {
	for _, c := range n.Children {
		if match(c) {
			return c
		}
	}
	return nil
}

var normalizedAnnotationNames = []string{
	"AllowCertifiedApex", "AuraEnabled", "Deprecated", "Future", "HiddenFromDoc", "HttpDelete", "HttpGet",
	"HttpPatch", "HttpPost", "HttpPut", "InvocableMethod", "InvocableVariable", "IsTest", "JsonAccess",
	"NamespaceAccessible", "NamespaceGuard", "PermGuard", "PrivateApi", "ReadOnly", "RemoteAction",
	"RestResource", "SfdcOnly", "SuppressWarnings", "TestSetup", "TestVisible", "UseConnectDeserializer",
	"UseConnectSerializer", "VisibleApiVersion",
}

func normalizedAnnotationName(raw string) (string, bool) {
	for _, a := range normalizedAnnotationNames {
		if strings.EqualFold(a, raw) {
			return a, true
		}
	}
	return raw, false
}

// image mirrors the getImage overrides of the PMD node classes.
func (n *Node) image() string {
	switch n.Kind {
	case "Annotation":
		name, _ := normalizedAnnotationName(n.single.(*summit.AnnotationModifier).Name.String)
		return name
	case "AnnotationParameter":
		v, _ := n.annotationParameterValue()
		return v
	case "UserClass", "UserInterface", "UserEnum", "UserTrigger":
		return n.simpleName()
	case "Field":
		return n.field.name.String
	case "FieldDeclaration":
		return n.single.(*summit.FieldDeclaration).ID.String
	case "FormalComment":
		return n.commentText
	case "LiteralExpression":
		return literalToString(n.single.(*summit.LiteralExpression))
	case "MapEntryNode":
		return javaObjectString(n.many[0]) + ": " + javaObjectString(n.many[1])
	case "Method":
		if n.isConstructor() {
			if c := n.firstAncestor((*Node).isBaseApexClass); c != nil {
				return c.simpleName()
			}
		}
		return n.canonicalName()
	case "Parameter":
		return n.single.(*summit.ParameterDeclaration).ID.String
	case "ReferenceExpression":
		if len(n.many) > 0 {
			return n.many[0].(*summit.Identifier).String
		}
		return ""
	case "VariableDeclaration":
		return n.single.(*summit.VariableDeclaration).ID.String
	case "VariableExpression":
		return n.single.(*summit.Identifier).String
	}
	return ""
}

// javaObjectString stands in for Object.toString() of a Summit expression,
// which is the class name followed by "@" and the identity hash code. The
// hash code differs between JVM runs, so "@0" is used.
func javaObjectString(n summit.Node) string {
	return javaClassName(n) + "@0"
}

func javaClassName(n summit.Node) string {
	const p = "com.google.summit.ast.expression."
	switch e := n.(type) {
	case *summit.LiteralExpression:
		switch e.Kind {
		case summit.LiteralString:
			return p + "LiteralExpression$StringVal"
		case summit.LiteralInteger:
			return p + "LiteralExpression$IntegerVal"
		case summit.LiteralLong:
			return p + "LiteralExpression$LongVal"
		case summit.LiteralBoolean:
			return p + "LiteralExpression$BooleanVal"
		case summit.LiteralNull:
			return p + "LiteralExpression$NullVal"
		case summit.LiteralDouble:
			return p + "LiteralExpression$DoubleVal"
		case summit.LiteralDecimal:
			return p + "LiteralExpression$DecimalVal"
		}
	case *summit.ArrayExpression:
		return p + "ArrayExpression"
	case *summit.AssignExpression:
		return p + "AssignExpression"
	case *summit.BinaryExpression:
		return p + "BinaryExpression"
	case *summit.CallExpression:
		return p + "CallExpression"
	case *summit.CastExpression:
		return p + "CastExpression"
	case *summit.SuperExpression:
		return p + "SuperExpression"
	case *summit.ThisExpression:
		return p + "ThisExpression"
	case *summit.FieldExpression:
		return p + "FieldExpression"
	case *summit.NewExpression:
		return p + "NewExpression"
	case *summit.SoqlExpression:
		return p + "SoqlExpression"
	case *summit.SoslExpression:
		return p + "SoslExpression"
	case *summit.TernaryExpression:
		return p + "TernaryExpression"
	case *summit.TypeRefExpression:
		return p + "TypeRefExpression"
	case *summit.UnaryExpression:
		return p + "UnaryExpression"
	case *summit.VariableExpression:
		return p + "VariableExpression"
	}
	return "java.lang.Object"
}

func (n *Node) isConstructor() bool {
	return n.Kind == "Method" && n.method.internalName == constructorID
}

func (n *Node) isStaticInitializer() bool {
	return n.Kind == "Method" && n.method.internalName == staticInitID
}

// canonicalName mirrors ASTMethod.getCanonicalName.
func (n *Node) canonicalName() string {
	if n.Parent != nil && n.Parent.Kind == "Property" {
		return "__sfdc_" + n.Parent.single.(*summit.PropertyDeclaration).ID.String
	}
	if n.isConstructor() {
		return constructorID
	}
	if n.isStaticInitializer() {
		return staticInitID
	}
	return n.method.name
}

// annotationParameterValue mirrors ASTAnnotationParameter.getValue; ok is
// false when the Java method returns null.
func (n *Node) annotationParameterValue() (string, bool) {
	arg := n.single.(*summit.ElementArgument)
	if ev, ok := arg.Value.(*summit.ExpressionValue); ok {
		if l, ok := ev.Value.(*summit.LiteralExpression); ok {
			return literalToString(l), true
		}
	}
	return "", false
}

const (
	accessPublic    = 0x0001
	accessPrivate   = 0x0002
	accessProtected = 0x0004
	accessStatic    = 0x0008
	accessFinal     = 0x0010
	accessTransient = 0x0080
	accessAbstract  = 0x0400
)

var modifierOpcodes = map[summit.Keyword]int{
	summit.KeywordPublic:    accessPublic,
	summit.KeywordPrivate:   accessPrivate,
	summit.KeywordProtected: accessProtected,
	summit.KeywordAbstract:  accessAbstract,
	summit.KeywordStatic:    accessStatic,
	summit.KeywordFinal:     accessFinal,
	summit.KeywordTransient: accessTransient,
}

// modifiers mirrors ASTModifierNode.getModifiers.
func (n *Node) modifiers() int {
	m := 0
	for _, x := range n.many {
		if k, ok := x.(*summit.KeywordModifier); ok {
			m |= modifierOpcodes[k.Keyword]
		}
	}
	// Interface methods are implicitly public and abstract.
	if len(n.many) == 0 && n.Parent != nil && n.Parent.Parent != nil && n.Parent.Parent.Kind == "UserInterface" {
		m |= accessPublic | accessAbstract
	}
	if m&accessPublic > 0 {
		m &^= accessProtected | accessPrivate
	} else if m&accessProtected > 0 {
		m &^= accessPrivate
	}
	return m
}

func (n *Node) hasKeyword(k summit.Keyword) bool {
	for _, x := range n.many {
		if km, ok := x.(*summit.KeywordModifier); ok && km.Keyword == k {
			return true
		}
	}
	return false
}

func (n *Node) hasAnnotation(name string) bool {
	for _, x := range n.many {
		if a, ok := x.(*summit.AnnotationModifier); ok && strings.EqualFold(a.Name.String, name) {
			return true
		}
	}
	return false
}

var (
	bindingVarPattern          = regexp.MustCompile(`:[^ :]+\b`)
	canonicalQueryReplacements []struct {
		re   *regexp.Regexp
		with string
	}
)

func init() {
	pairs := [][2]string{
		{`\bselect\b`, "SELECT"},
		{`\bfrom\b`, "FROM"},
		{`\bupdate\b`, "UPDATE"},
		{`\bwhere\b`, "WHERE"},
		{`\bgroup\b\s+\bby\b`, "GROUP BY"},
		{`\band\b`, "AND"},
		{`\bor\b`, "OR"},
		{`\bnot\b`, "NOT"},
		{`\bavg\(`, "AVG("},
		{`\bcount\(`, "COUNT("},
		{`\bcount_distinct\(`, "COUNT_DISTINCT("},
		{`\bmin\(`, "MIN("},
		{`\bmax\(`, "MAX("},
		{`\bsum\(`, "SUM("},
		{`\btolabel\(`, "TOLABEL("},
		{`\bformat\(`, "FORMAT("},
		{`\bcalendar_month\(`, "FORMAT("},
		{`\bcalendar_quarter\(`, "FORMAT("},
		{`\bcalendar_year\(`, "FORMAT("},
		{`\bDAY_IN_MONTH\(`, "DAY_IN_MONTH("},
		{`\bDAY_IN_WEEK\(`, "DAY_IN_WEEK("},
		{`\bDAY_IN_YEAR\(`, "DAY_IN_YEAR("},
		{`\bDAY_ONLY\(`, "DAY_ONLY("},
		{`\bFISCAL_MONTH\(`, "FISCAL_MONTH("},
		{`\bFISCAL_QUARTER\(`, "FISCAL_QUART("},
		{`\bFISCAL_YEAR\(`, "FISCAL_YEAR("},
		{`\bHOUR_IN_DAY\(`, "HOUR_IN_DAY("},
		{`\bWEEK_IN_MONTH\(`, "WEEK_IN_MONT("},
		{`\bWEEK_IN_YEAR\(`, "WEEK_IN_YEAR("},
		{`\bFIELDS\(all\)`, "FIELDS(ALL)"},
		{`\bFIELDS\(custom\)`, "FIELDS(CUSTOM)"},
		{`\bFIELDS\(standard\)`, "FIELDS(STANDARD)"},
		{`\bDISTANCE\(`, "DISTANCE("},
		{`\bconverttimezone\(`, "CONVERTTIMEZONE("},
		{`\bconvertcurrency\(`, "CONVERTCURRENCY("},
		{`\bfind\b`, "FIND"},
		{`\bin\b`, "IN"},
		{`\breturning\b`, "RETURNING"},
		{`\bassign\b`, "ASSIGN"},
		{`\btarget_length\b`, "TARGET_LENGTH"},
		{`\bmetadata\b`, "METADATA"},
		{`\blimit\b`, "LIMIT"},
		{`\bwith\b\s+\bdivision\b`, "WITH DIVISION"},
		{`\bwith\b\s+\bdata\b\s+\bcategory\b`, "WITH DATA CATEGORY"},
		{`\bwith\b\s+\bsnippet\b`, "WITH SNIPPET"},
		{`\bwith\b\s+\bnetwork\b`, "WITH NETWORK"},
		{`\bwith\b\s+\bpricebookid\b`, "WITH PRICEBOOKID"},
		{`\bwith\b\s+\buser_mode\b`, "WITH USER_MODE"},
		{`\bwith\b\s+\bsystem_mode\b`, "WITH SYSTEM_MODE"},
	}
	for _, p := range pairs {
		canonicalQueryReplacements = append(canonicalQueryReplacements, struct {
			re   *regexp.Regexp
			with string
		}{regexp.MustCompile(`(?i)` + p[0]), p[1]})
	}
}

// convertToCanonicalQuery mirrors ASTSoqlExpression.convertToCanonicalQuery.
// Java's \b and \s match ASCII word and space characters by default, as Go's
// do.
func convertToCanonicalQuery(raw string) string {
	q := raw
	for _, r := range canonicalQueryReplacements {
		q = r.re.ReplaceAllLiteralString(q, r.with)
	}
	counter := 1
	q = bindingVarPattern.ReplaceAllStringFunc(q, func(string) string {
		s := ":tmpVar" + strconv.Itoa(counter)
		counter++
		return s
	})
	return javaTrim(q)
}

var assignmentOperators = map[summit.BinaryOperator]string{
	summit.OpNone:               "=",
	summit.OpAddition:           "+=",
	summit.OpSubtraction:        "-=",
	summit.OpMultiplication:     "*=",
	summit.OpDivision:           "/=",
	summit.OpLeftShift:          "<<=",
	summit.OpRightShiftSigned:   ">>=",
	summit.OpRightShiftUnsigned: ">>>=",
	summit.OpBitwiseAnd:         "&=",
	summit.OpBitwiseOr:          "|=",
	summit.OpBitwiseXor:         "^=",
}

var binaryOperators = map[summit.BinaryOperator]string{
	summit.OpAddition:            "+",
	summit.OpSubtraction:         "-",
	summit.OpMultiplication:      "*",
	summit.OpDivision:            "/",
	summit.OpLeftShift:           "<<",
	summit.OpRightShiftSigned:    ">>",
	summit.OpRightShiftUnsigned:  ">>>",
	summit.OpBitwiseAnd:          "&",
	summit.OpBitwiseOr:           "|",
	summit.OpBitwiseXor:          "^",
	summit.OpNullCoalescing:      "??",
	summit.OpEqual:               "==",
	summit.OpNotEqual:            "!=",
	summit.OpAlternativeNotEqual: "<>",
	summit.OpExactlyEqual:        "===",
	summit.OpExactlyNotEqual:     "!==",
	summit.OpLessThan:            "<",
	summit.OpGreaterThan:         ">",
	summit.OpLessThanOrEqual:     "<=",
	summit.OpGreaterThanOrEqual:  ">=",
	summit.OpLogicalAnd:          "&&",
	summit.OpLogicalOr:           "||",
}

var prefixOperators = map[summit.UnaryOperator]string{
	summit.UnaryPlus:              "+",
	summit.UnaryNegation:          "-",
	summit.UnaryLogicalComplement: "!",
	summit.UnaryBitwiseNot:        "~",
	summit.UnaryPreIncrement:      "++",
	summit.UnaryPreDecrement:      "--",
	summit.UnaryPostIncrement:     "++",
	summit.UnaryPostDecrement:     "--",
}

var triggerUsages = []struct {
	tc   summit.TriggerCase
	name string
}{
	{summit.TriggerAfterDelete, "AFTER_DELETE"},
	{summit.TriggerAfterInsert, "AFTER_INSERT"},
	{summit.TriggerAfterUndelete, "AFTER_UNDELETE"},
	{summit.TriggerAfterUpdate, "AFTER_UPDATE"},
	{summit.TriggerBeforeDelete, "BEFORE_DELETE"},
	{summit.TriggerBeforeInsert, "BEFORE_INSERT"},
	{summit.TriggerBeforeUndelete, "BEFORE_UNDELETE"},
	{summit.TriggerBeforeUpdate, "BEFORE_UPDATE"},
}

func literalType(l *summit.LiteralExpression) string {
	switch l.Kind {
	case summit.LiteralString:
		return "STRING"
	case summit.LiteralBoolean:
		if l.BoolValue {
			return "TRUE"
		}
		return "FALSE"
	case summit.LiteralInteger:
		return "INTEGER"
	case summit.LiteralDouble:
		return "DOUBLE"
	case summit.LiteralLong:
		return "LONG"
	case summit.LiteralDecimal:
		return "DECIMAL"
	}
	return "NULL"
}

// kindAttributes adds the attributes specific to the node's class.
func (n *Node) kindAttributes(s *attrSet) {
	switch n.Kind {
	case "Annotation":
		raw := n.single.(*summit.AnnotationModifier).Name.String
		name, resolved := normalizedAnnotationName(raw)
		s.str("Name", name)
		s.str("RawName", raw)
		s.boolean("Resolved", resolved)
	case "AnnotationParameter":
		s.str("Name", n.single.(*summit.ElementArgument).Name.String)
		v, _ := n.annotationParameterValue()
		s.str("Value", v)
	case "AssignmentExpression":
		s.enum("Op", assignmentOperators[n.single.(*summit.AssignExpression).PreOperation])
	case "BinaryExpression", "BooleanExpression":
		s.enum("Op", binaryOperators[n.single.(*summit.BinaryExpression).Op])
	case "BlockStatement":
		s.boolean("CurlyBrace", n.curlyBrace)
	case "CastExpression":
		s.str("Type", caseNormalizedTypeIfPrimitive(n.single.(*summit.CastExpression).Type.AsCodeString()))
	case "CatchBlockStatement":
		c := n.single.(*summit.CatchBlock)
		s.boolean("ContainsComment", n.containsComment)
		s.str("ExceptionType", c.Exception.Type.AsCodeString())
		s.str("VariableName", c.Exception.Declarations[0].ID.String)
	case "Field":
		s.str("Name", n.field.name.String)
		s.str("Type", n.field.typeName)
		v := ""
		if l, ok := n.field.value.(*summit.LiteralExpression); ok {
			v = literalToString(l)
		}
		s.str("Value", v)
	case "FieldDeclaration":
		s.str("Name", n.single.(*summit.FieldDeclaration).ID.String)
	case "FieldDeclarationStatements":
		g := n.single.(*summit.FieldDeclarationGroup)
		s.str("TypeName", caseNormalizedTypeIfPrimitive(g.Type.AsCodeString()))
		args := []string{}
		for _, c := range g.Type.Components {
			for _, a := range c.Args {
				args = append(args, caseNormalizedTypeIfPrimitive(a.AsCodeString()))
			}
		}
		s.list("TypeArguments", args)
	case "IfElseBlockStatement":
		s.boolean("ElseStatement", n.hasElseStatement)
	case "LiteralExpression":
		l := n.single.(*summit.LiteralExpression)
		lt := literalType(l)
		s.enum("LiteralType", lt)
		s.boolean("String", lt == "STRING")
		s.boolean("Boolean", lt == "TRUE" || lt == "FALSE")
		s.boolean("Integer", lt == "INTEGER")
		s.boolean("Double", lt == "DOUBLE")
		s.boolean("Long", lt == "LONG")
		s.boolean("Decimal", lt == "DECIMAL")
		s.boolean("Null", lt == "NULL")
		s.boolean("MultilineString", l.Kind == summit.LiteralString && l.Multiline)
		s.str("Name", n.literalName())
	case "Method":
		s.str("CanonicalName", n.canonicalName())
		s.boolean("Constructor", n.isConstructor())
		s.boolean("StaticInitializer", n.isStaticInitializer())
		s.str("ReturnType", n.method.returnType)
		s.integer("Arity", len(n.method.parameterTypes))
	case "MethodCallExpression":
		c := n.single.(*summit.CallExpression)
		s.str("MethodName", c.ID.String)
		full := ""
		for _, id := range n.receiverComponents {
			full += id.String + "."
		}
		s.str("FullMethodName", full+c.ID.String)
		s.integer("InputParametersSize", len(c.Args))
	case "ModifierNode":
		m := n.modifiers()
		s.integer("Modifiers", m)
		s.boolean("Public", m&accessPublic == accessPublic)
		s.boolean("Protected", m&accessProtected == accessProtected)
		s.boolean("Private", m&accessPrivate == accessPrivate)
		s.boolean("Abstract", m&accessAbstract == accessAbstract)
		s.boolean("Static", m&accessStatic == accessStatic)
		s.boolean("Final", m&accessFinal == accessFinal)
		s.boolean("Transient", m&accessTransient == accessTransient)
		test := n.hasAnnotation("isTest") || n.hasKeyword(summit.KeywordTestMethod)
		s.boolean("Test", test)
		s.boolean("DeprecatedTestMethod", n.hasKeyword(summit.KeywordTestMethod))
		s.boolean("TestOrTestSetup", test || n.hasAnnotation("testSetup"))
		s.boolean("WithSharing", n.hasKeyword(summit.KeywordWithSharing))
		s.boolean("WithoutSharing", n.hasKeyword(summit.KeywordWithoutSharing))
		s.boolean("InheritedSharing", n.hasKeyword(summit.KeywordInheritedSharing))
		s.boolean("WebService", n.hasKeyword(summit.KeywordWebService))
		s.boolean("Global", n.hasKeyword(summit.KeywordGlobal))
		s.boolean("Override", n.hasKeyword(summit.KeywordOverride))
		s.boolean("Virtual", n.hasKeyword(summit.KeywordVirtual))
	case "NewKeyValueObjectExpression":
		c := n.single.(*summit.ConstructorInitializer)
		s.str("Type", caseNormalizedTypeIfPrimitive(c.Type.AsCodeString()))
		s.integer("ParameterCount", len(c.Args))
	case "NewObjectExpression":
		c := n.single.(*summit.ConstructorInitializer)
		s.str("Type", caseNormalizedTypeIfPrimitive(c.Type.AsCodeString()))
	case "Parameter":
		s.str("Type", caseNormalizedTypeIfPrimitive(n.single.(*summit.ParameterDeclaration).Type.AsCodeString()))
	case "PostfixExpression", "PrefixExpression":
		s.enum("Op", prefixOperators[n.single.(*summit.UnaryExpression).Op])
	case "Property":
		s.str("Type", caseNormalizedTypeIfPrimitive(n.single.(*summit.PropertyDeclaration).Type.AsCodeString()))
	case "ReferenceExpression":
		s.str("Name", strings.Join(n.ReferenceNames(), "."))
		s.enum("ReferenceType", n.referenceType)
		s.boolean("SafeNav", n.safe)
		sobject := false
		for _, m := range n.many {
			if strings.EqualFold(m.(*summit.Identifier).String, "sobjecttype") {
				sobject = true
			}
		}
		s.boolean("SObjectType", sobject)
	case "SoqlExpression":
		q := n.single.(*summit.SoqlExpression).Query
		s.str("Query", q)
		s.str("CanonicalQuery", convertToCanonicalQuery(q))
	case "SoslExpression":
		q := n.single.(*summit.SoslExpression).Query
		s.str("Query", q)
		s.str("CanonicalQuery", convertToCanonicalQuery(q))
	case "TypeWhenBlock":
		w := n.single.(*summit.WhenType)
		s.str("Type", caseNormalizedTypeIfPrimitive(w.Type.AsCodeString()))
		s.str("Name", w.Downcast.Declarations[0].ID.String)
	case "UserClass":
		d := n.single.(*summit.ClassDeclaration)
		super := ""
		if d.ExtendsType != nil {
			super = d.ExtendsType.AsTypeErasedString()
		}
		s.str("SuperClassName", super)
		names := []string{}
		for _, t := range d.ImplementsTypes {
			names = append(names, t.AsTypeErasedString())
		}
		s.list("InterfaceNames", names)
		n.typeAttributes(s)
	case "UserInterface":
		d := n.single.(*summit.InterfaceDeclaration)
		super := ""
		if len(d.ExtendsTypes) > 0 {
			super = d.ExtendsTypes[0].AsTypeErasedString()
		}
		s.str("SuperInterfaceName", super)
		n.typeAttributes(s)
	case "UserEnum":
		n.typeAttributes(s)
	case "UserTrigger":
		d := n.single.(*summit.TriggerDeclaration)
		s.str("TargetName", d.Target.String)
		usages := []string{}
		for _, u := range triggerUsages {
			for _, c := range d.Cases {
				if c == u.tc {
					usages = append(usages, u.name)
				}
			}
		}
		s.list("Usages", usages)
		n.typeAttributes(s)
	case "VariableDeclaration":
		s.str("Type", caseNormalizedTypeIfPrimitive(n.single.(*summit.VariableDeclaration).Type().AsCodeString()))
	}
}

func (n *Node) typeAttributes(s *attrSet) {
	s.str("SimpleName", n.simpleName())
	s.boolean("Nested", n.Parent != nil && n.Parent.isUserClassOrInterface())
}

// literalName mirrors ASTLiteralExpression.getName. When the assignment
// target is not a plain variable, the Java method throws a
// ClassCastException, which PMD's Attribute.getValue turns into null.
func (n *Node) literalName() string {
	p := n.Parent
	if p == nil || p.Kind != "AssignmentExpression" || p.Parent == nil || p.Parent.Kind != "NewKeyValueObjectExpression" {
		return ""
	}
	if target, ok := p.single.(*summit.AssignExpression).Target.(*summit.VariableExpression); ok {
		return target.ID.String
	}
	return ""
}
