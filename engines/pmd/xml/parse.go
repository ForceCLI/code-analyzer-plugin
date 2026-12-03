package xml

import (
	encxml "encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// ParseError is the SAXParseException that Xerces throws for a document
// that is not well-formed.  Its Error method gives the exception's
// toString, which PMD puts in the message of its ParseException.
type ParseError struct {
	// Line and Column are -1 when Xerces gives no position.
	Line, Column int
	Message      string
}

func (e *ParseError) Error() string {
	var b strings.Builder
	b.WriteString("org.xml.sax.SAXParseException")
	if e.Line != -1 {
		fmt.Fprintf(&b, "; lineNumber: %d", e.Line)
	}
	if e.Column != -1 {
		fmt.Fprintf(&b, "; columnNumber: %d", e.Column)
	}
	b.WriteString("; " + e.Message)
	return b.String()
}

// ParseOptions changes how a document is parsed.
type ParseOptions struct {
	// NamespaceUnaware parses as a DocumentBuilderFactory with its default
	// settings does: prefixes are not bound to namespaces, so an unbound
	// prefix is not an error.  PMD's parser is namespace aware.
	NamespaceUnaware bool
	// DisallowDoctype sets Xerces's disallow-doctype-decl feature, as
	// PMD 7.29.0's XmlUtil.newDocumentBuilderFactory does: a document type
	// declaration is an error.
	DisallowDoctype bool
}

// Parse parses an XML document as PMD's XmlParserImpl does: with a
// namespace aware, non-validating Xerces parser that keeps comments and
// whitespace, expands entity references and does not read external
// entities.  text is the decoded content of the file; a leading byte
// order mark is removed and line endings are normalized to \n, as PMD's
// TextDocument does, before parsing.  A document that is not well-formed
// gives a *ParseError with Xerces's message and position.
func Parse(text string) (*Node, error) {
	return ParseWithOptions(text, ParseOptions{})
}

// ParseWithOptions is Parse with options.
func ParseWithOptions(text string, opts ParseOptions) (*Node, error) {
	p := newParser(NormalizeText(text), opts)
	return p.parse()
}

// NormalizeText mirrors TextFileContent.normalizeCharSeq: a leading byte
// order mark is removed and \r\n and \r become \n.
func NormalizeText(s string) string {
	s = strings.TrimPrefix(s, "\uFEFF")
	if !strings.Contains(s, "\r") {
		return s
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

// Xerces's messages (com/sun/org/apache/xerces/internal/impl/msg/
// XMLMessages.properties and XMLNSMessages.properties of the JDK).
const (
	msgPrematureEOF       = "Premature end of file."
	msgEndOfEntity        = "XML document structures must start and end within the same entity."
	msgContentInProlog    = "Content is not allowed in prolog."
	msgContentInTrailing  = "Content is not allowed in trailing section."
	msgMarkupInProlog     = "The markup in the document preceding the root element must be well-formed."
	msgMarkupAfterRoot    = "The markup in the document following the root element must be well-formed."
	msgMarkupInContent    = "The content of elements must consist of well-formed character data or markup."
	msgCommentStart       = `Comment must start with "<!--".`
	msgDoctypeSeen        = "Already seen doctype."
	msgDoctypeDisallowed  = `DOCTYPE is disallowed when the feature "http://apache.org/xml/features/disallow-doctype-decl" set to true.`
	msgReservedPITarget   = `The processing instruction target matching "[xX][mM][lL]" is not allowed.`
	msgPITargetRequired   = "The processing instruction must begin with the name of the target."
	msgSpaceRequiredInPI  = "White space is required between the processing instruction target and data."
	msgDashDash           = `The string "--" is not permitted within comments.`
	msgCDEndInContent     = `The character sequence "]]>" must not appear in content unless used to mark the end of a CDATA section.`
	msgNameRequiredInRef  = "The entity name must immediately follow the '&' in the entity reference."
	msgDigitRequired      = `A decimal representation must immediately follow the "&#" in a character reference.`
	msgHexdigitRequired   = `A hexadecimal representation must immediately follow the "&#x" in a character reference.`
	msgSemicolonInCharRef = "The character reference must end with the ';' delimiter."

	msgVersionInfoRequired    = "The version is required in the XML declaration."
	msgXMLDeclUnterminated    = `The XML declaration must end with "?>".`
	msgSpaceBeforeEncoding    = "White space is required before the encoding pseudo attribute in the XML declaration."
	msgSpaceBeforeStandalone  = "White space is required before the encoding pseudo attribute in the XML declaration."
	msgEncodingDeclRequired   = "The encoding declaration is required in the text declaration."
	msgSDDeclNameInvalid      = "The standalone name in XML declaration may be misspelled."
	msgNoMorePseudoAttributes = "No more pseudo attributes are allowed."
	msgPseudoAttrNameExpected = "A pseudo attribute name is expected."
)

func msgVersionNotSupported(v string) string {
	return `XML version "` + v + `" is not supported, only XML 1.0 is supported.`
}

func msgSDDeclInvalid(v string) string {
	return `The standalone document declaration value must be "yes" or "no", not "` + v + `".`
}

func msgEqRequiredInXMLDecl(name string) string {
	return `The ' = ' character must follow "` + name + `" in the XML declaration.`
}

func msgQuoteRequiredInXMLDecl(name string) string {
	return `The value following "` + name + `" in the XML declaration must be a quoted string.`
}

func msgElementUnterminated(element string) string {
	return `Element type "` + element + `" must be followed by either attribute specifications, ">" or "/>".`
}

func msgEqRequiredInAttribute(element, attr string) string {
	return `Attribute name "` + attr + `" associated with an element type "` + element + `" must be followed by the ' = ' character.`
}

func msgOpenQuoteExpected(element, attr string) string {
	return `Open quote is expected for attribute "` + attr + `" associated with an  element type  "` + element + `".`
}

func msgLessthanInAttValue(element, attr string) string {
	return `The value of attribute "` + attr + `" associated with an element type "` + element + `" must not contain the '<' character.`
}

func msgETagRequired(element string) string {
	return `The element type "` + element + `" must be terminated by the matching end-tag "</` + element + `>".`
}

func msgETagUnterminated(element string) string {
	return `The end-tag for element type "` + element + `" must end with a '>' delimiter.`
}

func msgAttributeNotUnique(element, attr string) string {
	return `Attribute "` + attr + `" was already specified for element "` + element + `".`
}

func msgAttributeNSNotUnique(element, local, uri string) string {
	return `Attribute "` + local + `" bound to namespace "` + uri + `" was already specified for element "` + element + `".`
}

func msgElementPrefixUnbound(prefix, element string) string {
	return `The prefix "` + prefix + `" for element "` + element + `" is not bound.`
}

func msgAttributePrefixUnbound(element, attr, prefix string) string {
	return `The prefix "` + prefix + `" for attribute "` + attr + `" associated with an element type "` + element + `" is not bound.`
}

func msgElementXMLNSPrefix(element string) string {
	return `Element "` + element + `" cannot have "xmlns" as its prefix.`
}

func msgEmptyPrefixedAttName(attr string) string {
	return `The value of the attribute "` + attr + `" is invalid. Prefixed namespace bindings may not be empty.`
}

func msgSemicolonInReference(name string) string {
	return `The reference to entity "` + name + `" must end with the ';' delimiter.`
}

func msgEntityNotDeclared(name string) string {
	return `The entity "` + name + `" was referenced, but not declared.`
}

func msgEntityWithMarkup(name string) string {
	return `The entity "` + name + `" has markup in its replacement text, which this port of PMD's XML parser does not parse.`
}

func msgInvalidCharRef(written string) string {
	return `Character reference "&#` + written + `" is an invalid XML character.`
}

func hex(r rune) string {
	return strconv.FormatInt(int64(r), 16)
}

func msgInvalidCharInContent(r rune) string {
	return "An invalid XML character (Unicode: 0x" + hex(r) + ") was found in the element content of the document."
}

func msgInvalidCharInAttValue(element, attr string, r rune) string {
	return "An invalid XML character (Unicode: 0x" + hex(r) + `) was found in the value of attribute "` + attr + `" and element is "` + element + `".`
}

func msgInvalidCharInComment(r rune) string {
	return "An invalid XML character (Unicode: 0x" + hex(r) + ") was found in the comment."
}

func msgInvalidCharInPI(r rune) string {
	return "An invalid XML character (Unicode: 0x" + hex(r) + ") was found in the processing instruction."
}

func msgInvalidCharInCDSect(r rune) string {
	return "An invalid XML character (Unicode: 0x" + hex(r) + ") was found in the CDATA section."
}

const (
	nsXML   = "http://www.w3.org/XML/1998/namespace"
	nsXMLNS = "http://www.w3.org/2000/xmlns/"
)

// The parts of the document the scanner is in.
type scanState int

const (
	inProlog scanState = iota
	inContent
	inTrailing
)

type parser struct {
	text string
	opts ParseOptions
	// lineStarts are the byte offsets at which lines start.
	lineStarts []int
	doc        *Node
	stack      []*Node
	// scopes holds the namespace declarations of each open element.
	scopes []map[string]string
	// entities are the internal general entities of the document type,
	// with their replacement text, for encoding/xml.
	entities map[string]string
	dt       *doctype
	rootSeen bool
	// u16 caches the conversion of byte offsets to UTF-16 offsets, which
	// are asked for in increasing order.
	u16Byte, u16Unit int
}

func newParser(text string, opts ParseOptions) *parser {
	p := &parser{text: text, opts: opts, lineStarts: []int{0}, entities: map[string]string{}}
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			p.lineStarts = append(p.lineStarts, i+1)
		}
	}
	return p
}

// position returns the line and column Xerces reports for a byte offset:
// columns count UTF-16 code units from 1.
func (p *parser) position(off int) (int, int) {
	off = min(max(off, 0), len(p.text))
	line := sort.Search(len(p.lineStarts), func(i int) bool { return p.lineStarts[i] > off }) - 1
	return line + 1, utf16Len(p.text[p.lineStarts[line]:off]) + 1
}

func (p *parser) errAt(off int, msg string) *ParseError {
	line, col := p.position(off)
	return &ParseError{Line: line, Column: col, Message: msg}
}

// errEOFInMarkup is the error Xerces reports when the document ends in a
// comment, CDATA section or processing instruction.  Its scanner then
// counts a final line break as a column of the last line.
func (p *parser) errEOFInMarkup() *ParseError {
	if strings.HasSuffix(p.text, "\n") {
		line, col := p.position(len(p.text) - 1)
		return &ParseError{Line: line, Column: col + 1, Message: msgEndOfEntity}
	}
	return p.errAt(len(p.text), msgEndOfEntity)
}

// utf16Offset converts a byte offset of the text to an offset in UTF-16
// code units.
func (p *parser) utf16Offset(off int) int {
	if off < p.u16Byte {
		p.u16Byte, p.u16Unit = 0, 0
	}
	p.u16Unit += utf16Len(p.text[p.u16Byte:off])
	p.u16Byte = off
	return p.u16Unit
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

func (p *parser) state() scanState {
	switch {
	case len(p.stack) > 1:
		return inContent
	case p.rootSeen:
		return inTrailing
	}
	return inProlog
}

func (p *parser) top() *Node {
	return p.stack[len(p.stack)-1]
}

func (p *parser) parse() (*Node, error) {
	p.doc = &Node{Type: DocumentNode, Name: "#document", decl: &declaration{}}
	p.stack = []*Node{p.doc}
	p.scopes = []map[string]string{nil}
	src := p.text
	if p.hasXMLDecl() {
		end, err := p.scanXMLDecl()
		if err != nil {
			return nil, err
		}
		// encoding/xml accepts only version 1.0 and decodes the encoding
		// the declaration names; the text is already decoded, so the
		// declaration is replaced by spaces of the same length.
		src = strings.Repeat(" ", end) + p.text[end:]
	}
	d := encxml.NewDecoder(strings.NewReader(src))
	d.Strict = true
	d.Entity = p.entities
	d.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	for {
		start := int(d.InputOffset())
		tok, err := d.RawToken()
		if err == io.EOF {
			break
		}
		end := int(d.InputOffset())
		if err != nil {
			return nil, p.tokenError(start, end, err)
		}
		if err := p.handle(tok, start, end); err != nil {
			return nil, err
		}
	}
	if len(p.stack) > 1 {
		return nil, p.errAt(len(p.text), msgEndOfEntity)
	}
	if !p.rootSeen {
		return nil, p.errAt(len(p.text), msgPrematureEOF)
	}
	determineLocations(p.doc, p.text)
	return p.doc, nil
}

func (p *parser) handle(tok encxml.Token, start, end int) error {
	switch t := tok.(type) {
	case encxml.StartElement:
		return p.startElement(start)
	case encxml.EndElement:
		return p.endElement(start, end)
	case encxml.CharData:
		if strings.HasPrefix(p.text[start:], "<![CDATA[") {
			return p.cdata(string(t), start)
		}
		return p.charData(string(t), start, end)
	case encxml.Comment:
		// encoding/xml does not check the characters of comments and
		// processing instructions.
		if err := p.scanComment(start); err != nil {
			return err
		}
		p.top().appendChild(&Node{Type: CommentNode, Name: "#comment", Value: string(t)})
	case encxml.ProcInst:
		if err := p.scanPI(start); err != nil {
			return err
		}
		p.top().appendChild(&Node{Type: ProcessingInstructionNode, Name: t.Target, Value: strings.TrimLeft(string(t.Inst), " \t\n\r")})
	case encxml.Directive:
		return p.directive(string(t), start)
	}
	return nil
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}

// firstNonSpace returns the offset of the first character of s that is
// not white space, or -1.
func firstNonSpace(s string) int {
	for i := 0; i < len(s); i++ {
		if !isSpace(s[i]) {
			return i
		}
	}
	return -1
}

func (p *parser) skipSpaces(pos int) (int, bool) {
	start := pos
	for pos < len(p.text) && isSpace(p.text[pos]) {
		pos++
	}
	return pos, pos > start
}

func (p *parser) charData(value string, start, end int) error {
	switch p.state() {
	case inProlog, inTrailing:
		return p.contentOutsideRoot(start)
	}
	raw := p.text[start:end]
	if strings.Contains(raw, "&#") {
		// encoding/xml replaces a character reference to a surrogate by
		// U+FFFD instead of reporting it.
		if err := p.scanText(start); err != nil {
			return err
		}
	}
	if err := p.markEntityReferences(start, raw); err != nil {
		return err
	}
	p.top().appendChild(&Node{Type: TextNode, Name: "#text", Value: value, srcStart: p.utf16Offset(start), srcEnd: p.utf16Offset(end)})
	return nil
}

// contentOutsideRoot checks the text before or after the root element:
// only white space is allowed there.
func (p *parser) contentOutsideRoot(start int) error {
	end := strings.IndexByte(p.text[start:], '<')
	if end < 0 {
		end = len(p.text) - start
	}
	if i := firstNonSpace(p.text[start : start+end]); i >= 0 {
		if p.state() == inProlog {
			return p.errAt(start+i, msgContentInProlog)
		}
		return p.errAt(start+i, msgContentInTrailing)
	}
	return nil
}

// markupError is the error for markup that is not recognized where it
// starts, at offset off.
func (p *parser) markupError(off int) error {
	switch p.state() {
	case inProlog:
		return p.errAt(off, msgMarkupInProlog)
	case inTrailing:
		return p.errAt(off, msgMarkupAfterRoot)
	}
	return p.errAt(off, msgMarkupInContent)
}

func (p *parser) cdata(value string, start int) error {
	switch p.state() {
	case inProlog:
		return p.errAt(start+2, msgMarkupInProlog)
	case inTrailing:
		return p.errAt(start+2, msgCommentStart)
	}
	p.top().appendChild(&Node{Type: CDATASectionNode, Name: "#cdata-section", Value: value})
	return nil
}

func (p *parser) directive(body string, start int) error {
	switch p.state() {
	case inContent:
		return p.errAt(start+2, msgMarkupInContent)
	case inTrailing:
		return p.errAt(start+2, msgCommentStart)
	}
	if !strings.HasPrefix(body, "DOCTYPE") {
		return p.errAt(start+2, msgMarkupInProlog)
	}
	if p.opts.DisallowDoctype {
		return p.errAt(start+len("<!DOCTYPE"), msgDoctypeDisallowed)
	}
	if p.dt != nil {
		return p.errAt(start+len("<!DOCTYPE"), msgDoctypeSeen)
	}
	p.dt = parseDoctype(body)
	for _, e := range p.dt.entities {
		p.entities[e.name] = p.dt.expand(e.value, 0)
	}
	p.doc.doctype = p.dt
	p.doc.appendChild(&Node{Type: DocumentTypeNode, Name: p.dt.name})
	return nil
}

func (p *parser) startElement(start int) error {
	if p.state() == inTrailing {
		return p.errAt(start+1, msgMarkupAfterRoot)
	}
	tag, err := p.scanStartTag(start)
	if err != nil {
		return err
	}
	var scope map[string]string
	if !p.opts.NamespaceUnaware {
		if scope, err = p.bindNamespaces(tag); err != nil {
			return err
		}
	}
	attrs := make([]Attr, len(tag.attrs))
	for i, a := range tag.attrs {
		attrs[i] = Attr{Name: a.name, Value: a.value}
	}
	slices.SortStableFunc(attrs, func(a, b Attr) int { return compareUTF16(a.Name, b.Name) })
	el := &Node{Type: ElementNode, Name: tag.name, Attrs: attrs}
	p.top().appendChild(el)
	p.stack = append(p.stack, el)
	p.scopes = append(p.scopes, scope)
	p.rootSeen = true
	return nil
}

func (p *parser) endElement(start, end int) error {
	if start == end {
		// The end of an empty-element tag, which encoding/xml reports as
		// a separate token.
		p.pop()
		return nil
	}
	if p.state() != inContent {
		return p.markupError(start + 1)
	}
	if err := p.scanEndTag(start, p.top().Name); err != nil {
		return err
	}
	p.pop()
	return nil
}

func (p *parser) pop() {
	p.stack = p.stack[:len(p.stack)-1]
	p.scopes = p.scopes[:len(p.scopes)-1]
}

// tokenError finds the error Xerces reports where encoding/xml failed to
// read a token that starts at byte offset start.  The token's kind
// decides how the text is scanned again; the scan reports the first error
// Xerces finds.  When the scan finds none, the error of encoding/xml is
// reported with the position of the place where it stopped.
func (p *parser) tokenError(start, stop int, err error) error {
	raw := p.text[start:]
	var perr error
	switch {
	case strings.HasPrefix(raw, "<!--"):
		perr = p.scanComment(start)
	case strings.HasPrefix(raw, "<![CDATA["):
		if p.state() != inContent {
			return p.cdata("", start)
		}
		perr = p.scanCDATA(start)
	case strings.HasPrefix(raw, "<?"):
		perr = p.scanPI(start)
	case strings.HasPrefix(raw, "<!"):
		if p.state() != inProlog || !strings.HasPrefix(raw, "<!DOCTYPE") || p.opts.DisallowDoctype {
			return p.directive(raw[2:], start)
		}
		var syntax *encxml.SyntaxError
		if errors.As(err, &syntax) && syntax.Msg == "unexpected EOF" {
			// Xerces gives no position for the end of the document in
			// the document type declaration.
			return &ParseError{Line: -1, Column: -1, Message: msgPrematureEOF}
		}
	case strings.HasPrefix(raw, "</"):
		if p.state() != inContent {
			return p.markupError(start + 1)
		}
		perr = p.scanEndTag(start, p.top().Name)
	case strings.HasPrefix(raw, "<"):
		if p.state() == inTrailing {
			return p.errAt(start+1, msgMarkupAfterRoot)
		}
		_, perr = p.scanStartTag(start)
	default:
		if p.state() != inContent {
			perr = p.contentOutsideRoot(start)
		} else {
			perr = p.scanText(start)
		}
	}
	if perr != nil {
		return perr
	}
	msg := err.Error()
	var syntax *encxml.SyntaxError
	if errors.As(err, &syntax) {
		msg = syntax.Msg
	}
	return p.errAt(stop, msg)
}

// hasXMLDecl reports whether the text starts with an XML declaration:
// "<?xml" followed by white space.
func (p *parser) hasXMLDecl() bool {
	return len(p.text) > 5 && strings.HasPrefix(p.text, "<?xml") && isSpace(p.text[5])
}

// scanXMLDecl scans the XML declaration as Xerces's
// scanXMLDeclOrTextDecl does and returns the offset after it.
func (p *parser) scanXMLDecl() (int, error) {
	const (
		stateVersion = iota
		stateEncoding
		stateStandalone
		stateDone
	)
	decl := p.doc.decl
	pos, sawSpace := p.skipSpaces(5)
	state := stateVersion
	for pos < len(p.text) && p.text[pos] != '?' {
		name, value, next, err := p.scanPseudoAttribute(pos)
		if err != nil {
			return 0, err
		}
		pos = next
		switch state {
		case stateVersion:
			if name != "version" {
				return 0, p.errAt(pos, msgVersionInfoRequired)
			}
			decl.version = value
			state = stateEncoding
			if value != "1.0" && value != "1.1" {
				return 0, p.errAt(pos, msgVersionNotSupported(value))
			}
		case stateEncoding:
			switch name {
			case "encoding":
				if !sawSpace {
					return 0, p.errAt(pos, msgSpaceBeforeEncoding)
				}
				decl.encoding, decl.hasEncod = value, true
				state = stateStandalone
			case "standalone":
				if !sawSpace {
					return 0, p.errAt(pos, msgSpaceBeforeStandalone)
				}
				if err := p.setStandalone(value, pos); err != nil {
					return 0, err
				}
				state = stateDone
			default:
				return 0, p.errAt(pos, msgEncodingDeclRequired)
			}
		case stateStandalone:
			if name != "standalone" {
				return 0, p.errAt(pos, msgSDDeclNameInvalid)
			}
			if !sawSpace {
				return 0, p.errAt(pos, msgSpaceBeforeStandalone)
			}
			if err := p.setStandalone(value, pos); err != nil {
				return 0, err
			}
			state = stateDone
		default:
			return 0, p.errAt(pos, msgNoMorePseudoAttributes)
		}
		pos, sawSpace = p.skipSpaces(pos)
	}
	if pos >= len(p.text) {
		return 0, p.errAt(len(p.text), msgEndOfEntity)
	}
	if state == stateVersion {
		return 0, p.errAt(pos, msgVersionInfoRequired)
	}
	pos++
	if pos >= len(p.text) || p.text[pos] != '>' {
		return 0, p.errAt(pos, msgXMLDeclUnterminated)
	}
	return pos + 1, nil
}

func (p *parser) setStandalone(value string, pos int) error {
	if value != "yes" && value != "no" {
		return p.errAt(pos, msgSDDeclInvalid(value))
	}
	p.doc.decl.standalone = value == "yes"
	return nil
}

// scanPseudoAttribute scans name="value" of the XML declaration.
func (p *parser) scanPseudoAttribute(pos int) (name, value string, next int, err error) {
	start := pos
	name, pos = p.scanName(pos)
	if name != "version" && name != "encoding" && name != "standalone" {
		return "", "", 0, p.errAt(start, msgPseudoAttrNameExpected)
	}
	pos, _ = p.skipSpaces(pos)
	if pos >= len(p.text) {
		return "", "", 0, p.errAt(pos, msgEndOfEntity)
	}
	if p.text[pos] != '=' {
		return "", "", 0, p.errAt(pos, msgEqRequiredInXMLDecl(name))
	}
	pos, _ = p.skipSpaces(pos + 1)
	if pos >= len(p.text) {
		return "", "", 0, p.errAt(pos, msgEndOfEntity)
	}
	quote := p.text[pos]
	if quote != '"' && quote != '\'' {
		return "", "", 0, p.errAt(pos, msgQuoteRequiredInXMLDecl(name))
	}
	end := strings.IndexByte(p.text[pos+1:], quote)
	if end < 0 {
		return "", "", 0, p.errAt(len(p.text), msgEndOfEntity)
	}
	return name, p.text[pos+1 : pos+1+end], pos + end + 2, nil
}

func isNameStartChar(r rune) bool {
	return r == ':' || r == '_' || unicode.IsLetter(r)
}

func isNameChar(r rune) bool {
	return isNameStartChar(r) || r == '-' || r == '.' || r == 0xB7 || unicode.IsDigit(r) ||
		unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r) || unicode.Is(unicode.Nl, r) || unicode.Is(unicode.Lm, r)
}

// scanName scans an XML name at pos.  The name is empty when the
// character at pos cannot start a name.
func (p *parser) scanName(pos int) (string, int) {
	start := pos
	for pos < len(p.text) {
		r, size := utf8.DecodeRuneInString(p.text[pos:])
		if pos == start && !isNameStartChar(r) || !isNameChar(r) {
			break
		}
		pos += size
	}
	return p.text[start:pos], pos
}

func isXMLChar(r rune) bool {
	return r == 0x9 || r == 0xA || r == 0xD || r >= 0x20 && r <= 0xD7FF || r >= 0xE000 && r <= 0xFFFD || r >= 0x10000 && r <= 0x10FFFF
}

type startTag struct {
	name  string
	attrs []rawAttr
	// end is the offset after the tag.
	end int
}

type rawAttr struct {
	name, value string
	// valueEnd is the offset after the value's closing quote.
	valueEnd int
}

// scanStartTag scans a start tag as Xerces's scanStartElement and
// scanAttribute do.
func (p *parser) scanStartTag(start int) (*startTag, error) {
	name, pos := p.scanName(start + 1)
	if name == "" {
		if start+1 >= len(p.text) {
			return nil, p.errAt(len(p.text), msgEndOfEntity)
		}
		return nil, p.markupError(start + 1)
	}
	tag := &startTag{name: name}
	seen := map[string]bool{}
	declared := map[string]bool{}
	for {
		var sawSpace bool
		pos, sawSpace = p.skipSpaces(pos)
		if pos >= len(p.text) {
			return nil, p.errAt(len(p.text), msgEndOfEntity)
		}
		switch p.text[pos] {
		case '>':
			tag.end = pos + 1
			return tag, nil
		case '/':
			pos++
			if pos < len(p.text) && p.text[pos] == '>' {
				tag.end = pos + 1
				return tag, nil
			}
			if pos >= len(p.text) {
				return nil, p.errAt(len(p.text), msgEndOfEntity)
			}
			return nil, p.errAt(pos, msgElementUnterminated(name))
		}
		r, _ := utf8.DecodeRuneInString(p.text[pos:])
		if !sawSpace || !isNameStartChar(r) {
			return nil, p.errAt(pos, msgElementUnterminated(name))
		}
		var attr string
		attr, pos = p.scanName(pos)
		pos, _ = p.skipSpaces(pos)
		if pos >= len(p.text) {
			return nil, p.errAt(len(p.text), msgEndOfEntity)
		}
		if p.text[pos] != '=' {
			return nil, p.errAt(pos, msgEqRequiredInAttribute(name, attr))
		}
		pos, _ = p.skipSpaces(pos + 1)
		if pos >= len(p.text) {
			return nil, p.errAt(len(p.text), msgEndOfEntity)
		}
		quote := p.text[pos]
		if quote != '"' && quote != '\'' {
			return nil, p.errAt(pos, msgOpenQuoteExpected(name, attr))
		}
		value, next, err := p.scanAttrValue(pos+1, quote, name, attr)
		if err != nil {
			return nil, err
		}
		pos = next
		if p.opts.NamespaceUnaware {
			// The scanner that does not bind namespaces checks for a
			// duplicate when it adds the attribute.
			if seen[attr] {
				return nil, p.errAt(pos, msgAttributeNotUnique(name, attr))
			}
			seen[attr] = true
		} else if prefix, _ := splitQName(attr); attr == "xmlns" || prefix == "xmlns" {
			// The namespace scanner checks namespace declarations when it
			// reads them, and the other attributes after the tag.
			if declared[attr] {
				return nil, p.errAt(pos, msgAttributeNotUnique(name, attr))
			}
			declared[attr] = true
			if prefix == "xmlns" && value == "" {
				return nil, p.errAt(pos, msgEmptyPrefixedAttName(attr))
			}
		}
		tag.attrs = append(tag.attrs, rawAttr{name: attr, value: value, valueEnd: pos})
	}
}

// scanAttrValue scans an attribute value up to its closing quote and
// returns the normalized value and the offset after the quote: references
// are replaced and each white space character becomes a space.
func (p *parser) scanAttrValue(pos int, quote byte, element, attr string) (string, int, error) {
	var b strings.Builder
	for {
		if pos >= len(p.text) {
			return "", 0, p.errAt(len(p.text), msgEndOfEntity)
		}
		c := p.text[pos]
		switch {
		case c == quote:
			return b.String(), pos + 1, nil
		case c == '<':
			return "", 0, p.errAt(pos, msgLessthanInAttValue(element, attr))
		case c == '&':
			value, next, err := p.scanReference(pos)
			if err != nil {
				return "", 0, err
			}
			if p.text[pos+1] == '#' {
				b.WriteString(value)
			} else {
				b.WriteString(normalizeAttrSpace(value))
			}
			pos = next
		case isSpace(c):
			b.WriteByte(' ')
			pos++
		default:
			r, size := utf8.DecodeRuneInString(p.text[pos:])
			if !isXMLChar(r) {
				return "", 0, p.errAt(pos, msgInvalidCharInAttValue(element, attr, r))
			}
			b.WriteString(p.text[pos : pos+size])
			pos += size
		}
	}
}

func normalizeAttrSpace(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' {
			return ' '
		}
		return r
	}, s)
}

var predefinedEntities = map[string]string{"lt": "<", "gt": ">", "amp": "&", "apos": "'", "quot": `"`}

// scanReference scans a character or entity reference at pos, the offset
// of '&', and returns its replacement text and the offset after it.
func (p *parser) scanReference(pos int) (string, int, error) {
	start := pos
	pos++
	if pos < len(p.text) && p.text[pos] == '#' {
		pos++
		isHex := pos < len(p.text) && p.text[pos] == 'x'
		if isHex {
			pos++
		}
		digits := pos
		for pos < len(p.text) && (p.text[pos] >= '0' && p.text[pos] <= '9' || isHex && strings.IndexByte("abcdefABCDEF", p.text[pos]) >= 0) {
			pos++
		}
		if pos == digits {
			if isHex {
				return "", 0, p.errAt(pos, msgHexdigitRequired)
			}
			return "", 0, p.errAt(pos, msgDigitRequired)
		}
		if pos >= len(p.text) || p.text[pos] != ';' {
			return "", 0, p.errAt(pos, msgSemicolonInCharRef)
		}
		base := 10
		if isHex {
			base = 16
		}
		n, err := strconv.ParseInt(p.text[digits:pos], base, 32)
		pos++
		if err != nil || !isXMLChar(rune(n)) {
			return "", 0, p.errAt(pos, msgInvalidCharRef(p.text[start+2:pos-1]))
		}
		return string(rune(n)), pos, nil
	}
	name, next := p.scanName(pos)
	if name == "" {
		return "", 0, p.errAt(pos, msgNameRequiredInRef)
	}
	pos = next
	if pos >= len(p.text) || p.text[pos] != ';' {
		return "", 0, p.errAt(pos, msgSemicolonInReference(name))
	}
	pos++
	if v, ok := predefinedEntities[name]; ok {
		return v, pos, nil
	}
	if v, ok := p.entities[name]; ok {
		p.dt.markReferenced(name)
		return v, pos, nil
	}
	return "", 0, p.errAt(pos, msgEntityNotDeclared(name))
}

// markEntityReferences records the references to entities of the
// document type in the source of a text node that starts at offset start.
// A reference to an entity whose replacement text contains markup is an
// error of the port: encoding/xml inserts such a text as character data,
// where Xerces parses it as part of the document.
func (p *parser) markEntityReferences(start int, raw string) error {
	if p.dt == nil {
		return nil
	}
	off := 0
	for {
		i := strings.IndexByte(raw[off:], '&')
		if i < 0 {
			return nil
		}
		off += i + 1
		j := strings.IndexByte(raw[off:], ';')
		if j <= 0 {
			continue
		}
		name := raw[off : off+j]
		p.dt.markReferenced(name)
		if strings.Contains(p.entities[name], "<") {
			return p.errAt(start+off+j+1, msgEntityWithMarkup(name))
		}
	}
}

// scanText scans character data in content as Xerces's scanContent does.
func (p *parser) scanText(pos int) error {
	for pos < len(p.text) {
		c := p.text[pos]
		switch {
		case c == '<':
			return nil
		case c == '&':
			_, next, err := p.scanReference(pos)
			if err != nil {
				return err
			}
			pos = next
			continue
		case c == ']' && strings.HasPrefix(p.text[pos:], "]]>"):
			return p.errAt(pos+3, msgCDEndInContent)
		}
		r, size := utf8.DecodeRuneInString(p.text[pos:])
		if !isXMLChar(r) {
			return p.errAt(pos, msgInvalidCharInContent(r))
		}
		pos += size
	}
	return nil
}

// scanComment scans a comment as Xerces's scanComment does: the first
// "--" must be followed by ">".
func (p *parser) scanComment(start int) error {
	pos := start + 4
	for pos < len(p.text) {
		if strings.HasPrefix(p.text[pos:], "--") {
			if pos+2 < len(p.text) && p.text[pos+2] == '>' {
				return nil
			}
			if pos+2 >= len(p.text) {
				return p.errEOFInMarkup()
			}
			return p.errAt(pos+2, msgDashDash)
		}
		r, size := utf8.DecodeRuneInString(p.text[pos:])
		if !isXMLChar(r) {
			return p.errAt(pos, msgInvalidCharInComment(r))
		}
		pos += size
	}
	return p.errEOFInMarkup()
}

func (p *parser) scanCDATA(start int) error {
	pos := start + len("<![CDATA[")
	for pos < len(p.text) {
		if strings.HasPrefix(p.text[pos:], "]]>") {
			return nil
		}
		r, size := utf8.DecodeRuneInString(p.text[pos:])
		if !isXMLChar(r) {
			return p.errAt(pos, msgInvalidCharInCDSect(r))
		}
		pos += size
	}
	return p.errEOFInMarkup()
}

func (p *parser) scanPI(start int) error {
	target, pos := p.scanName(start + 2)
	if target == "" {
		return p.errAt(start+2, msgPITargetRequired)
	}
	if strings.EqualFold(target, "xml") {
		return p.errAt(pos, msgReservedPITarget)
	}
	if pos < len(p.text) && !isSpace(p.text[pos]) && !strings.HasPrefix(p.text[pos:], "?>") {
		return p.errAt(pos, msgSpaceRequiredInPI)
	}
	for pos < len(p.text) {
		if strings.HasPrefix(p.text[pos:], "?>") {
			return nil
		}
		r, size := utf8.DecodeRuneInString(p.text[pos:])
		if !isXMLChar(r) {
			return p.errAt(pos, msgInvalidCharInPI(r))
		}
		pos += size
	}
	return p.errEOFInMarkup()
}

// scanEndTag checks an end tag against the name of the open element as
// Xerces's scanEndElement does: the text after "</" must start with the
// name, and white space and ">" must follow it.
func (p *parser) scanEndTag(start int, expected string) error {
	pos := start + 2
	if !strings.HasPrefix(p.text[pos:], expected) {
		return p.errAt(pos, msgETagRequired(expected))
	}
	pos, _ = p.skipSpaces(pos + len(expected))
	if pos >= len(p.text) {
		return p.errAt(len(p.text), msgEndOfEntity)
	}
	if p.text[pos] != '>' {
		return p.errAt(pos, msgETagUnterminated(expected))
	}
	return nil
}

func splitQName(qname string) (prefix, local string) {
	if i := strings.IndexByte(qname, ':'); i >= 0 {
		return qname[:i], qname[i+1:]
	}
	return "", qname
}

// bindNamespaces binds the prefixes of an element and its attributes as
// XMLNSDocumentScannerImpl does after the start tag, and checks for
// attributes that have the same local name and namespace.  It returns the
// namespace declarations of the element.
func (p *parser) bindNamespaces(tag *startTag) (map[string]string, error) {
	scope := map[string]string{}
	for _, a := range tag.attrs {
		if a.name == "xmlns" {
			scope[""] = a.value
		} else if prefix, local := splitQName(a.name); prefix == "xmlns" {
			scope[local] = a.value
		}
	}
	p.scopes = append(p.scopes, scope)
	defer func() { p.scopes = p.scopes[:len(p.scopes)-1] }()

	prefix, _ := splitQName(tag.name)
	if prefix == "xmlns" {
		return nil, p.errAt(tag.end, msgElementXMLNSPrefix(tag.name))
	}
	if _, ok := p.lookupNamespace(prefix); prefix != "" && !ok {
		return nil, p.errAt(tag.end, msgElementPrefixUnbound(prefix, tag.name))
	}
	type expandedName struct {
		local, uri string
		hasURI     bool
	}
	names := make([]expandedName, len(tag.attrs))
	for i, a := range tag.attrs {
		prefix, local := splitQName(a.name)
		switch {
		case a.name == "xmlns":
			names[i] = expandedName{"xmlns", nsXMLNS, true}
		case prefix == "xmlns":
			names[i] = expandedName{local, nsXMLNS, true}
		case prefix == "":
			names[i] = expandedName{local: local}
		default:
			uri, ok := p.lookupNamespace(prefix)
			if !ok {
				return nil, p.errAt(tag.end, msgAttributePrefixUnbound(tag.name, a.name, prefix))
			}
			names[i] = expandedName{local, uri, true}
		}
	}
	for i := 0; i < len(names)-1; i++ {
		for j := i + 1; j < len(names); j++ {
			if names[i] != names[j] {
				continue
			}
			if names[j].hasURI {
				return nil, p.errAt(tag.end, msgAttributeNSNotUnique(tag.name, names[j].local, names[j].uri))
			}
			return nil, p.errAt(tag.end, msgAttributeNotUnique(tag.name, tag.attrs[j].name))
		}
	}
	return scope, nil
}

// lookupNamespace returns the namespace a prefix is bound to; "" is the
// default namespace.  A default namespace declared empty is no namespace.
func (p *parser) lookupNamespace(prefix string) (string, bool) {
	switch prefix {
	case "xml":
		return nsXML, true
	case "xmlns":
		return nsXMLNS, true
	}
	for i := len(p.scopes) - 1; i >= 0; i-- {
		if uri, ok := p.scopes[i][prefix]; ok {
			return uri, uri != ""
		}
	}
	return "", false
}

// compareUTF16 compares strings by their UTF-16 code units, as Java's
// String.compareTo does.
func compareUTF16(a, b string) int {
	ua, ub := utf16.Encode([]rune(a)), utf16.Encode([]rune(b))
	for i := 0; i < len(ua) && i < len(ub); i++ {
		if ua[i] != ub[i] {
			return int(ua[i]) - int(ub[i])
		}
	}
	return len(ua) - len(ub)
}

// doctype is the document type declaration: its name and the internal
// general entities of its internal subset.
type doctype struct {
	name     string
	entities []*entity
}

type entity struct {
	name string
	// value is the replacement text with character references replaced.
	value      string
	referenced bool
}

var entityDecl = regexp.MustCompile(`<!ENTITY\s+([^\s%][^\s"'>]*)\s+(?:"([^"]*)"|'([^']*)'|((?:SYSTEM|PUBLIC)[^>]*))\s*>`)

var charRef = regexp.MustCompile(`&#(x[0-9a-fA-F]+|[0-9]+);`)

// parseDoctype reads the name and the general entities of a document type
// declaration, the text of an encoding/xml Directive token.  External
// entities have an empty replacement text, since PMD's parser does not
// read them.
func parseDoctype(body string) *doctype {
	rest := strings.TrimLeft(strings.TrimPrefix(body, "DOCTYPE"), " \t\n\r")
	end := strings.IndexAny(rest, " \t\n\r[")
	if end < 0 {
		end = len(rest)
	}
	dt := &doctype{name: rest[:end]}
	subset := ""
	if i := strings.IndexByte(rest, '['); i >= 0 {
		if j := strings.LastIndexByte(rest, ']'); j > i {
			subset = rest[i+1 : j]
		}
	}
	seen := map[string]bool{}
	for _, m := range entityDecl.FindAllStringSubmatch(subset, -1) {
		name := m[1]
		if seen[name] {
			// The first declaration of an entity is binding.
			continue
		}
		seen[name] = true
		value := m[2] + m[3]
		value = charRef.ReplaceAllStringFunc(value, func(ref string) string {
			digits := ref[2 : len(ref)-1]
			base := 10
			if digits[0] == 'x' {
				digits, base = digits[1:], 16
			}
			n, err := strconv.ParseInt(digits, base, 32)
			if err != nil {
				return ref
			}
			return string(rune(n))
		})
		dt.entities = append(dt.entities, &entity{name: name, value: value})
	}
	return dt
}

// expand replaces the references to other general entities in a
// replacement text.
func (dt *doctype) expand(value string, depth int) string {
	if depth > 10 || !strings.Contains(value, "&") {
		return value
	}
	for _, e := range dt.entities {
		ref := "&" + e.name + ";"
		if strings.Contains(value, ref) {
			value = strings.ReplaceAll(value, ref, dt.expand(e.value, depth+1))
		}
	}
	return value
}

func (dt *doctype) markReferenced(name string) {
	if dt == nil {
		return
	}
	for _, e := range dt.entities {
		if e.name == name {
			e.referenced = true
		}
	}
}
