package babel

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// JSON writes a value of the AST (a *Node, an *Object, an array or a
// primitive) as JSON.stringify writes the same JavaScript value, with the
// keys of every object sorted by UTF-16 code units when sortKeys is set.
// Without sortKeys a node's keys are type, start, end, loc and then its
// properties in order.
//
// Strings hold JavaScript strings in WTF-8: a lone surrogate is the 3-byte
// encoding of its code point, which JSON writes as a \u escape, as
// JSON.stringify does.
func JSON(v any, sortKeys bool) string {
	var b strings.Builder
	writeJSON(&b, v, sortKeys)
	return b.String()
}

type jsonEntry struct {
	key   string
	value any
}

func writeJSON(b *strings.Builder, v any, sortKeys bool) {
	switch v := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		if v {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			b.WriteString("null")
		} else {
			b.WriteString(NumberToString(v))
		}
	case int:
		b.WriteString(strconv.Itoa(v))
	case string:
		writeJSONString(b, v)
	case *Node:
		if v == nil {
			b.WriteString("null")
			return
		}
		writeJSONObject(b, nodeEntries(v), sortKeys)
	case *Object:
		if v == nil {
			b.WriteString("null")
			return
		}
		entries := make([]jsonEntry, len(v.Props))
		for i, p := range v.Props {
			entries[i] = jsonEntry{p.Key, p.Value}
		}
		writeJSONObject(b, entries, sortKeys)
	case *SourceLocation:
		writeJSONObject(b, locEntries(v), sortKeys)
	case Position:
		entries := []jsonEntry{{"line", v.Line}, {"column", v.Column}}
		if v.HasIndex {
			entries = append(entries, jsonEntry{"index", v.Index})
		}
		writeJSONObject(b, entries, sortKeys)
	case []*Node:
		b.WriteByte('[')
		for i, c := range v {
			if i > 0 {
				b.WriteByte(',')
			}
			writeJSON(b, c, sortKeys)
		}
		b.WriteByte(']')
	case []any:
		b.WriteByte('[')
		for i, c := range v {
			if i > 0 {
				b.WriteByte(',')
			}
			writeJSON(b, c, sortKeys)
		}
		b.WriteByte(']')
	default:
		panic(fmt.Sprintf("babel.JSON: unsupported value %T", v))
	}
}

func nodeEntries(n *Node) []jsonEntry {
	entries := make([]jsonEntry, 0, len(n.Props)+4)
	entries = append(entries, jsonEntry{"type", n.Type})
	if n.HasOffsets {
		entries = append(entries, jsonEntry{"start", n.Start}, jsonEntry{"end", n.End})
	}
	if n.Loc != nil {
		entries = append(entries, jsonEntry{"loc", n.Loc})
	}
	for _, p := range n.Props {
		entries = append(entries, jsonEntry{p.Key, p.Value})
	}
	return entries
}

func locEntries(l *SourceLocation) []jsonEntry {
	entries := []jsonEntry{{"start", l.Start}, {"end", l.End}}
	if l.Filename != "" {
		entries = append(entries, jsonEntry{"filename", l.Filename})
	}
	if l.IdentifierName != "" {
		entries = append(entries, jsonEntry{"identifierName", l.IdentifierName})
	}
	return entries
}

func writeJSONObject(b *strings.Builder, entries []jsonEntry, sortKeys bool) {
	if sortKeys {
		sort.SliceStable(entries, func(i, j int) bool {
			return CompareUTF16(entries[i].key, entries[j].key) < 0
		})
	}
	b.WriteByte('{')
	for i, e := range entries {
		if i > 0 {
			b.WriteByte(',')
		}
		writeJSONString(b, e.key)
		b.WriteByte(':')
		writeJSON(b, e.value, sortKeys)
	}
	b.WriteByte('}')
}

func writeJSONString(b *strings.Builder, s string) {
	b.WriteByte('"')
	for i := 0; i < len(s); {
		c := s[i]
		if c < utf8.RuneSelf {
			switch c {
			case '"':
				b.WriteString(`\"`)
			case '\\':
				b.WriteString(`\\`)
			case '\b':
				b.WriteString(`\b`)
			case '\f':
				b.WriteString(`\f`)
			case '\n':
				b.WriteString(`\n`)
			case '\r':
				b.WriteString(`\r`)
			case '\t':
				b.WriteString(`\t`)
			default:
				if c < 0x20 {
					fmt.Fprintf(b, `\u%04x`, c)
				} else {
					b.WriteByte(c)
				}
			}
			i++
			continue
		}
		if u, ok := wtf8Surrogate(s[i:]); ok {
			fmt.Fprintf(b, `\u%04x`, u)
			i += 3
			continue
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		b.WriteString(s[i : i+size])
		i += size
	}
	b.WriteByte('"')
}

// wtf8Surrogate reports whether s starts with the WTF-8 encoding of a
// surrogate code point, and returns it.
func wtf8Surrogate(s string) (uint16, bool) {
	if len(s) >= 3 && s[0] == 0xED && s[1] >= 0xA0 && s[1] <= 0xBF && s[2] >= 0x80 && s[2] <= 0xBF {
		return 0xD000 | uint16(s[1]&0x3F)<<6 | uint16(s[2]&0x3F), true
	}
	return 0, false
}

// appendWTF8 appends a UTF-16 code unit sequence to b as WTF-8.
func appendWTF8(b []byte, units []uint16) []byte {
	for i := 0; i < len(units); i++ {
		u := units[i]
		if utf16.IsSurrogate(rune(u)) {
			if u < 0xDC00 && i+1 < len(units) && units[i+1] >= 0xDC00 && units[i+1] <= 0xDFFF {
				b = utf8.AppendRune(b, utf16.DecodeRune(rune(u), rune(units[i+1])))
				i++
				continue
			}
			b = append(b, 0xED, byte(0xA0|(u>>6)&0x1F), byte(0x80|u&0x3F))
			continue
		}
		b = utf8.AppendRune(b, rune(u))
	}
	return b
}

// UTF16 returns the UTF-16 code units of a WTF-8 string.
func UTF16(s string) []uint16 {
	units := make([]uint16, 0, len(s))
	for i := 0; i < len(s); {
		if u, ok := wtf8Surrogate(s[i:]); ok {
			units = append(units, u)
			i += 3
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r >= 0x10000 {
			r1, r2 := utf16.EncodeRune(r)
			units = append(units, uint16(r1), uint16(r2))
		} else {
			units = append(units, uint16(r))
		}
		i += size
	}
	return units
}

// UTF16Length returns the length of a WTF-8 string in UTF-16 code units, as
// JavaScript's String.prototype.length gives it.
func UTF16Length(s string) int {
	n := 0
	for i := 0; i < len(s); {
		if _, ok := wtf8Surrogate(s[i:]); ok {
			n++
			i += 3
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
		i += size
	}
	return n
}

// CompareUTF16 compares two strings by their UTF-16 code units, as
// JavaScript's < and Array.prototype.sort do.
func CompareUTF16(a, b string) int {
	if a == b {
		return 0
	}
	ua, ub := UTF16(a), UTF16(b)
	for i := 0; i < len(ua) && i < len(ub); i++ {
		if ua[i] != ub[i] {
			if ua[i] < ub[i] {
				return -1
			}
			return 1
		}
	}
	switch {
	case len(ua) < len(ub):
		return -1
	case len(ua) > len(ub):
		return 1
	}
	return 0
}

// NumberToString formats a number as JavaScript's Number.prototype.toString
// does.
func NumberToString(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	case f == 0:
		return "0"
	}
	sign := ""
	if f < 0 {
		sign = "-"
		f = -f
	}
	// The shortest digits that give f back, and the exponent n such that
	// f = 0.digits × 10^n.
	e := strconv.FormatFloat(f, 'e', -1, 64)
	mant, exp, _ := strings.Cut(e, "e")
	digits := strings.Replace(mant, ".", "", 1)
	x, _ := strconv.Atoi(exp)
	n := x + 1
	k := len(digits)
	var s string
	switch {
	case k <= n && n <= 21:
		s = digits + strings.Repeat("0", n-k)
	case 0 < n && n <= 21:
		s = digits[:n] + "." + digits[n:]
	case -6 < n && n <= 0:
		s = "0." + strings.Repeat("0", -n) + digits
	default:
		expSign := "+"
		if n-1 < 0 {
			expSign = "-"
		}
		ev := n - 1
		if ev < 0 {
			ev = -ev
		}
		if k == 1 {
			s = digits + "e" + expSign + strconv.Itoa(ev)
		} else {
			s = digits[:1] + "." + digits[1:] + "e" + expSign + strconv.Itoa(ev)
		}
	}
	return sign + s
}

// ParseJSON reads JSON written by JSON.stringify of a Babel AST. An object
// with a string type property becomes a *Node, with its start, end and loc
// properties in the node's fields; other objects become *Objects. Key order
// is kept. Arrays whose elements are all nodes or null become []*Node.
func ParseJSON(data string) (any, error) {
	p := &jsonParser{s: data}
	p.space()
	v, err := p.value()
	if err != nil {
		return nil, err
	}
	p.space()
	if p.i != len(p.s) {
		return nil, p.errorf("unexpected data after the value")
	}
	return v, nil
}

type jsonParser struct {
	s string
	i int
}

func (p *jsonParser) errorf(format string, args ...any) error {
	return fmt.Errorf("babel.ParseJSON: offset %d: %s", p.i, fmt.Sprintf(format, args...))
}

func (p *jsonParser) space() {
	for p.i < len(p.s) {
		switch p.s[p.i] {
		case ' ', '\t', '\n', '\r':
			p.i++
		default:
			return
		}
	}
}

func (p *jsonParser) value() (any, error) {
	if p.i >= len(p.s) {
		return nil, p.errorf("unexpected end")
	}
	switch c := p.s[p.i]; {
	case c == '{':
		return p.object()
	case c == '[':
		return p.array()
	case c == '"':
		return p.str()
	case c == 't' && strings.HasPrefix(p.s[p.i:], "true"):
		p.i += 4
		return true, nil
	case c == 'f' && strings.HasPrefix(p.s[p.i:], "false"):
		p.i += 5
		return false, nil
	case c == 'n' && strings.HasPrefix(p.s[p.i:], "null"):
		p.i += 4
		return nil, nil
	case c == '-' || c >= '0' && c <= '9':
		start := p.i
		for p.i < len(p.s) && strings.IndexByte("+-0123456789.eE", p.s[p.i]) >= 0 {
			p.i++
		}
		f, err := strconv.ParseFloat(p.s[start:p.i], 64)
		if err != nil {
			return nil, p.errorf("bad number %q", p.s[start:p.i])
		}
		return f, nil
	}
	return nil, p.errorf("unexpected character %q", p.s[p.i])
}

func (p *jsonParser) str() (string, error) {
	p.i++
	var b []byte
	start := p.i
	for {
		if p.i >= len(p.s) {
			return "", p.errorf("unterminated string")
		}
		c := p.s[p.i]
		if c == '"' {
			b = append(b, p.s[start:p.i]...)
			p.i++
			return string(b), nil
		}
		if c != '\\' {
			p.i++
			continue
		}
		b = append(b, p.s[start:p.i]...)
		p.i++
		if p.i >= len(p.s) {
			return "", p.errorf("unterminated escape")
		}
		e := p.s[p.i]
		p.i++
		switch e {
		case '"', '\\', '/':
			b = append(b, e)
		case 'b':
			b = append(b, '\b')
		case 'f':
			b = append(b, '\f')
		case 'n':
			b = append(b, '\n')
		case 'r':
			b = append(b, '\r')
		case 't':
			b = append(b, '\t')
		case 'u':
			var units []uint16
			p.i -= 2
			for p.i+6 <= len(p.s) && p.s[p.i] == '\\' && p.s[p.i+1] == 'u' {
				u, err := strconv.ParseUint(p.s[p.i+2:p.i+6], 16, 16)
				if err != nil {
					return "", p.errorf("bad \\u escape")
				}
				units = append(units, uint16(u))
				p.i += 6
			}
			b = appendWTF8(b, units)
		default:
			return "", p.errorf("bad escape \\%c", e)
		}
		start = p.i
	}
}

func (p *jsonParser) array() (any, error) {
	p.i++
	var values []any
	p.space()
	if p.i < len(p.s) && p.s[p.i] == ']' {
		p.i++
		return []*Node{}, nil
	}
	for {
		p.space()
		v, err := p.value()
		if err != nil {
			return nil, err
		}
		values = append(values, v)
		p.space()
		if p.i >= len(p.s) {
			return nil, p.errorf("unterminated array")
		}
		if p.s[p.i] == ',' {
			p.i++
			continue
		}
		if p.s[p.i] == ']' {
			p.i++
			break
		}
		return nil, p.errorf("expected , or ]")
	}
	nodes := make([]*Node, len(values))
	for i, v := range values {
		switch v := v.(type) {
		case nil:
		case *Node:
			nodes[i] = v
		default:
			return values, nil
		}
	}
	return nodes, nil
}

func (p *jsonParser) object() (any, error) {
	p.i++
	var props []Prop
	p.space()
	if p.i < len(p.s) && p.s[p.i] == '}' {
		p.i++
		return &Object{}, nil
	}
	for {
		p.space()
		if p.i >= len(p.s) || p.s[p.i] != '"' {
			return nil, p.errorf("expected a key")
		}
		key, err := p.str()
		if err != nil {
			return nil, err
		}
		p.space()
		if p.i >= len(p.s) || p.s[p.i] != ':' {
			return nil, p.errorf("expected :")
		}
		p.i++
		p.space()
		v, err := p.value()
		if err != nil {
			return nil, err
		}
		props = append(props, Prop{key, v})
		p.space()
		if p.i >= len(p.s) {
			return nil, p.errorf("unterminated object")
		}
		if p.s[p.i] == ',' {
			p.i++
			continue
		}
		if p.s[p.i] == '}' {
			p.i++
			break
		}
		return nil, p.errorf("expected , or }")
	}
	typ, isNode := "", false
	for _, prop := range props {
		if prop.Key == "type" {
			typ, isNode = prop.Value.(string)
		}
	}
	if !isNode {
		return &Object{Props: props}, nil
	}
	n := &Node{Type: typ}
	for _, prop := range props {
		switch prop.Key {
		case "type":
		case "start":
			if f, ok := prop.Value.(float64); ok {
				n.Start, n.HasOffsets = int(f), true
				continue
			}
			n.Props = append(n.Props, prop)
		case "end":
			if f, ok := prop.Value.(float64); ok {
				n.End = int(f)
				continue
			}
			n.Props = append(n.Props, prop)
		case "loc":
			if o, ok := prop.Value.(*Object); ok {
				n.Loc = objectToLoc(o)
				continue
			}
			n.Props = append(n.Props, prop)
		default:
			n.Props = append(n.Props, prop)
		}
	}
	return n, nil
}

func objectToLoc(o *Object) *SourceLocation {
	l := &SourceLocation{}
	pos := func(v any) Position {
		po, _ := v.(*Object)
		var p Position
		if line, ok := po.Get("line"); ok {
			p.Line = int(line.(float64))
		}
		if col, ok := po.Get("column"); ok {
			p.Column = int(col.(float64))
		}
		if idx, ok := po.Get("index"); ok {
			p.Index, p.HasIndex = int(idx.(float64)), true
		}
		return p
	}
	for _, p := range o.Props {
		switch p.Key {
		case "start":
			l.Start = pos(p.Value)
		case "end":
			l.End = pos(p.Value)
		case "filename":
			l.Filename, _ = p.Value.(string)
		case "identifierName":
			l.IdentifierName, _ = p.Value.(string)
		}
	}
	return l
}
