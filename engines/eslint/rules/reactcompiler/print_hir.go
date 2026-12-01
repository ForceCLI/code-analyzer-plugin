package reactcompiler

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"
)

// This file is HIR/PrintHIR.ts, with printReactiveScopeSummary and
// printDependency of ReactiveScopes/PrintReactiveFunction.ts.

// PrintFunctionWithOutlined prints the function and then each outlined
// function of its environment.
func PrintFunctionWithOutlined(fn *HIRFunction) string {
	output := []string{PrintFunction(fn)}
	for _, outlined := range fn.Env.GetOutlinedFunctions() {
		output = append(output, "\nfunction "+printNullableString(outlined.Fn.Id)+":\n"+PrintHIR(outlined.Fn.Body, 0))
	}
	return strings.Join(output, "\n")
}

// printNullableString is String(value) of a string that may be null.
func printNullableString(s *string) string {
	if s == nil {
		return "null"
	}
	return *s
}

// PrintFunction prints a function's signature, directives and body.
func PrintFunction(fn *HIRFunction) string {
	var output []string
	definition := ""
	if fn.Id != nil {
		definition += *fn.Id
	} else {
		definition += "<<anonymous>>"
	}
	if fn.NameHint != nil {
		definition += " " + *fn.NameHint
	}
	if len(fn.Params) != 0 {
		params := make([]string, len(fn.Params))
		for i, param := range fn.Params {
			switch p := param.(type) {
			case *Place:
				params[i] = PrintPlace(p)
			case *SpreadPattern:
				params[i] = "..." + PrintPlace(p.Place)
			}
		}
		definition += "(" + strings.Join(params, ", ") + ")"
	} else {
		definition += "()"
	}
	definition += ": " + PrintPlace(fn.Returns)
	output = append(output, definition)
	output = append(output, fn.Directives...)
	output = append(output, PrintHIR(fn.Body, 0))
	return strings.Join(output, "\n")
}

// PrintHIR prints the blocks of a graph, each line prefixed with indent
// spaces.
func PrintHIR(ir *HIR, indent int) string {
	var output []string
	prefix := strings.Repeat(" ", indent)
	push := func(text string) {
		output = append(output, "  "+text)
	}
	for blockId, block := range ir.Blocks.All() {
		output = append(output, "bb"+itoa(int(blockId))+" ("+string(block.Kind)+"):")
		if block.Preds.Len() > 0 {
			preds := []string{"predecessor blocks:"}
			for pred := range block.Preds.All() {
				preds = append(preds, "bb"+itoa(int(pred)))
			}
			push(strings.Join(preds, " "))
		}
		for phi := range block.Phis.All() {
			push(PrintPhi(phi))
		}
		for _, instr := range block.Instructions {
			push(PrintInstruction(instr))
		}
		for _, line := range PrintTerminal(block.Terminal) {
			push(line)
		}
	}
	for i, line := range output {
		output[i] = prefix + line
	}
	return strings.Join(output, "\n")
}

// PrintMixedHIR prints an *Instruction, an InstructionValue or a Terminal.
func PrintMixedHIR(value any) string {
	switch v := value.(type) {
	case *Instruction:
		return PrintInstruction(v)
	case Terminal:
		return strings.Join(PrintTerminal(v), "; ")
	case InstructionValue:
		return PrintInstructionValue(v)
	}
	panic("PrintMixedHIR: unexpected value")
}

// PrintInstruction prints "[id] lvalue = value", or "[id] value" when the
// instruction has no lvalue, followed by its effects.
func PrintInstruction(instr *Instruction) string {
	id := "[" + itoa(int(instr.Id)) + "]"
	value := PrintInstructionValue(instr.Value)
	if instr.Effects != nil {
		value += "\n    " + printAliasingEffects(instr.Effects, "\n    ")
	}
	if instr.Lvalue != nil {
		return id + " " + PrintPlace(instr.Lvalue) + " = " + value
	}
	return id + " " + value
}

func printAliasingEffects(effects []AliasingEffect, sep string) string {
	parts := make([]string, len(effects))
	for i, e := range effects {
		parts[i] = PrintAliasingEffect(e)
	}
	return strings.Join(parts, sep)
}

// PrintPhi prints a phi with its operands.
func PrintPhi(phi *Phi) string {
	items := []string{
		PrintPlace(phi.Place),
		printMutableRange(phi.Place.Identifier),
		PrintType(phi.Place.Identifier.Type),
		": phi(",
	}
	var phis []string
	for blockId, place := range phi.Operands.All() {
		phis = append(phis, "bb"+itoa(int(blockId))+": "+PrintPlace(place))
	}
	items = append(items, strings.Join(phis, ", "), ")")
	return strings.Join(items, "")
}

func bb(id BlockId) string {
	return "bb" + itoa(int(id))
}

// bbIfTruthy is bb<id> when id is truthy and the empty string for block
// 0, which is falsy in upstream's conditional.
func bbIfTruthy(id BlockId) string {
	if id != 0 {
		return bb(id)
	}
	return ""
}

// PrintTerminal prints a terminal: one line, or several for a switch.
func PrintTerminal(terminal Terminal) []string {
	id := "[" + itoa(int(terminal.GetId())) + "]"
	var value string
	switch t := terminal.(type) {
	case *IfTerminal:
		value = id + " If (" + PrintPlace(t.Test) + ") then:" + bb(t.Consequent) + " else:" + bb(t.Alternate)
		if t.Fallthrough != 0 {
			value += " fallthrough=" + bb(t.Fallthrough)
		}
	case *BranchTerminal:
		value = id + " Branch (" + PrintPlace(t.Test) + ") then:" + bb(t.Consequent) + " else:" + bb(t.Alternate) + " fallthrough:" + bb(t.Fallthrough)
	case *LogicalTerminal:
		value = id + " Logical " + t.Operator + " test:" + bb(t.Test) + " fallthrough=" + bb(t.Fallthrough)
	case *TernaryTerminal:
		value = id + " Ternary test:" + bb(t.Test) + " fallthrough=" + bb(t.Fallthrough)
	case *OptionalTerminal:
		value = id + " Optional (optional=" + jsBool(t.Optional) + ") test:" + bb(t.Test) + " fallthrough=" + bb(t.Fallthrough)
	case *ThrowTerminal:
		value = id + " Throw " + PrintPlace(t.Value)
	case *ReturnTerminal:
		value = id + " Return " + string(t.ReturnVariant)
		if t.Value != nil {
			value += " " + PrintPlace(t.Value)
		}
		if t.Effects != nil {
			value += "\n    " + printAliasingEffects(t.Effects, "\n    ")
		}
	case *GotoTerminal:
		value = id + " Goto"
		if t.Variant == GotoVariantContinue {
			value += "(Continue)"
		}
		value += " " + bb(t.Block)
	case *SwitchTerminal:
		output := []string{id + " Switch (" + PrintPlace(t.Test) + ")"}
		for _, c := range t.Cases {
			if c.Test != nil {
				output = append(output, "  Case "+PrintPlace(c.Test)+": "+bb(c.Block))
			} else {
				output = append(output, "  Default: "+bb(c.Block))
			}
		}
		if t.Fallthrough != 0 {
			output = append(output, "  Fallthrough: "+bb(t.Fallthrough))
		}
		return output
	case *DoWhileTerminal:
		value = id + " DoWhile loop=" + bb(t.Loop) + " test=" + bb(t.Test) + " fallthrough=" + bb(t.Fallthrough)
	case *WhileTerminal:
		value = id + " While test=" + bb(t.Test) + " loop=" + bb(t.Loop) + " fallthrough=" + bbIfTruthy(t.Fallthrough)
	case *ForTerminal:
		// `bb${null}` is "bbnull".
		update := "bbnull"
		if t.Update != nil {
			update = bb(*t.Update)
		}
		value = id + " For init=" + bb(t.Init) + " test=" + bb(t.Test) + " loop=" + bb(t.Loop) + " update=" + update + " fallthrough=" + bb(t.Fallthrough)
	case *ForOfTerminal:
		value = id + " ForOf init=" + bb(t.Init) + " test=" + bb(t.Test) + " loop=" + bb(t.Loop) + " fallthrough=" + bb(t.Fallthrough)
	case *ForInTerminal:
		value = id + " ForIn init=" + bb(t.Init) + " loop=" + bb(t.Loop) + " fallthrough=" + bb(t.Fallthrough)
	case *LabelTerminal:
		value = id + " Label block=" + bb(t.Block) + " fallthrough=" + bbIfTruthy(t.Fallthrough)
	case *SequenceTerminal:
		value = id + " Sequence block=" + bb(t.Block) + " fallthrough=" + bb(t.Fallthrough)
	case *UnreachableTerminal:
		value = id + " Unreachable"
	case *UnsupportedTerminal:
		value = id + " Unsupported"
	case *MaybeThrowTerminal:
		handler := "(none)"
		if t.Handler != nil {
			handler = bb(*t.Handler)
		}
		value = id + " MaybeThrow continuation=" + bb(t.Continuation) + " handler=" + handler
		if t.Effects != nil {
			value += "\n    " + printAliasingEffects(t.Effects, "\n    ")
		}
	case *ReactiveScopeTerminal:
		value = id + " Scope " + PrintReactiveScopeSummary(t.Scope) + " block=" + bb(t.Block) + " fallthrough=" + bb(t.Fallthrough)
	case *PrunedScopeTerminal:
		value = id + " <pruned> Scope " + PrintReactiveScopeSummary(t.Scope) + " block=" + bb(t.Block) + " fallthrough=" + bb(t.Fallthrough)
	case *TryTerminal:
		value = id + " Try block=" + bb(t.Block) + " handler=" + bb(t.Handler)
		if t.HandlerBinding != nil {
			value += " handlerBinding=(" + PrintPlace(t.HandlerBinding) + ")"
		}
		value += " fallthrough=" + bb(t.Fallthrough)
	default:
		panic("Unexpected terminal kind `" + terminal.TerminalKind() + "`")
	}
	return []string{value}
}

func jsBool(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func printHole() string {
	return "<hole>"
}

func printObjectPropertyKey(key ObjectPropertyKey) string {
	switch key.Kind {
	case "identifier":
		return key.Name
	case "string":
		return `"` + key.Name + `"`
	case "computed":
		return "[" + PrintPlace(key.Computed) + "]"
	case "number":
		return babel.NumberToString(key.Number)
	}
	return ""
}

func printArgs(args []Argument) string {
	parts := make([]string, len(args))
	for i, arg := range args {
		parts[i] = PrintPattern(arg)
	}
	return strings.Join(parts, ", ")
}

func printPlaces(places []*Place, sep string) string {
	parts := make([]string, len(places))
	for i, p := range places {
		parts[i] = PrintPlace(p)
	}
	return strings.Join(parts, sep)
}

// PrintInstructionValue prints an instruction value.
func PrintInstructionValue(instrValue InstructionValue) string {
	switch v := instrValue.(type) {
	case *ArrayExpression:
		parts := make([]string, len(v.Elements))
		for i, element := range v.Elements {
			switch e := element.(type) {
			case *Place:
				parts[i] = PrintPlace(e)
			case *Hole:
				parts[i] = printHole()
			case *SpreadPattern:
				parts[i] = "..." + PrintPlace(e.Place)
			}
		}
		return "Array [" + strings.Join(parts, ", ") + "]"
	case *ObjectExpression:
		var properties []string
		for _, property := range v.Properties {
			switch p := property.(type) {
			case *ObjectProperty:
				properties = append(properties, printObjectPropertyKey(p.Key)+": "+PrintPlace(p.Place))
			case *SpreadPattern:
				properties = append(properties, "..."+PrintPlace(p.Place))
			}
		}
		return "Object { " + strings.Join(properties, ", ") + " }"
	case *UnaryExpression:
		return "Unary " + PrintPlace(v.Value)
	case *BinaryExpression:
		return "Binary " + PrintPlace(v.Left) + " " + v.Operator + " " + PrintPlace(v.Right)
	case *NewExpression:
		return "New " + PrintPlace(v.Callee) + "(" + printArgs(v.Args) + ")"
	case *CallExpression:
		return "Call " + PrintPlace(v.Callee) + "(" + printArgs(v.Args) + ")"
	case *MethodCall:
		return "MethodCall " + PrintPlace(v.Receiver) + "." + PrintPlace(v.Property) + "(" + printArgs(v.Args) + ")"
	case *JSXText:
		return "JSXText " + babel.JSON(v.Value, false)
	case *Primitive:
		if v.Value == babel.Undefined {
			return "<undefined>"
		}
		return babel.JSON(v.Value, false)
	case *TypeCastExpression:
		return "TypeCast " + PrintPlace(v.Value) + ": " + PrintType(v.Type)
	case *JsxExpression:
		var propItems []string
		for _, attribute := range v.Props {
			if attribute.Kind == "JsxAttribute" {
				place := "<empty>"
				if attribute.Place != nil {
					place = PrintPlace(attribute.Place)
				}
				propItems = append(propItems, attribute.Name+"={"+place+"}")
			} else {
				propItems = append(propItems, "..."+PrintPlace(attribute.Argument))
			}
		}
		var tag string
		switch t := v.Tag.(type) {
		case *Place:
			tag = PrintPlace(t)
		case *BuiltinTag:
			tag = t.Name
		}
		props := ""
		if len(propItems) != 0 {
			props = " " + strings.Join(propItems, " ")
		}
		space := ""
		if len(props) > 0 {
			space = " "
		}
		if v.Children != nil {
			var children strings.Builder
			for _, child := range v.Children {
				children.WriteString("{" + PrintPlace(child) + "}")
			}
			return "JSX <" + tag + props + space + ">" + children.String() + "</" + tag + ">"
		}
		return "JSX <" + tag + props + space + "/>"
	case *JsxFragment:
		return "JsxFragment [" + printPlaces(v.Children, ", ") + "]"
	case *UnsupportedNode:
		return "UnsupportedNode " + v.Node.Type
	case *LoadLocal:
		return "LoadLocal " + PrintPlace(v.Place)
	case *DeclareLocal:
		return "DeclareLocal " + string(v.Lvalue.Kind) + " " + PrintPlace(v.Lvalue.Place)
	case *DeclareContext:
		return "DeclareContext " + string(v.Lvalue.Kind) + " " + PrintPlace(v.Lvalue.Place)
	case *StoreLocal:
		return "StoreLocal " + string(v.Lvalue.Kind) + " " + PrintPlace(v.Lvalue.Place) + " = " + PrintPlace(v.Value)
	case *LoadContext:
		return "LoadContext " + PrintPlace(v.Place)
	case *StoreContext:
		return "StoreContext " + string(v.Lvalue.Kind) + " " + PrintPlace(v.Lvalue.Place) + " = " + PrintPlace(v.Value)
	case *Destructure:
		return "Destructure " + string(v.Lvalue.Kind) + " " + PrintPattern(v.Lvalue.Pattern) + " = " + PrintPlace(v.Value)
	case *PropertyLoad:
		return "PropertyLoad " + PrintPlace(v.Object) + "." + v.Property.Text()
	case *PropertyStore:
		return "PropertyStore " + PrintPlace(v.Object) + "." + v.Property.Text() + " = " + PrintPlace(v.Value)
	case *PropertyDelete:
		return "PropertyDelete " + PrintPlace(v.Object) + "." + v.Property.Text()
	case *ComputedLoad:
		return "ComputedLoad " + PrintPlace(v.Object) + "[" + PrintPlace(v.Property) + "]"
	case *ComputedStore:
		return "ComputedStore " + PrintPlace(v.Object) + "[" + PrintPlace(v.Property) + "] = " + PrintPlace(v.Value)
	case *ComputedDelete:
		return "ComputedDelete " + PrintPlace(v.Object) + "[" + PrintPlace(v.Property) + "]"
	case *ObjectMethod:
		return printFunctionValue("ObjectMethod", "", v.LoweredFunc)
	case *FunctionExpression:
		name := ""
		if v.Name != nil {
			name = *v.Name
		}
		return printFunctionValue("Function", name, v.LoweredFunc)
	case *TaggedTemplateExpression:
		return PrintPlace(v.Tag) + "`" + v.Value.Raw + "`"
	case *TemplateLiteral:
		value := "`"
		Invariant(len(v.Subexprs) == len(v.Quasis)-1, InvariantOptions{
			Reason: "Bad assumption about quasi length.",
			Loc:    v.Loc,
		})
		for i, subexpr := range v.Subexprs {
			value += v.Quasis[i].Raw
			value += "${" + PrintPlace(subexpr) + "}"
		}
		return value + v.Quasis[len(v.Quasis)-1].Raw + "`"
	case *LoadGlobal:
		b := v.Binding
		switch b.Kind {
		case NonLocalGlobal:
			return "LoadGlobal(global) " + b.Name
		case NonLocalModuleLocal:
			return "LoadGlobal(module) " + b.Name
		case NonLocalImportDefault:
			return "LoadGlobal import " + b.Name + " from '" + b.Module + "'"
		case NonLocalImportNamespace:
			return "LoadGlobal import * as " + b.Name + " from '" + b.Module + "'"
		case NonLocalImportSpecifier:
			if b.Imported != b.Name {
				return "LoadGlobal import { " + b.Imported + " as " + b.Name + " } from '" + b.Module + "'"
			}
			return "LoadGlobal import { " + b.Name + " } from '" + b.Module + "'"
		}
		panic("Unexpected binding kind `" + string(b.Kind) + "`")
	case *StoreGlobal:
		return "StoreGlobal " + v.Name + " = " + PrintPlace(v.Value)
	case *RegExpLiteral:
		return "RegExp /" + v.Pattern + "/" + v.Flags
	case *MetaProperty:
		return "MetaProperty " + v.Meta + "." + v.Property
	case *Await:
		return "Await " + PrintPlace(v.Value)
	case *GetIterator:
		return "GetIterator collection=" + PrintPlace(v.Collection)
	case *IteratorNext:
		return "IteratorNext iterator=" + PrintPlace(v.Iterator) + " collection=" + PrintPlace(v.Collection)
	case *NextPropertyOf:
		return "NextPropertyOf " + PrintPlace(v.Value)
	case *Debugger:
		return "Debugger"
	case *PostfixUpdate:
		return "PostfixUpdate " + PrintPlace(v.Lvalue) + " = " + PrintPlace(v.Value) + " " + v.Operation
	case *PrefixUpdate:
		return "PrefixUpdate " + PrintPlace(v.Lvalue) + " = " + v.Operation + " " + PrintPlace(v.Value)
	case *StartMemoize:
		// `${array}` joins the elements with ",".
		deps := "(none)"
		if v.Deps != nil {
			parts := make([]string, len(v.Deps))
			for i, dep := range v.Deps {
				parts[i] = PrintManualMemoDependency(dep, false)
			}
			deps = strings.Join(parts, ",")
		}
		return "StartMemoize deps=" + deps
	case *FinishMemoize:
		value := "FinishMemoize decl=" + PrintPlace(v.Decl)
		if v.Pruned {
			value += " pruned"
		}
		return value
	}
	// Phase 9 adds the reactive values (LogicalExpression,
	// SequenceExpression, ConditionalExpression, OptionalExpression).
	panic("Unexpected instruction kind '" + instrValue.ValueKind() + "'")
}

func printFunctionValue(kind, name string, loweredFunc *LoweredFunction) string {
	fn := loweredFunc.Func
	lines := strings.Split(PrintFunction(fn), "\n")
	for i, line := range lines {
		lines[i] = "      " + line
	}
	aliasingEffects := ""
	if fn.AliasingEffects != nil {
		aliasingEffects = printAliasingEffects(fn.AliasingEffects, ", ")
	}
	return kind + " " + name + " @context[" + printPlaces(fn.Context, ",") + "] @aliasingEffects=[" + aliasingEffects + "]\n" + strings.Join(lines, "\n")
}

func isMutable(r *MutableRange) bool {
	return r.End > r.Start+1
}

// printMutableRange prints the range of the identifier's scope, or else
// of the identifier, when it spans more than one instruction.
func printMutableRange(identifier *Identifier) string {
	r := identifier.MutableRange
	if identifier.Scope != nil {
		r = identifier.Scope.Range
	}
	if isMutable(r) {
		return "[" + itoa(int(r.Start)) + ":" + itoa(int(r.End)) + "]"
	}
	return ""
}

// PrintLValue prints an lvalue with its kind; upstream appends "$" for
// some kinds.
func PrintLValue(lval LValue) string {
	lvalue := PrintPlace(lval.Place)
	switch lval.Kind {
	case InstructionKindLet:
		return "Let " + lvalue
	case InstructionKindConst:
		return "Const " + lvalue + "$"
	case InstructionKindReassign:
		return "Reassign " + lvalue
	case InstructionKindCatch:
		return "Catch " + lvalue
	case InstructionKindHoistedConst:
		return "HoistedConst " + lvalue + "$"
	case InstructionKindHoistedLet:
		return "HoistedLet " + lvalue + "$"
	case InstructionKindFunction:
		return "Function " + lvalue + "$"
	case InstructionKindHoistedFunction:
		return "HoistedFunction " + lvalue + "$"
	}
	panic("Unexpected lvalue kind `" + string(lval.Kind) + "`")
}

// PrintPattern prints a Pattern, a *Place or a *SpreadPattern.
func PrintPattern(pattern any) string {
	switch p := pattern.(type) {
	case *ArrayPattern:
		parts := make([]string, len(p.Items))
		for i, item := range p.Items {
			if _, ok := item.(*Hole); ok {
				parts[i] = "<hole>"
			} else {
				parts[i] = PrintPattern(item)
			}
		}
		return "[ " + strings.Join(parts, ", ") + " ]"
	case *ObjectPattern:
		parts := make([]string, len(p.Properties))
		for i, item := range p.Properties {
			switch it := item.(type) {
			case *ObjectProperty:
				parts[i] = printObjectPropertyKey(it.Key) + ": " + PrintPattern(it.Place)
			case *SpreadPattern:
				parts[i] = PrintPattern(it)
			}
		}
		return "{ " + strings.Join(parts, ", ") + " }"
	case *SpreadPattern:
		return "..." + PrintPlace(p.Place)
	case *Place:
		return PrintPlace(p)
	}
	panic("Unexpected pattern kind")
}

// PrintPlace prints the effect, identifier, mutable range, type and
// reactivity of a place.
func PrintPlace(place *Place) string {
	s := string(place.Effect) + " " + PrintIdentifier(place.Identifier) + printMutableRange(place.Identifier) + PrintType(place.Identifier.Type)
	if place.Reactive {
		s += "{reactive}"
	}
	return s
}

// PrintIdentifier prints name$id, followed by _@scope for an identifier in
// a reactive scope.
func PrintIdentifier(id *Identifier) string {
	return printName(id.Name) + "$" + itoa(int(id.Id)) + printScope(id.Scope)
}

func printName(name *IdentifierName) string {
	if name == nil {
		return ""
	}
	return name.Value
}

func printScope(scope *ReactiveScope) string {
	if scope != nil {
		return "_@" + itoa(int(scope.Id))
	}
	return ""
}

func printDependencyPath(path DependencyPath) string {
	var b strings.Builder
	for _, v := range path {
		if v.Optional {
			b.WriteString("?.")
		} else {
			b.WriteString(".")
		}
		b.WriteString(v.Property.Text())
	}
	return b.String()
}

// PrintManualMemoDependency prints a dependency of useMemo or useCallback:
// the root (only the name when nameOnly is set) and the path.
func PrintManualMemoDependency(val *ManualMemoDependency, nameOnly bool) string {
	var rootStr string
	if val.Root.Kind == "Global" {
		rootStr = val.Root.IdentifierName
	} else {
		name := val.Root.Value.Identifier.Name
		Invariant(name != nil && name.Kind == "named", InvariantOptions{
			Reason: "DepsValidation: expected named local variable in depslist",
			Loc:    val.Root.Value.Loc,
		})
		if nameOnly {
			rootStr = name.Value
		} else {
			rootStr = PrintIdentifier(val.Root.Value.Identifier)
		}
	}
	return rootStr + printDependencyPath(val.Path)
}

// PrintType prints a type: "" for a type variable, :TObject<shape>,
// :TFunction<shape>() with the return type, or :T<kind>.
func PrintType(t Type) string {
	switch t := t.(type) {
	case *TypeVar:
		return ""
	case *ObjectType:
		if t.ShapeId != "" {
			return ":T" + t.TypeKind() + "<" + t.ShapeId + ">"
		}
	case *FunctionType:
		if t.ShapeId != "" {
			returnType := PrintType(t.Return)
			s := ":T" + t.TypeKind() + "<" + t.ShapeId + ">()"
			if returnType != "" {
				s += ":  " + returnType
			}
			return s
		}
	}
	return ":T" + t.TypeKind()
}

// PrintSourceLocation prints start line:column:end line:column, or
// "generated". A nil location cannot occur upstream, whose type excludes
// null; reading its fields would throw a TypeError.
func PrintSourceLocation(loc *SourceLocation) string {
	if loc.IsGenerated() {
		return "generated"
	}
	if loc == nil {
		panic("TypeError: Cannot read properties of null (reading 'start')")
	}
	return itoa(loc.Start.Line) + ":" + itoa(loc.Start.Column) + ":" + itoa(loc.End.Line) + ":" + itoa(loc.End.Column)
}

// PrintSourceLocationLine prints start line:end line, or "generated".
func PrintSourceLocationLine(loc *SourceLocation) string {
	if loc.IsGenerated() {
		return "generated"
	}
	if loc == nil {
		panic("TypeError: Cannot read properties of null (reading 'start')")
	}
	return itoa(loc.Start.Line) + ":" + itoa(loc.End.Line)
}

// PrintAliases prints the sets of a disjoint set of identifiers, one per
// line.
func PrintAliases(aliases *DisjointSet[*Identifier]) string {
	var items []string
	for _, set := range aliases.BuildSets() {
		ids := make([]string, 0, set.Len())
		for id := range set.All() {
			ids = append(ids, PrintIdentifier(id))
		}
		items = append(items, strings.Join(ids, ","))
	}
	return strings.Join(items, "\n")
}

// PrintAliasingEffect prints an aliasing effect.
func PrintAliasingEffect(effect AliasingEffect) string {
	p := printPlaceForAliasEffect
	switch e := effect.(type) {
	case *AssignEffect:
		return "Assign " + p(e.Into) + " = " + p(e.From)
	case *AliasEffect:
		return "Alias " + p(e.Into) + " <- " + p(e.From)
	case *MaybeAliasEffect:
		return "MaybeAlias " + p(e.Into) + " <- " + p(e.From)
	case *CaptureEffect:
		return "Capture " + p(e.Into) + " <- " + p(e.From)
	case *ImmutableCaptureEffect:
		return "ImmutableCapture " + p(e.Into) + " <- " + p(e.From)
	case *CreateEffect:
		return "Create " + p(e.Into) + " = " + string(e.Value)
	case *CreateFromEffect:
		return "Create " + p(e.Into) + " = kindOf(" + p(e.From) + ")"
	case *CreateFunctionEffect:
		captures := make([]string, len(e.Captures))
		for i, c := range e.Captures {
			captures[i] = p(c)
		}
		return "Function " + p(e.Into) + " = Function captures=[" + strings.Join(captures, ", ") + "]"
	case *ApplyEffect:
		receiverCallee := p(e.Receiver) + "." + p(e.Function)
		if e.Receiver.Identifier.Id == e.Function.Identifier.Id {
			receiverCallee = p(e.Receiver)
		}
		args := make([]string, len(e.Args))
		for i, arg := range e.Args {
			switch a := arg.(type) {
			case *Place:
				args[i] = p(a)
			case *Hole:
				args[i] = " "
			case *SpreadPattern:
				args[i] = "..." + p(a.Place)
			}
		}
		signature := ""
		if e.Signature != nil {
			if e.Signature.Aliasing != nil {
				signature = PrintAliasingSignature(e.Signature.Aliasing)
			} else {
				signature = printFunctionSignatureJSON(e.Signature)
			}
		}
		sep := ""
		if signature != "" {
			sep = "\n     "
		}
		return "Apply " + p(e.Into) + " = " + receiverCallee + "(" + strings.Join(args, ", ") + ")" + sep + signature
	case *FreezeEffect:
		return "Freeze " + p(e.Value) + " " + string(e.Reason)
	case *MutateEffect:
		s := "Mutate " + p(e.Value)
		if e.Reason != nil && e.Reason.Kind == "AssignCurrentProperty" {
			s += " (assign `.current`)"
		}
		return s
	case *MutateConditionallyEffect:
		return "MutateConditionally " + p(e.Value)
	case *MutateTransitiveEffect:
		return "MutateTransitive " + p(e.Value)
	case *MutateTransitiveConditionallyEffect:
		return "MutateTransitiveConditionally " + p(e.Value)
	case *MutateFrozenEffect:
		return "MutateFrozen " + p(e.Place) + " reason=" + babel.JSON(e.Error.Reason(), false)
	case *MutateGlobalEffect:
		return "MutateGlobal " + p(e.Place) + " reason=" + babel.JSON(e.Error.Reason(), false)
	case *ImpureEffect:
		return "Impure " + p(e.Place) + " reason=" + babel.JSON(e.Error.Reason(), false)
	case *RenderEffect:
		return "Render " + p(e.Place)
	}
	panic("Unexpected kind '" + effect.AliasingEffectKind() + "'")
}

func printPlaceForAliasEffect(place *Place) string {
	return PrintIdentifier(place.Identifier)
}

// printFunctionSignatureJSON is JSON.stringify(signature, null, 2) for a
// signature without an aliasing signature. Upstream's key order is that of
// the object literal that built the signature, which the Go struct does
// not record; the keys are written in the order of the FunctionSignature
// type, leaving out optional fields that hold their zero value. No dump
// shows it: InferMutationAliasingEffects replaces every Apply effect
// before it stores the effects of an instruction, and
// InferMutationAliasingRanges never returns one, so an Apply effect is
// printed only by upstream's debug output.
func printFunctionSignatureJSON(sig *FunctionSignature) string {
	var b strings.Builder
	b.WriteString("{")
	first := true
	field := func(key, value string) {
		if !first {
			b.WriteString(",")
		}
		first = false
		b.WriteString("\n  " + babel.JSON(key, false) + ": " + value)
	}
	params := make([]string, len(sig.PositionalParams))
	for i, e := range sig.PositionalParams {
		params[i] = "\n    " + babel.JSON(string(e), false)
	}
	if len(params) == 0 {
		field("positionalParams", "[]")
	} else {
		field("positionalParams", "["+strings.Join(params, ",")+"\n  ]")
	}
	field("restParam", jsonNullableString(string(sig.RestParam)))
	field("returnType", indentJSON(printTypeJSON(sig.ReturnType), "  "))
	field("returnValueKind", babel.JSON(string(sig.ReturnValueKind), false))
	if sig.ReturnValueReason != "" {
		field("returnValueReason", babel.JSON(string(sig.ReturnValueReason), false))
	}
	field("calleeEffect", babel.JSON(string(sig.CalleeEffect), false))
	field("hookKind", jsonNullableString(string(sig.HookKind)))
	if sig.NoAlias {
		field("noAlias", "true")
	}
	if sig.MutableOnlyIfOperandsAreMutable {
		field("mutableOnlyIfOperandsAreMutable", "true")
	}
	if sig.Impure {
		field("impure", "true")
	}
	if sig.KnownIncompatible != "" {
		field("knownIncompatible", babel.JSON(sig.KnownIncompatible, false))
	}
	if sig.CanonicalName != "" {
		field("canonicalName", babel.JSON(sig.CanonicalName, false))
	}
	field("aliasing", "null")
	b.WriteString("\n}")
	return b.String()
}

func jsonNullableString(s string) string {
	if s == "" {
		return "null"
	}
	return babel.JSON(s, false)
}

// printTypeJSON is JSON.stringify(type, null, 2) of a Type.
func printTypeJSON(t Type) string {
	kind := "\n  \"kind\": " + babel.JSON(t.TypeKind(), false)
	switch t := t.(type) {
	case *ObjectType:
		return "{" + kind + ",\n  \"shapeId\": " + jsonNullableString(t.ShapeId) + "\n}"
	case *FunctionType:
		return "{" + kind + ",\n  \"return\": " + indentJSON(printTypeJSON(t.Return), "  ") +
			",\n  \"shapeId\": " + jsonNullableString(t.ShapeId) + ",\n  \"isConstructor\": " + jsBool(t.IsConstructor) + "\n}"
	case *TypeVar:
		return "{" + kind + ",\n  \"id\": " + itoa(int(t.Id)) + "\n}"
	}
	return "{" + kind + "\n}"
}

func indentJSON(s, indent string) string {
	return strings.ReplaceAll(s, "\n", "\n"+indent)
}

// PrintAliasingSignature prints an aliasing signature.
func PrintAliasingSignature(signature *AliasingSignature) string {
	tokens := []string{"function "}
	if len(signature.Temporaries) != 0 {
		tokens = append(tokens, "<")
		temps := make([]string, len(signature.Temporaries))
		for i, temp := range signature.Temporaries {
			temps[i] = "$" + itoa(int(temp.Identifier.Id))
		}
		tokens = append(tokens, strings.Join(temps, ", "), ">")
	}
	tokens = append(tokens, "(", "this=$"+itoa(int(signature.Receiver)))
	for _, param := range signature.Params {
		tokens = append(tokens, ", $"+itoa(int(param)))
	}
	if signature.Rest != nil {
		tokens = append(tokens, ", ...$"+itoa(int(*signature.Rest)))
	}
	tokens = append(tokens, "): ", "$"+itoa(int(signature.Returns))+":")
	for _, effect := range signature.Effects {
		tokens = append(tokens, "\n  "+PrintAliasingEffect(effect))
	}
	return strings.Join(tokens, "")
}

// PrintReactiveScopeSummary is printReactiveScopeSummary of
// ReactiveScopes/PrintReactiveFunction.ts.
func PrintReactiveScopeSummary(scope *ReactiveScope) string {
	items := []string{"scope", "@" + itoa(int(scope.Id)), "[" + itoa(int(scope.Range.Start)) + ":" + itoa(int(scope.Range.End)) + "]"}
	var deps []string
	for dep := range scope.Dependencies.All() {
		deps = append(deps, PrintDependency(dep))
	}
	items = append(items, "dependencies=["+strings.Join(deps, ", ")+"]")
	var decls []string
	for _, decl := range scope.Declarations.All() {
		id := *decl.Identifier
		id.Scope = decl.Scope
		decls = append(decls, PrintIdentifier(&id))
	}
	items = append(items, "declarations=["+strings.Join(decls, ", ")+"]")
	// `${array}` joins the elements with ",".
	var reassignments []string
	for reassign := range scope.Reassignments.All() {
		reassignments = append(reassignments, PrintIdentifier(reassign))
	}
	items = append(items, "reassignments=["+strings.Join(reassignments, ",")+"]")
	if scope.EarlyReturnValue != nil {
		items = append(items, "earlyReturn={id: "+PrintIdentifier(scope.EarlyReturnValue.Value)+", label: "+itoa(int(scope.EarlyReturnValue.Label))+"}}")
	}
	return strings.Join(items, " ")
}

// PrintDependency is printDependency of
// ReactiveScopes/PrintReactiveFunction.ts.
func PrintDependency(dependency *ReactiveScopeDependency) string {
	identifier := PrintIdentifier(dependency.Identifier) + PrintType(dependency.Identifier.Type)
	return identifier + printDependencyPath(dependency.Path) + "_" + PrintSourceLocation(dependency.Loc)
}
