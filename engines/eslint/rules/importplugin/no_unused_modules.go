package importplugin

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

const (
	unusedExportAll        = "ExportAllDeclaration"
	unusedNamespace        = "ImportNamespaceSpecifier"
	unusedDefaultSpecifier = "ImportDefaultSpecifier"
	// unusedUndefinedPath and unusedNullPath stand for the undefined and
	// null results of resolve, which upstream uses as keys of its maps.
	unusedUndefinedPath = "\x00undefined"
	unusedNullPath      = "\x00null"
)

// unusedExport is the metadata of an export: the files that import it. A
// nil *unusedExport is an entry whose value is undefined.
type unusedExport struct {
	whereUsed map[string]bool
}

func newUnusedExport() *unusedExport {
	return &unusedExport{whereUsed: map[string]bool{}}
}

// unusedModulesState is the module state of rules/no-unused-modules.js,
// which upstream keeps for the whole run: the imports and exports of the
// files of the src option, which each linted file updates. Upstream lints
// the files of a run one after another, so the results depend on their
// order; the port lints files concurrently and holds mu while it reads or
// updates the state, so its results also depend on the order in which the
// files are linted.
var unusedModulesState = struct {
	mu sync.Mutex
	// importList maps a file to the files it imports and the names it
	// imports from each.
	importList map[string]map[string]map[string]bool
	// exportList maps a file to its exports.
	exportList map[string]map[string]*unusedExport
	// visitorKeys holds the files whose exports were parsed with visitor
	// keys, whose dynamic imports the rule then collects.
	visitorKeys     map[string]bool
	ignoredFiles    map[string]bool
	filesOutsideSrc map[string]bool
	srcFiles        map[string]bool
	lastPrepareKey  string
	prepared        bool
}{
	importList:      map[string]map[string]map[string]bool{},
	exportList:      map[string]map[string]*unusedExport{},
	visitorKeys:     map[string]bool{},
	ignoredFiles:    map[string]bool{},
	filesOutsideSrc: map[string]bool{},
	srcFiles:        map[string]bool{},
}

var unusedNodeModulePattern = regexp.MustCompile(`/(node_modules)/`)

const unusedFlatConfigMessage = `
Due to the exclusion of certain internal ESLint APIs when using flat config,
the import/no-unused-modules rule requires an .eslintrc file to know which
files to ignore (even when using flat config).
The .eslintrc file only needs to contain "ignorePatterns", or can be empty if
you do not want to ignore any files.

See https://github.com/import-js/eslint-plugin-import/issues/3079
for additional context.
`

// unusedListFiles ports listFilesUsingFileEnumerator: the files of the
// patterns, with ConfigurationNotFoundError turned into the rule's error
// about the .eslintrc file under flat config (unless the environment
// variable ESLINT_USE_FLAT_CONFIG is "false").
func unusedListFiles(patterns, extensions []string) (files []eslintrcListedFile) {
	defer func() {
		if r := recover(); r != nil {
			if notFound, ok := r.(eslintrcConfigNotFound); ok {
				if os.Getenv("ESLINT_USE_FLAT_CONFIG") != "false" {
					panic(errors.New(unusedFlatConfigMessage))
				}
				panic(errors.New(notFound.Error()))
			}
			panic(r)
		}
	}()
	return eslintrcListFiles(patterns, extensions)
}

// unusedResolveFiles ports resolveFiles: the files of src outside
// node_modules folders, in the order of the listing. The files of
// ignoreExports are added to the ignored files.
func unusedResolveFiles(src, ignoreExports []string, ctx *linter.RuleContext) ([]string, map[string]bool) {
	extensions := fileExtensions(settingsOf(ctx))
	srcFileList := unusedListFiles(src, extensions)
	for _, f := range unusedListFiles(ignoreExports, extensions) {
		unusedModulesState.ignoredFiles[f.filename] = true
	}
	var order []string
	files := map[string]bool{}
	for _, f := range srcFileList {
		if !unusedNodeModulePattern.MatchString(f.filename) && !files[f.filename] {
			order = append(order, f.filename)
			files[f.filename] = true
		}
	}
	return order, files
}

// unusedPrepareImportsAndExports ports prepareImportsAndExports: the
// imports and exports of each source file, from their ExportMaps.
func unusedPrepareImportsAndExports(srcFiles []string, ctx *linter.RuleContext) {
	s := &unusedModulesState
	exportAll := map[string][]string{}
	var exportAllFiles []string
	for _, file := range srcFiles {
		exports := map[string]*unusedExport{}
		imports := map[string]map[string]bool{}
		currentExports := getExportMap(file, ctx)
		if currentExports != nil {
			s.visitorKeys[file] = len(currentExports.errors) == 0
			var currentExportAll []string
			for _, dep := range currentExports.dependencies {
				if d := dep(); d != nil {
					currentExportAll = append(currentExportAll, d.path)
				}
			}
			exportAll[file] = currentExportAll
			exportAllFiles = append(exportAllFiles, file)
			for _, key := range currentExports.reexports.keys {
				value := currentExports.reexports.values[key]
				if key == "default" {
					exports[unusedDefaultSpecifier] = newUnusedExport()
				} else {
					exports[key] = newUnusedExport()
				}
				reexport := value.getImport()
				if reexport == nil {
					continue
				}
				currentValue := value.local
				if value.local == "default" {
					currentValue = unusedDefaultSpecifier
				}
				if imports[reexport.path] == nil {
					imports[reexport.path] = map[string]bool{}
				}
				imports[reexport.path][currentValue] = true
			}
			for _, key := range currentExports.imports.keys {
				if unusedNodeModulePattern.MatchString(key) {
					continue
				}
				localImport := imports[key]
				if localImport == nil {
					localImport = map[string]bool{}
				}
				for _, declaration := range currentExports.imports.values[key].declarations {
					for _, specifier := range declaration.importedSpecifiers {
						localImport[specifier] = true
					}
				}
				imports[key] = localImport
			}
			s.importList[file] = imports
			if s.ignoredFiles[file] {
				continue
			}
			for _, key := range currentExports.namespace.keys {
				if key == "default" {
					exports[unusedDefaultSpecifier] = newUnusedExport()
				} else {
					exports[key] = newUnusedExport()
				}
			}
		}
		exports[unusedExportAll] = newUnusedExport()
		exports[unusedNamespace] = newUnusedExport()
		s.exportList[file] = exports
	}
	for _, file := range exportAllFiles {
		for _, val := range exportAll[file] {
			if currentExports, ok := s.exportList[val]; ok {
				if e := currentExports[unusedExportAll]; e != nil {
					e.whereUsed[file] = true
				}
			}
		}
	}
}

// unusedDetermineUsage ports determineUsage: each import adds the
// importing file to the files that use the export.
func unusedDetermineUsage() {
	s := &unusedModulesState
	for listKey, listValue := range s.importList {
		for key, value := range listValue {
			exports, ok := s.exportList[key]
			if !ok {
				continue
			}
			for specifier := range value {
				if e := exports[specifier]; e != nil {
					e.whereUsed[listKey] = true
				}
			}
		}
	}
}

// unusedSrc ports getSrc: src, or the working directory without it.
func unusedSrc(src []string, hasSrc bool) []string {
	if hasSrc {
		return src
	}
	cwd, _ := os.Getwd()
	return []string{cwd}
}

// unusedDoPreparation ports doPreparation: the lists are built again when
// src, ignoreExports or the extensions differ from the last preparation.
func unusedDoPreparation(src []string, hasSrc bool, ignoreExports []string, ctx *linter.RuleContext) {
	s := &unusedModulesState
	sorted := func(list []string) string {
		c := append([]string{}, list...)
		sort.Strings(c)
		return strings.Join(c, "\x00")
	}
	key := sorted(src) + "\x01" + sorted(ignoreExports) + "\x01" + sorted(fileExtensions(settingsOf(ctx)))
	if s.prepared && key == s.lastPrepareKey {
		return
	}
	s.importList = map[string]map[string]map[string]bool{}
	s.exportList = map[string]map[string]*unusedExport{}
	s.ignoredFiles = map[string]bool{}
	s.filesOutsideSrc = map[string]bool{}
	order, files := unusedResolveFiles(unusedSrc(src, hasSrc), ignoreExports, ctx)
	s.srcFiles = files
	unusedPrepareImportsAndExports(order, ctx)
	unusedDetermineUsage()
	s.lastPrepareKey = key
	s.prepared = true
}

// unusedFileIsInPkg ports fileIsInPkg: whether the file is the bin,
// browser or main entry of its package. Upstream reads the folder of the
// closest package.json and throws when there is none; the port answers
// false.
func unusedFileIsInPkg(file string) bool {
	pkg, path := readPkgUp(file)
	if pkg == nil {
		return false
	}
	basePath := filepath.Dir(path)
	checkString := func(field any) bool {
		s, ok := field.(string)
		return ok && filepath.Join(basePath, s) == file
	}
	checkField := func(field any) bool {
		switch v := field.(type) {
		case string:
			return checkString(v)
		case map[string]any:
			for _, value := range v {
				if _, isBool := value.(bool); isBool {
					continue
				}
				if checkString(value) {
					return true
				}
			}
		case []any:
			for _, value := range v {
				if _, isBool := value.(bool); isBool {
					continue
				}
				if checkString(value) {
					return true
				}
			}
		}
		return false
	}
	if pkg["private"] == true {
		return false
	}
	if jsTruthy(pkg["bin"]) && checkField(pkg["bin"]) {
		return true
	}
	if jsTruthy(pkg["browser"]) && checkField(pkg["browser"]) {
		return true
	}
	if jsTruthy(pkg["main"]) && checkString(pkg["main"]) {
		return true
	}
	return false
}

// unusedForEachDeclarationIdentifier ports forEachDeclarationIdentifier:
// the names an export declaration declares, and whether each is a type.
func unusedForEachDeclarationIdentifier(declaration ast.Node, cb func(name string, isType bool)) {
	if declaration == nil {
		return
	}
	switch declaration.Type() {
	case "TSInterfaceDeclaration", "TSTypeAliasDeclaration", "TSEnumDeclaration":
		v, _ := declaration.Prop("id")
		id, _ := v.(ast.Node)
		cb(idName(id), true)
		return
	case "FunctionDeclaration", "ClassDeclaration":
		v, _ := declaration.Prop("id")
		id, _ := v.(ast.Node)
		cb(idName(id), false)
		return
	}
	variables, ok := declaration.(*ast.VariableDeclaration)
	if !ok {
		return
	}
	for _, d := range variables.Declarations {
		id := d.(*ast.VariableDeclarator).ID
		switch pattern := id.(type) {
		case *ast.ObjectPattern:
			recursivePatternCapture(pattern, func(n ast.Node) {
				if identifier, ok := n.(*ast.Identifier); ok {
					cb(identifier.Name, false)
				}
			})
		case *ast.ArrayPattern:
			// Upstream reads the name of each element: it throws for a
			// hole and gives undefined for an element that is not an
			// identifier. The port skips holes and reads the identifiers
			// of nested patterns, as for object patterns.
			for _, element := range pattern.Elements {
				if element == nil {
					continue
				}
				if rest, ok := element.(*ast.RestElement); ok {
					element = rest.Argument
				}
				recursivePatternCapture(element, func(n ast.Node) {
					if identifier, ok := n.(*ast.Identifier); ok {
						cb(identifier.Name, false)
					}
				})
			}
		default:
			cb(idName(id), false)
		}
	}
}

func unusedStringList(v any) ([]string, bool) {
	list, ok := v.([]any)
	if !ok {
		return nil, false
	}
	var out []string
	for _, item := range list {
		out = append(out, jsString(item))
	}
	return out, true
}

// importNoUnusedModules ports rules/no-unused-modules.js.
func importNoUnusedModules(ctx *linter.RuleContext) linter.Listeners {
	s := &unusedModulesState
	options := ctx.ObjectOption(0)
	src, hasSrc := unusedStringList(options["src"])
	ignoreExports, _ := unusedStringList(options["ignoreExports"])
	missingExports := jsTruthy(options["missingExports"])
	unusedExports := jsTruthy(options["unusedExports"])
	ignoreUnusedTypeExports := jsTruthy(options["ignoreUnusedTypeExports"])
	if unusedExports {
		s.mu.Lock()
		func() {
			defer s.mu.Unlock()
			unusedDoPreparation(src, hasSrc, ignoreExports, ctx)
		}()
	}
	file := physicalFilename(ctx)
	resolvePath := func(source string) string {
		r, found, err := resolveModule(source, file, settingsOf(ctx))
		if err != nil {
			reportResolveError(ctx, err)
			return unusedUndefinedPath
		}
		if !found {
			return unusedUndefinedPath
		}
		if r == "" {
			return unusedNullPath
		}
		return r
	}
	isResolved := func(p string) bool { return p != unusedUndefinedPath && p != unusedNullPath }
	report := func(node ast.Node, value string) {
		ctx.Report(linter.ReportDescriptor{Node: node, Message: "exported declaration '" + value + "' not used within other modules"})
	}
	checkUsage := func(node ast.Node, exportedValue string, isTypeExport bool) {
		if !unusedExports || (isTypeExport && ignoreUnusedTypeExports) {
			return
		}
		if s.ignoredFiles[file] || unusedFileIsInPkg(file) || s.filesOutsideSrc[file] {
			return
		}
		if !s.srcFiles[file] {
			_, s.srcFiles = unusedResolveFiles(unusedSrc(src, hasSrc), ignoreExports, ctx)
			if !s.srcFiles[file] {
				s.filesOutsideSrc[file] = true
				return
			}
		}
		// A file added to the source files after the preparation has no
		// exports until its Program:exit: upstream then throws reading
		// them; the port takes them as none.
		exports := s.exportList[file]
		if e := exports[unusedExportAll]; e != nil && exportedValue != unusedDefaultSpecifier && len(e.whereUsed) > 0 {
			return
		}
		if e := exports[unusedNamespace]; e != nil && len(e.whereUsed) > 0 {
			return
		}
		exportsKey := exportedValue
		if exportedValue == "default" {
			exportsKey = unusedDefaultSpecifier
		}
		value := exportsKey
		if exportsKey == unusedDefaultSpecifier {
			value = "default"
		}
		if e := exports[exportsKey]; e == nil || len(e.whereUsed) < 1 {
			report(node, value)
		}
	}
	updateExportUsage := func(program *ast.Program) {
		if s.ignoredFiles[file] {
			return
		}
		exports, ok := s.exportList[file]
		if !ok {
			exports = map[string]*unusedExport{}
		}
		newExportIdentifiers := map[string]bool{}
		for _, n := range program.Body {
			switch node := n.(type) {
			case *ast.ExportDefaultDeclaration:
				newExportIdentifiers[unusedDefaultSpecifier] = true
			case *ast.ExportNamedDeclaration:
				for _, specifier := range node.Specifiers {
					if exported := specifierExported(specifier); exported != nil {
						newExportIdentifiers[moduleExportName(exported)] = true
					}
				}
				unusedForEachDeclarationIdentifier(node.Declaration, func(name string, _ bool) {
					newExportIdentifiers[name] = true
				})
			}
		}
		newExports := map[string]*unusedExport{}
		for key, value := range exports {
			if newExportIdentifiers[key] {
				newExports[key] = value
			}
		}
		for key := range newExportIdentifiers {
			if _, ok := exports[key]; !ok {
				newExports[key] = newUnusedExport()
			}
		}
		namespaceImports := exports[unusedNamespace]
		if namespaceImports == nil {
			namespaceImports = newUnusedExport()
		}
		newExports[unusedExportAll] = exports[unusedExportAll]
		newExports[unusedNamespace] = namespaceImports
		s.exportList[file] = newExports
	}
	updateImportUsage := func(program *ast.Program) {
		if !unusedExports {
			return
		}
		oldImportPaths, ok := s.importList[file]
		if !ok {
			oldImportPaths = map[string]map[string]bool{}
		}
		oldNamespaceImports, newNamespaceImports := map[string]bool{}, map[string]bool{}
		oldExportAll, newExportAll := map[string]bool{}, map[string]bool{}
		oldDefaultImports, newDefaultImports := map[string]bool{}, map[string]bool{}
		oldImports, newImports := map[string]string{}, map[string]string{}
		for key, value := range oldImportPaths {
			if value[unusedExportAll] {
				oldExportAll[key] = true
			}
			if value[unusedNamespace] {
				oldNamespaceImports[key] = true
			}
			if value[unusedDefaultSpecifier] {
				oldDefaultImports[key] = true
			}
			for val := range value {
				if val != unusedNamespace && val != unusedDefaultSpecifier {
					oldImports[val] = key
				}
			}
		}
		processDynamicImport := func(source ast.Node) {
			value, ok := literalValue(source)
			if !ok {
				return
			}
			if p := resolvePath(value); isResolved(p) {
				newNamespaceImports[p] = true
			}
		}
		if s.visitorKeys[file] {
			var visit func(n ast.Node)
			visit = func(n ast.Node) {
				switch node := n.(type) {
				case *ast.ImportExpression:
					processDynamicImport(node.Source)
				case *ast.CallExpression:
					if node.Callee.Type() == "Import" && len(node.Arguments) > 0 {
						processDynamicImport(node.Arguments[0])
					}
				}
				n.EachChild(visit)
			}
			visit(program)
		}
		unquote := func(source ast.Node) string {
			lit, _ := source.(*ast.Literal)
			if lit == nil {
				return ""
			}
			return strings.NewReplacer(`'`, "", `"`, "").Replace(lit.Raw)
		}
		for _, n := range program.Body {
			switch node := n.(type) {
			case *ast.ExportNamedDeclaration:
				if node.Source == nil {
					continue
				}
				resolvedPath := resolvePath(unquote(node.Source))
				for _, specifier := range node.Specifiers {
					v, _ := specifier.Prop("local")
					local, _ := v.(ast.Node)
					name := moduleExportName(local)
					if name == "default" {
						newDefaultImports[resolvedPath] = true
					} else {
						newImports[name] = resolvedPath
					}
				}
			case *ast.ExportAllDeclaration:
				newExportAll[resolvePath(unquote(node.Source))] = true
			case *ast.ImportDeclaration:
				resolvedPath := resolvePath(unquote(node.Source))
				if !isResolved(resolvedPath) || unusedNodeModulePattern.MatchString(resolvedPath) {
					continue
				}
				for _, specifier := range node.Specifiers {
					switch sp := specifier.(type) {
					case *ast.ImportNamespaceSpecifier:
						newNamespaceImports[resolvedPath] = true
					case *ast.ImportDefaultSpecifier:
						newDefaultImports[resolvedPath] = true
					case *ast.ImportSpecifier:
						newImports[moduleExportName(sp.Imported)] = resolvedPath
					}
				}
			}
		}
		// add records an import of name from the file at path, and
		// remove removes it.
		add := func(path, name string) {
			imports := oldImportPaths[path]
			if imports == nil {
				imports = map[string]bool{}
			}
			imports[name] = true
			oldImportPaths[path] = imports
			exports, ok := s.exportList[path]
			if !ok {
				exports = map[string]*unusedExport{}
				s.exportList[path] = exports
			}
			if e := exports[name]; e != nil {
				e.whereUsed[file] = true
			} else {
				e := newUnusedExport()
				e.whereUsed[file] = true
				exports[name] = e
			}
		}
		remove := func(path, name string) {
			if imports := oldImportPaths[path]; imports != nil {
				delete(imports, name)
			}
			if exports, ok := s.exportList[path]; ok {
				if e := exports[name]; e != nil {
					delete(e.whereUsed, file)
				}
			}
		}
		for value := range newExportAll {
			if !oldExportAll[value] {
				add(value, unusedExportAll)
			}
		}
		for value := range oldExportAll {
			if !newExportAll[value] {
				remove(value, unusedExportAll)
			}
		}
		for value := range newDefaultImports {
			if !oldDefaultImports[value] {
				add(value, unusedDefaultSpecifier)
			}
		}
		for value := range oldDefaultImports {
			if !newDefaultImports[value] {
				remove(value, unusedDefaultSpecifier)
			}
		}
		for value := range newNamespaceImports {
			if !oldNamespaceImports[value] {
				add(value, unusedNamespace)
			}
		}
		for value := range oldNamespaceImports {
			if !newNamespaceImports[value] {
				remove(value, unusedNamespace)
			}
		}
		for key, value := range newImports {
			if _, ok := oldImports[key]; !ok {
				add(value, key)
			}
		}
		for key, value := range oldImports {
			if _, ok := newImports[key]; !ok {
				remove(value, key)
			}
		}
	}
	checkExportPresence := func(program *ast.Program) {
		if !missingExports || s.ignoredFiles[file] {
			return
		}
		count := 0
		for key := range s.exportList[file] {
			if key != unusedExportAll && key != unusedNamespace {
				count++
			}
		}
		if count < 1 {
			var node ast.Node = program
			if len(program.Body) > 0 {
				node = program.Body[0]
			}
			ctx.Report(linter.ReportDescriptor{Node: node, Message: "No exports found"})
		}
	}
	locked := func(f func()) {
		s.mu.Lock()
		defer s.mu.Unlock()
		f()
	}
	return linter.Listeners{
		"Program:exit": func(n ast.Node) {
			program := n.(*ast.Program)
			locked(func() {
				updateExportUsage(program)
				updateImportUsage(program)
				checkExportPresence(program)
			})
		},
		"ExportDefaultDeclaration": func(n ast.Node) {
			locked(func() { checkUsage(n, unusedDefaultSpecifier, false) })
		},
		"ExportNamedDeclaration": func(n ast.Node) {
			node := n.(*ast.ExportNamedDeclaration)
			locked(func() {
				for _, specifier := range node.Specifiers {
					checkUsage(specifier, moduleExportName(specifierExported(specifier)), false)
				}
				unusedForEachDeclarationIdentifier(node.Declaration, func(name string, isType bool) {
					checkUsage(n, name, isType)
				})
			})
		},
	}
}
