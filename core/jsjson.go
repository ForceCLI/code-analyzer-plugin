package core

import (
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// jsonStringify writes value as JavaScript's JSON.stringify(value, undefined,
// indent) does.  Objects are *engineapi.ConfigObject so that keys keep their
// order.  Supported values are nil, string, bool, float64, the Go integer
// types, []any, []string, []*engineapi.ConfigObject, jsonArray and
// *engineapi.ConfigObject.
func jsonStringify(value any, indent string) string {
	var b strings.Builder
	writeJSONValue(&b, value, indent, "")
	return b.String()
}

// jsonWriter is what JSON text is written to: a *strings.Builder, or a
// *bufio.Writer that writes it to a file as it is produced.
type jsonWriter interface {
	io.Writer
	io.StringWriter
	io.ByteWriter
	WriteRune(r rune) (int, error)
}

func writeJSONValue(b jsonWriter, value any, indent, currentIndent string) {
	switch v := value.(type) {
	case nil:
		b.WriteString("null")
	case string:
		writeJSONString(b, v)
	case bool:
		if v {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	case float64:
		b.WriteString(engineapi.JSONNumber(v))
	case float32:
		b.WriteString(engineapi.JSONNumber(float64(v)))
	case int:
		b.WriteString(engineapi.JSONNumber(float64(v)))
	case int64:
		b.WriteString(engineapi.JSONNumber(float64(v)))
	case engineapi.SeverityLevel:
		b.WriteString(engineapi.JSONNumber(float64(v)))
	case engineapi.LogLevel:
		b.WriteString(engineapi.JSONNumber(float64(v)))
	case []string:
		elements := make([]any, len(v))
		for i, s := range v {
			elements[i] = s
		}
		writeJSONArray(b, elements, indent, currentIndent)
	case []*engineapi.ConfigObject:
		elements := make([]any, len(v))
		for i, o := range v {
			elements[i] = o
		}
		writeJSONArray(b, elements, indent, currentIndent)
	case []any:
		writeJSONArray(b, v, indent, currentIndent)
	case jsonArray:
		writeJSONElements(b, v.length, v.element, indent, currentIndent)
	case *engineapi.ConfigObject:
		writeJSONObject(b, v, indent, currentIndent)
	default:
		panic(fmt.Sprintf("jsonStringify: unsupported type %T", value))
	}
}

// jsonArray is an array whose elements are computed as they are written,
// so that the elements of a large array are not all held at once.
type jsonArray struct {
	length  int
	element func(i int) any
}

func writeJSONArray(b jsonWriter, elements []any, indent, currentIndent string) {
	writeJSONElements(b, len(elements), func(i int) any { return elements[i] }, indent, currentIndent)
}

func writeJSONElements(b jsonWriter, length int, element func(i int) any, indent, currentIndent string) {
	if length == 0 {
		b.WriteString("[]")
		return
	}
	innerIndent := currentIndent + indent
	b.WriteByte('[')
	for i := range length {
		if i > 0 {
			b.WriteByte(',')
		}
		if indent != "" {
			b.WriteByte('\n')
			b.WriteString(innerIndent)
		}
		writeJSONValue(b, element(i), indent, innerIndent)
	}
	if indent != "" {
		b.WriteByte('\n')
		b.WriteString(currentIndent)
	}
	b.WriteByte(']')
}

func writeJSONObject(b jsonWriter, object *engineapi.ConfigObject, indent, currentIndent string) {
	if object == nil {
		b.WriteString("null")
		return
	}
	keys := object.Keys()
	if len(keys) == 0 {
		b.WriteString("{}")
		return
	}
	innerIndent := currentIndent + indent
	b.WriteByte('{')
	for i, key := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		if indent != "" {
			b.WriteByte('\n')
			b.WriteString(innerIndent)
		}
		writeJSONString(b, key)
		b.WriteByte(':')
		if indent != "" {
			b.WriteByte(' ')
		}
		value, _ := object.Get(key)
		writeJSONValue(b, value, indent, innerIndent)
	}
	if indent != "" {
		b.WriteByte('\n')
		b.WriteString(currentIndent)
	}
	b.WriteByte('}')
}

// writeJSONString quotes s as JSON.stringify does: only the quote, the
// backslash and control characters are escaped.  Invalid UTF-8 is written as
// U+FFFD, the character a JavaScript string decoded from the same bytes
// holds.
func writeJSONString(b jsonWriter, s string) {
	b.WriteByte('"')
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		switch r {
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
			if r < 0x20 {
				fmt.Fprintf(b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
}

// encodeURI escapes s as JavaScript's encodeURI does.
func encodeURI(s string) string {
	const unescaped = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789;,/?:@&=+$-_.!~*'()#"
	var b strings.Builder
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r < utf8.RuneSelf && strings.IndexByte(unescaped, byte(r)) >= 0 {
			b.WriteByte(byte(r))
			i += size
			continue
		}
		var encoded [utf8.UTFMax]byte
		n := utf8.EncodeRune(encoded[:], r)
		for _, c := range encoded[:n] {
			fmt.Fprintf(&b, "%%%02X", c)
		}
		i += size
	}
	return b.String()
}

// stringsToAny converts a string slice to the []any form jsonStringify and
// ConfigObject values use.
func stringsToAny(values []string) []any {
	result := make([]any, len(values))
	for i, v := range values {
		result[i] = v
	}
	return result
}
