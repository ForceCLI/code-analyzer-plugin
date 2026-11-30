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

func TestProjects_build_a_program_once_and_drop_it_after_the_last_file(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"tsconfig.json": `{"include": ["*.ts"]}`,
		"a.ts":          "export const a = 1;\n",
	})
	config := filepath.Join(dir, "tsconfig.json")
	projects := NewProjects()
	projects.Expect(config)
	projects.Expect(config)
	first := projects.Program(config)
	if first == nil || projects.Program(config) != first {
		t.Fatal("the program is built more than once")
	}
	projects.Done(config)
	if projects.Program(config) != first {
		t.Error("the program is dropped before the last file")
	}
	projects.Done(config)
	if _, ok := projects.projects[config]; ok {
		t.Error("the program is kept after the last file")
	}
}

func TestTypeScript5Defaults_set_strict_false_and_all_types_when_unset(t *testing.T) {
	options := &tsapi.CompilerOptions{}
	TypeScript5Defaults(options)
	if options.Strict != tsapi.TSFalse || len(options.Types) != 1 || options.Types[0] != "*" || len(options.Lib) != 4 || options.Lib[0] != "lib.es5.d.ts" {
		t.Errorf("strict %v types %v lib %v", options.Strict, options.Types, options.Lib)
	}
	set := &tsapi.CompilerOptions{Strict: tsapi.TSTrue, Types: []string{"node"}, Target: 9}
	TypeScript5Defaults(set)
	if set.Strict != tsapi.TSTrue || set.Types[0] != "node" || set.Lib != nil {
		t.Errorf("configured options changed: %v %v", set.Strict, set.Types)
	}
}
