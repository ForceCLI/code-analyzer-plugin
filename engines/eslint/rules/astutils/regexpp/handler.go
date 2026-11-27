package regexpp

// Handler receives the events of a Validator (regexpp's
// RegExpValidator.Options callbacks). Embed NopHandler to implement only
// some of them. Offsets are UTF-16 code units of the source.
type Handler interface {
	OnLiteralEnter(start int)
	OnLiteralLeave(start, end int)
	OnRegExpFlags(start, end int, flags Flags)
	OnPatternEnter(start int)
	OnPatternLeave(start, end int)
	OnDisjunctionEnter(start int)
	OnDisjunctionLeave(start, end int)
	OnAlternativeEnter(start, index int)
	OnAlternativeLeave(start, end, index int)
	OnGroupEnter(start int)
	OnGroupLeave(start, end int)
	OnModifiersEnter(start int)
	OnModifiersLeave(start, end int)
	OnAddModifiers(start, end int, flags Flags)
	OnRemoveModifiers(start, end int, flags Flags)
	OnCapturingGroupEnter(start int, name *string)
	OnCapturingGroupLeave(start, end int, name *string)
	OnQuantifier(start, end int, min, max float64, greedy bool)
	OnLookaroundAssertionEnter(start int, kind string, negate bool)
	OnLookaroundAssertionLeave(start, end int, kind string, negate bool)
	OnEdgeAssertion(start, end int, kind string)
	OnWordBoundaryAssertion(start, end int, kind string, negate bool)
	OnAnyCharacterSet(start, end int, kind string)
	OnEscapeCharacterSet(start, end int, kind string, negate bool)
	OnUnicodePropertyCharacterSet(start, end int, kind, key string, value *string, negate, strings bool)
	OnCharacter(start, end, value int)
	// OnBackreference receives a number (ref) or a name (name, isName).
	OnBackreference(start, end int, ref int, name string, isName bool)
	OnCharacterClassEnter(start int, negate, unicodeSets bool)
	OnCharacterClassLeave(start, end int, negate bool)
	OnCharacterClassRange(start, end, min, max int)
	OnClassIntersection(start, end int)
	OnClassSubtraction(start, end int)
	OnClassStringDisjunctionEnter(start int)
	OnClassStringDisjunctionLeave(start, end int)
	OnStringAlternativeEnter(start, index int)
	OnStringAlternativeLeave(start, end, index int)
}

// NopHandler implements every Handler method with no effect.
type NopHandler struct{}

func (NopHandler) OnLiteralEnter(int)                                                          {}
func (NopHandler) OnLiteralLeave(int, int)                                                     {}
func (NopHandler) OnRegExpFlags(int, int, Flags)                                               {}
func (NopHandler) OnPatternEnter(int)                                                          {}
func (NopHandler) OnPatternLeave(int, int)                                                     {}
func (NopHandler) OnDisjunctionEnter(int)                                                      {}
func (NopHandler) OnDisjunctionLeave(int, int)                                                 {}
func (NopHandler) OnAlternativeEnter(int, int)                                                 {}
func (NopHandler) OnAlternativeLeave(int, int, int)                                            {}
func (NopHandler) OnGroupEnter(int)                                                            {}
func (NopHandler) OnGroupLeave(int, int)                                                       {}
func (NopHandler) OnModifiersEnter(int)                                                        {}
func (NopHandler) OnModifiersLeave(int, int)                                                   {}
func (NopHandler) OnAddModifiers(int, int, Flags)                                              {}
func (NopHandler) OnRemoveModifiers(int, int, Flags)                                           {}
func (NopHandler) OnCapturingGroupEnter(int, *string)                                          {}
func (NopHandler) OnCapturingGroupLeave(int, int, *string)                                     {}
func (NopHandler) OnQuantifier(int, int, float64, float64, bool)                               {}
func (NopHandler) OnLookaroundAssertionEnter(int, string, bool)                                {}
func (NopHandler) OnLookaroundAssertionLeave(int, int, string, bool)                           {}
func (NopHandler) OnEdgeAssertion(int, int, string)                                            {}
func (NopHandler) OnWordBoundaryAssertion(int, int, string, bool)                              {}
func (NopHandler) OnAnyCharacterSet(int, int, string)                                          {}
func (NopHandler) OnEscapeCharacterSet(int, int, string, bool)                                 {}
func (NopHandler) OnUnicodePropertyCharacterSet(int, int, string, string, *string, bool, bool) {}
func (NopHandler) OnCharacter(int, int, int)                                                   {}
func (NopHandler) OnBackreference(int, int, int, string, bool)                                 {}
func (NopHandler) OnCharacterClassEnter(int, bool, bool)                                       {}
func (NopHandler) OnCharacterClassLeave(int, int, bool)                                        {}
func (NopHandler) OnCharacterClassRange(int, int, int, int)                                    {}
func (NopHandler) OnClassIntersection(int, int)                                                {}
func (NopHandler) OnClassSubtraction(int, int)                                                 {}
func (NopHandler) OnClassStringDisjunctionEnter(int)                                           {}
func (NopHandler) OnClassStringDisjunctionLeave(int, int)                                      {}
func (NopHandler) OnStringAlternativeEnter(int, int)                                           {}
func (NopHandler) OnStringAlternativeLeave(int, int, int)                                      {}
