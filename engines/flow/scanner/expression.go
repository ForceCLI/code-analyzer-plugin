package scanner

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

const emergencyBreak = 1000

var (
	doubleQuotedRE = regexp.MustCompile(`"[^"]*"`)
	singleQuotedRE = regexp.MustCompile(`'[^']*'`)
)

var alwaysSkip = []string{"ACOS", "ADDMONTHS", "AND", "ASCII", "ASIN", "ATAN", "ATAN2", "BEGINS", "CHR",
	"CONTAINS", "COS", "CURRENCYRATE", "DATE", "DAY", "DAYOFYEAR", "DISTANCE",
	"EXP", "FIND", "FORMATDURATION", "FROMUNIXTIME", "GEOLOCATION",
	"INCLUDES", "ISBLANK", "ISCHANGED", "ISNULL", "ISNUMBER",
	"ISOWEEK", "ISOYEAR", "ISPICKVAL", "LEN", "LN", "LOG", "MONTH", "NOT",
	"OR", "PICKLISTCOUNT", "SIN", "SQRT", "TAN", "WEEKDAY", "YEAR"}

var alwaysPropagate = []string{"ABS", "CASESAFEID", "CEILING", "DATETIMEVALUE",
	"DATEVALUE", "FLOOR", "HTMLENCODE", "HYPERLINK", "INITCAP",
	"JSENCODE", "JSINHTMLENCODE", "LOWER", "MAX",
	"MCEILING", "MFLOOR", "MIN", "NULLVALUE", "PREDICT", "PRIORVALUE", "REGEX",
	"REVERSE", "TEXT", "TRIM",
	"UNIXTIMESTAMP", "UPPER", "URLENCODE", "VALUE"}

// shouldPropagateByArg decides whether an argument of a function passes
// data to the result.  functionName is None outside a known function.
func shouldPropagateByArg(functionName string, argNum int, lastArg bool) bool {
	if functionName == None {
		return true
	}
	if contains(alwaysPropagate, functionName) {
		return true
	}
	if contains(alwaysSkip, functionName) {
		return false
	}
	switch functionName {
	case "BLANKVALUE":
		return argNum > 1
	case "CASE":
		if argNum == 1 {
			return false
		}
		if lastArg {
			return true
		}
		return argNum%2 != 0
	case "IF":
		return argNum > 1
	case "LEFT", "MID", "MOD", "RIGHT", "ROUND", "TRUNC":
		return argNum == 1
	case "LPAD", "RPAD", "SUBSTITUTE":
		return argNum == 1 || argNum == 3
	case "URLFOR":
		return argNum == 2 || argNum == 3
	case "LINKTO":
		return argNum == 3 || argNum == 4
	}
	logInfo("flow_parser.expression_parser", "unrecognized function: %s  defaulting to propagate", functionName)
	return true
}

func stripQuoted(msg string) string {
	noDoubles := doubleQuotedRE.ReplaceAllString(msg, `""`)
	return singleQuotedRE.ReplaceAllString(noDoubles, `''`)
}

// isPySpace reports whether Python's \s matches r in a str pattern.
func isPySpace(r rune) bool {
	if r >= 0x1c && r <= 0x1f {
		return true
	}
	return unicode.IsSpace(r)
}

func stripWhitespace(msg string) string {
	return strings.Map(func(r rune) rune {
		if isPySpace(r) {
			return -1
		}
		return r
	}, msg)
}

// ExtractExpression returns the distinct merge-field names of an
// expression.  Python returns list(set(...)), whose order varies between
// runs; this returns the first-occurrence order.
func ExtractExpression(txt string) []string {
	return dedupe(ParseMergeFields(txt))
}

// ParseExpression returns the variables that influence a formula
// expression, falling back to ExtractExpression when parsing fails.
func ParseExpression(expression string) (out []string) {
	defer func() {
		if r := recover(); r != nil {
			logCritical("flow_parser.expression_parser", "error parsing expression:\n%s\n\n%v\n\nfalling back to simple extractor", expression, r)
			out = ExtractExpression(expression)
		}
	}()
	return processExpression(expression)
}

// exprContext is the Context dataclass.  Positions index runes, as Python
// indexes code points.
type exprContext struct {
	expression []rune
	length     int
	position   int
	argStart   int
	// currentArgs and prevArgs are nil for None.
	currentArgs []string
	hasCurrent  bool
	function    string
	policy      OptBool
	argNo       int
	prevArgs    []string
	hasPrev     bool
}

// safeListAdd concatenates lists where nil (with ok false) is None.
func safeListAdd(a []string, aok bool, b []string, bok bool) ([]string, bool) {
	switch {
	case !aok && !bok:
		return nil, false
	case !aok:
		return b, true
	case !bok:
		return a, true
	}
	out := make([]string, 0, len(a)+len(b))
	out = append(out, a...)
	return append(out, b...), true
}

func processExpression(expression string) []string {
	expr := []rune(stripWhitespace(expression))
	if len(expr) < 4 {
		return []string{}
	}
	if !strings.ContainsRune(string(expr), '(') {
		return ExtractExpression(string(expr))
	}
	var worklist []*exprContext
	current := &exprContext{expression: expr, length: len(expr), currentArgs: []string{}, hasCurrent: true, function: None, argNo: 1}
	emergency := 0
	for emergency < emergencyBreak {
		emergency++
		next := parseFunction(current)
		if next == nil && len(worklist) == 0 {
			break
		} else if next == nil {
			parent := worklist[len(worklist)-1]
			worklist = worklist[:len(worklist)-1]
			current = updateParentContext(parent, current)
		} else {
			worklist = append(worklist, current)
			current = next
		}
	}
	if emergency == emergencyBreak {
		panic(fmt.Sprintf("Emergency condition detected in parsing the expression %s", expression))
	}
	return extractResultsFromContext(current)
}

func extractResultsFromContext(c *exprContext) []string {
	res, _ := safeListAdd(c.prevArgs, c.hasPrev, c.currentArgs, c.hasCurrent)
	var accum []string
	for _, x := range res {
		accum = append(accum, ExtractExpression(x)...)
	}
	return dedupe(accum)
}

func updateParentContext(parent, child *exprContext) *exprContext {
	parent.currentArgs, parent.hasCurrent = safeListAdd(parent.currentArgs, parent.hasCurrent, child.prevArgs, child.hasPrev)
	if child.position+1 == len(child.expression) {
		parent.position = child.position
	} else {
		parent.position = child.position + 1
	}
	parent.argStart = parent.position
	return parent
}

func parseFunction(c *exprContext) *exprContext {
	if c.position+1 == len(c.expression) {
		c.prevArgs, c.hasPrev = safeListAdd(c.prevArgs, c.hasPrev, c.currentArgs, c.hasCurrent)
		c.currentArgs, c.hasCurrent = nil, false
		return nil
	}
	toProcess := c.expression[c.position:]
	emptyCall := false
	isLast := false
	for i, x := range toProcess {
		if len(toProcess)-1 == i {
			isLast = true
		}
		if i > 0 {
			c.position++
		}
		if emptyCall {
			emptyCall = false
			continue
		}
		switch x {
		case '(', '[':
			if !isLast {
				if toProcess[i+1] == ')' {
					emptyCall = true
					continue
				}
				return handleOpenParen(c, x == '[')
			}
			handleArgumentEnd(c, false)
			return nil
		case ')', ']':
			handleArgumentEnd(c, false)
			return nil
		case ',':
			handleArgumentEnd(c, true)
			if isLast {
				return nil
			}
			c.argNo++
			continue
		default:
			if isLast {
				handleArgumentEnd(c, false)
				return nil
			}
		}
	}
	return nil
}

// sliceRunes is Python slicing of a string by code point positions.
func sliceRunes(r []rune, from, to int) string {
	n := len(r)
	clamp := func(i int) int {
		if i < 0 {
			i += n
			if i < 0 {
				i = 0
			}
		}
		if i > n {
			i = n
		}
		return i
	}
	from, to = clamp(from), clamp(to)
	if from >= to {
		return ""
	}
	return string(r[from:to])
}

func handleArgumentEnd(c *exprContext, isComma bool) {
	propagateArg := false
	switch c.policy {
	case BoolTrue:
		propagateArg = true
	case BoolFalse:
		propagateArg = false
	default:
		propagateArg = shouldPropagateByArg(c.function, c.argNo, !isComma)
	}
	if propagateArg {
		c.prevArgs, c.hasPrev = safeListAdd(c.currentArgs, c.hasCurrent, c.prevArgs, c.hasPrev)
		c.prevArgs, c.hasPrev = safeListAdd(c.prevArgs, c.hasPrev, []string{sliceRunes(c.expression, c.argStart, c.position)}, true)
	}
	c.currentArgs, c.hasCurrent = nil, false
	c.argStart = c.position + 1
}

func handleOpenParen(c *exprContext, isBracket bool) *exprContext {
	segment := sliceRunes(c.expression, c.argStart, c.position)
	name := ""
	if !isBracket {
		name = functionName(segment)
	}
	policy := BoolNone
	newFunc := None
	if name != "" {
		newFunc = strings.ToUpper(name)
		if contains(alwaysSkip, newFunc) {
			policy = BoolFalse
		} else if contains(alwaysPropagate, newFunc) {
			policy = BoolTrue
		}
	}
	c.currentArgs, c.hasCurrent = safeListAdd(c.currentArgs, c.hasCurrent, []string{segment}, true)
	c.argStart = c.position
	return &exprContext{
		expression: c.expression,
		length:     c.length,
		position:   c.position + 1,
		argStart:   c.position + 1,
		function:   newFunc,
		policy:     policy,
		argNo:      1,
	}
}

// functionName returns the first match of [A-Z2]*$ in msg: the trailing run
// of capital letters and the digit 2.
func functionName(msg string) string {
	r := []rune(msg)
	i := len(r)
	for i > 0 && ((r[i-1] >= 'A' && r[i-1] <= 'Z') || r[i-1] == '2') {
		i--
	}
	return string(r[i:])
}
