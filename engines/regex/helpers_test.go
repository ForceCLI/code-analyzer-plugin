package regex

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

func testDataPath(t *testing.T, parts ...string) string {
	t.Helper()
	abs, err := filepath.Abs(filepath.Join(append([]string{"testdata"}, parts...)...))
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

func describeOptions(t *testing.T, workspace *engineapi.Workspace) engineapi.DescribeOptions {
	return engineapi.DescribeOptions{LogFolder: t.TempDir(), WorkingFolder: t.TempDir(), Workspace: workspace}
}

func runOptions(t *testing.T, workspace *engineapi.Workspace) engineapi.RunOptions {
	return engineapi.RunOptions{LogFolder: t.TempDir(), WorkingFolder: t.TempDir(), Workspace: workspace}
}

func workspace(id string, files []string, targets []string) *engineapi.Workspace {
	return engineapi.NewWorkspace(id, files, targets, nil)
}

var sampleDate = time.Date(2024, time.September, 1, 0, 0, 0, 0, time.UTC)

func location(file string, startLine, startColumn, endLine, endColumn int) []engineapi.CodeLocation {
	return []engineapi.CodeLocation{{
		File:        file,
		StartLine:   startLine,
		StartColumn: startColumn,
		EndLine:     engineapi.Int(endLine),
		EndColumn:   engineapi.Int(endColumn),
	}}
}

func violation(rule, message string, locations []engineapi.CodeLocation) engineapi.Violation {
	return engineapi.Violation{RuleName: rule, Message: message, CodeLocations: locations, PrimaryLocationIndex: 0}
}

// expectContainsEach checks that actual has the length of expected and
// contains each expected violation, as the upstream tests do with
// toHaveLength and toContainEqual.
func expectContainsEach(t *testing.T, actual, expected []engineapi.Violation) {
	t.Helper()
	if len(actual) != len(expected) {
		t.Errorf("got %d violations, expected %d: %s", len(actual), len(expected), describeViolations(actual))
	}
	for _, e := range expected {
		found := false
		for _, a := range actual {
			if reflect.DeepEqual(a, e) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("missing violation %s", describeViolations([]engineapi.Violation{e}))
		}
	}
}

func describeViolations(violations []engineapi.Violation) string {
	s := ""
	for _, v := range violations {
		for _, l := range v.CodeLocations {
			endLine, endColumn := -1, -1
			if l.EndLine != nil {
				endLine = *l.EndLine
			}
			if l.EndColumn != nil {
				endColumn = *l.EndColumn
			}
			s += "\n  " + v.RuleName + " " + filepath.Base(l.File) + " " +
				engineapi.JSString(l.StartLine) + ":" + engineapi.JSString(l.StartColumn) + "-" +
				engineapi.JSString(endLine) + ":" + engineapi.JSString(endColumn)
		}
	}
	return s
}
