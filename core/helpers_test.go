package core

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// packageRoot is the absolute path of testdata, which mirrors the upstream
// package root: the tests run in it, so relative paths such as
// "test/config.test.ts" resolve as they do upstream.
var packageRoot string

// testDir is the absolute path of testdata/test, the upstream __dirname of
// the test files.
var testDir string

func TestMain(m *testing.M) {
	abs, err := filepath.Abs("testdata")
	if err != nil {
		panic(err)
	}
	packageRoot = abs
	testDir = filepath.Join(abs, "test")
	if err := os.Chdir(packageRoot); err != nil {
		panic(err)
	}
	resetDefaultConfig()
	os.Exit(m.Run())
}

// fixedUniqueIDGenerator returns the same identifiers every time.
type fixedUniqueIDGenerator struct{}

func (fixedUniqueIDGenerator) LocallyUniqueID(string) string { return "FixedId" }
func (fixedUniqueIDGenerator) UniversallyUniqueID() string   { return "FixedUUID" }

// fakeFileSystem records the folders code analyzer creates and removes
// without touching the disk.
type fakeFileSystem struct {
	mu                 sync.Mutex
	counter            int
	files              map[string]bool
	mkdirCallHistory   []string
	mkdtempCallHistory []string
	rmCallHistory      []string
}

func newFakeFileSystem() *fakeFileSystem {
	return &fakeFileSystem{files: map[string]bool{}}
}

func (f *fakeFileSystem) MkdirAll(absPath string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.mkdirCallHistory = append(f.mkdirCallHistory, absPath)
	f.files[absPath] = true
	return nil
}

func (f *fakeFileSystem) MkdirTemp(prefix string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.mkdtempCallHistory = append(f.mkdtempCallHistory, prefix)
	path := fmt.Sprintf("%s%d", prefix, f.counter)
	f.counter++
	f.files[path] = true
	return path, nil
}

func (f *fakeFileSystem) RemoveAll(absPath string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rmCallHistory = append(f.rmCallHistory, absPath)
	delete(f.files, absPath)
	for entry := range f.files {
		if strings.HasPrefix(entry, absPath+string(filepath.Separator)) {
			delete(f.files, entry)
		}
	}
	return nil
}

func (f *fakeFileSystem) hasFile(path string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.files[path]
}

func (f *fakeFileSystem) created() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string{}, f.mkdirCallHistory...)
}

func (f *fakeFileSystem) removed() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string{}, f.rmCallHistory...)
}

// eventRecorder collects the events of a CodeAnalyzer.
type eventRecorder struct {
	mu     sync.Mutex
	events []Event
}

func recordEvents(analyzer *CodeAnalyzer, eventTypes ...EventType) *eventRecorder {
	recorder := &eventRecorder{}
	for _, eventType := range eventTypes {
		analyzer.OnEvent(eventType, func(event Event) {
			recorder.mu.Lock()
			defer recorder.mu.Unlock()
			recorder.events = append(recorder.events, event)
		})
	}
	return recorder
}

func (r *eventRecorder) all() []Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Event{}, r.events...)
}

func (r *eventRecorder) logEvents() []LogEvent {
	var result []LogEvent
	for _, e := range r.all() {
		if le, ok := e.(LogEvent); ok {
			result = append(result, le)
		}
	}
	return result
}

func (r *eventRecorder) engineLogEvents() []EngineLogEvent {
	var result []EngineLogEvent
	for _, e := range r.all() {
		if le, ok := e.(EngineLogEvent); ok {
			result = append(result, le)
		}
	}
	return result
}

func containsStr(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}

func mustNoErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func expectErrContains(t *testing.T, err error, substring string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected an error containing %q, got none", substring)
	}
	if !strings.Contains(err.Error(), substring) {
		t.Fatalf("expected error containing:\n%s\ngot:\n%s", substring, err.Error())
	}
}

func intp(n int) *int { return &n }
