package reactjsx

import (
	"regexp"
	"sort"
	"strings"
	"unicode/utf16"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/jsxastutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

func init() {
	Rules["react/jsx-sort-props"] = jsxSortProps
}

var reservedPropsList = []string{"children", "dangerouslySetInnerHTML", "key", "ref"}

var callbackPropName = regexp.MustCompile(`^on[A-Z]`)

type sortPropsOptions struct {
	ignoreCase, callbacksLast, shorthandFirst, shorthandLast, noSortAlphabetically, reservedFirst bool
	multiline, locale                                                                             string
	reservedList                                                                                  []string
}

// attributeEnd is an entry of upstream's attributeMap: where the text of
// an attribute ends for the fix, and whether a comment sorts it to the
// end of its group.
type attributeEnd struct {
	end        int
	hasComment bool
}

func isMultilineProp(n ast.Node) bool {
	return n.GetLoc().Start.Line != n.GetLoc().End.Line
}

// localeComparer is String.prototype.localeCompare with a locale, which
// golang.org/x/text/collate approximates.
type localeComparer struct {
	collators map[string]*collate.Collator
}

func (l *localeComparer) compare(a, b, locale string) int {
	if l.collators == nil {
		l.collators = map[string]*collate.Collator{}
	}
	c, ok := l.collators[locale]
	if !ok {
		tag := language.English
		if locale != "auto" && locale != "" {
			if t, err := language.Parse(locale); err == nil {
				tag = t
			}
		}
		c = collate.New(tag)
		l.collators[locale] = c
	}
	return c.CompareString(a, b)
}

// jsxSortProps ports jsx-sort-props.
func jsxSortProps(ctx *linter.RuleContext) linter.Listeners {
	configuration := ctx.ObjectOption(0)
	// str is configuration[key] || fallback for the string options. A
	// truthy value that is not a string gives "\x00", which, like it,
	// equals none of the option's values.
	str := func(key, fallback string) string {
		if s, ok := configuration[key].(string); ok && s != "" {
			return s
		}
		if v, ok := configuration[key]; ok && reactutilTruthy(v) {
			return "\x00"
		}
		return fallback
	}
	options := sortPropsOptions{
		ignoreCase:           reactutilTruthy(configuration["ignoreCase"]),
		callbacksLast:        reactutilTruthy(configuration["callbacksLast"]),
		shorthandFirst:       reactutilTruthy(configuration["shorthandFirst"]),
		shorthandLast:        reactutilTruthy(configuration["shorthandLast"]),
		noSortAlphabetically: reactutilTruthy(configuration["noSortAlphabetically"]),
		multiline:            str("multiline", "ignore"),
		locale:               str("locale", "auto"),
	}
	reservedFirstValue := configuration["reservedFirst"]
	options.reservedFirst = reactutilTruthy(reservedFirstValue)
	reservedList := reservedPropsList
	reservedArray, reservedIsArray := reservedFirstValue.([]any)
	if reservedIsArray {
		reservedList = []string{}
		for _, w := range reservedArray {
			if s, ok := w.(string); ok {
				reservedList = append(reservedList, s)
			}
		}
	}
	var reservedFirstError func(decl ast.Node)
	if options.reservedFirst && reservedIsArray {
		var nonReserved []string
		for _, w := range reservedList {
			if !containsString(reservedPropsList, w) {
				nonReserved = append(nonReserved, w)
			}
		}
		switch {
		case len(reservedArray) == 0:
			reservedFirstError = func(decl ast.Node) {
				ctx.Report(linter.ReportDescriptor{Node: decl, MessageID: "listIsEmpty"})
			}
		case len(nonReserved) > 0:
			reservedFirstError = func(decl ast.Node) {
				ctx.Report(linter.ReportDescriptor{Node: decl, MessageID: "noUnreservedProps", Data: map[string]any{"unreservedWords": strings.Join(nonReserved, ",")}})
			}
		}
	}
	sc := ctx.SourceCode
	attributeMap := map[ast.Node]attributeEnd{}
	reported := map[ast.Node][]string{}
	collator := &localeComparer{}

	contextCompare := func(a, b ast.Node, o sortPropsOptions) int {
		aProp, bProp := jsxastutils.PropName(a), jsxastutils.PropName(b)
		aEnd, bEnd := attributeMap[a].hasComment, attributeMap[b].hasComment
		if aEnd && !bEnd {
			return 1
		}
		if !aEnd && bEnd {
			return -1
		}
		if o.reservedFirst {
			aReserved, bReserved := containsString(o.reservedList, aProp), containsString(o.reservedList, bProp)
			if aReserved && !bReserved {
				return -1
			}
			if !aReserved && bReserved {
				return 1
			}
		}
		if o.callbacksLast {
			aCallback, bCallback := callbackPropName.MatchString(aProp), callbackPropName.MatchString(bProp)
			if aCallback && !bCallback {
				return 1
			}
			if !aCallback && bCallback {
				return -1
			}
		}
		if o.shorthandFirst || o.shorthandLast {
			sign := 1
			if o.shorthandFirst {
				sign = -1
			}
			aValue, bValue := a.(*ast.JSXAttribute).Value != nil, b.(*ast.JSXAttribute).Value != nil
			if !aValue && bValue {
				return sign
			}
			if aValue && !bValue {
				return -sign
			}
		}
		if o.multiline != "ignore" {
			sign := 1
			if o.multiline == "first" {
				sign = -1
			}
			aMulti, bMulti := isMultilineProp(a), isMultilineProp(b)
			if aMulti && !bMulti {
				return sign
			}
			if !aMulti && bMulti {
				return -sign
			}
		}
		if o.noSortAlphabetically {
			return 0
		}
		if o.ignoreCase {
			return collator.compare(strings.ToLower(aProp), strings.ToLower(bProp), o.locale)
		}
		if aProp == bProp {
			return 0
		}
		if o.locale == "auto" {
			if compareUTF16(aProp, bProp) < 0 {
				return -1
			}
			return 1
		}
		return collator.compare(aProp, bProp, o.locale)
	}

	groupsOfSortableAttributes := func(attributes []ast.Node) [][]ast.Node {
		var groups [][]ast.Node
		add := func(a ast.Node) { groups[len(groups)-1] = append(groups[len(groups)-1], a) }
		for i := 0; i < len(attributes); i++ {
			attribute := attributes[i]
			var next ast.Node
			if i+1 < len(attributes) {
				next = attributes[i+1]
			}
			line := attribute.GetLoc().Start.Line
			comments := sc.GetCommentsAfter(attribute)
			isSpread := attribute.Type() == "JSXSpreadAttribute"
			if i == 0 || (attributes[i-1].Type() == "JSXSpreadAttribute" && !isSpread) {
				groups = append(groups, nil)
			}
			if isSpread {
				continue
			}
			if len(comments) == 0 {
				attributeMap[attribute] = attributeEnd{end: attribute.GetRange()[1]}
				add(attribute)
				continue
			}
			first := comments[0]
			commentLine := first.Loc.Start.Line
			if len(comments) == 1 {
				if line+1 == commentLine && next != nil {
					attributeMap[attribute] = attributeEnd{end: next.GetRange()[1], hasComment: true}
					add(attribute)
					i++
				} else if line == commentLine {
					switch {
					case first.Type == "Block" && next != nil:
						attributeMap[attribute] = attributeEnd{end: next.GetRange()[1], hasComment: true}
						i++
					case first.Type == "Block":
						attributeMap[attribute] = attributeEnd{end: first.Range[1], hasComment: true}
					default:
						attributeMap[attribute] = attributeEnd{end: first.Range[1]}
					}
					add(attribute)
				}
			} else if line+1 == comments[1].Loc.Start.Line && next != nil {
				nextComments := sc.GetCommentsAfter(next)
				attributeMap[attribute] = attributeEnd{end: next.GetRange()[1], hasComment: true}
				if len(nextComments) == 1 && next.GetLoc().Start.Line == nextComments[0].Loc.Start.Line {
					attributeMap[attribute] = attributeEnd{end: nextComments[0].Range[1], hasComment: true}
				}
				add(attribute)
				i++
			}
		}
		return groups
	}

	generateFix := func(node *ast.JSXOpeningElement, list []string) func(*linter.RuleFixer) []linter.Fix {
		o := options
		o.reservedList = list
		groups := groupsOfSortableAttributes(node.Attributes)
		sorted := make([][]ast.Node, len(groups))
		for i, g := range groups {
			s := append([]ast.Node{}, g...)
			sort.SliceStable(s, func(x, y int) bool { return contextCompare(s[x], s[y], o) < 0 })
			sorted[i] = s
		}
		return func(fixer *linter.RuleFixer) []linter.Fix {
			type textFix struct {
				rng  ast.Range
				text string
			}
			var fixes []textFix
			for i, g := range groups {
				for j, attr := range g {
					s := sorted[i][j]
					fixes = append(fixes, textFix{
						rng:  ast.Range{attr.GetRange()[0], attributeMap[attr].end},
						text: sc.Slice(s.GetRange()[0], attributeMap[s].end),
					})
				}
			}
			sort.SliceStable(fixes, func(x, y int) bool { return fixes[x].rng[0] > fixes[y].rng[0] })
			if len(fixes) == 0 {
				return linter.Fixes(fixer.ReplaceTextRange(ast.Range{0, 0}, ""))
			}
			start, end := fixes[len(fixes)-1].rng[0], fixes[0].rng[1]
			source := utf16.Encode([]rune(sc.Slice(0, sc.Length())))
			for _, f := range fixes {
				text := utf16.Encode([]rune(f.text))
				out := append(append(append([]uint16{}, source[:f.rng[0]]...), text...), source[f.rng[1]:]...)
				source = out
			}
			return linter.Fixes(fixer.ReplaceTextRange(ast.Range{start, end}, string(utf16.Decode(source[start:end]))))
		}
	}

	reportAttribute := func(attribute ast.Node, errorType string, node *ast.JSXOpeningElement, list []string) {
		if containsString(reported[attribute], errorType) {
			return
		}
		reported[attribute] = append(reported[attribute], errorType)
		ctx.Report(linter.ReportDescriptor{Node: attribute.(*ast.JSXAttribute).Name, MessageID: errorType, Fix: generateFix(node, list)})
	}

	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			list := reservedList
			if options.reservedFirst && !reactutil.IsDOMComponent(node) {
				list = nil
				for _, p := range reservedList {
					if p != "dangerouslySetInnerHTML" {
						list = append(list, p)
					}
				}
			}
			attrs := node.Attributes
			if len(attrs) == 0 {
				return
			}
			memo := attrs[0]
			for idx, decl := range attrs {
				memo = func() ast.Node {
					if decl.Type() == "JSXSpreadAttribute" {
						if idx+1 < len(attrs) {
							return attrs[idx+1]
						}
						return nil
					}
					previousName, currentName := jsxastutils.PropName(memo), jsxastutils.PropName(decl)
					previousValue, currentValue := memo.(*ast.JSXAttribute).Value != nil, decl.(*ast.JSXAttribute).Value != nil
					previousCallback, currentCallback := callbackPropName.MatchString(previousName), callbackPropName.MatchString(currentName)
					if options.ignoreCase {
						previousName, currentName = strings.ToLower(previousName), strings.ToLower(currentName)
					}
					if options.reservedFirst {
						if reservedFirstError != nil {
							reservedFirstError(decl)
							return memo
						}
						previousReserved, currentReserved := containsString(list, previousName), containsString(list, currentName)
						if previousReserved && !currentReserved {
							return decl
						}
						if !previousReserved && currentReserved {
							reportAttribute(decl, "listReservedPropsFirst", node, list)
							return memo
						}
					}
					if options.callbacksLast {
						if !previousCallback && currentCallback {
							return decl
						}
						if previousCallback && !currentCallback {
							reportAttribute(memo, "listCallbacksLast", node, list)
							return memo
						}
					}
					if options.shorthandFirst {
						if currentValue && !previousValue {
							return decl
						}
						if !currentValue && previousValue {
							reportAttribute(decl, "listShorthandFirst", node, list)
							return memo
						}
					}
					if options.shorthandLast {
						if !currentValue && previousValue {
							return decl
						}
						if currentValue && !previousValue {
							reportAttribute(memo, "listShorthandLast", node, list)
							return memo
						}
					}
					previousMulti, currentMulti := isMultilineProp(memo), isMultilineProp(decl)
					switch options.multiline {
					case "first":
						if previousMulti && !currentMulti {
							return decl
						}
						if !previousMulti && currentMulti {
							reportAttribute(decl, "listMultilineFirst", node, list)
							return memo
						}
					case "last":
						if !previousMulti && currentMulti {
							return decl
						}
						if previousMulti && !currentMulti {
							reportAttribute(memo, "listMultilineLast", node, list)
							return memo
						}
					}
					if !options.noSortAlphabetically {
						var outOfOrder bool
						if options.ignoreCase || options.locale != "auto" {
							outOfOrder = collator.compare(previousName, currentName, options.locale) > 0
						} else {
							outOfOrder = compareUTF16(previousName, currentName) > 0
						}
						if outOfOrder {
							reportAttribute(decl, "sortPropsByAlpha", node, list)
							return memo
						}
					}
					return decl
				}()
				if memo == nil {
					break
				}
			}
		},
	}
}

func compareUTF16(a, b string) int {
	ua, ub := utf16.Encode([]rune(a)), utf16.Encode([]rune(b))
	for i := 0; i < len(ua) && i < len(ub); i++ {
		if ua[i] != ub[i] {
			if ua[i] < ub[i] {
				return -1
			}
			return 1
		}
	}
	return len(ua) - len(ub)
}
