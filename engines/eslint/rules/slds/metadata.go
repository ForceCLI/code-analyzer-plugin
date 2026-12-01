package slds

// The metadata of @salesforce-ux/sds-metadata 1.2.1 (ISC license,
// licenses/LICENSE-sds-metadata) that the 17 rules read, from the files of
// its "current" folder. Objects whose entries the rules iterate keep the
// order of JavaScript's Object.entries: array index keys first in numeric
// order, then the other keys in the order of the file.

import (
	"bytes"
	"embed"
	"encoding/json"
	"sync"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
)

//go:embed metadata/*.json
var metadataFiles embed.FS

func readMetadata(name string, v any) {
	data, err := metadataFiles.ReadFile("metadata/" + name)
	if err == nil {
		err = json.Unmarshal(data, v)
	}
	if err != nil {
		panic("slds: the embedded metadata " + name + " is invalid: " + err.Error())
	}
}

// orderedKeys returns the keys of a JSON object in the order of
// Object.keys.
func orderedKeys(name string) []string {
	data, err := metadataFiles.ReadFile("metadata/" + name)
	if err != nil {
		panic(err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if _, err := dec.Token(); err != nil {
		panic(err)
	}
	var keys []string
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			panic(err)
		}
		keys = append(keys, t.(string))
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			panic(err)
		}
	}
	return jsvalue.OwnKeys(keys)
}

// stylingHook is an entry of valueToStylingHooks: a hook, the properties
// it applies to and its group.
type stylingHook struct {
	Name       string   `json:"name"`
	Properties []string `json:"properties"`
	Group      string   `json:"group"`
}

type valueHooks struct {
	value string
	hooks []stylingHook
}

// lwcToken is an entry of lwc-to-slds.json. Replacement is a string or a
// list of hooks.
type lwcToken struct {
	ContinueToUse bool `json:"continueToUse"`
	Replacement   any  `json:"replacement"`
}

type metadata struct {
	bemNaming                     map[string]string
	deprecatedClasses             []string
	deprecatedClassSet            map[string]bool
	sldsPlusClasses               map[string]bool
	lwcToSlds                     map[string]lwcToken
	sldsPlusGlobalAndComponent    map[string]bool
	sldsPlusAll                   map[string]bool
	deprecatedStylingHooks        map[string]bool
	slds1DeprecatedComponentHooks map[string]string
	slds1ExcludedVars             map[string]string
	valueToStylingHooks           []valueHooks
}

var loadMetadata = sync.OnceValue(func() *metadata {
	m := &metadata{}
	readMetadata("bem-naming.json", &m.bemNaming)
	readMetadata("deprecatedClasses.json", &m.deprecatedClasses)
	m.deprecatedClassSet = setOf(m.deprecatedClasses)
	var classes []string
	readMetadata("sldsPlusClasses.json", &classes)
	m.sldsPlusClasses = setOf(classes)
	readMetadata("lwc-to-slds.json", &m.lwcToSlds)
	var hooks map[string][]string
	readMetadata("sldsPlusStylingHooks.json", &hooks)
	m.sldsPlusGlobalAndComponent = setOf(append(append([]string{}, hooks["global"]...), hooks["component"]...))
	m.sldsPlusAll = setOf(append(append(append([]string{}, hooks["global"]...), hooks["component"]...), hooks["shared"]...))
	var deprecated []string
	readMetadata("deprecatedStylingHooks.json", &deprecated)
	m.deprecatedStylingHooks = setOf(deprecated)
	readMetadata("slds1DeprecatedComponentHooks.json", &m.slds1DeprecatedComponentHooks)
	// The fallbacks are strings and numbers; the rule writes them into a
	// template string and skips the falsy ones ("" and 0).
	var excluded map[string]any
	readMetadata("slds1ExcludedVars.json", &excluded)
	m.slds1ExcludedVars = map[string]string{}
	for name, v := range excluded {
		switch x := v.(type) {
		case string:
			m.slds1ExcludedVars[name] = x
		case float64:
			if x != 0 {
				m.slds1ExcludedVars[name] = jsvalue.NumberToString(x)
			}
		}
	}
	m.valueToStylingHooks = readValueToStylingHooks("valueToStylingHooks.cosmos.json")
	return m
})

func readValueToStylingHooks(name string) []valueHooks {
	var values map[string][]stylingHook
	readMetadata(name, &values)
	var result []valueHooks
	for _, key := range orderedKeys(name) {
		result = append(result, valueHooks{value: key, hooks: values[key]})
	}
	return result
}

// The metadata that only the SLDS 1 rules read, loaded when one of them
// runs: valueToStylingHooksSlds, auraToLwcTokensMapping and the SLDS values
// of the global hooks of globalStylingHooksMetadata.
type slds1Metadata struct {
	valueToStylingHooks []valueHooks
	auraToLwc           map[string]string
	globalSldsValues    map[string]string
}

var loadSlds1Metadata = sync.OnceValue(func() *slds1Metadata {
	m := &slds1Metadata{valueToStylingHooks: readValueToStylingHooks("valueToStylingHooks.slds.json")}
	readMetadata("auraToLwcTokensMapping.json", &m.auraToLwc)
	var hooks struct {
		Global map[string]struct {
			Values struct {
				SLDS string `json:"slds"`
			} `json:"values"`
		} `json:"global"`
	}
	readMetadata("globalStylingHooks.metadata.json", &hooks)
	m.globalSldsValues = make(map[string]string, len(hooks.Global))
	for name, hook := range hooks.Global {
		m.globalSldsValues[name] = hook.Values.SLDS
	}
	return m
})

func setOf(list []string) map[string]bool {
	set := make(map[string]bool, len(list))
	for _, s := range list {
		set[s] = true
	}
	return set
}
