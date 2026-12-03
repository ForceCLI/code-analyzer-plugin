package html

// The Data, TagOpen, EndTagOpen, MarkupDeclarationOpen and
// MarkupProcessingOpen states of jsoup 1.23.2's tokenizer
// (org/jsoup/parser/TokeniserState.java) with its XML syntax; see the
// license notice in scan.go.

import "strings"

type tokKind int

const (
	tkStart tokKind = iota
	tkEnd
	tkText
	tkRawText
	tkComment
	tkCData
	tkDoctype
	tkDecl
)

// token is a token jsoup's tokenizer emits, with its source extent.
type token struct {
	kind       tokKind
	start, end int
	tag        tagToken
	// text is the decoded text of a text token, the content of a raw text
	// token, the data of a comment and the text of a CDATA section.
	text    string
	doctype doctypeToken
	// closesRaw marks the end tag that ends the content of a script or
	// style element.
	closesRaw bool
}

// rawTextElements are the elements whose content the port reads as text
// (HTML's raw text elements that occur in the files the engine analyzes);
// jsoup's XML parser reads it as markup.
var rawTextElements = []string{"script", "style"}

func isRawTextElement(name string) bool {
	for _, n := range rawTextElements {
		if strings.EqualFold(name, n) {
			return true
		}
	}
	return false
}

func isASCIIAlpha(c uint16) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// tokenize reads the text as jsoup's tokenizer does with the XML parser.
// With rawText, the content of script and style elements is one text
// token up to the end tag of the element (an end tag of the same name in
// any case followed by white space, "/" or ">"), as HTML reads it.
func tokenize(src []uint16, rawText bool) []token {
	var out []token
	n := len(src)
	// The pending text: jsoup emits the characters read since the last
	// token as one text token, also across constructs that emit nothing
	// (such as "</>"). Each segment is decoded on its own.
	textStart := -1
	textEnd := 0
	var text strings.Builder
	addText := func(a, b int) {
		if a >= b {
			return
		}
		if textStart < 0 {
			textStart = a
		}
		text.WriteString(decodeText(src[a:b]))
		textEnd = b
	}
	flush := func() {
		if textStart >= 0 {
			out = append(out, token{kind: tkText, start: textStart, end: textEnd, text: text.String()})
		}
		textStart = -1
		text.Reset()
	}
	emit := func(t token) {
		flush()
		out = append(out, t)
	}
	pos := 0
	for pos < n {
		// Data: the characters up to the next "<".
		k := pos
		for k < n && src[k] != '<' {
			k++
		}
		if k > pos {
			// Character references are decoded per segment, and a
			// reference does not extend past the "<".
			addText(pos, k)
		}
		if k >= n {
			break
		}
		// TagOpen
		if k+1 >= n {
			addText(k, n)
			break
		}
		switch d := src[k+1]; {
		case d == '!':
			pos = markupDeclarationOpen(src, k, emit)
		case d == '/':
			// EndTagOpen
			switch {
			case k+2 >= n:
				addText(k, n)
				pos = n
			case isASCIIAlpha(src[k+2]):
				t := scanTag(src, k+2, endTag)
				if !t.complete {
					pos = n
					break
				}
				emit(token{kind: tkEnd, start: k, end: t.end, tag: t})
				pos = t.end
			case src[k+2] == '>':
				pos = k + 3
			default:
				c := scanBogusComment(src, k+2, "/")
				emit(token{kind: tkComment, start: k, end: c.end, text: c.data})
				pos = c.end
			}
		case d == '?':
			// MarkupProcessingOpen
			if k+2 < n && isASCIIAlpha(src[k+2]) {
				t := scanTag(src, k+2, xmlDecl)
				if !t.complete {
					pos = n
					break
				}
				emit(token{kind: tkDecl, start: k, end: t.end, tag: t})
				pos = t.end
			} else {
				c := scanBogusComment(src, k+2, "?")
				emit(token{kind: tkComment, start: k, end: c.end, text: c.data})
				pos = c.end
			}
		case isASCIIAlpha(d):
			t := scanTag(src, k+1, startTag)
			if !t.complete {
				pos = n
				break
			}
			emit(token{kind: tkStart, start: k, end: t.end, tag: t})
			pos = t.end
			if rawText && !t.selfClosing && isRawTextElement(t.name) {
				closeAt := findRawTextEnd(src, pos, t.name)
				if closeAt > pos {
					emit(token{kind: tkRawText, start: pos, end: closeAt, text: str(src[pos:closeAt])})
				}
				if closeAt < n {
					et := scanTag(src, closeAt+2, endTag)
					if !et.complete {
						pos = n
						break
					}
					emit(token{kind: tkEnd, start: closeAt, end: et.end, tag: et, closesRaw: true})
					pos = et.end
				} else {
					pos = n
				}
			}
		default:
			addText(k, k+1)
			pos = k + 1
		}
	}
	flush()
	return out
}

// markupDeclarationOpen reads what starts with "<!" at k: a comment, a
// document type, a CDATA section, an XML declaration (<!NAME ...>, which
// jsoup's XML syntax reads as a declaration) or a bogus comment. It
// returns the offset after it.
func markupDeclarationOpen(src []uint16, k int, emit func(token)) int {
	r := &reader{src: src, pos: k + 2}
	switch {
	case r.matchConsume("--"):
		c := scanComment(src, r.pos)
		emit(token{kind: tkComment, start: k, end: c.end, text: c.data})
		return c.end
	case r.matchConsumeIgnoreCase("DOCTYPE"):
		d := scanDoctype(src, r.pos)
		emit(token{kind: tkDoctype, start: k, end: d.end, doctype: d})
		return d.end
	case r.matchConsume("[CDATA["):
		text, end := scanCData(src, r.pos)
		emit(token{kind: tkCData, start: k, end: end, text: text})
		return end
	case r.matchesASCIIAlpha():
		t := scanTag(src, r.pos, xmlDecl)
		if !t.complete {
			return len(src)
		}
		emit(token{kind: tkDecl, start: k, end: t.end, tag: t})
		return t.end
	}
	c := scanBogusComment(src, r.pos, "")
	emit(token{kind: tkComment, start: k, end: c.end, text: c.data})
	return c.end
}

// findRawTextEnd returns the offset of the end tag that ends the content
// of the raw text element name, which starts at pos, or the length of the
// text when there is none.
func findRawTextEnd(src []uint16, pos int, name string) int {
	r := &reader{src: src}
	for i := pos; i+2+len(name) <= len(src); i++ {
		if src[i] != '<' || src[i+1] != '/' {
			continue
		}
		r.pos = i + 2
		if !r.matchesIgnoreCase(name) {
			continue
		}
		j := i + 2 + len(name)
		if j == len(src) {
			continue
		}
		if c := int(src[j]); isTagWhitespace(c) || c == '/' || c == '>' {
			return i
		}
	}
	return len(src)
}
