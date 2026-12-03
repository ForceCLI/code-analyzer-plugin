package pmd

import (
	"archive/zip"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex/rules"
)

// resourceSource tells where resources.open found a resource.
type resourceSource int

const (
	resourceNotFound resourceSource = iota
	resourceFile
	resourceDirectory
	resourceURL
	resourceEmbedded
	resourceJar
	resourceStaged
)

// resources finds rulesets as PMD's ResourceLoader does with the class
// path code-analyzer-pmd-engine gives Java: a file (by an absolute path), else an http or https
// URL, else a resource of the class path, which holds the jars of the
// engine (the rulesets of rulesetFiles) and then the jars of
// java_classpath_entries. A folder entry adds the jars in the folder, as
// the class path entry "<folder>/*" does. Last on the class path are the
// rulesets the engine stages (see stageReferencedRulesets).
type resources struct {
	jars []string
	// staged maps the class path names of the staged rulesets to their
	// files.
	staged map[string]string

	mu      sync.Mutex
	entries map[string]map[string]*zip.File
	readers []*zip.ReadCloser
}

// newResources returns the resources of the java_classpath_entries.
func newResources(classpathEntries []string) *resources {
	r := &resources{entries: map[string]map[string]*zip.File{}}
	for _, entry := range classpathEntries {
		if strings.HasSuffix(strings.ToLower(entry), ".jar") {
			r.jars = append(r.jars, entry)
			continue
		}
		files, err := os.ReadDir(entry)
		if err != nil {
			continue
		}
		var jars []string
		for _, f := range files {
			if !f.IsDir() && strings.HasSuffix(strings.ToLower(f.Name()), ".jar") {
				jars = append(jars, filepath.Join(entry, f.Name()))
			}
		}
		slices.Sort(jars)
		r.jars = append(r.jars, jars...)
	}
	return r
}

// close closes the jar files that were opened.
func (r *resources) close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, rc := range r.readers {
		rc.Close()
	}
	r.readers = nil
	r.entries = map[string]map[string]*zip.File{}
}

// urlTimeout is the connect and read timeout of ResourceLoader
// (net.sourceforge.pmd.http.timeout, 5000 ms).
const urlTimeout = 5 * time.Second

var urlPattern = regexp.MustCompile(`(?i)^https?://`)

// open returns the content of a resource and where it was found. Only an
// absolute path is looked up as a file: code-analyzer-engine-api runs Java
// in the folder of its own installation (JavaCommandExecutor), so PMD
// finds no file of the user under a relative path.
func (r *resources) open(name string) ([]byte, resourceSource) {
	if filepath.IsAbs(name) {
		if info, err := os.Stat(name); err == nil {
			if info.IsDir() {
				return nil, resourceDirectory
			}
			if data, err := os.ReadFile(name); err == nil {
				return data, resourceFile
			}
			return nil, resourceDirectory
		}
	}
	if urlPattern.MatchString(name) {
		if data, ok := fetchURL(name); ok {
			return data, resourceURL
		}
	}
	if data, ok := embeddedResource(name); ok {
		return data, resourceEmbedded
	}
	for _, jar := range r.jars {
		if f := r.jarEntry(jar, name); f != nil {
			rc, err := f.Open()
			if err != nil {
				continue
			}
			data, err := io.ReadAll(rc)
			rc.Close()
			if err == nil {
				return data, resourceJar
			}
		}
	}
	if rel, ok := stagedResourceName(name); ok {
		if file, ok := r.staged[rel]; ok {
			if data, err := os.ReadFile(file); err == nil {
				return data, resourceStaged
			}
		}
	}
	return nil, resourceNotFound
}

func fetchURL(url string) ([]byte, bool) {
	client := &http.Client{Timeout: 2 * urlTimeout}
	resp, err := client.Get(url)
	if err != nil {
		return nil, false
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, false
	}
	data, err := io.ReadAll(resp.Body)
	return data, err == nil
}

// embeddedResource returns a resource of the engine's jars.
func embeddedResource(name string) ([]byte, bool) {
	if name == "" || strings.HasPrefix(name, "/") || !fs.ValidPath(name) {
		return nil, false
	}
	data, err := rulesetFiles.ReadFile(path.Join("rulesets", name))
	return data, err == nil
}

// jarEntry returns the file of the name in a jar, or nil.
func (r *resources) jarEntry(jar, name string) *zip.File {
	r.mu.Lock()
	defer r.mu.Unlock()
	entries, ok := r.entries[jar]
	if !ok {
		entries = map[string]*zip.File{}
		if rc, err := zip.OpenReader(jar); err == nil {
			r.readers = append(r.readers, rc)
			for _, f := range rc.File {
				if !strings.HasSuffix(f.Name, "/") {
					entries[f.Name] = f
				}
			}
		}
		r.entries[jar] = entries
	}
	return entries[name]
}

// classExists reports whether the class loader of the wrapper finds a
// rule class: XPathRule, a rule class of PMD's or sfca-pmd-rules' jars,
// or a class of a jar of java_classpath_entries.
func (r *resources) classExists(class string) bool {
	if class == xpathRuleClass || knownRuleClasses()[class] || rules.Lookup(class) != nil {
		return true
	}
	file := strings.ReplaceAll(class, ".", "/") + ".class"
	for _, jar := range r.jars {
		if r.jarEntry(jar, file) != nil {
			return true
		}
	}
	return false
}

// jarClass reports whether a class comes from a jar of
// java_classpath_entries rather than from the engine's jars.
func (r *resources) jarClass(class string) bool {
	if class == xpathRuleClass || knownRuleClasses()[class] || rules.Lookup(class) != nil {
		return false
	}
	return r.classExists(class)
}

var classAttribute = regexp.MustCompile(`\bclass="([^"]+)"`)

// knownRuleClasses are the rule classes of the jars of the engine: the
// classes the vendored rulesets name, DomXPathRule and
// UnnecessaryPmdSuppressionRule.
var knownRuleClasses = sync.OnceValue(func() map[string]bool {
	m := map[string]bool{domXPathRuleClass: true, unnecessaryPmdSuppressionRuleClass: true}
	fs.WalkDir(rulesetFiles, "rulesets", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := rulesetFiles.ReadFile(p)
		if err != nil {
			return err
		}
		for _, match := range classAttribute.FindAllSubmatch(data, -1) {
			if class := string(match[1]); class != xpathRuleClass && strings.Contains(class, ".") {
				m[class] = true
			}
		}
		return nil
	})
	return m
})
