package reactcompiler

import (
	"math"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"
)

// This file is Optimization/ConstantPropagation.ts: sparse conditional
// constant propagation over the SSA form. Identifiers with a known
// primitive or global value are recorded, instructions whose operands are
// known are replaced by their value, and an if terminal with a known test
// becomes a goto, after which the graph is simplified and the analysis
// repeats.
//
// A constant is the *Primitive or *LoadGlobal instruction value that
// produced it. As upstream, an instruction replaced by a known value holds
// that same value object.

// ConstantPropagation is constantPropagation of
// Optimization/ConstantPropagation.ts.
func ConstantPropagation(fn *HIRFunction) {
	constantPropagationImpl(fn, map[IdentifierId]InstructionValue{})
}

func constantPropagationImpl(fn *HIRFunction, constants map[IdentifierId]InstructionValue) {
	for {
		if !applyConstantPropagation(fn, constants) {
			break
		}
		// Changed terminals may leave blocks unreachable.
		ReversePostorderBlocks(fn.Body)
		RemoveUnreachableForUpdates(fn.Body)
		RemoveDeadDoWhileStatements(fn.Body)
		RemoveUnnecessaryTryCatch(fn.Body)
		MarkInstructionIds(fn.Body)
		MarkPredecessors(fn.Body)

		// Remove the phi operands of predecessors that are gone.
		for _, block := range fn.Body.Blocks.All() {
			for phi := range block.Phis.All() {
				for predecessor := range phi.Operands.All() {
					if !block.Preds.Has(predecessor) {
						phi.Operands.Delete(predecessor)
					}
				}
			}
		}
		// Phis with fewer operands may now be redundant.
		EliminateRedundantPhi(fn)
		MergeConsecutiveBlocks(fn)

		AssertConsistentIdentifiers(fn)
		AssertTerminalSuccessorsExist(fn)
	}
}

func applyConstantPropagation(fn *HIRFunction, constants map[IdentifierId]InstructionValue) bool {
	hasChanges := false
	for _, block := range fn.Body.Blocks.All() {
		// A phi whose operands all have the same known value has that
		// value. This is a single pass, so a phi of a loop header never
		// gets one.
		for phi := range block.Phis.All() {
			if value := constantPropagationEvaluatePhi(phi, constants); value != nil {
				constants[phi.Place.Identifier.Id] = value
			}
		}

		for i := 0; i < len(block.Instructions); i++ {
			if block.Kind == BlockKindSequence && i == len(block.Instructions)-1 {
				// Evaluating the last value of a value block could change
				// the order of evaluation.
				continue
			}
			instr := block.Instructions[i]
			if value := constantPropagationEvaluateInstruction(constants, instr); value != nil {
				constants[instr.Lvalue.Identifier.Id] = value
			}
		}

		if terminal, ok := block.Terminal.(*IfTerminal); ok {
			testValue := constants[terminal.Test.Identifier.Id]
			if primitive, ok := testValue.(*Primitive); ok {
				hasChanges = true
				target := terminal.Alternate
				if constantPropagationTruthy(primitive.Value) {
					target = terminal.Consequent
				}
				block.Terminal = &GotoTerminal{
					Block:   target,
					Variant: GotoVariantBreak,
					Id:      terminal.Id,
					Loc:     terminal.Loc,
				}
			}
		}
	}
	return hasChanges
}

func constantPropagationEvaluatePhi(phi *Phi, constants map[IdentifierId]InstructionValue) InstructionValue {
	var value InstructionValue
	for _, operand := range phi.Operands.All() {
		operandValue := constants[operand.Identifier.Id]
		if operandValue == nil {
			return nil
		}
		if value == nil {
			value = operandValue
			continue
		}
		if operandValue.ValueKind() != value.ValueKind() {
			return nil
		}
		switch o := operandValue.(type) {
		case *Primitive:
			v, ok := value.(*Primitive)
			Invariant(ok, InvariantOptions{Reason: "value kind expected to be Primitive", Loc: GeneratedSource})
			if !constantPropagationStrictEquals(o.Value, v.Value) {
				return nil
			}
		case *LoadGlobal:
			v, ok := value.(*LoadGlobal)
			Invariant(ok, InvariantOptions{Reason: "value kind expected to be LoadGlobal", Loc: GeneratedSource})
			if o.Binding.Name != v.Binding.Name {
				return nil
			}
		default:
			return nil
		}
	}
	return value
}

// constantPropagationPropertyKey returns the property literal that a
// known computed key gives: a string that is a valid identifier, or a
// number.
func constantPropagationPropertyKey(constants map[IdentifierId]InstructionValue, place *Place) (PropertyLiteral, bool) {
	property, ok := constants[place.Identifier.Id].(*Primitive)
	if !ok {
		return PropertyLiteral{}, false
	}
	switch v := property.Value.(type) {
	case string:
		if babel.IsValidIdentifier(v) {
			return MakeStringPropertyLiteral(v), true
		}
	case float64:
		return MakeNumberPropertyLiteral(v), true
	}
	return PropertyLiteral{}, false
}

func constantPropagationEvaluateInstruction(constants map[IdentifierId]InstructionValue, instr *Instruction) InstructionValue {
	switch value := instr.Value.(type) {
	case *Primitive:
		return value
	case *LoadGlobal:
		return value
	case *ComputedLoad:
		if key, ok := constantPropagationPropertyKey(constants, value.Property); ok {
			instr.Value = &PropertyLoad{Loc: value.Loc, Property: key, Object: value.Object}
		}
		return nil
	case *ComputedStore:
		if key, ok := constantPropagationPropertyKey(constants, value.Property); ok {
			instr.Value = &PropertyStore{Loc: value.Loc, Property: key, Object: value.Object, Value: value.Value}
		}
		return nil
	case *PostfixUpdate:
		if previous, ok := constants[value.Value.Identifier.Id].(*Primitive); ok {
			if n, ok := previous.Value.(float64); ok {
				next := n - 1
				if value.Operation == "++" {
					next = n + 1
				}
				constants[value.Lvalue.Identifier.Id] = &Primitive{Value: next, Loc: value.Loc}
				// The expression's value is the one before the update.
				return previous
			}
		}
		return nil
	case *PrefixUpdate:
		if previous, ok := constants[value.Value.Identifier.Id].(*Primitive); ok {
			if n, ok := previous.Value.(float64); ok {
				next := n - 1
				if value.Operation == "++" {
					next = n + 1
				}
				result := &Primitive{Value: next, Loc: value.Loc}
				constants[value.Lvalue.Identifier.Id] = result
				return result
			}
		}
		return nil
	case *UnaryExpression:
		switch value.Operator {
		case "!":
			if operand, ok := constants[value.Value.Identifier.Id].(*Primitive); ok {
				result := &Primitive{Value: !constantPropagationTruthy(operand.Value), Loc: value.Loc}
				instr.Value = result
				return result
			}
		case "-":
			if operand, ok := constants[value.Value.Identifier.Id].(*Primitive); ok {
				if n, ok := operand.Value.(float64); ok {
					result := &Primitive{Value: n * -1, Loc: value.Loc}
					instr.Value = result
					return result
				}
			}
		}
		return nil
	case *BinaryExpression:
		lhsValue, ok1 := constants[value.Left.Identifier.Id].(*Primitive)
		rhsValue, ok2 := constants[value.Right.Identifier.Id].(*Primitive)
		if !ok1 || !ok2 {
			return nil
		}
		result, ok := constantPropagationBinary(value.Operator, lhsValue.Value, rhsValue.Value)
		if !ok {
			return nil
		}
		primitive := &Primitive{Value: result, Loc: value.Loc}
		instr.Value = primitive
		return primitive
	case *PropertyLoad:
		if object, ok := constants[value.Object.Identifier.Id].(*Primitive); ok {
			if s, ok := object.Value.(string); ok && !value.Property.IsNumber && value.Property.String == "length" {
				result := &Primitive{Value: float64(babel.UTF16Length(s)), Loc: value.Loc}
				instr.Value = result
				return result
			}
		}
		return nil
	case *TemplateLiteral:
		return constantPropagationTemplateLiteral(constants, instr, value)
	case *LoadLocal:
		placeValue := constants[value.Place.Identifier.Id]
		if placeValue != nil {
			instr.Value = placeValue
		}
		return placeValue
	case *StoreLocal:
		placeValue := constants[value.Value.Identifier.Id]
		if placeValue != nil {
			constants[value.Lvalue.Place.Identifier.Id] = placeValue
		}
		return placeValue
	case *ObjectMethod:
		constantPropagationImpl(value.LoweredFunc.Func, constants)
		return nil
	case *FunctionExpression:
		constantPropagationImpl(value.LoweredFunc.Func, constants)
		return nil
	case *StartMemoize:
		for _, dep := range value.Deps {
			if dep.Root.Kind == "NamedLocal" {
				if _, ok := constants[dep.Root.Value.Identifier.Id].(*Primitive); ok {
					dep.Root.Constant = true
				}
			}
		}
		return nil
	}
	return nil
}

func constantPropagationTemplateLiteral(constants map[IdentifierId]InstructionValue, instr *Instruction, value *TemplateLiteral) InstructionValue {
	if len(value.Subexprs) == 0 {
		// Array.prototype.join writes "" for an undefined cooked value.
		var units []uint16
		for _, q := range value.Quasis {
			if q.Cooked != nil {
				units = append(units, babel.UTF16(*q.Cooked)...)
			}
		}
		result := &Primitive{Value: constantPropagationFromUTF16(units), Loc: value.Loc}
		instr.Value = result
		return result
	}
	if len(value.Subexprs) != len(value.Quasis)-1 {
		return nil
	}
	for _, q := range value.Quasis {
		if q.Cooked == nil {
			return nil
		}
	}
	units := babel.UTF16(*value.Quasis[0].Cooked)
	for i, subExpr := range value.Subexprs {
		subExprValue, ok := constants[subExpr.Identifier.Id].(*Primitive)
		if !ok {
			return nil
		}
		var text string
		switch v := subExprValue.Value.(type) {
		case float64:
			text = babel.NumberToString(v)
		case string:
			text = v
		case bool:
			text = "false"
			if v {
				text = "true"
			}
		case nil:
			text = "null"
		default:
			// undefined and other values are not folded.
			return nil
		}
		units = append(units, babel.UTF16(text)...)
		units = append(units, babel.UTF16(*value.Quasis[i+1].Cooked)...)
	}
	result := &Primitive{Value: constantPropagationFromUTF16(units), Loc: value.Loc}
	instr.Value = result
	return result
}

// constantPropagationBinary folds a binary operator on two primitive
// values as JavaScript evaluates it. The arithmetic, bitwise and relational
// operators fold only numbers, + also two strings; the equality operators
// fold any primitives.
func constantPropagationBinary(operator string, lhs, rhs any) (any, bool) {
	switch operator {
	case "==":
		return constantPropagationLooseEquals(lhs, rhs), true
	case "===":
		return constantPropagationStrictEquals(lhs, rhs), true
	case "!=":
		return !constantPropagationLooseEquals(lhs, rhs), true
	case "!==":
		return !constantPropagationStrictEquals(lhs, rhs), true
	}
	if operator == "+" {
		if l, ok := lhs.(string); ok {
			if r, ok := rhs.(string); ok {
				return constantPropagationConcat(l, r), true
			}
			return nil, false
		}
	}
	l, ok1 := lhs.(float64)
	r, ok2 := rhs.(float64)
	if !ok1 || !ok2 {
		return nil, false
	}
	switch operator {
	case "+":
		return l + r, true
	case "-":
		return l - r, true
	case "*":
		return l * r, true
	case "/":
		return l / r, true
	case "|":
		return float64(jsToInt32(l) | jsToInt32(r)), true
	case "&":
		return float64(jsToInt32(l) & jsToInt32(r)), true
	case "^":
		return float64(jsToInt32(l) ^ jsToInt32(r)), true
	case "<<":
		return float64(jsToInt32(l) << (jsToUint32(r) & 31)), true
	case ">>":
		return float64(jsToInt32(l) >> (jsToUint32(r) & 31)), true
	case ">>>":
		return float64(jsToUint32(l) >> (jsToUint32(r) & 31)), true
	case "%":
		return math.Mod(l, r), true
	case "**":
		return jsPow(l, r), true
	case "<":
		return l < r, true
	case "<=":
		return l <= r, true
	case ">":
		return l > r, true
	case ">=":
		return l >= r, true
	}
	return nil, false
}

// jsToInt32 is ToInt32 of ECMAScript.
func jsToInt32(f float64) int32 {
	return int32(jsToUint32(f))
}

// jsToUint32 is ToUint32 of ECMAScript.
func jsToUint32(f float64) uint32 {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	m := math.Mod(math.Trunc(f), 4294967296)
	if m < 0 {
		m += 4294967296
	}
	return uint32(m)
}

// jsPow is the ** operator: Math.pow, which differs from math.Pow for a NaN
// exponent and for a base of ±1 with an infinite exponent.
func jsPow(x, y float64) float64 {
	if math.IsNaN(y) {
		return math.NaN()
	}
	if math.IsInf(y, 0) && (x == 1 || x == -1) {
		return math.NaN()
	}
	return math.Pow(x, y)
}

// constantPropagationTruthy is ToBoolean of a primitive value.
func constantPropagationTruthy(v any) bool {
	switch v := v.(type) {
	case nil:
		return false
	case bool:
		return v
	case float64:
		return v != 0 && !math.IsNaN(v)
	case string:
		return v != ""
	}
	if v == babel.Undefined {
		return false
	}
	return true
}

// constantPropagationStrictEquals is === on primitive values.
func constantPropagationStrictEquals(a, b any) bool {
	switch a := a.(type) {
	case float64:
		b, ok := b.(float64)
		return ok && a == b
	case string:
		b, ok := b.(string)
		return ok && a == b
	case bool:
		b, ok := b.(bool)
		return ok && a == b
	case nil:
		return b == nil
	}
	return a == babel.Undefined && b == babel.Undefined
}

// constantPropagationLooseEquals is == on primitive values.
func constantPropagationLooseEquals(a, b any) bool {
	nullish := func(v any) bool { return v == nil || v == babel.Undefined }
	if nullish(a) || nullish(b) {
		return nullish(a) && nullish(b)
	}
	if v, ok := a.(bool); ok {
		a = constantPropagationBoolToNumber(v)
	}
	if v, ok := b.(bool); ok {
		b = constantPropagationBoolToNumber(v)
	}
	if s, ok := a.(string); ok {
		if _, ok := b.(float64); ok {
			a = jsvalue.StringToNumber(s)
		}
	}
	if s, ok := b.(string); ok {
		if _, ok := a.(float64); ok {
			b = jsvalue.StringToNumber(s)
		}
	}
	return constantPropagationStrictEquals(a, b)
}

func constantPropagationBoolToNumber(v bool) float64 {
	if v {
		return 1
	}
	return 0
}

// constantPropagationConcat concatenates two WTF-8 strings as JavaScript
// concatenates their UTF-16 code units, so that a lone high surrogate at
// the end of a and a lone low surrogate at the start of b form one
// character.
func constantPropagationConcat(a, b string) string {
	return constantPropagationFromUTF16(append(babel.UTF16(a), babel.UTF16(b)...))
}

// constantPropagationFromUTF16 encodes UTF-16 code units as WTF-8: pairs
// of surrogates as one character, lone surrogates as three bytes.
func constantPropagationFromUTF16(units []uint16) string {
	b := make([]byte, 0, len(units))
	for i := 0; i < len(units); i++ {
		u := rune(units[i])
		if utf16.IsSurrogate(u) {
			if u < 0xDC00 && i+1 < len(units) && units[i+1] >= 0xDC00 && units[i+1] <= 0xDFFF {
				b = utf8.AppendRune(b, utf16.DecodeRune(u, rune(units[i+1])))
				i++
				continue
			}
			b = append(b, 0xED, byte(0xA0|(u>>6)&0x1F), byte(0x80|u&0x3F))
			continue
		}
		b = utf8.AppendRune(b, u)
	}
	return string(b)
}
