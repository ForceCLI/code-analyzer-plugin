package reactcompiler

import (
	"fmt"
	"os"
	"reflect"
	"regexp"
	"runtime"
	"sync"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// This file is eslint-plugin-react-hooks 7.1.1's shared/RunReactCompiler.ts:
// how the rules run the compiler on a file and keep the result for the
// other rules.

var (
	componentNamePatternESLint = regexp.MustCompile(`^[A-Z]`)
	hookNamePatternESLint      = regexp.MustCompile(`^use[A-Z0-9]`)
)

// mayContainReactCode reports whether a top-level statement of ESLint's
// tree could declare a component or hook; the compiler runs only then.
func mayContainReactCode(program *ast.Program) bool {
	if program == nil {
		return false
	}
	for _, node := range program.Body {
		if checkTopLevelNode(node) {
			return true
		}
	}
	return false
}

func isComponentOrHookName(name string) bool {
	return componentNamePatternESLint.MatchString(name) || hookNamePatternESLint.MatchString(name)
}

func checkTopLevelNode(node ast.Node) bool {
	if node == nil {
		return false
	}
	switch node.Type() {
	case "ComponentDeclaration", "HookDeclaration":
		return true
	}
	switch n := node.(type) {
	case *ast.ExportNamedDeclaration:
		if n.Declaration != nil {
			return checkTopLevelNode(n.Declaration)
		}
		return false
	case *ast.ExportDefaultDeclaration:
		decl := n.Declaration
		switch d := decl.(type) {
		case *ast.FunctionExpression, *ast.ArrowFunctionExpression:
			return true
		case *ast.FunctionDeclaration:
			if d.ID == nil {
				return true
			}
		}
		return checkTopLevelNode(decl)
	case *ast.FunctionDeclaration:
		// ESLint's trees never have the __componentDeclaration and
		// __hookDeclaration properties of hermes-parser's tree.
		if id, ok := n.ID.(*ast.Identifier); ok && id != nil && isComponentOrHookName(id.Name) {
			return true
		}
	case *ast.VariableDeclaration:
		for _, d := range n.Declarations {
			decl, ok := d.(*ast.VariableDeclarator)
			if !ok {
				continue
			}
			id, ok := decl.ID.(*ast.Identifier)
			if !ok || id == nil || decl.Init == nil {
				continue
			}
			switch decl.Init.(type) {
			case *ast.ArrowFunctionExpression, *ast.FunctionExpression:
				if isComponentOrHookName(id.Name) {
					return true
				}
			}
		}
	}
	return false
}

// FlowSuppression is a $FlowFixMe[code] comment ending on Line.
type FlowSuppression struct {
	Line int
	Code string
}

// RunCacheEntry is the result of running the compiler on a file with some
// rule options: the events that the compiler logged.
type RunCacheEntry struct {
	SourceCode       string
	Filename         string
	UserOpts         any
	FlowSuppressions []FlowSuppression
	Events           []LoggerEvent
}

var flowSuppressionRegex = regexp.MustCompile(`\$FlowFixMe\[([^\]]*)\]`)

func getFlowSuppressions(sourceCode *linter.SourceCode) []FlowSuppression {
	var results []FlowSuppression
	for _, comment := range sourceCode.GetAllComments() {
		for _, match := range flowSuppressionRegex.FindAllStringSubmatch(comment.Value, -1) {
			results = append(results, FlowSuppression{Line: comment.Loc.End.Line, Code: match[1]})
		}
	}
	return results
}

// runLogger is the logger that runReactCompilerImpl puts in the options:
// it records every event. When the rule options give a logger, upstream
// calls its logEvent first; a logger from JSON options has no logEvent
// function, so that call throws a TypeError, which ends the compilation
// before the event is recorded.
type runLogger struct {
	results       *RunCacheEntry
	userLoggerSet bool
}

func (l *runLogger) LogEvent(filename *string, event LoggerEvent) {
	if l.userLoggerSet {
		panic(fmt.Errorf("TypeError: userLogger?.logEvent is not a function"))
	}
	l.results.Events = append(l.results.Events, event)
}

// runReactCompilerImpl parses the file with the compiler's parser and runs
// the compiler as @babel/core runs the Babel plugin, recording the events.
// It panics with the *CompilerError that upstream's parsePluginOptions
// throws for invalid options, which makes the rule's create throw.
func runReactCompilerImpl(sourceCode *linter.SourceCode, filename string, userOpts any) *RunCacheEntry {
	options, err := ParsePluginOptions(MergeRuleOptions(userOpts))
	if err != nil {
		panic(err)
	}
	results := &RunCacheEntry{SourceCode: sourceCode.Text, Filename: filename, UserOpts: userOpts}
	logger := &runLogger{results: results, userLoggerSet: !jsvalue.IsNullish(options.Logger)}
	// Upstream also calls validateEnvironmentConfig on options.environment,
	// which parsePluginOptions has already parsed; parsing a parsed
	// configuration gives the same configuration, so that is not repeated.
	file, parseErr := babel.Parse(sourceCode.Text, filename)
	if parseErr != nil {
		return results
	}
	results.FlowSuppressions = getFlowSuppressions(sourceCode)
	func() {
		// transformFromAstSync's exceptions are ignored.
		defer func() { _ = recover() }()
		runBabelPlugin(file, sourceCode.Text, filename, options, logger)
	}()
	return results
}

// runBabelPlugin does what transformFromAstSync does with the compiler's
// Babel plugin: it builds the File (whose scope crawl may throw) and runs
// the plugin's Program visitor, which compiles the program.
func runBabelPlugin(ast *babel.Node, code, filename string, options *PluginOptions, logger Logger) {
	file, err := babel.NewFile(ast, code)
	if err != nil {
		panic(err)
	}
	pass := &CompilerPass{
		Opts:     babelPluginOptions(options),
		Logger:   logger,
		Filename: &filename,
		Comments: ast.Children("comments"),
		Code:     &code,
	}
	file.Traverse(babel.NewVisitor().Enter("Program", func(program *babel.NodePath, _ any) {
		CompileProgram(program, pass)
		// The plugin has no other visitor, so the rest of the traversal
		// does nothing.
		program.Stop()
	}), nil)
}

// babelPluginOptions are the options with which BabelPlugin.ts calls
// compileProgram. When NODE_ENV is "development", it turns on
// enableResetCacheOnSourceFileChanges unless an option turned it off.
//
// The plugin also turns on enableCustomTypeDefinitionForReanimated when
// enableReanimatedCheck is true and Babel runs the react-native-reanimated
// plugin or require.resolve finds the react-native-reanimated package from
// the plugin's folder. The rules run Babel with the compiler's plugin only,
// and code analyzer's node_modules folder, from which the plugin resolves
// modules, has no react-native-reanimated package, so the port never turns
// it on; a rule option can.
func babelPluginOptions(options *PluginOptions) *PluginOptions {
	reset := options.Environment.EnableResetCacheOnSourceFileChanges
	if os.Getenv("NODE_ENV") != "development" || reset != nil && !*reset {
		return options
	}
	opts := *options
	environment := *options.Environment
	on := true
	environment.EnableResetCacheOnSourceFileChanges = &on
	opts.Environment = &environment
	return &opts
}

// lruCache is RunReactCompiler.ts's LRUCache: the newest entry is at
// headIdx, then headIdx + 1 and so on, modulo the size.
//
// Upstream's get copies values[head + i] to values[head + i + 1] for
// increasing i, which fills the slots between the head and the found entry
// with copies of the old head, and counts the copies from the found entry's
// index rather than its distance from the head. The port moves the found
// entry to the head and the entries before it one slot back, as the code
// intends (testdata/differences.json, bug LRUCache).
type lruCache struct {
	values  []lruEntry
	headIdx int
}

type lruEntry struct {
	sentinel bool
	key      string
	value    *RunCacheEntry
}

func newLRUCache(size int) *lruCache {
	c := &lruCache{values: make([]lruEntry, size)}
	for i := range c.values {
		c.values[i].sentinel = true
	}
	return c
}

func (c *lruCache) get(key string) *RunCacheEntry {
	idx := -1
	for i, e := range c.values {
		if !e.sentinel && e.key == key {
			idx = i
			break
		}
	}
	if idx == c.headIdx {
		return c.values[c.headIdx].value
	} else if idx < 0 {
		return nil
	}
	entry := c.values[idx]
	n := len(c.values)
	for i := (idx - c.headIdx + n) % n; i > 0; i-- {
		c.values[(c.headIdx+i)%n] = c.values[(c.headIdx+i-1)%n]
	}
	c.values[c.headIdx] = entry
	return entry.value
}

func (c *lruCache) push(key string, value *RunCacheEntry) {
	n := len(c.values)
	c.headIdx = (c.headIdx - 1 + n) % n
	c.values[c.headIdx] = lruEntry{key: key, value: value}
}

// runCache is the module-level cache. Upstream's has 10 entries, which
// always hold the file being linted, since ESLint lints one file at a time.
// The engine lints a file in each of GOMAXPROCS goroutines, and the other
// goroutines can compile their files between two rules of a file, so the
// cache has two more entries for each goroutine; the cache only saves
// compiler runs, so its size changes no message. The mutex makes the
// goroutines use the cache one at a time. Compilations run outside it, in
// parallel: the process-wide counters (type ids, generated shape ids) are
// atomic, and their values in a file's compilation depend on the files
// compiled before it, as upstream's do on the order in which ESLint lints
// the files.
var runCache = struct {
	sync.Mutex
	lru *lruCache
}{lru: newLRUCache(10 + 2*runtime.GOMAXPROCS(0))}

// RunReactCompiler returns the compiler's events for a file and the rule
// options (context.options[0], nil when absent): from the cache when the
// file's text and the options are the same as those of the cached run,
// otherwise from a new run, which replaces the file's cached entry. Files
// without a top-level statement that may declare a component or hook get
// no events.
func RunReactCompiler(sourceCode *linter.SourceCode, filename string, userOpts any) *RunCacheEntry {
	runCache.Lock()
	entry := runCache.lru.get(filename)
	if entry != nil && entry.SourceCode == sourceCode.Text && reflect.DeepEqual(entry.UserOpts, userOpts) {
		runCache.Unlock()
		return entry
	}
	runCache.Unlock()
	var runEntry *RunCacheEntry
	if mayContainReactCode(sourceCode.AST) {
		runEntry = runReactCompilerImpl(sourceCode, filename, userOpts)
	} else {
		runEntry = &RunCacheEntry{SourceCode: sourceCode.Text, Filename: filename, UserOpts: userOpts}
	}
	runCache.Lock()
	defer runCache.Unlock()
	if entry != nil {
		*entry = *runEntry
	} else {
		runCache.lru.push(filename, runEntry)
	}
	copied := *runEntry
	return &copied
}
