package typeinfo

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/pkg/tsapi"
)

// The sha256 hashes of the lib files of the typescript 5.9.3 package.
var typeScript593LibHashes = map[string]string{
	"lib.decorators.d.ts":              "8e7f8264d0fb4c5339605a15daadb037bf238c10b654bb3eee14208f860a32ea",
	"lib.decorators.legacy.d.ts":       "782dec38049b92d4e85c1585fbea5474a219c6984a35b004963b00beb1aab538",
	"lib.dom.d.ts":                     "080941d9f9ff9307f7e27a83bcd888b7c8270716c39af943532438932ec1d0b9",
	"lib.es5.d.ts":                     "c430d44666289dae81f30fa7b2edebf186ecc91a2d4c71266ea6ae76388792e1",
	"lib.scripthost.d.ts":              "cd034f499c6cdca722b60c04b5b1b78e058487a7085a8e0d6fb50809947ee573",
	"lib.webworker.importscripts.d.ts": "80e18897e5884b6723488d4f5652167e7bb5024f946743134ecc4aa4ee731f89",
}

func TestTypeScript5ES5Lib_is_the_lib_files_of_TypeScript_5_9_3(t *testing.T) {
	files := typeScript5ES5Lib()
	if len(files) != len(typeScript593LibHashes) {
		t.Errorf("%d files, want %d", len(files), len(typeScript593LibHashes))
	}
	for name, want := range typeScript593LibHashes {
		text, ok := files[name]
		if !ok {
			t.Errorf("%s is missing", name)
			continue
		}
		sum := sha256.Sum256([]byte(text))
		if got := hex.EncodeToString(sum[:]); got != want {
			t.Errorf("%s has sha256 %s, want %s", name, got, want)
		}
	}
}

// typeOf returns the type of the first identifier named name in a file of
// a project.
func typeOf(t *testing.T, program *tsapi.Program, fileName, name string) string {
	t.Helper()
	file := program.SourceFile(fileName)
	if file == nil {
		t.Fatalf("no source file %s", fileName)
	}
	var found *tsapi.Node
	var visit func(n *tsapi.Node) bool
	visit = func(n *tsapi.Node) bool {
		if found == nil && n.Kind == tsapi.KindIdentifier && tsapi.NodeText(n) == name {
			found = n
		}
		if found == nil {
			n.ForEachChild(visit)
		}
		return found != nil
	}
	file.AsNode().ForEachChild(visit)
	if found == nil {
		t.Fatalf("no identifier %s", name)
	}
	c, release := program.Checker(file)
	defer release()
	return c.TypeToString(c.GetTypeAtLocation(found))
}

func libFile(program *tsapi.Program, name string) *tsapi.SourceFile {
	for _, f := range program.SourceFiles() {
		if tsapi.IsBundledLibFile(f.FileName()) && strings.HasSuffix(f.FileName(), "/"+name) {
			return f
		}
	}
	return nil
}

func TestProjects_give_a_project_without_target_or_lib_the_ES5_lib_of_TypeScript_5_9(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"es5/tsconfig.json":       `{"include": ["a.ts"]}`,
		"es5/a.ts":                "export const m = new Map();\n",
		"es2015/tsconfig.json":    `{"compilerOptions": {"lib": ["es2015"]}, "include": ["a.ts"]}`,
		"es2015/a.ts":             "export const m = new Map();\n",
		"reference/tsconfig.json": `{"include": ["a.ts"]}`,
		"reference/a.ts":          "/// <reference lib=\"es2015.collection\" />\nexport const m = new Map();\n",
	})
	projects := NewProjects()
	es5 := projects.Program(filepath.Join(dir, "es5", "tsconfig.json"))
	if got := typeOf(t, es5, filepath.ToSlash(filepath.Join(dir, "es5", "a.ts")), "m"); got != "any" {
		t.Errorf("without target or lib: type of new Map() is %s, want any", got)
	}
	for name, text := range typeScript5ES5Lib() {
		f := libFile(es5, name)
		if f == nil || f.Text() != text {
			t.Errorf("without target or lib: %s is not TypeScript 5.9.3's", name)
		} else if !es5.IsSourceFileDefaultLibrary(f) {
			t.Errorf("%s is not a default lib file", name)
		}
	}
	es2015 := projects.Program(filepath.Join(dir, "es2015", "tsconfig.json"))
	if got := typeOf(t, es2015, filepath.ToSlash(filepath.Join(dir, "es2015", "a.ts")), "m"); got != "Map<any, any>" {
		t.Errorf("with lib es2015: type of new Map() is %s", got)
	}
	if f := libFile(es2015, "lib.es5.d.ts"); f == nil || f.Text() == typeScript5ES5Lib()["lib.es5.d.ts"] {
		t.Error("with lib es2015: lib.es5.d.ts is not TypeScript 7's")
	}
	reference := projects.Program(filepath.Join(dir, "reference", "tsconfig.json"))
	if got := typeOf(t, reference, filepath.ToSlash(filepath.Join(dir, "reference", "a.ts")), "m"); got != "Map<any, any>" {
		t.Errorf("with a lib reference: type of new Map() is %s", got)
	}
	if f := libFile(reference, "lib.es5.d.ts"); f == nil || f.Text() != typeScript5ES5Lib()["lib.es5.d.ts"] {
		t.Error("with a lib reference: lib.es5.d.ts is not TypeScript 5.9.3's")
	}
}
