package importplugin

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// errResolver is an error of eslint-module-utils/resolve.js with the name
// EslintPluginImportResolveError, whose message the rules report.
type errResolver struct{ message string }

func (e errResolver) Error() string { return e.message }

// nodeResolverConfig is the configuration of eslint-import-resolver-node.
type nodeResolverConfig struct {
	extensions      []string
	moduleDirectory []string
	paths           []string
}

// resolvers returns the resolvers of the settings in order, as
// resolverReducer of eslint-module-utils/resolve.js does: the value of
// "import/resolver", or the node resolver with "import/resolve" as its
// configuration.
func resolvers(settings map[string]any) ([]string, []any, error) {
	configured, ok := settings["import/resolver"]
	if !ok || configured == nil || configured == false || configured == "" {
		return []string{"node"}, []any{settings["import/resolve"]}, nil
	}
	var names []string
	var configs []any
	var reduce func(v any) error
	reduce = func(v any) error {
		switch r := v.(type) {
		case []any:
			for _, item := range r {
				if err := reduce(item); err != nil {
					return err
				}
			}
		case string:
			names = append(names, r)
			configs = append(configs, nil)
		case map[string]any:
			for _, key := range orderedKeys(r) {
				names = append(names, key)
				configs = append(configs, r[key])
			}
		default:
			return errResolver{"invalid resolver config"}
		}
		return nil
	}
	if err := reduce(configured); err != nil {
		return nil, nil, err
	}
	return names, configs, nil
}

// orderedKeys returns the keys of a decoded JSON object. JSON objects
// decoded into Go maps lose their order, so the keys are sorted; the
// configurations this port reads have one resolver.
func orderedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sortStrings(keys)
	return keys
}

// resolveModule ports fullResolve of eslint-module-utils/resolve.js: the
// path of the module that modulePath names from sourceFile, "" and true
// for a core module, and "" and false when no resolver finds it.
func resolveModule(modulePath, sourceFile string, settings map[string]any) (string, bool, error) {
	// new Set(settings['import/core-modules']): the elements of an array,
	// or the characters of a string.
	switch core := settings["import/core-modules"].(type) {
	case []any:
		for _, c := range core {
			if c == modulePath {
				return "", true, nil
			}
		}
	case string:
		for _, c := range core {
			if string(c) == modulePath {
				return "", true, nil
			}
		}
	}
	names, configs, err := resolvers(settings)
	if err != nil {
		return "", false, err
	}
	for i, name := range names {
		if name != "node" && name != "eslint-import-resolver-node" {
			return "", false, errResolver{`unable to load resolver "` + name + `".`}
		}
		path, found := nodeResolve(modulePath, sourceFile, nodeConfig(configs[i]))
		if found {
			return path, true, nil
		}
	}
	return "", false, nil
}

func nodeConfig(v any) nodeResolverConfig {
	config := nodeResolverConfig{extensions: []string{".mjs", ".js", ".json", ".node"}}
	m, ok := v.(map[string]any)
	if !ok {
		return config
	}
	strings := func(v any) []string {
		switch list := v.(type) {
		case []any:
			var out []string
			for _, s := range list {
				if str, ok := s.(string); ok {
					out = append(out, str)
				}
			}
			return out
		case string:
			return []string{list}
		}
		return nil
	}
	if ext, ok := m["extensions"]; ok {
		config.extensions = strings(ext)
	}
	config.moduleDirectory = strings(m["moduleDirectory"])
	config.paths = strings(m["paths"])
	return config
}

// nodeResolve ports eslint-import-resolver-node 0.3.10 with resolve
// 2.0.0-next.7's resolveSync (preserveSymlinks, no package exports).
func nodeResolve(source, file string, config nodeResolverConfig) (string, bool) {
	if isCoreModule(source) {
		return "", true
	}
	abs, err := filepath.Abs(file)
	if err != nil {
		return "", false
	}
	r := &resolver{config: config, filter: true}
	path, err := r.resolve(source, filepath.Dir(abs))
	if err != nil {
		return "", false
	}
	return path, true
}

var relativePathPattern = regexp.MustCompile(`^(?:\.\.?(?:/|$)|/|([A-Za-z]:)?[/\\])`)
var nodeModulesPattern = regexp.MustCompile(`[/\\]node_modules[/\\]*$`)

var errNotFound = errors.New("module not found")

type resolver struct {
	config nodeResolverConfig
	// filter applies the node resolver's packageFilter, which prefers a
	// package's "module" and "jsnext:main" entries over "main".
	filter bool
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && (info.Mode().IsRegular() || info.Mode()&os.ModeNamedPipe != 0)
}

func isDirectory(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// jsResolve ports path.resolve for absolute bases.
func jsResolve(base string, parts ...string) string {
	p := base
	for _, part := range parts {
		if filepath.IsAbs(part) {
			p = part
		} else {
			p = filepath.Join(p, part)
		}
	}
	return filepath.Clean(p)
}

func (r *resolver) resolve(x, basedir string) (string, error) {
	start := jsResolve(basedir)
	if !isDirectory(start) {
		return "", errNotFound
	}
	if relativePathPattern.MatchString(x) {
		res := jsResolve(start, x)
		if x == "." || x == ".." || strings.HasSuffix(x, "/") {
			res += "/"
		}
		if m, err := r.loadAsFile(res); err != nil {
			return "", err
		} else if m != "" {
			return m, nil
		}
		if m, err := r.loadAsDirectory(res); err != nil {
			return "", err
		} else if m != "" {
			return m, nil
		}
		return "", errNotFound
	}
	if isCoreModule(x) {
		return x, nil
	}
	for _, dir := range r.packageCandidates(x, start) {
		if !isDirectory(filepath.Dir(dir)) {
			continue
		}
		if m, err := r.loadAsFile(dir); err != nil {
			return "", err
		} else if m != "" {
			return m, nil
		}
		if m, err := r.loadAsDirectory(dir); err != nil {
			return "", err
		} else if m != "" {
			return m, nil
		}
	}
	return "", errNotFound
}

func (r *resolver) packageCandidates(x, start string) []string {
	modules := r.config.moduleDirectory
	if len(modules) == 0 {
		modules = []string{"node_modules"}
	}
	paths := []string{start}
	for {
		parent := filepath.Dir(paths[len(paths)-1])
		if parent == paths[len(paths)-1] {
			break
		}
		paths = append(paths, parent)
	}
	var dirs []string
	for _, p := range paths {
		for _, m := range modules {
			dirs = append(dirs, jsResolve("/", p, m))
		}
	}
	extra := r.config.paths
	if extra == nil {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			extra = []string{filepath.Join(home, ".node_modules"), filepath.Join(home, ".node_libraries")}
		}
	}
	dirs = append(dirs, extra...)
	for i := range dirs {
		dirs[i] = filepath.Join(dirs[i], x)
	}
	return dirs
}

func (r *resolver) loadAsFile(x string) (string, error) {
	if isFile(x) {
		return x, nil
	}
	for _, ext := range r.config.extensions {
		if isFile(x + ext) {
			return x + ext, nil
		}
	}
	return "", nil
}

// readPackage reads a package.json file, applying the node resolver's
// packageFilter. It returns nil for a file that is not valid JSON.
func (r *resolver) readPackage(pkgfile, dir string) map[string]any {
	data, err := os.ReadFile(pkgfile)
	if err != nil {
		return nil
	}
	var pkg map[string]any
	if json.Unmarshal(data, &pkg) != nil {
		return nil
	}
	if r.filter {
		r.packageFilter(pkg, dir)
	}
	return pkg
}

// packageFilter ports packageFilter of eslint-import-resolver-node.
func (r *resolver) packageFilter(pkg map[string]any, dir string) {
	inner := &resolver{config: r.config}
	for _, field := range []string{"module", "jsnext:main"} {
		v, ok := pkg[field]
		if !ok || v == nil || v == false || v == "" {
			continue
		}
		entry := "./" + strings.TrimPrefix(jsString(v), "./")
		if _, err := inner.resolve(entry, dir); err == nil {
			pkg["main"] = v
			return
		}
	}
}

func jsString(v any) string {
	switch s := v.(type) {
	case string:
		return s
	case bool:
		if s {
			return "true"
		}
		return "false"
	case float64:
		data, _ := json.Marshal(s)
		return string(data)
	}
	data, _ := json.Marshal(v)
	return string(data)
}

func (r *resolver) loadAsDirectory(x string) (string, error) {
	pkgfile := filepath.Join(x, "package.json")
	if isFile(pkgfile) {
		pkg := r.readPackage(pkgfile, x)
		if main, ok := pkg["main"]; ok && main != nil && main != false && main != "" && main != 0.0 {
			mainPath, ok := main.(string)
			if !ok {
				return "", errors.New("package main must be a string")
			}
			if mainPath == "." || mainPath == "./" {
				mainPath = "index"
			}
			full := jsResolve(x, mainPath)
			if m, err := r.loadAsFile(full); err == nil && m != "" {
				return m, nil
			}
			if n, err := r.loadAsDirectory(full); err == nil && n != "" {
				return n, nil
			}
			if m, err := r.loadAsFile(jsResolve(x, "index")); err == nil && m != "" {
				return m, nil
			}
			return "", errors.New("incorrect package main")
		}
	}
	return r.loadAsFile(filepath.Join(x, "index"))
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
