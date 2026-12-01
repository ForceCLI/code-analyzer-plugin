package jsxa11y

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
)

// The type bits of languageSubtags, in the order of the priorities of
// language-tags' order check (language 4 to variant 8).
const (
	subtagLanguage uint16 = 1 << iota
	subtagExtlang
	subtagScript
	subtagRegion
	subtagVariant
)

// subtagDeprecatedShift is the shift from a type bit of languageSubtags
// to the bit that marks the record of that type deprecated.
const subtagDeprecatedShift = 8

type languageSubtag struct {
	code string
	typ  uint16
}

func (s languageSubtag) deprecated() bool {
	return languageSubtags[s.code]&(s.typ<<subtagDeprecatedShift) != 0
}

// languageTagSubtags ports Tag.prototype.subtags of language-tags 1.0.9
// for a tag that is not grandfathered or redundant.
func languageTagSubtags(tag string) []languageSubtag {
	var subtags []languageSubtag
	for i, code := range strings.Split(tag, "-") {
		if jsvalue.UTF16Len(code) < 2 {
			break
		}
		types, ok := languageSubtags[code]
		if !ok {
			continue
		}
		if i == 0 && types&subtagLanguage != 0 {
			subtags = append(subtags, languageSubtag{code, subtagLanguage})
			continue
		}
		var typ uint16
		switch jsvalue.UTF16Len(code) {
		case 2:
			typ = firstType(types, subtagRegion, subtagLanguage)
		case 3:
			typ = firstType(types, subtagRegion, subtagExtlang, subtagLanguage)
		case 4:
			typ = firstType(types, subtagVariant, subtagScript)
		default:
			typ = firstType(types, subtagVariant)
		}
		if typ != 0 {
			subtags = append(subtags, languageSubtag{code, typ})
		}
	}
	return subtags
}

func firstType(types uint16, candidates ...uint16) uint16 {
	for _, c := range candidates {
		if types&c != 0 {
			return c
		}
	}
	return 0
}

// languageTagValid ports tags.check of language-tags 1.0.9: the tag,
// trimmed and lowercase, has none of the errors of Tag.prototype.errors.
// The registry index is looked up as a map; upstream looks it up as a
// JavaScript object, which also finds the names of Object.prototype
// (PORT_NOTES.md, Upstream Rule Bugs the Port Does Not Reproduce).
func languageTagValid(value string) bool {
	tag := jsToLowerCase(jsvalue.Trim(value))
	if deprecated, ok := languageTags[tag]; ok {
		return !deprecated
	}
	codes := strings.Split(tag, "-")
	for i, code := range codes {
		if jsvalue.UTF16Len(code) < 2 {
			for _, c := range codes[i:] {
				if jsvalue.UTF16Len(c) > 8 {
					return false
				}
			}
			break
		}
		if _, ok := languageSubtags[code]; !ok {
			return false
		}
	}
	subtags := languageTagSubtags(tag)
	if len(subtags) == 0 || subtags[0].typ != subtagLanguage {
		return false
	}
	found := map[uint16]int{}
	for _, subtag := range subtags {
		if subtag.deprecated() {
			return false
		}
		found[subtag.typ]++
		switch subtag.typ {
		case subtagLanguage, subtagRegion, subtagExtlang:
			if found[subtag.typ] > 1 {
				return false
			}
		case subtagScript:
			if found[subtag.typ] > 1 {
				return false
			}
			if script, ok := languageSuppressScripts[subtags[0].code]; ok && script == subtag.code {
				return false
			}
		case subtagVariant:
			// A second variant is reported when it equals one of the
			// variants found so far, itself included, so any second
			// variant is an error.
			if found[subtag.typ] > 1 {
				return false
			}
		}
	}
	for i := 0; i+1 < len(subtags); i++ {
		if subtags[i].typ > subtags[i+1].typ {
			return false
		}
	}
	return true
}
