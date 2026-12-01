package importplugin

import (
	"regexp"
	"sort"
	"strings"
)

// This file ports the parts of doctrine 2.1.0 (lib/doctrine.js and
// lib/typed.js) that eslint-plugin-import's ExportMap uses:
// doctrine.parse(comment, { unwrap: true }), with its tag parsers and the
// type expression parser, which decides whether a tag with a type parses.
// A tag that does not parse ends doctrine's list of tags, so the tags
// after it are not read. The port keeps of each tag only its title and
// description, the parts the rules read, and of each type expression only
// its node type and name. Ranges, line numbers, the sloppy, strict,
// recoverable and tags options, and the values of types are not ported.
// The ES5 identifier tables of esutils are in doctrine_es5_gen.go.

// exportDocTag is a tag of a doc comment: its title as written and its
// description, which is null (hasDescription false) when doctrine sets
// none.
type exportDocTag struct {
	title          string
	description    string
	hasDescription bool
}

// exportDoc is the doc of an export or a module: the object that doctrine
// or the TomDoc parser of src/exportMap/doc.js returns.
type exportDoc struct {
	description string
	tags        []exportDocTag
}

// tag returns the first tag with the title, as doc.tags.find does.
func (d *exportDoc) tag(title string) (exportDocTag, bool) {
	if d == nil {
		return exportDocTag{}, false
	}
	for _, t := range d.tags {
		if t.title == title {
			return t, true
		}
	}
	return exportDocTag{}, false
}

// doctrineThrow is an error doctrine throws: a DoctrineError, an
// AssertionError or a TypeError.
type doctrineThrow struct{ message string }

func doctrineIsWhiteSpace(ch rune) bool {
	switch ch {
	case 0x20, 0x09, 0x0B, 0x0C, 0xA0, 0x1680, 0x202F, 0x205F, 0x3000, 0xFEFF:
		return true
	}
	return ch >= 0x2000 && ch <= 0x200A
}

func doctrineIsLineTerminator(ch rune) bool {
	return ch == 0x0A || ch == 0x0D || ch == 0x2028 || ch == 0x2029
}

func doctrineInRanges(ranges [][2]rune, ch rune) bool {
	i := sort.Search(len(ranges), func(i int) bool { return ranges[i][1] >= ch })
	return i < len(ranges) && ranges[i][0] <= ch
}

func doctrineIsIdentifierStartES5(ch rune) bool {
	if ch < 0 {
		return false
	}
	if ch < 0x80 {
		return ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch == '$' || ch == '_'
	}
	return doctrineInRanges(doctrineIdentifierStartES5, ch)
}

func doctrineIsIdentifierPartES5(ch rune) bool {
	if ch < 0 {
		return false
	}
	if ch < 0x80 {
		return ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '$' || ch == '_'
	}
	return doctrineInRanges(doctrineIdentifierPartES5, ch)
}

func doctrineIsDecimalDigit(ch rune) bool { return ch >= '0' && ch <= '9' }

func doctrineIsHexDigit(ch rune) bool {
	return ch >= '0' && ch <= '9' || ch >= 'a' && ch <= 'f' || ch >= 'A' && ch <= 'F'
}

func doctrineIsOctalDigit(ch rune) bool { return ch >= '0' && ch <= '7' }

// doctrineJSWhiteSpace reports whether ch is matched by JavaScript's \s.
func doctrineJSWhiteSpace(ch rune) bool {
	switch ch {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xA0, 0x1680, 0x2028, 0x2029, 0x202F, 0x205F, 0x3000, 0xFEFF:
		return true
	}
	return ch >= 0x2000 && ch <= 0x200A
}

// doctrineTrim ports String.prototype.trim.
func doctrineTrim(s string) string {
	return strings.TrimFunc(s, doctrineJSWhiteSpace)
}

const doctrineWhitespaceClass = `[ \f\t\v\x{a0}\x{1680}\x{180e}\x{2000}-\x{200a}\x{202f}\x{205f}\x{3000}\x{feff}]`

var (
	doctrineStarMatcher   = regexp.MustCompile(`(` + doctrineWhitespaceClass + `*(?:\*` + doctrineWhitespaceClass + `?)?)([^\n\r\x{2028}\x{2029}]+|[\r\n\x{2028}\x{2029}])`)
	doctrineCommentStart  = regexp.MustCompile(`^/\*\*?`)
	doctrineCommentEnd    = regexp.MustCompile(`\*/$`)
	doctrineDashPrefix    = regexp.MustCompile(`^-[\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]+`)
	doctrineParseFloatPat = regexp.MustCompile(`^[+-]?(?:Infinity|(?:[0-9]+\.?[0-9]*|\.[0-9]+)(?:[eE][+-]?[0-9]+)?)`)
)

// doctrineUnwrapComment ports unwrapComment: the text of a JSDoc comment
// without its delimiters and the stars at the starts of its lines.
func doctrineUnwrapComment(doc string) string {
	doc = doctrineCommentStart.ReplaceAllString(doc, "")
	doc = doctrineCommentEnd.ReplaceAllString(doc, "")
	doc = doctrineStarMatcher.ReplaceAllString(doc, "${2}")
	return strings.TrimRightFunc(doc, doctrineJSWhiteSpace)
}

// doctrineParse ports doctrine.parse(comment, { unwrap: true }). It
// returns false when doctrine throws.
func doctrineParse(comment string) (doc *exportDoc, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			if _, isThrow := r.(doctrineThrow); !isThrow {
				panic(r)
			}
			doc, ok = nil, false
		}
	}()
	p := &doctrineParser{source: []rune(doctrineUnwrapComment(comment))}
	description := p.scanDescription()
	doc = &exportDoc{description: description, tags: []exportDocTag{}}
	for {
		tag := p.parseTag()
		if tag == nil {
			break
		}
		doc.tags = append(doc.tags, *tag)
	}
	return doc, true
}

type doctrineParser struct {
	source []rune
	index  int
}

func (p *doctrineParser) at(i int) rune {
	if i < 0 || i >= len(p.source) {
		return -1
	}
	return p.source[i]
}

func (p *doctrineParser) advance() string {
	ch := p.at(p.index)
	p.index++
	if ch < 0 {
		return ""
	}
	return string(ch)
}

func (p *doctrineParser) slice(from, to int) string {
	if from > len(p.source) {
		from = len(p.source)
	}
	if to > len(p.source) {
		to = len(p.source)
	}
	if from >= to {
		return ""
	}
	return string(p.source[from:to])
}

func (p *doctrineParser) scanDescription() string {
	var b strings.Builder
	atAllowed := true
	for p.index < len(p.source) {
		ch := p.source[p.index]
		if atAllowed && ch == '@' {
			break
		}
		if doctrineIsLineTerminator(ch) {
			atAllowed = true
		} else if atAllowed && !doctrineIsWhiteSpace(ch) {
			atAllowed = false
		}
		b.WriteString(p.advance())
	}
	return doctrineTrim(b.String())
}

func (p *doctrineParser) seekContent() int {
	last := p.index
	waiting := false
	for last < len(p.source) {
		ch := p.source[last]
		if doctrineIsLineTerminator(ch) && !(ch == '\r' && p.at(last+1) == '\n') {
			waiting = true
		} else if waiting {
			if ch == '@' {
				break
			}
			if !doctrineIsWhiteSpace(ch) {
				waiting = false
			}
		}
		last++
	}
	return last
}

// doctrineType is a parsed type expression: its node type and, for a
// NameExpression, its name.
type doctrineType struct {
	kind string
	name string
}

// parseType ports parseType of doctrine.js: nil when the tag has no type
// in braces. It throws when the braces are not balanced or the type does
// not parse.
func (p *doctrineParser) parseType(title string, last int) *doctrineType {
	direct := false
	for p.index < last {
		ch := p.source[p.index]
		if doctrineIsWhiteSpace(ch) {
			p.advance()
		} else if ch == '{' {
			p.advance()
			break
		} else {
			direct = true
			break
		}
	}
	if direct {
		return nil
	}
	brace := 1
	var typ strings.Builder
	for p.index < last {
		ch := p.source[p.index]
		if doctrineIsLineTerminator(ch) {
			p.advance()
			continue
		}
		if ch == '}' {
			brace--
			if brace == 0 {
				p.advance()
				break
			}
		} else if ch == '{' {
			brace++
		}
		typ.WriteString(p.advance())
	}
	if brace != 0 {
		panic(doctrineThrow{"Braces are not balanced"})
	}
	if doctrineIsAllowedOptional(title) {
		return doctrineParseTypeExpression(typ.String(), true)
	}
	return doctrineParseTypeExpression(typ.String(), false)
}

// scanIdentifier ports scanIdentifier: "" (null) when the character at
// the index does not start an identifier or a number. Past the end of
// the source upstream reads .match of undefined and throws.
func (p *doctrineParser) scanIdentifier(last int) (string, bool) {
	ch := p.at(p.index)
	if !doctrineIsIdentifierStartES5(ch) && !doctrineIsDecimalDigit(ch) {
		if ch < 0 {
			panic(doctrineThrow{"Cannot read properties of undefined (reading 'match')"})
		}
		return "", false
	}
	identifier := p.advance()
	for p.index < last && doctrineIsIdentifierPartES5(p.at(p.index)) {
		identifier += p.advance()
	}
	return identifier, true
}

// jsConcat appends a scanned identifier as JavaScript's += does, which
// appends "null" for null.
func doctrineConcat(name, identifier string, ok bool) string {
	if !ok {
		return name + "null"
	}
	return name + identifier
}

func (p *doctrineParser) skipWhiteSpace(last int) {
	for p.index < last && (doctrineIsWhiteSpace(p.source[p.index]) || doctrineIsLineTerminator(p.source[p.index])) {
		p.advance()
	}
}

// parseName ports parseName without brackets, which only the sloppy
// option allows: false (null) when there is no name.
func (p *doctrineParser) parseName(last int, allowNestedParams bool) (string, bool) {
	p.skipWhiteSpace(last)
	if p.index >= last {
		return "", false
	}
	if p.at(p.index) == '[' {
		return "", false
	}
	id, ok := p.scanIdentifier(last)
	name := doctrineConcat("", id, ok)
	if allowNestedParams {
		if p.at(p.index) == ':' && (name == "module" || name == "external" || name == "event") {
			name += p.advance()
			id, ok := p.scanIdentifier(last)
			name = doctrineConcat(name, id, ok)
		}
		if p.at(p.index) == '[' && p.at(p.index+1) == ']' {
			name += p.advance()
			name += p.advance()
		}
		for {
			ch := p.at(p.index)
			if ch != '.' && ch != '/' && ch != '#' && ch != '-' && ch != '~' {
				break
			}
			name += p.advance()
			id, ok := p.scanIdentifier(last)
			name = doctrineConcat(name, id, ok)
		}
	}
	return name, true
}

func (p *doctrineParser) skipToTag() bool {
	for p.index < len(p.source) && p.source[p.index] != '@' {
		p.advance()
	}
	return p.index < len(p.source)
}

func (p *doctrineParser) scanTitle() string {
	p.advance()
	var title strings.Builder
	for p.index < len(p.source) {
		ch := p.source[p.index]
		if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9') {
			break
		}
		title.WriteString(p.advance())
	}
	return title.String()
}

func (p *doctrineParser) parseTag() *exportDocTag {
	if !p.skipToTag() {
		return nil
	}
	title := p.scanTitle()
	t := &doctrineTagParser{p: p, title: strings.ToLower(title), tag: exportDocTag{title: title}}
	tag := t.parse()
	for p.index < t.last {
		p.advance()
	}
	return tag
}

func doctrineIsParamTitle(title string) bool {
	return title == "param" || title == "argument" || title == "arg"
}

func doctrineIsReturnTitle(title string) bool {
	return title == "return" || title == "returns"
}

func doctrineIsProperty(title string) bool {
	return title == "property" || title == "prop"
}

func doctrineIsNameParameterRequired(title string) bool {
	return doctrineIsParamTitle(title) || doctrineIsProperty(title) ||
		title == "alias" || title == "this" || title == "mixes" || title == "requires"
}

func doctrineIsAllowedName(title string) bool {
	return doctrineIsNameParameterRequired(title) || title == "const" || title == "constant"
}

func doctrineIsAllowedNested(title string) bool {
	return doctrineIsProperty(title) || doctrineIsParamTitle(title)
}

func doctrineIsAllowedOptional(title string) bool {
	return doctrineIsProperty(title) || doctrineIsParamTitle(title)
}

func doctrineIsTypeParameterRequired(title string) bool {
	return doctrineIsParamTitle(title) || doctrineIsReturnTitle(title) ||
		title == "define" || title == "enum" || title == "implements" || title == "this" ||
		title == "type" || title == "typedef" || doctrineIsProperty(title)
}

func doctrineIsAllowedType(title string) bool {
	if doctrineIsTypeParameterRequired(title) {
		return true
	}
	switch title {
	case "throws", "const", "constant", "namespace", "member", "var", "module", "constructor",
		"class", "extends", "augments", "public", "private", "protected":
		return true
	}
	return false
}

// doctrineRules are the parse steps of the tags that doctrine knows; other
// tags have doctrineDefaultSequence.
var doctrineRules = map[string][]string{
	"access":      {"parseAccess"},
	"alias":       {"parseNamePath", "ensureEnd"},
	"augments":    {"parseType", "parseNamePathOptional", "ensureEnd"},
	"constructor": {"parseType", "parseNamePathOptional", "ensureEnd"},
	"class":       {"parseType", "parseNamePathOptional", "ensureEnd"},
	"extends":     {"parseType", "parseNamePathOptional", "ensureEnd"},
	"example":     {"parseCaption"},
	"deprecated":  {"parseDescription"},
	"global":      {"ensureEnd"},
	"inner":       {"ensureEnd"},
	"instance":    {"ensureEnd"},
	"kind":        {"parseKind"},
	"mixes":       {"parseNamePath", "ensureEnd"},
	"mixin":       {"parseNamePathOptional", "ensureEnd"},
	"member":      {"parseType", "parseNamePathOptional", "ensureEnd"},
	"method":      {"parseNamePathOptional", "ensureEnd"},
	"module":      {"parseType", "parseNamePathOptional", "ensureEnd"},
	"func":        {"parseNamePathOptional", "ensureEnd"},
	"function":    {"parseNamePathOptional", "ensureEnd"},
	"var":         {"parseType", "parseNamePathOptional", "ensureEnd"},
	"name":        {"parseNamePath", "ensureEnd"},
	"namespace":   {"parseType", "parseNamePathOptional", "ensureEnd"},
	"private":     {"parseType", "parseDescription"},
	"protected":   {"parseType", "parseDescription"},
	"public":      {"parseType", "parseDescription"},
	"readonly":    {"ensureEnd"},
	"requires":    {"parseNamePath", "ensureEnd"},
	"since":       {"parseDescription"},
	"static":      {"ensureEnd"},
	"summary":     {"parseDescription"},
	"this":        {"parseThis", "ensureEnd"},
	"todo":        {"parseDescription"},
	"typedef":     {"parseType", "parseNamePathOptional"},
	"variation":   {"parseVariation"},
	"version":     {"parseDescription"},
}

var doctrineDefaultSequence = []string{"parseType", "parseName", "parseDescription", "epilogue"}

var doctrineKinds = map[string]bool{
	"class": true, "constant": true, "event": true, "external": true, "file": true, "function": true,
	"member": true, "mixin": true, "module": true, "namespace": true, "typedef": true,
}

// doctrineTagParser ports TagParser. Its steps return false where
// upstream's addError returns the recoverable option, which is not set:
// the tag does not parse.
type doctrineTagParser struct {
	p     *doctrineParser
	title string
	tag   exportDocTag
	last  int
	typ   *doctrineType
	name  string
	// hasName reports that the name is set to a string.
	hasName bool
	// extraName is _extra.name: the type that parseName took as the name.
	extraName *doctrineType
}

func (t *doctrineTagParser) parse() *exportDocTag {
	if t.title == "" {
		return nil
	}
	t.last = t.p.seekContent()
	sequence, ok := doctrineRules[t.title]
	if !ok {
		sequence = doctrineDefaultSequence
	}
	for _, step := range sequence {
		if !t.step(step) {
			return nil
		}
	}
	return &t.tag
}

func (t *doctrineTagParser) step(name string) bool {
	switch name {
	case "parseType":
		return t.parseType()
	case "parseNamePath":
		return t.parseNamePath(false)
	case "parseNamePathOptional":
		return t.parseNamePath(true)
	case "parseName":
		return t.parseName()
	case "parseDescription":
		return t.parseDescription()
	case "parseCaption":
		t.tag.description = doctrineCaptionDescription(doctrineTrim(t.p.slice(t.p.index, t.last)))
		t.tag.hasDescription = true
		return true
	case "parseKind":
		return doctrineKinds[doctrineTrim(t.p.slice(t.p.index, t.last))]
	case "parseAccess":
		access := doctrineTrim(t.p.slice(t.p.index, t.last))
		return access == "private" || access == "protected" || access == "public"
	case "parseThis":
		return t.parseThis()
	case "parseVariation":
		return doctrineParseFloatPat.MatchString(doctrineTrim(t.p.slice(t.p.index, t.last)))
	case "ensureEnd":
		return doctrineTrim(t.p.slice(t.p.index, t.last)) == ""
	case "epilogue":
		description := t.tag.description
		if doctrineIsAllowedOptional(t.title) && t.typ == nil && t.tag.hasDescription && description != "" && strings.HasPrefix(description, "[") {
			return false
		}
		return true
	}
	return true
}

// doctrineCaptionDescription ports the description of parseCaption: the
// text after </caption> when the text has a caption.
func doctrineCaptionDescription(description string) string {
	start := strings.Index(description, "<caption>")
	end := strings.Index(description, "</caption>")
	if start >= 0 && end >= 0 {
		return doctrineTrim(description[end+len("</caption>"):])
	}
	return description
}

// parseType ports TagParser#parseType.
func (t *doctrineTagParser) parseType() (ok bool) {
	if doctrineIsTypeParameterRequired(t.title) {
		failed := false
		func() {
			defer func() {
				if r := recover(); r != nil {
					if _, isThrow := r.(doctrineThrow); !isThrow {
						panic(r)
					}
					t.typ = nil
					failed = true
				}
			}()
			t.typ = t.p.parseType(t.title, t.last)
		}()
		if failed {
			return false
		}
		if t.typ == nil && !doctrineIsParamTitle(t.title) && !doctrineIsReturnTitle(t.title) {
			return false
		}
	} else if doctrineIsAllowedType(t.title) {
		func() {
			defer func() {
				if r := recover(); r != nil {
					if _, isThrow := r.(doctrineThrow); !isThrow {
						panic(r)
					}
				}
			}()
			t.typ = t.p.parseType(t.title, t.last)
		}()
	}
	return true
}

func (t *doctrineTagParser) parseNamePath(optional bool) bool {
	name, ok := t.p.parseName(t.last, true)
	if !ok && !optional {
		return false
	}
	t.name, t.hasName = name, ok
	return true
}

// parseName ports TagParser#parseName.
func (t *doctrineTagParser) parseName() bool {
	if !doctrineIsAllowedName(t.title) {
		return true
	}
	t.name, t.hasName = t.p.parseName(t.last, doctrineIsAllowedNested(t.title))
	if t.hasName && t.name != "" {
		return true
	}
	if !doctrineIsNameParameterRequired(t.title) {
		return true
	}
	if doctrineIsParamTitle(t.title) && t.typ != nil && t.typ.name != "" {
		t.extraName = t.typ
		t.name, t.hasName = t.typ.name, true
		t.typ = nil
		return true
	}
	return false
}

func (t *doctrineTagParser) parseDescription() bool {
	description := doctrineTrim(t.p.slice(t.p.index, t.last))
	if description != "" {
		if doctrineDashPrefix.MatchString(description) {
			description = string([]rune(description)[2:])
		}
		t.tag.description = description
		t.tag.hasDescription = true
	}
	return true
}

// parseThis ports TagParser#parseThis. When the type does not parse,
// upstream reads the type of the null type and throws.
func (t *doctrineTagParser) parseThis() bool {
	value := doctrineTrim(t.p.slice(t.p.index, t.last))
	if value == "" || value[0] != '{' {
		return t.parseNamePath(false)
	}
	gotType := t.parseType()
	if t.typ == nil {
		panic(doctrineThrow{"Cannot read properties of null (reading 'type')"})
	}
	if gotType && t.typ.kind == "NameExpression" || t.typ.kind == "UnionType" {
		t.name, t.hasName = t.typ.name, true
		return true
	}
	return false
}

// TomDoc

var doctrineTomDocBlank = regexp.MustCompile(`^[\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]*$`)

var doctrineTomDocStatus = regexp.MustCompile(`^(Public|Internal|Deprecated):[\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]*([^\n\r\x{2028}\x{2029}]+)`)

// tomDocParse ports captureTomDoc of src/exportMap/doc.js: the status
// line of the comments up to the first blank comment.
func tomDocParse(comments []string) *exportDoc {
	var lines []string
	for _, c := range comments {
		if doctrineTomDocBlank.MatchString(c) {
			break
		}
		lines = append(lines, doctrineTrim(c))
	}
	m := doctrineTomDocStatus.FindStringSubmatch(strings.Join(lines, " "))
	if m == nil {
		return nil
	}
	return &exportDoc{
		description: m[2],
		tags:        []exportDocTag{{title: strings.ToLower(m[1]), description: m[2], hasDescription: true}},
	}
}
