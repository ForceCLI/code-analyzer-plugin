package importplugin

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"gopkg.in/yaml.v3"
)

// This file ports the file listing of no-unused-modules: ESLint 9.39.5's
// legacy FileEnumerator (lib/cli-engine/file-enumerator.js) with the
// CascadingConfigArrayFactory of @eslint/eslintrc 3.3.6, which decides
// which files the eslintrc configuration ignores and throws when no
// eslintrc configuration applies to a file.
//
// The configuration files are found as eslintrc finds them: in each
// folder from the file's up to the root (or a configuration with
// root: true), the first of .eslintrc.js, .eslintrc.cjs, .eslintrc.yaml,
// .eslintrc.yml, .eslintrc.json, .eslintrc and package.json (with an
// eslintConfig field); the home folder is skipped unless it is the
// working directory, and its configuration is the personal configuration
// when no other applies. The port reads root and ignorePatterns of JSON,
// YAML and package.json configurations. It does not run .eslintrc.js and
// .eslintrc.cjs files: they count as configurations without root and
// ignorePatterns. It does not load extends, parsers or plugins (so it
// neither takes ignorePatterns from extended configurations nor throws
// when they cannot be loaded), and does not validate the configurations.

// eslintrcConfigNotFound is eslintrc's ConfigurationNotFoundError.
type eslintrcConfigNotFound struct{ dir string }

func (e eslintrcConfigNotFound) Error() string {
	return "No ESLint configuration found in " + e.dir + "."
}

// eslintrcEslintrcConfig is the part of an eslintrc configuration the port
// reads.
type eslintrcEslintrcConfig struct {
	dir            string
	root           bool
	ignorePatterns []string
}

var eslintrcConfigFilenames = []string{".eslintrc.js", ".eslintrc.cjs", ".eslintrc.yaml", ".eslintrc.yml", ".eslintrc.json", ".eslintrc", "package.json"}

// eslintrcStripJSONComments replaces the comments of JSON text, outside its
// strings, with white space, as strip-json-comments does.
func eslintrcStripJSONComments(s string) string {
	var b strings.Builder
	inString := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inString {
			b.WriteByte(c)
			if c == '\\' && i+1 < len(s) {
				i++
				b.WriteByte(s[i])
			} else if c == '"' {
				inString = false
			}
			continue
		}
		switch {
		case c == '"':
			inString = true
			b.WriteByte(c)
		case c == '/' && i+1 < len(s) && s[i+1] == '/':
			for i < len(s) && s[i] != '\n' {
				b.WriteByte(' ')
				i++
			}
			if i < len(s) {
				b.WriteByte('\n')
			}
		case c == '/' && i+1 < len(s) && s[i+1] == '*':
			end := strings.Index(s[i+2:], "*/")
			stop := len(s)
			if end >= 0 {
				stop = i + 2 + end + 2
			}
			for ; i < stop; i++ {
				if s[i] == '\n' || s[i] == '\r' {
					b.WriteByte(s[i])
				} else {
					b.WriteByte(' ')
				}
			}
			i--
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// eslintrcLoadConfigFile reads the configuration of a file, or nil when a
// package.json file has no eslintConfig field.
func eslintrcLoadConfigFile(path string) (map[string]any, error) {
	name := filepath.Base(path)
	if strings.HasSuffix(name, ".js") || strings.HasSuffix(name, ".cjs") {
		return map[string]any{}, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	text := strings.TrimPrefix(string(data), "\uFEFF")
	var v any
	switch {
	case name == "package.json":
		if err := json.Unmarshal([]byte(text), &v); err != nil {
			return nil, errors.New("Cannot read config file: " + path + "\nError: " + err.Error())
		}
		pkg, _ := v.(map[string]any)
		config, ok := pkg["eslintConfig"]
		if !ok {
			return nil, nil
		}
		m, _ := config.(map[string]any)
		if m == nil {
			m = map[string]any{}
		}
		return m, nil
	case strings.HasSuffix(name, ".json"):
		if err := json.Unmarshal([]byte(eslintrcStripJSONComments(text)), &v); err != nil {
			return nil, errors.New("Cannot read config file: " + path + "\nError: " + err.Error())
		}
	default:
		if name == ".eslintrc" {
			text = eslintrcStripJSONComments(text)
		}
		if err := yaml.Unmarshal([]byte(text), &v); err != nil {
			return nil, errors.New("Cannot read config file: " + path + "\nError: " + err.Error())
		}
	}
	m, _ := v.(map[string]any)
	if m == nil {
		m = map[string]any{}
	}
	return m, nil
}

// eslintrcLoadInDirectory ports ConfigArrayFactory#loadInDirectory: the
// configuration of the first configuration file of the folder.
func eslintrcLoadInDirectory(dir string) *eslintrcEslintrcConfig {
	for _, name := range eslintrcConfigFilenames {
		path := filepath.Join(dir, name)
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		data, err := eslintrcLoadConfigFile(path)
		if err != nil {
			panic(err)
		}
		if data == nil {
			continue
		}
		config := &eslintrcEslintrcConfig{dir: dir, root: data["root"] == true}
		switch patterns := data["ignorePatterns"].(type) {
		case string:
			config.ignorePatterns = []string{patterns}
		case []any:
			for _, p := range patterns {
				config.ignorePatterns = append(config.ignorePatterns, jsString(p))
			}
		}
		return config
	}
	return nil
}

// eslintrcLoadESLintIgnore ports loadDefaultESLintIgnore: the patterns of
// .eslintignore in the working directory, or else of the eslintIgnore
// field of its package.json, and whether there is such a file.
func eslintrcLoadESLintIgnore(cwd string) ([]string, bool) {
	if data, err := os.ReadFile(filepath.Join(cwd, ".eslintignore")); err == nil {
		var patterns []string
		for _, line := range regexp.MustCompile(`\r?\n`).Split(string(data), -1) {
			if jsTrim(line) != "" && !strings.HasPrefix(line, "#") {
				patterns = append(patterns, line)
			}
		}
		return patterns, true
	}
	data, err := os.ReadFile(filepath.Join(cwd, "package.json"))
	if err != nil {
		return nil, false
	}
	var pkg map[string]any
	if err := json.Unmarshal([]byte(eslintrcStripJSONComments(string(data))), &pkg); err != nil {
		panic(errors.New("Cannot read config file: " + filepath.Join(cwd, "package.json") + "\nError: " + err.Error()))
	}
	value, ok := pkg["eslintIgnore"]
	if !ok {
		return nil, false
	}
	list, ok := value.([]any)
	if !ok {
		panic(errors.New("Package.json eslintIgnore property requires an array of paths"))
	}
	var patterns []string
	for _, p := range list {
		patterns = append(patterns, jsString(p))
	}
	return patterns, true
}

// ignorePkgPattern is an IgnorePattern of @eslint/eslintrc: patterns with
// the folder they are relative to.
type ignorePkgPattern struct {
	patterns []string
	basePath string
}

// patternsRelativeTo ports IgnorePattern#getPatternsRelativeTo.
func (p ignorePkgPattern) patternsRelativeTo(newBasePath string) []string {
	if newBasePath == p.basePath {
		return p.patterns
	}
	prefix := "/" + relativePath(newBasePath, p.basePath)
	var out []string
	for _, pattern := range p.patterns {
		head, body := "", pattern
		if strings.HasPrefix(pattern, "!") {
			head, body = "!", pattern[1:]
		}
		if strings.HasPrefix(body, "/") || strings.HasPrefix(body, "../") {
			out = append(out, head+prefix+body)
		} else {
			out = append(out, head+prefix+"/**/"+body)
		}
	}
	return out
}

// eslintrcCommonAncestorPath ports getCommonAncestorPath.
func eslintrcCommonAncestorPath(paths []string) string {
	result := paths[0]
	for _, b := range paths[1:] {
		a := result
		if len(a) < len(b) {
			result = a
		} else {
			result = b
		}
		lastSep := 0
		for j := 0; j < len(a) && j < len(b); j++ {
			if a[j] != b[j] {
				result = a[:lastSep]
				break
			}
			if a[j] == '/' {
				lastSep = j
			}
		}
	}
	if result == "" {
		return "/"
	}
	return result
}

// ignorePkgFunc ports the function of IgnorePattern.createIgnore: whether
// a path (a folder's ends with "/") is ignored, with dot files ignored
// unless dot is set.
type ignorePkgFunc func(filePath string, dot bool) bool

func eslintrcCreateIgnore(ignorePatterns []ignorePkgPattern) ignorePkgFunc {
	var bases []string
	for _, p := range ignorePatterns {
		bases = append(bases, p.basePath)
	}
	basePath := eslintrcCommonAncestorPath(bases)
	var patterns []string
	for _, p := range ignorePatterns {
		patterns = append(patterns, p.patternsRelativeTo(basePath)...)
	}
	ig := &ignorePkg{}
	ig.add(append([]string{".*", "!.eslintrc.*", "!../"}, patterns...))
	dotIg := &ignorePkg{}
	dotIg.add(patterns)
	return func(filePath string, dot bool) bool {
		rel := relativePath(basePath, filePath)
		if rel == "" {
			return false
		}
		if strings.HasSuffix(filePath, "/") {
			rel += "/"
		}
		if dot {
			return dotIg.ignores(rel)
		}
		return ig.ignores(rel)
	}
}

// eslintrcConfigFactory ports the parts of CascadingConfigArrayFactory that the
// file listing uses, with its caches.
type eslintrcConfigFactory struct {
	cwd           string
	home          string
	ignore        []string
	hasIgnoreFile bool
	chains        map[string][]*eslintrcEslintrcConfig
}

func eslintrcNewConfigFactory(cwd string) *eslintrcConfigFactory {
	home, _ := os.UserHomeDir()
	ignore, hasIgnoreFile := eslintrcLoadESLintIgnore(cwd)
	return &eslintrcConfigFactory{cwd: cwd, home: home, ignore: ignore, hasIgnoreFile: hasIgnoreFile, chains: map[string][]*eslintrcEslintrcConfig{}}
}

// chain ports _loadConfigInAncestors: the configurations of the folder and
// its ancestors, outermost first.
func (f *eslintrcConfigFactory) chain(dir string) []*eslintrcEslintrcConfig {
	if c, ok := f.chains[dir]; ok {
		return c
	}
	var result []*eslintrcEslintrcConfig
	if dir == f.home && f.cwd != f.home {
		f.chains[dir] = nil
		return nil
	}
	config := eslintrcLoadInDirectory(dir)
	if config != nil && config.root {
		result = []*eslintrcEslintrcConfig{config}
	} else {
		parent := filepath.Dir(dir)
		var parentChain []*eslintrcEslintrcConfig
		if parent != dir {
			parentChain = f.chain(parent)
		}
		result = append([]*eslintrcEslintrcConfig{}, parentChain...)
		if config != nil {
			result = append(result, config)
		}
	}
	f.chains[dir] = result
	return result
}

// ignoresFor ports getConfigArrayForFile followed by extractConfig's
// ignores: the ignore function of a file's folder. Without a
// configuration file it throws ConfigurationNotFoundError unless
// ignoreNotFound is set.
func (f *eslintrcConfigFactory) ignoresFor(filePath string, ignoreNotFound bool) ignorePkgFunc {
	dir := filepath.Dir(jsResolve(f.cwd, filePath))
	configs := f.chain(dir)
	if len(configs) == 0 && !f.hasIgnoreFile && f.home != "" {
		if personal := eslintrcLoadInDirectory(f.home); personal != nil {
			configs = []*eslintrcEslintrcConfig{personal}
		}
	}
	if !ignoreNotFound && len(configs) == 0 && !f.hasIgnoreFile {
		panic(eslintrcConfigNotFound{dir: dir})
	}
	patterns := []ignorePkgPattern{{patterns: []string{"/**/node_modules/*"}, basePath: f.cwd}}
	for _, c := range configs {
		if len(c.ignorePatterns) > 0 {
			patterns = append(patterns, ignorePkgPattern{patterns: c.ignorePatterns, basePath: c.dir})
		}
	}
	if len(f.ignore) > 0 {
		patterns = append(patterns, ignorePkgPattern{patterns: f.ignore, basePath: f.cwd})
	}
	return eslintrcCreateIgnore(patterns)
}

// eslintrcListedFile is an entry of FileEnumerator#iterateFiles.
type eslintrcListedFile struct {
	filename string
	ignored  bool
}

var eslintrcDotfilesPattern = jsregex.MustNew(`(?:^\.|[/\\]\.)[^/\\.].*`, "u")

// eslintrcListFiles ports FileEnumerator#iterateFiles with the given
// extensions: the files of each pattern (a file, a folder or a glob
// pattern relative to the working directory). It throws ESLint's errors
// for a pattern that matches no file or only ignored files, and
// ConfigurationNotFoundError for a listed file without a configuration.
func eslintrcListFiles(patterns []string, extensions []string) []eslintrcListedFile {
	cwd, _ := os.Getwd()
	factory := eslintrcNewConfigFactory(cwd)
	var escaped []string
	for _, e := range extensions {
		escaped = append(escaped, regexp.QuoteMeta(strings.TrimPrefix(e, ".")))
	}
	extensionPattern := jsregex.MustNew(`.\.(?:`+strings.Join(escaped, "|")+`)$`, "u")
	const (
		flagNone = iota
		flagIgnoredSilently
		flagIgnored
	)
	type entry struct {
		filePath string
		flag     int
	}
	var recurse func(dir string, dot, recursive bool, selector func(string) bool, out *[]entry)
	recurse = func(dir string, dot, recursive bool, selector func(string) bool, out *[]entry) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
		var ignores ignorePkgFunc
		for _, e := range entries {
			filePath := filepath.Join(dir, e.Name())
			info, err := os.Stat(filePath)
			if err != nil {
				continue
			}
			if ignores == nil && (info.Mode().IsRegular() || (recursive && info.IsDir())) {
				ignores = factory.ignoresFor(filePath, true)
			}
			if info.Mode().IsRegular() {
				var matched bool
				if selector != nil {
					matched = selector(filePath)
				} else {
					matched, _ = extensionPattern.Test(jsregex.TextFromString(filePath))
				}
				if !matched {
					continue
				}
				flag := flagNone
				if ignores(filePath, dot) {
					flag = flagIgnoredSilently
				}
				factory.ignoresFor(filePath, false)
				*out = append(*out, entry{filePath, flag})
			} else if recursive && info.IsDir() {
				if !ignores(filePath+"/", dot) {
					recurse(filePath, dot, recursive, selector, out)
				}
			}
		}
	}
	var result []eslintrcListedFile
	seen := map[string]bool{}
	for _, pattern := range patterns {
		if pattern == "" {
			continue
		}
		absolutePath := jsResolve(cwd, pattern)
		isDot, _ := eslintrcDotfilesPattern.Test(jsregex.TextFromString(pattern))
		var entries []entry
		info, err := os.Stat(absolutePath)
		switch {
		case err == nil && info.IsDir():
			recurse(absolutePath, isDot, true, nil, &entries)
		case err == nil && info.Mode().IsRegular():
			ignores := factory.ignoresFor(absolutePath, false)
			flag := flagNone
			if ignores(absolutePath, false) {
				flag = flagIgnored
			}
			entries = append(entries, entry{absolutePath, flag})
		case isGlob(pattern):
			directoryPath := jsResolve(cwd, eslintrcGlobParent(pattern))
			globPart := ""
			if len(absolutePath) > len(directoryPath)+1 {
				globPart = absolutePath[len(directoryPath)+1:]
			}
			recursive := strings.Contains(globPart, "**") || strings.ContainsAny(globPart, `/\`)
			selector := func(p string) bool {
				return importMinimatch(p, absolutePath, map[string]any{"dot": true, "matchBase": true})
			}
			recurse(directoryPath, isDot, recursive, selector, &entries)
		}
		foundRegardlessOfIgnored, found := false, false
		for _, e := range entries {
			foundRegardlessOfIgnored = true
			if e.flag == flagIgnoredSilently {
				continue
			}
			found = true
			if !seen[e.filePath] {
				seen[e.filePath] = true
				result = append(result, eslintrcListedFile{filename: e.filePath, ignored: e.flag == flagIgnored})
			}
		}
		if !foundRegardlessOfIgnored {
			panic(errors.New("No files matching '" + pattern + "' were found."))
		}
		if !found {
			panic(errors.New("All files matched by '" + pattern + "' are ignored."))
		}
	}
	return result
}
