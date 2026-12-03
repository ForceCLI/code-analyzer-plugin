package retirejs

import (
	"context"
	"crypto/sha1"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
)

// This file ports the parts of the retire npm package 5.7.0 that the
// engine uses: the vulnerability repository, the extractors that detect a
// library and its version from a file name or file contents, and the
// version comparison that finds the vulnerabilities of that version.

// RetireVersion is the version of the retire package this file ports.
const RetireVersion = "5.7.0"

//go:embed vulnerabilities/RetireJsVulns.json
var bundledRepository []byte

// Vulnerability is a vulnerability of a library version, with the fields
// retire reports.
type Vulnerability struct {
	Info      []string
	Below     string
	AtOrAbove *string
	// Severity is "low", "medium", "high" or "critical".
	Severity string
	// Identifiers keeps the keys of the repository in their order, as the
	// engine prints it in violation messages.
	Identifiers *engineapi.ConfigObject
	CWE         []string
	Details     *string
}

// Component is a library detected in a file.
type Component struct {
	Component string
	Version   string
	NPMName   *string
	BasePURL  *string
	Detection string
	// Vulnerabilities is nil when the version has none.
	Vulnerabilities []Vulnerability
}

// Finding is a file and the libraries detected in it.
type Finding struct {
	File    string
	Results []Component
}

type repoVulnerability struct {
	below       *string
	atOrAbove   *string
	excludes    []string
	severity    *string
	identifiers *engineapi.ConfigObject
	cwe         []string
	details     *string
	info        []string
}

type repoComponent struct {
	name               string
	npmName            *string
	basePURL           *string
	vulnerabilities    []repoVulnerability
	uri                []string
	filename           []string
	filecontent        []string
	filecontentreplace []string
	hashes             *engineapi.ConfigObject
}

// Repository is a retire.js vulnerability repository.
type Repository struct {
	components []*repoComponent
	byName     map[string]*repoComponent

	mu      sync.Mutex
	regexps map[string]*jsregex.RegExp
}

var (
	bundledOnce sync.Once
	bundled     *Repository
	bundledErr  error
)

// BundledRepository returns the repository shipped with the engine.
func BundledRepository() (*Repository, error) {
	bundledOnce.Do(func() {
		bundled, bundledErr = ParseRepository(bundledRepository)
	})
	return bundled, bundledErr
}

// ParseRepository reads a repository in the jsrepository JSON format after
// replacing §§version§§ in it with the version pattern, as retire does.
func ParseRepository(data []byte) (*Repository, error) {
	text := strings.ReplaceAll(string(data), "§§version§§", `[0-9][0-9.a-z_\\-]+`)
	parsed, err := engineapi.ParseJSON([]byte(text))
	if err != nil {
		return nil, err
	}
	root, ok := parsed.(*engineapi.ConfigObject)
	if !ok {
		return nil, errors.New("the vulnerability repository is not an object")
	}
	repo := &Repository{byName: map[string]*repoComponent{}, regexps: map[string]*jsregex.RegExp{}}
	for _, name := range orderedKeys(root) {
		value, _ := root.Get(name)
		object, ok := value.(*engineapi.ConfigObject)
		if !ok {
			continue
		}
		c := &repoComponent{
			name:     name,
			npmName:  optionalString(object, "npmname"),
			basePURL: optionalString(object, "basePurl"),
		}
		if vulns, ok := getArray(object, "vulnerabilities"); ok {
			for _, v := range vulns {
				vo, ok := v.(*engineapi.ConfigObject)
				if !ok {
					continue
				}
				rv := repoVulnerability{
					below:     optionalString(vo, "below"),
					atOrAbove: optionalString(vo, "atOrAbove"),
					excludes:  stringArray(vo, "excludes"),
					severity:  optionalString(vo, "severity"),
					cwe:       stringArray(vo, "cwe"),
					details:   optionalString(vo, "details"),
					info:      stringArray(vo, "info"),
				}
				if ids, ok := vo.Get("identifiers"); ok {
					rv.identifiers, _ = ids.(*engineapi.ConfigObject)
				}
				c.vulnerabilities = append(c.vulnerabilities, rv)
			}
		}
		if ex, ok := object.Get("extractors"); ok {
			if extractors, ok := ex.(*engineapi.ConfigObject); ok {
				c.uri = stringArray(extractors, "uri")
				c.filename = stringArray(extractors, "filename")
				c.filecontent = stringArray(extractors, "filecontent")
				c.filecontentreplace = stringArray(extractors, "filecontentreplace")
				if h, ok := extractors.Get("hashes"); ok {
					c.hashes, _ = h.(*engineapi.ConfigObject)
				}
			}
		}
		repo.components = append(repo.components, c)
		repo.byName[name] = c
	}
	return repo, nil
}

// orderedKeys returns the keys of an object in the order a JavaScript
// for...in loop visits them: array indices in numeric order, then the
// other keys in insertion order.
func orderedKeys(object *engineapi.ConfigObject) []string {
	var indices []uint64
	indexKeys := map[uint64]string{}
	var others []string
	for _, k := range object.Keys() {
		if n, ok := isArrayIndex(k); ok {
			indices = append(indices, n)
			indexKeys[n] = k
		} else {
			others = append(others, k)
		}
	}
	for i := 1; i < len(indices); i++ {
		for j := i; j > 0 && indices[j-1] > indices[j]; j-- {
			indices[j-1], indices[j] = indices[j], indices[j-1]
		}
	}
	keys := make([]string, 0, len(indices)+len(others))
	for _, n := range indices {
		keys = append(keys, indexKeys[n])
	}
	return append(keys, others...)
}

func optionalString(object *engineapi.ConfigObject, key string) *string {
	v, ok := object.Get(key)
	if !ok {
		return nil
	}
	s, ok := v.(string)
	if !ok {
		return nil
	}
	return &s
}

func getArray(object *engineapi.ConfigObject, key string) ([]any, bool) {
	v, ok := object.Get(key)
	if !ok {
		return nil, false
	}
	a, ok := v.([]any)
	return a, ok
}

func stringArray(object *engineapi.ConfigObject, key string) []string {
	values, ok := getArray(object, key)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(values))
	for _, v := range values {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func (r *Repository) regExp(pattern, flags string) (*jsregex.RegExp, error) {
	key := flags + "/" + pattern
	r.mu.Lock()
	defer r.mu.Unlock()
	if re, ok := r.regexps[key]; ok {
		return re, nil
	}
	re, err := jsregex.New(pattern, flags)
	if err != nil {
		return nil, err
	}
	r.regexps[key] = re
	return re, nil
}

type matcher func(r *Repository, regex string, data *jsregex.Text) ([]string, error)

var errUndefinedVersion = errors.New("TypeError: Cannot read properties of undefined (reading 'replace')")

// simpleMatch returns the first group of each match of regex.
func simpleMatch(r *Repository, regex string, data *jsregex.Text) ([]string, error) {
	re, err := r.regExp(regex, "g")
	if err != nil {
		return nil, err
	}
	matches, err := re.MatchAll(data)
	if err != nil {
		return nil, err
	}
	var result []string
	for _, m := range matches {
		version, ok := m.GroupString(1)
		if !ok {
			return nil, errUndefinedVersion
		}
		result = append(result, version)
	}
	return result, nil
}

var replacementPattern = jsregex.MustNew(`^\/(.*[^\\])\/([^\/]+)\/$`, "")

// replacementMatch applies a /search/replacement/ extractor: each match of
// search is replaced by replacement to give the version.
func replacementMatch(r *Repository, regex string, data *jsregex.Text) ([]string, error) {
	parts, err := replacementPattern.ExecAt(jsregex.TextFromString(regex), 0)
	if err != nil || parts == nil {
		return nil, fmt.Errorf("TypeError: Cannot read properties of null (reading '1')")
	}
	pattern, _ := parts.GroupString(1)
	replacement, _ := parts.Group(2)
	global, err := r.regExp(pattern, "g")
	if err != nil {
		return nil, err
	}
	single, err := r.regExp(pattern, "")
	if err != nil {
		return nil, err
	}
	matches, err := global.MatchAll(data)
	if err != nil {
		return nil, err
	}
	var result []string
	for _, m := range matches {
		whole, _ := m.Group(0)
		replaced, err := single.ReplaceFirst(jsregex.NewText(whole), replacement)
		if err != nil {
			return nil, err
		}
		result = append(result, jsregex.UnitsToString(replaced))
	}
	return result, nil
}

var pathSeparators = regexp.MustCompile(`[/\\]`)

// splitAndMatchAll matches ^regex$ against the last path element.
func splitAndMatchAll(r *Repository, regex string, data *jsregex.Text) ([]string, error) {
	parts := pathSeparators.Split(data.String(), -1)
	return simpleMatch(r, "^"+regex+"$", jsregex.TextFromString(parts[len(parts)-1]))
}

func extractorsOf(c *repoComponent, kind string) []string {
	switch kind {
	case "uri":
		return c.uri
	case "filename":
		return c.filename
	case "filecontent":
		return c.filecontent
	case "filecontentreplace":
		return c.filecontentreplace
	}
	return nil
}

func trimMinSuffix(version string) string {
	if strings.HasSuffix(version, ".min") || strings.HasSuffix(version, "-min") {
		return version[:len(version)-4]
	}
	return version
}

// parallelScanMinLength is the length of text, in code units, from which
// scan matches the patterns on several goroutines. The executor already
// scans files on several goroutines, so only a large file, which would
// otherwise keep one goroutine busy after the others finish, gains from
// it.
const parallelScanMinLength = 1 << 20

func (r *Repository) scan(data *jsregex.Text, kind string, match matcher) ([]Component, error) {
	type job struct {
		component *repoComponent
		extractor string
	}
	var jobs []job
	for _, c := range r.components {
		for _, extractor := range extractorsOf(c, kind) {
			jobs = append(jobs, job{c, extractor})
		}
	}
	versions := make([][]string, len(jobs))
	if data.Len() >= parallelScanMinLength {
		errs := make([]error, len(jobs))
		forEachConcurrently(context.Background(), len(jobs), func(i int) error {
			versions[i], errs[i] = match(r, jobs[i].extractor, data)
			return nil
		})
		// The error of the first pattern that fails, as a sequential scan
		// stops at it.
		for _, err := range errs {
			if err != nil {
				return nil, err
			}
		}
	} else {
		for i, j := range jobs {
			var err error
			if versions[i], err = match(r, j.extractor, data); err != nil {
				return nil, err
			}
		}
	}
	var detected []Component
	for i, j := range jobs {
		for _, v := range versions[i] {
			detected = append(detected, Component{
				Version:   trimMinSuffix(v),
				Component: j.component.name,
				NPMName:   j.component.npmName,
				BasePURL:  j.component.basePURL,
				Detection: kind,
			})
		}
	}
	return uniqueComponents(detected), nil
}

func uniqueComponents(results []Component) []Component {
	seen := map[string]bool{}
	var out []Component
	for _, r := range results {
		key := r.Component + " " + r.Version
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, r)
	}
	return out
}

func (r *Repository) scanHash(hash string) []Component {
	for _, c := range r.components {
		if c.hashes == nil {
			continue
		}
		if v, ok := c.hashes.Get(hash); ok {
			version, _ := v.(string)
			return []Component{{Version: version, Component: c.name, NPMName: c.npmName, BasePURL: c.basePURL, Detection: "hash"}}
		}
	}
	return nil
}

// check adds to each result the vulnerabilities of its version.
func (r *Repository) check(results []Component) []Component {
	for i := range results {
		result := &results[i]
		c, ok := r.byName[result.Component]
		if !ok {
			continue
		}
		result.BasePURL = c.basePURL
		result.NPMName = c.npmName
		for _, v := range c.vulnerabilities {
			if v.below != nil && IsAtOrAbove(result.Version, *v.below) {
				continue
			}
			if v.atOrAbove != nil && !IsAtOrAbove(result.Version, *v.atOrAbove) {
				continue
			}
			if v.excludes != nil && containsString(v.excludes, result.Version) {
				continue
			}
			vulnerability := Vulnerability{Info: v.info, AtOrAbove: v.atOrAbove, Identifiers: v.identifiers, CWE: v.cwe, Details: v.details}
			if v.below != nil {
				vulnerability.Below = *v.below
			}
			if v.severity != nil {
				vulnerability.Severity = *v.severity
			}
			result.Vulnerabilities = append(result.Vulnerabilities, vulnerability)
		}
	}
	return results
}

func containsString(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}

var versionSeparators = regexp.MustCompile(`[.\-]`)
var allDigits = regexp.MustCompile(`^[0-9]+$`)

// IsAtOrAbove compares two versions as retire does: element by element,
// numbers numerically, other elements as strings, and a number above a
// string.
func IsAtOrAbove(version1, version2 string) bool {
	v1 := versionSeparators.Split(version1, -1)
	v2 := versionSeparators.Split(version2, -1)
	l := max(len(v1), len(v2))
	for i := 0; i < l; i++ {
		n1, s1, isNumber1 := toComparable(v1, i)
		n2, s2, isNumber2 := toComparable(v2, i)
		if isNumber1 != isNumber2 {
			return isNumber1
		}
		if isNumber1 {
			if n1 > n2 {
				return true
			}
			if n1 < n2 {
				return false
			}
			continue
		}
		if c := engineapi.CompareUTF16(s1, s2); c > 0 {
			return true
		} else if c < 0 {
			return false
		}
	}
	return true
}

func toComparable(parts []string, i int) (float64, string, bool) {
	if i >= len(parts) {
		return 0, "", true
	}
	if allDigits.MatchString(parts[i]) {
		n, err := strconv.ParseFloat(parts[i], 64)
		if err != nil {
			n = math.Inf(1)
		}
		return n, "", true
	}
	return 0, parts[i], false
}

// ScanFileName detects libraries from a file path: the filename extractors
// on its last element and the uri extractors on the whole path.
func (r *Repository) ScanFileName(fileName string) ([]Component, error) {
	result, err := r.scan(jsregex.TextFromString(fileName), "filename", splitAndMatchAll)
	if err != nil {
		return nil, err
	}
	uri, err := r.scan(jsregex.TextFromString(strings.ReplaceAll(fileName, `\`, "/")), "uri", simpleMatch)
	if err != nil {
		return nil, err
	}
	return r.check(append(result, uri...)), nil
}

// ScanFileContent detects libraries from file contents: the filecontent
// extractors, then the filecontentreplace extractors, then the SHA-1 hash
// of the contents.
func (r *Repository) ScanFileContent(content []uint16) ([]Component, error) {
	normalized := make([]uint16, 0, len(content))
	for i := 0; i < len(content); i++ {
		if content[i] == '\r' {
			normalized = append(normalized, '\n')
			if i+1 < len(content) && content[i+1] == '\n' {
				i++
			}
			continue
		}
		normalized = append(normalized, content[i])
	}
	text := jsregex.NewText(normalized)
	result, err := r.scan(text, "filecontent", simpleMatch)
	if err != nil {
		return nil, err
	}
	if len(result) == 0 {
		if result, err = r.scan(text, "filecontentreplace", replacementMatch); err != nil {
			return nil, err
		}
	}
	if len(result) == 0 {
		sum := sha1.Sum(jsregex.EncodeUTF8(normalized))
		result = r.scanHash(hex.EncodeToString(sum[:]))
	}
	return r.check(result), nil
}

func identifiersOf(v Vulnerability) []string {
	var ids []string
	if v.Identifiers == nil {
		return nil
	}
	for _, key := range []string{"CVE", "bug", "issue", "githubID"} {
		value, ok := v.Identifiers.Get(key)
		if !ok || value == nil {
			continue
		}
		switch x := value.(type) {
		case []any:
			for _, e := range x {
				ids = append(ids, engineapi.JSString(e))
			}
		default:
			ids = append(ids, engineapi.JSString(x))
		}
	}
	return ids
}

// uniqueVulnerabilities drops each vulnerability that shares an
// identifier (CVE, bug, issue or GitHub id) with an earlier one.
func uniqueVulnerabilities(vulnerabilities []Vulnerability) []Vulnerability {
	if vulnerabilities == nil {
		return nil
	}
	unique := []Vulnerability{}
	for _, v := range vulnerabilities {
		vIDs := identifiersOf(v)
		duplicate := false
		for _, u := range unique {
			for _, id := range identifiersOf(u) {
				if containsString(vIDs, id) {
					duplicate = true
				}
			}
		}
		if !duplicate {
			unique = append(unique, v)
		}
	}
	return unique
}

// ScanJsFile scans one file as retire's scanner does and returns the
// libraries with vulnerabilities, or nil when there are none.  fileName is
// the path retire sees; read returns the contents of the file.
func (r *Repository) ScanJsFile(fileName string, read func() ([]byte, error)) ([]Component, error) {
	results, err := r.ScanFileName(fileName)
	if err != nil {
		return nil, err
	}
	if len(results) == 0 {
		data, err := read()
		if err != nil {
			return nil, err
		}
		if results, err = r.ScanFileContent(jsregex.DecodeUTF8(data)); err != nil {
			return nil, err
		}
	}
	var vulnerable []Component
	for _, result := range results {
		result.Vulnerabilities = uniqueVulnerabilities(result.Vulnerabilities)
		if len(result.Vulnerabilities) > 0 {
			vulnerable = append(vulnerable, result)
		}
	}
	return vulnerable, nil
}
