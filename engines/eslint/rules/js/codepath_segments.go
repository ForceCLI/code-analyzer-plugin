package js

import "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/codepath"

// segmentSet is a set of code path segments that keeps insertion order, as
// a JavaScript Set does.
type segmentSet struct {
	order []*codepath.CodePathSegment
}

func (s *segmentSet) add(segment *codepath.CodePathSegment) {
	for _, x := range s.order {
		if x == segment {
			return
		}
	}
	s.order = append(s.order, segment)
}

func (s *segmentSet) delete(segment *codepath.CodePathSegment) {
	for i, x := range s.order {
		if x == segment {
			s.order = append(s.order[:i:i], s.order[i+1:]...)
			return
		}
	}
}

func (s *segmentSet) list() []*codepath.CodePathSegment { return s.order }

// anyReachable reports whether one of the segments is reachable.
func (s *segmentSet) anyReachable() bool {
	for _, x := range s.order {
		if x.Reachable {
			return true
		}
	}
	return false
}
