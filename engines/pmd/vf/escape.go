package vf

import "strings"

// Escaping is ElEscapeDetector.Escaping: an escaping function of
// Visualforce, or any of them.
type Escaping string

const (
	EscapeHTML     Escaping = "HTMLENCODE"
	EscapeURL      Escaping = "URLENCODE"
	EscapeJSInHTML Escaping = "JSINHTMLENCODE"
	EscapeJS       Escaping = "JSENCODE"
	EscapeAny      Escaping = "ANY"
)

var allEscapings = []Escaping{EscapeHTML, EscapeURL, EscapeJSInHTML, EscapeJS, EscapeAny}

// The name lists of ElEscapeDetector, in lower case.
var (
	safeProperties       = set("id", "size", "casenumber")
	safeBuiltinFunctions = set(
		"addmonths", "date", "datevalue", "datetimevalue", "day", "hour", "millisecond", "minute", "month", "now",
		"second", "timenow", "timevalue", "today", "weekday", "year",
		"and", "isblank", "isclone", "isnew", "isnull", "isnumber", "not", "or",
		"abs", "ceiling", "exp", "floor", "ln", "log", "max", "mceiling", "mfloor", "min", "mod", "round", "sqrt",
		"begins", "br", "casesafeid", "contains", "find", "getsessionid", "ispickval", "len",
		"currencyrate", "getrecordids", "ischanged", "junctionidlist", "linkto", "regex", "urlfor")
	functionsWithXSSableArg0 = set("left", "lower", "lpad", "mid", "right", "rpad", "upper")
	functionsWithXSSableArg2 = set("lpad", "rpad")
	safeGlobalVars           = set("$action", "$page", "$site", "$resource", "$label", "$objecttype", "$component", "$remoteaction", "$messagechannel")
)

func set(names ...string) map[string]bool {
	m := map[string]bool{}
	for _, n := range names {
		m[n] = true
	}
	return m
}

func nextSibling(n *Node) *Node {
	if n.Parent != nil && n.index < len(n.Parent.Children)-1 {
		return n.Parent.Children[n.index+1]
	}
	return nil
}

// ExpressionRecursivelyValid is ElEscapeDetector.expressionRecursivelyValid:
// whether the expression and the expressions under it are escaped with
// one of the escapings.
func ExpressionRecursivelyValid(expression *Node, escapes ...Escaping) bool {
	prevID := ""
	var relevant []*Node
	for _, child := range expression.Children {
		switch child.Kind {
		case Identifier:
			if next := nextSibling(child); next != nil && (next.Kind == Arguments || next.Kind == DotExpression) {
				prevID = child.Image
				continue
			}
			if typedNodeIsSafe(child) {
				continue
			}
			return false
		case Arguments:
			if functionIsEscape(prevID, escapes) || functionInherentlySafe(prevID) {
				continue
			}
			relevant = append(relevant, xssableArguments(prevID, child)...)
		case DotExpression:
			if isSafeGlobal(prevID) {
				continue
			}
			if next := nextSibling(child); next != nil && next.Kind == DotExpression {
				continue
			}
			if prop := child.FirstChild(Identifier); prop != nil && !isSafeProperty(prop.Image) && !typedNodeIsSafe(prop) {
				return false
			}
		case Expression:
			relevant = append(relevant, child)
		}
	}
	for _, e := range relevant {
		if !ExpressionRecursivelyValid(e, escapes...) {
			return false
		}
	}
	return true
}

func functionIsEscape(name string, escapes []Escaping) bool {
	handled := escapes
	for _, e := range escapes {
		if e == EscapeAny {
			handled = allEscapings
			break
		}
	}
	for _, e := range handled {
		if strings.EqualFold(name, string(e)) {
			return true
		}
	}
	return false
}

func functionInherentlySafe(name string) bool { return safeBuiltinFunctions[javaLowerCase(name)] }

// xssableArguments is ElEscapeDetector.getXssableArguments: the arguments
// of a call that need escaping (for CASE the results and the default, for
// IF the two results, for LEFT, LOWER, LPAD, MID, RIGHT, RPAD and UPPER
// the first and, for LPAD and RPAD with three arguments, the third;
// otherwise all).
func xssableArguments(name string, args *Node) []*Node {
	count := len(args.Children)
	if count == 0 {
		return nil
	}
	lower := javaLowerCase(name)
	var indices []int
	switch lower {
	case "case":
		for i := 2; i < count; i += 2 {
			indices = append(indices, i)
		}
		indices = append(indices, count-1)
	case "if":
		indices = []int{1, 2}
	default:
		all := true
		if functionsWithXSSableArg0[lower] {
			all = false
			indices = append(indices, 0)
		}
		if count > 2 && functionsWithXSSableArg2[lower] {
			all = false
			indices = append(indices, 2)
		}
		if all {
			for i := 0; i < count; i++ {
				indices = append(indices, i)
			}
		}
	}
	var out []*Node
	for _, i := range indices {
		// An index past the last argument (IF with fewer than three
		// arguments) is skipped; upstream fails on it with an
		// ArrayIndexOutOfBoundsException (PORT_NOTES.md).
		if i < count && args.Children[i].Kind == Expression {
			out = append(out, args.Children[i])
		}
	}
	return out
}

func isSafeGlobal(id string) bool { return safeGlobalVars[javaLowerCase(id)] }

func isSafeProperty(name string) bool { return safeProperties[javaLowerCase(name)] }

func innerContainsSafeFields(expression *Node) bool {
	for _, child := range expression.Children {
		switch child.Kind {
		case Identifier:
			if isSafeProperty(child.Image) {
				return true
			}
		case Arguments:
			if e := child.FirstChild(Expression); e != nil && innerContainsSafeFields(e) {
				return true
			}
		case DotExpression:
			if innerContainsSafeFields(child) {
				return true
			}
		}
	}
	return false
}

// StartsWithSafeResource is ElEscapeDetector.startsWithSafeResource: the
// first expression of the EL expression starts with a negation, calls a
// safe built-in function or refers to a safe global variable.
func StartsWithSafeResource(el *Node) bool {
	e := el.FirstChild(Expression)
	if e == nil {
		return false
	}
	if e.FirstChild(NegationExpression) != nil {
		return true
	}
	if id := e.FirstChild(Identifier); id != nil {
		if e.FirstChild(Arguments) != nil {
			return functionInherentlySafe(id.Image)
		}
		return isSafeGlobal(id.Image)
	}
	return false
}

// ContainsUnescapedIdentifiers is
// ElEscapeDetector.doesElContainAnyUnescapedIdentifiers: an expression of
// the EL expression that has no safe field, has data nodes of an unsafe
// or unknown type, and has an identifier that is not one of the escaping
// functions.
func ContainsUnescapedIdentifiers(el *Node, escapes ...Escaping) bool {
	if el == nil {
		return false
	}
	for _, e := range el.ChildrenOf(Expression) {
		if innerContainsSafeFields(e) || expressionContainsSafeDataNodes(e) {
			continue
		}
		for _, id := range e.ChildrenOf(Identifier) {
			escaped := false
			for _, esc := range escapes {
				if strings.EqualFold(id.Image, string(esc)) {
					escaped = true
					break
				}
				if esc == EscapeAny {
					for _, each := range allEscapings {
						if strings.EqualFold(id.Image, string(each)) {
							escaped = true
							break
						}
					}
				}
			}
			if !escaped {
				return true
			}
		}
	}
	return false
}

func expressionContainsSafeDataNodes(e *Node) bool {
	nodes, ok := DataNodes(e)
	if !ok {
		return false
	}
	for _, d := range nodes {
		if !typedNodeIsSafe(d.node) {
			return false
		}
	}
	return true
}

func typedNodeIsSafe(n *Node) bool { return n.DataType != nil && !n.DataType.RequiresEscaping }
