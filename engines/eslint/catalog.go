package eslint

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"sync"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// catalog.json is written by generate/extract-catalog.js from the packages
// of code analyzer 5.17.0.
//
//go:generate node generate/extract-catalog.js
//go:embed catalog.json
var catalogJSON []byte

// RuleInfo is what the catalog records about a rule of ESLint or of a
// plugin of the base configurations.
type RuleInfo struct {
	Name string `json:"name"`
	// RuleSet is the upstream rule-mappings file that maps the rule:
	// eslint-base, lwc, react, react-jsx-a11y, slds-css, slds-html or
	// typescript-eslint.  Empty for rules that upstream describes only when
	// a user's configuration file turns them on, and for deprecated rules,
	// which it never describes.
	RuleSet string `json:"ruleSet"`
	// Languages are the languages of the files the rule analyzes:
	// javascript (which covers JSX and TypeScript), or css, html or both.
	Languages []string `json:"languages"`
	// Severity and Tags come from upstream's rule mappings; Severity is 0
	// for rules without a mapping.
	Severity    engineapi.SeverityLevel `json:"severity"`
	Tags        []string                `json:"tags"`
	Type        string                  `json:"type"`
	Description string                  `json:"description"`
	URL         string                  `json:"url"`
	Deprecated  bool                    `json:"deprecated"`
	// Fixable is "code", "whitespace" or empty.
	Fixable              string `json:"fixable"`
	HasSuggestions       bool   `json:"hasSuggestions"`
	RequiresTypeChecking bool   `json:"requiresTypeChecking"`
	// Needs maps each need of the rule (tokens, comments, scope, codePath,
	// parserServices) to how it was found: "static" (the rule's source
	// text) and "dynamic" (a run of the rule on a corpus).
	Needs map[string][]string `json:"needs"`
	// Source is the file of the rule's module relative to node_modules, or
	// "create function" when the plugin is a single bundled file.
	Source         string            `json:"source"`
	Messages       map[string]string `json:"messages"`
	Schema         json.RawMessage   `json:"schema"`
	DefaultOptions json.RawMessage   `json:"defaultOptions"`
	// DefaultOptionsInMeta is true when DefaultOptions are
	// meta.defaultOptions, which ESLint merges with the options before it
	// validates them. Otherwise they are the defaultOptions of a rule made
	// with typescript-eslint's RuleCreator, which the rule merges with the
	// validated options.
	DefaultOptionsInMeta bool `json:"defaultOptionsInMeta"`
}

// Infrastructure levels, from the least to the most a JavaScript rule
// needs beyond the syntax tree of its file, followed by the parsers of the
// SLDS rules for HTML and CSS files.
const (
	NeedsAST               = "AST only"
	NeedsTokens            = "tokens or comments"
	NeedsScope             = "scope analysis"
	NeedsCodePath          = "code path analysis"
	NeedsTypes             = "type information"
	NeedsHTMLParser        = "HTML parser"
	NeedsCSSParser         = "CSS parser"
	NeedsHTMLAndCSSParsers = "HTML and CSS parsers"
)

// InfrastructureLevels lists the infrastructure levels in order.
var InfrastructureLevels = []string{NeedsAST, NeedsTokens, NeedsScope, NeedsCodePath, NeedsTypes, NeedsHTMLParser, NeedsCSSParser, NeedsHTMLAndCSSParsers}

const (
	needParserServices = "parserServices"
	needTokens         = "tokens"
	needComments       = "comments"
	needScope          = "scope"
	needCodePath       = "codePath"
	languageCSS        = "css"
	languageHTML       = "html"
)

// Infrastructure returns the most demanding thing the rule needs: the
// HTML or CSS parser, or both, for the SLDS rules, and for JavaScript
// rules type information, code path analysis, scope analysis, tokens or
// comments, or the syntax tree alone, in that order.
func (r RuleInfo) Infrastructure() string {
	html, css := slices.Contains(r.Languages, languageHTML), slices.Contains(r.Languages, languageCSS)
	switch {
	case html && css:
		return NeedsHTMLAndCSSParsers
	case html:
		return NeedsHTMLParser
	case css:
		return NeedsCSSParser
	case r.RequiresTypeChecking:
		return NeedsTypes
	case r.Needs[needCodePath] != nil:
		return NeedsCodePath
	case r.Needs[needScope] != nil:
		return NeedsScope
	case r.Needs[needTokens] != nil || r.Needs[needComments] != nil:
		return NeedsTokens
	}
	return NeedsAST
}

// UsesTypeInformationWhenAvailable reports whether a rule that does not
// require type information reads the TypeScript program of the parser
// when there is one.
func (r RuleInfo) UsesTypeInformationWhenAvailable() bool {
	return !r.RequiresTypeChecking && r.Needs[needParserServices] != nil
}

// IsRecommended reports whether upstream tags the rule Recommended.
func (r RuleInfo) IsRecommended() bool {
	return slices.Contains(r.Tags, engineapi.TagRecommended)
}

// ruleEntry is a rule's entry in an ESLint configuration: its severity (0
// off, 1 warn, 2 error) and its options.
type ruleEntry struct {
	Severity int
	Options  []json.RawMessage
	// fromUser is set when the options come from the user's
	// configuration file, so that ESLint validates them.
	fromUser bool
}

func (e *ruleEntry) UnmarshalJSON(data []byte) error {
	var list []json.RawMessage
	if err := json.Unmarshal(data, &list); err != nil {
		return err
	}
	if len(list) == 0 {
		return fmt.Errorf("empty rule entry")
	}
	if err := json.Unmarshal(list[0], &e.Severity); err != nil {
		return err
	}
	e.Options = list[1:]
	return nil
}

// configBlock is one configuration object of a package, reduced to the
// plugins it defines and its rules.
type configBlock struct {
	Name    string               `json:"name"`
	Plugins []string             `json:"plugins"`
	Rules   map[string]ruleEntry `json:"rules"`
}

type catalogData struct {
	Packages map[string]string `json:"packages"`
	Configs  struct {
		JavaScriptAll   configBlock   `json:"javascriptAll"`
		LWCRecommended  []configBlock `json:"lwcRecommended"`
		TypeScriptAll   []configBlock `json:"typescriptAll"`
		SLDSCSS         []configBlock `json:"sldsCss"`
		SLDSHTML        []configBlock `json:"sldsHtml"`
		ReactAll        configBlock   `json:"reactAll"`
		ReactJSXRuntime configBlock   `json:"reactJsxRuntime"`
		ReactHooks      configBlock   `json:"reactHooks"`
		JSXA11yStrict   configBlock   `json:"jsxA11yStrict"`
	} `json:"configs"`
	Rules []RuleInfo `json:"rules"`

	byName map[string]*RuleInfo
}

var loadCatalog = sync.OnceValue(func() *catalogData {
	data := &catalogData{}
	if err := json.Unmarshal(catalogJSON, data); err != nil {
		panic("eslint: the embedded catalog.json is invalid: " + err.Error())
	}
	data.byName = make(map[string]*RuleInfo, len(data.Rules))
	for i := range data.Rules {
		data.byName[data.Rules[i].Name] = &data.Rules[i]
	}
	return data
})

// Catalog returns every rule of the catalog, sorted by name.
func Catalog() []RuleInfo {
	return slices.Clone(loadCatalog().Rules)
}

// LookupRule returns the catalog entry of the named rule.
func LookupRule(name string) (RuleInfo, bool) {
	info, ok := loadCatalog().byName[name]
	if !ok {
		return RuleInfo{}, false
	}
	return *info, true
}

// PackageVersions returns the versions of the npm packages the catalog was
// extracted from.
func PackageVersions() map[string]string {
	versions := map[string]string{}
	for name, version := range loadCatalog().Packages {
		versions[name] = version
	}
	return versions
}
