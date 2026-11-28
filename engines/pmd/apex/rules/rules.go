// Package rules holds the Java rules of PMD 7.26.0's Apex rulesets and of
// the AppExchange Apex ruleset of sfca-pmd-rules 1.0.0, ported to Go. Each
// rule runs on the tree of package apex as the Java class runs on PMD's
// tree, and reports violations through a Context as the class reports them
// through PMD's RuleContext.
package rules

import (
	"fmt"
	"math"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// Rule is a rule instance with its property values. Apply runs on one file
// and must not keep state between calls, since files are analyzed in
// parallel.
type Rule interface {
	Apply(root *apex.Node, ctx *Context)
}

// Definition describes a rule class: its Java class name, the properties
// the class declares with their default values, and how to create a rule
// from property values.
type Definition struct {
	// Class is the Java class name, as rulesets name it.
	Class string
	// Properties are the properties the class declares.
	Properties []PropertyDescriptor
	// New creates the rule with the values of its properties.
	New func(props Properties) (Rule, error)
}

// PropertyDescriptor is a property a rule class declares. Type is the
// type name PMD's ruleset format uses: Integer, Long, Double, Boolean,
// String, Regex or List[String]. Default is the default value written as a
// ruleset would write it.
type PropertyDescriptor struct {
	Name    string
	Type    string
	Default string
}

var registry = struct {
	sync.Mutex
	byClass map[string]*Definition
}{byClass: map[string]*Definition{}}

// Register adds a rule class. It is called from the init functions of the
// rule files.
func Register(d *Definition) {
	registry.Lock()
	defer registry.Unlock()
	if _, ok := registry.byClass[d.Class]; ok {
		panic("rules: class registered twice: " + d.Class)
	}
	registry.byClass[d.Class] = d
}

// Lookup returns the definition of a rule class, or nil when the class is
// not ported.
func Lookup(class string) *Definition {
	registry.Lock()
	defer registry.Unlock()
	return registry.byClass[class]
}

// Classes returns the names of the ported rule classes, sorted.
func Classes() []string {
	registry.Lock()
	defer registry.Unlock()
	names := make([]string, 0, len(registry.byClass))
	for name := range registry.byClass {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Properties holds the values of a rule's properties, converted to their
// Go types: int for Integer and Long, float64 for Double, bool for
// Boolean, string for String, *Regex for Regex and []string for
// List[String].
type Properties map[string]any

// Int returns the value of an Integer or Long property.
func (p Properties) Int(name string) int { return p[name].(int) }

// Float returns the value of a Double property.
func (p Properties) Float(name string) float64 { return p[name].(float64) }

// Bool returns the value of a Boolean property.
func (p Properties) Bool(name string) bool { return p[name].(bool) }

// String returns the value of a String property.
func (p Properties) String(name string) string { return p[name].(string) }

// Regex returns the value of a Regex property.
func (p Properties) Regex(name string) *Regex { return p[name].(*Regex) }

// List returns the value of a List[String] property.
func (p Properties) List(name string) []string { return p[name].([]string) }

// ResolveProperties returns the property values of a rule of the class:
// the class's defaults, replaced by the values the ruleset or a test sets
// (by name, written as a ruleset writes them). It also returns the string
// value of each property, for "${name}" in messages. A value that does not
// convert, or a property the class does not declare, is an error, as PMD
// reports it when it loads the ruleset.
func (d *Definition) ResolveProperties(values map[string]string) (Properties, map[string]string, error) {
	props := Properties{}
	strs := map[string]string{}
	declared := map[string]bool{}
	for _, pd := range d.Properties {
		declared[pd.Name] = true
		raw, ok := values[pd.Name]
		if !ok {
			raw = pd.Default
		}
		v, s, err := ConvertProperty(pd.Type, raw)
		if err != nil {
			return nil, nil, fmt.Errorf("property %s: %w", pd.Name, err)
		}
		props[pd.Name] = v
		strs[pd.Name] = s
	}
	for name := range values {
		if !declared[name] {
			return nil, nil, fmt.Errorf("rule class %s has no property %s", d.Class, name)
		}
	}
	return props, strs, nil
}

// ConvertProperty converts a property value written as in a ruleset to
// its Go value and to the string value PMD substitutes for "${name}".
func ConvertProperty(typ, raw string) (any, string, error) {
	switch typ {
	case "Boolean":
		b := strings.TrimSpace(raw) == "true"
		return b, strconv.FormatBool(b), nil
	case "Integer", "Long":
		n, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil {
			return nil, "", fmt.Errorf("%q is not an integer", raw)
		}
		return n, strconv.Itoa(n), nil
	case "Double":
		f, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
		if err != nil {
			return nil, "", fmt.Errorf("%q is not a number", raw)
		}
		return f, JavaDouble(f), nil
	case "Regex":
		re, err := CompileRegex(raw)
		if err != nil {
			return nil, "", err
		}
		return re, raw, nil
	case "List[String]":
		items := []string{}
		for _, item := range strings.Split(raw, ",") {
			if item = strings.TrimSpace(item); item != "" {
				items = append(items, item)
			}
		}
		return items, "[" + strings.Join(items, ", ") + "]", nil
	case "String":
		return raw, raw, nil
	}
	return nil, "", fmt.Errorf("unknown property type %s", typ)
}

// JavaDouble formats a double as Double.toString does for the values rule
// properties take.
func JavaDouble(f float64) string {
	if f == math.Trunc(f) && math.Abs(f) < 1e7 {
		return strconv.FormatFloat(f, 'f', 1, 64)
	}
	return strconv.FormatFloat(f, 'g', -1, 64)
}

// Violation is a violation a rule reported: the node, the message pattern
// (empty for the rule's message) and its arguments as MessageFormat
// prints them. BeginLine and the other coordinates are the location PMD
// reports, which is the node's unless the rule gave another.
type Violation struct {
	Node        *apex.Node
	Message     string
	Args        []string
	BeginLine   int
	BeginColumn int
	EndLine     int
	EndColumn   int
}

// Context is the RuleContext of one rule on one file.
type Context struct {
	// File is the path of the file, as PMD's FileId.getAbsolutePath gives
	// it.
	File string
	// RuleName is the name of the rule, as the ruleset names it.
	RuleName   string
	violations []Violation
}

// NewContext returns a context for a rule on a file.
func NewContext(file, ruleName string) *Context {
	return &Context{File: file, RuleName: ruleName}
}

// AddViolation is RuleContext.addViolation: a violation on the node with
// the rule's message and the arguments.
func (c *Context) AddViolation(n *apex.Node, args ...any) {
	c.AddViolationWithMessage(n, "", args...)
}

// AddViolationWithMessage is RuleContext.addViolationWithMessage: a
// violation on the node with another message.
func (c *Context) AddViolationWithMessage(n *apex.Node, message string, args ...any) {
	c.AddViolationAt(n, n.BeginLine, n.BeginColumn, n.EndLine, n.EndColumn, message, args...)
}

// AddViolationAt is RuleContext.addViolationWithPosition with a location:
// the violation is suppressed by the node's annotations and reported at
// the location.
func (c *Context) AddViolationAt(n *apex.Node, beginLine, beginColumn, endLine, endColumn int, message string, args ...any) {
	strs := make([]string, len(args))
	for i, a := range args {
		strs[i] = FormatArg(a)
	}
	c.violations = append(c.violations, Violation{
		Node:        n,
		Message:     message,
		Args:        strs,
		BeginLine:   beginLine,
		BeginColumn: beginColumn,
		EndLine:     endLine,
		EndColumn:   endColumn,
	})
}

// Violations returns the violations reported so far, suppressed or not.
func (c *Context) Violations() []Violation { return c.violations }

// FormatArg formats a message argument as java.text.MessageFormat formats
// it with Locale.ROOT: a number with NumberFormat (grouping separators,
// at most three fraction digits), nil as "null", anything else with
// toString.
func FormatArg(a any) string {
	switch v := a.(type) {
	case nil:
		return "null"
	case string:
		return v
	case int:
		return groupDigits(strconv.Itoa(v))
	case int64:
		return groupDigits(strconv.FormatInt(v, 10))
	case float64:
		return formatJavaNumber(v)
	case bool:
		return strconv.FormatBool(v)
	case fmt.Stringer:
		return v.String()
	}
	return fmt.Sprint(a)
}

// formatJavaNumber is NumberFormat.getInstance(Locale.ROOT).format for a
// double: the exact binary value rounded half-even to three fraction
// digits (as DecimalFormat rounds since Java 8), trailing zeros removed,
// digits grouped by three.
func formatJavaNumber(f float64) string {
	if math.IsNaN(f) {
		return "NaN"
	}
	if math.IsInf(f, 1) {
		return "\u221e"
	}
	if math.IsInf(f, -1) {
		return "-\u221e"
	}
	neg := math.Signbit(f)
	exact := new(big.Float).SetPrec(2000).SetFloat64(math.Abs(f)).Text('f', 1100)
	intPart, frac, _ := strings.Cut(exact, ".")
	keep, rest := frac[:3], frac[3:]
	digits := []byte(intPart + keep)
	roundUp := false
	switch {
	case rest[0] > '5':
		roundUp = true
	case rest[0] == '5':
		if strings.TrimRight(rest[1:], "0") != "" {
			roundUp = true
		} else {
			roundUp = (digits[len(digits)-1]-'0')%2 == 1
		}
	}
	if roundUp {
		i := len(digits) - 1
		for ; i >= 0; i-- {
			if digits[i] == '9' {
				digits[i] = '0'
				continue
			}
			digits[i]++
			break
		}
		if i < 0 {
			digits = append([]byte{'1'}, digits...)
		}
	}
	intDigits := strings.TrimLeft(string(digits[:len(digits)-3]), "0")
	if intDigits == "" {
		intDigits = "0"
	}
	fracDigits := strings.TrimRight(string(digits[len(digits)-3:]), "0")
	out := groupDigits(intDigits)
	if fracDigits != "" {
		out += "." + fracDigits
	}
	if neg {
		// DecimalFormat keeps the sign of a value that rounds to zero.
		out = "-" + out
	}
	return out
}

// groupDigits inserts a comma between each group of three digits of an
// integer.
func groupDigits(s string) string {
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// SortViolations sorts violations by location, as PMD's report orders
// the violations of one file and rule (begin line, begin column, then
// end line and end column; the message is not compared).
func SortViolations(vs []Violation) {
	sort.SliceStable(vs, func(i, j int) bool {
		a, b := vs[i], vs[j]
		if a.BeginLine != b.BeginLine {
			return a.BeginLine < b.BeginLine
		}
		if a.BeginColumn != b.BeginColumn {
			return a.BeginColumn < b.BeginColumn
		}
		if a.EndLine != b.EndLine {
			return a.EndLine < b.EndLine
		}
		return a.EndColumn < b.EndColumn
	})
}
