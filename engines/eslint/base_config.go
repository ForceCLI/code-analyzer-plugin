package eslint

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
)

// configElement is one element of the configuration array that ESLint
// gets: an element of ESLint's default configuration or of the base
// configuration that upstream's base-config.ts gives ESLint, reduced to
// what decides which rules apply to a file (the file name patterns, the
// plugin namespaces and the rules), or an object of the user's
// configuration file.
type configElement struct {
	// files are the extensions of the "**/*<ext>" patterns of a base
	// element; nil when the element applies to every file.  An empty,
	// non-nil list is an error in ESLint.
	files   []string
	rules   map[string]ruleEntry
	plugins []string
	// user is set for an object of the user's configuration file, whose
	// files and ignores are patterns.
	user *userElement
}

// matches reports whether the "**/*<ext>" patterns of the element match
// a file.  minimatch compares case-sensitively, so A.JS does not match
// **/*.js.
func (c configElement) matches(file string) bool {
	if c.files == nil {
		return true
	}
	base := filepath.Base(file)
	for _, ext := range c.files {
		if strings.HasSuffix(base, ext) {
			return true
		}
	}
	return false
}

// hasFilesPattern reports whether the element has file patterns, which
// makes a file it matches one that ESLint configures.
func (c configElement) hasFilesPattern() bool {
	return c.files != nil
}

// createBaseConfigArray ports BaseConfigFactory.createBaseConfigArray.
// The parser settings of upstream's elements are left out, but the
// elements that only set a parser are kept, since they make the files they
// match ones that ESLint configures.
func createBaseConfigArray(config Config) []configElement {
	// The first element sets the globals and applies to every file.
	elements := []configElement{{}}
	exts := config.FileExtensions
	useJS := !config.DisableJavaScriptBaseConfig && len(exts.JavaScript) > 0
	useLWC := !config.DisableLWCBaseConfig && len(exts.JavaScript) > 0
	switch {
	case useJS && useLWC:
		elements = append(elements, createJavaScriptPlusLWCConfigArray(exts)...)
	case useJS:
		elements = append(elements, createJavaScriptConfigArray(exts, false)...)
	case useLWC:
		elements = append(elements, createLWCConfigArray(exts)...)
	default:
		elements = append(elements, createJavaScriptConfigArray(exts, true)...)
	}
	if !config.DisableSLDSBaseConfig && len(exts.CSS) > 0 {
		elements = append(elements, withFiles(loadCatalog().Configs.SLDSCSS, exts.CSS)...)
	}
	if !config.DisableSLDSBaseConfig && len(exts.HTML) > 0 {
		elements = append(elements, withFiles(loadCatalog().Configs.SLDSHTML, exts.HTML)...)
	}
	if !config.DisableTypeScriptBaseConfig && len(exts.TypeScript) > 0 {
		elements = append(elements, createTypeScriptConfigArray(exts, false)...)
	} else if len(exts.TypeScript) > 0 {
		elements = append(elements, createTypeScriptConfigArray(exts, true)...)
	}
	if !config.DisableReactBaseConfig && (len(exts.JavaScript) > 0 || len(exts.TypeScript) > 0) {
		elements = append(elements, createReactConfigArray(exts)...)
	}
	return elements
}

func withFiles(blocks []configBlock, files []string) []configElement {
	elements := make([]configElement, len(blocks))
	for i, block := range blocks {
		elements[i] = configElement{files: files, rules: block.Rules, plugins: block.Plugins}
	}
	return elements
}

// rawLWCConfigArray returns copies of the six configuration objects of
// "@salesforce/eslint-config-lwc/recommended" and
// "plugin:@lwc/lwc-platform/recommended".
func rawLWCConfigArray() []configElement {
	blocks := loadCatalog().Configs.LWCRecommended
	elements := make([]configElement, len(blocks))
	for i, block := range blocks {
		elements[i] = configElement{rules: maps.Clone(block.Rules), plugins: block.Plugins}
	}
	return elements
}

func createJavaScriptPlusLWCConfigArray(exts FileExtensions) []configElement {
	configs := rawLWCConfigArray()
	var lwcExtensions []string
	for _, ext := range exts.JavaScript {
		if ext != ".jsx" {
			lwcExtensions = append(lwcExtensions, ext)
		}
	}
	if lwcExtensions == nil {
		lwcExtensions = []string{}
	}
	baseJS := configElement{files: exts.JavaScript, rules: loadCatalog().Configs.JavaScriptAll.Rules}

	// Upstream turns off a jest rule that throws when jest is not
	// installed, and an lwc-platform rule that is broken.
	configs[3].rules["jest/no-deprecated-functions"] = ruleEntry{Severity: 0}
	configs[5].rules["@lwc/lwc-platform/valid-offline-wire"] = ruleEntry{Severity: 0}

	for i := range configs {
		configs[i].files = lwcExtensions
	}
	configs[1] = baseJS
	return configs
}

func createLWCConfigArray(exts FileExtensions) []configElement {
	configs := createJavaScriptPlusLWCConfigArray(exts)
	// The LWC and Lightning rules keep only the rules of plugins, whose
	// names have a '/'.
	filtered := map[string]ruleEntry{}
	for name, entry := range configs[4].rules {
		if strings.Contains(name, "/") {
			filtered[name] = entry
		}
	}
	configs[4].rules = filtered
	return append(configs[:1:1], configs[2:]...)
}

// createJavaScriptConfigArray returns the element of the "eslint:all"
// rules for JavaScript files, or with parserOnly an element without rules
// that only sets the parser.
func createJavaScriptConfigArray(exts FileExtensions, parserOnly bool) []configElement {
	if parserOnly && len(exts.JavaScript) == 0 {
		return nil
	}
	element := configElement{files: exts.JavaScript}
	if !parserOnly {
		element.rules = loadCatalog().Configs.JavaScriptAll.Rules
	}
	return []configElement{element}
}

// createTypeScriptConfigArray returns the elements of "eslint:all" and of
// typescript-eslint's "all" configuration for TypeScript files, or with
// parserOnly the typescript-eslint elements without their rules.
func createTypeScriptConfigArray(exts FileExtensions, parserOnly bool) []configElement {
	catalog := loadCatalog()
	var blocks []configBlock
	if !parserOnly {
		blocks = append(blocks, catalog.Configs.JavaScriptAll)
	}
	blocks = append(blocks, catalog.Configs.TypeScriptAll...)
	elements := make([]configElement, len(blocks))
	for i, block := range blocks {
		elements[i] = configElement{files: exts.TypeScript}
		if !parserOnly {
			elements[i].rules = block.Rules
			elements[i].plugins = block.Plugins
		}
	}
	return elements
}

// createReactConfigArray returns the elements of eslint-plugin-react's
// "all" and "jsx-runtime" configurations, the two classic React hooks
// rules and jsx-a11y's "strict" configuration, for JavaScript and
// TypeScript files.
func createReactConfigArray(exts FileExtensions) []configElement {
	var reactExtensions []string
	for _, ext := range append(append([]string{}, exts.JavaScript...), exts.TypeScript...) {
		if !slices.Contains(reactExtensions, ext) {
			reactExtensions = append(reactExtensions, ext)
		}
	}
	if len(reactExtensions) == 0 {
		return nil
	}
	configs := loadCatalog().Configs
	return []configElement{
		{files: reactExtensions, rules: configs.ReactAll.Rules, plugins: configs.ReactAll.Plugins},
		// eslint-plugin-react's flat jsx-runtime configuration registers
		// the react plugin too.
		{files: reactExtensions, rules: configs.ReactJSXRuntime.Rules, plugins: []string{"react"}},
		{files: reactExtensions, rules: configs.ReactHooks.Rules, plugins: configs.ReactHooks.Plugins},
		{files: reactExtensions, rules: configs.JSXA11yStrict.Rules, plugins: configs.JSXA11yStrict.Plugins},
	}
}

// emptyFilesIndex returns the index of the first element whose file
// patterns are an empty list, which ESLint rejects, or -1.
func emptyFilesIndex(elements []configElement) int {
	for i, element := range elements {
		if element.files != nil && len(element.files) == 0 {
			return i
		}
	}
	return -1
}

// calculateRulesForFile returns the rules ESLint's calculateConfigForFile
// would give a file with the base configuration elements, and false when
// no element with file patterns matches the file, for which ESLint
// returns no configuration (see configArray.configFor).
func calculateRulesForFile(elements []configElement, file string) (map[string]ruleEntry, bool) {
	a := &configArray{elements: elements, dirCache: map[string]bool{}}
	config, status, err := a.configFor(file)
	if err != nil || status != statusMatched {
		return nil, false
	}
	return config.rules, true
}
