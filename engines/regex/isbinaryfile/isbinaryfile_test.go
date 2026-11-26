package isbinaryfile

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// testdata/node_cases.json holds buffers and the result isBinaryFileSync
// of isbinaryfile 5.0.7 gave for each.
func TestBytesAgreesWithNode(t *testing.T) {
	data, err := os.ReadFile("testdata/node_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Data   string `json:"data"`
		Binary bool   `json:"binary"`
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for i, tc := range cases {
		buf, err := base64.StdEncoding.DecodeString(tc.Data)
		if err != nil {
			t.Fatal(err)
		}
		if got := Bytes(buf); got != tc.Binary {
			t.Errorf("case %d: Bytes() = %v, expected %v", i, got, tc.Binary)
		}
		file := filepath.Join(dir, "case")
		if err := os.WriteFile(file, buf, 0o644); err != nil {
			t.Fatal(err)
		}
		if len(buf) > 515 {
			continue
		}
		got, err := File(file)
		if err != nil {
			t.Fatal(err)
		}
		if got != tc.Binary {
			t.Errorf("case %d: File() = %v, expected %v", i, got, tc.Binary)
		}
	}
}

func TestFileFailsForFolder(t *testing.T) {
	if _, err := File(t.TempDir()); err == nil || err.Error() != "Path provided was not a file!" {
		t.Errorf("File() error = %v", err)
	}
}
