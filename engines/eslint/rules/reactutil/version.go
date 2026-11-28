package reactutil

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
)

// ultimateLatestSemver is the version eslint-plugin-react assumes when it
// knows no other.
const ultimateLatestSemver = "999.999.999"

// detectedVersions caches the React version found for a folder.
// eslint-plugin-react caches the first version it detects for the rest of
// the process; this port caches it per folder of the linted files.
var detectedVersions sync.Map

// resolveBasedir returns the folder of the linted file when it is a file,
// and the working directory otherwise.
func resolveBasedir(ctx *linter.RuleContext) string {
	filename := ctx.Filename
	if filename != "" {
		if !filepath.IsAbs(filename) && ctx.Cwd != "" {
			filename = filepath.Join(ctx.Cwd, filename)
		}
		if info, err := os.Stat(filename); err == nil && !info.IsDir() {
			return filepath.Dir(filename)
		}
	}
	if ctx.Cwd != "" {
		return ctx.Cwd
	}
	wd, _ := os.Getwd()
	return wd
}

// detectReactVersion returns the version of the react package that
// resolves from the linted file's folder, as resolve.sync('react') finds
// it (node_modules folders from the folder up), or the default version
// when there is none.
func detectReactVersion(ctx *linter.RuleContext, defaultVersion string) string {
	basedir := resolveBasedir(ctx)
	if v, ok := detectedVersions.Load(basedir); ok {
		return v.(string)
	}
	version := defaultVersion
	for dir := basedir; ; {
		if v, ok := readReactVersion(filepath.Join(dir, "node_modules", "react")); ok {
			version = v
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	detectedVersions.Store(basedir, version)
	return version
}

// readReactVersion reads the version of a react package folder that has
// a main file.
func readReactVersion(dir string) (string, bool) {
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return "", false
	}
	var pkg struct {
		Main    string `json:"main"`
		Version any    `json:"version"`
	}
	if json.Unmarshal(data, &pkg) != nil {
		return "", false
	}
	main := pkg.Main
	if main == "" {
		main = "index.js"
	}
	found := false
	for _, candidate := range []string{main, main + ".js", main + ".json", filepath.Join(main, "index.js")} {
		if info, err := os.Stat(filepath.Join(dir, candidate)); err == nil && !info.IsDir() {
			found = true
			break
		}
	}
	if !found {
		return "", false
	}
	return jsvalue.ToString(pkg.Version), true
}

var coercePattern = regexp.MustCompile(`(?:^|[^\d])(\d{1,16})(?:\.(\d{1,16}))?(?:\.(\d{1,16}))?(?:$|[^\d])`)

// convertConfVerToSemver ports convertConfVerToSemver: "16.3" becomes
// "16.3.0", each dot-separated part goes through Number(), and
// semver.coerce takes the first version in the result. It returns false
// when there is none.
func convertConfVerToSemver(confVer string) (string, bool) {
	if regexp.MustCompile(`^[0-9]+\.[0-9]+$`).MatchString(confVer) {
		confVer += ".0"
	}
	parts := strings.Split(confVer, ".")
	for i, p := range parts {
		parts[i] = jsvalue.NumberToString(jsvalue.StringToNumber(p))
	}
	m := coercePattern.FindStringSubmatch(strings.Join(parts, "."))
	if m == nil {
		return "", false
	}
	version := make([]string, 3)
	for i := range version {
		n := m[i+1]
		if n == "" {
			n = "0"
		}
		v, err := strconv.ParseUint(n, 10, 64)
		if err != nil || v > 9007199254740991 {
			return "", false
		}
		version[i] = strconv.FormatUint(v, 10)
	}
	return strings.Join(version, "."), true
}

// ReactVersion returns the React version of settings.react.version (with
// "detect" resolved), as a semver version.
func ReactVersion(ctx *linter.RuleContext) string {
	defaultVersion := ultimateLatestSemver
	react := ReactSettings(ctx)
	if v, ok := react["defaultVersion"]; ok && truthy(v) {
		if result, ok := convertConfVerToSemver(jsvalue.ToString(v)); ok {
			defaultVersion = result
		}
	}
	confVer := defaultVersion
	if v, ok := react["version"]; ok && truthy(v) {
		if v == "detect" {
			v = detectReactVersion(ctx, defaultVersion)
		}
		confVer = jsvalue.ToString(v)
	}
	if result, ok := convertConfVerToSemver(confVer); ok {
		return result
	}
	return defaultVersion
}

// TestReactVersion reports whether the React version satisfies a semver
// range.
func TestReactVersion(ctx *linter.RuleContext, semverRange string) bool {
	return Satisfies(ReactVersion(ctx), semverRange)
}

// TestFlowVersion reports whether settings.react.flowVersion satisfies a
// semver range. Without a flowVersion setting upstream throws a string;
// this port panics with it.
func TestFlowVersion(ctx *linter.RuleContext, semverRange string) bool {
	react := ReactSettings(ctx)
	v, ok := react["flowVersion"]
	if !ok || !truthy(v) {
		panic("Could not retrieve flowVersion from settings")
	}
	if v == "detect" {
		v = ultimateLatestSemver
	}
	defaultVersion := ultimateLatestSemver
	version := defaultVersion
	if result, ok := convertConfVerToSemver(jsvalue.ToString(v)); ok {
		version = result
	}
	return Satisfies(version, semverRange)
}

type semver [3]uint64

func parseSemver(s string) (semver, bool) {
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return semver{}, false
	}
	var v semver
	for i, p := range parts {
		n, err := strconv.ParseUint(p, 10, 64)
		if err != nil {
			return semver{}, false
		}
		v[i] = n
	}
	return v, true
}

func (a semver) compare(b semver) int {
	for i := range a {
		switch {
		case a[i] < b[i]:
			return -1
		case a[i] > b[i]:
			return 1
		}
	}
	return 0
}

var comparatorPattern = regexp.MustCompile(`^(<=|>=|<|>|=|\^|~)?\s*v?(\d+|[xX*])(?:\.(\d+|[xX*]))?(?:\.(\d+|[xX*]))?$`)

// Satisfies ports semver.satisfies for versions without prerelease tags
// and the ranges eslint-plugin-react uses: comparators (<, <=, >, >=, =),
// caret and tilde ranges, partial versions, and "||".
func Satisfies(version, semverRange string) bool {
	v, ok := parseSemver(version)
	if !ok {
		return false
	}
	for _, set := range strings.Split(semverRange, "||") {
		if satisfiesSet(v, set) {
			return true
		}
	}
	return false
}

func satisfiesSet(v semver, set string) bool {
	fields := strings.Fields(set)
	// Join an operator with the version that follows it (">= 16.3.0").
	var comparators []string
	for i := 0; i < len(fields); i++ {
		f := fields[i]
		if (f == "<" || f == "<=" || f == ">" || f == ">=" || f == "=" || f == "^" || f == "~") && i+1 < len(fields) {
			f += fields[i+1]
			i++
		}
		comparators = append(comparators, f)
	}
	if len(comparators) == 0 {
		return true
	}
	for _, c := range comparators {
		if !satisfiesComparator(v, c) {
			return false
		}
	}
	return true
}

func satisfiesComparator(v semver, c string) bool {
	m := comparatorPattern.FindStringSubmatch(c)
	if m == nil {
		return false
	}
	op := m[1]
	var parts [3]uint64
	given := 0
	for i := 0; i < 3; i++ {
		p := m[i+2]
		if p == "" || p == "x" || p == "X" || p == "*" {
			break
		}
		n, _ := strconv.ParseUint(p, 10, 64)
		parts[i] = n
		given++
	}
	low := semver(parts)
	// The version after the last given part: 16 gives 17.0.0, 16.3 gives
	// 16.4.0.
	next := func(n int) semver {
		up := low
		if n == 0 {
			return semver{^uint64(0), 0, 0}
		}
		up[n-1]++
		for i := n; i < 3; i++ {
			up[i] = 0
		}
		return up
	}
	cmpLow := v.compare(low)
	switch op {
	case "", "=":
		if given == 3 {
			return cmpLow == 0
		}
		return cmpLow >= 0 && v.compare(next(given)) < 0
	case ">=":
		return cmpLow >= 0
	case ">":
		if given == 3 {
			return cmpLow > 0
		}
		return v.compare(next(given)) >= 0
	case "<":
		return cmpLow < 0
	case "<=":
		if given == 3 {
			return cmpLow <= 0
		}
		return v.compare(next(given)) < 0
	case "~":
		n := given
		if n > 2 {
			n = 2
		}
		if n == 0 {
			n = 1
		}
		return cmpLow >= 0 && v.compare(next(n)) < 0
	case "^":
		// The upper bound increments the first non-zero part given.
		n := 1
		switch {
		case low[0] != 0 || given <= 1:
			n = 1
		case low[1] != 0 || given == 2:
			n = 2
		default:
			n = 3
		}
		return cmpLow >= 0 && v.compare(next(n)) < 0
	}
	return false
}
