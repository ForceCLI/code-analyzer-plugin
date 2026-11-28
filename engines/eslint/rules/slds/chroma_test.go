package slds

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

// testdata/chroma.json holds what the installed chroma-js gives for
// chroma.valid, chroma(s).hex() and chroma.deltaE
// (generate/extract-chroma-cases.js). deltaE is compared to 1e-6: for
// grays, whose Lab a and b are close to 0, the hue that atan2 gives depends
// on the last bits of Math.pow, which differ between V8 and Go; the rules
// only compare distances with each other and with the threshold 10.
func TestChroma_matches_chroma_js(t *testing.T) {
	data, err := os.ReadFile("testdata/chroma.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases struct {
		Valid []struct {
			String string  `json:"string"`
			Valid  bool    `json:"valid"`
			Hex    *string `json:"hex"`
		} `json:"valid"`
		DeltaE []struct {
			A, B   string
			DeltaE float64 `json:"deltaE"`
		} `json:"deltaE"`
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases.Valid {
		if got := isValidColor(c.String); got != c.Valid {
			t.Errorf("valid(%q) = %v, want %v", c.String, got, c.Valid)
			continue
		}
		if c.Hex != nil {
			if got, _ := convertToHex(c.String); got != *c.Hex {
				t.Errorf("hex(%q) = %q, want %q", c.String, got, *c.Hex)
			}
		}
	}
	for _, c := range cases.DeltaE {
		a, _ := parseColor(c.A)
		b, _ := parseColor(c.B)
		if got := deltaE(a, b); math.Abs(got-c.DeltaE) > 1e-6 {
			t.Errorf("deltaE(%q, %q) = %v, want %v", c.A, c.B, got, c.DeltaE)
		}
	}
}
