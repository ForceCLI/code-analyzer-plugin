package engineapi

import (
	"math"
	"testing"
)

func TestConfigObjectKeyOrder(t *testing.T) {
	object := ObjectOf("b", 1.0, "2", 2.0, "a", 3.0, "1", 4.0, "01", 5.0, "4294967295", 6.0, "4294967294", 7.0)
	assertEqual(t, object.Keys(), []string{"1", "2", "4294967294", "b", "a", "01", "4294967295"})
	assertJSON(t, object, `{"1":4,"2":2,"4294967294":7,"b":1,"a":3,"01":5,"4294967295":6}`)
	object.Set("b", 8.0)
	object.Delete("2")
	object.Set("0", 9.0)
	assertEqual(t, object.Keys(), []string{"0", "1", "4294967294", "b", "a", "01", "4294967295"})

	parsed, err := ParseJSON([]byte(`{"z":1,"10":2,"9":3}`))
	assertNoError(t, err)
	assertEqual(t, parsed.(*ConfigObject).Keys(), []string{"9", "10", "z"})
}

func TestMarshalJSONNoEscape(t *testing.T) {
	assertJSON(t, []any{" \b\f\u0001\u007f<>&é\"\\\n\r\t"}, `["`+" "+`\b\f\u0001`+"\u007f"+`<>&é\"\\\n\r\t"]`)
	assertJSON(t, ObjectOf("k<", []any{ObjectOf("x", " ")}), `{"k<":[{"x":"`+" "+`"}]}`)
	assertJSON(t, []string{"a", "b"}, `["a","b"]`)
	assertJSON(t, []any{nil, true, false, 1.5, math.Copysign(0, -1), 1e21, 1e-7, 3}, `[null,true,false,1.5,0,1e+21,1e-7,3]`)
	assertJSON(t, struct {
		A string `json:"a"`
	}{"<"}, `{"a":"<"}`)
	assertEqual(t, JSString(math.Copysign(0, -1)), "0")
}

func TestParseYAML(t *testing.T) {
	value, err := ParseYAML([]byte("b: 1\na:\n  - x\n  - 2.5\n  - true\n  - null\nc: yes\n"))
	assertNoError(t, err)
	assertJSON(t, value, `{"b":1,"a":["x",2.5,true,null],"c":"yes"}`)

	_, err = ParseYAML([]byte("a: 1\nb: 2\na: 3\n"))
	assertError(t, err, "duplicated mapping key (3:1)")

	value, err = ParseYAML([]byte("base: &base\n  x: 1\n  y: 2\nderived:\n  <<: *base\n  y: 3\n"))
	assertNoError(t, err)
	assertJSON(t, value, `{"base":{"x":1,"y":2},"derived":{"x":1,"y":3}}`)

	value, err = ParseYAML([]byte(""))
	assertNoError(t, err)
	assertEqual(t, value, nil)
}
