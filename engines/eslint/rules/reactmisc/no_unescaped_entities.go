package reactmisc

import (
	"strings"
	"unicode/utf16"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/no-unescaped-entities"] = noUnescapedEntities
}

// unescapedEntity is an entry of no-unescaped-entities' forbid option: a
// string, or an object with a character and its alternatives.
type unescapedEntity struct {
	isString bool
	// hasValue is false for an object without a string char.
	hasValue     bool
	value        string
	alternatives []string
}

var defaultUnescapedEntities = []unescapedEntity{
	{hasValue: true, value: ">", alternatives: []string{"&gt;"}},
	{hasValue: true, value: "\"", alternatives: []string{"&quot;", "&ldquo;", "&#34;", "&rdquo;"}},
	{hasValue: true, value: "'", alternatives: []string{"&apos;", "&lsquo;", "&#39;", "&rsquo;"}},
	{hasValue: true, value: "}", alternatives: []string{"&#125;"}},
}

// noUnescapedEntities ports no-unescaped-entities.
func noUnescapedEntities(ctx *linter.RuleContext) linter.Listeners {
	entities := defaultUnescapedEntities
	if forbid, ok := ctx.ObjectOption(0)["forbid"]; ok && truthy(forbid) {
		entities = nil
		list, _ := forbid.([]any)
		for _, item := range list {
			switch v := item.(type) {
			case string:
				entities = append(entities, unescapedEntity{isString: true, hasValue: true, value: v})
			case map[string]any:
				var e unescapedEntity
				if c, ok := v["char"].(string); ok {
					e.hasValue, e.value = true, c
				}
				// An object without alternatives, which the schema allows,
				// makes upstream throw when its character occurs; it is
				// treated as having no alternatives.
				for _, alt := range stringList(v["alternatives"]) {
					e.alternatives = append(e.alternatives, alt)
				}
				entities = append(entities, e)
			}
		}
	}
	reportInvalidEntity := func(node ast.Node, raw string) {
		loc := node.GetLoc()
		lines := ctx.SourceCode.GetLines()
		for i := loc.Start.Line; i <= loc.End.Line; i++ {
			rawLine := utf16.Encode([]rune(lines[i-1]))
			start, end := 0, len(rawLine)
			if i == loc.Start.Line {
				start = loc.Start.Column
			}
			if i == loc.End.Line {
				end = loc.End.Column
			}
			if end > len(rawLine) {
				end = len(rawLine)
			}
			if start > end {
				start = end
			}
			rawLine = rawLine[start:end]
			for _, entity := range entities {
				for index := 0; index < len(rawLine); index++ {
					// A character of the line is one UTF-16 code unit, which
					// equals only a one-unit entity.
					units := utf16.Encode([]rune(entity.value))
					if !entity.hasValue || len(units) != 1 || units[0] != rawLine[index] {
						continue
					}
					at := linter.LocAt(ast.Position{Line: i, Column: start + index})
					if entity.isString {
						ctx.Report(linter.ReportDescriptor{Node: node, Loc: at, MessageID: "unescapedEntity", Data: map[string]any{"entity": entity.value}})
						continue
					}
					alts := make([]string, len(entity.alternatives))
					for k, alt := range entity.alternatives {
						alts[k] = "`" + alt + "`"
					}
					var suggestions []linter.SuggestionDescriptor
					lineToChange := i - loc.Start.Line
					for _, alt := range entity.alternatives {
						alt := alt
						index := index
						suggestions = append(suggestions, linter.SuggestionDescriptor{
							MessageID: "replaceWithAlt",
							Data:      map[string]any{"alt": alt},
							Fix: func(fixer *linter.RuleFixer) []linter.Fix {
								rawLines := strings.Split(raw, "\n")
								for idx, line := range rawLines {
									if idx == lineToChange {
										u := utf16.Encode([]rune(line))
										if index <= len(u) {
											after := []uint16{}
											if index+1 <= len(u) {
												after = u[index+1:]
											}
											rawLines[idx] = string(utf16.Decode(u[:index])) + alt + string(utf16.Decode(after))
										}
									}
								}
								return linter.Fixes(fixer.ReplaceText(node, strings.Join(rawLines, "\n")))
							},
						})
					}
					ctx.Report(linter.ReportDescriptor{Node: node, Loc: at, MessageID: "unescapedEntityAlts", Data: map[string]any{
						"entity": entity.value, "alts": strings.Join(alts, ", "),
					}, Suggest: suggestions})
				}
			}
		}
	}
	check := func(n ast.Node) {
		if !reactutil.IsJSX(n.GetParent()) {
			return
		}
		switch x := n.(type) {
		case *ast.JSXText:
			reportInvalidEntity(n, x.Raw)
		case *ast.Literal:
			reportInvalidEntity(n, x.Raw)
		}
	}
	return linter.Listeners{
		"Literal": check,
		"JSXText": check,
	}
}
