package codepath

// Origins of a code path.
const (
	OriginProgram               = "program"
	OriginFunction              = "function"
	OriginClassFieldInitializer = "class-field-initializer"
	OriginClassStaticBlock      = "class-static-block"
)

// CodePath is the code path of a program, a function, a class field
// initializer or a class static block.
type CodePath struct {
	// ID identifies the code path, such as "s1".
	ID string
	// Origin is OriginProgram, OriginFunction, OriginClassFieldInitializer
	// or OriginClassStaticBlock.
	Origin string
	// Upper is the code path that encloses this one, or nil for the
	// program.
	Upper *CodePath
	// ChildCodePaths are the code paths directly inside this one.
	ChildCodePaths []*CodePath

	state *codePathState
}

func newCodePath(id, origin string, upper *CodePath, onLooped func(from, to *CodePathSegment)) *CodePath {
	cp := &CodePath{
		ID:     id,
		Origin: origin,
		Upper:  upper,
		state:  newCodePathState(newIDGenerator(id+"_"), onLooped),
	}
	if upper != nil {
		upper.ChildCodePaths = append(upper.ChildCodePaths, cp)
	}
	return cp
}

// InitialSegment returns the first segment of the code path.
func (cp *CodePath) InitialSegment() *CodePathSegment {
	return cp.state.initialSegment
}

// FinalSegments returns the segments that end the code path: the union of
// ReturnedSegments and ThrownSegments.
func (cp *CodePath) FinalSegments() []*CodePathSegment {
	return cp.state.finalSegments
}

// ReturnedSegments returns the final segments that complete normally: by
// a return statement or, for a function, by reaching its end, and for the
// other origins by reaching the end.
func (cp *CodePath) ReturnedSegments() []*CodePathSegment {
	return cp.state.returnedSegments
}

// ThrownSegments returns the final segments that end with a throw
// statement.
func (cp *CodePath) ThrownSegments() []*CodePathSegment {
	return cp.state.thrownSegments
}

// TraverseOptions limits TraverseSegments to the segments from First to
// Last. A nil First starts at the initial segment; a nil Last does not stop
// early.
type TraverseOptions struct {
	First *CodePathSegment
	Last  *CodePathSegment
}

// TraverseController lets a TraverseSegments callback change the
// traversal.
type TraverseController struct {
	skip  func()
	broke *bool
}

// Skip skips the segments that follow the current segment in this branch.
func (c *TraverseController) Skip() { c.skip() }

// Break stops the traversal.
func (c *TraverseController) Break() { *c.broke = true }

// TraverseSegments calls callback for the segments of the code path in
// order from the start: a segment is visited after all its previous
// segments, except the ones that come from the end of a loop. opts may be
// nil.
func (cp *CodePath) TraverseSegments(opts *TraverseOptions, callback func(segment *CodePathSegment, controller *TraverseController)) {
	var startSegment, lastSegment *CodePathSegment
	if opts != nil {
		startSegment, lastSegment = opts.First, opts.Last
	}
	if startSegment == nil {
		startSegment = cp.state.initialSegment
	}

	type record struct {
		segment *CodePathSegment
		index   int
	}
	visited := map[*CodePathSegment]bool{}
	skipped := map[*CodePathSegment]bool{}
	stack := []record{{startSegment, 0}}
	broken := false
	var segment *CodePathSegment

	controller := &TraverseController{
		skip:  func() { skipped[segment] = true },
		broke: &broken,
	}
	isVisited := func(prev *CodePathSegment) bool {
		return visited[prev] || segment.IsLoopedPrevSegment(prev)
	}
	isSkipped := func(prev *CodePathSegment) bool {
		return skipped[prev] || segment.IsLoopedPrevSegment(prev)
	}
	every := func(segments []*CodePathSegment, f func(*CodePathSegment) bool) bool {
		for _, s := range segments {
			if !f(s) {
				return false
			}
		}
		return true
	}

	for len(stack) > 0 {
		top := &stack[len(stack)-1]
		segment = top.segment
		index := top.index

		if index == 0 {
			if visited[segment] {
				stack = stack[:len(stack)-1]
				continue
			}
			if segment != startSegment && len(segment.PrevSegments) > 0 && !every(segment.PrevSegments, isVisited) {
				stack = stack[:len(stack)-1]
				continue
			}
			visited[segment] = true

			shouldSkip := len(skipped) > 0 && len(segment.PrevSegments) > 0 && every(segment.PrevSegments, isSkipped)
			if !shouldSkip {
				callback(segment, controller)
				if segment == lastSegment {
					controller.Skip()
				}
				if broken {
					break
				}
			} else {
				skipped[segment] = true
			}
		}

		end := len(segment.NextSegments) - 1
		switch {
		case index < end:
			top.index++
			stack = append(stack, record{segment.NextSegments[index], 0})
		case index == end:
			top.segment = segment.NextSegments[index]
			top.index = 0
		default:
			stack = stack[:len(stack)-1]
		}
	}
}
