package retirejs

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"testing"
)

// testdata/inflate_cases.json holds raw deflate streams, most of them
// corrupted, and the error zlib.inflateRawSync of Node.js reported for
// each, or null.
func TestInflateErrorsAgreeWithZlib(t *testing.T) {
	data, err := os.ReadFile("testdata/inflate_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Data  string  `json:"data"`
		Error *string `json:"error"`
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for i, tc := range cases {
		compressed, _ := base64.StdEncoding.DecodeString(tc.Data)
		_, goErr := io.ReadAll(flate.NewReader(bytes.NewReader(compressed)))
		switch {
		case tc.Error == nil && goErr != nil:
			t.Errorf("case %d: compress/flate failed (%v) where zlib succeeded", i, goErr)
		case tc.Error != nil && goErr == nil:
			t.Errorf("case %d: compress/flate succeeded where zlib failed with %q", i, *tc.Error)
		case tc.Error != nil:
			if msg := inflateErrorMessage(compressed); msg != *tc.Error {
				t.Errorf("case %d: message %q, expected %q", i, msg, *tc.Error)
			}
		}
	}
}
