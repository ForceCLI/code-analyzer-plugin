package jest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("valid-mock-module-path", validMockModulePath) }

var mocksDefaultModuleFileExtensions = []string{".js", ".ts", ".tsx", ".jsx", ".json"}

// validMockModulePath ports valid-mock-module-path.
func validMockModulePath(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	moduleFileExtensions := mocksDefaultModuleFileExtensions
	if v, ok := ctx.ObjectOption(0)["moduleFileExtensions"].([]any); ok {
		moduleFileExtensions = nil
		for _, e := range v {
			s, _ := e.(string)
			moduleFileExtensions = append(moduleFileExtensions, s)
		}
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			callee, ok := node.Callee.(*ast.MemberExpression)
			if !ok {
				return
			}
			if len(node.Arguments) == 0 || !p.isType(node, "jest") || !isSupportedAccessor(callee.Property, nil) {
				return
			}
			if name := getAccessorValue(callee.Property); name != "mock" && name != "doMock" {
				return
			}
			moduleName := mocksFindModuleName(node.Arguments[0])
			if moduleName == nil {
				return
			}
			if len(node.Arguments) > 2 {
				if object, ok := node.Arguments[2].(*ast.ObjectExpression); ok {
					for _, prop := range object.Properties {
						property, ok := prop.(*ast.Property)
						if !ok || !is(property.Key, "virtual") {
							continue
						}
						if lit, ok := property.Value.(*ast.Literal); ok && mocksLiteralTruthy(lit) {
							return
						}
					}
				}
			}
			value := moduleName.Value.(string)
			if !strings.HasPrefix(value, ".") {
				err := mocksRequireResolve(value)
				if err == nil {
					return
				}
				var resolveErr *mocksResolveError
				if !errors.As(err, &resolveErr) || (resolveErr.code != "MODULE_NOT_FOUND" && resolveErr.code != "ERR_PACKAGE_PATH_NOT_EXPORTED") {
					panic(fmt.Errorf("Error when trying to validate mock module path from `jest.mock`: %s", err))
				}
			} else {
				resolved := filepath.Join(filepath.Dir(ctx.Filename), value)
				if abs, err := filepath.Abs(resolved); err == nil {
					resolved = abs
				}
				for _, ext := range append([]string{""}, moduleFileExtensions...) {
					if _, err := os.Stat(resolved + ext); err == nil {
						return
					}
				}
			}
			ctx.Report(linter.ReportDescriptor{
				MessageID: "invalidMockModulePath",
				Data:      map[string]any{"moduleName": moduleName.Raw},
				Node:      n,
			})
		},
	}
}

// mocksLiteralTruthy reports whether the value of a literal is truthy:
// a regular expression is an object, and a BigInt is falsy when it is 0.
func mocksLiteralTruthy(lit *ast.Literal) bool {
	if lit.Regex != nil {
		return true
	}
	if lit.Bigint != "" {
		return strings.TrimLeft(lit.Bigint, "0") != ""
	}
	return jsTruthy(lit.Value)
}

// mocksResolveError is an error of require.resolve, with Node's code.
type mocksResolveError struct {
	code    string
	message string
}

func (e *mocksResolveError) Error() string {
	if e.code == "MODULE_NOT_FOUND" {
		return "Error: " + e.message
	}
	return "Error [" + e.code + "]: " + e.message
}

// mocksModuleLookupPaths returns the node_modules folders that
// require.resolve searches for a bare module name from the plugin's
// folder. The port has no plugin folder: it searches the node_modules
// folders of the running executable's folder and its ancestors, then
// NODE_PATH, $HOME/.node_modules and $HOME/.node_libraries. Tests replace
// it.
var mocksModuleLookupPaths = func() []string {
	var folders []string
	if exe, err := os.Executable(); err == nil {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		folders = nodeModulePaths(filepath.Dir(exe))
	}
	return append(folders, nodeGlobalPaths()...)
}

// mocksBuiltinModules are require('module').builtinModules of Node.js
// 25.2.1, which runs sf code-analyzer 5.16.0 here. The names with the
// node: prefix are available only with it.
var mocksBuiltinModules = map[string]bool{}

func init() {
	for _, name := range []string{
		"_http_agent", "_http_client", "_http_common", "_http_incoming", "_http_outgoing", "_http_server",
		"_stream_duplex", "_stream_passthrough", "_stream_readable", "_stream_transform", "_stream_wrap",
		"_stream_writable", "_tls_common", "_tls_wrap", "assert", "assert/strict", "async_hooks", "buffer",
		"child_process", "cluster", "console", "constants", "crypto", "dgram", "diagnostics_channel", "dns",
		"dns/promises", "domain", "events", "fs", "fs/promises", "http", "http2", "https", "inspector",
		"inspector/promises", "module", "net", "os", "path", "path/posix", "path/win32", "perf_hooks", "process",
		"punycode", "querystring", "readline", "readline/promises", "repl", "stream", "stream/consumers",
		"stream/promises", "stream/web", "string_decoder", "sys", "timers", "timers/promises", "tls",
		"trace_events", "tty", "url", "util", "util/types", "v8", "vm", "wasi", "worker_threads", "zlib",
	} {
		mocksBuiltinModules[name] = true
		mocksBuiltinModules["node:"+name] = true
	}
	for _, name := range []string{"node:sea", "node:sqlite", "node:test", "node:test/reporters"} {
		mocksBuiltinModules[name] = true
	}
}

// mocksRequireResolve ports the part of Node's require.resolve that
// valid-mock-module-path uses: a built-in module, an absolute path, or a
// package in the node_modules folders of mocksModuleLookupPaths, with the
// "exports" of its package.json (conditions require, node, node-addons,
// module-sync and default) or else its files, "main" and index files.
// It returns nil when the module is found.
func mocksRequireResolve(request string) error {
	notFound := &mocksResolveError{code: "MODULE_NOT_FOUND", message: "Cannot find module '" + request + "'"}
	if mocksBuiltinModules[request] {
		return nil
	}
	if filepath.IsAbs(request) {
		if mocksLoadAsFileOrDirectory(request, strings.HasSuffix(request, "/")) {
			return nil
		}
		return notFound
	}
	for _, folder := range mocksModuleLookupPaths() {
		found, err := mocksResolveExports(folder, request)
		if err != nil {
			return err
		}
		if found {
			return nil
		}
		base, _ := filepath.Abs(filepath.Join(folder, request))
		if mocksLoadAsFileOrDirectory(base, strings.HasSuffix(request, "/")) {
			return nil
		}
	}
	return notFound
}

var mocksModuleExtensions = []string{".js", ".json", ".node"}

func mocksIsFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func mocksIsDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// mocksLoadAsFileOrDirectory ports the search of Module._findPath for
// one base path: the file, the file with an extension, then the folder's
// package.json "main" and index files.
func mocksLoadAsFileOrDirectory(base string, trailingSlash bool) bool {
	if !trailingSlash {
		if mocksIsFile(base) {
			return true
		}
		for _, ext := range mocksModuleExtensions {
			if mocksIsFile(base + ext) {
				return true
			}
		}
	}
	if !mocksIsDir(base) {
		return false
	}
	if pkg := mocksReadPackage(base); pkg != nil {
		if main, ok := pkg.get("main").(string); ok && main != "" {
			file := filepath.Join(base, main)
			if mocksIsFile(file) {
				return true
			}
			for _, ext := range mocksModuleExtensions {
				if mocksIsFile(file + ext) {
					return true
				}
			}
			for _, ext := range mocksModuleExtensions {
				if mocksIsFile(filepath.Join(file, "index"+ext)) {
					return true
				}
			}
		}
	}
	for _, ext := range mocksModuleExtensions {
		if mocksIsFile(filepath.Join(base, "index"+ext)) {
			return true
		}
	}
	return false
}

// mocksOrderedObject is a JSON object with the order of its keys.
type mocksOrderedObject struct {
	keys   []string
	values map[string]any
}

func (o *mocksOrderedObject) get(key string) any {
	if o == nil {
		return nil
	}
	return o.values[key]
}

func (o *mocksOrderedObject) has(key string) bool {
	if o == nil {
		return false
	}
	_, ok := o.values[key]
	return ok
}

// mocksDecodeOrdered decodes a JSON value, with objects as
// *mocksOrderedObject.
func mocksDecodeOrdered(dec *json.Decoder) (any, error) {
	token, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := token.(type) {
	case json.Delim:
		switch t {
		case '{':
			object := &mocksOrderedObject{values: map[string]any{}}
			for dec.More() {
				keyToken, err := dec.Token()
				if err != nil {
					return nil, err
				}
				key, _ := keyToken.(string)
				value, err := mocksDecodeOrdered(dec)
				if err != nil {
					return nil, err
				}
				if _, seen := object.values[key]; !seen {
					object.keys = append(object.keys, key)
				}
				object.values[key] = value
			}
			_, err := dec.Token()
			return object, err
		case '[':
			list := []any{}
			for dec.More() {
				value, err := mocksDecodeOrdered(dec)
				if err != nil {
					return nil, err
				}
				list = append(list, value)
			}
			_, err := dec.Token()
			return list, err
		}
	}
	return token, nil
}

// mocksReadPackage reads the package.json of a folder, or returns nil.
// A file that is not valid JSON is read as no file; Node throws for it.
func mocksReadPackage(dir string) *mocksOrderedObject {
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return nil
	}
	value, err := mocksDecodeOrdered(json.NewDecoder(bytes.NewReader(data)))
	if err != nil {
		return nil
	}
	object, _ := value.(*mocksOrderedObject)
	return object
}

var mocksExportsPattern = regexp.MustCompile(`^((?:@[^/\\%]+/)?[^./\\%][^/\\%]*)(/.*)?$`)

var mocksResolveConditions = map[string]bool{"require": true, "node": true, "node-addons": true, "module-sync": true, "default": true}

// mocksResolveExports ports resolveExports of Node's CJS loader: when the
// package of the request in a node_modules folder has "exports", whether
// the request's subpath resolves to a file, or the error of the
// resolution.
func mocksResolveExports(folder, request string) (bool, error) {
	m := mocksExportsPattern.FindStringSubmatch(request)
	if m == nil {
		return false, nil
	}
	pkgPath, _ := filepath.Abs(filepath.Join(folder, m[1]))
	pkg := mocksReadPackage(pkgPath)
	if pkg == nil || pkg.get("exports") == nil {
		return false, nil
	}
	r := mocksExportsResolver{pkgJSON: filepath.Join(pkgPath, "package.json"), pkgPath: pkgPath}
	resolved, err := r.packageExportsResolve("."+m[2], pkg.get("exports"))
	if err != nil {
		return false, err
	}
	if mocksIsFile(resolved) {
		return true, nil
	}
	return false, &mocksResolveError{code: "MODULE_NOT_FOUND", message: "Cannot find module '" + resolved + "'"}
}

type mocksExportsResolver struct {
	pkgJSON, pkgPath string
}

func (r mocksExportsResolver) notExported(subpath string) error {
	if subpath == "." {
		return &mocksResolveError{code: "ERR_PACKAGE_PATH_NOT_EXPORTED", message: `No "exports" main defined in ` + r.pkgJSON}
	}
	return &mocksResolveError{code: "ERR_PACKAGE_PATH_NOT_EXPORTED", message: "Package subpath '" + subpath + `' is not defined by "exports" in ` + r.pkgJSON}
}

func (r mocksExportsResolver) invalidTarget(subpath string, target any) error {
	data, _ := json.Marshal(mocksPlainJSON(target))
	relError := false
	if s, ok := target.(string); ok && !strings.HasPrefix(s, "./") {
		relError = true
	}
	message := `Invalid "exports" target ` + string(data) + " defined for '" + subpath + "' in the package config " + r.pkgJSON
	if subpath == "." {
		message = `Invalid "exports" main target ` + string(data) + " defined in the package config " + r.pkgJSON
	}
	if relError {
		message += `; targets must start with "./"`
	}
	return &mocksResolveError{code: "ERR_INVALID_PACKAGE_TARGET", message: message}
}

// mocksPlainJSON converts decoded ordered values for json.Marshal.
func mocksPlainJSON(v any) any {
	switch x := v.(type) {
	case *mocksOrderedObject:
		m := map[string]any{}
		for k, value := range x.values {
			m[k] = mocksPlainJSON(value)
		}
		return m
	case []any:
		out := make([]any, len(x))
		for i, value := range x {
			out[i] = mocksPlainJSON(value)
		}
		return out
	}
	return v
}

func (r mocksExportsResolver) isConditionalSugar(exports any) (bool, error) {
	switch x := exports.(type) {
	case string, []any:
		return true, nil
	case *mocksOrderedObject:
		if len(x.keys) == 0 {
			return false, nil
		}
		sugar := false
		for i, key := range x.keys {
			current := key == "" || key[0] != '.'
			if i == 0 {
				sugar = current
			} else if sugar != current {
				return false, &mocksResolveError{code: "ERR_INVALID_PACKAGE_CONFIG", message: "Invalid package config " + r.pkgJSON + `. "exports" cannot contain some keys starting with '.' and some not. The exports object must either be an object of package subpaths or an object of main entry condition name keys only.`}
			}
		}
		return sugar, nil
	}
	return false, nil
}

// mocksPatternKeyCompare ports patternKeyCompare.
func mocksPatternKeyCompare(a, b string) int {
	aIndex, bIndex := strings.Index(a, "*"), strings.Index(b, "*")
	baseA, baseB := len(a), len(b)
	if aIndex != -1 {
		baseA = aIndex + 1
	}
	if bIndex != -1 {
		baseB = bIndex + 1
	}
	switch {
	case baseA > baseB:
		return -1
	case baseB > baseA:
		return 1
	case aIndex == -1:
		return 1
	case bIndex == -1:
		return -1
	case len(a) > len(b):
		return -1
	case len(b) > len(a):
		return 1
	}
	return 0
}

// packageExportsResolve ports packageExportsResolve: the file a subpath
// of the package's exports resolves to.
func (r mocksExportsResolver) packageExportsResolve(subpath string, exports any) (string, error) {
	sugar, err := r.isConditionalSugar(exports)
	if err != nil {
		return "", err
	}
	if sugar {
		exports = &mocksOrderedObject{keys: []string{"."}, values: map[string]any{".": exports}}
	}
	object, _ := exports.(*mocksOrderedObject)
	if object.has(subpath) && !strings.Contains(subpath, "*") && !strings.HasSuffix(subpath, "/") {
		resolved, result, err := r.resolveTarget(object.get(subpath), "", subpath, false)
		if err != nil {
			return "", err
		}
		if result != mocksTargetFound {
			return "", r.notExported(subpath)
		}
		return resolved, nil
	}
	bestMatch, bestMatchSubpath := "", ""
	if object != nil {
		for _, key := range object.keys {
			patternIndex := strings.Index(key, "*")
			if patternIndex == -1 || !strings.HasPrefix(subpath, key[:patternIndex]) {
				continue
			}
			trailer := key[patternIndex+1:]
			if len(subpath) >= len(key) && strings.HasSuffix(subpath, trailer) && mocksPatternKeyCompare(bestMatch, key) == 1 && strings.LastIndex(key, "*") == patternIndex {
				bestMatch = key
				bestMatchSubpath = subpath[patternIndex : len(subpath)-len(trailer)]
			}
		}
	}
	if bestMatch != "" {
		resolved, result, err := r.resolveTarget(object.get(bestMatch), bestMatchSubpath, bestMatch, true)
		if err != nil {
			return "", err
		}
		if result != mocksTargetFound {
			return "", r.notExported(subpath)
		}
		return resolved, nil
	}
	return "", r.notExported(subpath)
}

var mocksInvalidSegment = regexp.MustCompile(`(?i)(^|\\|/)((\.|%2e)(\.|%2e)?|(n|%6e|%4e)(o|%6f|%4f)(d|%64|%44)(e|%65|%45)(_|%5f)(m|%6d|%4d)(o|%6f|%4f)(d|%64|%44)(u|%75|%55)(l|%6c|%4c)(e|%65|%45)(s|%73|%53))?(\\|/|$)`)

// Results of resolveTarget besides a file: upstream's undefined (no
// condition matched) and null (a null target).
const (
	mocksTargetFound = iota
	mocksTargetUndefined
	mocksTargetNull
)

// resolveTarget ports resolvePackageTarget.
func (r mocksExportsResolver) resolveTarget(target any, subpath, key string, pattern bool) (string, int, error) {
	switch t := target.(type) {
	case string:
		if subpath != "" && !pattern && !strings.HasSuffix(t, "/") {
			return "", 0, r.invalidTarget(key, target)
		}
		if !strings.HasPrefix(t, "./") || mocksInvalidSegment.MatchString(t[2:]) {
			return "", 0, r.invalidTarget(key, target)
		}
		if subpath != "" && mocksInvalidSegment.MatchString(subpath) {
			return "", 0, &mocksResolveError{code: "ERR_INVALID_MODULE_SPECIFIER", message: "Invalid module \"" + strings.Replace(key, "*", subpath, 1) + "\" request is not a valid match in pattern \"" + key + "\" for the \"exports\" resolution of " + r.pkgJSON}
		}
		if pattern {
			t = strings.ReplaceAll(t, "*", subpath)
		} else {
			t += subpath
		}
		return filepath.Join(r.pkgPath, t), mocksTargetFound, nil
	case []any:
		if len(t) == 0 {
			return "", mocksTargetNull, nil
		}
		// lastErr is upstream's lastException: undefined (unset) until a
		// target is invalid or null.
		var lastErr error
		lastSet := false
		for _, item := range t {
			resolved, result, err := r.resolveTarget(item, subpath, key, pattern)
			if err != nil {
				var resolveErr *mocksResolveError
				if errors.As(err, &resolveErr) && resolveErr.code == "ERR_INVALID_PACKAGE_TARGET" {
					lastErr, lastSet = err, true
					continue
				}
				return "", 0, err
			}
			switch result {
			case mocksTargetUndefined:
				continue
			case mocksTargetNull:
				lastErr, lastSet = nil, true
				continue
			}
			return resolved, mocksTargetFound, nil
		}
		if lastErr != nil {
			return "", 0, lastErr
		}
		if lastSet {
			return "", mocksTargetNull, nil
		}
		return "", mocksTargetUndefined, nil
	case *mocksOrderedObject:
		for _, k := range t.keys {
			if mocksIsArrayIndex(k) {
				return "", 0, &mocksResolveError{code: "ERR_INVALID_PACKAGE_CONFIG", message: "Invalid package config " + r.pkgJSON + `. "exports" cannot contain numeric property keys.`}
			}
		}
		for _, k := range t.keys {
			if !mocksResolveConditions[k] {
				continue
			}
			resolved, result, err := r.resolveTarget(t.values[k], subpath, key, pattern)
			if err != nil {
				return "", 0, err
			}
			if result == mocksTargetUndefined {
				continue
			}
			return resolved, result, nil
		}
		return "", mocksTargetUndefined, nil
	case nil:
		return "", mocksTargetNull, nil
	}
	return "", 0, r.invalidTarget(key, target)
}

func mocksIsArrayIndex(key string) bool {
	if key == "" || (len(key) > 1 && key[0] == '0') {
		return false
	}
	for _, c := range key {
		if c < '0' || c > '9' {
			return false
		}
	}
	return len(key) <= 10
}
