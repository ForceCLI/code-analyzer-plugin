package regexpp

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"reflect"
	"testing"
)

// recordedCase is a case of testdata/cases.json, written by
// generate/record-cases.js with the installed regexpp 4.12.2.
type recordedCase struct {
	Kind        string        `json:"kind"`
	EcmaVersion int           `json:"ecmaVersion"`
	Source      string        `json:"source"`
	Flags       *PatternFlags `json:"flags"`
	Result      any           `json:"result"`
	Error       string        `json:"error"`
	Index       int           `json:"index"`
}

func (f *PatternFlags) UnmarshalJSON(data []byte) error {
	var v struct {
		Unicode     bool `json:"unicode"`
		UnicodeSets bool `json:"unicodeSets"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	f.Unicode, f.UnicodeSets = v.Unicode, v.UnicodeSets
	return nil
}

// normalize replaces lone surrogates with U+FFFD, as encoding/json does
// when it reads the recorded JSON.
func normalize(s string) string {
	units := ToUTF16(s)
	for i := 0; i < len(units); i++ {
		c := int(units[i])
		if isLeadSurrogate(c) && i+1 < len(units) && isTrailSurrogate(int(units[i+1])) {
			i++
			continue
		}
		if isLeadSurrogate(c) || isTrailSurrogate(c) {
			units[i] = 0xFFFD
		}
	}
	return FromUTF16(units)
}

func number(f float64) any {
	if math.IsInf(f, 1) {
		return "Infinity"
	}
	return f
}

// toJSON converts a node to the form of the recorded regexpp nodes.
func toJSON(n *Node) any {
	if n == nil {
		return nil
	}
	m := map[string]any{"type": n.Type, "start": float64(n.Start), "end": float64(n.End), "raw": normalize(n.Raw)}
	list := func(nodes []*Node) []any {
		out := []any{}
		for _, c := range nodes {
			out = append(out, toJSON(c))
		}
		return out
	}
	starts := func(nodes []*Node) []any {
		out := []any{}
		for _, c := range nodes {
			out = append(out, float64(c.Start))
		}
		return out
	}
	str := func(s *string) any {
		if s == nil {
			return nil
		}
		return *s
	}
	switch n.Type {
	case TypePattern, TypeClassStringDisjunction:
		m["alternatives"] = list(n.Alternatives)
	case TypeAlternative, TypeStringAlternative:
		m["elements"] = list(n.Elements)
	case TypeGroup:
		m["modifiers"] = toJSON(n.Modifiers)
		m["alternatives"] = list(n.Alternatives)
	case TypeModifiers:
		m["add"] = toJSON(n.Add)
		m["remove"] = toJSON(n.Remove)
	case TypeModifierFlags:
		m["ignoreCase"], m["multiline"], m["dotAll"] = n.Flags.IgnoreCase, n.Flags.Multiline, n.Flags.DotAll
	case TypeCapturingGroup:
		m["name"] = str(n.Name)
		m["alternatives"] = list(n.Alternatives)
		m["references"] = starts(n.References)
	case TypeQuantifier:
		m["min"], m["max"], m["greedy"], m["element"] = number(n.Min), number(n.Max), n.Greedy, toJSON(n.Element)
	case TypeAssertion:
		m["kind"] = n.Kind
		switch n.Kind {
		case "word":
			m["negate"] = n.Negate
		case "lookahead", "lookbehind":
			m["negate"] = n.Negate
			m["alternatives"] = list(n.Alternatives)
		}
	case TypeCharacterSet:
		m["kind"] = n.Kind
		switch n.Kind {
		case "digit", "space", "word":
			m["negate"] = n.Negate
		case "property":
			m["strings"], m["key"], m["value"], m["negate"] = n.Strings, n.Key, str(n.PropertyValue), n.Negate
		}
	case TypeCharacter:
		m["value"] = float64(n.Value)
	case TypeBackreference:
		if n.RefIsName {
			m["ref"] = n.RefName
		} else {
			m["ref"] = float64(n.RefNumber)
		}
		m["ambiguous"] = n.Ambiguous
		m["resolved"] = starts(n.Resolved)
	case TypeCharacterClass:
		m["unicodeSets"], m["negate"], m["elements"] = n.UnicodeSets, n.Negate, list(n.Elements)
	case TypeCharacterClassRange:
		m["min"], m["max"] = toJSON(n.RangeMin), toJSON(n.RangeMax)
	case TypeExpressionCharacterClass:
		m["negate"], m["expression"] = n.Negate, toJSON(n.Expression)
	case TypeClassIntersection, TypeClassSubtraction:
		m["left"], m["right"] = toJSON(n.Left), toJSON(n.Right)
	case TypeFlags:
		f := n.Flags
		for k, v := range map[string]bool{"global": f.Global, "ignoreCase": f.IgnoreCase, "multiline": f.Multiline, "unicode": f.Unicode,
			"sticky": f.Sticky, "dotAll": f.DotAll, "hasIndices": f.HasIndices, "unicodeSets": f.UnicodeSets} {
			m[k] = v
		}
	case TypeRegExpLiteral:
		m["pattern"], m["flags"] = toJSON(n.Pattern), toJSON(n.FlagsNode)
	}
	return m
}

func jsonString(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}

// TestParser_matches_regexpp checks the AST or error of each recorded
// pattern, flags and literal, with every recorded ECMAScript version.
func TestParser_matches_regexpp(t *testing.T) {
	data, err := os.ReadFile("testdata/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []recordedCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for i, c := range cases {
		t.Run(fmt.Sprintf("%d %s %d %q %v", i, c.Kind, c.EcmaVersion, c.Source, c.Flags), func(t *testing.T) {
			options := Options{EcmaVersion: c.EcmaVersion}
			var node *Node
			var err error
			switch c.Kind {
			case "pattern":
				node, err = NewParser(options).ParsePattern(c.Source, c.Flags)
			case "flags":
				node, err = NewParser(options).ParseFlags(c.Source)
			case "literal":
				node, err = NewParser(options).ParseLiteral(c.Source)
			case "strict":
				err = NewValidator(Options{Strict: true}, nil).ValidatePattern(c.Source, nil)
			}
			if c.Error != "" {
				se, ok := err.(*SyntaxError)
				if !ok {
					t.Fatalf("want error %q at %d, got %v", c.Error, c.Index, err)
				}
				if se.Message != c.Error || se.Index != c.Index {
					t.Fatalf("want error %q at %d, got %q at %d", c.Error, c.Index, se.Message, se.Index)
				}
				return
			}
			if err != nil {
				t.Fatalf("want %s, got error %v", jsonString(c.Result), err)
			}
			if c.Kind == "strict" {
				return
			}
			var got any
			if err := json.Unmarshal([]byte(jsonString(toJSON(node))), &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, c.Result) {
				t.Fatalf("\n got %s\nwant %s", jsonString(got), jsonString(c.Result))
			}
		})
	}
}

func TestVisit_calls_handlers_in_order(t *testing.T) {
	node, err := NewParser(Options{}).ParsePattern(`(a|[b-c])\1`, nil)
	if err != nil {
		t.Fatal(err)
	}
	var events []string
	enter := func(n *Node) { events = append(events, "enter "+n.Type+" "+n.Raw) }
	leave := func(n *Node) { events = append(events, "leave "+n.Type) }
	Visit(node, Handlers{
		OnPatternEnter: enter, OnPatternLeave: leave,
		OnAlternativeEnter: enter, OnCapturingGroupEnter: enter, OnCharacterEnter: enter,
		OnCharacterClassEnter: enter, OnCharacterClassRangeEnter: enter, OnBackreferenceEnter: enter,
	})
	want := []string{
		`enter Pattern (a|[b-c])\1`, `enter Alternative (a|[b-c])\1`, `enter CapturingGroup (a|[b-c])`,
		`enter Alternative a`, `enter Character a`, `enter Alternative [b-c]`, `enter CharacterClass [b-c]`,
		`enter CharacterClassRange b-c`, `enter Character b`, `enter Character c`, `enter Backreference \1`,
		`leave Pattern`,
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("got %q\nwant %q", events, want)
	}
}
