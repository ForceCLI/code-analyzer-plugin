package jsnodes

import (
	"reflect"
	"sort"
	"strings"

	"github.com/octoberswimmer/skyfire/parser"
)

// The walker visits the esbuild AST in the order of Babel's visitor keys
// and emits a node for each esbuild node that corresponds to a Babel node
// type the engine counts.

func (w *walker) stmts(stmts []parser.Stmt) {
	for i := 0; i < len(stmts); i++ {
		if w.loweredEnumOrNamespace(stmts, &i) {
			continue
		}
		w.stmt(stmts[i])
	}
}

// loweredEnumOrNamespace recognizes the statements esbuild's visit pass
// writes for a TypeScript enum or namespace, either
//
//	var E = ((E) => { ... })(E || {});
//
// or
//
//	var N; ((N) => { ... })(N || (N = {}));
//
// where the generated expressions are located at the declaration itself,
// which no expression written in the source can be.  It visits only what
// Babel would, the initializers of enum members or the statements of a
// namespace body, advances *i past the statements it consumed and reports
// whether it found such a lowering.
func (w *walker) loweredEnumOrNamespace(stmts []parser.Stmt, i *int) bool {
	first := stmts[*i]
	local, ok := first.Data.(*parser.SLocal)
	if !ok || len(local.Decls) != 1 {
		return false
	}
	if _, ok := local.Decls[0].Binding.Data.(*parser.BIdentifier); !ok {
		return false
	}
	var body []parser.Stmt
	consumed := 0
	if value := local.Decls[0].ValueOrNil; value.Data != nil {
		if body, ok = loweredIIFE(value, first.Loc); !ok {
			return false
		}
	} else {
		if *i+1 >= len(stmts) || stmts[*i+1].Loc != first.Loc {
			return false
		}
		expr, ok := stmts[*i+1].Data.(*parser.SExpr)
		if !ok {
			return false
		}
		if body, ok = loweredIIFE(expr.Value, first.Loc); !ok {
			return false
		}
		consumed = 1
	}
	if local.IsExport {
		w.emit("ExportNamedDeclaration", w.exportStart(first.Loc.Start))
	}
	if values, isEnum := enumMemberValues(body); isEnum {
		for _, v := range values {
			w.expr(v)
		}
	} else {
		w.stmts(body)
	}
	*i += consumed
	return true
}

// loweredIIFE returns the body of a call of an arrow function or function
// expression whose call and callee are both located at loc.
func loweredIIFE(e parser.Expr, loc parser.Loc) ([]parser.Stmt, bool) {
	if a, ok := e.Data.(*parser.EAnnotation); ok {
		e = a.Value
	}
	call, ok := e.Data.(*parser.ECall)
	if !ok || len(call.Args) != 1 || e.Loc != loc || call.Target.Loc != loc {
		return nil, false
	}
	switch target := call.Target.Data.(type) {
	case *parser.EArrow:
		return target.Body.Block.Stmts, true
	case *parser.EFunction:
		return target.Fn.Body.Block.Stmts, true
	}
	return nil, false
}

// enumMemberValues returns the member values of a lowered enum body,
// whose statements are E[E["A"] = value] = "A" or E["A"] = value, and a
// final "return E".
func enumMemberValues(body []parser.Stmt) ([]parser.Expr, bool) {
	var values []parser.Expr
	for i, s := range body {
		switch d := s.Data.(type) {
		case *parser.SReturn:
			if i != len(body)-1 {
				return nil, false
			}
		case *parser.SExpr:
			assign, ok := d.Value.Data.(*parser.EBinary)
			if !ok || assign.Op.BinaryAssignTarget() == 0 {
				return nil, false
			}
			index, ok := assign.Left.Data.(*parser.EIndex)
			if !ok {
				return nil, false
			}
			if inner, ok := index.Index.Data.(*parser.EBinary); ok && inner.Op.BinaryAssignTarget() != 0 {
				values = append(values, inner.Right)
			} else {
				values = append(values, assign.Right)
			}
		default:
			return nil, false
		}
	}
	return values, true
}

func (w *walker) stmt(s parser.Stmt) {
	if s.Data == nil {
		return
	}
	loc := s.Loc.Start
	switch d := s.Data.(type) {
	case *parser.SBlock:
		w.stmts(d.Stmts)
	case *parser.SExpr:
		w.expr(d.Value)
	case *parser.SLocal:
		if d.IsExport {
			w.emit("ExportNamedDeclaration", w.exportStart(loc))
			loc = w.afterKeyword(loc, "export")
		}
		// esbuild rewrites a function declaration in a block of sloppy
		// code as "var f = function f() {}" located at the function.
		if len(d.Decls) == 1 {
			if f, ok := d.Decls[0].ValueOrNil.Data.(*parser.EFunction); ok && d.Decls[0].ValueOrNil.Loc == s.Loc {
				w.emit("FunctionDeclaration", loc)
				w.fn(&f.Fn, nil)
				return
			}
		}
		w.local(d, loc)
	case *parser.SFunction:
		if d.IsExport {
			w.emit("ExportNamedDeclaration", w.exportStart(loc))
			loc = w.afterKeyword(loc, "export")
		}
		w.emit("FunctionDeclaration", loc)
		w.fn(&d.Fn, nil)
	case *parser.SClass:
		if d.IsExport {
			start := w.exportStart(loc)
			if len(d.Class.Decorators) > 0 && d.Class.Decorators[0].AtLoc.Start < start {
				start = d.Class.Decorators[0].AtLoc.Start
			}
			w.emit("ExportNamedDeclaration", start)
			loc = w.afterKeyword(loc, "export")
		}
		w.class(&d.Class, "ClassDeclaration", loc)
	case *parser.SExportDefault:
		w.emit("ExportDefaultDeclaration", loc)
		valueLoc := d.Value.Loc.Start
		if valueLoc == loc {
			valueLoc = w.afterKeyword(w.afterKeyword(loc, "export"), "default")
		}
		switch v := d.Value.Data.(type) {
		case *parser.SFunction:
			w.emit("FunctionDeclaration", valueLoc)
			w.fn(&v.Fn, nil)
		case *parser.SClass:
			w.class(&v.Class, "ClassDeclaration", valueLoc)
		default:
			w.stmt(d.Value)
		}
	case *parser.SExportClause, *parser.SExportFrom:
		w.emit("ExportNamedDeclaration", loc)
	case *parser.SExportStar:
		if d.Alias != nil {
			w.emit("ExportNamedDeclaration", loc)
		} else {
			w.emit("ExportAllDeclaration", loc)
		}
	case *parser.SImport:
		// esbuild adds imports of its runtime helpers, such as the one
		// for parameter decorators, which are not in the source.
		if int(d.ImportRecordIndex) < len(w.ast.ImportRecords) && w.ast.ImportRecords[d.ImportRecordIndex].Path.Text == "<runtime>" {
			return
		}
		w.emit("ImportDeclaration", loc)
	case *parser.SExportEquals:
		w.expr(d.Value)
	case *parser.SLazyExport:
		w.expr(d.Value)
	case *parser.SEnum:
		if d.IsExport {
			w.emit("ExportNamedDeclaration", loc)
		}
		for _, v := range d.Values {
			w.expr(v.ValueOrNil)
		}
	case *parser.SNamespace:
		if d.IsExport {
			w.emit("ExportNamedDeclaration", loc)
		}
		w.stmts(d.Stmts)
	case *parser.SIf:
		w.expr(d.Test)
		w.stmt(d.Yes)
		w.stmt(d.NoOrNil)
	case *parser.SFor:
		w.forInit(d.InitOrNil, false)
		w.expr(d.TestOrNil)
		w.expr(d.UpdateOrNil)
		w.stmt(d.Body)
	case *parser.SForIn:
		w.forInit(d.Init, true)
		w.expr(d.Value)
		w.stmt(d.Body)
	case *parser.SForOf:
		w.forInit(d.Init, true)
		w.expr(d.Value)
		w.stmt(d.Body)
	case *parser.SWhile:
		w.expr(d.Test)
		w.stmt(d.Body)
	case *parser.SDoWhile:
		w.stmt(d.Body)
		w.expr(d.Test)
	case *parser.SWith:
		w.expr(d.Value)
		w.stmt(d.Body)
	case *parser.SLabel:
		w.stmt(d.Stmt)
	case *parser.SSwitch:
		w.expr(d.Test)
		for _, c := range d.Cases {
			w.expr(c.ValueOrNil)
			w.stmts(c.Body)
		}
	case *parser.STry:
		w.stmts(d.Block.Stmts)
		if d.Catch != nil {
			w.binding(d.Catch.BindingOrNil)
			w.stmts(d.Catch.Block.Stmts)
		}
		if d.Finally != nil {
			w.stmts(d.Finally.Block.Stmts)
		}
	case *parser.SReturn:
		w.emit("ReturnStatement", loc)
		w.expr(d.ValueOrNil)
	case *parser.SThrow:
		w.emit("ThrowStatement", loc)
		w.expr(d.Value)
	}
}

// forInit visits the initializer of a for statement, whose expression
// form is an assignment target in for-in and for-of loops.
func (w *walker) forInit(s parser.Stmt, target bool) {
	if s.Data == nil {
		return
	}
	switch d := s.Data.(type) {
	case *parser.SLocal:
		w.local(d, s.Loc.Start)
	case *parser.SExpr:
		if target {
			w.pattern(d.Value)
		} else {
			w.expr(d.Value)
		}
	default:
		w.stmt(s)
	}
}

func (w *walker) local(d *parser.SLocal, loc int32) {
	w.emit("VariableDeclaration", loc)
	for _, decl := range d.Decls {
		w.binding(decl.Binding)
		w.expr(decl.ValueOrNil)
	}
}

func (w *walker) binding(b parser.Binding) {
	if b.Data == nil {
		return
	}
	switch d := b.Data.(type) {
	case *parser.BArray:
		for _, item := range d.Items {
			w.binding(item.Binding)
			w.expr(item.DefaultValueOrNil)
		}
	case *parser.BObject:
		for _, prop := range d.Properties {
			if prop.IsComputed {
				w.expr(prop.Key)
			}
			w.binding(prop.Value)
			w.expr(prop.DefaultValueOrNil)
		}
	}
}

func (w *walker) decorators(decorators []parser.Decorator) {
	for _, d := range decorators {
		w.expr(d.Value)
	}
}

// fn visits parameters and body.  paramDecorators holds, by parameter
// index, the parameter decorators esbuild moved out of the parameters.
func (w *walker) fn(f *parser.Fn, paramDecorators map[int][]parser.Expr) {
	w.args(f.Args, paramDecorators)
	// esbuild assigns TypeScript parameter properties in the constructor
	// body, with statements located at the parameters.
	fields := map[int32]bool{}
	for _, arg := range f.Args {
		if arg.IsTypeScriptCtorField {
			fields[arg.Binding.Loc.Start] = true
		}
	}
	for _, s := range f.Body.Block.Stmts {
		if e, ok := s.Data.(*parser.SExpr); ok && len(fields) > 0 && fields[e.Value.Loc.Start] {
			if assign, ok := e.Value.Data.(*parser.EBinary); ok && assign.Op.BinaryAssignTarget() != 0 {
				continue
			}
		}
		w.stmts([]parser.Stmt{s})
	}
}

// args visits parameters.  Babel visits the decorators of a parameter
// property and of an object pattern before the parameter, and those of an
// identifier or a parameter with a default after it.
func (w *walker) args(args []parser.Arg, paramDecorators map[int][]parser.Expr) {
	for i, arg := range args {
		_, isObject := arg.Binding.Data.(*parser.BObject)
		before := arg.IsTypeScriptCtorField || (isObject && arg.DefaultOrNil.Data == nil)
		if before {
			w.decorators(arg.Decorators)
			w.exprs(paramDecorators[i])
		}
		w.binding(arg.Binding)
		w.expr(arg.DefaultOrNil)
		if !before {
			w.decorators(arg.Decorators)
			w.exprs(paramDecorators[i])
		}
	}
}

// splitDecorators separates the decorators of a class or member from the
// parameter decorators esbuild moved there, which it wraps in calls to its
// __decorateParam(index, decorator) helper.
func (w *walker) splitDecorators(decorators []parser.Decorator) ([]parser.Decorator, map[int][]parser.Expr) {
	var own []parser.Decorator
	var params map[int][]parser.Expr
	for _, d := range decorators {
		if call, ok := d.Value.Data.(*parser.ECall); ok && len(call.Args) == 2 && w.isRuntimeHelper(call.Target, "__decorateParam") {
			if index, ok := call.Args[0].Data.(*parser.ENumber); ok {
				if params == nil {
					params = map[int][]parser.Expr{}
				}
				params[int(index.Value)] = append(params[int(index.Value)], call.Args[1])
				continue
			}
		}
		own = append(own, d)
	}
	return own, params
}

func (w *walker) isRuntimeHelper(e parser.Expr, name string) bool {
	var ref parser.Ref
	switch id := e.Data.(type) {
	case *parser.EImportIdentifier:
		ref = id.Ref
	case *parser.EIdentifier:
		ref = id.Ref
	default:
		return false
	}
	symbols := w.ast.Symbols
	return int(ref.InnerIndex) < len(symbols) && symbols[ref.InnerIndex].OriginalName == name
}

func (w *walker) class(c *parser.Class, typ string, loc int32) {
	decorators, constructorParamDecorators := w.splitDecorators(c.Decorators)
	if len(decorators) > 0 && decorators[0].AtLoc.Start < loc {
		loc = decorators[0].AtLoc.Start
	}
	w.emit(typ, loc)
	w.decorators(decorators)
	w.expr(c.ExtendsOrNil)
	// esbuild moves the constructor of a class with TypeScript parameter
	// properties before the fields; Babel keeps source order.
	order := make([]int, len(c.Properties))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		return memberStart(&c.Properties[order[a]]) < memberStart(&c.Properties[order[b]])
	})
	for _, i := range order {
		prop := &c.Properties[i]
		if prop.ClassStaticBlock != nil {
			w.stmts(prop.ClassStaticBlock.Block.Stmts)
			continue
		}
		_, private := prop.Key.Data.(*parser.EPrivateIdentifier)
		own, paramDecorators := w.splitDecorators(prop.Decorators)
		start := prop.Loc.Start
		if len(own) > 0 && own[0].AtLoc.Start < start {
			start = own[0].AtLoc.Start
		}
		switch prop.Kind {
		case parser.PropertyMethod, parser.PropertyGetter, parser.PropertySetter:
			if !private {
				w.emit("ClassMethod", start)
			}
			w.decorators(own)
			if prop.Flags.Has(parser.PropertyIsComputed) {
				w.expr(prop.Key)
			}
			if isConstructorKey(prop.Key) {
				for index, ds := range constructorParamDecorators {
					paramDecorators = mergeDecorators(paramDecorators, index, ds)
				}
			}
			w.functionValue(prop.ValueOrNil, paramDecorators)
		default:
			if !private {
				w.emit("ClassProperty", start)
			}
			w.decorators(own)
			if prop.Flags.Has(parser.PropertyIsComputed) {
				w.expr(prop.Key)
			}
			w.expr(prop.InitializerOrNil)
		}
	}
}

func memberStart(prop *parser.Property) int32 {
	if prop.ClassStaticBlock != nil {
		return prop.ClassStaticBlock.Loc.Start
	}
	start := prop.Loc.Start
	if len(prop.Decorators) > 0 && prop.Decorators[0].AtLoc.Start < start {
		start = prop.Decorators[0].AtLoc.Start
	}
	return start
}

func mergeDecorators(m map[int][]parser.Expr, index int, ds []parser.Expr) map[int][]parser.Expr {
	if m == nil {
		m = map[int][]parser.Expr{}
	}
	m[index] = append(m[index], ds...)
	return m
}

func isConstructorKey(key parser.Expr) bool {
	s, ok := key.Data.(*parser.EString)
	if !ok || len(s.Value) != len("constructor") {
		return false
	}
	for i, c := range s.Value {
		if c != uint16("constructor"[i]) {
			return false
		}
	}
	return true
}

// functionValue visits the function of a method without a node of its
// own, as Babel's ClassMethod and ObjectMethod hold the parameters and
// body themselves.
func (w *walker) functionValue(e parser.Expr, paramDecorators map[int][]parser.Expr) {
	if f, ok := e.Data.(*parser.EFunction); ok {
		w.fn(&f.Fn, paramDecorators)
		return
	}
	w.expr(e)
}

func (w *walker) properties(props []parser.Property) {
	for i := range props {
		prop := &props[i]
		if prop.Flags.Has(parser.PropertyIsComputed) {
			w.expr(prop.Key)
		}
		switch prop.Kind {
		case parser.PropertyMethod, parser.PropertyGetter, parser.PropertySetter:
			w.functionValue(prop.ValueOrNil, nil)
		default:
			w.expr(prop.ValueOrNil)
		}
		w.expr(prop.InitializerOrNil)
	}
}

func (w *walker) exprs(exprs []parser.Expr) {
	for _, e := range exprs {
		w.expr(e)
	}
}

func (w *walker) expr(e parser.Expr) {
	if e.Data == nil {
		return
	}
	loc := e.Loc.Start
	switch d := e.Data.(type) {
	case *parser.ECall:
		if d.OptionalChain == 0 {
			w.emit("CallExpression", w.start(e))
		}
		w.expr(d.Target)
		w.exprs(d.Args)
	case *parser.EImportString, *parser.ERequireString:
		w.emit("CallExpression", loc)
	case *parser.ERequireResolveString:
		w.emit("CallExpression", loc)
		w.emit("MemberExpression", loc)
	case *parser.EImportCall:
		w.emit("CallExpression", loc)
		w.expr(d.Expr)
		w.expr(d.OptionsOrNil)
	case *parser.ENew:
		w.emit("NewExpression", loc)
		w.expr(d.Target)
		w.exprs(d.Args)
	case *parser.EDot:
		w.member(d.OptionalChain != 0, w.start(e))
		w.expr(d.Target)
	case *parser.EIndex:
		w.member(d.OptionalChain != 0, w.start(e))
		w.expr(d.Target)
		w.expr(d.Index)
	case *parser.EArrow:
		w.emit("ArrowFunctionExpression", loc)
		w.args(d.Args, nil)
		if d.PreferExpr && len(d.Body.Block.Stmts) == 1 {
			if ret, ok := d.Body.Block.Stmts[0].Data.(*parser.SReturn); ok {
				w.expr(ret.ValueOrNil)
				return
			}
		}
		w.stmts(d.Body.Block.Stmts)
	case *parser.EFunction:
		w.emit("FunctionExpression", loc)
		w.fn(&d.Fn, nil)
	case *parser.EClass:
		w.class(&d.Class, "ClassExpression", loc)
	case *parser.EJSXElement:
		if d.TagOrNil.Data == nil {
			w.emit("JSXFragment", loc)
		} else {
			w.emit("JSXElement", loc)
		}
		for i := range d.Properties {
			w.expr(d.Properties[i].ValueOrNil)
		}
		w.exprs(d.NullableChildren)
	case *parser.EBinary:
		if d.Op.BinaryAssignTarget() != 0 {
			w.emit("AssignmentExpression", w.start(e))
			w.pattern(d.Left)
		} else {
			w.expr(d.Left)
		}
		w.expr(d.Right)
	case *parser.EUnary:
		w.expr(d.Value)
	case *parser.EIf:
		w.expr(d.Test)
		w.expr(d.Yes)
		w.expr(d.No)
	case *parser.ESpread:
		w.expr(d.Value)
	case *parser.ETemplate:
		w.expr(d.TagOrNil)
		for _, part := range d.Parts {
			w.expr(part.Value)
		}
	case *parser.EAwait:
		w.emit("AwaitExpression", loc)
		w.expr(d.Value)
	case *parser.EYield:
		w.emit("YieldExpression", loc)
		w.expr(d.ValueOrNil)
	case *parser.EObject:
		w.properties(d.Properties)
	case *parser.EArray:
		w.exprs(d.Items)
	case *parser.EAnnotation:
		w.expr(d.Value)
	default:
		// esbuild replaces E.A, where E is a TypeScript enum of the same
		// file, with the member's value in an EInlinedEnum, a type the
		// parser package does not export.  Babel has a MemberExpression
		// there.
		if reflect.TypeOf(e.Data).String() == "*js_ast.EInlinedEnum" {
			w.emit("MemberExpression", loc)
		}
	}
}

// pattern visits an assignment target, where an assignment inside an
// array or object literal is a default value (Babel's AssignmentPattern)
// rather than an assignment expression.
func (w *walker) pattern(e parser.Expr) {
	switch d := e.Data.(type) {
	case *parser.EArray:
		for _, item := range d.Items {
			w.pattern(item)
		}
	case *parser.EObject:
		for i := range d.Properties {
			prop := &d.Properties[i]
			if prop.Flags.Has(parser.PropertyIsComputed) {
				w.expr(prop.Key)
			}
			w.pattern(prop.ValueOrNil)
			w.expr(prop.InitializerOrNil)
		}
	case *parser.ESpread:
		w.pattern(d.Value)
	case *parser.EBinary:
		if d.Op.BinaryAssignTarget() != 0 {
			w.pattern(d.Left)
			w.expr(d.Right)
			return
		}
		w.expr(e)
	default:
		w.expr(e)
	}
}

func (w *walker) member(optional bool, loc int32) {
	if optional {
		w.emit("OptionalMemberExpression", loc)
	} else {
		w.emit("MemberExpression", loc)
	}
}

// exportStart returns the offset of the "export" keyword of a declaration
// whose esbuild location is offset: offset itself when it is at "export",
// or else the "export" before it, found by skipping white space and block
// comments backwards.  esbuild records an exported declaration either at
// "export" or at the declaration keyword.
func (w *walker) exportStart(offset int32) int32 {
	code := w.ps.code
	i := int(offset)
	if strings.HasPrefix(code[min(i, len(code)):], "export") {
		return offset
	}
	for i > 0 {
		c := code[i-1]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == '\f' {
			i--
			continue
		}
		if c == '/' && i >= 2 && code[i-2] == '*' {
			open := strings.LastIndex(code[:i-2], "/*")
			if open < 0 {
				break
			}
			i = open
			continue
		}
		break
	}
	if i >= len("export") && code[i-len("export"):i] == "export" {
		return int32(i - len("export"))
	}
	return offset
}

// afterKeyword returns the offset of the token after keyword at offset,
// skipping white space and comments, or offset when the keyword is not
// there.  esbuild records an exported declaration at "export", where
// Babel starts the declaration after it.
func (w *walker) afterKeyword(offset int32, keyword string) int32 {
	code := w.ps.code
	i := int(offset)
	if i < 0 || i+len(keyword) > len(code) || code[i:i+len(keyword)] != keyword {
		return offset
	}
	return int32(skipTrivia(code, i+len(keyword)))
}

// skipTrivia skips white space, line breaks and comments from i.
func skipTrivia(code string, i int) int {
	for i < len(code) {
		switch c := code[i]; {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == '\f':
			i++
		case c == '/' && i+1 < len(code) && code[i+1] == '/':
			for i < len(code) && code[i] != '\n' && code[i] != '\r' {
				i++
			}
		case c == '/' && i+1 < len(code) && code[i+1] == '*':
			end := indexFrom(code, "*/", i+2)
			if end < 0 {
				return len(code)
			}
			i = end + 2
		default:
			return i
		}
	}
	return i
}

func indexFrom(s, sub string, from int) int {
	for i := from; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
