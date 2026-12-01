package babel

import (
	"encoding/json"
	"os"
	"testing"
)

type codeFrameCase struct {
	Source string `json:"source"`
	Loc    struct {
		Start *struct {
			Line   *int `json:"line"`
			Column *int `json:"column"`
		} `json:"start"`
		End *struct {
			Line   *int `json:"line"`
			Column *int `json:"column"`
		} `json:"end"`
	} `json:"loc"`
	Opts struct {
		Message    *string `json:"message"`
		LinesAbove *int    `json:"linesAbove"`
		LinesBelow *int    `json:"linesBelow"`
	} `json:"opts"`
	Frame *string `json:"frame"`
	Error *string `json:"error"`
}

func loadCodeFrameCases(t *testing.T) (map[string]string, []codeFrameCase) {
	t.Helper()
	data, err := os.ReadFile("testdata/codeframe/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var recorded struct {
		Sources map[string]string `json:"sources"`
		Cases   []codeFrameCase   `json:"cases"`
	}
	if err := json.Unmarshal(data, &recorded); err != nil {
		t.Fatal(err)
	}
	return recorded.Sources, recorded.Cases
}

func (c codeFrameCase) arguments() (CodeFrameLocation, CodeFrameOptions) {
	var loc CodeFrameLocation
	if c.Loc.Start != nil {
		loc.Start = &CodeFramePosition{Line: c.Loc.Start.Line, Column: c.Loc.Start.Column}
	}
	if c.Loc.End != nil {
		loc.End = &CodeFramePosition{Line: c.Loc.End.Line, Column: c.Loc.End.Column}
	}
	opts := CodeFrameOptions{LinesAbove: c.Opts.LinesAbove, LinesBelow: c.Opts.LinesBelow}
	if c.Opts.Message != nil {
		opts.Message = *c.Opts.Message
	}
	return loc, opts
}

func TestCodeFrameColumns_with_the_marker_length_of_upstream_matches_the_recorded_frames(t *testing.T) {
	sources, cases := loadCodeFrameCases(t)
	for i, c := range cases {
		loc, opts := c.arguments()
		got, err := codeFrameColumns(sources[c.Source], loc, opts, true)
		if c.Error != nil {
			if err == nil || err.Error() != *c.Error {
				t.Errorf("case %d (%s): error %v, want %s", i, opts.Message, err, *c.Error)
			}
			continue
		}
		if err != nil {
			t.Errorf("case %d (%s): unexpected error %v", i, opts.Message, err)
			continue
		}
		if got != *c.Frame {
			t.Errorf("case %d (%s):\ngot:\n%s\nwant:\n%s", i, opts.Message, got, *c.Frame)
		}
	}
}

func TestCodeFrameColumns_matches_the_recorded_frames_of_single_and_two_line_locations(t *testing.T) {
	sources, cases := loadCodeFrameCases(t)
	for i, c := range cases {
		if c.Loc.Start != nil && c.Loc.End != nil && c.Loc.Start.Line != nil && c.Loc.End.Line != nil && *c.Loc.End.Line-*c.Loc.Start.Line >= 2 {
			continue
		}
		loc, opts := c.arguments()
		got, err := CodeFrameColumns(sources[c.Source], loc, opts)
		if c.Error != nil {
			if err == nil || err.Error() != *c.Error {
				t.Errorf("case %d (%s): error %v, want %s", i, opts.Message, err, *c.Error)
			}
			continue
		}
		if err != nil || got != *c.Frame {
			t.Errorf("case %d (%s):\ngot:\n%s (%v)\nwant:\n%s", i, opts.Message, got, err, *c.Frame)
		}
	}
}

func TestCodeFrameColumns_marks_each_middle_line_of_a_location_with_its_own_length(t *testing.T) {
	source := "line 1 \nline 2 x\nline 3 xx\nline 4 xxx\nline 5 xxxx\nline 6 xxxxx\n"
	got, err := CodeFrameColumns(source, CodeFrameLocation{
		Start: &CodeFramePosition{Line: IntPtr(2), Column: IntPtr(3)},
		End:   &CodeFramePosition{Line: IntPtr(5), Column: IntPtr(4)},
	}, CodeFrameOptions{LinesAbove: IntPtr(2), LinesBelow: IntPtr(3), Message: "m"})
	if err != nil {
		t.Fatal(err)
	}
	// Upstream marks lines 3 and 4 with 9 carets each, the length of line 3.
	want := "  1 | line 1 \n" +
		"> 2 | line 2 x\n" +
		"    |   ^^^^^^\n" +
		"> 3 | line 3 xx\n" +
		"    | ^^^^^^^^^\n" +
		"> 4 | line 4 xxx\n" +
		"    | ^^^^^^^^^^\n" +
		"> 5 | line 5 xxxx\n" +
		"    | ^^^^ m\n" +
		"  6 | line 6 xxxxx\n" +
		"  7 |"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}
