package babel

import (
	"sort"
	"unicode/utf16"
)

//go:generate node generate/extract-babel-identifier-tables.js $HOME/.local/share/sf/node_modules/@salesforce/plugin-code-analyzer/node_modules identifier_tables_gen.go
//go:generate gofmt -w identifier_tables_gen.go

// The word lists of @babel/helper-validator-identifier, which are the same
// in both copies.
var (
	keywords = map[string]bool{
		"break": true, "case": true, "catch": true, "continue": true, "debugger": true, "default": true,
		"do": true, "else": true, "finally": true, "for": true, "function": true, "if": true,
		"return": true, "switch": true, "throw": true, "try": true, "var": true, "const": true,
		"while": true, "with": true, "new": true, "this": true, "super": true, "class": true,
		"extends": true, "export": true, "import": true, "null": true, "true": true, "false": true,
		"in": true, "instanceof": true, "typeof": true, "void": true, "delete": true,
	}
	strictReservedWords = map[string]bool{
		"implements": true, "interface": true, "let": true, "package": true, "private": true,
		"protected": true, "public": true, "static": true, "yield": true,
	}
)

// IsKeyword is isKeyword of @babel/helper-validator-identifier.
func IsKeyword(word string) bool {
	return keywords[word]
}

// IsStrictReservedWord is isStrictReservedWord of
// @babel/helper-validator-identifier.
func IsStrictReservedWord(word string, inModule bool) bool {
	return inModule && word == "await" || word == "enum" || strictReservedWords[word]
}

func inRanges(ranges [][2]int32, cp int) bool {
	i := sort.Search(len(ranges), func(i int) bool { return int(ranges[i][1]) >= cp })
	return i < len(ranges) && int(ranges[i][0]) <= cp
}

func (t *Types) identifierRanges() (start, part [][2]int32) {
	if t == Installed {
		return installedIdentifierStart, installedIdentifierPart
	}
	return bundledIdentifierStart, bundledIdentifierPart
}

// IsIdentifierStart is isIdentifierStart of this copy's
// @babel/helper-validator-identifier.
func (t *Types) IsIdentifierStart(cp int) bool {
	start, _ := t.identifierRanges()
	return inRanges(start, cp)
}

// IsIdentifierChar is isIdentifierChar of this copy's
// @babel/helper-validator-identifier.
func (t *Types) IsIdentifierChar(cp int) bool {
	_, part := t.identifierRanges()
	return inRanges(part, cp)
}

// IsIdentifierName is isIdentifierName of this copy's
// @babel/helper-validator-identifier, on the UTF-16 code units of name.
func (t *Types) IsIdentifierName(name string) bool {
	units := UTF16(name)
	first := true
	for i := 0; i < len(units); i++ {
		cp := int(units[i])
		if cp&0xfc00 == 0xd800 && i+1 < len(units) {
			i++
			trail := int(units[i])
			if trail&0xfc00 == 0xdc00 {
				cp = 0x10000 + (cp&0x3ff)<<10 + trail&0x3ff
			}
		}
		if first {
			first = false
			if !t.IsIdentifierStart(cp) {
				return false
			}
		} else if !t.IsIdentifierChar(cp) {
			return false
		}
	}
	return !first
}

// IsValidIdentifier is isValidIdentifier(name, reserved) of @babel/types.
func (t *Types) IsValidIdentifier(name string, reserved bool) bool {
	if reserved && (IsKeyword(name) || IsStrictReservedWord(name, true)) {
		return false
	}
	return t.IsIdentifierName(name)
}

// IsValidIdentifier is t.isValidIdentifier(name) of the copy of
// @babel/types that the compiler calls, with reserved words rejected.
func IsValidIdentifier(name string) bool {
	return Bundled.IsValidIdentifier(name, true)
}

// ToIdentifier is toIdentifier of @babel/types: name with every character
// that cannot be in an identifier removed and the character after it upper
// cased, prefixed with "_" if the result is not a valid identifier.
func (t *Types) ToIdentifier(input string) string {
	units := UTF16(input)
	// Iterate by code point, as for...of does, writing "-" for each code
	// point that is not an identifier character.
	var name []uint16
	for i := 0; i < len(units); i++ {
		cp := int(units[i])
		n := 1
		if utf16.IsSurrogate(rune(cp)) && cp < 0xdc00 && i+1 < len(units) && units[i+1] >= 0xdc00 && units[i+1] <= 0xdfff {
			cp = int(utf16.DecodeRune(rune(units[i]), rune(units[i+1])))
			n = 2
		}
		if t.IsIdentifierChar(cp) {
			name = append(name, units[i:i+n]...)
		} else {
			name = append(name, '-')
		}
		i += n - 1
	}
	// name.replace(/^[-0-9]+/, "")
	k := 0
	for k < len(name) && (name[k] == '-' || name[k] >= '0' && name[k] <= '9') {
		k++
	}
	name = name[k:]
	// name.replace(/[-\s]+(.)?/g, (match, c) => c ? c.toUpperCase() : ""):
	// name holds only identifier characters and "-" here, and no
	// identifier character is white space or a line terminator.
	var out []uint16
	for i := 0; i < len(name); {
		if name[i] != '-' {
			out = append(out, name[i])
			i++
			continue
		}
		for i < len(name) && name[i] == '-' {
			i++
		}
		if i < len(name) {
			out = append(out, upperCaseUnit(name[i])...)
			i++
		}
	}
	result := string(appendWTF8(nil, out))
	if !t.IsValidIdentifier(result, true) {
		result = "_" + result
	}
	return result
}

// upperCaseUnit is String.prototype.toUpperCase of one UTF-16 code unit.
func upperCaseUnit(u uint16) []uint16 {
	if up, ok := jsUpperCase[u]; ok {
		return UTF16(up)
	}
	return []uint16{u}
}
