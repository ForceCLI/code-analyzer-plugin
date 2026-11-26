package jsjson

import "testing"

// The expected messages are those of JSON.parse in Node.js 25 (V8).
func TestParse_reports_V8_error_messages(t *testing.T) {
	cases := map[string]string{
		"not valid json":    `Unexpected token 'o', "not valid json" is not valid JSON`,
		"{ not: valid json": "Expected property name or '}' in JSON at position 2 (line 1 column 3)",
		"":                  "Unexpected end of JSON input",
		"   ":               "Unexpected end of JSON input",
		`{"a":1`:            "Expected ',' or '}' after property value in JSON at position 6 (line 1 column 7)",
		`{"a":1,}`:          "Expected double-quoted property name in JSON at position 7 (line 1 column 8)",
		"[1,]":              `Unexpected token ']', "[1,]" is not valid JSON`,
		"[1 2]":             "Expected ',' or ']' after array element in JSON at position 3 (line 1 column 4)",
		`{"a" 1}`:           "Expected ':' after property name in JSON at position 5 (line 1 column 6)",
		"tru":               "Unexpected end of JSON input",
		"trux":              `Unexpected token 'x', "trux" is not valid JSON`,
		"-":                 "No number after minus sign in JSON at position 1 (line 1 column 2)",
		"1.":                "Unterminated fractional number in JSON at position 2 (line 1 column 3)",
		"1e":                "Exponent part is missing a number in JSON at position 2 (line 1 column 3)",
		"01":                "Unexpected number in JSON at position 1 (line 1 column 2)",
		`"abc`:              "Unterminated string in JSON at position 4 (line 1 column 5)",
		"\"a\u0001\"":       "Bad control character in string literal in JSON at position 2 (line 1 column 3)",
		`"\x"`:              "Bad escaped character in JSON at position 2 (line 1 column 3)",
		`"\u12"`:            "Bad Unicode escape in JSON at position 5 (line 1 column 6)",
		"{}x":               "Unexpected non-whitespace character after JSON at position 2 (line 1 column 3)",
		"undefined":         `"undefined" is not valid JSON`,
		`{"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa":x}`:        `Unexpected token 'x', ..."aaaaaaaa":x}" is not valid JSON`,
		`x{"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa":1}`: `Unexpected token 'x', "x{"aaaaaaa"... is not valid JSON`,
		"[1, 2, 3, 4, 5, 6, 7, x, 8, 9, 10, 11]":           `Unexpected token 'x', ..." 5, 6, 7, x, 8, 9, 1"... is not valid JSON`,
		"{\n\"a\":\n1,\n}":                                 "Expected double-quoted property name in JSON at position 10 (line 4 column 1)",
		"{\r\"a\"\r1}":                                     "Expected ':' after property name in JSON at position 6 (line 3 column 1)",
		`{"a":t}`:                                          `Unexpected token '}', "{"a":t}" is not valid JSON`,
		"[x                   ]":                           `Unexpected token 'x', "[x         "... is not valid JSON`,
	}
	for input, want := range cases {
		_, err := Parse(input)
		if err == nil || err.Error() != want {
			t.Errorf("Parse(%q) error = %v, want %q", input, err, want)
		}
	}
}

func TestParse_orders_keys_as_JavaScript_objects_do(t *testing.T) {
	v, err := Parse(`{"sources":[],"mappings":5,"b":1,"2":3,"1":[1e21,1.5,"\u0001"],"b":2}`)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"1":[1e+21,1.5,"\u0001"],"2":3,"sources":[],"mappings":5,"b":2}`
	if got := Stringify(v); got != want {
		t.Errorf("Stringify = %s", got)
	}
}

func TestToString_converts_as_String_does(t *testing.T) {
	cases := map[string]any{"null": nil, "true": true, "5": 5.0, "a,,1": []any{"a", nil, 1.0}, "[object Object]": NewObject()}
	for want, v := range cases {
		if got := ToString(v); got != want {
			t.Errorf("ToString(%v) = %q", v, got)
		}
	}
}
