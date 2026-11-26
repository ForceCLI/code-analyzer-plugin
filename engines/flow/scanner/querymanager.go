package scanner

import (
	"fmt"
	"runtime/debug"
	"strings"
)

// Query is a query instance.  Instances keep state while one top-level flow
// and its subflows are scanned and are rebuilt for the next flow.
type Query interface {
	Description() QueryDescription
	WhenToRun() []QueryAction
}

// StateQuery runs on flow entry or on each element.
type StateQuery interface {
	Query
	Execute(state *BranchState, crawler *Crawler) []QueryResult
}

// LexicalQuery runs on the parsed flow.
type LexicalQuery interface {
	Query
	ExecuteLexical(parser *Parser, crawler *Crawler) []QueryResult
}

// queryModule says which upstream module defines a query; queries run in
// module order: default_query, then optional_query.
type queryModule int

const (
	moduleDefault queryModule = iota
	moduleOptional
)

type queryInfo struct {
	module      queryModule
	name        string
	newInstance func() Query
}

// registry lists the built-in queries in the order of the QUERIES
// dictionaries of the two modules.
var registry = []queryInfo{
	{moduleDefault, "PreventPassingUserDataIntoElementWithoutSharing", func() Query { return &preventPassingUserData{withSharing: false} }},
	{moduleDefault, "PreventPassingUserDataIntoElementWithSharing", func() Query { return &preventPassingUserData{withSharing: true} }},
	{moduleOptional, "DbInLoop", func() Query { return &dbInLoop{} }},
	{moduleOptional, "HardcodedId", func() Query { return &hardcodedID{} }},
	{moduleOptional, "MissingFaultHandler", func() Query { return &missingFaultHandler{} }},
	{moduleOptional, "SameRecordUpdate", func() Query { return newSameRecordUpdate() }},
	{moduleOptional, "TriggerEntryCriteria", func() Query { return &triggerEntryCriteria{} }},
	{moduleOptional, "DefaultCopy", func() Query { return &defaultCopy{} }},
	{moduleOptional, "UnusedResource", func() Query { return &unusedResource{} }},
	{moduleOptional, "UnreachableElement", func() Query { return &unreachableElement{} }},
	{moduleOptional, "MissingNextValueConnector", func() Query { return &missingNextValueConnector{} }},
	{moduleOptional, "CyclicSubflow", func() Query { return &cyclicSubflow{} }},
	{moduleOptional, "TriggerWaitEvent", func() Query { return newTriggerWaitEvent() }},
	{moduleOptional, "TriggerCallout", func() Query { return newTriggerCallout() }},
	{moduleOptional, "MissingDescription", func() Query { return &missingDescription{} }},
}

// QueryIDs returns the IDs of the built-in queries, default_query first.
func QueryIDs() []string {
	out := make([]string, len(registry))
	for i, q := range registry {
		out[i] = q.name
	}
	return out
}

// QueryManager runs the requested queries and stores their results.
type QueryManager struct {
	requestedIDs []string
	preset       string
	queries      map[string]Query
	action2      map[QueryAction][]Query
	results      *ResultsProcessor
	parser       *Parser
}

func buildQueryManager(p *Parser, requested []string, hasRequested bool) *QueryManager {
	qm := &QueryManager{parser: p}
	if hasRequested {
		qm.requestedIDs = requested
	} else {
		qm.preset = "default"
		qm.requestedIDs = []string{"PreventPassingUserDataIntoElementWithoutSharing",
			"PreventPassingUserDataIntoElementWithSharing", "DbInLoop", "HardcodedId", "SameRecordUpdate",
			"TriggerEntryCriteria", "UnusedResource", "UnreachableElement", "MissingNextValueConnector",
			"TriggerWaitEvent", "TriggerCallout"}
	}
	qm.buildQueryMaps()
	return qm
}

// buildQueryMaps instantiates the requested queries, module by module.
func (qm *QueryManager) buildQueryMaps() {
	qm.queries = map[string]Query{}
	qm.action2 = map[QueryAction][]Query{}
	if len(qm.requestedIDs) == 0 {
		return
	}
	for _, module := range []queryModule{moduleDefault, moduleOptional} {
		for _, id := range qm.requestedIDs {
			for _, info := range registry {
				if info.module != module || info.name != id {
					continue
				}
				q := info.newInstance()
				qm.queries[id] = q
				for _, action := range q.WhenToRun() {
					qm.action2[action] = append(qm.action2[action], q)
				}
			}
		}
	}
}

// effectivePreset returns the descriptions of the queries that run.
func (qm *QueryManager) effectivePreset() *Preset {
	p := &Preset{Name: qm.preset, Queries: map[string]QueryDescription{}}
	if p.Name == "" {
		p.Name = "custom"
	}
	for id, q := range qm.queries {
		p.Queries[id] = q.Description()
	}
	return p
}

// guard runs f, logging a panic as upstream logs an exception caught
// around each query.
func guard(what string, f func()) {
	defer func() {
		if r := recover(); r != nil {
			logCritical("flow_scanner.query_manager", "%s %v\n%s", what, r, debug.Stack())
		}
	}()
	f()
}

func (qm *QueryManager) lexicalQuery(p *Parser, c *Crawler) {
	for _, q := range qm.action2[ActionLexical] {
		lq, ok := q.(LexicalQuery)
		if !ok {
			continue
		}
		guard("error executing lexical query in flow "+p.flowPath, func() {
			if res := lq.ExecuteLexical(p, c); res != nil {
				qm.results.addResults(res)
			}
		})
	}
}

// staticAccept reports an issue found during scanning to a query, when
// the query was requested.
func (qm *QueryManager) staticAccept(queryID string, current *Frame) {
	if _, ok := qm.queries[queryID]; !ok || queryID != "CyclicSubflow" {
		return
	}
	guard("error processing lexical accept", func() {
		if res := cyclicSubflowAccept(current); res != nil {
			qm.results.addResults(res)
		}
		logInfo("flow_scanner.query_manager", "The query id %s is not recognized as a requested lexical query id", queryID)
	})
}

func (qm *QueryManager) query(action QueryAction, s *BranchState, c *Crawler) {
	if action == ActionProcessElem && s.CurrentElem() == nil {
		return
	}
	qm.runQueries(action, s, c)
}

func (qm *QueryManager) finalQuery() {
	qm.runQueries(ActionScanExit, nil, nil)
	qm.buildQueryMaps()
}

func (qm *QueryManager) runQueries(action QueryAction, s *BranchState, c *Crawler) {
	for _, q := range qm.action2[action] {
		sq, ok := q.(StateQuery)
		if !ok {
			continue
		}
		guard(fmt.Sprintf("error executing query in flow %s\n", stateFile(s)), func() {
			if res := sq.Execute(s, c); res != nil {
				qm.results.addResults(res)
			}
		})
	}
}

func stateFile(s *BranchState) string {
	if s == nil {
		return ""
	}
	return s.parser.flowPath
}

// kebabToCamelCase converts snake_case query names as the command line
// does.
func kebabToCamelCase(msg string) string {
	if !strings.Contains(msg, "_") {
		return msg
	}
	msg = strings.NewReplacer("_", " ", "-", " ").Replace(msg)
	return strings.ReplaceAll(pyTitle(msg), " ", "")
}

// pyTitle is str.title for ASCII letters: the first letter of each run of
// letters is upper case and the rest lower case.
func pyTitle(s string) string {
	var b strings.Builder
	prevLetter := false
	for _, r := range s {
		isLetter := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
		switch {
		case isLetter && !prevLetter:
			b.WriteString(strings.ToUpper(string(r)))
		case isLetter:
			b.WriteString(strings.ToLower(string(r)))
		default:
			b.WriteRune(r)
		}
		prevLetter = isLetter
	}
	return b.String()
}

// ValidateQueries checks query names without regard to case and returns
// their canonical names, as get_validated_queries.
func ValidateQueries(names []string) ([]string, error) {
	var cleaned []string
	for _, n := range names {
		if strings.TrimSpace(n) != "" {
			cleaned = append(cleaned, kebabToCamelCase(n))
		}
	}
	ids := QueryIDs()
	var found, missed, duplicates []string
	for _, tkn := range cleaned {
		match := ""
		for _, id := range ids {
			if strings.EqualFold(id, tkn) && strings.ToLower(id) == strings.ToLower(tkn) {
				match = id
				break
			}
		}
		if match == "" {
			missed = append(missed, tkn)
			continue
		}
		if contains(found, match) {
			duplicates = append(duplicates, match)
		} else {
			found = append(found, match)
		}
	}
	for _, issue := range []struct {
		name string
		list []string
	}{{"Duplicate", duplicates}, {"Unrecognized", missed}} {
		switch {
		case len(issue.list) == 1:
			return nil, fmt.Errorf("%s query requested: %s", issue.name, issue.list[0])
		case len(issue.list) > 1:
			return nil, fmt.Errorf("%s queries requested: %s", issue.name, strings.Join(issue.list, ","))
		}
	}
	if found == nil {
		found = []string{}
	}
	return found, nil
}
