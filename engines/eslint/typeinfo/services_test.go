package typeinfo

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestServices_give_types_of_ESTree_nodes_after_non_ASCII_text(t *testing.T) {
	text := "const s = 'é\U0001F600';\nexport const p = Promise.resolve(1);\n"
	dir := writeFiles(t, map[string]string{
		"tsconfig.json": `{"compilerOptions": {"lib": ["es2022"]}, "include": ["src"]}`,
		"src/a.ts":      "\uFEFF" + text,
	})
	projects := NewProjects()
	config := ConfigFileOf(filepath.Join(dir, "src", "a.ts"))
	if config != filepath.Join(dir, "tsconfig.json") {
		t.Fatalf("config %s", config)
	}
	program := projects.Program(config)
	file := program.SourceFile(filepath.Join(dir, "src", "a.ts"))
	if file == nil {
		t.Fatal("no source file")
	}
	tree, err := estree.Parse(text, estree.Options{TypeScript: true, Flavor: estree.FlavorTSESTree, SourceType: "module"})
	if err != nil {
		t.Fatal(err)
	}
	services := NewServices(program, file, tree, text)
	defer services.Close()
	var p ast.Node
	ast.Walk(tree, func(n ast.Node) bool {
		if id, ok := n.(*ast.Identifier); ok && id.Name == "p" {
			p = id
		}
		return true
	}, nil)
	if got := services.Checker().TypeToString(services.GetTypeAtLocation(p)); got != "Promise<number>" {
		t.Errorf("type of p: %s", got)
	}
	tsNode := services.ESTreeNodeToTSNode(p)
	if tsNode == nil || services.TSNodeToESTreeNode(tsNode) != p {
		t.Error("p is not paired both ways")
	}
}

func TestProjects_build_a_program_once_and_keep_it_until_it_is_dropped(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"a/tsconfig.json": `{"include": ["*.ts"]}`,
		"a/a.ts":          "export const a = 1;\n",
		"b/tsconfig.json": `{"include": ["*.ts"]}`,
		"b/b.ts":          "export const b = 1;\n",
	})
	a := filepath.Join(dir, "a", "tsconfig.json")
	b := filepath.Join(dir, "b", "tsconfig.json")
	projects := NewProjects()
	first := projects.Program(a)
	if first == nil || projects.Program(a) != first {
		t.Fatal("the program is built more than once")
	}
	projects.Drop(a)
	if _, ok := projects.projects[a]; ok {
		t.Error("the program is kept after it is dropped")
	}
	if projects.Program(b) == nil {
		t.Fatal("no program for b")
	}
	if got := projects.MaxKept(); got != 1 {
		t.Errorf("MaxKept %d after a was dropped, want 1", got)
	}
	if projects.Program(a) == first {
		t.Error("the dropped program is given again")
	}
	if got := projects.MaxKept(); got != 2 {
		t.Errorf("MaxKept %d, want 2", got)
	}
}

func TestTypeScript5Defaults_set_strict_false_and_all_types_when_unset(t *testing.T) {
	options := &tsapi.CompilerOptions{}
	if !TypeScript5Defaults(options) {
		t.Error("the ES5 lib is not reported")
	}
	if options.Strict != tsapi.TSFalse || len(options.Types) != 1 || options.Types[0] != "*" || len(options.Lib) != 4 || options.Lib[0] != "lib.es5.d.ts" {
		t.Errorf("strict %v types %v lib %v", options.Strict, options.Types, options.Lib)
	}
	set := &tsapi.CompilerOptions{Strict: tsapi.TSTrue, Types: []string{"node"}, Target: 9}
	if TypeScript5Defaults(set) {
		t.Error("the ES5 lib is reported for a configured target")
	}
	if set.Strict != tsapi.TSTrue || set.Types[0] != "node" || set.Lib != nil {
		t.Errorf("configured options changed: %v %v", set.Strict, set.Types)
	}
}

func TestServices_give_no_symbol_for_the_keyword_of_a_meta_property(t *testing.T) {
	text := "export const u = import.meta.url;\nexport function F() {\n\treturn new.target;\n}\n"
	dir := writeFiles(t, map[string]string{
		"tsconfig.json": `{"compilerOptions": {"lib": ["es2022"], "module": "esnext", "target": "es2022"}, "include": ["a.ts"]}`,
		"a.ts":          text,
	})
	program := NewProjects().Program(filepath.Join(dir, "tsconfig.json"))
	file := program.SourceFile(filepath.Join(dir, "a.ts"))
	tree, err := estree.Parse(text, estree.Options{TypeScript: true, Flavor: estree.FlavorTSESTree, SourceType: "module"})
	if err != nil {
		t.Fatal(err)
	}
	services := NewServices(program, file, tree, text)
	defer services.Close()
	var keywords []ast.Node
	ast.Walk(tree, func(n ast.Node) bool {
		if m, ok := n.(*ast.MetaProperty); ok {
			keywords = append(keywords, m.Meta)
		}
		return true
	}, nil)
	if len(keywords) != 2 {
		t.Fatalf("%d meta properties", len(keywords))
	}
	for _, k := range keywords {
		if symbol := services.GetSymbolAtLocation(k); symbol != nil {
			t.Errorf("symbol of %s: %s", k.(*ast.Identifier).Name, symbol.Name)
		}
	}
}
