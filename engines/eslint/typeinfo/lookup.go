package typeinfo

import (
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/microsoft/typescript-go/pkg/tsapi"
)

// ProjectLookup finds the project of a TypeScript file as typescript-eslint
// 8.74.0's project service does: it opens the file in TypeScript 5.9.3's
// ProjectService (openClientFile with tsconfigRootDir as the project root
// path) and lints it with the program of the file's default configured
// project (ProjectService.tryFindDefaultConfiguredProjectForOpenScriptInfo).
// A file without one is not parsed; code analyzer does not set
// allowDefaultProject. typescript-estree 8.74.0's retry by the path of a
// symlinked folder that a loaded project knows the file by is not ported.
//
// The search, for a file opened while no project is loaded:
//
//  1. The configuration file nearest to the file: in the file's folder and
//     then in each parent folder, tsconfig.json and then jsconfig.json. The
//     search stops after a folder named node_modules and, when the file's
//     folder is inside the project root path, at the project root path.
//  2. That project is the default when it contains the file. A composite
//     project or a solution (a configuration with "references" whose own
//     file list is empty) contains the files of its file list; another
//     project is loaded and contains the files of its program, which
//     include the files its files import.
//  3. Otherwise its project references, breadth first: each referenced
//     configuration in the order of "references", then the references of
//     those configurations. A referenced project is the default when its
//     file list has the file. A configuration with
//     disableReferencedProjectLoad loads none of its references.
//  4. Otherwise, unless the configuration sets disableSolutionSearching,
//     the next configuration file above it, found as in 1 starting in the
//     configuration's own folder (jsconfig.json beside a tsconfig.json),
//     goes through 2 to 4.
//
// A project that contains the file only as the source of one of its own
// project references (the file is in the file list of a configuration it
// references, directly or not) is the default only when the search finds
// no other.
//
// A configuration's compiler options, file list and project references
// come from tsapi.ParseConfig, which does not parse source files; a
// program is built only where the search needs the files that a
// configuration's files import, or whether a file is the source of a
// project reference.
type ProjectLookup struct {
	// Root is the project root path of the opened files: typescript-eslint
	// passes parserOptions.tsconfigRootDir, which upstream leaves at its
	// default, the current directory. With "" the search is not bounded.
	Root string

	programs *Projects
	mu       sync.Mutex
	configs  map[string]*projectConfig
}

// NewProjectLookup returns a lookup for files opened with a project root
// path.
func NewProjectLookup(root string) *ProjectLookup {
	return &ProjectLookup{Root: root, programs: NewProjects(), configs: map[string]*projectConfig{}}
}

// projectConfig is what the search reads of a configuration file.
type projectConfig struct {
	path string
	once sync.Once
	// exists is false when the configuration file cannot be read.
	exists bool
	// options are the compiler options of the configuration, following
	// "extends".
	options *tsapi.CompilerOptions
	// fileNames is the configuration's file list: "files", and the files
	// that "include" matches and "exclude" does not, following "extends".
	fileNames map[string]bool
	// hasReferences reports whether the configuration has a "references"
	// property; references are the configuration files it names.
	hasReferences bool
	references    []string

	programOnce sync.Once
	// programFiles are the files of the configuration's program, and
	// referenceSources those of them that are the sources of its project
	// references.
	programFiles, referenceSources map[string]bool
}

// DefaultProject returns the configuration file of the default configured
// project of a file, or "" when the project service finds none.
func (l *ProjectLookup) DefaultProject(file string) string {
	file = filepath.Clean(file)
	s := &projectSearch{lookup: l, file: filepath.ToSlash(file), checked: map[string]bool{}, matched: map[string]bool{}}
	for config := l.configFileLocation(filepath.Dir(file), ""); config != ""; config = l.configFileLocation(filepath.Dir(config), filepath.Base(config)) {
		c := l.config(config)
		if !c.exists {
			// A configuration that cannot be read has no files.
			continue
		}
		if s.project(c) || s.references(c, map[string]bool{}) {
			return s.found
		}
		if c.options.DisableSolutionSearching.IsTrue() {
			break
		}
	}
	return s.possibly
}

// configFileLocation ports ProjectService.forEachConfigFileLocation: the
// first tsconfig.json or jsconfig.json in dir and its parents. skip is the
// name of the configuration whose ancestor is searched for, which lives in
// dir: beside a tsconfig.json only jsconfig.json is searched, and beside
// another configuration neither.
func (l *ProjectLookup) configFileLocation(dir, skip string) string {
	inRoot := func(d string) bool { return containsPath(l.Root, d) }
	anyOK := l.Root == "" || !inRoot(dir)
	searchTS, searchJS := true, true
	if skip != "" {
		searchTS = false
		searchJS = strings.HasSuffix(skip, "tsconfig.json")
	}
	for {
		if searchTS && isFile(filepath.Join(dir, "tsconfig.json")) {
			return filepath.Join(dir, "tsconfig.json")
		}
		if searchJS && isFile(filepath.Join(dir, "jsconfig.json")) {
			return filepath.Join(dir, "jsconfig.json")
		}
		if filepath.Base(dir) == "node_modules" {
			return ""
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
		searchTS, searchJS = true, true
		if !anyOK && !inRoot(dir) {
			return ""
		}
	}
}

// containsPath reports whether path is root or inside it.
func containsPath(root, path string) bool {
	if root == "" {
		return false
	}
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(path))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// config returns the configuration of a file, reading it once.
func (l *ProjectLookup) config(path string) *projectConfig {
	l.mu.Lock()
	c, ok := l.configs[path]
	if !ok {
		c = &projectConfig{path: path}
		l.configs[path] = c
	}
	l.mu.Unlock()
	c.once.Do(c.read)
	return c
}

// read parses a configuration.
func (c *projectConfig) read() {
	if !isFile(c.path) {
		return
	}
	config, _ := tsapi.ParseConfig(filepath.ToSlash(c.path))
	if config == nil {
		return
	}
	c.exists = true
	c.options = config.CompilerOptions()
	c.fileNames = map[string]bool{}
	for _, name := range config.FileNames() {
		c.fileNames[name] = true
	}
	c.hasReferences = config.HasReferences()
	for _, ref := range config.ProjectReferences() {
		c.references = append(c.references, filepath.FromSlash(ref.ConfigFile))
	}
}

// composite reports whether the project service decides from the file
// list alone whether the project of a configuration contains a file
// (useConfigFileExistenceInfoForOptimizedLoading): a composite project or
// a solution.
func (c *projectConfig) composite() bool {
	return c.options.Composite.IsTrue() || len(c.fileNames) == 0 && c.hasReferences
}

// programHas reports whether the program of a configuration has a file.
func (l *ProjectLookup) programHas(c *projectConfig, file string) bool {
	l.readProgram(c)
	return c.programFiles[file]
}

// readProgram builds the program of a configuration once and keeps the
// paths of its files, not the program.
func (l *ProjectLookup) readProgram(c *projectConfig) {
	c.programOnce.Do(func() {
		c.programFiles = map[string]bool{}
		c.referenceSources = map[string]bool{}
		program := l.programs.build(c.path)
		if program == nil {
			return
		}
		for _, f := range program.SourceFiles() {
			name := f.FileName()
			c.programFiles[name] = true
			if program.IsSourceOfProjectReferenceRedirect(name) {
				c.referenceSources[name] = true
			}
		}
	})
}

// projectSearch is the search for the default project of one file.
type projectSearch struct {
	lookup *ProjectLookup
	file   string
	// checked are the configurations checked as the nearest configuration
	// or an ancestor, matched those checked as a reference.
	checked, matched map[string]bool
	found, possibly  string
}

// project checks the nearest configuration or an ancestor.
func (s *projectSearch) project(c *projectConfig) bool {
	if s.checked[c.path] {
		return false
	}
	s.checked[c.path] = true
	s.matched[c.path] = true
	if !c.fileNames[s.file] && (c.composite() || !s.lookup.programHas(c, s.file)) {
		return false
	}
	return s.isDefault(c)
}

// references checks the project references of a configuration breadth
// first, as forEachResolvedProjectReferenceProjectLoad does. seen holds the
// references visited in this walk.
func (s *projectSearch) references(c *projectConfig, seen map[string]bool) bool {
	if c.options.DisableReferencedProjectLoad.IsTrue() {
		// The project service then looks only at referenced projects that
		// are already loaded.
		return false
	}
	var children []*projectConfig
	for _, path := range c.references {
		if seen[path] {
			continue
		}
		child := s.lookup.config(path)
		if !child.exists {
			continue
		}
		if !s.matched[path] {
			s.matched[path] = true
			if child.fileNames[s.file] && s.isDefault(child) {
				return true
			}
		}
		seen[path] = true
		children = append(children, child)
	}
	for _, child := range children {
		if len(child.references) > 0 && s.references(child, seen) {
			return true
		}
	}
	return false
}

// isDefault records a project that contains the file: the default, or a
// possible default when the file is the source of one of its project
// references. Only a configuration with references needs its program for
// that.
func (s *projectSearch) isDefault(c *projectConfig) bool {
	if len(c.references) > 0 && s.lookup.isReferenceSource(c, s.file) {
		if s.possibly == "" {
			s.possibly = c.path
		}
		return false
	}
	s.found = c.path
	return true
}

// isReferenceSource reports whether a file of a configuration's program
// is the source of one of its project references
// (Program.IsSourceOfProjectReferenceRedirect).
func (l *ProjectLookup) isReferenceSource(c *projectConfig, file string) bool {
	l.readProgram(c)
	return c.referenceSources[file]
}
