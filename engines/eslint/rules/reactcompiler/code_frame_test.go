package reactcompiler

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// codeFrameDifference is a code frame that the port prints differently from
// @babel/code-frame, because upstream gives the middle lines of a location
// of three or more lines the marker length of the location's second line
// (decision 8 of CHECKLIST.md).
type codeFrameDifference struct {
	Source   string            `json:"source"`
	Start    CodeFramePosition `json:"start"`
	End      CodeFramePosition `json:"end"`
	Message  string            `json:"message"`
	Upstream string            `json:"upstream"`
	Port     string            `json:"port"`
}

// TestCodeFrameColumns_matches_the_recorded_frames_except_the_documented_middle_lines
// prints every code frame of testdata/errors.json with the default
// CodeFrameColumns. A frame may differ from upstream only if its location
// spans three or more lines; each such frame is listed with upstream's and
// the port's output in testdata/code-frame-differences.json. Set
// UPDATE_CODE_FRAME_DIFFERENCES=1 to rewrite that file.
func TestCodeFrameColumns_matches_the_recorded_frames_except_the_documented_middle_lines(t *testing.T) {
	rec := loadRecordedErrors(t)
	var got []codeFrameDifference
	for _, f := range rec.Frames {
		out, err := CodeFrameColumns(rec.Sources[f.Source], f.Start, f.End,
			CodeFrameOptions{Message: f.Message, LinesAbove: f.LinesAbove, LinesBelow: f.LinesBelow})
		if f.Error != nil {
			if err == nil {
				t.Errorf("%s %d:%d-%d:%d: no error, want %q", f.Source, f.Start.Line, f.Start.Column, f.End.Line, f.End.Column, *f.Error)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s %d:%d-%d:%d: %v", f.Source, f.Start.Line, f.Start.Column, f.End.Line, f.End.Column, err)
			continue
		}
		if out == f.Output {
			continue
		}
		if f.End.Line-f.Start.Line < 2 {
			t.Errorf("%s %d:%d-%d:%d: frame differs for a location of fewer than three lines\n got %q\nwant %q",
				f.Source, f.Start.Line, f.Start.Column, f.End.Line, f.End.Column, out, f.Output)
			continue
		}
		got = append(got, codeFrameDifference{Source: f.Source, Start: f.Start, End: f.End, Message: f.Message, Upstream: f.Output, Port: out})
	}
	path := filepath.Join("testdata", "code-frame-differences.json")
	if os.Getenv("UPDATE_CODE_FRAME_DIFFERENCES") != "" {
		data, err := json.MarshalIndent(got, "", "\t")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var want []codeFrameDifference
	loadJSON(t, "code-frame-differences.json", &want)
	if len(got) != len(want) {
		t.Fatalf("%d frames differ from upstream, %d documented", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("difference %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}
