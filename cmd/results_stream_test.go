package cmd

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/core"
)

// streamingStubResults writes its output only through
// WriteFormattedOutput.
type streamingStubResults struct{}

func (streamingStubResults) ToFormattedOutput(core.OutputFormat) (string, error) {
	return "", errors.New("ToFormattedOutput was called")
}

func (streamingStubResults) WriteFormattedOutput(w io.Writer, format core.OutputFormat) error {
	for _, part := range []string{"Results ", "formatted as ", string(format)} {
		if _, err := io.WriteString(w, part); err != nil {
			return err
		}
	}
	return nil
}

// The results file is written as the results are formatted, so that the
// text of millions of violations is not held before it is written.
func TestResultsFileWriter_writes_the_file_as_the_results_are_formatted(t *testing.T) {
	file := filepath.Join(t.TempDir(), "out.json")
	if err := os.WriteFile(file, []byte(strings.Repeat("x", 100)), 0o644); err != nil {
		t.Fatal(err)
	}
	writer, err := newResultsFileWriter(file, realFileSystem{})
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.Write(streamingStubResults{}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "Results formatted as JSON" {
		t.Errorf("file contains %q", got)
	}
}

// A file that cannot be created gives the error of WriteFile.
func TestResultsFileWriter_reports_a_file_that_cannot_be_created_as_WriteFile_does(t *testing.T) {
	file := filepath.Join(t.TempDir(), "missing", "out.json")
	writer, err := newResultsFileWriter(file, realFileSystem{})
	if err != nil {
		t.Fatal(err)
	}
	streamErr := writer.Write(streamingStubResults{})
	writeErr := realFileSystem{}.WriteFile(file, "")
	if streamErr == nil || writeErr == nil || streamErr.Error() != writeErr.Error() {
		t.Errorf("error %v, want %v", streamErr, writeErr)
	}
}
