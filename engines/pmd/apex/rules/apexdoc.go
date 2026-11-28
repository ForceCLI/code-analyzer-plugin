package rules

import (
	"regexp"
	"slices"
	"strings"

	"github.com/dlclark/regexp2"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// apexDoc is ApexDocRule (category documentation): classes, interfaces,
// methods and properties without an ApexDoc comment, and comments without
// a main description, with a missing or unexpected @return, or with @param
// tags that do not match the parameters.
type apexDoc struct {
	reportPrivate, reportProtected, reportMissingDescription, reportProperty bool
}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.documentation.ApexDocRule",
		Properties: []PropertyDescriptor{
			{Name: "reportPrivate", Type: "Boolean", Default: "false"},
			{Name: "reportProtected", Type: "Boolean", Default: "false"},
			{Name: "reportMissingDescription", Type: "Boolean", Default: "true"},
			{Name: "reportProperty", Type: "Boolean", Default: "true"},
		},
		New: func(p Properties) (Rule, error) {
			return apexDoc{
				reportPrivate:            p.Bool("reportPrivate"),
				reportProtected:          p.Bool("reportProtected"),
				reportMissingDescription: p.Bool("reportMissingDescription"),
				reportProperty:           p.Bool("reportProperty"),
			}, nil
		},
	})
}

var (
	apexDocFirstTag = regexp.MustCompile(`(?i)@(param|return|throws|exception|deprecated|since|see|author|version)` + javaSpace)
	apexDocReturn   = regexp.MustCompile(`@return` + javaSpace)
	apexDocParam    = regexp.MustCompile(`@param` + javaSpace + `+(\w+)` + javaSpace)
	// apexDocLinePrefix removes the leading asterisks of each line, unless
	// a slash follows them. Go's regexp has no lookahead, so regexp2 is
	// used.
	apexDocLinePrefix = regexp2.MustCompile(`^`+javaSpace+`*\*+(?!/)`+javaSpace+`?`, regexp2.Multiline)
)

const (
	apexDocMissingComment     = "Missing ApexDoc comment"
	apexDocMissingDescription = "Missing ApexDoc main description"
	apexDocMissingReturn      = "Missing ApexDoc @return"
	apexDocUnexpectedReturn   = "Unexpected ApexDoc @return"
	apexDocMismatchedParam    = "Missing or mismatched ApexDoc @param"
)

func (r apexDoc) Apply(root *apex.Node, ctx *Context) {
	for _, n := range root.DescendantsCrossing("UserClass", "UserInterface", "Method", "Property") {
		switch n.Kind {
		case "Method":
			r.method(n, ctx)
		default:
			r.classOrProperty(n, ctx)
		}
	}
}

func (r apexDoc) classOrProperty(n *apex.Node, ctx *Context) {
	comment := r.comment(n)
	if comment == nil {
		if r.shouldHaveApexDocs(n) {
			ctx.AddViolationWithMessage(n, apexDocMissingComment)
		}
	} else if r.reportMissingDescription && !comment.hasDescription {
		ctx.AddViolationWithMessage(n, apexDocMissingDescription)
	}
}

func (r apexDoc) method(n *apex.Node, ctx *Context) {
	if n.Parent != nil && n.Parent.Kind == "Property" {
		// The property's accessors are documented on the property.
		return
	}
	comment := r.comment(n)
	if comment == nil {
		if r.shouldHaveApexDocs(n) {
			ctx.AddViolationWithMessage(n, apexDocMissingComment)
		}
		return
	}
	if r.reportMissingDescription && !comment.hasDescription {
		ctx.AddViolationWithMessage(n, apexDocMissingDescription)
	}
	returnType := n.Attr("ReturnType")
	shouldHaveReturn := !(returnType == "" || strings.EqualFold(returnType, "void"))
	if comment.hasReturn != shouldHaveReturn {
		if shouldHaveReturn {
			ctx.AddViolationWithMessage(n, apexDocMissingReturn)
		} else {
			ctx.AddViolationWithMessage(n, apexDocUnexpectedReturn)
		}
	}
	params := []string{}
	for _, p := range n.ChildrenOf("Parameter") {
		params = append(params, p.Image())
	}
	if !slices.Equal(comment.params, params) {
		ctx.AddViolationWithMessage(n, apexDocMismatchedParam)
	}
}

func (r apexDoc) shouldHaveApexDocs(n *apex.Node) bool {
	if !n.HasRealLoc() {
		return false
	}
	// A test, or a type with a test member, needs no documentation.
	for _, a := range n.Descendants("Annotation") {
		if strings.EqualFold(a.Attr("Name"), "IsTest") {
			return false
		}
	}
	if n.Kind == "Property" && !r.reportProperty {
		return false
	}
	m := n.Modifiers()
	if m == nil {
		return false
	}
	flagPrivate := r.reportPrivate && m.IsPrivate()
	flagProtected := r.reportProtected && m.IsProtected()
	return (m.IsPublic() || m.BoolAttr("Global") || flagPrivate || flagProtected) && !m.BoolAttr("Override")
}

type apexDocComment struct {
	hasDescription bool
	hasReturn      bool
	params         []string
}

func (r apexDoc) comment(n *apex.Node) *apexDocComment {
	c := n.FirstChild("FormalComment")
	if c == nil {
		return nil
	}
	token := c.Image()
	params := []string{}
	for _, m := range apexDocParam.FindAllStringSubmatch(token, -1) {
		params = append(params, m[1])
	}
	return &apexDocComment{
		hasDescription: hasMainDescription(token),
		hasReturn:      apexDocReturn.MatchString(token),
		params:         params,
	}
}

// hasMainDescription is ApexDocRule.hasMainDescription: whether text other
// than comment markers comes before the first tag.
func hasMainDescription(comment string) bool {
	end := len(comment)
	if loc := apexDocFirstTag.FindStringIndex(comment); loc != nil {
		end = loc[0]
	}
	cleaned := strings.TrimPrefix(comment[:end], "/**")
	cleaned = trimJavaEndAnchored(cleaned, "*/")
	if s, err := apexDocLinePrefix.Replace(cleaned, "", -1, -1); err == nil {
		cleaned = s
	}
	return JavaTrim(cleaned) != ""
}

// trimJavaEndAnchored is s.replaceAll(Pattern.quote(suffix) + "$", ""):
// Java's $ matches at the end of the input and before a line terminator
// that ends it.
func trimJavaEndAnchored(s, suffix string) string {
	if strings.HasSuffix(s, suffix) {
		return strings.TrimSuffix(s, suffix)
	}
	if strings.HasSuffix(s, suffix+"\n") {
		return strings.TrimSuffix(s, suffix+"\n") + "\n"
	}
	return s
}
