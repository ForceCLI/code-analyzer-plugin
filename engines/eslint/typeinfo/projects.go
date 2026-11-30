package typeinfo

import (
	"os"
	"path/filepath"
	"sync"

	"github.com/microsoft/typescript-go/pkg/tsapi"
)

// Projects builds the program of each tsconfig.json once and keeps it
// while files of the project remain to be linted, as typescript-eslint's
// project service keeps a configured project for the files it opens.
type Projects struct {
	// Checkers is the number of type checkers of each program; 0 selects
	// the compiler's default.
	Checkers int
	// Files replaces the contents of files of the programs, by absolute
	// path.
	Files map[string]string

	cache    *tsapi.SourceFileCache
	mu       sync.Mutex
	projects map[string]*project
}

type project struct {
	once    sync.Once
	program *tsapi.Program
	// pending is the number of files still to be linted with the program;
	// the program is dropped when it reaches 0.
	pending int
}

// NewProjects returns an empty set of projects whose programs share the
// parsed lib files.
func NewProjects() *Projects {
	return &Projects{cache: tsapi.NewSourceFileCache(tsapi.IsBundledLibFile), projects: map[string]*project{}}
}

// NewProjectsWithCache returns an empty set of projects whose programs
// share the source files of cache.
func NewProjectsWithCache(cache *tsapi.SourceFileCache) *Projects {
	return &Projects{cache: cache, projects: map[string]*project{}}
}

// ConfigFileOf returns the tsconfig.json nearest to a file, as the project
// service finds it, or "".
func ConfigFileOf(file string) string {
	for dir := filepath.Dir(file); ; {
		config := filepath.Join(dir, "tsconfig.json")
		if info, err := os.Stat(config); err == nil && !info.IsDir() {
			return config
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// Expect records that a file of the project of config will be linted, so
// that the program is kept until Done is called for it.
func (p *Projects) Expect(config string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.entry(config).pending++
}

// Done records that a file that Expect counted has been linted. The
// program is dropped when no counted file remains.
func (p *Projects) Done(config string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if e, ok := p.projects[config]; ok {
		e.pending--
		if e.pending <= 0 {
			delete(p.projects, config)
		}
	}
}

func (p *Projects) entry(config string) *project {
	e, ok := p.projects[config]
	if !ok {
		e = &project{}
		p.projects[config] = e
	}
	return e
}

// Program returns the program of a tsconfig.json, building it on the
// first call. It returns nil when the configuration file cannot be read.
func (p *Projects) Program(config string) *tsapi.Program {
	p.mu.Lock()
	e := p.entry(config)
	p.mu.Unlock()
	e.once.Do(func() {
		e.program, _ = tsapi.NewProgram(tsapi.ProgramOptions{
			ConfigFile:    filepath.ToSlash(config),
			Checkers:      p.Checkers,
			Files:         p.Files,
			Cache:         p.cache,
			AdjustOptions: TypeScript5Defaults,
		})
	})
	return e.program
}

// TypeScript5Defaults gives the compiler options that a configuration
// leaves unset the default of TypeScript 5.9, which upstream's project
// service runs, where TypeScript 7 has another default and still supports
// the old one:
//
//   - strict is false (TypeScript 7: true);
//   - types includes every package of the type roots (TypeScript 7:
//     none), which ["*"] selects;
//   - without a target, TypeScript 5.9 targets ES5, whose default lib is
//     lib.d.ts (es5, dom, webworker.importscripts, scripthost). TypeScript
//     7 does not support the ES5 target and defaults to a recent one with
//     its lib, so the port keeps its target and sets the lib to the files
//     that lib.d.ts references. TypeScript 7's lib.dom.d.ts references
//     es2015, so the program still has the ES2015 declarations (Map, Set,
//     Symbol.iterator), which TypeScript 5.9's ES5 lib lacks.
func TypeScript5Defaults(options *tsapi.CompilerOptions) {
	if options.Strict == tsapi.TSUnknown {
		options.Strict = tsapi.TSFalse
	}
	if options.Types == nil {
		options.Types = []string{"*"}
	}
	if options.Target == 0 && options.Lib == nil && options.NoLib != tsapi.TSTrue {
		options.Lib = []string{"lib.es5.d.ts", "lib.dom.d.ts", "lib.webworker.importscripts.d.ts", "lib.scripthost.d.ts"}
	}
}
