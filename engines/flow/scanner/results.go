package scanner

import (
	"bytes"
	"encoding/json"
	"strconv"
)

// Version is the Flow Scanner version reported in results.
const Version = "0.9.9"

// Preset is the set of queries that ran.
type Preset struct {
	Name    string
	Queries map[string]QueryDescription
}

// ResultsProcessor stores the de-duplicated results of a scan.
type ResultsProcessor struct {
	preset  *Preset
	stored  []QueryResult
	seen    map[string]bool
	in      *Interner
	counter int

	ResultID       string
	ServiceVersion string
	ReportLabel    string
	ScanStart      string
	ScanEnd        string
}

func newResultsProcessor(preset *Preset, in *Interner) *ResultsProcessor {
	return &ResultsProcessor{preset: preset, seen: map[string]bool{}, in: in}
}

// addResults validates results and stores the ones not already stored.
// Upstream stores list(set(...)), so its order changes from run to run;
// this keeps the order in which results were first found.
func (r *ResultsProcessor) addResults(results []QueryResult) {
	for _, qr := range results {
		if qr.QueryID == "" {
			logCritical("flow_scanner.flow_result", "ERROR: received a query result without a query")
			continue
		}
		if qr.Statement == nil && qr.ElemCode == None && !qr.HasPaths {
			logCritical("flow_scanner.flow_result", "ERROR: received a query result without an influence statement, query code, or paths")
			continue
		}
		k := qr.key(r.in)
		if r.seen[k] {
			continue
		}
		r.seen[k] = true
		r.stored = append(r.stored, qr)
	}
}

// FlowNode is one statement of a flow based result, as
// InfluenceStatementEncoder writes it.  Nil pointers are JSON null.
type FlowNode struct {
	InfluencedVar *string
	InfluencerVar *string
	ElementName   *string
	Comment       *string
	LineNo        int
	SourceText    *string
	// FlowPath is the statement's source_path.
	FlowPath *string
}

// RuleResult is one entry of the results of a query.  Nil pointers are
// JSON null; Flow is nil for a single element result.
type RuleResult struct {
	QueryID     string
	QueryName   string
	Severity    string
	Description string
	Counter     int
	ElemName    *string
	Field       *string
	ElemCode    *string
	ElemLineNo  *int
	Filename    *string
	FlowType    string
	Flow        []FlowNode
}

// JobResult is the JSON report of a scan.
type JobResult struct {
	Preset         string
	HelpURL        *string
	ResultID       string
	ServiceVersion string
	ReportLabel    string
	ScanStart      string
	ScanEnd        string
	// QueryIDs lists the keys of Results in order.
	QueryIDs []string
	Results  map[string][]RuleResult
}

func optStr(s string) *string {
	if s == None {
		return nil
	}
	return &s
}

func cleanOpt(s string) *string {
	if s == None {
		return nil
	}
	c := CleanString(s)
	return &c
}

func flowNode(s *Statement) FlowNode {
	return FlowNode{
		InfluencedVar: cleanOpt(s.InfluencedVar),
		InfluencerVar: cleanOpt(s.InfluencerVar),
		ElementName:   cleanOpt(s.ElementName),
		Comment:       cleanOpt(s.Comment),
		LineNo:        s.LineNo,
		SourceText:    cleanOpt(s.SourceText),
		FlowPath:      cleanOpt(s.SourcePath),
	}
}

// genResultDict groups the stored results by query, as gen_result_dict.
// It panics where upstream's asserts fail.
func (r *ResultsProcessor) genResultDict() ([]string, map[string][]RuleResult) {
	var order []string
	accum := map[string][]RuleResult{}
	for i := range r.stored {
		qr := &r.stored[i]
		desc, ok := r.preset.Queries[qr.QueryID]
		if !ok {
			panic(&ScanError{Msg: "No query with id " + qr.QueryID + " is in the preset provided"})
		}
		end := qr.Statement
		srcCode := qr.ElemCode
		var srcLine *int
		if qr.HasLine {
			l := qr.ElemLine
			srcLine = &l
		}
		fileName := qr.Filename
		elemName := qr.ElemName
		fieldEnd := None
		if end != nil {
			srcCode = CleanString(end.SourceText)
			elemName = end.ElementName
			fieldEnd = end.InfluencedVar
			l := end.LineNo
			srcLine = &l
			fileName = end.FlowPath
		}
		if _, ok := accum[qr.QueryID]; !ok {
			order = append(order, qr.QueryID)
			accum[qr.QueryID] = []RuleResult{}
		}
		field := elemName
		if truthy(fieldEnd) {
			field = fieldEnd
		}
		base := RuleResult{
			QueryID:     desc.QueryID,
			QueryName:   desc.QueryName,
			Severity:    desc.Severity.String(),
			Description: desc.QueryDescription,
			Counter:     r.counter,
			ElemName:    optStr(elemName),
			Field:       optStr(field),
			ElemCode:    optStr(srcCode),
			ElemLineNo:  srcLine,
			Filename:    optStr(fileName),
			FlowType:    qr.FlowType.Name(),
		}
		var statements [][]*Statement
		if !qr.HasPaths || len(qr.Paths) == 0 {
			if end == nil {
				assertf(qr.ElemName != None && qr.ElemCode != None && qr.HasLine && qr.Filename != None,
					"lexical result without element data")
				accum[qr.QueryID] = append(accum[qr.QueryID], base)
				r.counter++
				continue
			}
			statements = [][]*Statement{{end}}
		} else {
			for _, p := range qr.Paths {
				var pruned []*Statement
				for _, s := range p.History {
					if s.SourceText != "[builtin]" {
						pruned = append(pruned, s)
					}
				}
				if end != nil {
					pruned = append(pruned, end)
				}
				statements = append(statements, pruned)
			}
		}
		for _, stmts := range statements {
			rr := base
			rr.Counter = r.counter
			rr.Flow = make([]FlowNode, len(stmts))
			for j, s := range stmts {
				rr.Flow[j] = flowNode(s)
			}
			accum[qr.QueryID] = append(accum[qr.QueryID], rr)
		}
		r.counter++
	}
	return order, accum
}

// jobResult builds the JSON report.
func (r *ResultsProcessor) jobResult() (job *JobResult, err error) {
	defer recoverScanError(&err)
	order, results := r.genResultDict()
	return &JobResult{
		Preset:         r.preset.Name,
		ResultID:       r.ResultID,
		ServiceVersion: r.ServiceVersion,
		ReportLabel:    r.ReportLabel,
		ScanStart:      r.ScanStart,
		ScanEnd:        r.ScanEnd,
		QueryIDs:       order,
		Results:        results,
	}, nil
}

type jsonWriter struct {
	b bytes.Buffer
}

func (w *jsonWriter) str(s string) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	w.b.Write(bytes.TrimRight(buf.Bytes(), "\n"))
}

func (w *jsonWriter) optStr(s *string) {
	if s == nil {
		w.b.WriteString("null")
		return
	}
	w.str(*s)
}

func (w *jsonWriter) key(k string, first bool) {
	if !first {
		w.b.WriteByte(',')
	}
	w.str(k)
	w.b.WriteByte(':')
}

// MarshalJSON writes the report with the keys in upstream's order.
func (j *JobResult) MarshalJSON() ([]byte, error) {
	w := &jsonWriter{}
	w.b.WriteByte('{')
	w.key("preset", true)
	w.str(j.Preset)
	w.key("help_url", false)
	w.optStr(j.HelpURL)
	w.key("result_id", false)
	w.str(j.ResultID)
	w.key("service_version", false)
	w.str(j.ServiceVersion)
	w.key("flow_scanner_version", false)
	w.str(Version)
	w.key("report_label", false)
	w.str(j.ReportLabel)
	w.key("email", false)
	w.b.WriteString("null")
	w.key("scan_start", false)
	w.str(j.ScanStart)
	w.key("scan_end", false)
	w.str(j.ScanEnd)
	w.key("results", false)
	w.b.WriteByte('{')
	for i, id := range j.QueryIDs {
		w.key(id, i == 0)
		w.b.WriteByte('[')
		for k, rr := range j.Results[id] {
			if k > 0 {
				w.b.WriteByte(',')
			}
			rr.write(w)
		}
		w.b.WriteByte(']')
	}
	w.b.WriteString("}}")
	return w.b.Bytes(), nil
}

func (rr RuleResult) write(w *jsonWriter) {
	w.b.WriteByte('{')
	w.key("query_id", true)
	w.str(rr.QueryID)
	w.key("query_name", false)
	w.str(rr.QueryName)
	w.key("severity", false)
	w.str(rr.Severity)
	w.key("description", false)
	w.str(rr.Description)
	w.key("counter", false)
	w.b.WriteString(strconv.Itoa(rr.Counter))
	w.key("elem_name", false)
	w.optStr(rr.ElemName)
	w.key("field", false)
	w.optStr(rr.Field)
	w.key("elem_code", false)
	w.optStr(rr.ElemCode)
	w.key("elem_line_no", false)
	if rr.ElemLineNo == nil {
		w.b.WriteString("null")
	} else {
		w.b.WriteString(strconv.Itoa(*rr.ElemLineNo))
	}
	w.key("filename", false)
	w.optStr(rr.Filename)
	w.key("flow_type", false)
	w.str(rr.FlowType)
	w.key("flow", false)
	if rr.Flow == nil {
		w.b.WriteString("null")
	} else {
		w.b.WriteByte('[')
		for i, n := range rr.Flow {
			if i > 0 {
				w.b.WriteByte(',')
			}
			w.b.WriteByte('{')
			w.key("influenced_var", true)
			w.optStr(n.InfluencedVar)
			w.key("influencer_var", false)
			w.optStr(n.InfluencerVar)
			w.key("element_name", false)
			w.optStr(n.ElementName)
			w.key("comment", false)
			w.optStr(n.Comment)
			w.key("line_no", false)
			w.b.WriteString(strconv.Itoa(n.LineNo))
			w.key("source_text", false)
			w.optStr(n.SourceText)
			w.key("flow_path", false)
			w.optStr(n.FlowPath)
			w.b.WriteByte('}')
		}
		w.b.WriteByte(']')
	}
	w.b.WriteByte('}')
}
