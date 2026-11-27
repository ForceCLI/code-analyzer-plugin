package codepath

import "fmt"

// forkContext manages parallel paths. segmentsList holds steps of the
// paths; each element has count segments, one per parallel path. count is 1
// except inside finally blocks, where the paths that leave the block by
// return or throw run alongside the normal path, making count a multiple
// of 2.
type forkContext struct {
	idGenerator  *idGenerator
	upper        *forkContext
	count        int
	segmentsList [][]*CodePathSegment
}

func newForkContext(idGenerator *idGenerator, upper *forkContext, count int) *forkContext {
	return &forkContext{idGenerator: idGenerator, upper: upper, count: count}
}

func newRootForkContext(idGenerator *idGenerator) *forkContext {
	c := newForkContext(idGenerator, nil, 1)
	c.add([]*CodePathSegment{newRootSegment(idGenerator.next())})
	return c
}

// newEmptyForkContext creates an empty context below parent.
// shouldForkLeavingPath is true for a finally block.
func newEmptyForkContext(parent *forkContext, shouldForkLeavingPath bool) *forkContext {
	count := parent.count
	if shouldForkLeavingPath {
		count *= 2
	}
	return newForkContext(parent.idGenerator, parent, count)
}

func (c *forkContext) head() []*CodePathSegment {
	if len(c.segmentsList) == 0 {
		return []*CodePathSegment{}
	}
	return c.segmentsList[len(c.segmentsList)-1]
}

func (c *forkContext) empty() bool {
	return len(c.segmentsList) == 0
}

func (c *forkContext) reachable() bool {
	h := c.head()
	return len(h) > 0 && anyReachable(h)
}

// createSegments creates one segment per parallel path. The previous
// segments of the i-th new segment are the i-th segments of the elements
// startIndex through endIndex of segmentsList; negative indexes count from
// the end.
func (c *forkContext) createSegments(startIndex, endIndex int, create func(string, []*CodePathSegment) *CodePathSegment) []*CodePathSegment {
	list := c.segmentsList
	begin := startIndex
	if begin < 0 {
		begin = len(list) + startIndex
	}
	end := endIndex
	if end < 0 {
		end = len(list) + endIndex
	}
	segments := make([]*CodePathSegment, 0, c.count)
	for i := 0; i < c.count; i++ {
		allPrev := []*CodePathSegment{}
		for j := begin; j <= end; j++ {
			allPrev = append(allPrev, list[j][i])
		}
		segments = append(segments, create(c.idGenerator.next(), allPrev))
	}
	return segments
}

func (c *forkContext) makeNext(startIndex, endIndex int) []*CodePathSegment {
	return c.createSegments(startIndex, endIndex, newNextSegment)
}

func (c *forkContext) makeUnreachable(startIndex, endIndex int) []*CodePathSegment {
	return c.createSegments(startIndex, endIndex, newUnreachableSegment)
}

// makeUnreachableWithoutRange reproduces a call to ESLint's
// makeUnreachable() without arguments in popTryContext: the indexes are
// NaN, so the new segments have no previous segments. The segments are not
// used, but they take IDs from the generator.
func (c *forkContext) makeUnreachableWithoutRange() []*CodePathSegment {
	segments := make([]*CodePathSegment, 0, c.count)
	for i := 0; i < c.count; i++ {
		segments = append(segments, newUnreachableSegment(c.idGenerator.next(), []*CodePathSegment{}))
	}
	return segments
}

func (c *forkContext) makeDisconnected(startIndex, endIndex int) []*CodePathSegment {
	return c.createSegments(startIndex, endIndex, newDisconnectedSegment)
}

func (c *forkContext) add(segments []*CodePathSegment) {
	if len(segments) < c.count {
		panic(assertionError(fmt.Sprintf("%d >= %d", len(segments), c.count)))
	}
	c.segmentsList = append(c.segmentsList, c.mergeExtraSegments(segments))
}

func (c *forkContext) replaceHead(segments []*CodePathSegment) {
	if len(segments) < c.count {
		panic(assertionError(fmt.Sprintf("%d >= %d", len(segments), c.count)))
	}
	merged := c.mergeExtraSegments(segments)
	if len(c.segmentsList) == 0 {
		c.segmentsList = append(c.segmentsList, merged)
		return
	}
	c.segmentsList[len(c.segmentsList)-1] = merged
}

func (c *forkContext) addAll(other *forkContext) {
	if other.count != c.count {
		panic(assertionError(fmt.Sprintf("%d === %d", other.count, c.count)))
	}
	c.segmentsList = append(c.segmentsList, other.segmentsList...)
}

func (c *forkContext) clear() {
	c.segmentsList = nil
}

// mergeExtraSegments merges parallel paths until there are no more than
// count of them, which happens when a break or continue leaves a finally
// block.
func (c *forkContext) mergeExtraSegments(segments []*CodePathSegment) []*CodePathSegment {
	current := segments
	for len(current) > c.count {
		length := len(current) / 2
		merged := make([]*CodePathSegment, 0, length)
		for i := 0; i < length; i++ {
			merged = append(merged, newNextSegment(c.idGenerator.next(), []*CodePathSegment{current[i], current[i+length]}))
		}
		current = merged
	}
	return current
}

// assertionError is the panic value for a failed internal assertion, which
// ESLint reports by throwing an error.
type assertionError string

func (e assertionError) Error() string { return "code path analysis assertion failed: " + string(e) }
