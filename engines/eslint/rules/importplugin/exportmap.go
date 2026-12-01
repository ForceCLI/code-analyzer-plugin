package importplugin

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/dlclark/regexp2"
	"github.com/octoberswimmer/skyfire/estree"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// lookup is the result of ExportMap#get: a value, null (the export comes
// from an ignored module) or undefined (no such export).
type lookup int

const (
	lookupUndefined lookup = iota
	lookupNull
	lookupFound
)

// exportMeta is the metadata ExportMap keeps for an export. namespace is
// set for exports of an imported namespace (import * as ns; export { ns }),
// whose namespace property gives the ExportMap of that module.
type exportMeta struct {
	namespace func() *exportMap
	// doc is the doc comment of the export (src/exportMap/doc.js).
	doc *exportDoc
}

// exportImportDeclaration is a declaration of a module that ExportMap#imports
// lists (captureDependency.js): its source's value and line, whether it
// imports types only, the names it imports (an ImportSpecifier's imported
// name, or the type of a default or namespace specifier), and whether it
// is an import() expression.
type exportImportDeclaration struct {
	value                string
	line                 int
	isOnlyImportingTypes bool
	importedSpecifiers   []string
	dynamic              bool
}

// exportImport is an entry of ExportMap#imports: the ExportMap of an
// imported module and the declarations that import it.
type exportImport struct {
	getter       func() *exportMap
	declarations []*exportImportDeclaration
}

// reexport is an entry of ExportMap#reexports.
type reexport struct {
	local     string
	getImport func() *exportMap
}

// orderedMap is a JavaScript Map from names to values in insertion order.
type orderedMap[V any] struct {
	keys   []string
	values map[string]V
}

func (m *orderedMap[V]) set(key string, v V) {
	if m.values == nil {
		m.values = map[string]V{}
	}
	if _, ok := m.values[key]; !ok {
		m.keys = append(m.keys, key)
	}
	m.values[key] = v
}

func (m *orderedMap[V]) get(key string) (V, bool) {
	v, ok := m.values[key]
	return v, ok
}

func (m *orderedMap[V]) has(key string) bool {
	_, ok := m.values[key]
	return ok
}

func (m *orderedMap[V]) size() int { return len(m.keys) }

// parseError is an error of parsing an imported module.
type parseError struct {
	message      string
	line, column int
}

// exportMap ports ExportMap of eslint-plugin-import 2.32.0
// (src/exportMap/index.js): the exports of a module.
type exportMap struct {
	path         string
	namespace    orderedMap[*exportMeta]
	reexports    orderedMap[reexport]
	dependencies []func() *exportMap
	// imports are the modules that the module imports, by resolved path,
	// with the modules of export declarations with a source and of
	// import() expressions with a string literal.
	imports orderedMap[*exportImport]
	// doc is the doc comment of the module: the first block comment
	// with a @module tag.
	doc    *exportDoc
	errors []parseError
	// parseGoal is "ambiguous" or "Module".
	parseGoal string
}

// visiting holds the lookups in progress: a module's path, and for
// lookups of a name the name after it. Upstream recurses through cycles
// of export * and of re-exports without a stop and exceeds the JavaScript
// call stack (RangeError); the port treats a module that the lookup is
// already visiting as contributing nothing. Entries are removed when a
// lookup returns, so a module reached twice without a cycle counts twice,
// as upstream counts it.
type visiting map[string]bool

func (v visiting) enter(key string) bool {
	if v[key] {
		return false
	}
	v[key] = true
	return true
}

func lookupKey(path, name string) string { return path + "\x00" + name }

func (m *exportMap) size(v visiting) int {
	if v == nil {
		v = visiting{}
	}
	if !v.enter(m.path) {
		return 0
	}
	defer delete(v, m.path)
	size := m.namespace.size() + m.reexports.size()
	for _, dep := range m.dependencies {
		if d := dep(); d != nil {
			size += d.size(v)
		}
	}
	return size
}

func (m *exportMap) has(name string, v visiting) bool {
	if v == nil {
		v = visiting{}
	}
	key := lookupKey(m.path, name)
	if !v.enter(key) {
		return false
	}
	defer delete(v, key)
	if m.namespace.has(name) || m.reexports.has(name) {
		return true
	}
	if name != "default" {
		for _, dep := range m.dependencies {
			inner := dep()
			if inner == nil {
				continue
			}
			if inner.has(name, v) {
				return true
			}
		}
	}
	return false
}

// hasDeep ports ExportMap#hasDeep: whether the name resolves, and the
// modules on the way.
func (m *exportMap) hasDeep(name string, v visiting) (bool, []*exportMap) {
	if v == nil {
		v = visiting{}
	}
	key := lookupKey(m.path, name)
	if !v.enter(key) {
		return false, []*exportMap{m}
	}
	defer delete(v, key)
	if m.namespace.has(name) {
		return true, []*exportMap{m}
	}
	if re, ok := m.reexports.get(name); ok {
		imported := re.getImport()
		if imported == nil {
			return true, []*exportMap{m}
		}
		if imported.path == m.path && re.local == name {
			return false, []*exportMap{m}
		}
		found, path := imported.hasDeep(re.local, v)
		return found, append([]*exportMap{m}, path...)
	}
	if name != "default" {
		for _, dep := range m.dependencies {
			inner := dep()
			if inner == nil {
				return true, []*exportMap{m}
			}
			if inner.path == m.path {
				continue
			}
			if found, path := inner.hasDeep(name, v); found {
				return true, append([]*exportMap{m}, path...)
			}
		}
	}
	return false, []*exportMap{m}
}

func (m *exportMap) get(name string, v visiting) (*exportMeta, lookup) {
	if v == nil {
		v = visiting{}
	}
	key := lookupKey(m.path, name)
	if !v.enter(key) {
		return nil, lookupUndefined
	}
	defer delete(v, key)
	if meta, ok := m.namespace.get(name); ok {
		return meta, lookupFound
	}
	if re, ok := m.reexports.get(name); ok {
		imported := re.getImport()
		if imported == nil {
			return nil, lookupNull
		}
		if imported.path == m.path && re.local == name {
			return nil, lookupUndefined
		}
		return imported.get(re.local, v)
	}
	if name != "default" {
		for _, dep := range m.dependencies {
			inner := dep()
			if inner == nil || inner.path == m.path {
				continue
			}
			if meta, result := inner.get(name, v); result != lookupUndefined {
				return meta, result
			}
		}
	}
	return nil, lookupUndefined
}

// hasDefault ports ExportMap#hasDefault: get('default') != null.
func (m *exportMap) hasDefault() bool {
	_, result := m.get("default", nil)
	return result == lookupFound
}

// names ports the names ExportMap#forEach visits, in order.
func (m *exportMap) names(v visiting) []string {
	if v == nil {
		v = visiting{}
	}
	if !v.enter(m.path) {
		return nil
	}
	defer delete(v, m.path)
	names := append([]string{}, m.namespace.keys...)
	names = append(names, m.reexports.keys...)
	for _, dep := range m.dependencies {
		d := dep()
		if d == nil {
			continue
		}
		for _, n := range d.names(v) {
			if n != "default" {
				names = append(names, n)
			}
		}
	}
	return names
}

// reportErrors ports ExportMap#reportErrors.
func (m *exportMap) reportErrors(ctx *linter.RuleContext, source ast.Node) {
	var parts []string
	for _, e := range m.errors {
		parts = append(parts, fmt.Sprintf("%s (%d:%d)", e.message, e.line, e.column))
	}
	value, _ := literalValue(source)
	ctx.Report(linter.ReportDescriptor{Node: source, Message: "Parse errors in imported module '" + value + "': " + strings.Join(parts, ", ")})
}

// builderContext is the part of a rule's context that ExportMapBuilder
// reads (childContext.js).
type builderContext struct {
	settings map[string]any
	parser   estree.Options
	cwd      string
}

type cacheEntry struct {
	mtime time.Time
	m     *exportMap
}

var (
	exportCacheMu sync.Mutex
	exportCache   = map[string]cacheEntry{}
)

func (c *builderContext) cacheKey(path string) string {
	settings, _ := json.Marshal(c.settings)
	parser, _ := json.Marshal(c.parser)
	return string(parser) + "\x00" + string(settings) + "\x00" + path
}

// getExportMap ports ExportMapBuilder.get: the exports of the module that
// source names from the rule's file, or nil when the module is not found,
// is a core module or is ignored.
func getExportMap(source string, ctx *linter.RuleContext) *exportMap {
	path, err := resolveForContext(source, ctx)
	if err != nil || path == "" {
		return nil
	}
	return exportMapFor(path, newBuilderContext(ctx))
}

func newBuilderContext(ctx *linter.RuleContext) *builderContext {
	settings := ctx.Settings
	if settings == nil {
		settings = map[string]any{}
	}
	cwd := ctx.Cwd
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	return &builderContext{settings: settings, parser: ctx.LanguageOptions.Parser, cwd: cwd}
}

// resolveForContext ports resolve of eslint-module-utils/resolve.js. A
// resolver error is reported once per rule context.
func resolveForContext(source string, ctx *linter.RuleContext) (string, error) {
	file := ctx.PhysicalFilename
	if file == "" {
		file = ctx.Filename
	}
	path, _, err := resolveModule(source, file, settingsOf(ctx))
	if err != nil {
		reportResolveError(ctx, err)
		return "", err
	}
	return path, nil
}

var (
	erroredContextsMu sync.Mutex
	erroredContexts   = map[*linter.RuleContext]bool{}
)

func reportResolveError(ctx *linter.RuleContext, err error) {
	erroredContextsMu.Lock()
	seen := erroredContexts[ctx]
	erroredContexts[ctx] = true
	erroredContextsMu.Unlock()
	if seen {
		return
	}
	ctx.Report(linter.ReportDescriptor{Message: "Resolve error: " + err.Error(), Loc: linter.LocAt(ast.Position{Line: 1, Column: 0})})
}

func settingsOf(ctx *linter.RuleContext) map[string]any {
	if ctx.Settings == nil {
		return map[string]any{}
	}
	return ctx.Settings
}

// jsExtname ports path.extname.
func jsExtname(p string) string {
	base := filepath.Base(p)
	i := strings.LastIndex(base, ".")
	if i <= 0 {
		return ""
	}
	for _, r := range base[:i] {
		if r != '.' {
			return base[i:]
		}
	}
	return ""
}

// hasValidExtension ports eslint-module-utils/ignore.js.
func hasValidExtension(path string, settings map[string]any) bool {
	exts := []string{".js", ".mjs", ".cjs"}
	if configured, ok := settings["import/extensions"].([]any); ok {
		exts = nil
		for _, e := range configured {
			if s, ok := e.(string); ok {
				exts = append(exts, s)
			}
		}
	}
	if parsers, ok := settings["import/parsers"].(map[string]any); ok {
		for _, list := range parsers {
			items, _ := list.([]any)
			for _, e := range items {
				if s, ok := e.(string); ok {
					exts = append(exts, s)
				}
			}
		}
	}
	ext := jsExtname(path)
	for _, e := range exts {
		if e == ext {
			return true
		}
	}
	return false
}

func isIgnored(path string, settings map[string]any) bool {
	if !hasValidExtension(path, settings) {
		return true
	}
	patterns, ok := settings["import/ignore"].([]any)
	if !ok {
		return false
	}
	for _, p := range patterns {
		s, _ := p.(string)
		re, err := regexp2.Compile(s, regexp2.ECMAScript)
		if err != nil {
			panic(linter.SyntaxError("Invalid regular expression: /" + s + "/"))
		}
		if ok, err := re.MatchString(path); err == nil && ok {
			return true
		}
	}
	return false
}

// jsSpaceClass is JavaScript's \s as the inside of a character class.
const jsSpaceClass = `\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}`

var unambiguousPattern = regexp.MustCompile(`(?m)(^|[;})])[` + jsSpaceClass + `]*(export|import)(([` + jsSpaceClass + `]+\w)|([` + jsSpaceClass + `]*[{*=]))|import\(`)

var unambiguousNodeType = regexp.MustCompile(`^(?:(?:Exp|Imp)ort.*Declaration|TSExportAssignment)$`)

// exportMapFor ports ExportMapBuilder.for.
func exportMapFor(path string, c *builderContext) *exportMap {
	key := c.cacheKey(path)
	info, err := os.Stat(path)
	if err != nil {
		panic(linter.TypeError("ENOENT: no such file or directory, stat '" + path + "'"))
	}
	exportCacheMu.Lock()
	defer exportCacheMu.Unlock()
	if entry, ok := exportCache[key]; ok {
		if entry.m == nil || entry.mtime.Equal(info.ModTime()) {
			return entry.m
		}
	}
	m := buildExportMap(path, c)
	exportCache[key] = cacheEntry{mtime: info.ModTime(), m: m}
	return m
}

func buildExportMap(path string, c *builderContext) *exportMap {
	if !hasValidExtension(path, c.settings) || isIgnored(path, c.settings) {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	content := string(data)
	if !unambiguousPattern.MatchString(content) {
		return nil
	}
	return parseExportMap(path, content, c)
}

// parseExportMap ports ExportMapBuilder.parse.
func parseExportMap(path, content string, c *builderContext) *exportMap {
	m := &exportMap{path: path, parseGoal: "ambiguous"}
	content = strings.TrimPrefix(content, "\uFEFF")
	program, perr := linter.Parse(content, c.parser)
	if perr != nil {
		column := perr.Column16
		m.errors = append(m.errors, parseError{
			message: fmt.Sprintf("%s (%d:%d)", strings.TrimSpace(perr.Message), perr.Line, column),
			line:    perr.Line,
			column:  column,
		})
		return m
	}
	b := &exportMapBuilder{path: path, context: c, m: m, namespaces: map[string]string{}, program: program}
	hasDynamicImports := false
	var visit func(n ast.Node)
	visit = func(n ast.Node) {
		if e, ok := n.(*ast.ImportExpression); ok {
			hasDynamicImports = true
			b.processDynamicImport(e.Source)
		}
		n.EachChild(visit)
	}
	visit(program)
	unambiguouslyESM := false
	for _, n := range program.Body {
		if unambiguousNodeType.MatchString(n.Type()) {
			unambiguouslyESM = true
			break
		}
	}
	if !unambiguouslyESM && !hasDynamicImports {
		return nil
	}
	for _, comment := range program.Comments {
		if comment.Type != "Block" {
			continue
		}
		if doc, ok := doctrineParse(comment.Value); ok {
			if _, isModule := doc.tag("module"); isModule {
				m.doc = doc
				break
			}
		}
	}
	interop := isESModuleInterop(c.cwd)
	b.docStyles = exportDocStyles(c.settings)
	for _, n := range program.Body {
		b.visit(n)
	}
	if interop && m.namespace.size() > 0 && !m.namespace.has("default") {
		m.namespace.set("default", &exportMeta{})
	}
	if unambiguouslyESM {
		m.parseGoal = "Module"
	}
	return m
}

// exportMapBuilder ports ImportExportVisitorBuilder and Namespace of
// src/exportMap.
type exportMapBuilder struct {
	path       string
	context    *builderContext
	m          *exportMap
	namespaces map[string]string
	// depPaths are the paths of m.dependencies: upstream keeps one getter
	// per resolved path in a Set.
	depPaths []string
	program  *ast.Program
	// docStyles are the names of the import/docstyle setting, in the order
	// of the keys of the object that upstream makes of them.
	docStyles []string
}

// processDynamicImport ports processDynamicImport of builder.js: an
// import() of a string literal that resolves replaces the entry of its
// path in imports.
func (b *exportMapBuilder) processDynamicImport(source ast.Node) {
	value, ok := literalValue(source)
	if !ok {
		return
	}
	p := b.resolveRemote(value)
	if p == "" {
		return
	}
	b.m.imports.set(p, &exportImport{
		getter: b.thunk(p),
		declarations: []*exportImportDeclaration{{
			value:              value,
			line:               source.GetLoc().Start.Line,
			importedSpecifiers: []string{"ImportNamespaceSpecifier"},
			dynamic:            true,
		}},
	})
}

// captureDependency ports captureDependency of captureDependency.js: it
// adds the declaration of a source to imports and returns the resolved
// path, or "" when the source does not resolve.
func (b *exportMapBuilder) captureDependency(source ast.Node, isOnlyImportingTypes bool, importedSpecifiers []string) string {
	if source == nil {
		return ""
	}
	value, _ := literalValue(source)
	p := b.resolveRemote(value)
	if p == "" {
		return ""
	}
	declaration := &exportImportDeclaration{
		value:                value,
		line:                 source.GetLoc().Start.Line,
		isOnlyImportingTypes: isOnlyImportingTypes,
		importedSpecifiers:   importedSpecifiers,
	}
	if existing, ok := b.m.imports.get(p); ok {
		existing.declarations = append(existing.declarations, declaration)
		return p
	}
	b.m.imports.set(p, &exportImport{getter: b.thunk(p), declarations: []*exportImportDeclaration{declaration}})
	return p
}

func exportIsTypeKind(n ast.Node, prop string) bool {
	kind, _ := n.Prop(prop)
	return kind == "type" || kind == "typeof"
}

// captureDependencyWithSpecifiers ports captureDependencyWithSpecifiers:
// a declaration imports only types when it is a type import or all of its
// specifiers, of which there is at least one, are type imports.
func (b *exportMapBuilder) captureDependencyWithSpecifiers(n ast.Node, source ast.Node, specifiers []ast.Node) {
	declarationIsType := exportIsTypeKind(n, "importKind")
	specifiersOnlyImportingTypes := len(specifiers) > 0
	var importedSpecifiers []string
	addSpecifier := func(name string) {
		for _, existing := range importedSpecifiers {
			if existing == name {
				return
			}
		}
		importedSpecifiers = append(importedSpecifiers, name)
	}
	for _, specifier := range specifiers {
		switch s := specifier.(type) {
		case *ast.ImportSpecifier:
			addSpecifier(moduleExportName(s.Imported))
		case *ast.ImportDefaultSpecifier, *ast.ImportNamespaceSpecifier:
			addSpecifier(s.Type())
		}
		specifiersOnlyImportingTypes = specifiersOnlyImportingTypes && exportIsTypeKind(specifier, "importKind")
	}
	b.captureDependency(source, declarationIsType || specifiersOnlyImportingTypes, importedSpecifiers)
}

// exportDocStyles ports the docStyleParsers object of visitor.js: the
// import/docstyle setting, or ["jsdoc"], as the keys of an object, which
// JavaScript orders with the integer keys first. A setting that is not
// an array has no forEach, and upstream throws.
func exportDocStyles(settings map[string]any) []string {
	setting, ok := settings["import/docstyle"]
	if !ok || !jsTruthy(setting) {
		return []string{"jsdoc"}
	}
	list, ok := setting.([]any)
	if !ok {
		panic(linter.TypeError("docstyle.forEach is not a function"))
	}
	var integers, others []string
	seen := map[string]bool{}
	for _, v := range list {
		key := jsString(v)
		if seen[key] {
			continue
		}
		seen[key] = true
		if exportIsArrayIndex(key) {
			integers = append(integers, key)
		} else {
			others = append(others, key)
		}
	}
	sort.Slice(integers, func(i, j int) bool {
		a, _ := strconv.ParseUint(integers[i], 10, 32)
		b, _ := strconv.ParseUint(integers[j], 10, 32)
		return a < b
	})
	return append(integers, others...)
}

func exportIsArrayIndex(key string) bool {
	n, err := strconv.ParseUint(key, 10, 32)
	return err == nil && n < 1<<32-1 && strconv.FormatUint(n, 10) == key
}

// commentsBefore ports SourceCode#getCommentsBefore: the comments between
// the token before the node and the node.
func (b *exportMapBuilder) commentsBefore(n ast.Node) []ast.Comment {
	start := n.GetRange()[0]
	tokens := b.program.Tokens
	i := sort.Search(len(tokens), func(i int) bool { return tokens[i].Range[1] > start })
	previousEnd := 0
	if i > 0 {
		previousEnd = tokens[i-1].Range[1]
	}
	var comments []ast.Comment
	for _, c := range b.program.Comments {
		if c.Range[0] >= previousEnd && c.Range[1] <= start {
			comments = append(comments, c)
		}
	}
	return comments
}

// captureDoc ports captureDoc of doc.js: the doc of the first node with
// comments directly before it. A doc style that upstream has no parser for
// throws, and upstream goes on to the next node.
func (b *exportMapBuilder) captureDoc(nodes ...ast.Node) *exportMeta {
	meta := &exportMeta{}
	for _, n := range nodes {
		comments := b.commentsBefore(n)
		if len(comments) == 0 {
			continue
		}
		threw := false
		for _, style := range b.docStyles {
			var doc *exportDoc
			switch style {
			case "jsdoc":
				for _, c := range comments {
					if c.Type != "Block" {
						continue
					}
					if parsed, ok := doctrineParse(c.Value); ok {
						doc = parsed
					}
				}
			case "tomdoc":
				values := make([]string, len(comments))
				for i, c := range comments {
					values[i] = c.Value
				}
				doc = tomDocParse(values)
			default:
				threw = true
			}
			if threw {
				break
			}
			if doc != nil {
				meta.doc = doc
			}
		}
		if !threw {
			break
		}
	}
	return meta
}

// resolveRemote ports RemotePath#resolve: the path of a module named
// from the file, or "".
func (b *exportMapBuilder) resolveRemote(value string) string {
	p, _, err := resolveModule(value, b.path, b.context.settings)
	if err != nil {
		panic(linter.TypeError(err.Error()))
	}
	return p
}

// resolveImport ports Namespace#resolveImport.
func (b *exportMapBuilder) resolveImport(value string) *exportMap {
	rp := b.resolveRemote(value)
	if rp == "" {
		return nil
	}
	return exportMapFor(rp, b.context)
}

func (b *exportMapBuilder) thunk(p string) func() *exportMap {
	return func() *exportMap { return exportMapFor(p, b.context) }
}

// add ports Namespace#add: the metadata of an export of a local name,
// with a namespace when the name is an imported namespace.
func (b *exportMapBuilder) add(meta *exportMeta, identifier ast.Node) *exportMeta {
	id, ok := identifier.(*ast.Identifier)
	if !ok {
		return meta
	}
	source, ok := b.namespaces[id.Name]
	if !ok {
		return meta
	}
	meta.namespace = func() *exportMap { return b.resolveImport(source) }
	return meta
}

func literalValue(n ast.Node) (string, bool) {
	lit, ok := n.(*ast.Literal)
	if !ok {
		return "undefined", false
	}
	s, ok := lit.Value.(string)
	if !ok {
		return fmt.Sprint(lit.Value), false
	}
	return s, true
}

// moduleExportName returns the name of an identifier or a string literal
// (name || value).
func moduleExportName(n ast.Node) string {
	switch v := n.(type) {
	case *ast.Identifier:
		return v.Name
	case *ast.Literal:
		if s, ok := v.Value.(string); ok {
			return s
		}
	}
	return "undefined"
}

func (b *exportMapBuilder) visit(n ast.Node) {
	switch node := n.(type) {
	case *ast.ExportDefaultDeclaration:
		meta := b.captureDoc(node)
		if node.Declaration.Type() == "Identifier" {
			b.add(meta, node.Declaration)
		}
		b.m.namespace.set("default", meta)
	case *ast.ExportAllDeclaration:
		if p := b.captureDependency(node.Source, exportIsTypeKind(node, "exportKind"), nil); p != "" {
			b.addDependency(p)
		}
		if node.Exported != nil {
			b.m.namespace.set(moduleExportName(node.Exported), &exportMeta{})
		}
	case *ast.ImportDeclaration:
		b.captureDependencyWithSpecifiers(node, node.Source, node.Specifiers)
		for _, s := range node.Specifiers {
			if ns, ok := s.(*ast.ImportNamespaceSpecifier); ok {
				if local, ok := ns.Local.(*ast.Identifier); ok {
					value, _ := literalValue(node.Source)
					b.namespaces[local.Name] = value
				}
				break
			}
		}
	case *ast.ExportNamedDeclaration:
		b.captureDependencyWithSpecifiers(node, node.Source, node.Specifiers)
		if node.Declaration != nil {
			switch d := node.Declaration.(type) {
			case *ast.FunctionDeclaration:
				b.m.namespace.set(idName(d.ID), b.captureDoc(node))
			case *ast.ClassDeclaration:
				b.m.namespace.set(idName(d.ID), b.captureDoc(node))
			case *ast.VariableDeclaration:
				for _, decl := range d.Declarations {
					recursivePatternCapture(decl.(*ast.VariableDeclarator).ID, func(id ast.Node) {
						b.m.namespace.set(idName(id), b.captureDoc(decl, node))
					})
				}
			default:
				switch node.Declaration.Type() {
				case "TypeAlias", "InterfaceDeclaration", "DeclareFunction", "TSDeclareFunction", "TSEnumDeclaration", "TSTypeAliasDeclaration", "TSInterfaceDeclaration", "TSAbstractClassDeclaration", "TSModuleDeclaration":
					v, _ := node.Declaration.Prop("id")
					id, _ := v.(ast.Node)
					b.m.namespace.set(idName(id), b.captureDoc(node))
				}
			}
		}
		for _, s := range node.Specifiers {
			b.processSpecifier(s.(*ast.ExportSpecifier), node)
		}
	}
}

func (b *exportMapBuilder) addDependency(p string) {
	for _, existing := range b.depPaths {
		if existing == p {
			return
		}
	}
	b.m.dependencies = append(b.m.dependencies, b.thunk(p))
	b.depPaths = append(b.depPaths, p)
}

func idName(n ast.Node) string {
	switch v := n.(type) {
	case *ast.Identifier:
		return v.Name
	case *ast.PrivateIdentifier:
		return v.Name
	case *ast.JSXIdentifier:
		return v.Name
	}
	return "undefined"
}

// processSpecifier ports src/exportMap/specifier.js for export specifiers.
func (b *exportMapBuilder) processSpecifier(s *ast.ExportSpecifier, decl *ast.ExportNamedDeclaration) {
	if decl.Source == nil {
		b.m.namespace.set(moduleExportName(s.Exported), b.add(&exportMeta{}, s.Local))
		return
	}
	nsource, _ := literalValue(decl.Source)
	local := idName(s.Local)
	b.m.reexports.set(idName(s.Exported), reexport{local: local, getImport: func() *exportMap { return b.resolveImport(nsource) }})
}

// recursivePatternCapture ports src/exportMap/patternCapture.js.
func recursivePatternCapture(pattern ast.Node, callback func(ast.Node)) {
	switch p := pattern.(type) {
	case *ast.Identifier:
		callback(p)
	case *ast.ObjectPattern:
		for _, prop := range p.Properties {
			if rest, ok := prop.(*ast.RestElement); ok {
				callback(rest.Argument)
				continue
			}
			recursivePatternCapture(prop.(*ast.Property).Value, callback)
		}
	case *ast.ArrayPattern:
		for _, element := range p.Elements {
			if element == nil {
				continue
			}
			if rest, ok := element.(*ast.RestElement); ok {
				callback(rest.Argument)
				continue
			}
			recursivePatternCapture(element, callback)
		}
	case *ast.AssignmentPattern:
		callback(p.Left)
	}
}
