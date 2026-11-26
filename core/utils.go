package core

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// toAbsolutePath converts both kinds of slashes to the platform separator and
// resolves the result against the current directory, as path.resolve does.
func toAbsolutePath(fileOrFolder string) string {
	converted := strings.NewReplacer(`\`, string(filepath.Separator), "/", string(filepath.Separator)).Replace(fileOrFolder)
	abs, err := filepath.Abs(converted)
	if err != nil {
		return converted
	}
	return abs
}

// tempDir returns the temporary directory as Node's os.tmpdir() does: without
// a trailing separator.
func tempDir() string {
	dir := os.TempDir()
	if len(dir) > 1 && strings.HasSuffix(dir, string(filepath.Separator)) {
		dir = dir[:len(dir)-1]
	}
	return dir
}

// UniqueIDGenerator creates identifiers for workspaces and telemetry events.
type UniqueIDGenerator interface {
	// LocallyUniqueID returns an identifier unique within the process, such
	// as "workspace1".
	LocallyUniqueID(prefix string) string
	// UniversallyUniqueID returns a random UUID.
	UniversallyUniqueID() string
}

// RuntimeUniqueIDGenerator numbers local identifiers from 1 and creates
// random version 4 UUIDs.
type RuntimeUniqueIDGenerator struct {
	mu      sync.Mutex
	counter int
}

// LocallyUniqueID returns prefix followed by the next number.
func (g *RuntimeUniqueIDGenerator) LocallyUniqueID(prefix string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.counter++
	return prefix + strconv.Itoa(g.counter)
}

// UniversallyUniqueID returns a random version 4 UUID.
func (g *RuntimeUniqueIDGenerator) UniversallyUniqueID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// FileSystem is the file system operations code analyzer uses for its
// temporary working folders.  Tests replace it with a fake.
type FileSystem interface {
	// MkdirAll creates a folder and any missing parents.
	MkdirAll(absPath string) error
	// MkdirTemp creates a new folder whose path is prefix followed by
	// random characters and returns its path.
	MkdirTemp(prefix string) (string, error)
	// RemoveAll removes a file or folder and everything in it.  A missing
	// path is not an error.
	RemoveAll(absPath string) error
}

// RealFileSystem is the operating system's file system.
type RealFileSystem struct{}

// MkdirAll creates a folder and any missing parents.
func (RealFileSystem) MkdirAll(absPath string) error {
	return os.MkdirAll(absPath, 0o777)
}

// MkdirTemp creates a new folder named prefix followed by random characters.
func (RealFileSystem) MkdirTemp(prefix string) (string, error) {
	return os.MkdirTemp(filepath.Dir(prefix), filepath.Base(prefix)+"*")
}

// RemoveAll removes a path and everything in it.
func (RealFileSystem) RemoveAll(absPath string) error {
	return os.RemoveAll(absPath)
}

// tempFolder manages the temporary working folders of one CodeAnalyzer.
// The root folder is created on first use.  Subfolders are removed when
// they are no longer needed unless they were marked to be kept.
type tempFolder struct {
	mu               sync.Mutex
	fileSystem       FileSystem
	rootFolderPrefix string
	rootFolder       string
	relPathsToKeep   map[string]bool
}

func newTempFolder(fileSystem FileSystem, rootFolderPath string) *tempFolder {
	return &tempFolder{
		fileSystem:       fileSystem,
		rootFolderPrefix: filepath.Join(rootFolderPath, "code-analyzer-"),
		relPathsToKeep:   map[string]bool{},
	}
}

func (t *tempFolder) getPath(segments ...string) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.rootFolder == "" {
		root, err := t.fileSystem.MkdirTemp(t.rootFolderPrefix)
		if err != nil {
			return "", err
		}
		t.rootFolder = root
	}
	return filepath.Join(append([]string{t.rootFolder}, segments...)...), nil
}

func (t *tempFolder) makeSubfolder(segments ...string) (string, error) {
	path, err := t.getPath(segments...)
	if err != nil {
		return "", err
	}
	if err := t.fileSystem.MkdirAll(path); err != nil {
		return "", err
	}
	return path, nil
}

// joinRel joins segments as path.join does, with "." for no segments.
func joinRel(segments []string) string {
	if len(segments) == 0 {
		return "."
	}
	return filepath.Join(segments...)
}

func (t *tempFolder) markToBeKept(segments ...string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for {
		t.relPathsToKeep[joinRel(segments)] = true
		if len(segments) == 0 {
			return
		}
		segments = segments[:len(segments)-1]
	}
}

func (t *tempFolder) isKept(segments ...string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.relPathsToKeep[joinRel(segments)]
}

func (t *tempFolder) removeIfNotKept(segments ...string) error {
	if t.isKept(segments...) {
		return nil
	}
	path, err := t.getPath(segments...)
	if err != nil {
		return err
	}
	return t.fileSystem.RemoveAll(path)
}

// removeRootIfNotKept removes the root folder, if it was created, unless
// something in it was marked to be kept.
func (t *tempFolder) removeRootIfNotKept() error {
	if t.isKept() {
		return nil
	}
	t.mu.Lock()
	root := t.rootFolder
	t.mu.Unlock()
	if root == "" {
		return nil
	}
	return t.fileSystem.RemoveAll(root)
}

// engineProgressAggregator averages the progress of several engines.
type engineProgressAggregator struct {
	mu          sync.Mutex
	engineNames []string
	percentages map[string]float64
}

func (a *engineProgressAggregator) reset(engineNames []string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.engineNames = nil
	a.percentages = map[string]float64{}
	for _, name := range engineNames {
		a.setLocked(name, 0)
	}
}

func (a *engineProgressAggregator) setProgressFor(engineName string, value float64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.setLocked(engineName, value)
}

func (a *engineProgressAggregator) setLocked(engineName string, value float64) {
	if a.percentages == nil {
		a.percentages = map[string]float64{}
	}
	if _, ok := a.percentages[engineName]; !ok {
		a.engineNames = append(a.engineNames, engineName)
	}
	a.percentages[engineName] = value
}

func (a *engineProgressAggregator) aggregatedProgressPercentage() float64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	sum := 0.0
	for _, name := range a.engineNames {
		sum += a.percentages[name]
	}
	count := len(a.engineNames)
	if count < 1 {
		count = 1
	}
	return sum / float64(count)
}
