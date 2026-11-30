package typeinfo

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

type recordedNodeMaps struct {
	Cases []struct {
		Filename string  `json:"filename"`
		Code     string  `json:"code"`
		Nodes    [][]any `json:"nodes"`
	} `json:"cases"`
}

// pairingDifferences are the ESTree types whose pairing differs from
// typescript-estree's on the recorded sources, with the reason. Each
// entry is a mismatch class "<ESTree type> <recorded kind> -> <port kind>".
// The "tree" entries are differences of skyfire's tree from
// typescript-estree's, not of the pairing.
var pairingDifferences = map[string]string{
	"tree ArrayPattern -> ArrayPattern":      "skyfire's range of the pattern of a rest element with a type annotation (...[a]: [unknown]) ends at the end of the annotation, typescript-estree's at the end of the pattern; the pattern is paired with its binding pattern",
	"tree ObjectPattern -> ObjectPattern":    "skyfire's range of the pattern of a rest element with a type annotation (...{ a }: [unknown]) ends at the end of the annotation, typescript-estree's at the end of the pattern; the pattern is paired with its binding pattern",
	"tree ObjectPattern -> ObjectExpression": "an object literal on the left of a compound assignment ({} *= {}), which TypeScript rejects, is an ObjectExpression in skyfire's tree and an ObjectPattern in typescript-estree's",
	"Identifier ImportKeyword -> <nil>":      "typescript-estree pairs the import of import.meta with the keyword token that getFirstToken creates; TypeScript 7's meta property holds the keyword as a kind and the Go API creates no token nodes; no rule asks for the type of the keyword",
	"Identifier NewKeyword -> <nil>":         "typescript-estree pairs the new of new.target with the keyword token that getFirstToken creates; TypeScript 7's meta property holds the keyword as a kind and the Go API creates no token nodes; no rule asks for the type of the keyword",
}

// parseForPairing parses sources with skyfire and TypeScript and pairs
// their nodes.
type pairing struct {
	*nodeMap
	program *ast.Program
}

func parseForPairing(t *testing.T, sources map[string]string) map[string]*pairing {
	t.Helper()
	dir := filepath.ToSlash(t.TempDir())
	var names []string
	files := map[string]string{}
	paths := map[string]string{}
	for name, code := range sources {
		path := dir + "/" + fmt.Sprintf("f%d", len(names)) + filepath.Ext(name)
		names = append(names, path)
		files[path] = code
		paths[name] = path
	}
	list, _ := json.Marshal(names)
	config := dir + "/tsconfig.json"
	files[config] = `{"compilerOptions": {"noLib": true, "jsx": "preserve", "noResolve": true, "types": []}, "files": ` + string(list) + `}`
	program, diags := tsapi.NewProgram(tsapi.ProgramOptions{ConfigFile: config, Files: files})
	if program == nil {
		t.Fatalf("program: %v", diags)
	}
	maps := map[string]*pairing{}
	for name, code := range sources {
		tree, err := estree.Parse(code, estree.Options{TypeScript: true, Flavor: estree.FlavorTSESTree, SourceType: "module", JSX: strings.HasSuffix(name, ".tsx")})
		if err != nil {
			continue
		}
		file := program.SourceFile(paths[name])
		if file == nil {
			t.Fatalf("no source file for %s", name)
		}
		maps[name] = &pairing{nodeMap: newNodeMap(tree, file, code), program: tree}
	}
	return maps
}

// TestNodeMap_pairs_nodes_as_typescript_estree_does compares the pairs of
// the sources of testdata/node_maps.json (recorded by
// generate/record-node-maps.js) and of the files named by
// TYPEINFO_NODE_MAPS (recordings of other sources, separated by the list
// separator) with typescript-estree's maps.
func TestNodeMap_pairs_nodes_as_typescript_estree_does(t *testing.T) {
	inputs := []string{"testdata/node_maps.json"}
	if extra := os.Getenv("TYPEINFO_NODE_MAPS"); extra != "" {
		inputs = append(inputs, filepath.SplitList(extra)...)
	}
	for _, input := range inputs {
		t.Run(filepath.Base(input), func(t *testing.T) {
			data, err := os.ReadFile(input)
			if err != nil {
				t.Fatal(err)
			}
			var recorded recordedNodeMaps
			if err := json.Unmarshal(data, &recorded); err != nil {
				t.Fatal(err)
			}
			const batch = 200
			mismatches := map[string]int{}
			examples := map[string]string{}
			total, equal := 0, 0
			for startCase := 0; startCase < len(recorded.Cases); startCase += batch {
				sources := map[string]string{}
				keys := map[int]string{}
				for i := startCase; i < min(startCase+batch, len(recorded.Cases)); i++ {
					c := recorded.Cases[i]
					key := fmt.Sprintf("%d/%s", i, filepath.Base(c.Filename))
					sources[key] = c.Code
					keys[i] = key
				}
				maps := parseForPairing(t, sources)
				for i := startCase; i < min(startCase+batch, len(recorded.Cases)); i++ {
					c := recorded.Cases[i]
					m := maps[keys[i]]
					if m == nil {
						mismatches["skyfire does not parse"]++
						continue
					}
					offsets := newOffsetTable(c.Code)
					var nodes []ast.Node
					ast.Walk(m.program, func(n ast.Node) bool { nodes = append(nodes, n); return true }, nil)
					if len(nodes) != len(c.Nodes) {
						mismatches["node count"]++
						first := 0
						for first < len(nodes) && first < len(c.Nodes) && fmt.Sprint(describePair(m.nodeMap, nodes[first], offsets)[:3]) == fmt.Sprint(c.Nodes[first][:3]) {
							first++
						}
						examples["node count"] = fmt.Sprintf("%s: %d and %d nodes, first difference at %d: %v", c.Filename, len(nodes), len(c.Nodes), first, c.Nodes[min(first, len(c.Nodes)-1)]) + fmt.Sprintf(" skyfire %v", describePair(m.nodeMap, nodes[min(first, len(nodes)-1)], offsets)[:3])
						continue
					}
					for j, n := range nodes {
						want := c.Nodes[j]
						total++
						got := describePair(m.nodeMap, n, offsets)
						if fmt.Sprint(got) == fmt.Sprint(want) {
							equal++
							continue
						}
						class := fmt.Sprintf("%v %v -> %v", want[0], want[3], got[3])
						if fmt.Sprint(want[:3]) != fmt.Sprint(got[:3]) {
							class = fmt.Sprintf("tree %v -> %v", want[0], got[0])
						} else if want[3] == got[3] && fmt.Sprint(want[3:6]) == fmt.Sprint(got[3:6]) {
							class = fmt.Sprintf("%v %v reverse %v -> %v", want[0], want[3], want[6], got[6])
						} else if want[3] == got[3] {
							class = fmt.Sprintf("%v %v range", want[0], want[3])
						}
						mismatches[class]++
						if _, ok := examples[class]; !ok {
							r := n.GetRange()
							pr := n.GetParent().GetRange()
							context := c.Code[offsets.toByte(pr[0]):offsets.toByte(pr[1])]
							if len(context) > 120 {
								context = context[:120]
							}
							examples[class] = fmt.Sprintf("%s %q in %s %q want %v got %v", c.Filename, c.Code[offsets.toByte(r[0]):offsets.toByte(r[1])], n.GetParent().Type(), context, want, got)
						}
					}
				}
			}
			t.Logf("%d of %d ESTree nodes paired as typescript-estree pairs them", equal, total)
			var classes []string
			for class := range mismatches {
				classes = append(classes, class)
			}
			sort.Strings(classes)
			for _, class := range classes {
				if reason, ok := pairingDifferences[class]; ok {
					t.Logf("%s: %d (%s)", class, mismatches[class], reason)
					continue
				}
				t.Errorf("%s: %d, e.g. %s", class, mismatches[class], examples[class])
			}
		})
	}
}

func describePair(m *nodeMap, n ast.Node, offsets offsetTable) []any {
	r := n.GetRange()
	t := m.esToTS[n]
	if t == nil {
		return []any{n.Type(), float64(r[0]), float64(r[1]), nil, nil, nil, float64(0)}
	}
	reverse := 0.0
	if m.tsToES[t] == n {
		reverse = 1
	}
	return []any{n.Type(), float64(r[0]), float64(r[1]), strings.TrimPrefix(t.Kind.String(), "Kind"), float64(offsets.toUTF16(tsapi.TokenStart(t))), float64(offsets.toUTF16(t.End())), reverse}
}
