package termtext

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// The JSON files in testdata hold outputs of the npm modules, recorded by
// running them under node. Each file's "versions" field lists the module
// versions used.

func loadCases[T any](t *testing.T, name string) []T {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Cases []T `json:"cases"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Cases) == 0 {
		t.Fatalf("no cases in %s", name)
	}
	return file.Cases
}

func TestWrapANSI(t *testing.T) {
	type wrapCase struct {
		Input   string `json:"input"`
		Columns int    `json:"columns"`
		Options struct {
			Hard     bool `json:"hard"`
			Trim     bool `json:"trim"`
			WordWrap bool `json:"wordWrap"`
		} `json:"options"`
		Expected string `json:"expected"`
	}
	for i, c := range loadCases[wrapCase](t, "wrap.json") {
		opts := WrapOptions{Hard: c.Options.Hard, Trim: c.Options.Trim, WordWrap: c.Options.WordWrap}
		name := fmt.Sprintf("%d/%q/%d/%+v", i, c.Input, c.Columns, opts)
		t.Run(name, func(t *testing.T) {
			if got := WrapANSI(c.Input, c.Columns, opts); got != c.Expected {
				t.Errorf("WrapANSI(%q, %d, %+v)\n got: %q\nwant: %q", c.Input, c.Columns, opts, got, c.Expected)
			}
		})
	}
}

func TestDefaultWrapOptions(t *testing.T) {
	want := WrapOptions{Hard: false, Trim: true, WordWrap: true}
	if got := DefaultWrapOptions(); got != want {
		t.Errorf("DefaultWrapOptions() = %+v, want %+v", got, want)
	}
}

func TestStringWidth(t *testing.T) {
	type widthCase struct {
		Input      string `json:"input"`
		Width      int    `json:"width"`
		Width7     int    `json:"width7"`
		Stripped   string `json:"stripped"`
		WidestLine int    `json:"widestLine"`
	}
	for i, c := range loadCases[widthCase](t, "width.json") {
		t.Run(fmt.Sprintf("%d/%q", i, c.Input), func(t *testing.T) {
			if got := StringWidth(c.Input); got != c.Width {
				t.Errorf("StringWidth(%q) = %d, want %d", c.Input, got, c.Width)
			}
			if got := stringWidth7(c.Input); got != c.Width7 {
				t.Errorf("stringWidth7(%q) = %d, want %d", c.Input, got, c.Width7)
			}
			if got := StripANSI(c.Input); got != c.Stripped {
				t.Errorf("StripANSI(%q) = %q, want %q", c.Input, got, c.Stripped)
			}
			if got := WidestLine(c.Input); got != c.WidestLine {
				t.Errorf("WidestLine(%q) = %d, want %d", c.Input, got, c.WidestLine)
			}
		})
	}
}

func TestStringWidthOfEveryCodePoint(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "codepoint_widths.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Width  [][3]int `json:"width"`
		Width7 [][3]int `json:"width7"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	check := func(name string, runs [][3]int, fn func(string) int) {
		failures := 0
		for _, run := range runs {
			for cp := run[0]; cp <= run[1]; cp++ {
				if cp >= 0xD800 && cp <= 0xDFFF {
					continue
				}
				if got := fn(string(rune(cp))); got != run[2] {
					t.Errorf("%s(U+%04X) = %d, want %d", name, cp, got, run[2])
					failures++
					if failures > 20 {
						t.Fatalf("too many failures")
					}
				}
			}
		}
	}
	check("StringWidth", file.Width, StringWidth)
	check("stringWidth7", file.Width7, stringWidth7)
}

func TestStripANSI(t *testing.T) {
	type stripCase struct {
		Input    string `json:"input"`
		Expected string `json:"expected"`
	}
	for _, c := range loadCases[stripCase](t, "strip.json") {
		if got := StripANSI(c.Input); got != c.Expected {
			t.Errorf("StripANSI(%q) = %q, want %q", c.Input, got, c.Expected)
		}
	}
}

func TestIndentString(t *testing.T) {
	type indentCase struct {
		Input             string `json:"input"`
		Count             int    `json:"count"`
		Indent            string `json:"indent"`
		IncludeEmptyLines bool   `json:"includeEmptyLines"`
		Expected          string `json:"expected"`
	}
	for _, c := range loadCases[indentCase](t, "indent.json") {
		if got := IndentString(c.Input, c.Count, c.Indent, c.IncludeEmptyLines); got != c.Expected {
			t.Errorf("IndentString(%q, %d, %q, %v) = %q, want %q", c.Input, c.Count, c.Indent, c.IncludeEmptyLines, got, c.Expected)
		}
	}
}

func TestWidestLine(t *testing.T) {
	tests := []struct {
		input string
		want  int
	}{
		{"", 0},
		{"abc\nde", 3},
		{"a\n日本語\nbc", 6},
		{"\x1b[31mred text\x1b[39m\nab", 8},
	}
	for _, tt := range tests {
		if got := WidestLine(tt.input); got != tt.want {
			t.Errorf("WidestLine(%q) = %d, want %d", tt.input, got, tt.want)
		}
	}
}
