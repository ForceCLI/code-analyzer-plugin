package jsstr

import (
	"encoding/hex"
	"testing"
)

// The expected strings are those of Buffer.toString("utf8") in Node.js.
func TestDecodeUTF8_replaces_maximal_invalid_subsequences(t *testing.T) {
	cases := map[string]string{
		"e282":     "\uFFFD",
		"e28261":   "\uFFFDa",
		"ff61":     "\uFFFDa",
		"f09f98":   "\uFFFD",
		"eda080":   "\uFFFD\uFFFD\uFFFD",
		"c0af":     "\uFFFD\uFFFD",
		"f4908080": "\uFFFD\uFFFD\uFFFD\uFFFD",
		"c3a9":     "é",
	}
	for h, want := range cases {
		b, _ := hex.DecodeString(h)
		if got := DecodeUTF8(b); got != want {
			t.Errorf("DecodeUTF8(%s) = %q, want %q", h, got, want)
		}
	}
}

func TestLen_counts_UTF16_code_units(t *testing.T) {
	if n := Len("aé😀"); n != 4 {
		t.Errorf("Len = %d", n)
	}
}

func TestSlice_and_CharAt_follow_JavaScript_semantics(t *testing.T) {
	if got := Slice("abcdef", -2, 100); got != "ef" {
		t.Errorf("Slice = %q", got)
	}
	if got := Slice("a😀b", 1, 3); got != "😀" {
		t.Errorf("Slice = %q", got)
	}
	if got := CharAt("abc", -1); got != "" {
		t.Errorf("CharAt(-1) = %q", got)
	}
	if got := CharAt("é", 0); got != "é" {
		t.Errorf("CharAt = %q", got)
	}
}

func TestTrim_removes_JavaScript_white_space(t *testing.T) {
	if got := Trim("\uFEFF\u00A0 x \u2028\u3000"); got != "x" {
		t.Errorf("Trim = %q", got)
	}
}
