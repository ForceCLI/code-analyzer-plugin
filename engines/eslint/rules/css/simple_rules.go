package css

import (
	"regexp"
	"slices"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/csstree"
)

func noEmptyBlocks(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"Block": func(n csstree.Node) {
			block, ok := n.(*csstree.Block)
			if !ok || len(block.Children) != 0 {
				return
			}
			if loc, ok := nodeLoc(block); ok {
				report(ctx, loc, "emptyBlock", nil)
			}
		},
	}
}

// importPreludeChild is node.prelude.children[i] of an @import, or nil
// when the at-rule has no prelude, when its prelude is Raw (CSSTree gives a
// Raw prelude when it does not start with a url or a string or when the
// rest of it does not parse) or when it has fewer children. Upstream
// throws reading the children of a null or Raw prelude.
func importPreludeChild(atrule *csstree.Atrule, i int) csstree.Node {
	prelude, ok := atrule.Prelude.(*csstree.AtrulePrelude)
	if !ok || prelude == nil || i >= len(prelude.Children) {
		return nil
	}
	return prelude.Children[i]
}

// importURL is node.prelude.children[0].value of an @import: the value of
// its url or string. Upstream throws when the at-rule has no prelude or
// its prelude is Raw; the port skips such at-rules.
func importURL(atrule *csstree.Atrule) (string, bool) {
	switch first := importPreludeChild(atrule, 0).(type) {
	case *csstree.Url:
		return first.Value, true
	case *csstree.String:
		return first.Value, true
	}
	return "", false
}

func noDuplicateImports(ctx *linter.RuleContext) linter.Listeners {
	imports := map[string]bool{}
	return linter.Listeners{
		"Atrule[name=import]": func(n csstree.Node) {
			atrule := n.(*csstree.Atrule)
			url, ok := importURL(atrule)
			if !ok {
				return
			}
			if imports[url] {
				if loc, ok := nodeLoc(atrule); ok {
					report(ctx, loc, "duplicateImport", map[string]any{"url": url})
				}
				return
			}
			imports[url] = true
		},
	}
}

var importantPattern = regexp.MustCompile(`(?i)!(` + jsSpace + `|/\*` + jsDot + `*?\*/)*important`)

// jsSpace and jsDot are JavaScript's \s and . (without the s flag).
const (
	jsSpace = `[\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]`
	jsDot   = `[^\n\r\x{2028}\x{2029}]`
)

// cssLineOffsets returns the number of line breaks in text and the number
// of UTF-16 code units after the last one, with CSSTree's line breaks
// (\n, \r\n, \r and \f). Upstream's findOffsets counts only \n, which
// puts a report after a \r or \f line break on the wrong line.
func cssLineOffsets(text string) (int, int) {
	lines := lineBreaks.Split(text, -1)
	return len(lines) - 1, u16len(lines[len(lines)-1])
}

func noImportant(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"Declaration": func(n csstree.Node) {
			decl := n.(*csstree.Declaration)
			if !importantFlag(decl) {
				return
			}
			loc, ok := nodeLoc(decl)
			if !ok {
				return
			}
			text := ctx.SourceCode.CSSText(decl)
			m := importantPattern.FindStringIndex(text)
			if m == nil {
				// Upstream throws for a flag other than !important, such
				// as !ie, which tolerant parsing keeps.
				return
			}
			startLineOffset, startColumnOffset := cssLineOffsets(text[:m[0]])
			endLineOffset, endColumnOffset := cssLineOffsets(text[:m[1]])
			startLine := loc.Start.Line + startLineOffset
			endLine := loc.Start.Line + endLineOffset
			startColumn := 1 + startColumnOffset
			if startLine == loc.Start.Line {
				startColumn = loc.Start.Column + startColumnOffset
			}
			endColumn := 1 + endColumnOffset
			if endLine == loc.Start.Line {
				endColumn = loc.Start.Column + endColumnOffset
			}
			report(ctx, csstree.Loc{
				Start: csstree.Position{Line: startLine, Column: startColumn},
				End:   csstree.Position{Line: endLine, Column: endColumn},
			}, "unexpectedImportant", nil)
		},
	}
}

var propertiesReplacements = map[string]string{
	"bottom":                     "inset-block-end",
	"border-bottom":              "border-block-end",
	"border-bottom-color":        "border-block-end-color",
	"border-bottom-left-radius":  "border-end-start-radius",
	"border-bottom-right-radius": "border-end-end-radius",
	"border-bottom-style":        "border-block-end-style",
	"border-bottom-width":        "border-block-end-width",
	"border-left":                "border-inline-start",
	"border-left-color":          "border-inline-start-color",
	"border-left-style":          "border-inline-start-style",
	"border-left-width":          "border-inline-start-width",
	"border-right":               "border-inline-end",
	"border-right-color":         "border-inline-end-color",
	"border-right-style":         "border-inline-end-style",
	"border-right-width":         "border-inline-end-width",
	"border-top":                 "border-block-start",
	"border-top-color":           "border-block-start-color",
	"border-top-left-radius":     "border-start-start-radius",
	"border-top-right-radius":    "border-start-end-radius",
	"border-top-style":           "border-block-start-style",
	"border-top-width":           "border-block-start-width",
	"contain-intrinsic-height":   "contain-intrinsic-block-size",
	"contain-intrinsic-width":    "contain-intrinsic-inline-size",
	"height":                     "block-size",
	"left":                       "inset-inline-start",
	"margin-bottom":              "margin-block-end",
	"margin-left":                "margin-inline-start",
	"margin-right":               "margin-inline-end",
	"margin-top":                 "margin-block-start",
	"max-height":                 "max-block-size",
	"max-width":                  "max-inline-size",
	"min-height":                 "min-block-size",
	"min-width":                  "min-inline-size",
	"overflow-x":                 "overflow-inline",
	"overflow-y":                 "overflow-block",
	"overscroll-behavior-x":      "overscroll-behavior-inline",
	"overscroll-behavior-y":      "overscroll-behavior-block",
	"padding-bottom":             "padding-block-end",
	"padding-left":               "padding-inline-start",
	"padding-right":              "padding-inline-end",
	"padding-top":                "padding-block-start",
	"right":                      "inset-inline-end",
	"scroll-margin-bottom":       "scroll-margin-block-end",
	"scroll-margin-left":         "scroll-margin-inline-start",
	"scroll-margin-right":        "scroll-margin-inline-end",
	"scroll-margin-top":          "scroll-margin-block-start",
	"scroll-padding-bottom":      "scroll-padding-block-end",
	"scroll-padding-left":        "scroll-padding-inline-start",
	"scroll-padding-right":       "scroll-padding-inline-end",
	"scroll-padding-top":         "scroll-padding-block-start",
	"top":                        "inset-block-start",
	"width":                      "inline-size",
}

var propertyValuesReplacements = map[string]map[string]string{
	"text-align":   {"left": "start", "right": "end"},
	"resize":       {"horizontal": "inline", "vertical": "block"},
	"caption-side": {"left": "inline-start", "right": "inline-end"},
	"box-orient":   {"horizontal": "inline-axis", "vertical": "block-axis"},
	"float":        {"left": "inline-start", "right": "inline-end"},
	"clear":        {"left": "inline-start", "right": "inline-end"},
}

var unitReplacements = map[string]string{
	"cqh": "cqb", "cqw": "cqi", "dvh": "dvb", "dvw": "dvi", "lvh": "lvb",
	"lvw": "lvi", "svh": "svb", "svw": "svi", "vh": "vb", "vw": "vi",
}

func stringList(v any) []string {
	list, _ := v.([]any)
	var result []string
	for _, item := range list {
		result = append(result, jsvalue.ToString(item))
	}
	return result
}

func preferLogicalProperties(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	allowProperties := stringList(options["allowProperties"])
	allowUnits := stringList(options["allowUnits"])
	return linter.Listeners{
		"Declaration": func(n csstree.Node) {
			decl := n.(*csstree.Declaration)
			if _, ok := ctx.SourceCode.CSSParent(decl).(*csstree.SupportsDeclaration); ok {
				return
			}
			if replacement, ok := propertiesReplacements[decl.Property]; ok && !slices.Contains(allowProperties, decl.Property) {
				if loc, ok := nodeLoc(decl); ok {
					report(ctx, loc, "notLogicalProperty", map[string]any{"property": decl.Property, "replacement": replacement})
				}
			}
			values, ok := propertyValuesReplacements[decl.Property]
			if !ok {
				return
			}
			value, ok := decl.Value.(*csstree.Value)
			if !ok || len(value.Children) == 0 {
				// Upstream throws for a value without children.
				return
			}
			ident, ok := value.Children[0].(*csstree.Identifier)
			if !ok {
				return
			}
			// Upstream reads the replacement from an object literal, which
			// gives the properties of Object.prototype for names such as
			// constructor; the port looks up the listed values only.
			if replacement, ok := values[ident.Name]; ok {
				if loc, ok := nodeLoc(ident); ok {
					report(ctx, loc, "notLogicalValue", map[string]any{"value": ident.Name, "replacement": replacement})
				}
			}
		},
		"Dimension": func(n csstree.Node) {
			dim := n.(*csstree.Dimension)
			if replacement, ok := unitReplacements[dim.Unit]; ok && !slices.Contains(allowUnits, dim.Unit) {
				if loc, ok := nodeLoc(dim); ok {
					report(ctx, loc, "notLogicalUnit", map[string]any{"unit": dim.Unit, "replacement": replacement})
				}
			}
		},
	}
}

var fontSizeIdentifiers = map[string]bool{
	"xx-small": true, "x-small": true, "small": true, "medium": true, "large": true, "x-large": true,
	"xx-large": true, "xxx-large": true, "smaller": true, "larger": true, "math": true, "inherit": true,
	"initial": true, "revert": true, "revert-layer": true, "unset": true,
}

func relativeFontUnits(ctx *linter.RuleContext) linter.Listeners {
	allowed := stringList(ctx.ObjectOption(0)["allowUnits"])
	data := map[string]any{"allowedFontUnits": strings.Join(allowed, ", ")}
	return linter.Listeners{
		"Declaration": func(n csstree.Node) {
			decl := n.(*csstree.Declaration)
			value, ok := decl.Value.(*csstree.Value)
			if !ok || len(value.Children) == 0 {
				return
			}
			switch decl.Property {
			case "font-size":
				first := value.Children[0]
				var bad bool
				switch v := first.(type) {
				case *csstree.Dimension:
					bad = !slices.Contains(allowed, v.Unit)
				case *csstree.Identifier:
					bad = true
				case *csstree.Percentage:
					bad = !slices.Contains(allowed, "%")
				}
				if bad {
					if loc, ok := nodeLoc(first); ok {
						report(ctx, loc, "allowedFontUnits", data)
					}
				}
			case "font":
				var dimension *csstree.Dimension
				var identifier *csstree.Identifier
				var percentage *csstree.Percentage
				for _, c := range value.Children {
					switch c := c.(type) {
					case *csstree.Dimension:
						if dimension == nil {
							dimension = c
						}
					case *csstree.Identifier:
						if identifier == nil && fontSizeIdentifiers[c.Name] {
							identifier = c
						}
					case *csstree.Percentage:
						if percentage == nil {
							percentage = c
						}
					}
				}
				var target csstree.Node
				switch {
				case !slices.Contains(allowed, "%") && percentage != nil:
					target = percentage
				case identifier != nil:
					target = identifier
				case dimension != nil && !slices.Contains(allowed, dimension.Unit):
					target = dimension
				}
				if target != nil {
					if loc, ok := nodeLoc(target); ok {
						report(ctx, loc, "allowedFontUnits", data)
					}
				}
			}
		},
	}
}

// importantFlag is the truthiness of a declaration's important property:
// true, or the identifier after "!" when it is not "important".
func importantFlag(decl *csstree.Declaration) bool {
	switch v := decl.Important.(type) {
	case bool:
		return v
	case string:
		return v != ""
	}
	return false
}
