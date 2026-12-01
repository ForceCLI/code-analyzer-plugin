package babel

import (
	"encoding/json"
	"os"
	"testing"
)

func TestIsValidIdentifier_and_ToIdentifier_answer_as_babel_types_does(t *testing.T) {
	data, err := os.ReadFile("testdata/types/identifiers.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name                  json.RawMessage `json:"name"`
		Valid                 bool            `json:"valid"`
		ValidName             bool            `json:"validName"`
		ValidInstalled        bool            `json:"validInstalled"`
		ToIdentifierBundled   string          `json:"toIdentifierBundled"`
		ToIdentifierInstalled json.RawMessage `json:"toIdentifierInstalled"`
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		// ParseJSON keeps lone surrogates, which encoding/json does not.
		nameValue, err := ParseJSON(string(c.Name))
		if err != nil {
			t.Fatal(err)
		}
		name := nameValue.(string)
		if got := Bundled.IsValidIdentifier(name, true); got != c.Valid {
			t.Errorf("isValidIdentifier(%s) = %v, want %v", c.Name, got, c.Valid)
		}
		if got := IsValidIdentifier(name); got != c.Valid {
			t.Errorf("IsValidIdentifier(%s) = %v, want %v", c.Name, got, c.Valid)
		}
		if got := Bundled.IsValidIdentifier(name, false); got != c.ValidName {
			t.Errorf("isValidIdentifier(%s, false) = %v, want %v", c.Name, got, c.ValidName)
		}
		if got := Installed.IsValidIdentifier(name, true); got != c.ValidInstalled {
			t.Errorf("installed isValidIdentifier(%s) = %v, want %v", c.Name, got, c.ValidInstalled)
		}
		if got := JSON(Bundled.ToIdentifier(name), false); got != JSON(c.ToIdentifierBundled, false) {
			t.Errorf("toIdentifier(%s) = %s, want %s", c.Name, got, JSON(c.ToIdentifierBundled, false))
		}
		if got := JSON(Installed.ToIdentifier(name), false); got != string(c.ToIdentifierInstalled) {
			t.Errorf("installed toIdentifier(%s) = %s, want %s", c.Name, got, c.ToIdentifierInstalled)
		}
	}
}
