package scanner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

const (
	flowExtension        = ".flow-meta.xml"
	packageFlowExtension = ".flow"
	projectJSONName      = "sfdx-project.json"
	packageXMLName       = "package.xml"
)

// getLocalLabel returns the file name without its flow extension, up to
// the first "-".
func getLocalLabel(filename string) string {
	short := filename
	if strings.HasSuffix(filename, packageFlowExtension) {
		short = filename[:len(filename)-5]
	} else if strings.HasSuffix(filename, flowExtension) {
		short = filename[:len(filename)-14]
	}
	return strings.SplitN(short, "-", 2)[0]
}

// getEffectiveRunMode: a subflow runs in the parent's mode unless it
// declares a system mode.  hasParent false stands for a None parent.
func getEffectiveRunMode(parent RunMode, hasParent bool, current RunMode) RunMode {
	if !hasParent || current == RunModeSystemModeWithoutSharing || current == RunModeSystemModeWithSharing {
		return current
	}
	return parent
}

// findCycles looks for a repeating pattern at the end of history that
// adding target would extend, as util.find_cycles.  It returns the number
// of repetitions and the cycle, or 0 and nil.
func findCycles(target string, history []string) (int, []string) {
	if len(history) == 0 {
		return 0, nil
	}
	l := len(history)
	var cycle []string
	var index, cycleLen int
	if history[l-1] == target {
		cycle = []string{target}
		index = l - 1
		cycleLen = 1
	} else {
		prev := 0
		for i := 1; i <= l; i++ {
			if history[l-i] == target {
				prev = i
				break
			}
		}
		if prev == 0 {
			return 0, nil
		}
		index = l - prev
		cycle = append(append([]string{}, history[index+1:]...), target)
		cycleLen = prev
	}
	at := func(i int) string {
		// Python indexing: a negative index counts from the end.
		if i < 0 {
			i += l
		}
		return history[i]
	}
	counter := 1
	position := index
	if cycleLen == 1 {
		for position >= 0 {
			position--
			if at(position) == target {
				counter++
				continue
			}
			break
		}
	} else {
		for position >= cycleLen-1 {
			last := position
			position -= cycleLen
			if equalStrings(history[position+1:last+1], cycle) {
				counter++
				continue
			}
			break
		}
	}
	return counter, cycle
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

type nsLabel struct{ ns, label string }

// scopeMap is one scope of the resolver: (namespace, label) to flow path.
type scopeMap struct {
	m map[nsLabel]string
}

// Resolver finds the file of a subflow by namespace and label.
type Resolver struct {
	allFlowPaths []string
	// scopes keeps the insertion order of the scope keys.
	scopes      []string
	resolverMap map[string]*scopeMap
	// nsCache maps a folder to its namespace, in insertion order.
	nsCacheKeys []string
	nsCache     map[string]string
}

// NewResolver indexes the workspace flows.
func NewResolver(paths []string) *Resolver {
	r := &Resolver{allFlowPaths: paths, resolverMap: map[string]*scopeMap{}, nsCache: map[string]string{}}
	for _, p := range paths {
		func() {
			defer func() {
				if rec := recover(); rec != nil {
					logCritical("flow_scanner.util", "Failed to resolve %s, it will be skipped.", p)
				}
			}()
			ns, found := r.cachedNamespace(p)
			if !found {
				ns, found = r.updateFolderNS(p)
			}
			scope, ns2, label := r.getScopeNSLabel(p)
			if !found || ns == "" {
				ns = ns2
			}
			sm, ok := r.resolverMap[scope]
			if !ok {
				sm = &scopeMap{m: map[nsLabel]string{}}
				r.resolverMap[scope] = sm
				r.scopes = append(r.scopes, scope)
			}
			sm.m[nsLabel{ns, label}] = p
		}()
	}
	return r
}

func (r *Resolver) cachedNamespace(path string) (string, bool) {
	for _, k := range r.nsCacheKeys {
		if strings.HasPrefix(path, k) {
			return r.nsCache[k], true
		}
	}
	return "", false
}

func (r *Resolver) cacheNamespace(folder, ns string) {
	if _, ok := r.nsCache[folder]; !ok {
		r.nsCacheKeys = append(r.nsCacheKeys, folder)
	}
	r.nsCache[folder] = ns
}

// SubflowPath returns the path of the named subflow called from flowPath,
// and false when it is not found.
func (r *Resolver) SubflowPath(subName, flowPath string) (string, bool) {
	toMatch := strings.ToLower(subName)
	splits := strings.Split(toMatch, "__")
	if len(splits) > 1 {
		key := nsLabel{splits[0], splits[1]}
		for _, scope := range r.scopes {
			if p, ok := r.resolverMap[scope].m[key]; ok {
				return p, true
			}
		}
		return "", false
	}
	scope, ns, _ := r.getScopeNSLabel(flowPath)
	sm, ok := r.resolverMap[scope]
	if !ok {
		panic(&ScanError{Msg: "KeyError: " + scope})
	}
	p, ok := sm.m[nsLabel{ns, toMatch}]
	return p, ok
}

// pathParts returns the components of an absolute path as pathlib's
// Path.parts does, with the root as the first part.
func pathParts(p string) []string {
	var parts []string
	vol := filepath.VolumeName(p)
	rest := p[len(vol):]
	if strings.HasPrefix(rest, string(filepath.Separator)) {
		parts = append(parts, vol+string(filepath.Separator))
		rest = strings.TrimLeft(rest, string(filepath.Separator))
	} else if vol != "" {
		parts = append(parts, vol)
	}
	for _, s := range strings.Split(rest, string(filepath.Separator)) {
		if s != "" && s != "." {
			parts = append(parts, s)
		}
	}
	return parts
}

func (r *Resolver) getScopeNSLabel(path string) (string, string, string) {
	ns, found := r.cachedNamespace(path)
	if !found {
		ns, found = r.updateFolderNS(path)
	}
	parts := pathParts(path)
	if len(parts) < 3 {
		panic(&ScanError{Msg: "paths must be absolute and contained in a folder: " + path})
	}
	var scope, namespace string
	if parts[len(parts)-3] == "flows" {
		namespace = ns
		if !found || ns == "" {
			namespace = strings.ToLower(strings.ReplaceAll(parts[len(parts)-2], "-", "_"))
		}
		scope = ""
	} else {
		scope = filepath.Dir(path)
		namespace = ns
		if !found {
			namespace = ""
		}
	}
	label := strings.ToLower(getLocalLabel(parts[len(parts)-1]))
	return scope, namespace, label
}

// listDir returns the names in a folder, panicking as os.listdir raises.
func listDir(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		panic(&ScanError{Msg: err.Error()})
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	return names
}

// updateFolderNS looks for the namespace in an sfdx-project.json up to five
// folders above a .flow-meta.xml file, or in a package.xml up to three
// folders above a .flow file.  found is false when there is none.
func (r *Resolver) updateFolderNS(path string) (string, bool) {
	var levels int
	var name string
	var read func(string) (string, bool)
	switch {
	case strings.HasSuffix(path, ".flow-meta.xml"):
		levels, name, read = 5, projectJSONName, nsFromPackageJSON
	case strings.HasSuffix(path, ".flow"):
		levels, name, read = 3, packageXMLName, nsFromPackageXML
	default:
		logCritical("flow_scanner.util", "found illegal extension on flow file, skipping %s", path)
		return "", false
	}
	parent := path
	for i := 0; i < levels; i++ {
		parent = filepath.Dir(parent)
		if contains(listDir(parent), name) {
			ns, ok := read(filepath.Join(parent, name))
			if ok {
				r.cacheNamespace(parent, ns)
			}
			return ns, ok
		}
	}
	return "", false
}

func nsFromPackageXML(path string) (string, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		logError("flow_scanner.util", "Failed to read package xml %s\n%v", path, err)
		return "", false
	}
	for _, line := range strings.SplitAfter(string(data), "\n") {
		index := strings.Index(line, "<namespacePrefix>")
		if index == -1 {
			continue
		}
		end := strings.Index(line, "</namespacePrefix>")
		return pySlice(line, index+17, end), true
	}
	return "", false
}

// pySlice is s[from:to] with Python's handling of negative and out of
// range indexes, by code point.
func pySlice(s string, from, to int) string {
	return sliceRunes([]rune(s), from, to)
}

func nsFromPackageJSON(path string) (string, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		logError("flow_scanner.util", "Failed to read package json %s\n%v", path, err)
		return "", false
	}
	var parsed map[string]any
	if err := json.Unmarshal(data, &parsed); err != nil {
		logError("flow_scanner.util", "Failed to read package json %s\n%v", path, err)
		return "", false
	}
	v, ok := parsed["namespace"]
	if !ok {
		logError("flow_scanner.util", "Failed to read package json %s\nKeyError: 'namespace'", path)
		return "", false
	}
	if v == nil {
		return "", false
	}
	s, isString := v.(string)
	if !isString {
		// len() of a number or boolean raises, which upstream logs.
		logError("flow_scanner.util", "Failed to read package json %s", path)
		return "", false
	}
	if s == "" {
		return "", false
	}
	return s, true
}
