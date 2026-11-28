package pmd

import "testing"

func TestFormatMessage_formats_as_java_message_format(t *testing.T) {
	cases := []struct {
		pattern string
		args    []string
		want    string
	}{
		{"Avoid empty catch blocks", nil, "Avoid empty catch blocks"},
		{"Variable ''{0}'' defined but not used", []string{"x"}, "Variable 'x' defined but not used"},
		{"The {0} ''{1}'' has a{2} cognitive complexity of {3}", []string{"method", "m", "n", "7"}, "The method 'm' has an cognitive complexity of 7"},
		{"Avoid {0} queries", []string{"SOQL"}, "Avoid SOQL queries"},
		{"Missing {1}", []string{"a"}, "Missing {1}"},
		{"Number {0,number,integer}", []string{"5"}, "Number 5"},
		{"A }", nil, "A }"},
		// A quoted section that contains a brace quotes it.
		{"Use '{0}' literally", []string{"x"}, "Use {0} literally"},
		{"Brace '{'", nil, "Brace {"},
		{"It''s {0}", []string{"x"}, "It's x"},
	}
	for _, c := range cases {
		got, err := formatMessage(c.pattern, c.args)
		if err != nil || got != c.want {
			t.Errorf("formatMessage(%q) = %q, %v; want %q", c.pattern, got, err, c.want)
		}
	}
}

// MessageFormat removes single quotes that are not doubled, so PMD reports
// "Avoid empty if statements" for the message "Avoid empty 'if'
// statements" and "This Queueable doesnt attach a Finalizer" for "This
// Queueable doesn't attach a Finalizer".  The port keeps a single quote
// that quotes no brace.
func TestFormatMessage_keeps_single_quotes_that_quote_no_brace(t *testing.T) {
	cases := map[string]string{
		"Avoid empty 'if' statements":                    "Avoid empty 'if' statements",
		"This Queueable doesn't attach a Finalizer":      "This Queueable doesn't attach a Finalizer",
		"Avoid using with - it's bad news":               "Avoid using with - it's bad news",
		"Hardcoding Id's is bound to break":              "Hardcoding Id's is bound to break",
		"Use '==='/'!==' to compare with true/false":     "Use '==='/'!==' to compare with true/false",
		"The for-in loop variable ''{0}'' with 'var' ok": "The for-in loop variable 'v' with 'var' ok",
	}
	for pattern, want := range cases {
		got, err := formatMessage(pattern, []string{"v"})
		if err != nil || got != want {
			t.Errorf("formatMessage(%q) = %q, %v; want %q", pattern, got, err, want)
		}
	}
}

func TestFormatMessage_errors_for_an_unmatched_brace(t *testing.T) {
	if _, err := formatMessage("Unmatched {0", nil); err == nil {
		t.Error("no error")
	}
	if _, err := formatMessage("Bad {x}", nil); err == nil {
		t.Error("no error")
	}
}

func TestMakeMessage_expands_rule_properties(t *testing.T) {
	property := func(name string) (string, bool) {
		switch name {
		case "minimum":
			return "5", true
		case "strictMode":
			return "false", true
		}
		return "", false
	}
	cases := map[string]string{
		"At least ${minimum} items in {0}": "At least 5 items in Foo",
		"strict: ${strictMode}":            "strict: false",
		"unknown ${other} stays":           "unknown ${other} stays",
		"unclosed ${minimum":               "unclosed ${minimum",
		"${minimum}${minimum}":             "55",
	}
	for pattern, want := range cases {
		got, err := makeMessage(pattern, []string{"Foo"}, property)
		if err != nil || got != want {
			t.Errorf("makeMessage(%q) = %q, %v; want %q", pattern, got, err, want)
		}
	}
}
