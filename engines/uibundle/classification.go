package uibundle

import (
	"regexp"
	"strings"
)

func toPosixPath(p string) string {
	return strings.ReplaceAll(p, "\\", "/")
}

func normalizeLineEndings(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

func normalizeSourcePath(p string) string {
	s := p
	for strings.HasPrefix(s, "../") {
		s = s[3:]
	}
	for strings.HasPrefix(s, "./") {
		s = s[2:]
	}
	for strings.HasPrefix(s, "/") {
		s = s[1:]
	}
	if strings.HasPrefix(s, "webpack:///") {
		s = s[len("webpack:///"):]
	} else if strings.HasPrefix(s, "webpack://") {
		s = s[len("webpack://"):]
	}
	if strings.HasPrefix(s, "/src/") {
		s = s[len("/src/"):]
	}
	return s
}

// knownVirtualQueryPatterns lists the query suffixes of bundler-generated
// modules.  Accepting any "?" would let a path such as src/injected.js?x=1
// pass as virtual and skip the byte-equal and AST checks.
var knownVirtualQueryPatterns = []*regexp.Regexp{
	regexp.MustCompile(`\?vue(&|$)`),
	regexp.MustCompile(`\?vue&type=(script|template|style|custom)(&|$)`),
	regexp.MustCompile(`\?url(&|$)`),
	regexp.MustCompile(`\?raw(&|$)`),
	regexp.MustCompile(`\?worker(&|$)`),
	regexp.MustCompile(`\?sharedworker(&|$)`),
	regexp.MustCompile(`\?inline(&|$)`),
	regexp.MustCompile(`\?used(&|$)`),
	regexp.MustCompile(`\?import(&|$)`),
	regexp.MustCompile(`\?commonjs-(proxy|es-import|external|entry)(&|$)`),
	regexp.MustCompile(`\?lang\.(js|jsx|ts|tsx|css|scss|sass|less|stylus|postcss)(&|$)`),
}

func isVirtualSource(p string) bool {
	if strings.Contains(p, "\x00") ||
		strings.HasPrefix(p, "webpack/") ||
		strings.HasPrefix(p, "<") ||
		strings.HasPrefix(p, "__vite") ||
		strings.HasPrefix(p, "vite/") ||
		p == "unknown" {
		return true
	}
	for _, re := range knownVirtualQueryPatterns {
		if re.MatchString(p) {
			return true
		}
	}
	return false
}

func isDependency(p string) bool {
	return strings.HasPrefix(p, "node_modules/") || strings.Contains(p, "/node_modules/")
}

var assetExtensions = []string{
	".png", ".jpg", ".jpeg", ".gif", ".svg", ".ico", ".webp", ".woff", ".woff2",
	".ttf", ".eot", ".otf", ".mp3", ".mp4", ".wav", ".ogg", ".webm",
}

func isAsset(p string) bool {
	for _, ext := range assetExtensions {
		if strings.HasSuffix(p, ext) {
			return true
		}
	}
	return false
}

// Bundlers emit .js by default, .mjs for pure ESM output and .cjs for
// CommonJS output.  All three ship with .map files.
var (
	compiledJSExtensions = []string{".js", ".mjs", ".cjs"}
	sourcemapExtensions  = []string{".js.map", ".mjs.map", ".cjs.map"}
)

func isCompiledJS(p string) bool {
	for _, ext := range compiledJSExtensions {
		if strings.HasSuffix(p, ext) {
			return true
		}
	}
	return false
}

func isSourcemap(p string) bool {
	for _, ext := range sourcemapExtensions {
		if strings.HasSuffix(p, ext) {
			return true
		}
	}
	return false
}

// dangerousAPIPatterns is in the order the findings list matches.  The
// eval and Function patterns are assembled from parts, as upstream does,
// so that this file does not itself contain them.
var dangerousAPIPatterns = []string{
	"document.cookie",
	"localStorage",
	"sessionStorage",
	"XMLHttpRequest",
	"navigator.sendBeacon",
	"importScripts",
	"ServiceWorker",
	strings.Join([]string{"ev", "al", "("}, ""),
	strings.Join([]string{"Fu", "nction", "("}, ""),
	"crypto.subtle",
}

var dangerousASTExtraPatterns = []string{
	"fetch(",
	`.createElement("script")`,
	".createElement(`script`)",
}

func containsDangerousAPI(content string) bool {
	for _, p := range dangerousAPIPatterns {
		if strings.Contains(content, p) {
			return true
		}
	}
	return false
}

func containsDangerousPattern(snippet string) bool {
	if containsDangerousAPI(snippet) {
		return true
	}
	for _, p := range dangerousASTExtraPatterns {
		if strings.Contains(snippet, p) {
			return true
		}
	}
	return false
}
