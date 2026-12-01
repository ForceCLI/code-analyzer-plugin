package reactcompiler

import (
	"unicode/utf16"
	"unicode/utf8"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"
)

// This file holds the types and helpers that the files of the port of
// HIR/BuildHIR.ts share.

// LoweredMemberExpression is the result of lowerMemberExpression: the
// lowered object, the property, and the load instruction value.
// PropertyPlace is set for a computed property (a Place upstream);
// otherwise Property is the string or number literal, or for an
// unsupported property the text of the property node (a string upstream).
type LoweredMemberExpression struct {
	Object        *Place
	PropertyPlace *Place
	Property      PropertyLiteral
	Value         InstructionValue
}

// CopyPlace is {...place}: a new Place with the same fields.
func CopyPlace(place *Place) *Place {
	c := *place
	return &c
}

// nodeText is path.toString() for the nodes whose code the compiler puts
// in messages or names: the source text of the node. Babel prints the node
// with @babel/generator; for the nodes where the compiler uses it
// (identifiers, private names and member expressions written without
// comments or extra spaces) that is the source text.
func nodeText(env *Environment, node *babel.Node) string {
	if env.Code == nil || !node.HasOffsets {
		return ""
	}
	units := babel.UTF16(*env.Code)
	if node.Start < 0 || node.End > len(units) || node.Start > node.End {
		return ""
	}
	return utf16ToString(units[node.Start:node.End])
}

// utf16ToString converts UTF-16 code units to a string, writing a lone
// surrogate as WTF-8 as package babel does.
func utf16ToString(units []uint16) string {
	var b []byte
	for i := 0; i < len(units); i++ {
		u := units[i]
		if u >= 0xD800 && u <= 0xDBFF && i+1 < len(units) && units[i+1] >= 0xDC00 && units[i+1] <= 0xDFFF {
			b = utf8.AppendRune(b, utf16.DecodeRune(rune(u), rune(units[i+1])))
			i++
			continue
		}
		if u >= 0xD800 && u <= 0xDFFF {
			b = append(b, 0xED, byte(0xA0|(u>>6)&0x1F), byte(0x80|u&0x3F))
			continue
		}
		b = utf8.AppendRune(b, rune(u))
	}
	return string(b)
}
