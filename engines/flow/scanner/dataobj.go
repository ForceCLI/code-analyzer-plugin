package scanner

import (
	"encoding/binary"
	"sort"
	"strconv"
	"strings"
)

// None stands for Python's None in string fields that may hold None.  It
// cannot occur in XML text, which may not contain NUL.
const None = "\x00None"

// pyStr formats a string field as a Python f-string formats it.
func pyStr(s string) string {
	if s == None {
		return "None"
	}
	return s
}

// truthy reports whether a string field is truthy in Python.
func truthy(s string) bool {
	return s != None && s != ""
}

// Statement is an InfluenceStatement: one variable influencing another.
// Statements compare by value.
type Statement struct {
	InfluencedVar string
	// InfluencerVar may be None.
	InfluencerVar string
	// ElementName may be None.
	ElementName string
	Comment     string
	FlowPath    string
	LineNo      int
	SourceText  string
	SourcePath  string
}

// VariableType is type information of a variable.  Empty strings stand for
// None in ObjectName, FieldName and MatchOverride: ElementTree never
// returns empty text, so those fields are never the empty string upstream.
type VariableType struct {
	Tag           string
	DataType      DataType
	Reference     ReferenceType
	IsCollection  OptBool
	IsOptional    OptBool
	ObjectName    string
	FieldName     string
	IsInput       OptBool
	IsOutput      OptBool
	MatchOverride string
}

func orBool(dest, src OptBool) OptBool {
	if dest == BoolTrue {
		return dest
	}
	return src
}

func orString(dest, src string) string {
	if dest != "" {
		return dest
	}
	return src
}

// propagate fills the unset fields of dest from src, using Python's "or"
// on each field as util.propagate does.
func propagate(src, dest VariableType) VariableType {
	out := VariableType{
		Tag:           orString(dest.Tag, src.Tag),
		DataType:      dest.DataType,
		Reference:     dest.Reference,
		IsCollection:  orBool(dest.IsCollection, src.IsCollection),
		IsOptional:    orBool(dest.IsOptional, src.IsOptional),
		ObjectName:    orString(dest.ObjectName, src.ObjectName),
		FieldName:     orString(dest.FieldName, src.FieldName),
		IsInput:       orBool(dest.IsInput, src.IsInput),
		IsOutput:      orBool(dest.IsOutput, src.IsOutput),
		MatchOverride: orString(dest.MatchOverride, src.MatchOverride),
	}
	if out.DataType == DataTypeNone {
		out.DataType = src.DataType
	}
	if out.Reference == ReferenceNone {
		out.Reference = src.Reference
	}
	return out
}

// Path is an InfluencePath.  Paths are interned by an Interner, so two
// paths with equal fields are the same pointer and paths can be compared
// with ==.
type Path struct {
	History []*Statement
	// InfluencedName and InfluencerName are the parent names.
	InfluencedName string
	// InfluencedProp and InfluencerProp may be None.
	InfluencedProp string
	InfluencerName string
	InfluencerProp string
	InfluencedFile string
	InfluencerFile string
	// Type is the influenced type info when HasType is set.
	Type    VariableType
	HasType bool

	id int
	in *Interner
}

type pathKey struct {
	history        string
	influencedName string
	influencedProp string
	influencerName string
	influencerProp string
	influencedFile string
	influencerFile string
	typ            VariableType
	hasType        bool
}

// Interner gives equal statements and paths one identity for a scan.
type Interner struct {
	stmts   map[Statement]*Statement
	stmtIDs map[*Statement]int
	paths   map[pathKey]*Path
}

// NewInterner returns an empty interner.
func NewInterner() *Interner {
	return &Interner{
		stmts:   map[Statement]*Statement{},
		stmtIDs: map[*Statement]int{},
		paths:   map[pathKey]*Path{},
	}
}

// Stmt returns the canonical statement equal to s.
func (in *Interner) Stmt(s Statement) *Statement {
	if p, ok := in.stmts[s]; ok {
		return p
	}
	p := &s
	in.stmts[s] = p
	in.stmtIDs[p] = len(in.stmtIDs)
	return p
}

func (in *Interner) historyKey(history []*Statement) string {
	buf := make([]byte, 0, len(history)*3)
	for _, s := range history {
		buf = binary.AppendUvarint(buf, uint64(in.stmtIDs[s]))
	}
	return string(buf)
}

// PathOf returns the canonical path with these fields.  The statements of
// history must come from Stmt.
func (in *Interner) PathOf(p Path) *Path {
	key := pathKey{
		history:        in.historyKey(p.History),
		influencedName: p.InfluencedName,
		influencedProp: p.InfluencedProp,
		influencerName: p.InfluencerName,
		influencerProp: p.InfluencerProp,
		influencedFile: p.InfluencedFile,
		influencerFile: p.InfluencerFile,
		typ:            p.Type,
		hasType:        p.HasType,
	}
	if existing, ok := in.paths[key]; ok {
		return existing
	}
	c := p
	c.History = append([]*Statement(nil), p.History...)
	c.id = len(in.paths)
	c.in = in
	in.paths[key] = &c
	return &c
}

// newPath interns a path built from statement values.
func (in *Interner) newPath(history []Statement, p Path) *Path {
	p.History = make([]*Statement, len(history))
	for i, s := range history {
		p.History[i] = in.Stmt(s)
	}
	return in.PathOf(p)
}

// combine builds the path in which start's influencer influences end's
// influenced, as InfluencePath.combine.
func combine(start, end *Path, crossFlow bool, typeOverride *VariableType) (*Path, error) {
	if !crossFlow {
		if start.InfluencedName != end.InfluencerName {
			return nil, &ScanError{Msg: "Attempting to append an incompatible dataflow.statement influencer: " +
				end.InfluencerName + " does not match " + start.InfluencedName}
		}
		if start.InfluencedFile != end.InfluencerFile {
			return nil, &ScanError{Msg: "This method cannot be used to combine paths from different flows."}
		}
	}
	history := make([]*Statement, 0, len(start.History)+len(end.History))
	history = append(history, start.History...)
	history = append(history, end.History...)
	p := Path{
		History:        history,
		InfluencerName: start.InfluencerName,
		InfluencedName: end.InfluencedName,
		InfluencerFile: start.InfluencerFile,
		InfluencedFile: end.InfluencedFile,
		Type:           end.Type,
		HasType:        end.HasType,
		InfluencedProp: end.InfluencedProp,
		InfluencerProp: start.InfluencerProp,
	}
	if typeOverride != nil {
		p.Type = *typeOverride
		p.HasType = true
	}
	return start.in.PathOf(p), nil
}

// mustCombine is combine for callers whose paths always match; a mismatch
// becomes a panic that the flow-level recovery reports as an error, as the
// uncaught ValueError does upstream.
func mustCombine(start, end *Path, crossFlow bool) *Path {
	p, err := combine(start, end, crossFlow, nil)
	if err != nil {
		panic(err)
	}
	return p
}

// restrict sets both properties of a path to prop, as flows._restrict.
func restrict(p *Path, prop string) *Path {
	if prop == None {
		return p
	}
	c := *p
	c.InfluencerProp = prop
	c.InfluencedProp = prop
	return p.in.PathOf(c)
}

// QueryDescription describes a query for reports.
type QueryDescription struct {
	QueryID          string
	QueryName        string
	Severity         Severity
	QueryDescription string
	HelpURL          string
	QueryVersion     string
	IsSecurity       bool
}

// QueryResult is one finding of a query.
type QueryResult struct {
	QueryID  string
	FlowType FlowType
	// Statement is the influence statement, nil for None.
	Statement *Statement
	// Paths is nil for None; otherwise a frozenset of paths, kept in the
	// order they were found.
	Paths     []*Path
	HasPaths  bool
	ElemCode  string
	ElemLine  int
	HasLine   bool
	ElemName  string
	Field     string
	Filename  string
	dedupeKey string
}

// newResult returns a QueryResult whose optional string fields are None.
func newResult(queryID string, flowType FlowType) QueryResult {
	return QueryResult{QueryID: queryID, FlowType: flowType, ElemCode: None, ElemName: None, Field: None, Filename: None}
}

func (r *QueryResult) key(in *Interner) string {
	if r.dedupeKey != "" {
		return r.dedupeKey
	}
	var b strings.Builder
	b.WriteString(r.QueryID)
	b.WriteByte(0)
	b.WriteString(strconv.Itoa(int(r.FlowType)))
	b.WriteByte(0)
	if r.Statement != nil {
		b.WriteString(strconv.Itoa(in.stmtIDs[in.Stmt(*r.Statement)]))
	} else {
		b.WriteString("-")
	}
	b.WriteByte(0)
	if r.HasPaths {
		ids := make([]int, len(r.Paths))
		for i, p := range r.Paths {
			ids[i] = p.id
		}
		sort.Ints(ids)
		for _, id := range ids {
			b.WriteString(strconv.Itoa(id))
			b.WriteByte(',')
		}
	} else {
		b.WriteString("-")
	}
	for _, s := range []string{r.ElemCode, r.ElemName, r.Field, r.Filename} {
		b.WriteByte(0)
		b.WriteString(s)
	}
	b.WriteByte(0)
	if r.HasLine {
		b.WriteString(strconv.Itoa(r.ElemLine))
	} else {
		b.WriteString("-")
	}
	r.dedupeKey = b.String()
	return r.dedupeKey
}

// LoopEntry is one entry of a visitor's loop context.
type LoopEntry struct {
	Name string
	Type ConnType
}

// BranchVisitor tracks a branch during the control flow graph crawl.
type BranchVisitor struct {
	CurrentLabel string
	// PreviousLabel may be None.
	PreviousLabel string
	LoopContext   []LoopEntry
	History       []string
	// Token is nil for None.
	Token [][2]string
	key   string
}

// Key returns a string that is equal for equal visitors.
func (v *BranchVisitor) Key() string {
	if v.key != "" {
		return v.key
	}
	var b strings.Builder
	b.WriteString(v.CurrentLabel)
	b.WriteByte(1)
	b.WriteString(v.PreviousLabel)
	b.WriteByte(1)
	for _, l := range v.LoopContext {
		b.WriteString(l.Name)
		b.WriteByte(2)
		b.WriteString(strconv.Itoa(int(l.Type)))
		b.WriteByte(3)
	}
	b.WriteByte(1)
	for _, h := range v.History {
		b.WriteString(h)
		b.WriteByte(3)
	}
	b.WriteByte(1)
	if v.Token == nil {
		b.WriteString("N")
	}
	for _, t := range v.Token {
		b.WriteString(t[0])
		b.WriteByte(2)
		b.WriteString(t[1])
		b.WriteByte(3)
	}
	v.key = b.String()
	return v.key
}

// CrawlStep is one step of the crawl schedule.
type CrawlStep struct {
	Step        int
	Visitor     *BranchVisitor
	ElementName string
	ElementTag  string
	LocalIndex  int
	key         string
}

// Key returns a string that is equal for equal crawl steps.
func (c *CrawlStep) Key() string {
	if c.key == "" {
		c.key = strconv.Itoa(c.Step) + "\x01" + c.Visitor.Key() + "\x01" + c.ElementName + "\x01" + c.ElementTag + "\x01" + strconv.Itoa(c.LocalIndex)
	}
	return c.key
}

// Jump is a connector in the control flow graph.
type Jump struct {
	SrcName        string
	Target         string
	IsGoto         bool
	IsLoop         bool
	IsNoMoreValues bool
	IsFault        bool
}

// Priority orders loop jumps before the others.
func (j Jump) Priority() int {
	if j.IsLoop {
		return 0
	}
	return 1
}
