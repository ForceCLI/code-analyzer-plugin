package js

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils/regexpp"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// iterateCharacterSequence splits the elements of a character class into
// sequences of adjacent characters.
func iterateCharacterSequence(nodes []*regexpp.Node) [][]*regexpp.Node {
	var result [][]*regexpp.Node
	var seq []*regexpp.Node
	for _, node := range nodes {
		switch node.Type {
		case regexpp.TypeCharacter:
			seq = append(seq, node)
		case regexpp.TypeCharacterClassRange:
			seq = append(seq, node.RangeMin)
			result = append(result, seq)
			seq = []*regexpp.Node{node.RangeMax}
		case regexpp.TypeCharacterSet, regexpp.TypeCharacterClass, regexpp.TypeClassStringDisjunction, regexpp.TypeExpressionCharacterClass:
			if len(seq) > 0 {
				result = append(result, seq)
				seq = nil
			}
		}
	}
	if len(seq) > 0 {
		result = append(result, seq)
	}
	return result
}

var unicodeCodePointEscape = regexp.MustCompile(`(?i)^\\u\{[0-9a-f]+\}$`)

func isUnicodeCodePointEscape(char *regexpp.Node) bool {
	return unicodeCodePointEscape.MatchString(char.Raw)
}

// misleadingKinds are the kinds of character sequences, in the order of
// findCharacterSequences.
var misleadingKinds = []string{"surrogatePairWithoutUFlag", "surrogatePair", "combiningClass", "emojiModifier", "regionalIndicatorSymbol", "zwj"}

// findCharacterSequences returns the sequences of a kind in chars, whose
// nil entries are acceptable escapes.
func findCharacterSequences(kind string, chars, unfilteredChars []*regexpp.Node) [][]*regexpp.Node {
	var result [][]*regexpp.Node
	pairs := func(match func(previous, char *regexpp.Node) bool, previousOf func(int) *regexpp.Node) {
		for index, char := range chars {
			previous := previousOf(index)
			if previous != nil && char != nil && match(previous, char) {
				result = append(result, []*regexpp.Node{previous, char})
			}
		}
	}
	previousChar := func(index int) *regexpp.Node {
		if index == 0 {
			return nil
		}
		return chars[index-1]
	}
	switch kind {
	case "surrogatePairWithoutUFlag":
		pairs(func(previous, char *regexpp.Node) bool {
			return astutils.IsSurrogatePair(previous.Value, char.Value) && !isUnicodeCodePointEscape(previous) && !isUnicodeCodePointEscape(char)
		}, previousChar)
	case "surrogatePair":
		pairs(func(previous, char *regexpp.Node) bool {
			return astutils.IsSurrogatePair(previous.Value, char.Value) && (isUnicodeCodePointEscape(previous) || isUnicodeCodePointEscape(char))
		}, previousChar)
	case "combiningClass":
		// With allowEscape, the base character counts even when it is
		// escaped.
		pairs(func(previous, char *regexpp.Node) bool {
			return astutils.IsCombiningCharacter(char.Value) && !astutils.IsCombiningCharacter(previous.Value)
		}, func(index int) *regexpp.Node {
			if index == 0 {
				return nil
			}
			return unfilteredChars[index-1]
		})
	case "emojiModifier":
		pairs(func(previous, char *regexpp.Node) bool {
			return astutils.IsEmojiModifier(char.Value) && !astutils.IsEmojiModifier(previous.Value)
		}, previousChar)
	case "regionalIndicatorSymbol":
		pairs(func(previous, char *regexpp.Node) bool {
			return astutils.IsRegionalIndicatorSymbol(char.Value) && astutils.IsRegionalIndicatorSymbol(previous.Value)
		}, previousChar)
	case "zwj":
		var sequence []*regexpp.Node
		for index, char := range chars {
			previous := previousChar(index)
			var next *regexpp.Node
			if index+1 < len(chars) {
				next = chars[index+1]
			}
			if previous != nil && char != nil && next != nil && char.Value == 0x200d && previous.Value != 0x200d && next.Value != 0x200d {
				if sequence != nil && sequence[len(sequence)-1] == previous {
					sequence = append(sequence, char, next)
					continue
				}
				if sequence != nil {
					result = append(result, sequence)
				}
				sequence = append([]*regexpp.Node(nil), chars[index-1:index+2]...)
			}
		}
		if sequence != nil {
			result = append(result, sequence)
		}
	}
	return result
}

// checkForAcceptableEscape reports whether a character written as
// charSource is an escape other than a backslash before the character
// itself.
func checkForAcceptableEscape(char *regexpp.Node, charSource string) bool {
	if !strings.HasPrefix(charSource, "\\") {
		return false
	}
	// Backslashes followed by one code point are acceptable unless the
	// code point is the character itself.
	rest := strings.TrimLeft(charSource, "\\")
	if units := regexpp.ToUTF16(rest); len(units) == 1 || (len(units) == 2 && astutils.IsSurrogatePair(int(units[0]), int(units[1]))) {
		return rest != regexpp.FromCodePoint(char.Value)
	}
	return true
}

func checkForAcceptableEscapeInString(char *regexpp.Node, nodeSource []uint16, codeUnits []astutils.CodeUnit) bool {
	start := codeUnits[char.Start].Start
	end := codeUnits[char.End-1].End
	return checkForAcceptableEscape(char, regexpp.FromUTF16(nodeSource[start:end]))
}

// noMisleadingCharacterClass ports no-misleading-character-class.
func noMisleadingCharacterClass(ctx *linter.RuleContext) linter.Listeners {
	allowEscape, _ := ctx.ObjectOption(0)["allowEscape"].(bool)
	sc := ctx.SourceCode
	parser := regexpp.NewParser(regexpp.Options{})
	checkedPatternNodes := map[ast.Node]bool{}
	ecmaVersion := linter.LatestEcmaVersion
	if ctx.LanguageOptions != nil {
		ecmaVersion = ctx.LanguageOptions.EcmaVersion
	}

	verify := func(node ast.Node, pattern, flags string, unicodeFixer func(*linter.RuleFixer) []linter.Fix) {
		patternNode, err := parser.ParsePattern(pattern, &regexpp.PatternFlags{Unicode: strings.Contains(flags, "u"), UnicodeSets: strings.Contains(flags, "v")})
		if err != nil {
			return
		}
		lit, isLiteral := node.(*ast.Literal)
		var codeUnits []astutils.CodeUnit
		var nodeSource []uint16
		stringLiteralUnits := func() []astutils.CodeUnit {
			if codeUnits == nil {
				nodeSource = regexpp.ToUTF16(lit.Raw)
				codeUnits = astutils.ParseStringLiteral(nodeSource)
			}
			return codeUnits
		}
		templateUnits := func() []astutils.CodeUnit {
			if codeUnits == nil {
				nodeSource = regexpp.ToUTF16(sc.GetText(node))
				codeUnits = astutils.ParseTemplateToken(nodeSource)
			}
			return codeUnits
		}
		isStringLiteral := false
		if isLiteral {
			_, isStringLiteral = lit.Value.(string)
		}
		isAcceptableEscapeSequence := func(char *regexpp.Node) bool {
			switch {
			case isLiteral && lit.Regex != nil:
				return checkForAcceptableEscape(char, char.Raw)
			case isStringLiteral:
				return checkForAcceptableEscapeInString(char, nodeSource, stringLiteralUnits())
			case astutils.IsStaticTemplateLiteral(node):
				units := templateUnits()
				return checkForAcceptableEscapeInString(char, nodeSource, units)
			}
			return false
		}
		foundKindMatches := map[string][][]*regexpp.Node{}
		var foundKinds []string
		regexpp.Visit(patternNode, regexpp.Handlers{
			OnCharacterClassEnter: func(ccNode *regexpp.Node) {
				for _, unfilteredChars := range iterateCharacterSequence(ccNode.Elements) {
					chars := unfilteredChars
					if allowEscape {
						chars = make([]*regexpp.Node, len(unfilteredChars))
						for i, char := range unfilteredChars {
							if !isAcceptableEscapeSequence(char) {
								chars[i] = char
							}
						}
					}
					for _, kind := range misleadingKinds {
						matches := findCharacterSequences(kind, chars, unfilteredChars)
						if _, ok := foundKindMatches[kind]; !ok {
							foundKinds = append(foundKinds, kind)
						}
						foundKindMatches[kind] = append(foundKindMatches[kind], matches...)
					}
				}
			},
		})
		getNodeReportLocations := func(matches [][]*regexpp.Node) []ast.SourceLocation {
			if !astutils.IsStaticTemplateLiteral(node) && !isLiteral {
				if len(matches) > 0 {
					return []ast.SourceLocation{node.GetLoc()}
				}
				return nil
			}
			var locs []ast.SourceLocation
			for _, chars := range matches {
				firstIndex := chars[0].Start
				lastIndex := chars[len(chars)-1].End - 1
				var start, end int
				offset := node.GetRange()[0]
				switch {
				case node.Type() == "TemplateLiteral":
					units := templateUnits()
					start, end = offset+units[firstIndex].Start, offset+units[lastIndex].End
				case isStringLiteral:
					units := stringLiteralUnits()
					start, end = offset+units[firstIndex].Start, offset+units[lastIndex].End
				default:
					// The pattern starts after the leading slash.
					start, end = offset+1+firstIndex, offset+1+lastIndex+1
				}
				locs = append(locs, ast.SourceLocation{Start: sc.GetLocFromIndex(start), End: sc.GetLocFromIndex(end)})
			}
			return locs
		}
		for _, kind := range foundKinds {
			var suggest []linter.SuggestionDescriptor
			if kind == "surrogatePairWithoutUFlag" {
				suggest = []linter.SuggestionDescriptor{{MessageID: "suggestUnicodeFlag", Fix: unicodeFixer}}
			}
			for _, loc := range getNodeReportLocations(foundKindMatches[kind]) {
				ctx.Report(linter.ReportDescriptor{Node: node.(linter.Locatable), Loc: linter.LocOf(loc), MessageID: kind, Suggest: suggest})
			}
		}
	}

	return linter.Listeners{
		"Literal[regex]": func(n ast.Node) {
			node := n.(*ast.Literal)
			if checkedPatternNodes[node] {
				return
			}
			verify(node, node.Regex.Pattern, node.Regex.Flags, func(f *linter.RuleFixer) []linter.Fix {
				if !astutils.IsValidWithUnicodeFlag(ecmaVersion, node.Regex.Pattern, "u") {
					return nil
				}
				return linter.Fixes(f.InsertTextAfter(node, "u"))
			})
		},
		"Program": func(node ast.Node) {
			s := sc.GetScope(node)
			tracker := astutils.NewReferenceTracker(s)
			traceMap := &astutils.TraceMap{}
			regExp := traceMap.Prop("RegExp")
			regExp.Call, regExp.Construct = true, true
			// The pattern of RegExp(/a/, "u") is checked here with the
			// flags, not as a regular expression literal.
			for _, ref := range tracker.IterateGlobalReferences(traceMap) {
				refNode := ref.Node
				args := callArguments(refNode)
				if len(args) == 0 {
					continue
				}
				patternNode := args[0]
				var flagsNode ast.Node
				if len(args) > 1 {
					flagsNode = args[1]
				}
				var pattern string
				var flags string
				var flagsOK bool
				regexLit, isRegex := patternNode.(*ast.Literal)
				isRegex = isRegex && regexLit.Regex != nil
				if !isRegex {
					v := astutils.GetStaticValue(patternNode, s)
					if v == nil {
						continue
					}
					if _, isRegExp := v.Value.(*astutils.JSRegExp); isRegExp {
						continue
					}
					pattern = astutils.ToJSString(v.Value)
				}
				if flagsNode != nil {
					if isRegex {
						pattern = regexLit.Regex.Pattern
						checkedPatternNodes[patternNode] = true
					}
					flags, flagsOK = astutils.GetStringIfConstant(flagsNode, s)
				} else {
					if isRegex {
						continue
					}
					flags, flagsOK = "", true
				}
				if !flagsOK {
					continue
				}
				verify(patternNode, pattern, flags, func(f *linter.RuleFixer) []linter.Fix {
					if !astutils.IsValidWithUnicodeFlag(ecmaVersion, pattern, "u") {
						return nil
					}
					if len(args) == 1 {
						// The token before the closing parenthesis.
						penultimateToken := sc.GetLastToken(refNode, linter.Skip(1))
						text := `, "u"`
						if astutils.IsCommaToken(penultimateToken) {
							text = ` "u",`
						}
						return linter.Fixes(f.InsertTextAfter(penultimateToken, text))
					}
					flagsLit, isLit := flagsNode.(*ast.Literal)
					if _, isString := func() (string, bool) {
						if !isLit {
							return "", false
						}
						s, ok := flagsLit.Value.(string)
						return s, ok
					}(); isString || flagsNode.Type() == "TemplateLiteral" {
						r := flagsNode.GetRange()
						return linter.Fixes(f.InsertTextAfterRange(ast.Range{r[0], r[1] - 1}, "u"))
					}
					return nil
				})
			}
		},
	}
}
