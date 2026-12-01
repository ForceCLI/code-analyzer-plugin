package importplugin

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// extraneousDeps are the dependency fields of package.json files
// (extractDepFields). bundled lists the bundled dependencies.
type extraneousDeps struct {
	dependencies, devDependencies, optionalDependencies, peerDependencies map[string]any
	bundled                                                               []string
}

func (d *extraneousDeps) hasKeys() bool {
	return len(d.dependencies) > 0 || len(d.devDependencies) > 0 || len(d.optionalDependencies) > 0 || len(d.peerDependencies) > 0 || len(d.bundled) > 0
}

// extraneousObject returns pkg[key] when it is an object.
func extraneousObject(pkg map[string]any, key string) map[string]any {
	m, _ := pkg[key].(map[string]any)
	return m
}

// extraneousExtractDepFields ports extractDepFields. Bundled dependencies
// are an array of names or an object whose keys are the names.
func extraneousExtractDepFields(pkg map[string]any) *extraneousDeps {
	d := &extraneousDeps{
		dependencies:         extraneousObject(pkg, "dependencies"),
		devDependencies:      extraneousObject(pkg, "devDependencies"),
		optionalDependencies: extraneousObject(pkg, "optionalDependencies"),
		peerDependencies:     extraneousObject(pkg, "peerDependencies"),
	}
	bundled := pkg["bundleDependencies"]
	if !jsTruthy(bundled) {
		bundled = pkg["bundledDependencies"]
	}
	switch v := bundled.(type) {
	case []any:
		for _, name := range v {
			d.bundled = append(d.bundled, jsString(name))
		}
	case map[string]any:
		d.bundled = orderedKeys(v)
	}
	return d
}

// errExtraneousJSON is a package.json file that is not valid JSON, with
// V8's message of JSON.parse.
type errExtraneousJSON struct{ message string }

func (e errExtraneousJSON) Error() string { return e.message }

// extraneousReadPackage reads the dependency fields of a package.json
// file. A file that does not exist gives an error that wraps
// fs.ErrNotExist.
func extraneousReadPackage(path string) (*extraneousDeps, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	v, err := v8jsonParse(string(data))
	if err != nil {
		return nil, errExtraneousJSON{err.Error()}
	}
	pkg, _ := v.(map[string]any)
	return extraneousExtractDepFields(pkg), nil
}

// extraneousGetDependencies ports getDependencies: the dependencies of
// the packageDir folders, or of the package.json closest to the file.
// Upstream merges the bundledDependencies arrays of several folders with
// Object.assign, which writes the later arrays' names over the earlier
// ones' at the same indexes; the port keeps the names of every folder.
func extraneousGetDependencies(ctx *linter.RuleContext, packageDir any) *extraneousDeps {
	var paths []string
	switch v := packageDir.(type) {
	case string:
		if v != "" {
			p, _ := filepath.Abs(v)
			paths = []string{p}
		}
	case []any:
		for _, dir := range v {
			p, _ := filepath.Abs(jsString(dir))
			paths = append(paths, p)
		}
	}
	reportAt := func(message string) {
		ctx.Report(linter.ReportDescriptor{Message: message, Loc: linter.LocAt(ast.Position{Line: 0, Column: 0})})
	}
	content := &extraneousDeps{dependencies: map[string]any{}, devDependencies: map[string]any{}, optionalDependencies: map[string]any{}, peerDependencies: map[string]any{}}
	if len(paths) > 0 {
		for _, dir := range paths {
			deps, err := extraneousReadPackage(filepath.Join(dir, "package.json"))
			if err != nil {
				// Only the read of a single folder's package.json throws.
				if len(paths) == 1 {
					var jsonErr errExtraneousJSON
					switch {
					case errors.Is(err, fs.ErrNotExist):
						reportAt("The package.json file could not be found.")
					case errors.As(err, &jsonErr):
						reportAt("The package.json file could not be parsed: " + jsonErr.message)
					}
					return nil
				}
				continue
			}
			for _, pair := range [][2]map[string]any{
				{content.dependencies, deps.dependencies},
				{content.devDependencies, deps.devDependencies},
				{content.optionalDependencies, deps.optionalDependencies},
				{content.peerDependencies, deps.peerDependencies},
			} {
				for k, v := range pair[1] {
					pair[0][k] = v
				}
			}
			content.bundled = append(content.bundled, deps.bundled...)
		}
	} else if packageJSON := pkgUp(physicalFilename(ctx)); packageJSON != "" {
		if deps, err := extraneousReadPackage(packageJSON); err == nil {
			content = deps
		}
	}
	if !content.hasKeys() {
		return nil
	}
	return content
}

// extraneousModuleOriginalName ports getModuleOriginalName: the package
// name of a module name.
func extraneousModuleOriginalName(name string) string {
	parts := strings.Split(name, "/")
	if strings.HasPrefix(parts[0], "@") {
		second := "undefined"
		if len(parts) > 1 {
			second = parts[1]
		}
		return parts[0] + "/" + second
	}
	return parts[0]
}

type extraneousStatus struct {
	inDeps, inDevDeps, inOptDeps, inPeerDeps, inBundledDeps bool
}

// extraneousCheckDeclaration ports checkDependencyDeclaration: where the
// package or the packages of its folders are declared. Upstream reads
// deps[name] !== undefined, which is also true for the names of
// Object.prototype's properties ("constructor", "toString"); the port
// checks the package.json's own keys.
func extraneousCheckDeclaration(deps *extraneousDeps, packageName string, status extraneousStatus) extraneousStatus {
	var parts []string
	if packageName != "" {
		parts = strings.Split(packageName, "/")
	}
	for i, part := range parts {
		if strings.HasPrefix(part, "@") {
			continue
		}
		ancestor := strings.Join(parts[:i+1], "/")
		_, inDeps := deps.dependencies[ancestor]
		_, inDevDeps := deps.devDependencies[ancestor]
		_, inOptDeps := deps.optionalDependencies[ancestor]
		_, inPeerDeps := deps.peerDependencies[ancestor]
		status.inDeps = status.inDeps || inDeps
		status.inDevDeps = status.inDevDeps || inDevDeps
		status.inOptDeps = status.inOptDeps || inOptDeps
		status.inPeerDeps = status.inPeerDeps || inPeerDeps
		status.inBundledDeps = status.inBundledDeps || containsString(deps.bundled, ancestor)
	}
	return status
}

// importNoExtraneousDependencies ports rules/no-extraneous-dependencies.js.
func importNoExtraneousDependencies(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	filename := physicalFilename(ctx)
	deps := extraneousGetDependencies(ctx, options["packageDir"])
	if deps == nil {
		deps = extraneousExtractDepFields(map[string]any{})
	}
	cwd, _ := os.Getwd()
	// testConfig: a boolean, undefined, or globs of the files it allows.
	allows := func(key string) bool {
		switch v := options[key].(type) {
		case nil:
			return true
		case bool:
			return v
		case []any:
			for _, g := range v {
				glob := jsString(g)
				if importMinimatch(filename, glob, nil) || importMinimatch(filename, filepath.Join(cwd, glob), nil) {
					return true
				}
			}
			return false
		}
		return true
	}
	allowDevDeps := allows("devDependencies")
	allowOptDeps := allows("optionalDependencies")
	allowPeerDeps := allows("peerDependencies")
	allowBundledDeps := allows("bundledDependencies")
	verifyInternalDeps := jsTruthy(options["includeInternal"])
	verifyTypeImports := jsTruthy(options["includeTypes"])
	allowed := func(s extraneousStatus) bool {
		return s.inDeps || allowDevDeps && s.inDevDeps || allowPeerDeps && s.inPeerDeps || allowOptDeps && s.inOptDeps || allowBundledDeps && s.inBundledDeps
	}
	isType := func(kind any) bool { return kind == "type" || kind == "typeof" }
	return moduleVisitor(func(source ast.Node, name string, node ast.Node) {
		if !verifyTypeImports {
			importKind, _ := node.Prop("importKind")
			exportKind, _ := node.Prop("exportKind")
			if isType(importKind) || exportKind == "type" {
				return
			}
			if declaration, ok := node.(*ast.ImportDeclaration); ok && len(declaration.Specifiers) > 0 {
				allTypes := true
				for _, s := range declaration.Specifiers {
					if kind, _ := s.Prop("importKind"); !isType(kind) {
						allTypes = false
						break
					}
				}
				if allTypes {
					return
				}
			}
		}
		typeOfImport := importType(name, ctx)
		if typeOfImport != "external" && (typeOfImport != "internal" || !verifyInternalDeps) {
			return
		}
		resolved := resolveValue(name, ctx)
		if resolved.state != lookupFound {
			return
		}
		importPackageName := extraneousModuleOriginalName(name)
		status := extraneousCheckDeclaration(deps, importPackageName, extraneousStatus{})
		if allowed(status) {
			return
		}
		realPackageName := filePackageName(resolved.path)
		if realPackageName != "" && realPackageName != importPackageName {
			status = extraneousCheckDeclaration(deps, realPackageName, status)
			if allowed(status) {
				return
			}
		}
		packageName := importPackageName
		if realPackageName != "" {
			packageName = realPackageName
		}
		switch {
		case status.inDevDeps && !allowDevDeps:
			ctx.Report(linter.ReportDescriptor{Node: node, Message: "'" + packageName + "' should be listed in the project's dependencies, not devDependencies."})
		case status.inOptDeps && !allowOptDeps:
			ctx.Report(linter.ReportDescriptor{Node: node, Message: "'" + packageName + "' should be listed in the project's dependencies, not optionalDependencies."})
		default:
			ctx.Report(linter.ReportDescriptor{Node: node, Message: "'" + packageName + "' should be listed in the project's dependencies. Run 'npm i -S " + packageName + "' to add it"})
		}
	}, map[string]any{"commonjs": true})
}
