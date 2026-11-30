package cmd

import (
	"bytes"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/core"
	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// joinedResultsDetailView is the detail view as it was before it wrote the
// violations in parts: the styled violations joined into one message, as
// upstream's ResultsDetailDisplayer logs them.
func joinedResultsDetailView(display Display, results *core.RunResults) {
	if results.ViolationCount() == 0 {
		return
	}
	display.DisplayLog("")
	violations := sortViolations(results.Violations())
	runDir := results.RunDirectory()
	display.DisplayLog(getMessage(bundleResultsViewer, "summary.shared.results-relative-to", runDir) + "\n")
	styled := make([]string, len(violations))
	for i, violation := range violations {
		styled[i] = styleViolation(violation, i, runDir)
	}
	display.DisplayLog(strings.Join(styled, "\n\n"))
	display.DisplayLog("")
}

// writeRecorder records the text of each write.
type writeRecorder struct {
	writes []string
}

func (w *writeRecorder) Write(p []byte) (int, error) {
	w.writes = append(w.writes, string(p))
	return len(p), nil
}

func (w *writeRecorder) String() string {
	return strings.Join(w.writes, "")
}

// detailViewOutput gives the stdout of view on a uxDisplay and the texts
// of its writes.
func detailViewOutput(env environment, view func(Display)) *writeRecorder {
	out := &writeRecorder{}
	view(newUXDisplay(newTerminalOutput(out, &bytes.Buffer{}, env), nil))
	return out
}

func TestResultsDetailDisplayer_writes_the_text_of_the_joined_view(t *testing.T) {
	longMessage := strings.Repeat("A long message. ", 10000)
	cases := []struct {
		name       string
		violations func(f *libResultsViewerFixture, fileA, fileZ string) []engineapi.Violation
	}{
		{"no violations", func(*libResultsViewerFixture, string, string) []engineapi.Violation { return nil }},
		{"one violation", func(f *libResultsViewerFixture, fileA, _ string) []engineapi.Violation {
			return []engineapi.Violation{libCreateViolation(f.rule1.Name, fileA, 3, 7)}
		}},
		{"many violations over several writes", func(f *libResultsViewerFixture, fileA, fileZ string) []engineapi.Violation {
			var violations []engineapi.Violation
			for i := range 3000 {
				file := fileA
				if i%3 == 0 {
					file = fileZ
				}
				rule := f.rule1.Name
				if i%5 == 0 {
					rule = f.rule2.Name
				}
				violations = append(violations, libCreateViolation(rule, file, i%40+1, i%7+1))
			}
			return violations
		}},
		{"resource URLs", func(f *libResultsViewerFixture, fileA, fileZ string) []engineapi.Violation {
			return []engineapi.Violation{
				libCreateViolation(f.rule1.Name, fileA, 1, 1, "https://one.url"),
				libCreateViolation(f.rule1.Name, fileZ, 2, 1, "https://one.url", "https://two.url"),
			}
		}},
		{"multiple locations", func(f *libResultsViewerFixture, fileA, fileZ string) []engineapi.Violation {
			violation := libCreateViolation(f.rule1.Name, fileA, 20, 1)
			violation.CodeLocations = append(violation.CodeLocations,
				engineapi.CodeLocation{File: fileZ, StartLine: 2, StartColumn: 1, EndColumn: engineapi.Int(7), Comment: "A comment"},
				engineapi.CodeLocation{File: fileA, StartLine: 1, StartColumn: 1, EndLine: engineapi.Int(3)},
			)
			violation.PrimaryLocationIndex = 1
			return []engineapi.Violation{violation, libCreateViolation(f.rule2.Name, fileZ, 5, 5)}
		}},
		{"long and multi-line messages", func(f *libResultsViewerFixture, fileA, fileZ string) []engineapi.Violation {
			long := libCreateViolation(f.rule1.Name, fileA, 1, 1)
			long.Message = longMessage
			multiLine := libCreateViolation(f.rule1.Name, fileZ, 1, 1)
			multiLine.Message = "first line\nsecond line\n\nfourth line"
			short := libCreateViolation(f.rule2.Name, fileZ, 9, 1)
			return []engineapi.Violation{long, multiLine, short}
		}},
	}
	envs := map[string]environment{
		"plain":   {vars: map[string]string{"NO_COLOR": "1"}},
		"colored": {vars: map[string]string{"FORCE_COLOR": "3"}},
	}
	for envName, env := range envs {
		for _, c := range cases {
			t.Run(envName+"/"+c.name, func(t *testing.T) {
				cliTableUseTheme(t, env)
				f := libNewResultsViewerFixture(t)
				fileA := libSampleCode(t, "fileA.cls")
				fileZ := libSampleCode(t, "fileZ.cls")
				f.engine1.setResultsToReturn(engineapi.EngineRunResults{Violations: c.violations(f, fileA, fileZ)})
				results := f.run(t, []string{libAnyFile(t)}, true)

				want := detailViewOutput(env, func(d Display) { joinedResultsDetailView(d, results) }).String()
				got := detailViewOutput(env, func(d Display) { resultsDetailDisplayer{display: d}.View(results) }).String()
				if got != want {
					t.Errorf("got %d bytes, want %d bytes of the joined view", len(got), len(want))
				}
				if results.ViolationCount() == 0 && got != "" {
					t.Errorf("wrote %q for no violations", got)
				}
			})
		}
	}
}

// The violations of the detail view are written to stdout in parts as
// they are styled, so that the text of millions of violations (about 3 GB
// for salesforcedx-vscode with -r eslint) is not held in memory.
func TestResultsDetailDisplayer_writes_the_violations_in_parts(t *testing.T) {
	env := environment{vars: map[string]string{"NO_COLOR": "1"}}
	cliTableUseTheme(t, env)
	f := libNewResultsViewerFixture(t)
	someFile := libSampleCode(t, "someFile.cls")
	long := libCreateViolation(f.rule1.Name, someFile, 1, 1)
	long.Message = strings.Repeat("x", 2*logChunkSize)
	violations := append(libRepeatViolation(libCreateViolation(f.rule1.Name, someFile, 2, 1), 5000), long)
	f.engine1.setResultsToReturn(engineapi.EngineRunResults{Violations: violations})
	results := f.run(t, []string{someFile}, false)

	out := detailViewOutput(env, func(d Display) { resultsDetailDisplayer{display: d}.View(results) })
	total := len(out.String())
	if len(out.writes) < 10 {
		t.Fatalf("%d bytes written in %d writes, want several", total, len(out.writes))
	}
	// A write holds at most logChunkSize bytes and the violation that
	// reaches that size.
	for i, write := range out.writes {
		if len(write) > logChunkSize+len(long.Message)+1000 {
			t.Errorf("write %d has %d bytes", i, len(write))
		}
		if len(write) > logChunkSize+1000 && !strings.Contains(write, long.Message) {
			t.Errorf("write %d has %d bytes without the long message", i, len(write))
		}
	}
}

// partsDisplay records the parts of each DisplayLogParts call.
type partsDisplay struct {
	spyDisplay
	parts [][]string
}

func (d *partsDisplay) DisplayLogParts(produce func(write func(text string))) {
	var parts []string
	produce(func(text string) { parts = append(parts, text) })
	d.parts = append(d.parts, parts)
}

// The detail view passes each violation to the display as a part of its
// own, rather than the text of all of them.
func TestResultsDetailDisplayer_passes_one_violation_per_part(t *testing.T) {
	f := libNewResultsViewerFixture(t)
	someFile := libSampleCode(t, "someFile.cls")
	f.engine1.setResultsToReturn(engineapi.EngineRunResults{Violations: libRepeatViolation(
		libCreateViolation(f.rule1.Name, someFile, 1, 1), 3)})
	results := f.run(t, []string{someFile}, false)
	display := &partsDisplay{}
	resultsDetailDisplayer{display: display}.View(results)
	if len(display.parts) != 1 {
		t.Fatalf("%d calls of DisplayLogParts", len(display.parts))
	}
	parts := display.parts[0]
	if len(parts) != 5 {
		t.Fatalf("%d parts, want 3 violations and 2 separators: %q", len(parts), parts)
	}
	for i, part := range parts {
		if i%2 == 1 {
			if part != "\n\n" {
				t.Errorf("part %d is %q, want the separator", i, part)
			}
			continue
		}
		if strings.Count(part, "=== ") != 1 {
			t.Errorf("part %d is not one violation: %q", i, part)
		}
	}
}
