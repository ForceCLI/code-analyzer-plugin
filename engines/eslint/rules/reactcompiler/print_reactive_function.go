package reactcompiler

import (
	"strings"
	"unicode"
)

// This file is ReactiveScopes/PrintReactiveFunction.ts, except
// printReactiveScopeSummary and printDependency, which are in
// print_hir.go.

// PrintReactiveFunctionWithOutlined prints the function and then each
// outlined function of its environment.
func PrintReactiveFunctionWithOutlined(fn *ReactiveFunction) string {
	writer := NewWriter(0)
	writeReactiveFunction(fn, writer)
	for _, outlined := range fn.Env.GetOutlinedFunctions() {
		writer.WriteLine("\nfunction " + PrintFunction(outlined.Fn))
	}
	return writer.Complete()
}

// PrintReactiveFunction prints the function.
func PrintReactiveFunction(fn *ReactiveFunction) string {
	writer := NewWriter(0)
	writeReactiveFunction(fn, writer)
	return writer.Complete()
}

func writeReactiveFunction(fn *ReactiveFunction, writer *Writer) {
	name := "<unknown>"
	if fn.Id != nil {
		name = *fn.Id
	}
	writer.WriteLine("function " + name + "(")
	writer.Indented(func() {
		for _, param := range fn.Params {
			switch p := param.(type) {
			case *Place:
				writer.WriteLine(PrintPlace(p) + ",")
			case *SpreadPattern:
				writer.WriteLine("..." + PrintPlace(p.Place) + ",")
			}
		}
	})
	writer.WriteLine(") {")
	writeReactiveInstructions(writer, fn.Body)
	writer.WriteLine("}")
}

func writeReactiveBlock(writer *Writer, block *ReactiveScopeBlock) {
	writer.WriteLine(PrintReactiveScopeSummary(block.Scope) + " {")
	writeReactiveInstructions(writer, block.Instructions)
	writer.WriteLine("}")
}

func writePrunedScope(writer *Writer, block *PrunedReactiveScopeBlock) {
	writer.WriteLine("<pruned> " + PrintReactiveScopeSummary(block.Scope) + " {")
	writeReactiveInstructions(writer, block.Instructions)
	writer.WriteLine("}")
}

// PrintReactiveInstructions prints a block's statements, indented once.
func PrintReactiveInstructions(instructions *ReactiveBlock) string {
	writer := NewWriter(0)
	writeReactiveInstructions(writer, instructions)
	return writer.Complete()
}

func writeReactiveInstructions(writer *Writer, instructions *ReactiveBlock) {
	writer.Indented(func() {
		for _, instr := range *instructions {
			writeReactiveInstruction(writer, instr)
		}
	})
}

func writeReactiveInstruction(writer *Writer, instr ReactiveStatement) {
	switch s := instr.(type) {
	case *ReactiveInstructionStatement:
		instruction := s.Instruction
		id := "[" + itoa(int(instruction.Id)) + "]"
		if instruction.Lvalue != nil {
			writer.Write(id + " " + PrintPlace(instruction.Lvalue) + " = ")
		} else {
			writer.Write(id + " ")
		}
		writeReactiveValue(writer, instruction.Value)
		writer.Newline()
	case *ReactiveScopeBlock:
		writeReactiveBlock(writer, s)
	case *PrunedReactiveScopeBlock:
		writePrunedScope(writer, s)
	case *ReactiveTerminalStatement:
		if s.Label != nil {
			writer.Write("bb" + itoa(int(s.Label.Id)) + ": ")
		}
		writeReactiveTerminal(writer, s.Terminal)
	default:
		panic("Unexpected terminal kind `" + instr.ReactiveStatementKind() + "`")
	}
}

// PrintReactiveValue prints a reactive value.
func PrintReactiveValue(value ReactiveValue) string {
	writer := NewWriter(0)
	writeReactiveValue(writer, value)
	return writer.Complete()
}

func writeReactiveValue(writer *Writer, value ReactiveValue) {
	switch v := value.(type) {
	case *ReactiveTernaryValue:
		writer.WriteLine("Ternary ")
		writer.Indented(func() {
			writeReactiveValue(writer, v.Test)
			writer.WriteLine("? ")
			writer.Indented(func() {
				writeReactiveValue(writer, v.Consequent)
			})
			writer.WriteLine(": ")
			writer.Indented(func() {
				writeReactiveValue(writer, v.Alternate)
			})
		})
		writer.Newline()
	case *ReactiveLogicalValue:
		writer.WriteLine("Logical")
		writer.Indented(func() {
			writeReactiveValue(writer, v.Left)
			writer.Write(v.Operator + " ")
			writeReactiveValue(writer, v.Right)
		})
		writer.Newline()
	case *ReactiveSequenceValue:
		writer.WriteLine("Sequence")
		writer.Indented(func() {
			writer.Indented(func() {
				for _, instr := range v.Instructions {
					writeReactiveInstruction(writer, &ReactiveInstructionStatement{Instruction: instr})
				}
				writer.Write("[" + itoa(int(v.Id)) + "] ")
				writeReactiveValue(writer, v.Value)
			})
		})
		writer.Newline()
	case *ReactiveOptionalCallValue:
		writer.Append("OptionalExpression optional=" + jsBool(v.Optional))
		writer.Newline()
		writer.Indented(func() {
			writeReactiveValue(writer, v.Value)
		})
		writer.Newline()
	default:
		printed := PrintInstructionValue(value)
		lines := strings.Split(printed, "\n")
		if len(lines) == 1 {
			writer.WriteLine(printed)
		} else {
			writer.Indented(func() {
				for _, line := range lines {
					writer.WriteLine(line)
				}
			})
		}
	}
}

// PrintReactiveTerminal prints a reactive terminal.
func PrintReactiveTerminal(terminal ReactiveTerminal) string {
	writer := NewWriter(0)
	writeReactiveTerminal(writer, terminal)
	return writer.Complete()
}

func writeReactiveTerminal(writer *Writer, terminal ReactiveTerminal) {
	switch t := terminal.(type) {
	case *ReactiveBreakTerminal:
		writer.WriteLine("[" + itoa(int(t.Id)) + "] break bb" + itoa(int(t.Target)) + " (" + string(t.TargetKind) + ")")
	case *ReactiveContinueTerminal:
		writer.WriteLine("[" + itoa(int(t.Id)) + "] continue bb" + itoa(int(t.Target)) + " (" + string(t.TargetKind) + ")")
	case *ReactiveDoWhileTerminal:
		writer.WriteLine("[" + itoa(int(t.Id)) + "] do-while {")
		writeReactiveInstructions(writer, t.Loop)
		writer.WriteLine("} (")
		writer.Indented(func() {
			writeReactiveValue(writer, t.Test)
		})
		writer.WriteLine(")")
	case *ReactiveWhileTerminal:
		writer.WriteLine("[" + itoa(int(t.Id)) + "] while (")
		writer.Indented(func() {
			writeReactiveValue(writer, t.Test)
		})
		writer.WriteLine(") {")
		writeReactiveInstructions(writer, t.Loop)
		writer.WriteLine("}")
	case *ReactiveIfTerminal:
		writer.WriteLine("[" + itoa(int(t.Id)) + "] if (" + PrintPlace(t.Test) + ") {")
		writeReactiveInstructions(writer, t.Consequent)
		if t.Alternate != nil {
			writer.WriteLine("} else {")
			writeReactiveInstructions(writer, t.Alternate)
		}
		writer.WriteLine("}")
	case *ReactiveSwitchTerminal:
		writer.WriteLine("[" + itoa(int(t.Id)) + "] switch (" + PrintPlace(t.Test) + ") {")
		writer.Indented(func() {
			for _, c := range t.Cases {
				prefix := "default"
				if c.Test != nil {
					prefix = "case " + PrintPlace(c.Test)
				}
				writer.WriteLine(prefix + ": {")
				writer.Indented(func() {
					loc := GeneratedSource
					if c.Test != nil {
						loc = c.Test.Loc
					}
					Invariant(c.Block != nil, InvariantOptions{Reason: "Expected case to have a block", Loc: loc})
					writeReactiveInstructions(writer, c.Block)
				})
				writer.WriteLine("}")
			}
		})
		writer.WriteLine("}")
	case *ReactiveForTerminal:
		writer.WriteLine("[" + itoa(int(t.Id)) + "] for (")
		writer.Indented(func() {
			writeReactiveValue(writer, t.Init)
			writer.WriteLine(";")
			writeReactiveValue(writer, t.Test)
			writer.WriteLine(";")
			if t.Update != nil {
				writeReactiveValue(writer, t.Update)
			}
		})
		writer.WriteLine(") {")
		writeReactiveInstructions(writer, t.Loop)
		writer.WriteLine("}")
	case *ReactiveForOfTerminal:
		writer.WriteLine("[" + itoa(int(t.Id)) + "] for-of (")
		writer.Indented(func() {
			writeReactiveValue(writer, t.Init)
			writer.WriteLine(";")
			writeReactiveValue(writer, t.Test)
		})
		writer.WriteLine(") {")
		writeReactiveInstructions(writer, t.Loop)
		writer.WriteLine("}")
	case *ReactiveForInTerminal:
		writer.WriteLine("[" + itoa(int(t.Id)) + "] for-in (")
		writer.Indented(func() {
			writeReactiveValue(writer, t.Init)
		})
		writer.WriteLine(") {")
		writeReactiveInstructions(writer, t.Loop)
		writer.WriteLine("}")
	case *ReactiveThrowTerminal:
		writer.WriteLine("[" + itoa(int(t.Id)) + "] throw " + PrintPlace(t.Value))
	case *ReactiveReturnTerminal:
		writer.WriteLine("[" + itoa(int(t.Id)) + "] return " + PrintPlace(t.Value))
	case *ReactiveLabelTerminal:
		writer.WriteLine("{")
		writeReactiveInstructions(writer, t.Block)
		writer.WriteLine("}")
	case *ReactiveTryTerminal:
		writer.WriteLine("[" + itoa(int(t.Id)) + "] try {")
		writeReactiveInstructions(writer, t.Block)
		writer.Write("} catch ")
		if t.HandlerBinding != nil {
			writer.WriteLine("(" + PrintPlace(t.HandlerBinding) + ") {")
		} else {
			writer.WriteLine("{")
		}
		writeReactiveInstructions(writer, t.Handler)
		writer.WriteLine("}")
	default:
		panic("Unhandled terminal kind `" + terminal.ReactiveTerminalKind() + "`")
	}
}

// Writer is the Writer class of PrintReactiveFunction.ts: it collects
// lines, indents each line by two spaces per level, and drops the trailing
// whitespace of each line and the lines left empty.
type Writer struct {
	out   []string
	line  string
	depth int
}

func NewWriter(depth int) *Writer {
	return &Writer{depth: max(depth, 0)}
}

func (w *Writer) Complete() string {
	if line := jsTrimEnd(w.line); len(line) > 0 {
		w.out = append(w.out, line)
	}
	return strings.Join(w.out, "\n")
}

func (w *Writer) Append(s string) {
	w.Write(s)
}

func (w *Writer) Newline() {
	if line := jsTrimEnd(w.line); len(line) > 0 {
		w.out = append(w.out, line)
	}
	w.line = ""
}

func (w *Writer) Write(s string) {
	if len(w.line) == 0 && w.depth > 0 {
		w.line = strings.Repeat("  ", w.depth)
	}
	w.line += s
}

func (w *Writer) WriteLine(s string) {
	w.Write(s)
	w.Newline()
}

func (w *Writer) Indented(f func()) {
	w.depth++
	f()
	w.depth--
}

// jsTrimEnd is String.prototype.trimEnd: it removes JavaScript's white
// space and line terminators from the end of s.
func jsTrimEnd(s string) string {
	return strings.TrimRightFunc(s, func(r rune) bool {
		switch r {
		case '\t', '\n', '\v', '\f', '\r', ' ', 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
			return true
		}
		return r >= 0x2000 && r <= 0x200a || unicode.Is(unicode.Zs, r)
	})
}
