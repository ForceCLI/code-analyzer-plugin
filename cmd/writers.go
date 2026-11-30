package cmd

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ForceCLI/code-analyzer-plugin/core"
)

// FileSystem is the file access of the writers.  Tests replace it.
type FileSystem interface {
	Exists(file string) bool
	WriteFile(file, contents string) error
	CreateWriteStream(file string) (WriteStream, error)
}

// WriteStream is a file being written.
type WriteStream interface {
	Write(content string)
	End()
}

type realFileSystem struct{}

func (realFileSystem) Exists(file string) bool {
	_, err := os.Lstat(file)
	return err == nil
}

func (realFileSystem) WriteFile(file, contents string) error {
	if err := os.WriteFile(file, []byte(contents), 0o666); err != nil {
		return nodeFSError("open", file, err)
	}
	return nil
}

// CreateFile creates or truncates a file, as WriteFile does.
func (realFileSystem) CreateFile(file string) (io.WriteCloser, error) {
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o666)
	if err != nil {
		return nil, nodeFSError("open", file, err)
	}
	return f, nil
}

func (realFileSystem) CreateWriteStream(file string) (WriteStream, error) {
	f, err := os.Create(file)
	if err != nil {
		return nil, nodeFSError("open", file, err)
	}
	return &fileWriteStream{file: f}, nil
}

type fileWriteStream struct {
	file *os.File
}

func (s *fileWriteStream) Write(content string) {
	s.file.WriteString(content)
}

func (s *fileWriteStream) End() {
	s.file.Close()
}

// formattable is what can be written to an output file: results or a rule
// selection.
type formattable interface {
	ToFormattedOutput(format core.OutputFormat) (string, error)
}

// ResultsWriter writes run results.
type ResultsWriter interface {
	Write(results formattable) error
}

type compositeResultsWriter struct {
	writers []ResultsWriter
}

func (c compositeResultsWriter) Write(results formattable) error {
	for _, w := range c.writers {
		if err := w.Write(results); err != nil {
			return err
		}
	}
	return nil
}

func resultsWriterFromFiles(files []string, fileSystem FileSystem) (compositeResultsWriter, error) {
	var writers []ResultsWriter
	for _, file := range files {
		w, err := newResultsFileWriter(file, fileSystem)
		if err != nil {
			return compositeResultsWriter{}, err
		}
		writers = append(writers, w)
	}
	return compositeResultsWriter{writers: writers}, nil
}

type resultsFileWriter struct {
	file       string
	format     core.OutputFormat
	fileSystem FileSystem
}

func newResultsFileWriter(file string, fileSystem FileSystem) (*resultsFileWriter, error) {
	ext := strings.ToLower(filepath.Ext(file))
	var format core.OutputFormat
	switch {
	case ext == ".csv":
		format = core.OutputFormatCSV
	case ext == ".html" || ext == ".htm":
		format = core.OutputFormatHTML
	case ext == ".sarif" || strings.HasSuffix(strings.ToLower(file), ".sarif.json"):
		format = core.OutputFormatSARIF
	case ext == ".json":
		format = core.OutputFormatJSON
	case ext == ".xml":
		format = core.OutputFormatXML
	default:
		return nil, newPlainError(getMessage(bundleResultsWriter, "error.unrecognized-file-format", file))
	}
	return &resultsFileWriter{file: file, format: format, fileSystem: fileSystem}, nil
}

// streamingFormattable is a formattable that can also write its output to a
// writer as the output is produced.
type streamingFormattable interface {
	formattable
	WriteFormattedOutput(w io.Writer, format core.OutputFormat) error
}

// fileCreator is a FileSystem that can create a file to write to.
type fileCreator interface {
	CreateFile(file string) (io.WriteCloser, error)
}

func (w *resultsFileWriter) Write(results formattable) error {
	if streaming, ok := results.(streamingFormattable); ok {
		if creator, ok := w.fileSystem.(fileCreator); ok {
			return w.stream(streaming, creator)
		}
	}
	output, err := results.ToFormattedOutput(w.format)
	if err != nil {
		return err
	}
	return w.fileSystem.WriteFile(w.file, output)
}

// stream writes the results to the file as they are formatted. An error
// in writing is reported as WriteFile reports it.
func (w *resultsFileWriter) stream(results streamingFormattable, creator fileCreator) error {
	file, err := creator.CreateFile(w.file)
	if err != nil {
		return err
	}
	err = results.WriteFormattedOutput(file, w.format)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		if _, ok := err.(*os.PathError); ok {
			return nodeFSError("open", w.file, err)
		}
		return err
	}
	return nil
}

// RulesWriter writes a rule selection.
type RulesWriter interface {
	Write(rules formattable) error
}

type compositeRulesWriter struct {
	writers []RulesWriter
}

func (c compositeRulesWriter) Write(rules formattable) error {
	for _, w := range c.writers {
		if err := w.Write(rules); err != nil {
			return err
		}
	}
	return nil
}

func rulesWriterFromFiles(files []string, fileSystem FileSystem) (compositeRulesWriter, error) {
	var writers []RulesWriter
	for _, file := range files {
		w, err := newRulesFileWriter(file, fileSystem)
		if err != nil {
			return compositeRulesWriter{}, err
		}
		writers = append(writers, w)
	}
	return compositeRulesWriter{writers: writers}, nil
}

type rulesFileWriter struct {
	file       string
	format     core.OutputFormat
	fileSystem FileSystem
}

func newRulesFileWriter(file string, fileSystem FileSystem) (*rulesFileWriter, error) {
	var format core.OutputFormat
	switch strings.ToLower(filepath.Ext(file)) {
	case ".json":
		format = core.OutputFormatJSON
	case ".csv":
		format = core.OutputFormatCSV
	default:
		return nil, newPlainError(getMessage(bundleRulesWriter, "error.unrecognized-file-format", file))
	}
	return &rulesFileWriter{file: file, format: format, fileSystem: fileSystem}, nil
}

func (w *rulesFileWriter) Write(rules formattable) error {
	output, err := rules.ToFormattedOutput(w.format)
	if err != nil {
		return err
	}
	return w.fileSystem.WriteFile(w.file, output)
}

// ConfigWriter writes a configuration model and reports whether it wrote
// it.
type ConfigWriter interface {
	Write(model ConfigModel) (bool, error)
}

type configFileWriter struct {
	file       string
	format     configOutputFormat
	display    Display
	fileSystem FileSystem
}

func configWriterFromFile(file string, display Display, fileSystem FileSystem) (*configFileWriter, error) {
	switch strings.ToLower(filepath.Ext(file)) {
	case ".yaml", ".yml":
		return &configFileWriter{file: file, format: formatRawYAML, display: display, fileSystem: fileSystem}, nil
	}
	return nil, newPlainError(getMessage(bundleConfigWriter, "error.unrecognized-file-format", file))
}

// Write writes the file when it does not exist or when the user confirms
// that it may be overwritten.
func (w *configFileWriter) Write(model ConfigModel) (bool, error) {
	if w.fileSystem.Exists(w.file) && !w.display.Confirm(getMessage(bundleConfigWriter, "prompt.overwrite-existing-file", w.file)) {
		return false, nil
	}
	output, err := model.ToFormattedOutput(w.format)
	if err != nil {
		return false, err
	}
	if err := w.fileSystem.WriteFile(w.file, output); err != nil {
		return false, err
	}
	return true, nil
}

// Clock returns the current time.  Tests replace it.
type Clock interface {
	Now() time.Time
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

// LogWriter writes the log file of a run.
type LogWriter interface {
	WriteToLog(message string)
	LogDestination() string
	CloseLog()
}

type logFileWriter struct {
	stream      WriteStream
	destination string
}

// logWriterFromConfig opens a log file named after the current time in the
// configured log folder.
func logWriterFromConfig(config *core.CodeAnalyzerConfig, clock Clock, fileSystem FileSystem) (*logFileWriter, error) {
	logFile := filepath.Join(config.LogFolder(), "sfca-"+formatToDateTimeString(clock.Now())+".log")
	stream, err := fileSystem.CreateWriteStream(logFile)
	if err != nil {
		return nil, err
	}
	return &logFileWriter{stream: stream, destination: logFile}, nil
}

func (w *logFileWriter) WriteToLog(message string) { w.stream.Write(message) }

func (w *logFileWriter) LogDestination() string { return w.destination }

func (w *logFileWriter) CloseLog() { w.stream.End() }

// formatToDateTimeString formats a local time as YYYY_MM_DD_HH_mm_ss_SSS.
func formatToDateTimeString(t time.Time) string {
	return fmt.Sprintf("%s_%03d", t.Format("2006_01_02_15_04_05"), t.Nanosecond()/int(time.Millisecond))
}
