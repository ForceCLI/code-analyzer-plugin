package regexpp

// Handlers are the callbacks of Visit (regexpp's RegExpVisitor.Handlers).
// Nil callbacks are skipped.
type Handlers struct {
	OnAlternativeEnter, OnAlternativeLeave                           func(*Node)
	OnAssertionEnter, OnAssertionLeave                               func(*Node)
	OnBackreferenceEnter, OnBackreferenceLeave                       func(*Node)
	OnCapturingGroupEnter, OnCapturingGroupLeave                     func(*Node)
	OnCharacterEnter, OnCharacterLeave                               func(*Node)
	OnCharacterClassEnter, OnCharacterClassLeave                     func(*Node)
	OnCharacterClassRangeEnter, OnCharacterClassRangeLeave           func(*Node)
	OnCharacterSetEnter, OnCharacterSetLeave                         func(*Node)
	OnClassIntersectionEnter, OnClassIntersectionLeave               func(*Node)
	OnClassStringDisjunctionEnter, OnClassStringDisjunctionLeave     func(*Node)
	OnClassSubtractionEnter, OnClassSubtractionLeave                 func(*Node)
	OnExpressionCharacterClassEnter, OnExpressionCharacterClassLeave func(*Node)
	OnFlagsEnter, OnFlagsLeave                                       func(*Node)
	OnGroupEnter, OnGroupLeave                                       func(*Node)
	OnModifiersEnter, OnModifiersLeave                               func(*Node)
	OnModifierFlagsEnter, OnModifierFlagsLeave                       func(*Node)
	OnPatternEnter, OnPatternLeave                                   func(*Node)
	OnQuantifierEnter, OnQuantifierLeave                             func(*Node)
	OnRegExpLiteralEnter, OnRegExpLiteralLeave                       func(*Node)
	OnStringAlternativeEnter, OnStringAlternativeLeave               func(*Node)
}

// Visit walks the AST from node, calling the handlers in regexpp's order.
func Visit(node *Node, h Handlers) {
	call := func(f func(*Node), n *Node) {
		if f != nil {
			f(n)
		}
	}
	var visit func(n *Node)
	visitAll := func(nodes []*Node) {
		for _, n := range nodes {
			visit(n)
		}
	}
	visit = func(n *Node) {
		switch n.Type {
		case TypeAlternative:
			call(h.OnAlternativeEnter, n)
			visitAll(n.Elements)
			call(h.OnAlternativeLeave, n)
		case TypeAssertion:
			call(h.OnAssertionEnter, n)
			if n.Kind == "lookahead" || n.Kind == "lookbehind" {
				visitAll(n.Alternatives)
			}
			call(h.OnAssertionLeave, n)
		case TypeBackreference:
			call(h.OnBackreferenceEnter, n)
			call(h.OnBackreferenceLeave, n)
		case TypeCapturingGroup:
			call(h.OnCapturingGroupEnter, n)
			visitAll(n.Alternatives)
			call(h.OnCapturingGroupLeave, n)
		case TypeCharacter:
			call(h.OnCharacterEnter, n)
			call(h.OnCharacterLeave, n)
		case TypeCharacterClass:
			call(h.OnCharacterClassEnter, n)
			visitAll(n.Elements)
			call(h.OnCharacterClassLeave, n)
		case TypeCharacterClassRange:
			call(h.OnCharacterClassRangeEnter, n)
			visit(n.RangeMin)
			visit(n.RangeMax)
			call(h.OnCharacterClassRangeLeave, n)
		case TypeCharacterSet:
			call(h.OnCharacterSetEnter, n)
			call(h.OnCharacterSetLeave, n)
		case TypeClassIntersection:
			call(h.OnClassIntersectionEnter, n)
			visit(n.Left)
			visit(n.Right)
			call(h.OnClassIntersectionLeave, n)
		case TypeClassStringDisjunction:
			call(h.OnClassStringDisjunctionEnter, n)
			visitAll(n.Alternatives)
			call(h.OnClassStringDisjunctionLeave, n)
		case TypeClassSubtraction:
			call(h.OnClassSubtractionEnter, n)
			visit(n.Left)
			visit(n.Right)
			call(h.OnClassSubtractionLeave, n)
		case TypeExpressionCharacterClass:
			call(h.OnExpressionCharacterClassEnter, n)
			visit(n.Expression)
			call(h.OnExpressionCharacterClassLeave, n)
		case TypeFlags:
			call(h.OnFlagsEnter, n)
			call(h.OnFlagsLeave, n)
		case TypeGroup:
			call(h.OnGroupEnter, n)
			if n.Modifiers != nil {
				visit(n.Modifiers)
			}
			visitAll(n.Alternatives)
			call(h.OnGroupLeave, n)
		case TypeModifiers:
			call(h.OnModifiersEnter, n)
			if n.Add != nil {
				visit(n.Add)
			}
			if n.Remove != nil {
				visit(n.Remove)
			}
			call(h.OnModifiersLeave, n)
		case TypeModifierFlags:
			call(h.OnModifierFlagsEnter, n)
			call(h.OnModifierFlagsLeave, n)
		case TypePattern:
			call(h.OnPatternEnter, n)
			visitAll(n.Alternatives)
			call(h.OnPatternLeave, n)
		case TypeQuantifier:
			call(h.OnQuantifierEnter, n)
			visit(n.Element)
			call(h.OnQuantifierLeave, n)
		case TypeRegExpLiteral:
			call(h.OnRegExpLiteralEnter, n)
			visit(n.Pattern)
			visit(n.FlagsNode)
			call(h.OnRegExpLiteralLeave, n)
		case TypeStringAlternative:
			call(h.OnStringAlternativeEnter, n)
			visitAll(n.Elements)
			call(h.OnStringAlternativeLeave, n)
		default:
			panic("Unknown type: " + n.Type)
		}
	}
	visit(node)
}
