// Package sourcemap decodes source maps and looks up mappings as
// @jridgewell/sourcemap-codec 1.5.5 and @jridgewell/trace-mapping 0.3.31
// do.  Columns are in UTF-16 code units, as in the source map format.
package sourcemap

import (
	"math"
	"sort"
	"strings"
	"unicode/utf16"
)

// Segment is one decoded mapping segment.  Len is 1 for a segment that
// only has a generated column, 4 for one with a source position and 5 for
// one that also has a name index.
type Segment struct {
	Len    int
	Values [5]int64
}

// GeneratedColumn returns the generated column of the segment.
func (s Segment) GeneratedColumn() int64 { return s.Values[0] }

const base64Chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"

var charToInt [128]int32

func init() {
	for i := 0; i < len(base64Chars); i++ {
		charToInt[base64Chars[i]] = int32(i)
	}
}

type reader struct {
	units []uint16
	pos   int
}

// next returns the value of the next character, which is 0 for a
// character outside the Base64 alphabet and past the end of the string,
// as the JavaScript implementation's typed-array lookup yields.
func (r *reader) next() int32 {
	pos := r.pos
	r.pos++
	if pos >= len(r.units) {
		return 0
	}
	c := r.units[pos]
	if c >= 128 {
		return 0
	}
	return charToInt[c]
}

func (r *reader) indexOf(c uint16) int {
	for i := r.pos; i < len(r.units); i++ {
		if r.units[i] == c {
			return i
		}
	}
	return len(r.units)
}

func (r *reader) hasMoreVlq(max int) bool {
	if r.pos >= max {
		return false
	}
	return r.pos >= len(r.units) || r.units[r.pos] != ','
}

// decodeInteger reproduces the 32-bit integer arithmetic of the JavaScript
// decoder, including its behavior on overlong values.
func decodeInteger(r *reader, relative int64) int64 {
	var value int32
	var shift uint32
	for {
		integer := r.next()
		value |= (integer & 31) << (shift & 31)
		shift += 5
		if integer&32 == 0 {
			break
		}
	}
	shouldNegate := value & 1
	unsigned := uint32(value) >> 1
	if shouldNegate != 0 {
		return relative + int64(math.MinInt32|-int32(unsigned))
	}
	return relative + int64(unsigned)
}

// Decode decodes the "mappings" field of a source map.  It never fails:
// characters outside the Base64 alphabet decode as 0, as in the
// JavaScript implementation.
func Decode(mappings string) [][]Segment {
	r := &reader{units: utf16.Encode([]rune(mappings))}
	length := len(r.units)
	var decoded [][]Segment
	var genColumn, sourcesIndex, sourceLine, sourceColumn, namesIndex int64
	for {
		semi := r.indexOf(';')
		line := []Segment{}
		sorted := true
		var lastCol int64
		genColumn = 0
		for r.pos < semi {
			var seg Segment
			genColumn = decodeInteger(r, genColumn)
			if genColumn < lastCol {
				sorted = false
			}
			lastCol = genColumn
			if r.hasMoreVlq(semi) {
				sourcesIndex = decodeInteger(r, sourcesIndex)
				sourceLine = decodeInteger(r, sourceLine)
				sourceColumn = decodeInteger(r, sourceColumn)
				if r.hasMoreVlq(semi) {
					namesIndex = decodeInteger(r, namesIndex)
					seg = Segment{Len: 5, Values: [5]int64{genColumn, sourcesIndex, sourceLine, sourceColumn, namesIndex}}
				} else {
					seg = Segment{Len: 4, Values: [5]int64{genColumn, sourcesIndex, sourceLine, sourceColumn}}
				}
			} else {
				seg = Segment{Len: 1, Values: [5]int64{genColumn}}
			}
			line = append(line, seg)
			r.pos++
		}
		if !sorted {
			sortSegments(line)
		}
		decoded = append(decoded, line)
		r.pos = semi + 1
		if r.pos > length {
			break
		}
	}
	return decoded
}

func sortSegments(line []Segment) {
	sort.SliceStable(line, func(i, j int) bool { return line[i].Values[0] < line[j].Values[0] })
}

func encodeInteger(b *strings.Builder, num, relative int64) int64 {
	delta := num - relative
	if delta < 0 {
		delta = (-delta << 1) | 1
	} else {
		delta <<= 1
	}
	udelta := uint32(delta)
	for {
		clamped := udelta & 31
		udelta >>= 5
		if udelta > 0 {
			clamped |= 32
		}
		b.WriteByte(base64Chars[clamped])
		if udelta == 0 {
			break
		}
	}
	return num
}

// Encode encodes decoded mappings, as encode() of sourcemap-codec does.
func Encode(decoded [][]Segment) string {
	var b strings.Builder
	var sourcesIndex, sourceLine, sourceColumn, namesIndex int64
	for i, line := range decoded {
		if i > 0 {
			b.WriteByte(';')
		}
		if len(line) == 0 {
			continue
		}
		var genColumn int64
		for j, segment := range line {
			if j > 0 {
				b.WriteByte(',')
			}
			genColumn = encodeInteger(&b, segment.Values[0], genColumn)
			if segment.Len == 1 {
				continue
			}
			sourcesIndex = encodeInteger(&b, segment.Values[1], sourcesIndex)
			sourceLine = encodeInteger(&b, segment.Values[2], sourceLine)
			sourceColumn = encodeInteger(&b, segment.Values[3], sourceColumn)
			if segment.Len == 4 {
				continue
			}
			namesIndex = encodeInteger(&b, segment.Values[4], namesIndex)
		}
	}
	return b.String()
}

// Seg builds a segment from 1, 4 or 5 values, for tests and callers that
// write mappings.
func Seg(values ...int64) Segment {
	s := Segment{Len: len(values)}
	copy(s.Values[:], values)
	return s
}
