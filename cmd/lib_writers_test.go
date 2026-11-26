package cmd

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ForceCLI/code-analyzer-plugin/core"
	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// Ports of upstream test/lib/writers/*.test.ts.

// ==== ConfigWriter.test.ts ====

func TestConfigFileWriterAcceptsAndOutputsValidFileFormats(t *testing.T) {
	for _, ext := range []string{".yaml", ".yml"} {
		t.Run("Accepts and outputs valid file format: *"+ext, func(t *testing.T) {
			fileSystem := stubNewFileSystem()
			validFile := "beep" + ext
			display := spyNewDisplay(true)
			writer, err := configWriterFromFile(validFile, display, fileSystem)
			if err != nil {
				t.Fatal(err)
			}

			result, err := writer.Write(stubConfigModel{})

			if err != nil {
				t.Fatal(err)
			}
			if !result {
				t.Error("Write returned false")
			}
			if events := display.getDisplayEvents(); len(events) != 0 {
				t.Errorf("got display events %v", events)
			}
			expected := []stubWriteFileCall{{file: validFile, contents: "# This is a leading comment\nResults formatted as " + string(formatRawYAML)}}
			if !reflect.DeepEqual(fileSystem.writeFileSyncCallHistory, expected) {
				t.Errorf("got %v, want %v", fileSystem.writeFileSyncCallHistory, expected)
			}
		})
	}
}

func TestConfigFileWriterOnlyOverwritesExistingFileAfterConfirmation(t *testing.T) {
	cases := []struct {
		name              string
		confirmation      bool
		expectedCallCount int
	}{
		{"Confirmation granted", true, 1},
		{"Confirmation denied", false, 0},
	}
	for _, c := range cases {
		t.Run("Only overwrites existing file after requesting user confirmation. Case: "+c.name, func(t *testing.T) {
			fileSystem := stubNewFileSystem()
			fileSystem.existsReturnValue = true
			display := spyNewDisplay(c.confirmation)
			writer, err := configWriterFromFile("code-analyzer.yml", display, fileSystem)
			if err != nil {
				t.Fatal(err)
			}

			result, err := writer.Write(stubConfigModel{})

			if err != nil {
				t.Fatal(err)
			}
			events := display.getDisplayEvents()
			if len(events) != 1 {
				t.Fatalf("got %d display events, want 1", len(events))
			}
			if result != c.confirmation {
				t.Errorf("got %v, want %v", result, c.confirmation)
			}
			// The user is asked to confirm the overwrite.
			if events[0].Type != spyEventConfirm {
				t.Errorf("got event type %v, want CONFIRM", events[0].Type)
			}
			if !strings.Contains(events[0].Data, "overwrite") {
				t.Errorf("prompt %q does not mention overwriting", events[0].Data)
			}
			if len(fileSystem.writeFileSyncCallHistory) != c.expectedCallCount {
				t.Errorf("got %d writes, want %d", len(fileSystem.writeFileSyncCallHistory), c.expectedCallCount)
			}
		})
	}
}

func TestConfigFileWriterRejectsInvalidFileFormat(t *testing.T) {
	invalidFile := "beep.txt"
	_, err := configWriterFromFile(invalidFile, spyNewDisplay(true), realFileSystem{})
	if err == nil || !strings.Contains(err.Error(), invalidFile) {
		t.Errorf("got error %v, want one that mentions %s", err, invalidFile)
	}
}

// ==== LogWriter.test.ts ====

func TestLogFileWriterWritesProperlyNamedFileToConfiguredFolder(t *testing.T) {
	tempFolder := t.TempDir()
	config, err := core.ConfigFromObject(engineapi.ObjectOf("log_folder", tempFolder), "")
	if err != nil {
		t.Fatal(err)
	}
	fixedDate := time.Date(2025, time.February, 20, 14, 30, 18, 14*int(time.Millisecond), time.Local)
	logWriter, err := logWriterFromConfig(config, engineapi.FixedClock{Time: fixedDate}, realFileSystem{})
	if err != nil {
		t.Fatal(err)
	}

	logWriter.WriteToLog("beep")
	logWriter.WriteToLog("boop")
	logWriter.WriteToLog("bop")
	logWriter.CloseLog()

	entries, err := os.ReadDir(tempFolder)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("got %d files in the log folder, want 1", len(entries))
	}
	if name := entries[0].Name(); name != "sfca-2025_02_20_14_30_18_014.log" {
		t.Errorf("got log file %s", name)
	}
	contents := libReadFile(t, filepath.Join(tempFolder, entries[0].Name()))
	for _, expected := range []string{"beep", "boop", "bop"} {
		if !strings.Contains(contents, expected) {
			t.Errorf("log %q does not contain %q", contents, expected)
		}
	}
}

// ==== ResultsWriter.test.ts ====

func TestResultsFileWriterAcceptsAndOutputsValidFileFormats(t *testing.T) {
	cases := []struct {
		ext    string
		format core.OutputFormat
	}{
		{".csv", core.OutputFormatCSV},
		{".html", core.OutputFormatHTML},
		{".htm", core.OutputFormatHTML},
		{".json", core.OutputFormatJSON},
		{".sarif", core.OutputFormatSARIF},
		{".sarif.json", core.OutputFormatSARIF},
		{".xml", core.OutputFormatXML},
	}
	for _, c := range cases {
		t.Run("Accepts and outputs valid file format: *"+c.ext, func(t *testing.T) {
			fileSystem := stubNewFileSystem()
			validFile := "beep" + c.ext
			writer, err := newResultsFileWriter(validFile, fileSystem)
			if err != nil {
				t.Fatal(err)
			}

			if err := writer.Write(stubFormattableResults{}); err != nil {
				t.Fatal(err)
			}

			expected := []stubWriteFileCall{{file: validFile, contents: "Results formatted as " + string(c.format)}}
			if !reflect.DeepEqual(fileSystem.writeFileSyncCallHistory, expected) {
				t.Errorf("got %v, want %v", fileSystem.writeFileSyncCallHistory, expected)
			}
		})
	}
}

// Upstream gives this test empty results; the Go writers see only the
// formatted output, so the same stub serves for empty and non-empty results.
func TestResultsFileWriterWritesFileEvenWhenResultsAreEmpty(t *testing.T) {
	fileSystem := stubNewFileSystem()
	writer, err := newResultsFileWriter("beep.csv", fileSystem)
	if err != nil {
		t.Fatal(err)
	}

	if err := writer.Write(stubFormattableResults{}); err != nil {
		t.Fatal(err)
	}

	expected := []stubWriteFileCall{{file: "beep.csv", contents: "Results formatted as " + string(core.OutputFormatCSV)}}
	if !reflect.DeepEqual(fileSystem.writeFileSyncCallHistory, expected) {
		t.Errorf("got %v, want %v", fileSystem.writeFileSyncCallHistory, expected)
	}
}

func TestResultsFileWriterRejectsInvalidFileFormat(t *testing.T) {
	invalidFile := "beep.txt"
	_, err := newResultsFileWriter(invalidFile, realFileSystem{})
	if err == nil || !strings.Contains(err.Error(), invalidFile) {
		t.Errorf("got error %v, want one that mentions %s", err, invalidFile)
	}
}

func TestCompositeResultsWriterDoesNothingWithoutFiles(t *testing.T) {
	fileSystem := stubNewFileSystem()
	writer, err := resultsWriterFromFiles([]string{}, fileSystem)
	if err != nil {
		t.Fatal(err)
	}

	if err := writer.Write(stubFormattableResults{}); err != nil {
		t.Fatal(err)
	}

	if len(fileSystem.writeFileSyncCallHistory) != 0 {
		t.Errorf("got writes %v", fileSystem.writeFileSyncCallHistory)
	}
}

func TestCompositeResultsWriterOutputsToAllFiles(t *testing.T) {
	fileSystem := stubNewFileSystem()
	expected := []stubWriteFileCall{
		{file: "beep.csv", contents: "Results formatted as " + string(core.OutputFormatCSV)},
		{file: "beep.xml", contents: "Results formatted as " + string(core.OutputFormatXML)},
		{file: "beep.json", contents: "Results formatted as " + string(core.OutputFormatJSON)},
	}
	writer, err := resultsWriterFromFiles([]string{"beep.csv", "beep.xml", "beep.json"}, fileSystem)
	if err != nil {
		t.Fatal(err)
	}

	if err := writer.Write(stubFormattableResults{}); err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(fileSystem.writeFileSyncCallHistory, expected) {
		t.Errorf("got %v, want %v", fileSystem.writeFileSyncCallHistory, expected)
	}
}

// ==== RulesWriter.test.ts ====

func TestRulesFileWriterRejectsInvalidFileFormat(t *testing.T) {
	invalidFile := "file.xml"
	_, err := newRulesFileWriter(invalidFile, realFileSystem{})
	if err == nil || !strings.Contains(err.Error(), invalidFile) {
		t.Errorf("got error %v, want one that mentions %s", err, invalidFile)
	}
}

func TestRulesFileWriterWritesToFilePath(t *testing.T) {
	cases := []struct {
		ext    string
		format core.OutputFormat
	}{
		{"json", core.OutputFormatJSON},
		{"csv", core.OutputFormatCSV},
	}
	for _, c := range cases {
		t.Run("Writes to a "+c.ext+" file path", func(t *testing.T) {
			fileSystem := stubNewFileSystem()
			outfilePath := filepath.Join("the", "results", "path", "file."+c.ext)
			writer, err := newRulesFileWriter(outfilePath, fileSystem)
			if err != nil {
				t.Fatal(err)
			}

			if err := writer.Write(stubEmptyRuleSelection{}); err != nil {
				t.Fatal(err)
			}

			expected := []stubWriteFileCall{{file: outfilePath, contents: "Rules formatted as " + string(c.format)}}
			if !reflect.DeepEqual(fileSystem.writeFileSyncCallHistory, expected) {
				t.Errorf("got %v, want %v", fileSystem.writeFileSyncCallHistory, expected)
			}
		})
	}
}

func TestCompositeRulesWriterDoesNothingWithoutFiles(t *testing.T) {
	fileSystem := stubNewFileSystem()
	writer, err := rulesWriterFromFiles([]string{}, fileSystem)
	if err != nil {
		t.Fatal(err)
	}

	if err := writer.Write(stubEmptyRuleSelection{}); err != nil {
		t.Fatal(err)
	}

	if len(fileSystem.writeFileSyncCallHistory) != 0 {
		t.Errorf("got writes %v", fileSystem.writeFileSyncCallHistory)
	}
}

func TestCompositeRulesWriterOutputsToAllFiles(t *testing.T) {
	fileSystem := stubNewFileSystem()
	expected := []stubWriteFileCall{
		{file: "outFile1.json", contents: "Rules formatted as " + string(core.OutputFormatJSON)},
		{file: "outFile2.json", contents: "Rules formatted as " + string(core.OutputFormatJSON)},
	}
	writer, err := rulesWriterFromFiles([]string{"outFile1.json", "outFile2.json"}, fileSystem)
	if err != nil {
		t.Fatal(err)
	}

	if err := writer.Write(stubEmptyRuleSelection{}); err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(fileSystem.writeFileSyncCallHistory, expected) {
		t.Errorf("got %v, want %v", fileSystem.writeFileSyncCallHistory, expected)
	}
}
