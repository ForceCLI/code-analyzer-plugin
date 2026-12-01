package importplugin

import (
	"encoding/json"
	"os"
	"testing"
)

// TestDoctrineParse_matches_doctrine_tags_and_errors parses the comment
// values of testdata/doctrine_cases.json, which records what doctrine
// 2.1.0's parse(value, { unwrap: true }) returns for each (the title and
// description of each tag) or the message of the error it throws.
func TestDoctrineParse_matches_doctrine_tags_and_errors(t *testing.T) {
	data, err := os.ReadFile("testdata/doctrine_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Value       string `json:"value"`
		Description string `json:"description"`
		Error       string `json:"error"`
		Tags        []struct {
			Title       string  `json:"title"`
			Description *string `json:"description"`
		} `json:"tags"`
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		doc, ok := doctrineParse(c.Value)
		if c.Error != "" {
			if ok {
				t.Errorf("%q: doctrine throws %q, got %+v", c.Value, c.Error, doc)
			}
			continue
		}
		if !ok {
			t.Errorf("%q: got a throw, want %d tags", c.Value, len(c.Tags))
			continue
		}
		if doc.description != c.Description {
			t.Errorf("%q: description %q, want %q", c.Value, doc.description, c.Description)
		}
		if len(doc.tags) != len(c.Tags) {
			t.Errorf("%q: got tags %+v, want %d tags", c.Value, doc.tags, len(c.Tags))
			continue
		}
		for i, want := range c.Tags {
			got := doc.tags[i]
			if got.title != want.Title {
				t.Errorf("%q: tag %d title %q, want %q", c.Value, i, got.title, want.Title)
			}
			if want.Description == nil {
				if got.hasDescription {
					t.Errorf("%q: tag %d description %q, want null", c.Value, i, got.description)
				}
			} else if !got.hasDescription || got.description != *want.Description {
				t.Errorf("%q: tag %d description %q (set %v), want %q", c.Value, i, got.description, got.hasDescription, *want.Description)
			}
		}
	}
}

// TestTomDocParse_reads_the_status_line_up_to_the_first_blank_comment
// checks the TomDoc parser of src/exportMap/doc.js.
func TestTomDocParse_reads_the_status_line_up_to_the_first_blank_comment(t *testing.T) {
	tests := []struct {
		comments    []string
		title, desc string
	}{
		{[]string{" Deprecated: This function is terrible.", "", " With another line."}, "deprecated", "This function is terrible."},
		{[]string{" Deprecated: this is awful,", " use NotAsBadClass.", "", " Other."}, "deprecated", "this is awful, use NotAsBadClass."},
		{[]string{" Public: fine"}, "public", "fine"},
		{[]string{" Internal:", " later line"}, "internal", "later line"},
		{[]string{" deprecated: lower case"}, "", ""},
		{[]string{"   ", " Deprecated: after blank"}, "", ""},
	}
	for _, tt := range tests {
		doc := tomDocParse(tt.comments)
		if tt.title == "" {
			if doc != nil {
				t.Errorf("%q: got %+v, want none", tt.comments, doc)
			}
			continue
		}
		if doc == nil || len(doc.tags) != 1 || doc.tags[0].title != tt.title || doc.tags[0].description != tt.desc || doc.description != tt.desc {
			t.Errorf("%q: got %+v, want %s %q", tt.comments, doc, tt.title, tt.desc)
		}
	}
}
