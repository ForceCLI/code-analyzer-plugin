package flatconfig

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/octoberswimmer/skyfire/estree/ast"
)

// nodeBuiltinModules are the modules of Node.js 25 that import and require
// load without a "node:" prefix.
var nodeBuiltinModules = []string{
	"assert", "assert/strict", "async_hooks", "buffer", "child_process", "cluster", "console", "constants",
	"crypto", "dgram", "diagnostics_channel", "dns", "dns/promises", "domain", "events", "fs", "fs/promises",
	"http", "http2", "https", "inspector", "inspector/promises", "module", "net", "os", "path", "path/posix",
	"path/win32", "perf_hooks", "process", "punycode", "querystring", "readline", "readline/promises", "repl",
	"stream", "stream/consumers", "stream/promises", "stream/web", "string_decoder", "sys", "timers",
	"timers/promises", "tls", "trace_events", "tty", "url", "util", "util/types", "v8", "vm", "wasi",
	"worker_threads", "zlib",
}

// moduleRecord is what an import of a module gives: its default export
// (module.exports for a CommonJS module) and the named exports the port
// knows.
type moduleRecord struct {
	defaultExport Value
	named         map[string]Value
}

// installedPackage is a package found in a node_modules folder.
type installedPackage struct {
	name    string
	dir     string
	version string
	json    map[string]any
}

func (e *evaluator) loadModule(specifier string, at ast.Node) (*moduleRecord, error) {
	pos := position{}
	if at != nil {
		pos = e.position(at)
	}
	switch {
	case strings.HasPrefix(specifier, "node:") || slices.Contains(nodeBuiltinModules, specifier):
		return nil, e.unsupportedAt(pos, fmt.Sprintf("the Node.js module '%s'", strings.TrimPrefix(specifier, "node:")))
	case specifier == "" || strings.HasPrefix(specifier, ".") || strings.HasPrefix(specifier, "/") || strings.Contains(specifier, ":") || strings.HasPrefix(specifier, "#"):
		return nil, e.unsupportedAt(pos, fmt.Sprintf("an import of '%s', which is not a package", specifier))
	}
	name, subpath, ok := splitPackageSpecifier(specifier)
	if !ok {
		return nil, e.unsupportedAt(pos, fmt.Sprintf("an import of '%s', which is not a valid package name", specifier))
	}
	pkg, err := e.findPackage(name)
	if err != nil {
		if u, ok := err.(*UnsupportedError); ok && u.Line == 0 {
			u.Line, u.Column = pos.line, pos.column
		}
		return nil, err
	}
	if pkg == nil {
		file := e.file
		if real, err := filepath.EvalSymlinks(file); err == nil {
			file = real
		}
		if e.esm {
			return nil, &ModuleError{Message: fmt.Sprintf("Cannot find package '%s' imported from %s", name, file)}
		}
		return nil, &ModuleError{Message: fmt.Sprintf("Cannot find module '%s'\nRequire stack:\n- %s", specifier, file)}
	}
	handler, ok := knownPackages[name]
	if !ok {
		return nil, e.unsupportedAt(pos, fmt.Sprintf("the package '%s'", name))
	}
	record, construct, err := handler(e, pkg, subpath)
	if err != nil {
		return nil, err
	}
	if record == nil {
		return nil, e.unsupportedAt(pos, construct)
	}
	return record, nil
}

// splitPackageSpecifier splits a bare specifier into the package name and
// the subpath ("" or "/..." ).
func splitPackageSpecifier(specifier string) (string, string, bool) {
	parts := strings.SplitN(specifier, "/", 3)
	if strings.HasPrefix(specifier, "@") {
		if len(parts) < 2 || parts[0] == "@" || parts[1] == "" {
			return "", "", false
		}
		name := parts[0] + "/" + parts[1]
		return name, strings.TrimPrefix(specifier, name), true
	}
	if parts[0] == "" {
		return "", "", false
	}
	return parts[0], strings.TrimPrefix(specifier, parts[0]), true
}

// findPackage looks for a package as Node.js does: in the node_modules
// folder of the file's folder and of each parent folder, and for
// require also in the NODE_PATH folders, $HOME/.node_modules and
// $HOME/.node_libraries. It returns nil when there is none.
func (e *evaluator) findPackage(name string) (*installedPackage, error) {
	var folders []string
	for dir := e.dir; ; dir = filepath.Dir(dir) {
		if filepath.Base(dir) != "node_modules" {
			folders = append(folders, filepath.Join(dir, "node_modules"))
		}
		if parent := filepath.Dir(dir); parent == dir {
			break
		}
	}
	if !e.esm {
		for _, p := range filepath.SplitList(os.Getenv("NODE_PATH")) {
			if p != "" {
				folders = append(folders, p)
			}
		}
		if home, err := os.UserHomeDir(); err == nil {
			folders = append(folders, filepath.Join(home, ".node_modules"), filepath.Join(home, ".node_libraries"))
		}
	}
	for _, folder := range folders {
		dir := filepath.Join(folder, filepath.FromSlash(name))
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, "package.json"))
		if err != nil {
			return nil, &UnsupportedError{File: e.file, Construct: fmt.Sprintf("the package '%s' in %s, which has no package.json", name, dir)}
		}
		var manifest map[string]any
		if err := json.Unmarshal(data, &manifest); err != nil {
			return nil, &ModuleError{Message: fmt.Sprintf("Invalid package config %s.", filepath.Join(dir, "package.json"))}
		}
		version, _ := manifest["version"].(string)
		// Node.js resolves the package's own imports from its real path.
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			dir = real
		}
		return &installedPackage{name: name, dir: dir, version: version, json: manifest}, nil
	}
	return nil, nil
}

// packageScopeType returns the "type" of the package.json that Node.js
// uses for a file in dir: the nearest one in dir or a parent folder,
// stopping at a node_modules folder.
func packageScopeType(dir string) (string, string, error) {
	for {
		file := filepath.Join(dir, "package.json")
		if data, err := os.ReadFile(file); err == nil {
			var manifest map[string]any
			if err := json.Unmarshal(data, &manifest); err != nil {
				return "", "", &ModuleError{Message: fmt.Sprintf("Invalid package config %s.", file)}
			}
			t, _ := manifest["type"].(string)
			return t, file, nil
		}
		if filepath.Base(dir) == "node_modules" {
			return "", "", nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", "", nil
		}
		dir = parent
	}
}
