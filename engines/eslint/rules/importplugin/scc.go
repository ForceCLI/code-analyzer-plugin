package importplugin

import (
	"encoding/json"
	"sync"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
)

// sccComponents maps the path of each module of a dependency graph to the
// index of its strongly connected component. A module that is not in the
// graph has no entry, which upstream reads as undefined.
type sccComponents map[string]int

// sccSame ports scc[a] === scc[b]: two modules without entries compare
// equal, as undefined === undefined.
func (s sccComponents) sccSame(a, b string) bool {
	ia, okA := s[a]
	ib, okB := s[b]
	if !okA || !okB {
		return okA == okB
	}
	return ia == ib
}

var (
	sccCacheMu sync.Mutex
	// sccCache ports the cache of src/scc.js: the components of each module
	// of a computed graph, by path and settings. Like upstream's, it is
	// never cleared: the components of a module come from the first graph
	// computed that contains it.
	sccCache = map[string]sccComponents{}
)

// sccFor ports StronglyConnectedComponentsBuilder.get for the linted file:
// the components of the graph of value imports of the module at path, or
// nil when path does not resolve.
func sccFor(ctx *linter.RuleContext, path string) sccComponents {
	resolved, _ := resolveForContext(path, ctx)
	if resolved == "" {
		return nil
	}
	c := newBuilderContext(ctx)
	settings, _ := json.Marshal(c.settings)
	parser, _ := json.Marshal(c.parser)
	settingsHash := string(settings) + "\x00" + string(parser)
	cacheKey := resolved + "\x00" + settingsHash
	sccCacheMu.Lock()
	cached, ok := sccCache[cacheKey]
	sccCacheMu.Unlock()
	if ok {
		return cached
	}
	components := sccCalculate(exportMapFor(resolved, c))
	sccCacheMu.Lock()
	for file := range components {
		sccCache[file+"\x00"+settingsHash] = components
	}
	sccCacheMu.Unlock()
	return components
}

// sccCalculate ports StronglyConnectedComponentsBuilder.calculate: the
// components of the modules that the module imports, directly or through
// other modules, with imports of types left out.
func sccCalculate(initial *exportMap) sccComponents {
	var order []string
	adjacency := map[string][]string{}
	edges := map[string]map[string]bool{}
	var visitNode func(m *exportMap)
	visitNode = func(m *exportMap) {
		if m == nil {
			return
		}
		for _, to := range m.imports.keys {
			entry := m.imports.values[to]
			valueImport := false
			for _, d := range entry.declarations {
				if !d.isOnlyImportingTypes {
					valueImport = true
					break
				}
			}
			if !valueImport {
				continue
			}
			from := m.path
			if _, ok := edges[from]; !ok {
				edges[from] = map[string]bool{}
				order = append(order, from)
			}
			if edges[from][to] {
				continue
			}
			edges[from][to] = true
			adjacency[from] = append(adjacency[from], to)
			visitNode(entry.getter())
		}
	}
	visitNode(initial)
	for _, from := range append([]string{}, order...) {
		for _, to := range adjacency[from] {
			if _, ok := edges[to]; !ok {
				edges[to] = map[string]bool{}
				order = append(order, to)
			}
		}
	}
	return sccTarjan(order, adjacency)
}

// sccTarjan computes the strongly connected components of a graph with
// Tarjan's algorithm, as @rtsao/scc does. Only whether two modules share
// a component matters, so the numbering of the components is free.
func sccTarjan(nodes []string, adjacency map[string][]string) sccComponents {
	index := 0
	indices := map[string]int{}
	lowlink := map[string]int{}
	onStack := map[string]bool{}
	var stack []string
	components := sccComponents{}
	count := 0
	var strongConnect func(v string)
	strongConnect = func(v string) {
		indices[v] = index
		lowlink[v] = index
		index++
		stack = append(stack, v)
		onStack[v] = true
		for _, w := range adjacency[v] {
			if _, visited := indices[w]; !visited {
				strongConnect(w)
				lowlink[v] = min(lowlink[v], lowlink[w])
			} else if onStack[w] {
				lowlink[v] = min(lowlink[v], indices[w])
			}
		}
		if lowlink[v] == indices[v] {
			for {
				w := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[w] = false
				components[w] = count
				if w == v {
					break
				}
			}
			count++
		}
	}
	for _, v := range nodes {
		if _, visited := indices[v]; !visited {
			strongConnect(v)
		}
	}
	return components
}
