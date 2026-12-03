package typeinfo

import (
	"regexp"
	"strings"
	"sync"

	"github.com/microsoft/typescript-go/pkg/tsapi"
)

// ScopeOptions are the options of typescript-eslint's scope analysis that
// @typescript-eslint/parser 8.74.0 takes from the compiler options of a
// file's program when the parser options do not set them.
type ScopeOptions struct {
	// Lib lists the libs whose globals the global scope holds.
	Lib []string
	// JSXPragma is the first name of jsxFactory ("preact" for "preact.h"),
	// or "" when jsxFactory is not set.
	JSXPragma string
	// JSXFragmentName is the first name of jsxFragmentFactory, or "" when
	// it is not set.
	JSXFragmentName string
	// AutomaticJSXRuntime is true when jsx is react-jsx or react-jsxdev and
	// jsxFactory is not set. JSX then imports its own factory, so the
	// parser sets jsxPragma to null and JSX references no variable.
	AutomaticJSXRuntime bool
}

// configScopeOptions caches the scope options of each tsconfig.json.
var configScopeOptions sync.Map

// configOptions caches the compiler options of each tsconfig.json.
var configOptions sync.Map

// ConfigOptions returns the compiler options of a tsconfig.json, following
// "extends", reading the configuration once per path. It returns nil when
// the configuration file cannot be read. The options must not be changed.
func ConfigOptions(config string) *tsapi.CompilerOptions {
	if v, ok := configOptions.Load(config); ok {
		return v.(*tsapi.CompilerOptions)
	}
	options, _ := tsapi.ReadConfig(config)
	v, _ := configOptions.LoadOrStore(config, options)
	return v.(*tsapi.CompilerOptions)
}

// ScopeOptionsOfConfig returns the scope options of the program of a
// tsconfig.json, reading the configuration once per path. It returns false
// when the configuration file cannot be read.
func ScopeOptionsOfConfig(config string) (ScopeOptions, bool) {
	if v, ok := configScopeOptions.Load(config); ok {
		o, _ := v.(*ScopeOptions)
		if o == nil {
			return ScopeOptions{}, false
		}
		return *o, true
	}
	var result *ScopeOptions
	if options := ConfigOptions(config); options != nil {
		o := ScopeOptionsOf(options)
		result = &o
	}
	v, _ := configScopeOptions.LoadOrStore(config, result)
	o, _ := v.(*ScopeOptions)
	if o == nil {
		return ScopeOptions{}, false
	}
	return *o, true
}

// ScopeOptionsOf ports the parts of parseForESLint of
// @typescript-eslint/parser that read the program's compiler options.
func ScopeOptionsOf(options *tsapi.CompilerOptions) ScopeOptions {
	pragma := firstName(options.JsxFactory)
	return ScopeOptions{
		Lib:                 scopeLib(options),
		JSXPragma:           pragma,
		JSXFragmentName:     firstName(options.JsxFragmentFactory),
		AutomaticJSXRuntime: options.JsxFactory == "" && isAutomaticJSXRuntime(options),
	}
}

// isAutomaticJSXRuntime reports whether jsx is react-jsx or react-jsxdev.
func isAutomaticJSXRuntime(options *tsapi.CompilerOptions) bool {
	if options.Jsx == 0 {
		return false
	}
	jsx := options.Jsx.String()
	return jsx == "react-jsx" || jsx == "react-jsxdev"
}

func firstName(factory string) string {
	if factory == "" {
		return ""
	}
	return strings.TrimSpace(strings.Split(factory, ".")[0])
}

var libFileName = regexp.MustCompile(`lib\.(.+)\.d\.[cm]?ts$`)

// typeScript7LibFiles gives the lib files of TypeScript 7 for the lib
// names that TypeScript 5.9.3, which upstream runs, does not accept. 5.9.3
// reports such a name and leaves it out of lib, so the port leaves its
// file out: "" drops it. TypeScript 7 maps esnext.float16, esnext.iterator
// and esnext.promise, which 5.9.3 accepts, to the es2025 files that its
// own es2025.float16, es2025.iterator and es2025.promise name; the
// compiler options hold only the file, which the port takes to be the
// esnext name 5.9.3 accepts.
var typeScript7LibFiles = map[string]string{
	"lib.es2025.d.ts":             "",
	"lib.es2025.collection.d.ts":  "",
	"lib.es2025.intl.d.ts":        "",
	"lib.es2025.regexp.d.ts":      "",
	"lib.esnext.date.d.ts":        "",
	"lib.esnext.temporal.d.ts":    "",
	"lib.esnext.typedarrays.d.ts": "",
	"lib.es2025.float16.d.ts":     "lib.esnext.float16.d.ts",
	"lib.es2025.iterator.d.ts":    "lib.esnext.iterator.d.ts",
	"lib.es2025.promise.d.ts":     "lib.esnext.promise.d.ts",
}

// scopeLib ports getLib of @typescript-eslint/parser 8.74.0 as it runs
// with TypeScript 5.9.3: the libs that lib names or, without lib, the
// default lib of the target, where an unset target is ES5. TypeScript
// 5.9.3 has no ES2025 target and leaves an es2025 target unset.
func scopeLib(options *tsapi.CompilerOptions) []string {
	if options.Lib != nil {
		libs := []string{}
		for _, file := range options.Lib {
			if replaced, ok := typeScript7LibFiles[strings.ToLower(file)]; ok {
				file = replaced
			}
			if m := libFileName.FindStringSubmatch(strings.ToLower(file)); m != nil {
				libs = append(libs, m[1])
			}
		}
		return libs
	}
	switch options.Target {
	case tsapi.ScriptTargetES2015:
		return []string{"es6"}
	case tsapi.ScriptTargetES2016:
		return []string{"es2016.full"}
	case tsapi.ScriptTargetES2017:
		return []string{"es2017.full"}
	case tsapi.ScriptTargetES2018:
		return []string{"es2018.full"}
	case tsapi.ScriptTargetES2019:
		return []string{"es2019.full"}
	case tsapi.ScriptTargetES2020:
		return []string{"es2020.full"}
	case tsapi.ScriptTargetES2021:
		return []string{"es2021.full"}
	case tsapi.ScriptTargetES2022:
		return []string{"es2022.full"}
	case tsapi.ScriptTargetES2023:
		return []string{"es2023.full"}
	case tsapi.ScriptTargetES2024:
		return []string{"es2024.full"}
	case tsapi.ScriptTargetESNext:
		return []string{"esnext.full"}
	}
	return []string{"lib"}
}
