package js

// regexRules are the rules that parse regular expressions (regexpp).
var regexRules = map[string]CreateFunc{
	"no-div-regex":                  noDivRegex,
	"no-control-regex":              noControlRegex,
	"no-empty-character-class":      noEmptyCharacterClass,
	"no-invalid-regexp":             noInvalidRegExp,
	"no-misleading-character-class": noMisleadingCharacterClass,
	"no-regex-spaces":               noRegexSpaces,
	"no-useless-backreference":      noUselessBackreference,
	"no-useless-escape":             noUselessEscape,
	"require-unicode-regexp":        requireUnicodeRegExp,
	"prefer-regex-literals":         preferRegexLiterals,
	"prefer-named-capture-group":    preferNamedCaptureGroup,
}
