package flatconfig

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// UnsupportedError reports a construct of a configuration file that the
// evaluator does not evaluate. Line and Column are 1-based; Column counts
// UTF-16 code units, as JavaScript tools do.
type UnsupportedError struct {
	File      string
	Line      int
	Column    int
	Construct string
}

func (e *UnsupportedError) Error() string {
	return fmt.Sprintf("%s at line %d, column %d", e.Construct, e.Line, e.Column)
}

// ModuleError is an error that loading the file in Node.js gives as well,
// such as an import of a package that is not installed. Message is the
// message of Node.js's error where the port knows it.
type ModuleError struct {
	Message string
}

func (e *ModuleError) Error() string {
	return e.Message
}

type position struct {
	line, column int
}

type bindingState int

const (
	bindingUninitialized bindingState = iota
	bindingInitialized
)

type binding struct {
	value Value
	state bindingState
}

type evaluator struct {
	file string
	// dir is the folder that packages are resolved from: the folder of the
	// file with symbolic links resolved, as Node.js resolves from the
	// file's real path.
	dir    string
	source []uint16
	esm    bool
	// packageJSON is the package.json that sets "type": "module" for a .js
	// file, for the message of a CommonJS name used in an ES module.
	packageJSON string

	env           Environment
	bindings      map[string]*binding
	moduleExports Value

	globalIgnoreCount int
}

// errShortCircuit ends the evaluation of an optional chain whose object is
// null or undefined.
var errShortCircuit = errors.New("short circuit")

// Evaluate reads an ESLint flat configuration file and returns the value
// that upstream's loadUserConfigFile gets from it: the module's default
// export, or for a module without one its namespace object. The file is
// an ES module or a CommonJS module as Node.js decides: by its extension,
// for a .js file by the "type" of the nearest package.json, and without a
// type by whether the file has ES module syntax.
func Evaluate(file string, env Environment) (Value, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, &ModuleError{Message: err.Error()}
	}
	dir := filepath.Dir(file)
	if real, err := filepath.EvalSymlinks(file); err == nil {
		dir = filepath.Dir(real)
	}
	text := strings.TrimPrefix(string(data), "\uFEFF")
	e := &evaluator{file: file, dir: dir, env: env, source: utf16.Encode([]rune(text)), bindings: map[string]*binding{}}

	var program *ast.Program
	switch filepath.Ext(file) {
	case ".mjs":
		e.esm = true
		program, err = parse(text, "module")
	case ".cjs":
		program, err = parse(text, "commonjs")
	case ".js":
		program, err = e.parseJS(text)
	default:
		return nil, &UnsupportedError{File: file, Line: 1, Column: 1, Construct: fmt.Sprintf("a configuration file with the extension %q", filepath.Ext(file))}
	}
	if err != nil {
		return nil, err
	}
	return e.run(program)
}

func parse(text, sourceType string) (*ast.Program, error) {
	program, err := estree.Parse(text, estree.Options{Flavor: estree.FlavorESTree, SourceType: sourceType})
	if err != nil {
		var syntax *estree.Error
		if errors.As(err, &syntax) {
			return nil, &ModuleError{Message: fmt.Sprintf("SyntaxError: %s (line %d, column %d)", syntax.Message, syntax.Line, syntax.Column16+1)}
		}
		return nil, &ModuleError{Message: err.Error()}
	}
	return program, nil
}

// parseJS parses a .js file as Node.js loads it: as an ES module when the
// nearest package.json sets "type": "module", as CommonJS when it sets
// "commonjs", and otherwise as CommonJS unless the file only parses as a
// module and has ES module syntax.
func (e *evaluator) parseJS(text string) (*ast.Program, error) {
	packageType, packageJSON, err := packageScopeType(e.dir)
	if err != nil {
		return nil, err
	}
	switch packageType {
	case "module":
		e.esm = true
		e.packageJSON = packageJSON
		return parse(text, "module")
	case "commonjs":
		return parse(text, "commonjs")
	}
	program, cjsErr := parse(text, "commonjs")
	if cjsErr == nil {
		return program, nil
	}
	program, err = parse(text, "module")
	if err != nil || !hasModuleSyntax(program) {
		return nil, cjsErr
	}
	e.esm = true
	return program, nil
}

func hasModuleSyntax(program *ast.Program) bool {
	for _, statement := range program.Body {
		switch statement.(type) {
		case *ast.ImportDeclaration, *ast.ExportDefaultDeclaration, *ast.ExportNamedDeclaration, *ast.ExportAllDeclaration:
			return true
		}
	}
	found := false
	var visit func(ast.Node)
	visit = func(n ast.Node) {
		if found || n == nil {
			return
		}
		if m, ok := n.(*ast.MetaProperty); ok {
			if meta, ok := m.Meta.(*ast.Identifier); ok && meta.Name == "import" {
				found = true
				return
			}
		}
		n.EachChild(visit)
	}
	visit(program)
	return found
}

func (e *evaluator) run(program *ast.Program) (Value, error) {
	if !e.esm {
		exports := NewObject()
		e.moduleExports = exports
		e.bindings["require"] = &binding{value: &Function{Name: "require", call: (*evaluator).require}, state: bindingInitialized}
		e.bindings["module"] = &binding{value: moduleObject{}, state: bindingInitialized}
		e.bindings["exports"] = &binding{value: exportsAlias{}, state: bindingInitialized}
	}
	// Top-level let and const bindings exist before their declarations
	// run; reading one earlier is a ReferenceError. var bindings start as
	// undefined.
	for _, statement := range program.Body {
		if decl, ok := statement.(*ast.VariableDeclaration); ok {
			for _, d := range decl.Declarations {
				for _, name := range declaredNames(d.(*ast.VariableDeclarator).ID) {
					if decl.Kind == "var" {
						e.bindings[name] = &binding{value: Undefined, state: bindingInitialized}
					} else {
						e.bindings[name] = &binding{}
					}
				}
			}
		}
	}
	// Node.js resolves and links every import before the module runs.
	if e.esm {
		for _, statement := range program.Body {
			if decl, ok := statement.(*ast.ImportDeclaration); ok {
				if err := e.importDeclaration(decl); err != nil {
					return nil, err
				}
			}
		}
	}
	var defaultExport Value
	hasDefault := false
	for _, statement := range program.Body {
		switch s := statement.(type) {
		case *ast.ImportDeclaration, *ast.EmptyStatement:
		case *ast.ExpressionStatement:
			if s.Directive != nil {
				continue
			}
			if err := e.expressionStatement(s); err != nil {
				return nil, err
			}
		case *ast.VariableDeclaration:
			if err := e.variableDeclaration(s); err != nil {
				return nil, err
			}
		case *ast.ExportDefaultDeclaration:
			switch s.Declaration.(type) {
			case *ast.FunctionDeclaration, *ast.ClassDeclaration:
				return nil, e.unsupported(s.Declaration, describeNode(s.Declaration))
			}
			v, err := e.expr(s.Declaration)
			if err != nil {
				return nil, err
			}
			defaultExport, hasDefault = v, true
		case *ast.ExportNamedDeclaration:
			return nil, e.unsupported(s, "a named export")
		case *ast.ExportAllDeclaration:
			return nil, e.unsupported(s, "an export of all the bindings of a module")
		default:
			return nil, e.unsupported(s, describeNode(s))
		}
	}
	if e.esm {
		if hasDefault {
			if jsvalue.IsNullish(defaultExport) {
				return nil, e.unsupported(program, "a default export of null or undefined")
			}
			return defaultExport, nil
		}
		// Without a default export, upstream gets the module namespace
		// object, which has no properties here.
		return NewObject(), nil
	}
	if jsvalue.IsNullish(e.moduleExports) {
		return nil, e.unsupported(program, "a module.exports value of null or undefined")
	}
	return e.moduleExports, nil
}

func declaredNames(pattern ast.Node) []string {
	switch p := pattern.(type) {
	case *ast.Identifier:
		return []string{p.Name}
	case *ast.ObjectPattern:
		var names []string
		for _, property := range p.Properties {
			switch prop := property.(type) {
			case *ast.Property:
				names = append(names, declaredNames(prop.Value)...)
			case *ast.RestElement:
				names = append(names, declaredNames(prop.Argument)...)
			}
		}
		return names
	case *ast.ArrayPattern:
		var names []string
		for _, element := range p.Elements {
			if element != nil {
				names = append(names, declaredNames(element)...)
			}
		}
		return names
	case *ast.AssignmentPattern:
		return declaredNames(p.Left)
	case *ast.RestElement:
		return declaredNames(p.Argument)
	}
	return nil
}

// moduleObject is the module binding of a CommonJS module, and
// exportsAlias its exports binding; only assignments to module.exports
// are evaluated.
type moduleObject struct{}
type exportsAlias struct{}

func (e *evaluator) expressionStatement(s *ast.ExpressionStatement) error {
	assignment, ok := s.Expression.(*ast.AssignmentExpression)
	if ok && e.esm {
		// In an ES module, module and exports are not defined, which is a
		// ReferenceError in Node.js.
		if member, isMember := assignment.Left.(*ast.MemberExpression); isMember {
			if id, isIdentifier := member.Object.(*ast.Identifier); isIdentifier && e.bindings[id.Name] == nil {
				if _, err := e.identifier(id); err != nil {
					if _, unsupported := err.(*UnsupportedError); !unsupported {
						return err
					}
				}
			}
		}
	}
	if !ok || assignment.Operator != "=" || e.esm || !e.isModuleExports(assignment.Left) {
		return e.unsupported(s.Expression, describeNode(s.Expression))
	}
	v, err := e.expr(assignment.Right)
	if err != nil {
		return err
	}
	e.moduleExports = v
	return nil
}

// isModuleExports reports whether a node is module.exports or
// module["exports"] with module not redeclared.
func (e *evaluator) isModuleExports(n ast.Node) bool {
	member, ok := n.(*ast.MemberExpression)
	if !ok || member.Optional {
		return false
	}
	object, ok := member.Object.(*ast.Identifier)
	if !ok || object.Name != "module" {
		return false
	}
	if b := e.bindings["module"]; b == nil || b.value != (moduleObject{}) {
		return false
	}
	name, ok := staticPropertyName(member)
	return ok && name == "exports"
}

func staticPropertyName(member *ast.MemberExpression) (string, bool) {
	if !member.Computed {
		if id, ok := member.Property.(*ast.Identifier); ok {
			return id.Name, true
		}
		return "", false
	}
	if lit, ok := member.Property.(*ast.Literal); ok {
		if s, ok := lit.Value.(string); ok {
			return s, true
		}
	}
	if tpl, ok := member.Property.(*ast.TemplateLiteral); ok && len(tpl.Expressions) == 0 && len(tpl.Quasis) == 1 {
		if cooked := tpl.Quasis[0].(*ast.TemplateElement).Value.Cooked; cooked != nil {
			return *cooked, true
		}
	}
	return "", false
}

func (e *evaluator) variableDeclaration(s *ast.VariableDeclaration) error {
	for _, d := range s.Declarations {
		declarator := d.(*ast.VariableDeclarator)
		var v Value = Undefined
		if declarator.Init != nil {
			var err error
			if v, err = e.expr(declarator.Init); err != nil {
				return err
			}
		}
		if err := e.bindPattern(declarator.ID, v); err != nil {
			return err
		}
	}
	return nil
}

func (e *evaluator) bindPattern(pattern ast.Node, v Value) error {
	switch p := pattern.(type) {
	case *ast.Identifier:
		e.bindings[p.Name] = &binding{value: v, state: bindingInitialized}
		return nil
	case *ast.ObjectPattern:
		if jsvalue.IsNullish(v) {
			return &ModuleError{Message: fmt.Sprintf("Cannot destructure '%s' as it is %s.", e.text(p.GetParent().(*ast.VariableDeclarator).Init), jsvalue.TypeOf(v))}
		}
		for _, property := range p.Properties {
			prop, ok := property.(*ast.Property)
			if !ok {
				return e.unsupported(property, "a rest element in a destructuring pattern")
			}
			key, err := e.propertyKey(prop)
			if err != nil {
				return err
			}
			if _, ok := prop.Value.(*ast.Identifier); !ok {
				return e.unsupported(prop.Value, "a destructuring pattern other than a list of names")
			}
			value, err := e.member(v, key, prop.Key)
			if err != nil {
				return err
			}
			if err := e.bindPattern(prop.Value, value); err != nil {
				return err
			}
		}
		return nil
	}
	return e.unsupported(pattern, "a destructuring pattern other than a list of names")
}

func (e *evaluator) importDeclaration(decl *ast.ImportDeclaration) error {
	if len(decl.Attributes) > 0 {
		return e.unsupported(decl, "an import with import attributes")
	}
	if decl.Phase != "" {
		return e.unsupported(decl, "an import with a phase")
	}
	specifier, _ := decl.Source.(*ast.Literal).Value.(string)
	module, err := e.loadModule(specifier, decl.Source)
	if err != nil {
		return err
	}
	for _, s := range decl.Specifiers {
		switch spec := s.(type) {
		case *ast.ImportDefaultSpecifier:
			e.bindings[spec.Local.(*ast.Identifier).Name] = &binding{value: module.defaultExport, state: bindingInitialized}
		case *ast.ImportSpecifier:
			var name string
			switch imported := spec.Imported.(type) {
			case *ast.Identifier:
				name = imported.Name
			case *ast.Literal:
				name, _ = imported.Value.(string)
			}
			if name == "default" {
				e.bindings[spec.Local.(*ast.Identifier).Name] = &binding{value: module.defaultExport, state: bindingInitialized}
				continue
			}
			v, ok := module.named[name]
			if !ok {
				return e.unsupported(spec, fmt.Sprintf("the named import '%s' of the package '%s'", name, specifier))
			}
			e.bindings[spec.Local.(*ast.Identifier).Name] = &binding{value: v, state: bindingInitialized}
		default:
			return e.unsupported(spec, fmt.Sprintf("a namespace import of the package '%s'", specifier))
		}
	}
	return nil
}

// require is the require function of a CommonJS module.
func (e *evaluator) require(args []Value, at position) (Value, error) {
	if len(args) == 0 {
		return nil, &ModuleError{Message: "The \"id\" argument must be of type string. Received undefined"}
	}
	specifier, ok := args[0].(string)
	if !ok {
		return nil, e.unsupportedAt(at, "a call of require with an argument that is not a string")
	}
	module, err := e.loadModule(specifier, nil)
	if err != nil {
		if u, ok := err.(*UnsupportedError); ok && u.Line == 0 {
			u.Line, u.Column = at.line, at.column
		}
		return nil, err
	}
	return module.defaultExport, nil
}

func (e *evaluator) expr(n ast.Node) (Value, error) {
	switch n := n.(type) {
	case *ast.Literal:
		switch v := n.Value.(type) {
		case string, float64, bool:
			return v, nil
		case nil:
			if n.Regex != nil {
				return nil, e.unsupported(n, "a regular expression")
			}
			if n.Bigint != "" {
				return nil, e.unsupported(n, "a BigInt literal")
			}
			return nil, nil
		}
		return nil, e.unsupported(n, describeNode(n))
	case *ast.TemplateLiteral:
		if len(n.Expressions) > 0 {
			return nil, e.unsupported(n, "a template literal with substitutions")
		}
		cooked := n.Quasis[0].(*ast.TemplateElement).Value.Cooked
		if cooked == nil {
			return nil, e.unsupported(n, describeNode(n))
		}
		return *cooked, nil
	case *ast.Identifier:
		return e.identifier(n)
	case *ast.ArrayExpression:
		return e.array(n)
	case *ast.ObjectExpression:
		return e.object(n)
	case *ast.MemberExpression:
		object, err := e.expr(n.Object)
		if err != nil {
			return nil, err
		}
		if n.Optional && jsvalue.IsNullish(object) {
			return nil, errShortCircuit
		}
		key, err := e.memberKey(n)
		if err != nil {
			return nil, err
		}
		return e.member(object, key, n.Property)
	case *ast.ChainExpression:
		v, err := e.expr(n.Expression)
		if err == errShortCircuit {
			return Undefined, nil
		}
		return v, err
	case *ast.CallExpression:
		return e.call(n)
	case *ast.UnaryExpression:
		switch n.Operator {
		case "-":
			if lit, ok := n.Argument.(*ast.Literal); ok {
				if f, ok := lit.Value.(float64); ok {
					return -f, nil
				}
			}
		case "void":
			if _, ok := n.Argument.(*ast.Literal); ok {
				return Undefined, nil
			}
		}
		return nil, e.unsupported(n, describeNode(n))
	}
	return nil, e.unsupported(n, describeNode(n))
}

func (e *evaluator) identifier(n *ast.Identifier) (Value, error) {
	b, ok := e.bindings[n.Name]
	if !ok {
		if n.Name == "undefined" {
			return Undefined, nil
		}
		if e.esm {
			switch n.Name {
			case "require", "module", "exports", "__filename", "__dirname":
				message := n.Name + " is not defined in ES module scope"
				if n.Name == "require" {
					message += ", you can use import instead"
				}
				if e.packageJSON != "" {
					message += "\nThis file is being treated as an ES module because it has a '.js' file extension and '" + e.packageJSON +
						"' contains \"type\": \"module\". To treat it as a CommonJS script, rename it to use the '.cjs' file extension."
				}
				return nil, &ModuleError{Message: message}
			}
		}
		return nil, e.unsupported(n, fmt.Sprintf("the identifier '%s', which the file does not declare", n.Name))
	}
	if b.state == bindingUninitialized {
		return nil, &ModuleError{Message: fmt.Sprintf("Cannot access '%s' before initialization", n.Name)}
	}
	switch b.value.(type) {
	case moduleObject:
		return nil, e.unsupported(n, "a use of module other than an assignment to module.exports")
	case exportsAlias:
		return nil, e.unsupported(n, "a use of exports")
	}
	return b.value, nil
}

func (e *evaluator) array(n *ast.ArrayExpression) (Value, error) {
	result := &Array{Elements: []Value{}}
	for _, element := range n.Elements {
		if element == nil {
			return nil, e.unsupported(n, "an array with an empty element")
		}
		if spread, ok := element.(*ast.SpreadElement); ok {
			v, err := e.expr(spread.Argument)
			if err != nil {
				return nil, err
			}
			array, ok := v.(*Array)
			if !ok {
				return nil, e.unsupported(spread, "a spread of a value that is not an array into an array")
			}
			result.Elements = append(result.Elements, array.Elements...)
			continue
		}
		v, err := e.expr(element)
		if err != nil {
			return nil, err
		}
		result.Elements = append(result.Elements, v)
	}
	return result, nil
}

func (e *evaluator) object(n *ast.ObjectExpression) (Value, error) {
	result := NewObject()
	for _, property := range n.Properties {
		if spread, ok := property.(*ast.SpreadElement); ok {
			v, err := e.expr(spread.Argument)
			if err != nil {
				return nil, err
			}
			switch source := v.(type) {
			case *Object:
				for _, key := range source.Keys() {
					value, _ := source.Get(key)
					result.Set(key, value)
				}
			case *Array:
				for i, value := range source.Elements {
					result.Set(fmt.Sprint(i), value)
				}
			case nil, bool, float64:
			default:
				if v == Undefined {
					continue
				}
				return nil, e.unsupported(spread, "a spread of a value that is not a plain object into an object")
			}
			continue
		}
		prop := property.(*ast.Property)
		if prop.Kind != "init" || prop.Method {
			return nil, e.unsupported(prop, "a method, getter or setter")
		}
		key, err := e.propertyKey(prop)
		if err != nil {
			return nil, err
		}
		if key == "__proto__" && !prop.Computed && !prop.Shorthand {
			return nil, e.unsupported(prop, "a __proto__ property")
		}
		v, err := e.expr(prop.Value)
		if err != nil {
			return nil, err
		}
		result.Set(key, v)
	}
	return result, nil
}

func (e *evaluator) propertyKey(prop *ast.Property) (string, error) {
	if !prop.Computed {
		switch key := prop.Key.(type) {
		case *ast.Identifier:
			return key.Name, nil
		case *ast.Literal:
			switch v := key.Value.(type) {
			case string:
				return v, nil
			case float64:
				return jsvalue.NumberToString(v), nil
			}
		}
		return "", e.unsupported(prop.Key, describeNode(prop.Key))
	}
	v, err := e.expr(prop.Key)
	if err != nil {
		return "", err
	}
	return e.toPropertyKey(v, prop.Key)
}

func (e *evaluator) toPropertyKey(v Value, at ast.Node) (string, error) {
	switch k := v.(type) {
	case string:
		return k, nil
	case float64:
		return jsvalue.NumberToString(k), nil
	case bool:
		return fmt.Sprint(k), nil
	case nil:
		return "null", nil
	}
	if v == Undefined {
		return "undefined", nil
	}
	return "", e.unsupported(at, "a property key that is not a string or a number")
}

func (e *evaluator) memberKey(n *ast.MemberExpression) (string, error) {
	if !n.Computed {
		if id, ok := n.Property.(*ast.Identifier); ok {
			return id.Name, nil
		}
		return "", e.unsupported(n.Property, describeNode(n.Property))
	}
	v, err := e.expr(n.Property)
	if err != nil {
		return "", err
	}
	return e.toPropertyKey(v, n.Property)
}

// objectPrototypeProperties are the properties that every object inherits
// from Object.prototype; the evaluator does not model them.
var objectPrototypeProperties = map[string]bool{
	"constructor": true, "hasOwnProperty": true, "isPrototypeOf": true, "propertyIsEnumerable": true,
	"toLocaleString": true, "toString": true, "valueOf": true, "__proto__": true,
	"__defineGetter__": true, "__defineSetter__": true, "__lookupGetter__": true, "__lookupSetter__": true,
}

func (e *evaluator) member(object Value, key string, at ast.Node) (Value, error) {
	switch o := object.(type) {
	case *Object:
		if v, ok := o.Get(key); ok {
			return v, nil
		}
		if objectPrototypeProperties[key] {
			return nil, e.unsupported(at, fmt.Sprintf("the inherited property '%s'", key))
		}
		return Undefined, nil
	case *Array:
		if jsvalue.IsArrayIndex(key) {
			var i int
			fmt.Sscan(key, &i)
			if i < len(o.Elements) {
				return o.Elements[i], nil
			}
			return Undefined, nil
		}
		if key == "length" {
			return float64(len(o.Elements)), nil
		}
		return nil, e.unsupported(at, fmt.Sprintf("the array property '%s'", key))
	case *Plugin:
		if key == "configs" && o.Configs != nil {
			return o.Configs, nil
		}
		if key == "meta" && o.Package == eslintJSPackage {
			meta := NewObject()
			meta.Set("name", o.Package)
			meta.Set("version", o.Version)
			return meta, nil
		}
		return nil, e.unsupported(at, fmt.Sprintf("the property '%s' of the plugin package '%s'", key, o.Package))
	case nil:
		return nil, &ModuleError{Message: fmt.Sprintf("Cannot read properties of null (reading '%s')", key)}
	}
	if object == Undefined {
		return nil, &ModuleError{Message: fmt.Sprintf("Cannot read properties of undefined (reading '%s')", key)}
	}
	return nil, e.unsupported(at, fmt.Sprintf("the property '%s' of a %s", key, jsvalue.TypeOf(object)))
}

func (e *evaluator) call(n *ast.CallExpression) (Value, error) {
	callee, err := e.expr(n.Callee)
	if err != nil {
		if _, ok := err.(*UnsupportedError); ok {
			return nil, e.unsupported(n, fmt.Sprintf("a call of '%s'", e.text(n.Callee)))
		}
		return nil, err
	}
	if n.Optional && jsvalue.IsNullish(callee) {
		return nil, errShortCircuit
	}
	function, ok := callee.(*Function)
	if !ok {
		return nil, e.unsupported(n, fmt.Sprintf("a call of '%s'", e.text(n.Callee)))
	}
	var args []Value
	for _, a := range n.Arguments {
		if spread, ok := a.(*ast.SpreadElement); ok {
			v, err := e.expr(spread.Argument)
			if err != nil {
				return nil, err
			}
			array, ok := v.(*Array)
			if !ok {
				return nil, e.unsupported(spread, "a spread of a value that is not an array into arguments")
			}
			args = append(args, array.Elements...)
			continue
		}
		v, err := e.expr(a)
		if err != nil {
			return nil, err
		}
		args = append(args, v)
	}
	return function.call(e, args, e.position(n))
}

func (e *evaluator) position(n ast.Node) position {
	loc := n.GetLoc()
	return position{line: loc.Start.Line, column: loc.Start.Column + 1}
}

func (e *evaluator) unsupported(n ast.Node, construct string) error {
	return e.unsupportedAt(e.position(n), construct)
}

func (e *evaluator) unsupportedAt(at position, construct string) error {
	return &UnsupportedError{File: e.file, Line: at.line, Column: at.column, Construct: construct}
}

// text returns the source text of a node, shortened to one line of at
// most 60 characters.
func (e *evaluator) text(n ast.Node) string {
	r := n.GetRange()
	if r[0] < 0 || r[1] > len(e.source) || r[0] > r[1] {
		return n.Type()
	}
	s := string(utf16.Decode(e.source[r[0]:r[1]]))
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i] + "..."
	}
	if len([]rune(s)) > 60 {
		s = string([]rune(s)[:57]) + "..."
	}
	return s
}

// describeNode names a construct for an UnsupportedError.
func describeNode(n ast.Node) string {
	switch n := n.(type) {
	case *ast.ArrowFunctionExpression, *ast.FunctionExpression:
		return "a function"
	case *ast.FunctionDeclaration:
		return "a function declaration"
	case *ast.ClassDeclaration, *ast.ClassExpression:
		return "a class"
	case *ast.ConditionalExpression:
		return "a conditional expression"
	case *ast.LogicalExpression:
		return fmt.Sprintf("the operator '%s'", n.Operator)
	case *ast.BinaryExpression:
		return fmt.Sprintf("the operator '%s'", n.Operator)
	case *ast.UnaryExpression:
		return fmt.Sprintf("the operator '%s'", n.Operator)
	case *ast.UpdateExpression:
		return fmt.Sprintf("the operator '%s'", n.Operator)
	case *ast.AssignmentExpression:
		return "an assignment other than to module.exports"
	case *ast.NewExpression:
		return "a new expression"
	case *ast.AwaitExpression:
		return "an await expression"
	case *ast.TemplateLiteral:
		return "a template literal with substitutions"
	case *ast.TaggedTemplateExpression:
		return "a tagged template"
	case *ast.ImportExpression:
		return "a dynamic import"
	case *ast.MetaProperty:
		return "import.meta"
	case *ast.ThisExpression:
		return "this"
	case *ast.SequenceExpression:
		return "a sequence expression"
	case *ast.IfStatement:
		return "an if statement"
	case *ast.ForStatement, *ast.ForInStatement, *ast.ForOfStatement, *ast.WhileStatement, *ast.DoWhileStatement:
		return "a loop"
	case *ast.TryStatement:
		return "a try statement"
	case *ast.SwitchStatement:
		return "a switch statement"
	case *ast.BlockStatement:
		return "a block statement"
	case *ast.ThrowStatement:
		return "a throw statement"
	case *ast.LabeledStatement:
		return "a labeled statement"
	case *ast.ReturnStatement:
		return "a return statement"
	case *ast.CallExpression:
		return "a call"
	case *ast.Literal:
		return "a literal"
	}
	t := n.Type()
	if t == "" {
		return "this construct"
	}
	return "the syntax " + t
}
