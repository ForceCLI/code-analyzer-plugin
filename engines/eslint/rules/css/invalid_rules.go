package css

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/dlclark/regexp2"
	"github.com/octoberswimmer/skyfire/csstree"
)

func errorLoc(err *lexError) csstree.Loc {
	return csstree.Loc{Start: err.Start, End: err.End}
}

var atRuleNamePattern = regexp.MustCompile("`@(.*)`")

// atRuleErrorMessage is extractMetaDataFromError: the message and data of
// an error of the lexer that is not a syntax match error.
func atRuleErrorMessage(err *lexError) (string, map[string]any) {
	name := ""
	if m := atRuleNamePattern.FindStringSubmatch(err.Message); m != nil {
		name = m[1]
	}
	messageID := "unknownAtRule"
	if strings.HasSuffix(err.Message, "prelude") {
		if strings.Contains(err.Message, "should not") {
			messageID = "invalidExtraPrelude"
		} else {
			messageID = "missingPrelude"
		}
	}
	return messageID, map[string]any{"name": name}
}

func noInvalidAtRules(ctx *linter.RuleContext) linter.Listeners {
	lex := defaultLexer()
	return linter.Listeners{
		"Atrule": func(n csstree.Node) {
			atrule := n.(*csstree.Atrule)
			err := lex.matchAtrulePrelude(atrule.Name, atrule.Prelude)
			if err == nil {
				return
			}
			if err.IsSyntaxMatch {
				report(ctx, errorLoc(err), "invalidPrelude", map[string]any{"name": atrule.Name, "prelude": err.CSS, "expected": err.Syntax})
				return
			}
			messageID, data := atRuleErrorMessage(err)
			report(ctx, nameLoc(atrule, u16len(atrule.Name)+1), messageID, data)
		},
		"AtRule > Block > Declaration": func(n csstree.Node) {
			decl := n.(*csstree.Declaration)
			if strings.HasPrefix(decl.Property, "--") {
				return
			}
			atrule, ok := ctx.SourceCode.CSSParent(ctx.SourceCode.CSSParent(decl)).(*csstree.Atrule)
			if !ok {
				return
			}
			err := lex.matchAtruleDescriptor(atrule.Name, decl.Property, decl.Value)
			if err == nil {
				return
			}
			if err.IsSyntaxMatch {
				report(ctx, errorLoc(err), "invalidDescriptor", map[string]any{"name": atrule.Name, "descriptor": decl.Property, "value": err.CSS, "expected": err.Syntax})
				return
			}
			report(ctx, nameLoc(decl, u16len(decl.Property)), "unknownDescriptor", map[string]any{"name": atrule.Name, "descriptor": decl.Property})
		},
	}
}

// replaceWithOffsets replaces each var(<name>) of text with value and
// returns the new text with the UTF-16 offsets of the replacements in it.
// As upstream does, the name is used as the source of a regular
// expression.
func replaceWithOffsets(text, varName, value string) (string, []int) {
	re, err := regexp2.Compile(`var\(\s*`+varName+`\s*\)`, regexp2.ECMAScript|regexp2.Unicode)
	if err != nil {
		return text, nil
	}
	var offsets []int
	var result strings.Builder
	resultLen := 0
	runes := []rune(text)
	last := 0
	m, _ := re.FindStringMatch(text)
	for m != nil {
		// regexp2 indexes runes.
		before := string(runes[last:m.Index])
		result.WriteString(before)
		resultLen += u16len(before)
		offsets = append(offsets, resultLen)
		result.WriteString(value)
		resultLen += u16len(value)
		last = m.Index + m.Length
		m, _ = re.FindNextMatch(m)
	}
	result.WriteString(string(runes[last:]))
	return result.String(), offsets
}

func noInvalidProperties(ctx *linter.RuleContext) linter.Listeners {
	lex := defaultLexer()
	sc := ctx.SourceCode
	vars := map[string]csstree.Node{}
	// replacements is a stack of the var() functions of the declarations
	// of rules, by custom property name, in the order they are found.
	type varFunc struct {
		name string
		fn   *csstree.Function
	}
	var replacements [][]varFunc
	return linter.Listeners{
		"Rule > Block > Declaration": func(csstree.Node) {
			replacements = append(replacements, nil)
		},
		"Function[name=var]": func(n csstree.Node) {
			if len(replacements) == 0 {
				return
			}
			fn := n.(*csstree.Function)
			if len(fn.Children) == 0 {
				// Upstream throws for var() without arguments.
				return
			}
			ident, ok := fn.Children[0].(*csstree.Identifier)
			if !ok {
				return
			}
			top := &replacements[len(replacements)-1]
			for i, r := range *top {
				if r.name == ident.Name {
					// A Map keeps the position of a key it sets again.
					(*top)[i].fn = fn
					return
				}
			}
			*top = append(*top, varFunc{ident.Name, fn})
		},
		"Rule > Block > Declaration:exit": func(n csstree.Node) {
			decl := n.(*csstree.Declaration)
			if strings.HasPrefix(decl.Property, "--") {
				vars[decl.Property] = decl.Value
				return
			}
			varsFound := replacements[len(replacements)-1]
			replacements = replacements[:len(replacements)-1]
			varsFoundLocs := map[int]csstree.Loc{}
			usingVars := len(varsFound) > 0
			value := matchValue{node: decl.Value}
			if usingVars {
				text := sc.CSSText(decl.Value)
				for _, found := range varsFound {
					varValue, ok := vars[found.name]
					if !ok {
						if loc, ok := nodeLoc(found.fn.Children[0]); ok {
							report(ctx, loc, "unknownVar", map[string]any{"var": found.name})
						}
						return
					}
					var offsets []int
					text, offsets = replaceWithOffsets(text, found.name, jsvalue.Trim(sc.CSSText(varValue)))
					if loc, ok := nodeLoc(found.fn); ok {
						for _, offset := range offsets {
							varsFoundLocs[offset] = loc
						}
					}
				}
				value = matchValue{text: text}
			}
			err := lex.matchProperty(decl.Property, value)
			if err == nil {
				return
			}
			if err.IsSyntaxMatch {
				loc := errorLoc(err)
				data := map[string]any{"property": decl.Property, "value": err.CSS, "expected": err.Syntax}
				if usingVars {
					if l, ok := varsFoundLocs[err.MismatchOffset]; ok {
						loc = l
					} else {
						loc, _ = nodeLoc(decl.Value)
					}
					data["value"] = u16slice(value.text, err.MismatchOffset, err.MismatchOffset+err.MismatchLength)
				}
				report(ctx, loc, "invalidPropertyValue", data)
				return
			}
			report(ctx, nameLoc(decl, u16len(decl.Property)), "unknownProperty", map[string]any{"property": decl.Property})
		},
	}
}
