package css

// The match graph of CSSTree 3.6.9 (lib/lexer/match-graph.js, MIT
// license): a syntax definition as a graph of conditions that the matcher
// walks.

import "strings"

// graphNode is a node of a match graph. Type is one of MatchGraph, If,
// Match, Mismatch, DisallowEmpty, MatchOnce, Enum, Generic, Type,
// Property, Keyword, AtKeyword, Function, Token, String and Comma, or
// one of the states of the matcher, MatchOnceBuffer and AddMatchOnce.
type graphNode struct {
	Type string
	// If, and MatchGraph's match
	match, then, els *graphNode
	// MatchOnce
	terms []*graphNode
	all   bool
	// Enum
	enum map[string]*graphNode
	// Generic
	fn genericFunc
	// Type, Property, Keyword, AtKeyword and Function
	name string
	// Token and String
	value string
	// syntax is the syntax node of a Type, Property, Keyword, AtKeyword,
	// Function, Token, String or Comma node.
	syntax *syntaxNode
	// MatchOnceBuffer and AddMatchOnce
	once  *graphNode
	index int
	mask  int
}

var (
	matchState         = &graphNode{Type: "Match"}
	mismatchState      = &graphNode{Type: "Mismatch"}
	disallowEmptyState = &graphNode{Type: "DisallowEmpty"}
)

func createCondition(match, thenBranch, elseBranch *graphNode) *graphNode {
	if thenBranch == matchState && elseBranch == mismatchState {
		return match
	}
	if match == matchState && thenBranch == matchState && elseBranch == matchState {
		return match
	}
	if match.Type == "If" && match.els == mismatchState && thenBranch == matchState {
		thenBranch = match.then
		match = match.match
	}
	return &graphNode{Type: "If", match: match, then: thenBranch, els: elseBranch}
}

func isFunctionType(name string) bool {
	return len(name) > 2 && strings.HasSuffix(name, "()")
}

func isEnumCompatible(term *graphNode) bool {
	return term.Type == "Keyword" || term.Type == "AtKeyword" || term.Type == "Function" ||
		term.Type == "Type" && isFunctionType(term.name)
}

func groupSyntax(terms []*syntaxNode, combinator string) *syntaxNode {
	if combinator == "" {
		combinator = " "
	}
	return &syntaxNode{Type: "Group", Terms: terms, Combinator: combinator}
}

func replaceTypeInGraph(node *graphNode, replacements map[string]*graphNode, visited map[*graphNode]bool) *graphNode {
	if !visited[node] {
		visited[node] = true
		switch node.Type {
		case "If":
			node.match = replaceTypeInGraph(node.match, replacements, visited)
			node.then = replaceTypeInGraph(node.then, replacements, visited)
			node.els = replaceTypeInGraph(node.els, replacements, visited)
		case "Type":
			if r, ok := replacements[node.name]; ok {
				return r
			}
			return node
		}
	}
	return node
}

func without(terms []*graphNode, term *graphNode) []*graphNode {
	var result []*graphNode
	for _, t := range terms {
		if t != term {
			result = append(result, t)
		}
	}
	return result
}

func buildGroupMatchGraph(combinator string, terms []*graphNode, atLeastOneTermMatched bool) *graphNode {
	switch combinator {
	case " ":
		result := matchState
		for i := len(terms) - 1; i >= 0; i-- {
			result = createCondition(terms[i], result, mismatchState)
		}
		return result
	case "|":
		result := mismatchState
		var enum map[string]*graphNode
		for i := len(terms) - 1; i >= 0; i-- {
			term := terms[i]
			if isEnumCompatible(term) {
				if enum == nil && i > 0 && isEnumCompatible(terms[i-1]) {
					enum = map[string]*graphNode{}
					result = createCondition(&graphNode{Type: "Enum", enum: enum}, matchState, result)
				}
				if enum != nil {
					key := term.name
					if isFunctionType(key) {
						key = key[:len(key)-1]
					}
					key = strings.ToLower(key)
					if _, ok := enum[key]; !ok {
						enum[key] = term
						continue
					}
				}
			}
			enum = nil
			result = createCondition(term, matchState, result)
		}
		return result
	case "&&":
		if len(terms) > 5 {
			return &graphNode{Type: "MatchOnce", terms: terms, all: true}
		}
		result := mismatchState
		for i := len(terms) - 1; i >= 0; i-- {
			term := terms[i]
			thenClause := matchState
			if len(terms) > 1 {
				thenClause = buildGroupMatchGraph(combinator, without(terms, term), false)
			}
			result = createCondition(term, thenClause, result)
		}
		return result
	case "||":
		if len(terms) > 5 {
			return &graphNode{Type: "MatchOnce", terms: terms, all: false}
		}
		result := mismatchState
		if atLeastOneTermMatched {
			result = matchState
		}
		for i := len(terms) - 1; i >= 0; i-- {
			term := terms[i]
			thenClause := matchState
			if len(terms) > 1 {
				thenClause = buildGroupMatchGraph(combinator, without(terms, term), true)
			}
			result = createCondition(term, thenClause, result)
		}
		return result
	}
	return nil
}

func buildMultiplierMatchGraph(node *syntaxNode) *graphNode {
	result := matchState
	matchTerm := buildMatchGraphInternal(node.Term)
	if node.Max == 0 {
		matchTerm = createCondition(matchTerm, disallowEmptyState, mismatchState)
		result = createCondition(matchTerm, nil, mismatchState)
		result.then = createCondition(matchState, matchState, result)
		if node.Comma {
			result.then.els = createCondition(&graphNode{Type: "Comma", syntax: node}, result, mismatchState)
		}
	} else {
		min := node.Min
		if min == 0 {
			min = 1
		}
		for i := min; i <= node.Max; i++ {
			if node.Comma && result != matchState {
				result = createCondition(&graphNode{Type: "Comma", syntax: node}, result, mismatchState)
			}
			result = createCondition(matchTerm, createCondition(matchState, matchState, result), mismatchState)
		}
	}
	if node.Min == 0 {
		result = createCondition(matchState, matchState, result)
	} else {
		for i := 0; i < node.Min-1; i++ {
			if node.Comma && result != matchState {
				result = createCondition(&graphNode{Type: "Comma", syntax: node}, result, mismatchState)
			}
			result = createCondition(matchTerm, result, mismatchState)
		}
	}
	return result
}

func buildMatchGraphInternal(node *syntaxNode) *graphNode {
	switch node.Type {
	case "Group":
		terms := make([]*graphNode, len(node.Terms))
		for i, t := range node.Terms {
			terms[i] = buildMatchGraphInternal(t)
		}
		result := buildGroupMatchGraph(node.Combinator, terms, false)
		if node.DisallowEmpty {
			result = createCondition(result, disallowEmptyState, mismatchState)
		}
		return result
	case "Multiplier":
		return buildMultiplierMatchGraph(node)
	case "Boolean":
		term := buildMatchGraphInternal(node.Term)
		booleanGroupType := func() *syntaxNode { return &syntaxNode{Type: "Type", Name: "!boolean-group"} }
		repeated := func(keyword string) *syntaxNode {
			return &syntaxNode{Type: "Multiplier", Min: 0, Max: 0, Term: groupSyntax([]*syntaxNode{
				{Type: "Keyword", Name: keyword},
				booleanGroupType(),
			}, " ")}
		}
		matchNode := buildMatchGraphInternal(groupSyntax([]*syntaxNode{
			groupSyntax([]*syntaxNode{{Type: "Keyword", Name: "not"}, booleanGroupType()}, " "),
			groupSyntax([]*syntaxNode{
				booleanGroupType(),
				groupSyntax([]*syntaxNode{repeated("and"), repeated("or")}, "|"),
			}, " "),
		}, "|"))
		booleanGroup := buildMatchGraphInternal(groupSyntax([]*syntaxNode{
			{Type: "Type", Name: "!term"},
			groupSyntax([]*syntaxNode{
				{Type: "Token", Value: "("},
				{Type: "Type", Name: "!self"},
				{Type: "Token", Value: ")"},
			}, " "),
			{Type: "Type", Name: "general-enclosed"},
		}, "|"))
		replaceTypeInGraph(booleanGroup, map[string]*graphNode{"!term": term, "!self": matchNode}, map[*graphNode]bool{})
		replaceTypeInGraph(matchNode, map[string]*graphNode{"!boolean-group": booleanGroup}, map[*graphNode]bool{})
		return matchNode
	case "Type", "Property":
		return &graphNode{Type: node.Type, name: node.Name, syntax: node}
	case "Keyword":
		return &graphNode{Type: node.Type, name: strings.ToLower(node.Name), syntax: node}
	case "AtKeyword":
		return &graphNode{Type: node.Type, name: "@" + strings.ToLower(node.Name), syntax: node}
	case "Function":
		return &graphNode{Type: node.Type, name: strings.ToLower(node.Name) + "(", syntax: node}
	case "String":
		value := toU16(node.Value)
		if len(value) == 3 {
			return &graphNode{Type: "Token", value: value[1:2].String(), syntax: node}
		}
		return &graphNode{Type: node.Type, value: strings.ReplaceAll(value[1:len(value)-1].String(), `\'`, `'`), syntax: node}
	case "Token":
		return &graphNode{Type: node.Type, value: node.Value, syntax: node}
	case "Comma":
		return &graphNode{Type: node.Type, syntax: node}
	}
	panic("css: unknown syntax node type " + node.Type)
}

// buildMatchGraph returns the MatchGraph node of a syntax.
func buildMatchGraph(syntax *syntaxNode) *graphNode {
	return &graphNode{Type: "MatchGraph", match: buildMatchGraphInternal(syntax)}
}

func genericMatchGraph(fn genericFunc) *graphNode {
	return &graphNode{Type: "MatchGraph", match: &graphNode{Type: "Generic", fn: fn}}
}
