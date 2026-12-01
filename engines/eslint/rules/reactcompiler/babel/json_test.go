package babel

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNumberToString_formats_numbers_as_javascript_does(t *testing.T) {
	cases := map[float64]string{
		0: "0", 1: "1", -1.5: "-1.5", 1e21: "1e+21", 1e20: "100000000000000000000", 1.5e-7: "1.5e-7",
		0.000001: "0.000001", 123456789012345680000: "123456789012345680000", 0.30000000000000004: "0.30000000000000004",
		5e-324: "5e-324", 1.7976931348623157e308: "1.7976931348623157e+308", 16: "16",
	}
	for f, want := range cases {
		if got := NumberToString(f); got != want {
			t.Errorf("NumberToString(%v) = %s, want %s", f, got, want)
		}
	}
}

func TestParseJSON_reads_back_what_json_writes(t *testing.T) {
	dir := os.Getenv("BABEL_AST_ORACLE")
	if dir == "" {
		t.Skip("BABEL_AST_ORACLE is not set")
	}
	n := 0
	filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || n > 300 {
			return err
		}
		n++
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		v, err := ParseJSON(string(data))
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if got := JSON(v, true); got != string(data) {
			t.Errorf("%s: JSON(ParseJSON(x)) != x", path)
		}
		return nil
	})
}
