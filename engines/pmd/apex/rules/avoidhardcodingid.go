package rules

import (
	"regexp"
	"unicode"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// avoidHardcodingID is AvoidHardcodingIdRule (category errorprone): a
// string literal that has the form of a Salesforce id of 15 characters,
// or of 18 characters with a valid checksum.
type avoidHardcodingID struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.errorprone.AvoidHardcodingIdRule",
		New:   func(Properties) (Rule, error) { return avoidHardcodingID{}, nil },
	})
}

// salesforceIDPattern is the rule's PATTERN. Java's "$" also matches before
// a line terminator at the end of the input, which the group before \z
// reproduces.
var salesforceIDPattern = regexp.MustCompile(`^[a-zA-Z0-9]{5}0[a-zA-Z0-9]{9}([a-zA-Z0-5]{3})?(?:\r\n|[\n\r\x{85}\x{2028}\x{2029}])?\z`)

const idChecksumChars = "ABCDEFGHIJKLMNOPQRSTUVWXYZ012345"

func (avoidHardcodingID) Apply(root *apex.Node, ctx *Context) {
	for _, n := range root.DescendantsCrossing("LiteralExpression") {
		if !n.BoolAttr("String") {
			continue
		}
		literal := n.Image()
		if !salesforceIDPattern.MatchString(literal) {
			continue
		}
		// An id of 18 characters is an id of 15 characters followed by a
		// checksum; without a valid checksum it is not an id.
		if utf16Len(literal) == 18 && !validIDChecksum(literal) {
			continue
		}
		ctx.AddViolation(n)
	}
}

// validIDChecksum is validateChecksum: each of the last three characters
// encodes which characters of a group of five are upper case.
func validIDChecksum(literal string) bool {
	for i := 0; i < 3; i++ {
		if literal[15+i] != idChecksum(literal[i*5:i*5+5]) {
			return false
		}
	}
	return true
}

func idChecksum(part string) byte {
	index := 0
	for i := 4; i >= 0; i-- {
		index <<= 1
		if unicode.IsUpper(rune(part[i])) {
			index |= 1
		}
	}
	return idChecksumChars[index]
}

// utf16Len returns the length of a string in UTF-16 code units, as
// String.length gives it.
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
