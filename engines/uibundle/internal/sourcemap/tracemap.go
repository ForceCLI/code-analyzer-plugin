package sourcemap

import (
	"errors"
	"sort"
	"unicode/utf16"

	"github.com/ForceCLI/code-analyzer-plugin/engines/uibundle/internal/jsjson"
)

// TraceMap is a parsed source map, as the TraceMap class of trace-mapping
// builds it from the text of a map.
type TraceMap struct {
	// Sources holds the raw "sources" values.
	Sources []any
	// SourcesContent holds the raw "sourcesContent" value; nil when it is
	// absent or null.
	SourcesContent any
	// Names holds the raw "names" values.
	Names []any
	// ResolvedSources holds each source joined to sourceRoot and
	// normalized.
	ResolvedSources []string
	decoded         [][]Segment
}

// NewTraceMap parses the text of a source map.  The errors carry the
// messages the JavaScript constructor throws.
func NewTraceMap(text string) (*TraceMap, error) {
	parsed, err := jsjson.Parse(text)
	if err != nil {
		return nil, err
	}
	object, _ := parsed.(*jsjson.Object)
	if parsed == nil {
		return nil, errors.New("Cannot destructure property 'version' of 'parsed' as it is null.")
	}
	get := func(key string) (any, bool) {
		if object == nil {
			return nil, false
		}
		return object.Get(key)
	}
	m := &TraceMap{}
	if names, ok := get("names"); ok && truthy(names) {
		m.Names = arrayOrEmpty(names)
	}
	sources, present := get("sources")
	switch s := sources.(type) {
	case []any:
		m.Sources = s
	case nil:
		if present {
			return nil, errors.New("Cannot read properties of null (reading 'map')")
		}
		return nil, errors.New("Cannot read properties of undefined (reading 'map')")
	default:
		return nil, errors.New("sources.map is not a function")
	}
	if content, ok := get("sourcesContent"); ok {
		m.SourcesContent = content
	}
	prefix := ""
	if sourceRoot, ok := get("sourceRoot"); ok && truthy(sourceRoot) {
		prefix = jsjson.ToString(sourceRoot) + "/"
	}
	m.ResolvedSources = make([]string, len(m.Sources))
	for i, source := range m.Sources {
		s := ""
		if truthy(source) {
			s = jsjson.ToString(source)
		}
		m.ResolvedSources[i] = resolveURI(prefix + s)
	}
	mappings, _ := get("mappings")
	switch v := mappings.(type) {
	case string:
		m.decoded = Decode(v)
	case []any:
		m.decoded = decodedFromJSON(v)
	default:
		if sections, ok := get("sections"); ok && truthy(sections) {
			return nil, errors.New("TraceMap passed sectioned source map, please use FlattenMap export instead")
		}
		return nil, errors.New("invalid source map: " + jsjson.Stringify(parsed))
	}
	return m, nil
}

// arrayOrEmpty returns the elements of a "names" value.  A value that is
// not an array has no elements that the lookups here can reach.
func arrayOrEmpty(v any) []any {
	if a, ok := v.([]any); ok {
		return a
	}
	return nil
}

// truthy reports whether a parsed JSON value is truthy in JavaScript.
func truthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case float64:
		return t != 0 && t == t
	case string:
		return t != ""
	}
	return true
}

// decodedFromJSON reads mappings given in decoded form, an array of lines
// of segments.  Lines and segments of other shapes are skipped.
func decodedFromJSON(lines []any) [][]Segment {
	decoded := make([][]Segment, len(lines))
	for i, l := range lines {
		segments, _ := l.([]any)
		line := []Segment{}
		for _, s := range segments {
			values, ok := s.([]any)
			if !ok || (len(values) != 1 && len(values) != 4 && len(values) != 5) {
				continue
			}
			seg := Segment{Len: len(values)}
			valid := true
			for j, v := range values {
				f, ok := v.(float64)
				if !ok {
					valid = false
					break
				}
				seg.Values[j] = int64(f)
			}
			if valid {
				line = append(line, seg)
			}
		}
		sorted := sort.SliceIsSorted(line, func(a, b int) bool { return line[a].Values[0] < line[b].Values[0] })
		if !sorted {
			sortSegments(line)
		}
		decoded[i] = line
	}
	return decoded
}

// Decoded returns the decoded mappings.
func (m *TraceMap) Decoded() [][]Segment {
	return m.decoded
}

// OriginalMapping is the result of OriginalPositionFor.  Source is empty
// and HasSource false when there is no mapping.
type OriginalMapping struct {
	Source    string
	HasSource bool
	Line      int64
	Column    int64
	// Name is nil when there is no name.
	Name any
}

func (m *TraceMap) source(index int64) (string, bool) {
	if index < 0 || index >= int64(len(m.ResolvedSources)) {
		return "", false
	}
	return m.ResolvedSources[index], true
}

func (m *TraceMap) name(index int64) any {
	if index < 0 || index >= int64(len(m.Names)) {
		return nil
	}
	return m.Names[index]
}

// OriginalPositionFor finds the original position of a generated position,
// with a 1-based line and a 0-based column, using the greatest lower bound
// bias.
func (m *TraceMap) OriginalPositionFor(line, column int) OriginalMapping {
	line--
	if line < 0 || line >= len(m.decoded) || column < 0 {
		return OriginalMapping{}
	}
	segments := m.decoded[line]
	col := int64(column)
	// The first segment whose column is greater than the needle.
	upper := sort.Search(len(segments), func(i int) bool { return segments[i].Values[0] > col })
	index := upper - 1
	if index < 0 {
		return OriginalMapping{}
	}
	if segments[index].Values[0] == col {
		for index > 0 && segments[index-1].Values[0] == col {
			index--
		}
	}
	seg := segments[index]
	if seg.Len == 1 {
		return OriginalMapping{}
	}
	source, ok := m.source(seg.Values[1])
	result := OriginalMapping{Source: source, HasSource: ok, Line: seg.Values[2] + 1, Column: seg.Values[3]}
	if seg.Len == 5 {
		result.Name = m.name(seg.Values[4])
	}
	return result
}

// Mapping is one mapping passed to the EachMapping callback.  HasSource
// is false for a segment without a source position or with a source index
// out of range; HasOriginal is false for a segment without a source
// position.
type Mapping struct {
	GeneratedLine   int
	GeneratedColumn int64
	Source          string
	HasSource       bool
	HasOriginal     bool
	OriginalLine    int64
	OriginalColumn  int64
	// Name is nil when there is no name.
	Name any
}

// EachMapping calls fn for each mapping in generated order.
func (m *TraceMap) EachMapping(fn func(Mapping)) {
	for i, line := range m.decoded {
		for _, seg := range line {
			mapping := Mapping{GeneratedLine: i + 1, GeneratedColumn: seg.Values[0]}
			if seg.Len != 1 {
				mapping.Source, mapping.HasSource = m.source(seg.Values[1])
				mapping.HasOriginal = true
				mapping.OriginalLine = seg.Values[2] + 1
				mapping.OriginalColumn = seg.Values[3]
			}
			if seg.Len == 5 {
				mapping.Name = m.name(seg.Values[4])
			}
			fn(mapping)
		}
	}
}

// SourceContentFor returns the embedded content of a source, found by its
// raw or resolved name.  The result is the raw sourcesContent element,
// which is nil when absent and may be a value other than a string.
func (m *TraceMap) SourceContentFor(source string) any {
	if m.SourcesContent == nil {
		return nil
	}
	index := -1
	for i, s := range m.Sources {
		if str, ok := s.(string); ok && str == source {
			index = i
			break
		}
	}
	if index == -1 {
		for i, s := range m.ResolvedSources {
			if s == source {
				index = i
				break
			}
		}
	}
	if index == -1 {
		return nil
	}
	switch content := m.SourcesContent.(type) {
	case []any:
		if index < len(content) {
			return content[index]
		}
	case string:
		units := utf16.Encode([]rune(content))
		if index < len(units) {
			return string(utf16.Decode(units[index : index+1]))
		}
	}
	return nil
}
