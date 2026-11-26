package sourcemap

import (
	"reflect"
	"testing"
)

func TestDecode_and_Encode_round_trip(t *testing.T) {
	decoded := [][]Segment{
		{Seg(0, 0, 0, 0), Seg(7, 0, 0, 7, 0), Seg(16)},
		{},
		{Seg(3, 1, 5, 2)},
	}
	encoded := Encode(decoded)
	if encoded != "AAAA,OAAOA,S;;GCKL" {
		t.Errorf("Encode = %q", encoded)
	}
	if got := Decode(encoded); !reflect.DeepEqual(got, decoded) {
		t.Errorf("Decode = %+v", got)
	}
}

func TestDecode_never_fails_and_sorts_lines(t *testing.T) {
	// "!" is outside the Base64 alphabet and decodes as 0, as the
	// typed-array lookup of the JavaScript decoder yields.
	got := Decode("K,C;!")
	want := [][]Segment{{Seg(5), Seg(6)}, {Seg(0)}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Decode = %+v", got)
	}
	if got := Decode("AICA"); got[0][0].Values[1] != 4 {
		t.Errorf("source index %d", got[0][0].Values[1])
	}
	if got := Decode("AICAC"); got[0][0].Len != 5 || got[0][0].Values[4] != 1 {
		t.Errorf("segment %+v", got[0][0])
	}
}

// The expected values are those of TraceMap in @jridgewell/trace-mapping
// 0.3.31.
func TestNewTraceMap_reports_the_errors_of_the_JavaScript_constructor(t *testing.T) {
	cases := map[string]string{
		"null":                         "Cannot destructure property 'version' of 'parsed' as it is null.",
		"5":                            "Cannot read properties of undefined (reading 'map')",
		`"x"`:                          "Cannot read properties of undefined (reading 'map')",
		"[]":                           "Cannot read properties of undefined (reading 'map')",
		"{}":                           "Cannot read properties of undefined (reading 'map')",
		`{"sources":null}`:             "Cannot read properties of null (reading 'map')",
		`{"sources":"a"}`:              "sources.map is not a function",
		`{"sources":[]}`:               `invalid source map: {"sources":[]}`,
		`{"sources":[],"sections":[]}`: "TraceMap passed sectioned source map, please use FlattenMap export instead",
		`{"sources":[],"mappings":5,"b":1,"2":3}`: `invalid source map: {"2":3,"sources":[],"mappings":5,"b":1}`,
	}
	for input, want := range cases {
		_, err := NewTraceMap(input)
		if err == nil || err.Error() != want {
			t.Errorf("NewTraceMap(%s) error = %v, want %q", input, err, want)
		}
	}
}

func TestNewTraceMap_resolves_sources_as_resolve_uri_does(t *testing.T) {
	m, err := NewTraceMap(`{"version":3,"sources":["../src/a.js","webpack:///./src/b.js","webpack:internal://foo",null,"",5,"file:///C:/x/y.js","//cdn/x.js","./a/../../b.js","a/./b/","?q","#h","/abs/../x"],"sourceRoot":"","names":[],"mappings":""}`)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"../src/a.js", "webpack:///src/b.js", "webpack:internal:/foo", "", "", "5", "file:///C:/x/y.js", "//cdn/x.js", "../b.js", "a/b/", "?q", "#h", "/x"}
	if !reflect.DeepEqual(m.ResolvedSources, want) {
		t.Errorf("resolved %q", m.ResolvedSources)
	}
	m, err = NewTraceMap(`{"version":3,"sources":["a.js","../b.js"],"sourceRoot":"../src","names":[],"mappings":""}`)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"../src/a.js", "../b.js"}; !reflect.DeepEqual(m.ResolvedSources, want) {
		t.Errorf("resolved %q", m.ResolvedSources)
	}
}

func TestOriginalPositionFor_uses_the_greatest_lower_bound(t *testing.T) {
	m, err := NewTraceMap(`{"version":3,"sources":["a.js"],"names":["n"],"mappings":"AAAA,KAAKA,KAAK,K"}`)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		col       int
		hasSource bool
		line      int64
		column    int64
		name      any
	}{
		{0, true, 1, 0, nil}, {4, true, 1, 0, nil}, {5, true, 1, 5, "n"}, {12, true, 1, 10, nil}, {15, false, 0, 0, nil},
	}
	for _, c := range cases {
		got := m.OriginalPositionFor(1, c.col)
		if got.HasSource != c.hasSource || got.Line != c.line || got.Column != c.column || got.Name != c.name {
			t.Errorf("column %d: %+v", c.col, got)
		}
	}
	if got := m.OriginalPositionFor(2, 0); got.HasSource {
		t.Errorf("line 2: %+v", got)
	}
}

func TestSourceContentFor_finds_raw_and_resolved_names(t *testing.T) {
	m, err := NewTraceMap(`{"version":3,"sources":["./a.js","b.js"],"sourcesContent":["A",null],"names":[],"mappings":""}`)
	if err != nil {
		t.Fatal(err)
	}
	if got := m.SourceContentFor("./a.js"); got != "A" {
		t.Errorf("raw %v", got)
	}
	// resolve-uri keeps the leading "./" of a relative source.
	if got := m.SourceContentFor("a.js"); got != nil {
		t.Errorf("a.js %v", got)
	}
	if got := m.SourceContentFor("b.js"); got != nil {
		t.Errorf("null content %v", got)
	}
}
