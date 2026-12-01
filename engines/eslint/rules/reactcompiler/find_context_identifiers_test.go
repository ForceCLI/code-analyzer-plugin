package reactcompiler

import (
	"slices"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"
)

// firstFunctionPath parses source as a file of the given name and returns
// the path of its first function declaration.
func firstFunctionPath(t *testing.T, filename, source string) *babel.NodePath {
	t.Helper()
	ast, err := babel.Parse(source, filename)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	file, err := babel.NewFile(ast, source)
	if err != nil {
		t.Fatalf("file: %v", err)
	}
	var found *babel.NodePath
	file.Traverse(babel.NewVisitor().Enter("FunctionDeclaration", func(path *babel.NodePath, _ any) {
		if found == nil {
			found = path
		}
		path.Skip()
	}), nil)
	if found == nil {
		t.Fatal("no function declaration")
	}
	return found
}

func TestFindContextIdentifiers_returns_variables_reassigned_by_or_reassigned_and_referenced_in_nested_functions(t *testing.T) {
	fn := firstFunctionPath(t, "/project/test.js", `
function Component(props) {
	let a = 0;
	let b = 0;
	let c = 0;
	let d = 0;
	const f = () => { a = 1; };
	b = 2;
	const g = () => b;
	c = 3;
	const h = () => d;
	let [e] = [0];
	const k = () => { ({e} = props); };
	return [f, g, h, k, c];
}
`)
	ids := FindContextIdentifiers(fn)
	var names []string
	for id := range ids.All() {
		names = append(names, id.Name())
	}
	want := []string{"a", "b", "e"}
	if !slices.Equal(names, want) {
		t.Errorf("got %v, want %v", names, want)
	}
}

func TestFindContextIdentifiers_follows_defaults_and_ignores_member_targets(t *testing.T) {
	fn := firstFunctionPath(t, "/project/test.js", `
function Component(props) {
	let x;
	const f = () => { [x = 1] = props; ({a: props.y} = props); };
	return f;
}
`)
	ids := FindContextIdentifiers(fn)
	if ids.Len() != 1 || ids.Values()[0].Name() != "x" {
		t.Fatalf("got %d identifiers", ids.Len())
	}
}

func TestFindContextIdentifiers_raises_a_todo_for_an_unsupported_assignment_target(t *testing.T) {
	fn := firstFunctionPath(t, "/project/test.ts", `
function Component(props: any) {
	let x: any;
	[x!] = props;
	return x;
}
`)
	err := RecoverCompilerError(func() { FindContextIdentifiers(fn) })
	if err == nil || len(err.Details) != 1 {
		t.Fatalf("got %v", err)
	}
	d := err.Details[0]
	if d.Category() != ErrorCategoryTodo || d.Reason() != "[FindContextIdentifiers] Cannot handle Object destructuring assignment target TSNonNullExpression" {
		t.Errorf("got %s: %s", d.Category(), d.Reason())
	}
}

func TestCaptureScopes_collects_the_scopes_from_a_scope_up_to_the_component_scope(t *testing.T) {
	fn := firstFunctionPath(t, "/project/test.js", `
function Component(props) {
	{
		const f = () => props;
	}
}
`)
	var arrow *babel.NodePath
	fn.Traverse(babel.NewVisitor().Enter("ArrowFunctionExpression", func(path *babel.NodePath, _ any) {
		arrow = path
	}), nil)
	scopes := captureScopes(arrow.Scope.Parent(), fn.Scope)
	if scopes.Len() != 2 || !scopes.Has(fn.Scope) || scopes.Has(fn.Scope.Parent()) {
		t.Errorf("got %d scopes", scopes.Len())
	}
}

func TestLowerType_types_arrays_and_primitive_keywords(t *testing.T) {
	array := LowerType(&babel.Node{Type: "TSArrayType"})
	if o, ok := array.(*ObjectType); !ok || o.ShapeId != BuiltInArrayId {
		t.Errorf("TSArrayType: got %#v", array)
	}
	ref := LowerType(&babel.Node{Type: "GenericTypeAnnotation", Props: []babel.Prop{{Key: "id", Value: &babel.Node{Type: "Identifier", Props: []babel.Prop{{Key: "name", Value: "Array"}}}}}})
	if o, ok := ref.(*ObjectType); !ok || o.ShapeId != BuiltInArrayId {
		t.Errorf("Array<T>: got %#v", ref)
	}
	if _, ok := LowerType(&babel.Node{Type: "TSStringKeyword"}).(*PrimitiveType); !ok {
		t.Error("TSStringKeyword is not primitive")
	}
	if _, ok := LowerType(&babel.Node{Type: "TSAnyKeyword"}).(*TypeVar); !ok {
		t.Error("TSAnyKeyword is not a type variable")
	}
}

func TestGatherCapturedContext_lists_outer_variables_in_order_of_first_reference(t *testing.T) {
	fn := firstFunctionPath(t, "/project/test.js", `
function Component(props) {
	const a = 1;
	let b;
	const Ui = {Button: null};
	const f = () => {
		const local = 2;
		b = a;
		return <Ui.Button value={props.x + local + a} />;
	};
	return f;
}
`)
	var arrow *babel.NodePath
	fn.Traverse(babel.NewVisitor().Enter("ArrowFunctionExpression", func(path *babel.NodePath, _ any) {
		arrow = path
	}), nil)
	captured := gatherCapturedContext(arrow, fn.Scope)
	var got []string
	for id, loc := range captured.All() {
		got = append(got, id.Name()+"@"+itoa(loc.Start.Line)+":"+itoa(loc.Start.Column))
	}
	want := []string{"b@8:2", "a@8:6", "Ui@9:9", "props@9:27"}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
