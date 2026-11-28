package reactutil

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// IsES5Component reports whether node is the argument of a
// createReactClass call (React.createClass or createClass with the
// pragmas).
func IsES5Component(ctx *linter.RuleContext, node ast.Node) bool {
	if node == nil {
		return false
	}
	parent := node.GetParent()
	callee := Child(parent, "callee")
	if callee == nil {
		return false
	}
	pragma := GetFromContext(ctx)
	createClass := GetCreateClassFromContext(ctx)
	switch c := callee.(type) {
	case *ast.MemberExpression:
		return NameIs(c.Object, pragma) && NameIs(c.Property, createClass)
	case *ast.Identifier:
		return c.Name == createClass
	}
	return false
}

var componentNamePattern = regexp.MustCompile(`^(Pure)?Component$`)

// IsExplicitComponent reports whether the JSDoc comment of node has an
// @extends or @augments tag that names React.Component or
// React.PureComponent.
func IsExplicitComponent(ctx *linter.RuleContext, node ast.Node) bool {
	comment := ctx.SourceCode.GetJSDocComment(node)
	if comment == nil {
		return false
	}
	for _, name := range jsdocExtendsNames(comment.Value) {
		if name == "React.Component" || name == "React.PureComponent" {
			return true
		}
	}
	return false
}

// IsES6Component reports whether a class extends Component or
// PureComponent (directly or as a member of the pragma), or is marked as
// a component by its JSDoc comment.
func IsES6Component(ctx *linter.RuleContext, node ast.Node) bool {
	if IsExplicitComponent(ctx, node) {
		return true
	}
	superClass := Child(node, "superClass")
	if superClass == nil {
		return false
	}
	switch s := superClass.(type) {
	case *ast.MemberExpression:
		name, _ := Name(s.Property)
		return NameIs(s.Object, GetFromContext(ctx)) && componentNamePattern.MatchString(name)
	case *ast.Identifier:
		return componentNamePattern.MatchString(s.Name)
	}
	return false
}

// GetParentES5Component returns the createReactClass argument that
// encloses node, or nil.
func GetParentES5Component(ctx *linter.RuleContext, node ast.Node) ast.Node {
	for s := ctx.SourceCode.GetScope(node); s != nil; s = s.Upper {
		if s.Block != nil && s.Block.GetParent() != nil {
			candidate := s.Block.GetParent().GetParent()
			if candidate != nil && IsES5Component(ctx, candidate) {
				return candidate
			}
		}
	}
	return nil
}

// GetParentES6Component returns the class component that encloses node,
// or nil.
func GetParentES6Component(ctx *linter.RuleContext, node ast.Node) ast.Node {
	s := ctx.SourceCode.GetScope(node)
	for s != nil && s.Type != scope.TypeClass {
		s = s.Upper
	}
	if s == nil || s.Block == nil || !IsES6Component(ctx, s.Block) {
		return nil
	}
	return s.Block
}

// IsPureComponent reports whether a class extends PureComponent or
// <pragma>.PureComponent.
func IsPureComponent(ctx *linter.RuleContext, node ast.Node) bool {
	superClass := Child(node, "superClass")
	if superClass == nil {
		return false
	}
	pattern := regexp.MustCompile(`^(` + regexp.QuoteMeta(GetFromContext(ctx)) + `\.)?PureComponent$`)
	return pattern.MatchString(ctx.SourceCode.GetText(superClass))
}

// IsStateMemberExpression reports whether node is this.state.
func IsStateMemberExpression(node ast.Node) bool {
	m, ok := node.(*ast.MemberExpression)
	return ok && Is(m.Object, "ThisExpression") && NameIs(m.Property, "state")
}

// jsdocExtendsNames returns the names of the @extends and @augments tags
// of a JSDoc comment's value, as doctrine 2.1.0 parses them with
// {unwrap: true, tags: ['extends', 'augments']}: a tag whose type is in
// braces has no name.
func jsdocExtendsNames(value string) []string {
	source := unwrapJSDoc("/*" + value + "*/")
	var names []string
	runes := []rune(source)
	i := 0
	// The description runs up to the first @ at the start of a line.
	atAllowed := true
	for i < len(runes) {
		ch := runes[i]
		if atAllowed && ch == '@' {
			break
		}
		if isLineTerminator(ch) {
			atAllowed = true
		} else if atAllowed && !isJSDocWhiteSpace(ch) {
			atAllowed = false
		}
		i++
	}
	for i < len(runes) {
		for i < len(runes) && runes[i] != '@' {
			i++
		}
		if i >= len(runes) {
			break
		}
		i++
		start := i
		for i < len(runes) && (runes[i] < 128 && (unicode.IsLetter(runes[i]) || unicode.IsDigit(runes[i]))) {
			i++
		}
		title := string(runes[start:i])
		last := seekContent(runes, i)
		if title == "extends" || title == "augments" {
			if name, ok := parseExtendsName(runes[i:last]); ok {
				names = append(names, name)
			}
		}
		i = last
	}
	return names
}

// seekContent returns the end of a tag's content: the next @ that starts
// a line.
func seekContent(runes []rune, index int) int {
	last := index
	waiting := false
	for last < len(runes) {
		ch := runes[last]
		if isLineTerminator(ch) && !(ch == '\r' && last+1 < len(runes) && runes[last+1] == '\n') {
			waiting = true
		} else if waiting {
			if ch == '@' {
				break
			}
			if !isJSDocWhiteSpace(ch) {
				waiting = false
			}
		}
		last++
	}
	return last
}

// parseExtendsName parses the content of an @extends tag: an optional
// type in braces and then a name path.
func parseExtendsName(content []rune) (string, bool) {
	i := 0
	for i < len(content) && isJSDocWhiteSpace(content[i]) {
		i++
	}
	if i < len(content) && content[i] == '{' {
		// A type in braces; the name, if any, follows it.
		depth := 1
		i++
		for i < len(content) && depth > 0 {
			switch content[i] {
			case '{':
				depth++
			case '}':
				depth--
			}
			i++
		}
	}
	for i < len(content) && (isJSDocWhiteSpace(content[i]) || isLineTerminator(content[i])) {
		i++
	}
	if i >= len(content) {
		return "", false
	}
	name := scanIdentifier(content, &i)
	if name == "" {
		return "", false
	}
	if i < len(content) && content[i] == ':' && (name == "module" || name == "external" || name == "event") {
		i++
		name += ":" + scanIdentifier(content, &i)
	}
	if i+1 < len(content) && content[i] == '[' && content[i+1] == ']' {
		name += "[]"
		i += 2
	}
	for i < len(content) && strings.ContainsRune("./#-~", content[i]) {
		name += string(content[i])
		i++
		name += scanIdentifier(content, &i)
	}
	return name, true
}

func scanIdentifier(content []rune, i *int) string {
	if *i >= len(content) {
		return ""
	}
	ch := content[*i]
	if !isIdentifierStartES5(ch) && !(ch >= '0' && ch <= '9') {
		return ""
	}
	start := *i
	*i++
	for *i < len(content) && isIdentifierPartES5(content[*i]) {
		*i++
	}
	return string(content[start:*i])
}

func isIdentifierStartES5(ch rune) bool {
	return ch == '$' || ch == '_' || (ch < 128 && unicode.IsLetter(ch)) ||
		(ch >= 128 && (unicode.In(ch, unicode.Lu, unicode.Ll, unicode.Lt, unicode.Lm, unicode.Lo, unicode.Nl)))
}

func isIdentifierPartES5(ch rune) bool {
	return isIdentifierStartES5(ch) || (ch >= '0' && ch <= '9') ||
		(ch >= 128 && (unicode.In(ch, unicode.Mn, unicode.Mc, unicode.Nd, unicode.Pc) || ch == 0x200c || ch == 0x200d))
}

func isLineTerminator(ch rune) bool {
	return ch == '\n' || ch == '\r' || ch == 0x2028 || ch == 0x2029
}

func isJSDocWhiteSpace(ch rune) bool {
	switch ch {
	case 0x20, 0x09, 0x0B, 0x0C, 0xA0, 0xFEFF, 0x1680, 0x180E, 0x202F, 0x205F, 0x3000:
		return true
	}
	return ch >= 0x2000 && ch <= 0x200A
}

var (
	jsdocStart       = regexp.MustCompile(`^/\*\*?`)
	jsdocEnd         = regexp.MustCompile(`\*/$`)
	jsdocStar        = regexp.MustCompile(`([ \f\t\v\x{a0}\x{1680}\x{180e}\x{2000}-\x{200a}\x{202f}\x{205f}\x{3000}\x{feff}]*(?:\*[ \f\t\v\x{a0}\x{1680}\x{180e}\x{2000}-\x{200a}\x{202f}\x{205f}\x{3000}\x{feff}]?)?)([^\r\n\x{2028}\x{2029}]+|[\r\n\x{2028}\x{2029}])`)
	jsdocTrailingEnd = regexp.MustCompile(`[\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]*$`)
)

// unwrapJSDoc is doctrine's unwrapComment.
func unwrapJSDoc(doc string) string {
	doc = jsdocStart.ReplaceAllString(doc, "")
	doc = jsdocEnd.ReplaceAllString(doc, "")
	doc = jsdocStar.ReplaceAllString(doc, "$2")
	return jsdocTrailingEnd.ReplaceAllString(doc, "")
}
