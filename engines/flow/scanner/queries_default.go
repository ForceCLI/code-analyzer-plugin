package scanner

// DefaultHelpURL is DEFAULT_HELP_URL of flow_result.py.
const DefaultHelpURL = "https://security.secure.force.com/security/tools/forcecom/scannerhelp"

// preventPassingUserData is PreventPassingUserDataIntoElementWithoutSharing
// (withSharing false) and PreventPassingUserDataIntoElementWithSharing.
type preventPassingUserData struct {
	withSharing bool
}

func (q *preventPassingUserData) id() string {
	if q.withSharing {
		return "PreventPassingUserDataIntoElementWithSharing"
	}
	return "PreventPassingUserDataIntoElementWithoutSharing"
}

func (q *preventPassingUserData) Description() QueryDescription {
	if q.withSharing {
		return QueryDescription{
			QueryID:   q.id(),
			QueryName: "User Data DML in System Mode With Sharing",
			QueryDescription: "User controlled data is sent to a DB Element (RecordLookups, RecordCreates, RecordUpdates, RecordDeletes) " +
				"in System context with sharing. This can result in privilege escalation if the user does " +
				"not have permission to access the underlying record.",
			QueryVersion: "1.0",
			Severity:     SeverityModerate,
			HelpURL:      DefaultHelpURL,
			IsSecurity:   true,
		}
	}
	return QueryDescription{
		QueryID:   q.id(),
		QueryName: "User Data DML in System Mode Without Sharing",
		QueryDescription: "User controlled data is sent to a DB Element (RecordLookups, RecordCreates, RecordUpdates, RecordDeletes) " +
			"in System context without sharing. This can result in privilege escalation if the user does " +
			"not have permission to access the underlying record.",
		QueryVersion: "1.0",
		Severity:     SeverityHigh,
		HelpURL:      DefaultHelpURL,
		IsSecurity:   true,
	}
}

func (q *preventPassingUserData) WhenToRun() []QueryAction { return []QueryAction{ActionProcessElem} }

func (q *preventPassingUserData) Execute(s *BranchState, _ *Crawler) []QueryResult {
	if s == nil {
		return nil
	}
	want := RunModeSystemModeWithoutSharing
	if q.withSharing {
		want = RunModeSystemModeWithSharing
	}
	if s.Parser().EffectiveRunMode() != want {
		return nil
	}
	return processElement(q.id(), s.CurrentElem(), s)
}

// processElement looks for flows from user controlled sources into the
// filters, input assignments and input reference of a database element.
func processElement(queryID string, e *Element, s *BranchState) []QueryResult {
	tag := GetTag(e)
	p := s.Parser()
	sources := p.GetTaintedInputs()
	if !contains([]string{"recordUpdates", "recordLookups", "recordCreates", "recordDeletes"}, tag) {
		return nil
	}
	filters := GetFieldOpValuesFromElem(e, "filters")
	inputs := GetFieldOpValuesFromElem(e, "inputAssignments")
	if bulk := GetByTag(e, "inputReference"); len(bulk) == 1 {
		entry := fieldOpValue{s.CurrentElemName(), None, textOf(bulk[0])}
		if tag == "recordLookups" || tag == "recordDeletes" {
			filters = append(filters, entry)
		} else {
			inputs = append(inputs, entry)
		}
	}
	return processInfluencers(queryID, sources, s, e, append(filters, inputs...), tag, p)
}

func processInfluencers(queryID string, sources *varSet, s *BranchState, e *Element, influencers []fieldOpValue, tag string, p *Parser) []QueryResult {
	var out []QueryResult
	flowPath := p.FlowPath()
	runMode := p.EffectiveRunMode()
	flowType := p.GetFlowType()
	for _, x := range influencers {
		tainted := s.getFlowsFromSources(x.influencer, sources, None)
		if tainted.len() == 0 {
			continue
		}
		stmt := Statement{
			InfluencedVar: x.field,
			InfluencerVar: x.influencer,
			ElementName:   GetName(e),
			Comment:       "flow into " + tag + " via influence over " + pyStr(x.field) + " in run mode " + runMode.Name(),
			LineNo:        e.Line,
			SourceText:    GetElemString(e),
			FlowPath:      flowPath,
			SourcePath:    flowPath,
		}
		r := newResult(queryID, flowType)
		r.Statement = &stmt
		r.Paths = tainted.items
		r.HasPaths = true
		out = append(out, r)
	}
	return out
}
