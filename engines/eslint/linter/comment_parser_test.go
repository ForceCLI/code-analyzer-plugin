package linter

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// comment_parser_cases.json holds inputs of ConfigCommentParser and what
// @eslint/plugin-kit 0.4.1, which ESLint 9.39.5 uses, returns for them.
type commentParserCases struct {
	Directives [][2]json.RawMessage `json:"directives"`
	Lists      [][2]json.RawMessage `json:"lists"`
	Strings    [][2]json.RawMessage `json:"strings"`
	JSONLike   [][2]json.RawMessage `json:"jsonLike"`
}

func canonical(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var x any
	json.Unmarshal(data, &x)
	data, _ = json.Marshal(x)
	return string(data)
}

func orderedToJSON(v any) any {
	switch x := v.(type) {
	case OrderedObject:
		entries := []any{}
		for _, e := range x {
			entries = append(entries, []any{e.Key, orderedToJSON(e.Value)})
		}
		return entries
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = orderedObjectsToMaps(e)
		}
		return out
	}
	return v
}

func orderedObjectsToMaps(v any) any {
	switch x := v.(type) {
	case OrderedObject:
		m := map[string]any{}
		for _, e := range x {
			m[e.Key] = orderedObjectsToMaps(e.Value)
		}
		return m
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = orderedObjectsToMaps(e)
		}
		return out
	}
	return v
}

func TestConfigCommentParser_matches_plugin_kit(t *testing.T) {
	data, err := os.ReadFile("testdata/comment_parser_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases commentParserCases
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	input := func(raw json.RawMessage) string {
		var s string
		json.Unmarshal(raw, &s)
		return s
	}
	want := func(raw json.RawMessage) string {
		var x any
		json.Unmarshal(raw, &x)
		data, _ := json.Marshal(x)
		return string(data)
	}
	for _, c := range cases.Directives {
		s := input(c[0])
		d, ok := ParseDirective(s)
		var got any
		if ok {
			got = map[string]any{"label": d.Label, "value": d.Value, "justification": d.Justification}
		}
		if g, w := canonical(t, got), want(c[1]); g != w {
			t.Errorf("ParseDirective(%q) = %s, want %s", s, g, w)
		}
	}
	for _, c := range cases.Lists {
		s := input(c[0])
		got := ParseListConfig(s)
		if got == nil {
			got = []string{}
		}
		if g, w := canonical(t, got), want(c[1]); g != w {
			t.Errorf("ParseListConfig(%q) = %s, want %s", s, g, w)
		}
	}
	for _, c := range cases.Strings {
		s := input(c[0])
		got := []any{}
		for _, e := range ParseStringConfig(s) {
			var value any
			if e.Set {
				value = e.Value
			}
			got = append(got, []any{e.Name, value})
		}
		if g, w := canonical(t, got), want(c[1]); g != w {
			t.Errorf("ParseStringConfig(%q) = %s, want %s", s, g, w)
		}
	}
	for _, c := range cases.JSONLike {
		s := input(c[0])
		config, err := ParseJSONLikeConfig(s)
		got := map[string]any{"ok": err == nil}
		if err == nil {
			got["config"] = orderedToJSON(config)
		}
		if g, w := canonical(t, got), want(c[1]); g != w {
			t.Errorf("ParseJSONLikeConfig(%q) = %s, want %s", s, g, w)
		}
	}
}

func TestInterpolate(t *testing.T) {
	// From ESLint's tests/lib/linter/interpolate.js.
	tests := []struct {
		text string
		data map[string]any
		want string
	}{
		{"{{ name }}", map[string]any{"name": "foo"}, "foo"},
		{"{{name}} is {{ age }} years old", map[string]any{"name": "Al", "age": float64(4)}, "Al is 4 years old"},
		{"{{ missing }}", map[string]any{"name": "foo"}, "{{ missing }}"},
		{"{{ name }}", nil, "{{ name }}"},
		{"{{{ name }}}", map[string]any{"name": "foo"}, "{foo}"},
		{"{{ a.b }}", map[string]any{"a.b": "c"}, "c"},
		{"{{ }}", map[string]any{"": "x"}, "x"},
	}
	for _, tt := range tests {
		if got := interpolate(tt.text, tt.data); got != tt.want {
			t.Errorf("interpolate(%q) = %q, want %q", tt.text, got, tt.want)
		}
	}
}

func TestDeepMergeArrays(t *testing.T) {
	// From ESLint's tests/lib/shared/deep-merge-arrays.js.
	tests := []struct {
		first, second, want []any
	}{
		{nil, nil, []any{}},
		{[]any{"a"}, nil, []any{"a"}},
		{nil, []any{"b"}, []any{"b"}},
		{[]any{"a"}, []any{"b"}, []any{"b"}},
		{[]any{map[string]any{"a": true}}, []any{map[string]any{"b": true}}, []any{map[string]any{"a": true, "b": true}}},
		{[]any{map[string]any{"a": map[string]any{"x": 1.0}}}, []any{map[string]any{"a": map[string]any{"y": 2.0}}}, []any{map[string]any{"a": map[string]any{"x": 1.0, "y": 2.0}}}},
		{[]any{map[string]any{"a": true}, "x"}, []any{map[string]any{"b": true}}, []any{map[string]any{"a": true, "b": true}, "x"}},
		{[]any{"x"}, []any{"y", "z"}, []any{"y", "z"}},
		{[]any{map[string]any{"a": []any{1.0}}}, []any{map[string]any{"a": []any{2.0, 3.0}}}, []any{map[string]any{"a": []any{2.0, 3.0}}}},
	}
	for _, tt := range tests {
		if got := DeepMergeArrays(tt.first, tt.second); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("DeepMergeArrays(%v, %v) = %v, want %v", tt.first, tt.second, got, tt.want)
		}
	}
}
