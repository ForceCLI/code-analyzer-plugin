package eslint

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/flatconfig"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/minimatch"
)

// configStatus is the status that config-array's getConfigWithStatus
// gives a file.
type configStatus int

const (
	statusMatched configStatus = iota
	statusIgnored
	statusUnconfigured
	statusExternal
)

// configArray ports the parts of ESLint 9.39.5's FlatConfigArray (with
// @eslint/config-array 0.21.2) that decide which configuration objects
// apply to a file and what they give it. Its elements are ESLint's
// default configuration, upstream's base configuration and the user's
// configuration objects, in that order, as ESLint builds the array from
// its defaults, the baseConfig option and the overrideConfig option.
type configArray struct {
	// baseDirectory is ESLint's cwd option, which file patterns are
	// relative to.
	baseDirectory string
	elements      []configElement
	user          *userFlatConfig
	// globalIgnores are the ignores of the objects that have only
	// ignores: ESLint's default ignores and the user's.
	globalIgnores [][]string
	// cssLanguage reports whether a file is linted with @eslint/css's
	// language, whose language options validation differs.
	cssLanguage func(file string) bool
	// validateOptions validates the options the user's objects give a
	// rule that is on; nil skips the validation.
	validateOptions func(name string, entry ruleEntry) error

	dirMu    sync.Mutex
	dirCache map[string]bool
}

// eslintDefaultElements are the elements of ESLint's default
// configuration (lib/config/default-config.js) that matter here: the
// core rules plugin, which applies to every file, and the files that
// ESLint lints by default. Its default ignores are in
// eslintDefaultIgnores.
func eslintDefaultElements() []configElement {
	return []configElement{
		{plugins: []string{"@"}},
		{files: []string{".js", ".mjs"}},
		{files: []string{".cjs"}},
	}
}

var eslintDefaultIgnores = []string{"**/node_modules/", ".git/"}

func newConfigArray(baseDirectory string, base []configElement, user *userFlatConfig) *configArray {
	a := &configArray{baseDirectory: baseDirectory, user: user, dirCache: map[string]bool{}}
	a.elements = append(a.elements, eslintDefaultElements()...)
	a.elements = append(a.elements, base...)
	a.globalIgnores = [][]string{eslintDefaultIgnores}
	if user != nil {
		for _, element := range user.elements {
			if element.user.global {
				a.globalIgnores = append(a.globalIgnores, element.user.ignores)
			}
			a.elements = append(a.elements, element)
		}
	}
	return a
}

var minimatchCache sync.Map

// doMatch matches a path relative to the base directory against a
// pattern with config-array's minimatch options (dot: true).
func doMatch(path, pattern string) bool {
	cached, ok := minimatchCache.Load(pattern)
	if !ok {
		cached, _ = minimatchCache.LoadOrStore(pattern, minimatch.New(pattern, minimatch.Options{Dot: true}))
	}
	return cached.(*minimatch.Pattern).Match(path)
}

// shouldIgnorePath ports config-array's shouldIgnorePath: a pattern that
// starts with "!" unignores a path that earlier patterns ignore.
func shouldIgnorePath(ignoreLists [][]string, relativePath string) bool {
	ignored := false
	for _, ignores := range ignoreLists {
		for _, pattern := range ignores {
			if !ignored {
				if !strings.HasPrefix(pattern, "!") {
					ignored = doMatch(relativePath, pattern)
				}
				continue
			}
			if strings.HasPrefix(pattern, "!") {
				// minimatch's flipNegate option: the pattern without its
				// negation matches.
				ignored = !doMatch(relativePath, strings.TrimLeft(pattern, "!"))
			}
		}
	}
	return ignored
}

var externalPath = regexp.MustCompile(`^\.\.(?:/|$)`)

func (a *configArray) relativePath(file string) string {
	if a.baseDirectory == "" {
		return filepath.ToSlash(file)
	}
	relative, err := filepath.Rel(a.baseDirectory, file)
	if err != nil {
		return ".."
	}
	return filepath.ToSlash(relative)
}

// isDirectoryIgnored ports ConfigArray.isDirectoryIgnored for the folder
// of a file, given relative to the base directory.
func (a *configArray) isDirectoryIgnored(relativeDir string) bool {
	if relativeDir == "" || relativeDir == "." {
		return false
	}
	if externalPath.MatchString(relativeDir) {
		return true
	}
	a.dirMu.Lock()
	defer a.dirMu.Unlock()
	if result, ok := a.dirCache[relativeDir]; ok {
		return result
	}
	parts := strings.Split(relativeDir, "/")
	check := ""
	result := false
	for _, part := range parts {
		check += part + "/"
		cached, ok := a.dirCache[check]
		if !ok {
			cached = shouldIgnorePath(a.globalIgnores, check)
			a.dirCache[check] = cached
		}
		if result = cached; result {
			break
		}
	}
	a.dirCache[relativeDir] = result
	return result
}

// status returns the status of a file, as getConfigWithStatus gives it,
// without building the file's configuration.
func (a *configArray) status(file string) configStatus {
	relative := a.relativePath(file)
	if a.baseDirectory != "" {
		if externalPath.MatchString(relative) {
			return statusExternal
		}
		if a.isDirectoryIgnored(pathDir(relative)) || shouldIgnorePath(a.globalIgnores, relative) {
			return statusIgnored
		}
	}
	found := false
	for i := range a.elements {
		if applies, configures := a.elements[i].appliesTo(file, relative); applies && configures {
			found = true
			break
		}
	}
	if !found {
		return statusUnconfigured
	}
	return statusMatched
}

func pathDir(relative string) string {
	if i := strings.LastIndex(relative, "/"); i >= 0 {
		return relative[:i]
	}
	return ""
}

var universalPattern = regexp.MustCompile(`^\*$|^!|/\*{1,2}$`)

// appliesTo reports whether an element applies to a file and whether it
// makes the file one that ESLint configures, which takes a match of a
// files pattern that is not universal ("*", "!..." or one ending in "/*"
// or "/**").
func (c configElement) appliesTo(file, relative string) (bool, bool) {
	if c.user == nil {
		if !c.matches(file) {
			return false, false
		}
		return true, c.hasFilesPattern()
	}
	u := c.user
	if !u.hasFiles {
		if !u.hasIgnores {
			return true, false
		}
		if u.global {
			return false, false
		}
		if shouldIgnorePath([][]string{u.ignores}, relative) {
			return false, false
		}
		return true, false
	}
	var universal, nonUniversal [][]string
	for _, entry := range u.patterns {
		all := true
		for _, p := range entry {
			if !universalPattern.MatchString(p) {
				all = false
				break
			}
		}
		if all {
			universal = append(universal, entry)
		} else {
			nonUniversal = append(nonUniversal, entry)
		}
	}
	if len(nonUniversal) > 0 && u.pathMatches(nonUniversal, relative) {
		return true, true
	}
	if len(universal) > 0 && u.pathMatches(universal, relative) {
		return true, false
	}
	return false, false
}

// pathMatches ports config-array's pathMatches: a files entry matches
// and the object's ignores do not.
func (u *userElement) pathMatches(patterns [][]string, relative string) bool {
	matched := false
	for _, entry := range patterns {
		all := true
		for _, p := range entry {
			if !doMatch(relative, p) {
				all = false
				break
			}
		}
		if all {
			matched = true
			break
		}
	}
	if matched && u.hasIgnores {
		matched = !shouldIgnorePath([][]string{u.ignores}, relative)
	}
	return matched
}

// fileConfiguration is what the configuration array gives a file.
type fileConfiguration struct {
	rules map[string]ruleEntry
	// ruleOrder lists the rules the user's objects set, in the order the
	// merged rules object has them.
	ruleOrder []string
	// plugins are the namespaces of the plugins of the merged
	// configuration.
	plugins map[string]bool
	// userElements are the user's objects that apply to the file, in
	// order.
	userElements []*userElement
}

// configFor ports getConfigWithStatus and the Config constructor
// (lib/config/config.js) for a file: it merges the elements that apply to
// the file, as the flat config schema merges rules (a later entry
// replaces an earlier one, except that an entry with only a severity
// keeps the earlier options), and validates the result. The error is a
// *configError for an exception that ESLint throws, an
// *unsupportedConfigError for a rule the port cannot check, or the
// normalize error of the user's array.
func (a *configArray) configFor(file string) (*fileConfiguration, configStatus, error) {
	if a.user != nil && a.user.normalizeErr != nil {
		return nil, statusMatched, a.user.normalizeErr
	}
	status := a.status(file)
	if status != statusMatched {
		return nil, status, nil
	}
	relative := a.relativePath(file)
	result := &fileConfiguration{rules: map[string]ruleEntry{}, plugins: map[string]bool{}}
	inOrder := map[string]bool{}
	for i := range a.elements {
		element := &a.elements[i]
		if applies, _ := element.appliesTo(file, relative); !applies {
			continue
		}
		if element.user != nil && element.user.mergeErr != nil {
			return nil, status, element.user.mergeErr
		}
		for _, plugin := range element.plugins {
			result.plugins[plugin] = true
		}
		mergeRules(result.rules, element.rules)
		if element.user != nil {
			result.userElements = append(result.userElements, element.user)
			for _, id := range element.user.ruleOrder {
				if !inOrder[id] {
					inOrder[id] = true
					result.ruleOrder = append(result.ruleOrder, id)
				}
			}
		}
	}
	if err := a.validate(file, result); err != nil {
		return nil, status, err
	}
	return result, status, nil
}

func mergeRules(rules map[string]ruleEntry, add map[string]ruleEntry) {
	for name, entry := range add {
		if previous, ok := rules[name]; ok && len(entry.Options) == 0 {
			entry = ruleEntry{Severity: entry.Severity, Options: previous.Options, fromUser: previous.fromUser}
		}
		rules[name] = entry
	}
}

// validate ports the validation of the Config constructor for what the
// user's objects add: the language options of ESLint's JavaScript
// language and the rules (validateRulesConfig).
func (a *configArray) validate(file string, config *fileConfiguration) error {
	if len(config.userElements) == 0 {
		return nil
	}
	if a.cssLanguage == nil || !a.cssLanguage(file) {
		if err := validateJSLanguageOptions(config.userElements); err != nil {
			return err
		}
	}
	for _, id := range config.ruleOrder {
		entry := config.rules[id]
		if entry.Severity == 0 {
			continue
		}
		if err := checkRuleExists(id, entry, config.plugins); err != nil {
			return err
		}
		if entry.fromUser && a.validateOptions != nil {
			if err := a.validateOptions(id, entry); err != nil {
				return err
			}
		}
	}
	return nil
}

// validateJSLanguageOptions ports validateLanguageOptions of ESLint's
// JavaScript language for the globals and the other keys that the user's
// objects set.
func validateJSLanguageOptions(elements []*userElement) error {
	invalidGlobals := false
	var globals []*flatconfig.Object
	unknown := ""
	for _, u := range elements {
		if u.invalidGlobals {
			invalidGlobals = true
			globals = nil
		} else if u.globals != nil {
			invalidGlobals = false
			globals = append(globals, u.globals)
		}
		if unknown == "" {
			unknown = u.unknownLanguageOption
		}
	}
	prefix := `Key "languageOptions": `
	if invalidGlobals {
		return &configError{"TypeError", prefix + `Key "globals": Expected an object.`}
	}
	for _, g := range globals {
		for _, key := range g.Keys() {
			if strings.TrimSpace(key) != key {
				return &configError{"TypeError", prefix + fmt.Sprintf(`Key "globals": Global "%s" has leading or trailing whitespace.`, key)}
			}
			value, _ := g.Get(key)
			if value == flatconfig.Undefined {
				continue
			}
			if !validGlobalValue(value) {
				return &configError{"TypeError", prefix + fmt.Sprintf(`Key "globals": Key "%s": Expected "readonly", "writable", or "off".`, key)}
			}
		}
	}
	if unknown != "" {
		return &configError{"TypeError", prefix + fmt.Sprintf(`Unexpected key "%s" found.`, unknown)}
	}
	return nil
}

func validGlobalValue(v flatconfig.Value) bool {
	switch x := v.(type) {
	case nil, bool:
		return true
	case string:
		switch x {
		case "true", "writable", "writeable", "false", "readonly", "readable", "off":
			return true
		}
	}
	return false
}

// parseRuleID splits a rule ID into its plugin namespace and rule name, as
// ESLint's parseRuleId does; core rules have the namespace "@".
func parseRuleID(id string) (string, string) {
	if !strings.Contains(id, "/") {
		return "@", id
	}
	var namespace string
	if strings.HasPrefix(id, "@") {
		namespace = id[:strings.LastIndex(id, "/")]
	} else {
		namespace = id[:strings.Index(id, "/")]
	}
	return namespace, id[len(namespace)+1:]
}

// ruleExists reports whether the plugin of a namespace that the port knows
// has a rule, and whether the port knows the answer: it knows the core
// rules of ESLint 9.39.5 and the rules of the catalog.
func ruleExists(namespace, name string) (exists bool, known bool) {
	id := name
	if namespace != "@" {
		id = namespace + "/" + name
	}
	if _, ok := LookupRule(id); ok {
		return true, true
	}
	if namespace == "@" {
		return deprecatedCoreRulesNotInCatalog[name], true
	}
	if _, bundled := bundledNamespaces[namespace]; bundled {
		return false, false
	}
	return false, true
}

// bundledNamespaces are the namespaces of the plugins of the base
// configuration.
var bundledNamespaces = map[string]bool{
	"@lwc/lwc": true, "@lwc/lwc-platform": true, "@salesforce/lightning": true, "@salesforce-ux/slds": true,
	"@typescript-eslint": true, "import": true, "jest": true, "jsx-a11y": true, "react": true, "react-hooks": true, "css": true,
}

// checkRuleExists ports the rule lookup of validateRulesConfig and the
// messages of throwRuleNotFoundError for a rule that is on.
func checkRuleExists(id string, entry ruleEntry, plugins map[string]bool) error {
	namespace, name := parseRuleID(id)
	header := fmt.Sprintf(`Key "rules": Key "%s"`, id)
	if !plugins[namespace] {
		return &configError{"TypeError", fmt.Sprintf(`%s: Could not find plugin "%s" in configuration.`, header, namespace)}
	}
	exists, known := ruleExists(namespace, name)
	if !known {
		return &unsupportedConfigError{fmt.Sprintf("the rule '%s', which the port has no description of", id)}
	}
	if !exists {
		if replacement, ok := removedCoreRuleReplacements[name]; namespace == "@" && ok {
			return &configError{"TypeError", fmt.Sprintf(`%s: Rule "%s" was removed and replaced by "%s".`, header, name, strings.Join(replacement, ","))}
		}
		message := fmt.Sprintf(`%s: Could not find "%s" in plugin "%s".`, header, name, namespace)
		for _, other := range pluginOrder(plugins) {
			if found, _ := ruleExists(other, name); found {
				message += fmt.Sprintf(` Did you mean "%s/%s"?`, other, name)
				break
			}
		}
		return &configError{"TypeError", message}
	}
	if _, ok := LookupRule(id); !ok && len(entry.Options) > 0 {
		// A deprecated core rule that the catalog lacks: the port does
		// not have its options schema.
		return &unsupportedConfigError{fmt.Sprintf("options for the deprecated rule '%s'", id)}
	}
	return nil
}

// pluginOrder returns the namespaces of a merged configuration in the
// order the merged plugins object has them: the core rules first, then the
// others as the elements add them. The port does not keep that order, so
// the others come sorted.
func pluginOrder(plugins map[string]bool) []string {
	var others []string
	for p := range plugins {
		if p != "@" {
			others = append(others, p)
		}
	}
	sort.Strings(others)
	if plugins["@"] {
		return append([]string{"@"}, others...)
	}
	return others
}

// settingsFor merges the settings of the user's objects into the settings
// of the base configuration, as the flat config schema's deepMerge does.
func settingsFor(base map[string]any, elements []*userElement) map[string]any {
	result := base
	for _, u := range elements {
		if u.settings == nil {
			continue
		}
		converted, _ := toOptionValue(u.settings)
		result = deepMerge(result, converted.(map[string]any))
	}
	return result
}

func deepMerge(first, second map[string]any) map[string]any {
	result := make(map[string]any, len(first)+len(second))
	for k, v := range first {
		result[k] = v
	}
	for k, v := range second {
		if k == "__proto__" {
			continue
		}
		f, inFirst := first[k]
		fm, firstIsObject := f.(map[string]any)
		sm, secondIsObject := v.(map[string]any)
		if inFirst && firstIsObject && secondIsObject {
			result[k] = deepMerge(fm, sm)
			continue
		}
		result[k] = v
	}
	return result
}

// linterOptionsFor applies the linterOptions of the user's objects.
func linterOptionsFor(elements []*userElement, noInline *bool, unused, unusedInline *string) {
	for _, u := range elements {
		if v := u.linterOptions.noInlineConfig; v != nil {
			*noInline = *v
		}
		if v := u.linterOptions.reportUnusedDisableDirectives; v != nil {
			*unused = *v
		}
		if v := u.linterOptions.reportUnusedInlineConfigs; v != nil {
			*unusedInline = *v
		}
	}
}

// userGlobals returns the globals of the user's objects as name and value
// pairs, in order; values are normalized as ESLint normalizes them.
func userGlobals(elements []*userElement) []globalEntry {
	var result []globalEntry
	for _, u := range elements {
		if u.invalidGlobals {
			result = nil
			continue
		}
		if u.globals == nil {
			continue
		}
		for _, key := range u.globals.Keys() {
			value, _ := u.globals.Get(key)
			if value == flatconfig.Undefined {
				continue
			}
			result = append(result, globalEntry{key, value})
		}
	}
	return result
}

type globalEntry struct {
	name  string
	value any
}

// explainConfigError returns the message of the engine error for an
// exception of the configuration lookup of a file, as upstream's
// wrapESLintError gives it, without the stack trace and the ESLint
// options: when the user's configuration alone, with ESLint's defaults,
// also throws for a file "dummy.js" in the current folder, that error is
// reported for 'ESLint.calculateConfigForFile'.
func (a *configArray) explainConfigError(err *configError, file string) string {
	fcn := fmt.Sprintf("ESLint.calculateConfigForFile(%s)", jsonString(file))
	if user := a.user; user != nil {
		cwd, _ := os.Getwd()
		isolated := newConfigArray(cwd, nil, user)
		isolated.cssLanguage = a.cssLanguage
		isolated.validateOptions = a.validateOptions
		if _, _, isolatedErr := isolated.configFor(filepath.Join(cwd, "dummy.js")); isolatedErr != nil {
			if ce, ok := isolatedErr.(*configError); ok {
				err = ce
				fcn = "ESLint.calculateConfigForFile"
			}
		}
	}
	return getMessage("ESLintThrewException", fcn, engineapi.Indent(err.name+": "+err.message, "  | "))
}

func jsonString(s string) string {
	encoded, _ := engineapi.MarshalJSONNoEscape(s)
	return string(encoded)
}
