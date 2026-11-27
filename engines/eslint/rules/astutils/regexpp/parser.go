package regexpp

import "errors"

// errUnknown is regexpp's "UnknownError": the events did not form a valid
// tree.
var errUnknown = errors.New("UnknownError")

func unknown() { panic(errUnknown) }

func isClassSetOperand(n *Node) bool {
	switch n.Type {
	case TypeCharacter, TypeCharacterSet, TypeCharacterClass, TypeExpressionCharacterClass, TypeClassStringDisjunction:
		return true
	}
	return false
}

// parserState builds the AST from the events of a Validator
// (RegExpParserState).
type parserState struct {
	source           []uint16
	node             *Node
	flags            *Node
	expressionBuffer map[*Node]*Node
	backreferences   []*Node
	capturingGroups  []*Node
}

func (s *parserState) raw(start, end int) string { return FromUTF16(s.source[start:end]) }

func (s *parserState) OnLiteralEnter(int)      {}
func (s *parserState) OnLiteralLeave(int, int) {}
func (s *parserState) OnDisjunctionEnter(int)  {}
func (s *parserState) OnDisjunctionLeave(int, int) {
}

func (s *parserState) OnRegExpFlags(start, end int, flags Flags) {
	s.flags = &Node{Type: TypeFlags, Start: start, End: end, Raw: s.raw(start, end), Flags: flags}
}

func (s *parserState) OnPatternEnter(start int) {
	s.node = &Node{Type: TypePattern, Start: start, End: start}
	s.backreferences = s.backreferences[:0]
	s.capturingGroups = s.capturingGroups[:0]
}

func (s *parserState) OnPatternLeave(start, end int) {
	s.node.End = end
	s.node.Raw = s.raw(start, end)
	for _, reference := range s.backreferences {
		var groups []*Node
		if reference.RefIsName {
			for _, g := range s.capturingGroups {
				if g.Name != nil && *g.Name == reference.RefName {
					groups = append(groups, g)
				}
			}
		} else if reference.RefNumber-1 < len(s.capturingGroups) {
			groups = []*Node{s.capturingGroups[reference.RefNumber-1]}
		}
		reference.Ambiguous = len(groups) != 1
		reference.Resolved = groups
		for _, g := range groups {
			g.References = append(g.References, reference)
		}
	}
}

func (s *parserState) OnAlternativeEnter(start, _ int) {
	parent := s.node
	switch parent.Type {
	case TypeAssertion, TypeCapturingGroup, TypeGroup, TypePattern:
	default:
		unknown()
	}
	s.node = &Node{Type: TypeAlternative, Parent: parent, Start: start, End: start}
	parent.Alternatives = append(parent.Alternatives, s.node)
}

func (s *parserState) OnAlternativeLeave(start, end, _ int) {
	node := s.node
	if node.Type != TypeAlternative {
		unknown()
	}
	node.End = end
	node.Raw = s.raw(start, end)
	s.node = node.Parent
}

func (s *parserState) OnGroupEnter(start int) {
	parent := s.node
	if parent.Type != TypeAlternative {
		unknown()
	}
	s.node = &Node{Type: TypeGroup, Parent: parent, Start: start, End: start}
	parent.Elements = append(parent.Elements, s.node)
}

func (s *parserState) OnGroupLeave(start, end int) {
	node := s.node
	if node.Type != TypeGroup || node.Parent.Type != TypeAlternative {
		unknown()
	}
	node.End = end
	node.Raw = s.raw(start, end)
	s.node = node.Parent
}

func (s *parserState) OnModifiersEnter(start int) {
	parent := s.node
	if parent.Type != TypeGroup {
		unknown()
	}
	s.node = &Node{Type: TypeModifiers, Parent: parent, Start: start, End: start}
	parent.Modifiers = s.node
}

func (s *parserState) OnModifiersLeave(start, end int) {
	node := s.node
	if node.Type != TypeModifiers || node.Parent.Type != TypeGroup {
		unknown()
	}
	node.End = end
	node.Raw = s.raw(start, end)
	s.node = node.Parent
}

func (s *parserState) OnAddModifiers(start, end int, flags Flags) {
	parent := s.node
	if parent.Type != TypeModifiers {
		unknown()
	}
	parent.Add = &Node{Type: TypeModifierFlags, Parent: parent, Start: start, End: end, Raw: s.raw(start, end), Flags: flags}
}

func (s *parserState) OnRemoveModifiers(start, end int, flags Flags) {
	parent := s.node
	if parent.Type != TypeModifiers {
		unknown()
	}
	parent.Remove = &Node{Type: TypeModifierFlags, Parent: parent, Start: start, End: end, Raw: s.raw(start, end), Flags: flags}
}

func (s *parserState) OnCapturingGroupEnter(start int, name *string) {
	parent := s.node
	if parent.Type != TypeAlternative {
		unknown()
	}
	s.node = &Node{Type: TypeCapturingGroup, Parent: parent, Start: start, End: start, Name: name}
	parent.Elements = append(parent.Elements, s.node)
	s.capturingGroups = append(s.capturingGroups, s.node)
}

func (s *parserState) OnCapturingGroupLeave(start, end int, _ *string) {
	node := s.node
	if node.Type != TypeCapturingGroup || node.Parent.Type != TypeAlternative {
		unknown()
	}
	node.End = end
	node.Raw = s.raw(start, end)
	s.node = node.Parent
}

func (s *parserState) OnQuantifier(start, end int, min, max float64, greedy bool) {
	parent := s.node
	if parent.Type != TypeAlternative || len(parent.Elements) == 0 {
		unknown()
	}
	element := parent.Elements[len(parent.Elements)-1]
	parent.Elements = parent.Elements[:len(parent.Elements)-1]
	if element.Type == TypeQuantifier || (element.Type == TypeAssertion && element.Kind != "lookahead") {
		unknown()
	}
	node := &Node{Type: TypeQuantifier, Parent: parent, Start: element.Start, End: end, Raw: s.raw(element.Start, end),
		Min: min, Max: max, Greedy: greedy, Element: element}
	parent.Elements = append(parent.Elements, node)
	element.Parent = node
}

func (s *parserState) OnLookaroundAssertionEnter(start int, kind string, negate bool) {
	parent := s.node
	if parent.Type != TypeAlternative {
		unknown()
	}
	s.node = &Node{Type: TypeAssertion, Parent: parent, Start: start, End: start, Kind: kind, Negate: negate}
	parent.Elements = append(parent.Elements, s.node)
}

func (s *parserState) OnLookaroundAssertionLeave(start, end int, _ string, _ bool) {
	node := s.node
	if node.Type != TypeAssertion || node.Parent.Type != TypeAlternative {
		unknown()
	}
	node.End = end
	node.Raw = s.raw(start, end)
	s.node = node.Parent
}

func (s *parserState) OnEdgeAssertion(start, end int, kind string) {
	parent := s.node
	if parent.Type != TypeAlternative {
		unknown()
	}
	parent.Elements = append(parent.Elements, &Node{Type: TypeAssertion, Parent: parent, Start: start, End: end, Raw: s.raw(start, end), Kind: kind})
}

func (s *parserState) OnWordBoundaryAssertion(start, end int, kind string, negate bool) {
	parent := s.node
	if parent.Type != TypeAlternative {
		unknown()
	}
	parent.Elements = append(parent.Elements, &Node{Type: TypeAssertion, Parent: parent, Start: start, End: end, Raw: s.raw(start, end), Kind: kind, Negate: negate})
}

func (s *parserState) OnAnyCharacterSet(start, end int, kind string) {
	parent := s.node
	if parent.Type != TypeAlternative {
		unknown()
	}
	parent.Elements = append(parent.Elements, &Node{Type: TypeCharacterSet, Parent: parent, Start: start, End: end, Raw: s.raw(start, end), Kind: kind})
}

func (s *parserState) OnEscapeCharacterSet(start, end int, kind string, negate bool) {
	parent := s.node
	if parent.Type != TypeAlternative && parent.Type != TypeCharacterClass {
		unknown()
	}
	parent.Elements = append(parent.Elements, &Node{Type: TypeCharacterSet, Parent: parent, Start: start, End: end, Raw: s.raw(start, end), Kind: kind, Negate: negate})
}

func (s *parserState) OnUnicodePropertyCharacterSet(start, end int, kind, key string, value *string, negate, strings bool) {
	parent := s.node
	if parent.Type != TypeAlternative && parent.Type != TypeCharacterClass {
		unknown()
	}
	if strings && ((parent.Type == TypeCharacterClass && !parent.UnicodeSets) || negate || value != nil) {
		unknown()
	}
	parent.Elements = append(parent.Elements, &Node{Type: TypeCharacterSet, Parent: parent, Start: start, End: end, Raw: s.raw(start, end),
		Kind: kind, Key: key, PropertyValue: value, Negate: negate, Strings: strings})
}

func (s *parserState) OnCharacter(start, end, value int) {
	parent := s.node
	if parent.Type != TypeAlternative && parent.Type != TypeCharacterClass && parent.Type != TypeStringAlternative {
		unknown()
	}
	parent.Elements = append(parent.Elements, &Node{Type: TypeCharacter, Parent: parent, Start: start, End: end, Raw: s.raw(start, end), Value: value})
}

func (s *parserState) OnBackreference(start, end int, ref int, name string, isName bool) {
	parent := s.node
	if parent.Type != TypeAlternative {
		unknown()
	}
	node := &Node{Type: TypeBackreference, Parent: parent, Start: start, End: end, Raw: s.raw(start, end),
		RefNumber: ref, RefName: name, RefIsName: isName}
	parent.Elements = append(parent.Elements, node)
	s.backreferences = append(s.backreferences, node)
}

func (s *parserState) OnCharacterClassEnter(start int, negate, unicodeSets bool) {
	parent := s.node
	node := &Node{Type: TypeCharacterClass, Parent: parent, Start: start, End: start, UnicodeSets: unicodeSets, Negate: negate}
	if parent.Type == TypeAlternative || (parent.Type == TypeCharacterClass && parent.UnicodeSets && unicodeSets) {
		s.node = node
		parent.Elements = append(parent.Elements, node)
		return
	}
	unknown()
}

func (s *parserState) OnCharacterClassLeave(start, end int, _ bool) {
	node := s.node
	if node.Type != TypeCharacterClass || (node.Parent.Type != TypeAlternative && node.Parent.Type != TypeCharacterClass) {
		unknown()
	}
	parent := node.Parent
	node.End = end
	node.Raw = s.raw(start, end)
	s.node = parent
	expression := s.expressionBuffer[node]
	if expression == nil {
		return
	}
	if len(node.Elements) > 0 {
		unknown()
	}
	delete(s.expressionBuffer, node)
	newNode := &Node{Type: TypeExpressionCharacterClass, Parent: parent, Start: node.Start, End: node.End, Raw: node.Raw,
		Negate: node.Negate, Expression: expression}
	expression.Parent = newNode
	if len(parent.Elements) == 0 || parent.Elements[len(parent.Elements)-1] != node {
		unknown()
	}
	parent.Elements[len(parent.Elements)-1] = newNode
}

func pop(list *[]*Node) *Node {
	if len(*list) == 0 {
		return nil
	}
	n := (*list)[len(*list)-1]
	*list = (*list)[:len(*list)-1]
	return n
}

func (s *parserState) OnCharacterClassRange(start, end, _, _ int) {
	parent := s.node
	if parent.Type != TypeCharacterClass {
		unknown()
	}
	max := pop(&parent.Elements)
	if max == nil || max.Type != TypeCharacter {
		unknown()
	}
	if !parent.UnicodeSets {
		hyphen := pop(&parent.Elements)
		if hyphen == nil || hyphen.Type != TypeCharacter || hyphen.Value != hyphenMinus {
			unknown()
		}
	}
	min := pop(&parent.Elements)
	if min == nil || min.Type != TypeCharacter {
		unknown()
	}
	node := &Node{Type: TypeCharacterClassRange, Parent: parent, Start: start, End: end, Raw: s.raw(start, end), RangeMin: min, RangeMax: max}
	min.Parent = node
	max.Parent = node
	parent.Elements = append(parent.Elements, node)
}

func (s *parserState) classSetOperation(typ, otherType string, start, end int) {
	parent := s.node
	if parent.Type != TypeCharacterClass || !parent.UnicodeSets {
		unknown()
	}
	right := pop(&parent.Elements)
	left := s.expressionBuffer[parent]
	if left == nil {
		left = pop(&parent.Elements)
	}
	if left == nil || right == nil || left.Type == otherType || (left.Type != typ && !isClassSetOperand(left)) || !isClassSetOperand(right) {
		unknown()
	}
	node := &Node{Type: typ, Parent: parent, Start: start, End: end, Raw: s.raw(start, end), Left: left, Right: right}
	left.Parent = node
	right.Parent = node
	s.expressionBuffer[parent] = node
}

func (s *parserState) OnClassIntersection(start, end int) {
	s.classSetOperation(TypeClassIntersection, TypeClassSubtraction, start, end)
}

func (s *parserState) OnClassSubtraction(start, end int) {
	s.classSetOperation(TypeClassSubtraction, TypeClassIntersection, start, end)
}

func (s *parserState) OnClassStringDisjunctionEnter(start int) {
	parent := s.node
	if parent.Type != TypeCharacterClass || !parent.UnicodeSets {
		unknown()
	}
	s.node = &Node{Type: TypeClassStringDisjunction, Parent: parent, Start: start, End: start}
	parent.Elements = append(parent.Elements, s.node)
}

func (s *parserState) OnClassStringDisjunctionLeave(start, end int) {
	node := s.node
	if node.Type != TypeClassStringDisjunction || node.Parent.Type != TypeCharacterClass {
		unknown()
	}
	node.End = end
	node.Raw = s.raw(start, end)
	s.node = node.Parent
}

func (s *parserState) OnStringAlternativeEnter(start, _ int) {
	parent := s.node
	if parent.Type != TypeClassStringDisjunction {
		unknown()
	}
	s.node = &Node{Type: TypeStringAlternative, Parent: parent, Start: start, End: start}
	parent.Alternatives = append(parent.Alternatives, s.node)
}

func (s *parserState) OnStringAlternativeLeave(start, end, _ int) {
	node := s.node
	if node.Type != TypeStringAlternative {
		unknown()
	}
	node.End = end
	node.Raw = s.raw(start, end)
	s.node = node.Parent
}

// Parser is regexpp's RegExpParser.
type Parser struct {
	options Options
}

// NewParser returns a parser.
func NewParser(options Options) *Parser { return &Parser{options: options} }

func (p *Parser) run(source string, f func(v *Validator, units []uint16)) (state *parserState, err error) {
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(*SyntaxError); ok {
				err = e
				return
			}
			if r == errUnknown {
				err = errUnknown
				return
			}
			panic(r)
		}
	}()
	units := ToUTF16(source)
	state = &parserState{source: units, expressionBuffer: map[*Node]*Node{}}
	v := NewValidator(p.options, state)
	f(v, units)
	return state, nil
}

// ParsePattern parses the pattern of a regular expression. flags nil is
// regexpp's undefined.
func (p *Parser) ParsePattern(source string, flags *PatternFlags) (*Node, error) {
	state, err := p.run(source, func(v *Validator, units []uint16) {
		v.srcCtx = sourceContext{units, 0, len(units), "pattern"}
		v.validatePatternInternal(units, 0, len(units), flags)
	})
	if err != nil {
		return nil, err
	}
	return state.node, nil
}

// ParseFlags parses the flags of a regular expression.
func (p *Parser) ParseFlags(source string) (*Node, error) {
	state, err := p.run(source, func(v *Validator, units []uint16) {
		v.srcCtx = sourceContext{units, 0, len(units), "flags"}
		v.validateFlagsInternal(units, 0, len(units))
	})
	if err != nil {
		return nil, err
	}
	return state.flags, nil
}

// ParseLiteral parses a regular expression literal such as /a/u.
func (p *Parser) ParseLiteral(source string) (*Node, error) {
	state, err := p.run(source, func(v *Validator, units []uint16) {
		v.validateLiteral(units, 0, len(units))
	})
	if err != nil {
		return nil, err
	}
	literal := &Node{Type: TypeRegExpLiteral, Start: 0, End: len(state.source), Raw: source, Pattern: state.node, FlagsNode: state.flags}
	state.node.Parent = literal
	state.flags.Parent = literal
	return literal, nil
}
