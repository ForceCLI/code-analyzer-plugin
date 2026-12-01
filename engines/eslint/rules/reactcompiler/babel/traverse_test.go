package babel

import (
	"sync"
	"testing"
)

// traverseTestFile builds the File of a small program written as Babel
// JSON: function f(a) { g(a, 1); }
func traverseTestFile(t *testing.T) *File {
	t.Helper()
	ast, err := ParseJSON(`{"type":"File","start":0,"end":24,"program":{"type":"Program","start":0,"end":24,"sourceType":"module","interpreter":null,"directives":[],"body":[
		{"type":"FunctionDeclaration","start":0,"end":24,"id":{"type":"Identifier","start":9,"end":10,"name":"f"},"generator":false,"async":false,
		"params":[{"type":"Identifier","start":11,"end":12,"name":"a"}],
		"body":{"type":"BlockStatement","start":14,"end":24,"directives":[],"body":[
			{"type":"ExpressionStatement","start":16,"end":22,"expression":{"type":"CallExpression","start":16,"end":21,
			"callee":{"type":"Identifier","start":16,"end":17,"name":"g"},
			"arguments":[{"type":"Identifier","start":18,"end":19,"name":"a"},{"type":"NumericLiteral","start":20,"end":21,"value":1}]}}]}}]},"comments":[]}`)
	if err != nil {
		t.Fatal(err)
	}
	file, err := NewFile(ast.(*Node), "")
	if err != nil {
		t.Fatal(err)
	}
	return file
}

func TestNodePath_get_follows_dotted_keys_and_list_indexes(t *testing.T) {
	file := traverseTestFile(t)
	call := file.Path.Get("body.0.body.body.0.expression")
	if call == nil || call.Type != "CallExpression" {
		t.Fatalf("got %v", call)
	}
	if got := call.Get("arguments.1").Type; got != "NumericLiteral" {
		t.Errorf("arguments.1 is %s", got)
	}
	if call.Get("arguments") != nil {
		t.Error("Get of a list without an index should return nil")
	}
	args := call.GetList("arguments")
	if len(args) != 2 || args[0].KeyValue() != 0 || args[0].ListKey != "arguments" || args[1] != call.Get("arguments.1") {
		t.Errorf("GetList returned %v", args)
	}
	if call.Get("callee").KeyValue() != "callee" || call.Get("callee").Parent != call.Node {
		t.Error("the callee path has the wrong key or parent")
	}
	if call.Get("arguments.0").GetSibling(1) != args[1] {
		t.Error("GetSibling should return the cached path")
	}
	if fn := call.GetFunctionParent(); fn == nil || fn.Type != "FunctionDeclaration" {
		t.Errorf("GetFunctionParent returned %v", fn)
	}
	if got := call.PathLocation(); got != "program.body[0].body.body[0].expression" {
		t.Errorf("PathLocation is %s", got)
	}
}

func TestScope_resolves_parameters_and_globals(t *testing.T) {
	file := traverseTestFile(t)
	ref := file.Path.Get("body.0.body.body.0.expression.arguments.0")
	b := ref.Scope.GetBinding("a")
	if b == nil || b.Kind != "param" || b.References != 1 || b.ReferencePaths[0] != ref {
		t.Fatalf("binding of a: %+v", b)
	}
	if !file.Scope.HasGlobal("g") || file.Scope.HasBinding("g") {
		t.Error("g should be a global and not a binding")
	}
	if !file.Scope.HasBinding("Array") || file.Scope.HasBindingWith("Array", HasBindingOptions{NoGlobals: true}) {
		t.Error("Array is a built-in global")
	}
	ref.Scope.Rename("a", "b")
	if ref.Node.Name() != "b" || b.Identifier.Name() != "b" || ref.Scope.GetOwnBinding("a") != nil || ref.Scope.GetOwnBinding("b") != b {
		t.Error("rename did not rename the binding and its reference")
	}
}

func TestVisitor_rejects_a_key_that_is_not_a_type(t *testing.T) {
	file := traverseTestFile(t)
	err := CatchTraverseError(func() {
		file.Path.Traverse(NewVisitor().Enter("Nonsense", func(*NodePath, any) {}), nil)
	})
	want := "You gave us a visitor for the node type Nonsense but it's not a valid type in @babel/traverse 7.29.7"
	if err == nil || err.Error() != want {
		t.Errorf("got %v", err)
	}
}

// The order was checked with @babel/core 7.29.7: after stop, the exit
// functions of the ancestors that are being visited still run.
func TestTraverse_runs_enter_and_exit_in_babel_order_and_stops(t *testing.T) {
	file := traverseTestFile(t)
	var calls []string
	v := NewVisitor()
	v.EnterAll(func(p *NodePath, _ any) { calls = append(calls, "enter "+p.Type) })
	v.Enter("Identifier", func(p *NodePath, _ any) { calls = append(calls, "id "+p.Node.Name()) })
	v.Exit("Expression", func(p *NodePath, _ any) { calls = append(calls, "exit expr "+p.Type) })
	v.Enter("NumericLiteral", func(p *NodePath, _ any) { p.Stop() })
	file.Path.Traverse(v, nil)
	want := []string{
		"enter FunctionDeclaration", "enter Identifier", "id f", "enter Identifier", "id a",
		"enter BlockStatement", "enter ExpressionStatement", "enter CallExpression",
		"enter Identifier", "id g", "exit expr Identifier", "enter Identifier", "id a", "exit expr Identifier",
		"enter NumericLiteral", "exit expr CallExpression",
	}
	if len(calls) != len(want) {
		t.Fatalf("calls:\n%v\nwant:\n%v", calls, want)
	}
	for i := range want {
		if calls[i] != want[i] {
			t.Fatalf("call %d is %q, want %q (all: %v)", i, calls[i], want[i], calls)
		}
	}
}

func TestNewFile_reports_babel_duplicate_declaration_error(t *testing.T) {
	ast, err := ParseJSON(`{"type":"File","program":{"type":"Program","sourceType":"module","directives":[],"body":[
		{"type":"VariableDeclaration","kind":"let","declarations":[{"type":"VariableDeclarator","id":{"type":"Identifier","name":"x"},"init":null}]},
		{"type":"VariableDeclaration","kind":"const","declarations":[{"type":"VariableDeclarator","id":{"type":"Identifier","name":"x"},"init":null}]}]}}`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = NewFile(ast.(*Node), "")
	if err == nil || err.Error() != `Duplicate declaration "x"` {
		t.Errorf("got %v", err)
	}
}

func TestNewFile_can_run_for_several_files_at_once(t *testing.T) {
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			file := traverseTestFile(t)
			file.Scope.GenerateUid("x")
			file.Path.Get("body.0").Scope.Rename("a", "")
		}()
	}
	wg.Wait()
}
