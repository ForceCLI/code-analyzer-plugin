package codepath

import "strconv"

// idGenerator generates IDs with a prefix and an increasing counter, as
// ESLint's IdGenerator does.
type idGenerator struct {
	prefix string
	n      int32
}

func newIDGenerator(prefix string) *idGenerator {
	return &idGenerator{prefix: prefix}
}

func (g *idGenerator) next() string {
	g.n++
	if g.n < 0 {
		g.n = 1
	}
	return g.prefix + strconv.Itoa(int(g.n))
}

// CodePathSegment is a straight sequence of code in a code path. A segment
// knows the segments before and after it.
type CodePathSegment struct {
	// ID identifies the segment, such as "s1_2".
	ID string
	// NextSegments are the reachable segments that follow this one.
	NextSegments []*CodePathSegment
	// PrevSegments are the reachable segments that precede this one.
	PrevSegments []*CodePathSegment
	// AllNextSegments are the following segments, reachable or not.
	AllNextSegments []*CodePathSegment
	// AllPrevSegments are the preceding segments, reachable or not.
	AllPrevSegments []*CodePathSegment
	// Reachable reports whether the segment can be executed.
	Reachable bool

	used               bool
	loopedPrevSegments []*CodePathSegment
}

func newSegment(id string, allPrevSegments []*CodePathSegment, reachable bool) *CodePathSegment {
	prev := []*CodePathSegment{}
	for _, s := range allPrevSegments {
		if s.Reachable {
			prev = append(prev, s)
		}
	}
	return &CodePathSegment{
		ID:              id,
		NextSegments:    []*CodePathSegment{},
		PrevSegments:    prev,
		AllNextSegments: []*CodePathSegment{},
		AllPrevSegments: allPrevSegments,
		Reachable:       reachable,
	}
}

// IsLoopedPrevSegment reports whether segment is a previous segment of s
// that comes from the end of a loop.
func (s *CodePathSegment) IsLoopedPrevSegment(segment *CodePathSegment) bool {
	return containsSegment(s.loopedPrevSegments, segment)
}

func anyReachable(segments []*CodePathSegment) bool {
	for _, s := range segments {
		if s.Reachable {
			return true
		}
	}
	return false
}

func containsSegment(segments []*CodePathSegment, segment *CodePathSegment) bool {
	for _, s := range segments {
		if s == segment {
			return true
		}
	}
	return false
}

func newRootSegment(id string) *CodePathSegment {
	return newSegment(id, []*CodePathSegment{}, true)
}

// newNextSegment creates a segment that follows allPrevSegments. It is
// attached to them when it is marked used.
func newNextSegment(id string, allPrevSegments []*CodePathSegment) *CodePathSegment {
	return newSegment(id, flattenUnusedSegments(allPrevSegments), anyReachable(allPrevSegments))
}

// newUnreachableSegment creates an unreachable segment that follows
// allPrevSegments and attaches it at once: in `if (a) return a; foo();`
// the unreachable segment after the return is not entered but must be kept.
func newUnreachableSegment(id string, allPrevSegments []*CodePathSegment) *CodePathSegment {
	s := newSegment(id, flattenUnusedSegments(allPrevSegments), false)
	markUsed(s)
	return s
}

// newDisconnectedSegment creates a segment with no previous segments that
// is reachable when any of allPrevSegments is.
func newDisconnectedSegment(id string, allPrevSegments []*CodePathSegment) *CodePathSegment {
	return newSegment(id, []*CodePathSegment{}, anyReachable(allPrevSegments))
}

// markUsed attaches segment to its previous segments as a next segment.
func markUsed(segment *CodePathSegment) {
	if segment.used {
		return
	}
	segment.used = true
	for _, prev := range segment.AllPrevSegments {
		prev.AllNextSegments = append(prev.AllNextSegments, segment)
		if segment.Reachable {
			prev.NextSegments = append(prev.NextSegments, segment)
		}
	}
}

func markPrevSegmentAsLooped(segment, prevSegment *CodePathSegment) {
	segment.loopedPrevSegments = append(segment.loopedPrevSegments, prevSegment)
}

// flattenUnusedSegments returns segments with each unused segment replaced
// by its previous segments, without duplicates, in first-seen order.
func flattenUnusedSegments(segments []*CodePathSegment) []*CodePathSegment {
	done := map[*CodePathSegment]bool{}
	out := []*CodePathSegment{}
	add := func(s *CodePathSegment) {
		if !done[s] {
			done[s] = true
			out = append(out, s)
		}
	}
	for _, s := range segments {
		if done[s] {
			continue
		}
		if !s.used {
			for _, prev := range s.AllPrevSegments {
				add(prev)
			}
		} else {
			add(s)
		}
	}
	return out
}
