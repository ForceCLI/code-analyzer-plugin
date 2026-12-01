package css

// The matcher of CSSTree 3.6.9 (lib/lexer/match.js, MIT license). Only
// the outcome of a match is kept: whether it matched, the reason it
// stopped and the index of the longest match, which the errors use.

import (
	"regexp"
	"strings"
)

const iterationLimit = 150000

const (
	exitReasonMatch          = "Match"
	exitReasonMismatch       = "Mismatch"
	exitReasonIterationLimit = "Maximum iteration number exceeded (please fill an issue on https://github.com/csstree/csstree/issues)"
)

const (
	stackStub = iota
	stackToken
	stackOpenSyntax
	stackCloseSyntax
)

type matchItem struct {
	kind  int
	token *token
	prev  *matchItem
}

type syntaxItem struct {
	opts *typeRange
	prev *syntaxItem
}

type thenItem struct {
	nextState   *graphNode
	matchStack  *matchItem
	syntaxStack *syntaxItem
	prev        *thenItem
}

type elseItem struct {
	nextState   *graphNode
	matchStack  *matchItem
	syntaxStack *syntaxItem
	thenStack   *thenItem
	tokenIndex  int
	prev        *elseItem
}

type matchResult struct {
	tokens       []token
	reason       string
	matched      bool
	longestMatch int
}

func areStringsEqualCaseInsensitive(test, reference string) bool {
	t, r := toU16(test), toU16(reference)
	if len(t) != len(r) {
		return false
	}
	for i := range t {
		c := int(t[i])
		if c >= 0x41 && c <= 0x5A {
			c |= 32
		}
		if c != int(r[i]) {
			return false
		}
	}
	return true
}

func isContextEdgeDelim(t *token) bool {
	return t.kind == tDelim && t.value != "?"
}

func isCommaContextStart(t *token) bool {
	if t == nil {
		return true
	}
	return t.kind == tComma || t.kind == tFunction || t.kind == tLeftParenthesis ||
		t.kind == tLeftSquareBracket || t.kind == tLeftCurlyBracket || isContextEdgeDelim(t)
}

func isCommaContextEnd(t *token) bool {
	if t == nil {
		return true
	}
	return t.kind == tRightParenthesis || t.kind == tRightSquareBracket || t.kind == tRightCurlyBracket ||
		(t.kind == tDelim && t.value == "/")
}

var ieHackSuffix = regexp.MustCompile(`\\[09].*$`)

func dropIEHack(name string) string {
	if strings.Contains(name, `\`) {
		return ieHackSuffix.ReplaceAllString(name, "")
	}
	return name
}

func (l *lexer) internalMatch(tokens []token, state *graphNode) matchResult {
	var syntaxStack *syntaxItem
	var thenStack *thenItem
	var elseStack *elseItem
	// syntaxStash is nil when stashing is allowed and nothing is stashed;
	// stashDisabled is set when stashing is disabled.
	var syntaxStash *elseItem
	stashDisabled := false
	iterationCount := 0
	exitReason := ""
	var tok *token
	tokenIndex := -1
	longestMatch := 0
	matchStack := &matchItem{kind: stackStub}

	moveToNextToken := func() {
		for {
			tokenIndex++
			if tokenIndex < len(tokens) {
				tok = &tokens[tokenIndex]
			} else {
				tok = nil
			}
			if tok == nil || (tok.kind != tWhiteSpace && tok.kind != tComment) {
				break
			}
		}
	}
	getNextToken := func(offset int) *token {
		i := tokenIndex + offset
		if i < len(tokens) {
			return &tokens[i]
		}
		return nil
	}
	snapshot := func(nextState *graphNode, prev *elseItem) *elseItem {
		return &elseItem{nextState: nextState, matchStack: matchStack, syntaxStack: syntaxStack, thenStack: thenStack, tokenIndex: tokenIndex, prev: prev}
	}
	pushThenStack := func(nextState *graphNode) {
		thenStack = &thenItem{nextState: nextState, matchStack: matchStack, syntaxStack: syntaxStack, prev: thenStack}
	}
	pushElseStack := func(nextState *graphNode) {
		elseStack = snapshot(nextState, elseStack)
	}
	addTokenToMatch := func() {
		matchStack = &matchItem{kind: stackToken, token: tok, prev: matchStack}
		moveToNextToken()
		syntaxStash = nil
		stashDisabled = false
		if tokenIndex > longestMatch {
			longestMatch = tokenIndex
		}
	}
	openSyntax := func() {
		var opts *typeRange
		if state.syntax != nil && state.syntax.Opts != nil {
			opts = state.syntax.Opts
		} else if syntaxStack != nil {
			opts = syntaxStack.opts
		}
		syntaxStack = &syntaxItem{opts: opts, prev: syntaxStack}
		matchStack = &matchItem{kind: stackOpenSyntax, token: matchStack.token, prev: matchStack}
	}
	closeSyntax := func() {
		if matchStack.kind == stackOpenSyntax {
			matchStack = matchStack.prev
		} else {
			matchStack = &matchItem{kind: stackCloseSyntax, token: matchStack.token, prev: matchStack}
		}
		syntaxStack = syntaxStack.prev
	}

	moveToNextToken()

	for exitReason == "" {
		iterationCount++
		if iterationCount >= iterationLimit {
			break
		}
		switch state.Type {
		case "Match":
			if thenStack == nil {
				if tok != nil {
					if tokenIndex != len(tokens)-1 || (tok.value != `\0` && tok.value != `\9`) {
						state = mismatchState
						break
					}
				}
				exitReason = exitReasonMatch
				break
			}
			state = thenStack.nextState
			if state == disallowEmptyState {
				if thenStack.matchStack == matchStack {
					state = mismatchState
					break
				}
				state = matchState
			}
			for thenStack.syntaxStack != syntaxStack {
				closeSyntax()
			}
			thenStack = thenStack.prev
		case "Mismatch":
			if syntaxStash != nil && !stashDisabled {
				if elseStack == nil || tokenIndex > elseStack.tokenIndex {
					elseStack = syntaxStash
					syntaxStash = nil
					stashDisabled = true
				}
			} else if elseStack == nil {
				exitReason = exitReasonMismatch
				break
			}
			state = elseStack.nextState
			thenStack = elseStack.thenStack
			syntaxStack = elseStack.syntaxStack
			matchStack = elseStack.matchStack
			tokenIndex = elseStack.tokenIndex
			if tokenIndex < len(tokens) {
				tok = &tokens[tokenIndex]
			} else {
				tok = nil
			}
			elseStack = elseStack.prev
		case "MatchGraph":
			state = state.match
		case "If":
			if state.els != mismatchState {
				pushElseStack(state.els)
			}
			if state.then != matchState {
				pushThenStack(state.then)
			}
			state = state.match
		case "MatchOnce":
			state = &graphNode{Type: "MatchOnceBuffer", once: state}
		case "MatchOnceBuffer":
			terms := state.once.terms
			if state.index == len(terms) {
				if state.mask == 0 || state.once.all {
					state = mismatchState
					break
				}
				state = matchState
				break
			}
			if state.mask == (1<<len(terms))-1 {
				state = matchState
				break
			}
			for ; state.index < len(terms); state.index++ {
				matchFlag := 1 << state.index
				if state.mask&matchFlag == 0 {
					pushElseStack(state)
					pushThenStack(&graphNode{Type: "AddMatchOnce", once: state.once, mask: state.mask | matchFlag})
					next := terms[state.index]
					state.index++
					state = next
					break
				}
			}
		case "AddMatchOnce":
			state = &graphNode{Type: "MatchOnceBuffer", once: state.once, mask: state.mask}
		case "Enum":
			if tok != nil {
				name := dropIEHack(strings.ToLower(tok.value))
				if next, ok := state.enum[name]; ok {
					state = next
					break
				}
			}
			state = mismatchState
		case "Generic":
			var opts *typeRange
			if syntaxStack != nil {
				opts = syntaxStack.opts
			}
			lastTokenIndex := tokenIndex + state.fn(tok, getNextToken, opts)
			if lastTokenIndex > tokenIndex {
				for tokenIndex < lastTokenIndex {
					addTokenToMatch()
				}
				state = matchState
			} else {
				state = mismatchState
			}
		case "Type", "Property":
			var dict *descriptor
			if state.Type == "Type" {
				dict = l.types[state.name]
			} else {
				dict = l.properties[state.name]
			}
			if dict == nil {
				if state.Type == "Type" {
					panic(&lexerPanic{"Bad syntax reference: <" + state.name + ">"})
				}
				panic(&lexerPanic{"Bad syntax reference: <'" + state.name + "'>"})
			}
			if !stashDisabled && tok != nil && state.Type == "Type" {
				lowPriority := (state.name == "custom-ident" && tok.kind == tIdent) || (state.name == "length" && tok.value == "0")
				if lowPriority {
					if syntaxStash == nil {
						syntaxStash = snapshot(state, elseStack)
					}
					state = mismatchState
					break
				}
			}
			openSyntax()
			if ref := dict.getMatchRef(); ref != nil {
				state = ref
			} else {
				state = dict.getMatch()
			}
		case "Keyword":
			if tok != nil && areStringsEqualCaseInsensitive(dropIEHack(tok.value), state.name) {
				addTokenToMatch()
				state = matchState
				break
			}
			state = mismatchState
		case "AtKeyword", "Function":
			if tok != nil && areStringsEqualCaseInsensitive(tok.value, state.name) {
				addTokenToMatch()
				state = matchState
				break
			}
			state = mismatchState
		case "Token":
			if tok != nil && tok.value == state.value {
				addTokenToMatch()
				state = matchState
				break
			}
			state = mismatchState
		case "Comma":
			if tok != nil && tok.kind == tComma {
				if isCommaContextStart(matchStack.token) {
					state = mismatchState
				} else {
					addTokenToMatch()
					if isCommaContextEnd(tok) {
						state = mismatchState
					} else {
						state = matchState
					}
				}
			} else if isCommaContextStart(matchStack.token) || isCommaContextEnd(tok) {
				state = matchState
			} else {
				state = mismatchState
			}
		case "String":
			s := ""
			want := u16len(state.value)
			lastTokenIndex := tokenIndex
			for ; lastTokenIndex < len(tokens) && u16len(s) < want; lastTokenIndex++ {
				s += tokens[lastTokenIndex].value
			}
			if areStringsEqualCaseInsensitive(s, state.value) {
				for tokenIndex < lastTokenIndex {
					addTokenToMatch()
				}
				state = matchState
			} else {
				state = mismatchState
			}
		default:
			panic(&lexerPanic{"Unknown node type: " + state.Type})
		}
	}

	result := matchResult{tokens: tokens, longestMatch: longestMatch}
	switch exitReason {
	case "":
		result.reason = exitReasonIterationLimit
	case exitReasonMatch:
		result.reason = exitReason
		result.matched = true
	default:
		result.reason = exitReason
	}
	return result
}

// lexerPanic is an error CSSTree's matcher throws.
type lexerPanic struct{ message string }
