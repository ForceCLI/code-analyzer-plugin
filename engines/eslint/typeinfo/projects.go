package typeinfo

import (
	"embed"
	"os"
	"path/filepath"
	"sync"

	"github.com/microsoft/typescript-go/pkg/tsapi"
)

// Projects builds the program of each tsconfig.json once and keeps it
// until Drop is called for it, as typescript-eslint's project service
// keeps a configured project for the files it opens.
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
	// maxKept is the largest number of programs that were kept at the
	// same time.
	maxKept int
}

type project struct {
	once    sync.Once
	program *tsapi.Program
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

// ConfigFileOf returns the tsconfig.json nearest to a file, or "". The
// rule tests take the program of a case from it, as typescript-eslint's
// RuleTester takes the default project of its fixtures folder; the engine
// finds a file's project with ProjectLookup.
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

// Drop drops the program of a tsconfig.json, after the last file of its
// project has been linted. A later call of Program builds it again.
func (p *Projects) Drop(config string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.projects, config)
}

// MaxKept returns the largest number of programs that were kept at the
// same time: those for which Program was called and Drop was not.
func (p *Projects) MaxKept() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.maxKept
}

// Program returns the program of a tsconfig.json, building it on the
// first call after NewProjects or Drop. It returns nil when the
// configuration file cannot be read.
func (p *Projects) Program(config string) *tsapi.Program {
	p.mu.Lock()
	e, ok := p.projects[config]
	if !ok {
		e = &project{}
		p.projects[config] = e
		p.maxKept = max(p.maxKept, len(p.projects))
	}
	p.mu.Unlock()
	e.once.Do(func() {
		e.program = p.build(config)
	})
	return e.program
}

// build builds the program of a tsconfig.json with p's settings, without
// keeping it.
func (p *Projects) build(config string) *tsapi.Program {
	var es5Lib bool
	program, _ := tsapi.NewProgram(tsapi.ProgramOptions{
		ConfigFile: filepath.ToSlash(config),
		Checkers:   p.Checkers,
		Files:      p.Files,
		Cache:      p.cache,
		AdjustOptions: func(options *tsapi.CompilerOptions) {
			es5Lib = TypeScript5Defaults(options)
		},
		LibFiles: func(*tsapi.CompilerOptions) map[string]string {
			if es5Lib {
				return typeScript5ES5Lib()
			}
			return nil
		},
	})
	return program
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
//     that lib.d.ts references.
//
// It reports whether it set the lib. The program then reads TypeScript
// 5.9.3's versions of those files and of the decorators files that
// lib.es5.d.ts references (typeScript5ES5Lib), because TypeScript 7's
// differ: its lib.dom.d.ts references es2015, which declares Map, Set and
// Symbol.iterator. A configuration that sets target or lib keeps
// TypeScript 7's lib files.
func TypeScript5Defaults(options *tsapi.CompilerOptions) (es5Lib bool) {
	if options.Strict == tsapi.TSUnknown {
		options.Strict = tsapi.TSFalse
	}
	if options.Types == nil {
		options.Types = []string{"*"}
	}
	if options.Target == 0 && options.Lib == nil && options.NoLib != tsapi.TSTrue {
		options.Lib = []string{"lib.es5.d.ts", "lib.dom.d.ts", "lib.webworker.importscripts.d.ts", "lib.scripthost.d.ts"}
		return true
	}
	return false
}

// lib5 holds the lib files of TypeScript 5.9.3's ES5 default lib,
// unchanged; lib5_test.go checks their hashes.
//
//go:embed lib5/*.d.ts
var lib5 embed.FS

// typeScript5ES5Lib returns the files of lib5 by name. Programs share the
// map and must not change it.
var typeScript5ES5Lib = sync.OnceValue(func() map[string]string {
	entries, err := lib5.ReadDir("lib5")
	if err != nil {
		panic(err)
	}
	files := make(map[string]string, len(entries))
	for _, entry := range entries {
		data, err := lib5.ReadFile("lib5/" + entry.Name())
		if err != nil {
			panic(err)
		}
		files[entry.Name()] = string(data)
	}
	return files
})
