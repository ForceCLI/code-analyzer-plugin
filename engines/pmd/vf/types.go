package vf

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex/summit"
	pmdxml "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/xml"
)

// TypeOptions are the language properties of Visualforce that the type
// resolution reads (VfLanguageProperties), and how it reads files.
type TypeOptions struct {
	// ApexDirectories and ObjectsDirectories are the properties
	// apexDirectories and objectsDirectories: absolute or relative to the
	// folder of the Visualforce file. nil stands for the defaults,
	// "../classes" and "../objects".
	ApexDirectories, ObjectsDirectories []string
	// ReadFile reads a file as Java's UTF-8 decoder reads it. nil reads
	// it with Go's conversion.
	ReadFile func(path string) (string, error)
	// Classes keeps the Apex classes parsed for the files of a run; nil
	// keeps them for one file. PMD parses a class again each time it
	// looks up an expression the class does not have; the properties it
	// finds are the same each time.
	Classes *ClassCache
}

// ClassCache holds the properties of parsed Apex classes by path. It is
// safe for concurrent use.
type ClassCache struct {
	mu      sync.Mutex
	entries map[string]*classEntry
}

type classEntry struct {
	once  sync.Once
	props [][2]string
	// ioErr and parseErr are the messages of a class that could not be
	// read or parsed.
	ioErr, parseErr string
}

// NewClassCache returns an empty cache.
func NewClassCache() *ClassCache { return &ClassCache{entries: map[string]*classEntry{}} }

func (c *ClassCache) entry(path string) *classEntry {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[path]
	if !ok {
		e = &classEntry{}
		c.entries[path] = e
	}
	return e
}

// DefaultApexDirectories and DefaultObjectsDirectories are the default
// values of the properties.
var (
	DefaultApexDirectories    = []string{"../classes"}
	DefaultObjectsDirectories = []string{"../objects"}
)

// ResolutionError is an exception the type resolution throws, which PMD
// reports as the processing error of the Visualforce file: Class and the
// message with its exception context.
type ResolutionError struct {
	Class   string
	Message string
	// fileMessage gives the message of an exception that names the
	// Visualforce file (a ParseException of an Apex class).
	fileMessage func(file string) string
}

func (e *ResolutionError) Error() string { return e.Class + ": " + e.Message }

// FileMessage is the exception's message.
func (e *ResolutionError) FileMessage(file string) string {
	if e.fileMessage != nil {
		return e.fileMessage(file)
	}
	return e.Message
}

// ProcessingError is the message of PMD's processing error for the file.
func (e *ResolutionError) ProcessingError(file string) string {
	return e.Class + ": " + e.FileMessage(file)
}

// contextMessage is ContextedRuntimeException.getFormattedExceptionMessage.
func contextMessage(message string, context [][2]string) string {
	var b strings.Builder
	b.WriteString(message)
	if len(context) > 0 {
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString("Exception Context:\n")
		for i, c := range context {
			fmt.Fprintf(&b, "\t[%d:%s=%s]\n", i+1, c[0], c[1])
		}
		b.WriteString("---------------------------------")
	}
	return b.String()
}

// ResolveTypes sets the data types of the identifiers and literals that
// refer to properties of the page's Apex controller and extensions or to
// fields of its standard controller's object (VfExpressionTypeVisitor).
// file is the absolute path of the Visualforce file.
func ResolveTypes(root *Node, file string, opts TypeOptions) (err error) {
	r := &typeResolver{
		file:       file,
		apexDirs:   opts.ApexDirectories,
		objectDirs: opts.ObjectsDirectories,
		read:       opts.ReadFile,
		classes:    opts.Classes,
		apexTypes:  newFieldTypes(),
		fieldTypes: newFieldTypes(),
		objectRead: map[string]bool{},
	}
	if r.apexDirs == nil {
		r.apexDirs = DefaultApexDirectories
	}
	if r.objectDirs == nil {
		r.objectDirs = DefaultObjectsDirectories
	}
	if r.classes == nil {
		r.classes = NewClassCache()
	}
	if r.read == nil {
		r.read = func(path string) (string, error) {
			data, err := os.ReadFile(path)
			return strings.ToValidUTF8(string(data), "\uFFFD"), err
		}
	}
	if len(r.apexDirs) == 0 && len(r.objectDirs) == 0 {
		return nil
	}
	defer func() {
		if p := recover(); p != nil {
			e, ok := p.(*ResolutionError)
			if !ok {
				panic(p)
			}
			err = e
		}
	}()
	r.visit(root)
	return nil
}

type typeResolver struct {
	file                 string
	apexDirs, objectDirs []string
	read                 func(string) (string, error)
	classes              *ClassCache

	apexClassNames         []string
	standardControllerName *string

	apexTypes, fieldTypes *fieldTypes
	objectRead            map[string]bool
}

func (r *typeResolver) visit(n *Node) {
	switch n.Kind {
	case Element:
		if strings.EqualFold(n.Name, "apex:page") {
			r.pageAttributes(n)
		}
	case ElExpression:
		r.elExpression(n)
	}
	for _, c := range n.Children {
		r.visit(c)
	}
}

// pageAttributes gathers the names of the controller, the extensions and
// the standard controller of an apex:page element. The controller comes
// first and ends the search. An attribute value without text (empty, or
// only an EL expression) names nothing; upstream fails on it with a
// NullPointerException (PORT_NOTES.md).
func (r *typeResolver) pageAttributes(page *Node) {
	for _, attr := range page.ChildrenOf(Attribute) {
		value, ok := attrText(attr)
		switch javaLowerCase(attr.Name) {
		case "controller":
			if !ok {
				continue
			}
			r.apexClassNames = append([]string{value}, r.apexClassNames...)
			return
		case "standardcontroller":
			if ok {
				lower := javaLowerCase(value)
				r.standardControllerName = &lower
			}
		case "extensions":
			if ok {
				for _, ext := range javaSplit(value, ",") {
					r.apexClassNames = append(r.apexClassNames, javaTrim(ext))
				}
			}
		}
	}
}

// attrText is the image of the first Text of the attribute's value.
func attrText(attr *Node) (string, bool) {
	value := attr.FirstChild(AttributeValue)
	if value == nil {
		return "", false
	}
	text := value.FirstChild(Text)
	if text == nil {
		return "", false
	}
	return text.Image, true
}

func (r *typeResolver) elExpression(n *Node) {
	for _, entry := range dataNodeNames(n) {
		name := entry.name
		parts := javaSplit(name, ".")
		var t *DataType
		for _, className := range r.apexClassNames {
			if t = r.apexTypes.dataType(className+"."+name, r.resolveDirs(r.apexDirs), r.findApexType); t != nil {
				break
			}
		}
		if t == nil && len(parts) >= 2 && r.standardControllerName != nil && strings.EqualFold(*r.standardControllerName, parts[0]) {
			t = r.fieldTypes.dataType(name, r.resolveDirs(r.objectDirs), r.findFieldType)
		}
		if t != nil {
			entry.node.DataType = t
		}
	}
}

type dataNode struct {
	node *Node
	name string
}

// dataNodeNames gathers getDataNodes of the expressions of an EL
// expression; an expression whose data nodes cannot all be found adds
// none.
func dataNodeNames(n *Node) []dataNode {
	var out []dataNode
	for _, e := range n.ChildrenOf(Expression) {
		if nodes, ok := DataNodes(e); ok {
			out = append(out, nodes...)
		}
	}
	return out
}

// DataNodes is ASTExpression.getDataNodes: for each Identifier child of
// the expression, the identifier and the Identifier or Literal of each
// DotExpression that follows it, joined with "." as the name of the last
// of them. ok is false (DataNodeStateException) when a DotExpression does
// not hold one Identifier or Literal or an Expression follows the
// identifier (array notation).
func DataNodes(e *Node) (nodes []dataNode, ok bool) {
	for _, id := range e.ChildrenOf(Identifier) {
		parts := []*Node{id}
		for i := id.index + 1; i < len(e.Children); i++ {
			c := e.Children[i]
			if c.Kind == DotExpression {
				if len(c.Children) != 1 || (c.Children[0].Kind != Identifier && c.Children[0].Kind != Literal) {
					return nil, false
				}
				parts = append(parts, c.Children[0])
			} else if c.Kind == Expression {
				return nil, false
			} else {
				break
			}
		}
		images := make([]string, len(parts))
		for i, p := range parts {
			images[i] = p.Image
		}
		nodes = append(nodes, dataNode{node: parts[len(parts)-1], name: strings.Join(images, ".")})
	}
	return nodes, true
}

// resolveDirs resolves the directories against the folder of the
// Visualforce file, as Path.resolve does (without normalizing).
func (r *typeResolver) resolveDirs(dirs []string) []string {
	out := make([]string, len(dirs))
	for i, d := range dirs {
		out[i] = resolvePath(filepath.Dir(r.file), d)
	}
	return out
}

// resolvePath is Path.resolve: an absolute other is returned as it is,
// another is appended to base.
func resolvePath(base, other string) string {
	if filepath.IsAbs(other) {
		return other
	}
	if other == "" {
		return base
	}
	return strings.TrimSuffix(base, "/") + "/" + other
}

// fieldTypes is SalesforceFieldTypes: the types found so far, by lower
// case name, and the names looked up without success.
type fieldTypes struct {
	types     map[string]*DataType
	processed map[string]bool
}

func newFieldTypes() *fieldTypes {
	return &fieldTypes{types: map[string]*DataType{}, processed: map[string]bool{}}
}

func (f *fieldTypes) dataType(expression string, dirs []string, find func(expression string, dirs []string)) *DataType {
	lower := javaLowerCase(expression)
	if t, ok := f.types[lower]; ok {
		return t
	}
	if f.processed[lower] {
		return nil
	}
	find(expression, dirs)
	f.processed[lower] = true
	return f.types[lower]
}

func (f *fieldTypes) contains(expression string) bool {
	_, ok := f.types[javaLowerCase(expression)]
	return ok
}

// putApexType is ApexClassPropertyTypes.putDataType: a name that gets two
// different types (a property and a getter of the same name) is Unknown.
func (r *typeResolver) putApexType(name string, t *DataType) {
	lower := javaLowerCase(name)
	prev, ok := r.apexTypes.types[lower]
	r.apexTypes.types[lower] = t
	if ok && prev != t {
		r.apexTypes.types[lower] = Unknown
	}
}

// putFieldType is ObjectFieldTypes.putDataType: a field that gets two
// different types is an error.
func (r *typeResolver) putFieldType(name string, t *DataType) {
	lower := javaLowerCase(name)
	prev, ok := r.fieldTypes.types[lower]
	r.fieldTypes.types[lower] = t
	if ok && prev != t {
		panic(&ResolutionError{Class: "RuntimeException", Message: "Conflicting types for " + name + ". CurrentType=" + t.Name + ", PreviousType=" + prev.Name})
	}
}

// isRegularFile is Files.exists and Files.isRegularFile.
func isRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func isDirectory(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// findApexType is ApexClassPropertyTypes.findDataType: the class named by
// the first part of the expression is parsed from the first directory
// that has it, and the types of all its properties and getters are
// stored.
func (r *typeResolver) findApexType(expression string, dirs []string) {
	parts := javaSplit(expression, ".")
	if len(parts) < 2 {
		return
	}
	for _, dir := range dirs {
		path := resolvePath(dir, parts[0]+".cls")
		if !isRegularFile(path) {
			continue
		}
		for _, v := range r.classProperties(expression, path) {
			r.putApexType(v[0], DataTypeFromTypeName(v[1]))
		}
		if r.apexTypes.contains(expression) {
			break
		}
	}
}

// classProperties parses the class at path (ApexClassPropertyTypes.parseApex)
// and returns its properties. A class that cannot be read or parsed is an
// error of the Visualforce file, with the expression that needed it.
func (r *typeResolver) classProperties(expression, path string) [][2]string {
	e := r.classes.entry(path)
	e.once.Do(func() {
		text, err := r.read(path)
		if err != nil {
			e.ioErr = "java.io.IOException: " + err.Error()
			return
		}
		root, err := apex.Parse(text, path)
		if err != nil {
			e.parseErr = err.Error()
			var parseErr *summit.ParseError
			if errors.As(err, &parseErr) {
				e.parseErr = "com.google.summit.SummitAST$ParseException: " + parseErr.Error()
			}
			return
		}
		e.props = apexClassProperties(root)
	})
	switch {
	case e.ioErr != "":
		panic(&ResolutionError{Class: "ContextedRuntimeException", Message: contextMessage(e.ioErr,
			[][2]string{{"apexFilePath", path}, {"expression", expression}})})
	case e.parseErr != "":
		message := e.parseErr
		context := [][2]string{{"expression", expression}}
		panic(&ResolutionError{Class: "ParseException", Message: "Parse exception: " + contextMessage(message, context),
			fileMessage: func(file string) string {
				return "Parse exception in file '" + file + "': " + contextMessage(message, context)
			}})
	}
	return e.props
}

// apexClassProperties is ApexClassPropertyTypesVisitor: for each method
// without parameters that is public or global, does not return void and
// is in the source or is the accessor of a property, the name a page
// refers to it by (the names of its enclosing classes, outermost first,
// and its name without the prefixes "get" and "__sfdc_") and its return
// type.
func apexClassProperties(root *apex.Node) [][2]string {
	var out [][2]string
	root.Walk(func(n *apex.Node) bool {
		if n.Kind != "Method" {
			return true
		}
		mod := n.Modifiers()
		if n.IntAttr("Arity") != 0 || mod == nil || !(mod.BoolAttr("Global") || mod.IsPublic()) ||
			strings.EqualFold(n.Attr("ReturnType"), "void") ||
			!(n.HasRealLoc() || n.FirstAncestor("Property") != nil) {
			return true
		}
		var b strings.Builder
		var classes []*apex.Node
		for _, a := range n.Ancestors() {
			if a.Kind == "UserClass" {
				classes = append(classes, a)
			}
		}
		for i := len(classes) - 1; i >= 0; i-- {
			b.WriteString(classes[i].Image())
			b.WriteByte('.')
		}
		name := n.Image()
		for _, prefix := range []string{"get", "__sfdc_"} {
			name = strings.TrimPrefix(name, prefix)
		}
		b.WriteString(name)
		out = append(out, [2]string{b.String(), n.Attr("ReturnType")})
		return true
	})
	return out
}

// findFieldType is ObjectFieldTypes.findDataType for an expression
// <object>.<field>: the system fields of the object are stored, then the
// field's file of the source format (<dir>/<object>/fields/<field>.field-meta.xml)
// or the object's file of the metadata API format (<dir>/<object>.object)
// is read from the first directory that has it.
func (r *typeResolver) findFieldType(expression string, dirs []string) {
	parts := javaSplit(expression, ".")
	if len(parts) != 2 {
		return
	}
	objectName, fieldName := parts[0], parts[1]
	for _, f := range systemFields {
		r.putFieldType(objectName+"."+f.name, f.dataType)
	}
	for _, dir := range dirs {
		fieldsDir := strings.TrimSuffix(dir, "/") + "/" + objectName + "/fields"
		fieldFile := fieldsDir + "/" + fieldName + ".field-meta.xml"
		if isDirectory(fieldsDir) && isRegularFile(fieldFile) {
			r.readSourceField(objectName, fieldName, fieldFile)
		} else if objectFile := resolvePath(dir, objectName+".object"); isRegularFile(objectFile) {
			r.readObject(objectFile)
		}
		if r.fieldTypes.contains(expression) {
			break
		}
	}
}

// systemFields are ObjectFieldTypes.SYSTEM_FIELDS, the fields every object
// has, in the iteration order of their HashMap.
var systemFields = []struct {
	name     string
	dataType *DataType
}{
	{"createddate", DateTime},
	{"lastmodifieddate", DateTime},
	{"name", TextType},
	{"createdbyid", Lookup},
	{"lastmodifiedbyid", Lookup},
	{"id", Lookup},
	{"isdeleted", Checkbox},
	{"systemmodstamp", DateTime},
}

// readXML parses a metadata file as ObjectFieldTypes' DocumentBuilder
// does (namespace unaware, and since PMD 7.29.0 with XmlUtil's hardening,
// which rejects a document type declaration); a document that is not
// well-formed is a ContextedRuntimeException with the SAXParseException
// and the context.
func (r *typeResolver) readXML(path string, context [][2]string) *pmdxml.Node {
	text, err := r.read(path)
	if err == nil {
		var doc *pmdxml.Node
		if doc, err = pmdxml.ParseWithOptions(text, pmdxml.ParseOptions{NamespaceUnaware: true, DisallowDoctype: true}); err == nil {
			return doc
		}
		var parseErr *pmdxml.ParseError
		if errors.As(err, &parseErr) {
			message := "org.xml.sax.SAXParseException; systemId: " + fileURI(path)
			if parseErr.Line != -1 {
				message += fmt.Sprintf("; lineNumber: %d", parseErr.Line)
			}
			if parseErr.Column != -1 {
				message += fmt.Sprintf("; columnNumber: %d", parseErr.Column)
			}
			message += "; " + parseErr.Message
			panic(&ResolutionError{Class: "ContextedRuntimeException", Message: contextMessage(message, context)})
		}
	}
	panic(&ResolutionError{Class: "ContextedRuntimeException", Message: contextMessage("java.io.IOException: "+err.Error(), context)})
}

// fileURI is File.toURI().toASCIIString() of an absolute path: the
// system id of the document DocumentBuilder.parse(File) reads.
func fileURI(path string) string {
	u := url.URL{Scheme: "file", Path: path}
	s := u.String()
	// url.URL writes "file:///path"; File.toURI writes "file:/path".
	return "file:" + strings.TrimPrefix(s, "file://")
}

// childElement returns the first child element of the name.
func childElement(n *pmdxml.Node, name string) *pmdxml.Node {
	for _, c := range n.Children {
		if c.Type == pmdxml.ElementNode && c.Name == name {
			return c
		}
	}
	return nil
}

// firstText is the value of the node "<name>/text()" selects from n: the
// first text or CDATA child of the first child element of the name.
func firstText(n *pmdxml.Node, name string) (string, bool) {
	if n == nil {
		return "", false
	}
	for _, c := range n.Children {
		if c.Type != pmdxml.ElementNode || c.Name != name {
			continue
		}
		for _, t := range c.Children {
			if t.Type == pmdxml.TextNode || t.Type == pmdxml.CDATASectionNode {
				return t.Value, true
			}
		}
	}
	return "", false
}

// textContent is Node.getTextContent: the text of the element's text and
// CDATA descendants.
func textContent(n *pmdxml.Node) string {
	var b strings.Builder
	var walk func(*pmdxml.Node)
	walk = func(m *pmdxml.Node) {
		for _, c := range m.Children {
			switch c.Type {
			case pmdxml.TextNode, pmdxml.CDATASectionNode:
				b.WriteString(c.Value)
			case pmdxml.ElementNode:
				walk(c)
			}
		}
	}
	walk(n)
	return b.String()
}

// readSourceField is ObjectFieldTypes.parseSfdxCustomField: the type of
// the field file, or, when it has none (a standard field), the type of the
// field in Salesforce's object definitions, or Unknown. A field file
// without a full name stands for the field its file name names; upstream
// fails on it with a NullPointerException (PORT_NOTES.md).
func (r *typeResolver) readSourceField(objectName, fieldName, path string) {
	doc := r.readXML(path, [][2]string{{"customObjectName", objectName}, {"sfdxCustomFieldPath", path}})
	field := doc.DocumentElement()
	if field != nil && field.Name != "CustomField" {
		field = nil
	}
	fullName, ok := firstText(field, "fullName")
	if !ok {
		fullName = fieldName
	}
	var t *DataType
	if typeName, ok := firstText(field, "type"); ok {
		t = DataTypeFromString(typeName)
	} else {
		t = standardFieldType(objectName, fullName)
	}
	r.putFieldType(objectName+"."+fullName, t)
}

// readObject is ObjectFieldTypes.parseMdapiCustomObject: the types of the
// custom fields (names ending in __c) of an object file, read once.
func (r *typeResolver) readObject(path string) {
	base := filepath.Base(path)
	objectName := base[:strings.LastIndex(base, ".object")]
	if r.objectRead[objectName] {
		return
	}
	doc := r.readXML(path, [][2]string{{"customObjectName", objectName}, {"mdapiObjectFile", path}})
	object := doc.DocumentElement()
	if object != nil && object.Name == "CustomObject" {
		for _, fields := range object.Children {
			if fields.Type != pmdxml.ElementNode || fields.Name != "fields" {
				continue
			}
			name, ok := firstText(fields, "fullName")
			if !ok {
				panic(&ResolutionError{Class: "RuntimeException", Message: "fullName evaluate failed for " + objectName + " " + textContent(fields)})
			}
			if !strings.HasSuffix(javaLowerCase(name), "__c") {
				continue
			}
			typeName, ok := firstText(fields, "type")
			if !ok {
				panic(&ResolutionError{Class: "RuntimeException", Message: "type evaluate failed for object=" + objectName + ", field=" + name + " " + textContent(fields)})
			}
			r.putFieldType(objectName+"."+name, DataTypeFromString(typeName))
		}
	}
	r.objectRead[objectName] = true
}

// javaSplit is String.split with a literal separator: trailing empty
// strings are removed, and an empty string gives one empty string.
func javaSplit(s, sep string) []string {
	parts := strings.Split(s, sep)
	if s == "" {
		return parts
	}
	for len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	return parts
}

// javaTrim is String.trim: the chars up to U+0020 are removed from both
// ends.
func javaTrim(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return r <= ' ' })
}
