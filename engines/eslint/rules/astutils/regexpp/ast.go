// Package regexpp is a port of @eslint-community/regexpp 4.12.2, the
// regular expression parser and validator that ESLint's rules use. It
// parses the pattern of a regular expression into regexpp's AST, validates
// patterns and flags with regexpp's error messages, and visits the AST.
//
// Patterns are Go strings. Lone surrogates, which JavaScript strings can
// hold, are read from and written to WTF-8 (the UTF-8 form of the
// surrogate code point), as skyfire writes them. All offsets (Start, End,
// error indexes) count UTF-16 code units of the pattern, as in JavaScript.
package regexpp

import "math"

// LatestEcmaVersion is the latest ECMAScript version regexpp supports.
const LatestEcmaVersion = 2025

// Infinity is the Max of an unbounded quantifier.
var Infinity = math.Inf(1)

// Node types.
const (
	TypeAlternative              = "Alternative"
	TypeAssertion                = "Assertion"
	TypeBackreference            = "Backreference"
	TypeCapturingGroup           = "CapturingGroup"
	TypeCharacter                = "Character"
	TypeCharacterClass           = "CharacterClass"
	TypeCharacterClassRange      = "CharacterClassRange"
	TypeCharacterSet             = "CharacterSet"
	TypeClassIntersection        = "ClassIntersection"
	TypeClassStringDisjunction   = "ClassStringDisjunction"
	TypeClassSubtraction         = "ClassSubtraction"
	TypeExpressionCharacterClass = "ExpressionCharacterClass"
	TypeFlags                    = "Flags"
	TypeGroup                    = "Group"
	TypeModifierFlags            = "ModifierFlags"
	TypeModifiers                = "Modifiers"
	TypePattern                  = "Pattern"
	TypeQuantifier               = "Quantifier"
	TypeRegExpLiteral            = "RegExpLiteral"
	TypeStringAlternative        = "StringAlternative"
)

// Flags are the flags of a regular expression, or the ignoreCase,
// multiline and dotAll flags of a modifier.
type Flags struct {
	Global, IgnoreCase, Multiline, Unicode, Sticky, DotAll, HasIndices, UnicodeSets bool
}

// Node is a node of regexpp's AST. One struct holds the properties of all
// node types; each type uses the fields named in its comment.
type Node struct {
	Type   string
	Parent *Node
	Start  int
	End    int
	Raw    string

	// Alternatives of Pattern, CapturingGroup, Group, lookaround
	// Assertion and ClassStringDisjunction.
	Alternatives []*Node
	// Elements of Alternative, CharacterClass and StringAlternative.
	Elements []*Node

	// Value is the code point of a Character.
	Value int

	// Kind of an Assertion ("start", "end", "word", "lookahead",
	// "lookbehind") or a CharacterSet ("any", "digit", "space", "word",
	// "property").
	Kind string
	// Negate of a word boundary or lookaround Assertion, an escape or
	// property CharacterSet, a CharacterClass and an
	// ExpressionCharacterClass.
	Negate bool
	// Key, PropertyValue (nil for null) and Strings of a property
	// CharacterSet.
	Key           string
	PropertyValue *string
	Strings       bool

	// Min, Max, Greedy and Element of a Quantifier.
	Min, Max float64
	Greedy   bool
	Element  *Node

	// Name of a CapturingGroup (nil for an unnamed group) and the
	// Backreferences that resolve to it.
	Name       *string
	References []*Node

	// RefNumber (for \1) or RefName (for \k<name>) of a Backreference;
	// RefIsName tells which. Resolved holds the group, or the groups when
	// Ambiguous.
	RefNumber int
	RefName   string
	RefIsName bool
	Ambiguous bool
	Resolved  []*Node

	// UnicodeSets of a CharacterClass.
	UnicodeSets bool

	// RangeMin and RangeMax are the Characters of a CharacterClassRange.
	RangeMin, RangeMax *Node

	// Expression of an ExpressionCharacterClass: a ClassIntersection or
	// ClassSubtraction.
	Expression *Node
	// Left and Right of a ClassIntersection or ClassSubtraction.
	Left, Right *Node

	// Modifiers of a Group, or nil.
	Modifiers *Node
	// Add and Remove (nil when absent) of Modifiers.
	Add, Remove *Node

	// Flags of a Flags or ModifierFlags node.
	Flags Flags

	// Pattern and FlagsNode of a RegExpLiteral.
	Pattern   *Node
	FlagsNode *Node
}

// IsLookaround reports whether node is a lookahead or lookbehind
// assertion.
func (n *Node) IsLookaround() bool {
	return n.Type == TypeAssertion && (n.Kind == "lookahead" || n.Kind == "lookbehind")
}
