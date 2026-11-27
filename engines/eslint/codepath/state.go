package codepath

// breakContext is a statement that a break can leave: a loop, a switch or
// a labeled statement. breakable is false for labeled statements, which only
// a labeled break can leave.
type breakContext struct {
	upper             *breakContext
	breakable         bool
	label             string
	brokenForkContext *forkContext
}

// chainContext counts the choice contexts that the optional calls and
// member accesses of a ChainExpression push.
type chainContext struct {
	upper              *chainContext
	choiceContextCount int
}

// choiceContext is a point where the path forks: a logical expression
// ("&&", "||", "??"), an if statement or conditional expression ("test") or
// a loop ("loop"). isForkingAsResult is true when the result of the choice
// is the test of an enclosing choice, as `a || b` in `a || b || c`.
// processed is true when a child context has added segments to the true,
// false or nullish fork contexts.
type choiceContext struct {
	upper              *choiceContext
	kind               string
	isForkingAsResult  bool
	trueForkContext    *forkContext
	falseForkContext   *forkContext
	nullishForkContext *forkContext
	processed          bool
}

func newChoiceContext(upper *choiceContext, kind string, isForkingAsResult bool, fc *forkContext) *choiceContext {
	return &choiceContext{
		upper:              upper,
		kind:               kind,
		isForkingAsResult:  isForkingAsResult,
		trueForkContext:    newEmptyForkContext(fc, false),
		falseForkContext:   newEmptyForkContext(fc, false),
		nullishForkContext: newEmptyForkContext(fc, false),
	}
}

// loopContext holds the state of one loop. ESLint has one class per loop
// type; the fields that a type does not use stay nil.
type loopContext struct {
	upper             *loopContext
	typ               string
	label             string
	brokenForkContext *forkContext

	// testKnown is true when the test is a literal; test is its truth
	// value. A loop whose test is a truthy literal runs until a break.
	testKnown bool
	test      bool

	continueDestSegments []*CodePathSegment

	// do-while
	entrySegments       []*CodePathSegment
	continueForkContext *forkContext

	// for
	endOfInitSegments   []*CodePathSegment
	testSegments        []*CodePathSegment
	endOfTestSegments   []*CodePathSegment
	updateSegments      []*CodePathSegment
	endOfUpdateSegments []*CodePathSegment

	// for-in and for-of
	prevSegments      []*CodePathSegment
	leftSegments      []*CodePathSegment
	endOfLeftSegments []*CodePathSegment
}

func (c *loopContext) testIsTrue() bool {
	return c.testKnown && c.test
}

type switchContext struct {
	upper               *switchContext
	hasCase             bool
	defaultSegments     []*CodePathSegment
	defaultBodySegments []*CodePathSegment
	foundEmptyDefault   bool
	lastIsDefault       bool
	forkCount           int
}

type tryContext struct {
	upper                  *tryContext
	hasFinalizer           bool
	position               string // "try", "catch" or "finally"
	returnedForkContext    *forkContext
	thrownForkContext      *forkContext
	lastOfTryIsReachable   bool
	lastOfCatchIsReachable bool
}

// segmentAdder is a fork context or one of the final segment lists of the
// state, which a return or throw adds its segments to.
type segmentAdder interface {
	add(segments []*CodePathSegment)
}

// finalSegmentList is the returned or thrown segment list of a code path.
// Adding to it also adds to finalSegments the segments that the other list
// does not have.
type finalSegmentList struct {
	segments *[]*CodePathSegment
	others   *[]*CodePathSegment
	all      *[]*CodePathSegment
}

func (l finalSegmentList) add(segments []*CodePathSegment) {
	for _, s := range segments {
		*l.segments = append(*l.segments, s)
		if !containsSegment(*l.others, s) {
			*l.all = append(*l.all, s)
		}
	}
}

// codePathState holds the state of building one code path.
type codePathState struct {
	idGenerator  *idGenerator
	notifyLooped func(from, to *CodePathSegment)

	forkContext   *forkContext
	choiceContext *choiceContext
	switchContext *switchContext
	tryContext    *tryContext
	loopContext   *loopContext
	breakContext  *breakContext
	chainContext  *chainContext

	currentSegments  []*CodePathSegment
	initialSegment   *CodePathSegment
	finalSegments    []*CodePathSegment
	returnedSegments []*CodePathSegment
	thrownSegments   []*CodePathSegment
}

func newCodePathState(idGenerator *idGenerator, onLooped func(from, to *CodePathSegment)) *codePathState {
	s := &codePathState{
		idGenerator:      idGenerator,
		notifyLooped:     onLooped,
		forkContext:      newRootForkContext(idGenerator),
		currentSegments:  []*CodePathSegment{},
		finalSegments:    []*CodePathSegment{},
		returnedSegments: []*CodePathSegment{},
		thrownSegments:   []*CodePathSegment{},
	}
	s.initialSegment = s.forkContext.head()[0]
	return s
}

func (s *codePathState) returned() segmentAdder {
	return finalSegmentList{&s.returnedSegments, &s.thrownSegments, &s.finalSegments}
}

func (s *codePathState) thrown() segmentAdder {
	return finalSegmentList{&s.thrownSegments, &s.returnedSegments, &s.finalSegments}
}

func (s *codePathState) headSegments() []*CodePathSegment {
	return s.forkContext.head()
}

func (s *codePathState) parentForkContext() *forkContext {
	if s.forkContext == nil {
		return nil
	}
	return s.forkContext.upper
}

func (s *codePathState) pushForkContext(forkLeavingPath bool) *forkContext {
	s.forkContext = newEmptyForkContext(s.forkContext, forkLeavingPath)
	return s.forkContext
}

func (s *codePathState) popForkContext() *forkContext {
	last := s.forkContext
	s.forkContext = last.upper
	s.forkContext.replaceHead(last.makeNext(0, -1))
	return last
}

func (s *codePathState) forkPath() {
	s.forkContext.add(s.parentForkContext().makeNext(-1, -1))
}

func (s *codePathState) forkBypassPath() {
	s.forkContext.add(s.parentForkContext().head())
}

// returnTarget returns where a return adds its segments: the innermost try
// statement with a finally block that the return is not inside the finally
// block of, or else the returned segments of the code path.
func (s *codePathState) returnTarget() segmentAdder {
	for c := s.tryContext; c != nil; c = c.upper {
		if c.hasFinalizer && c.position != "finally" {
			return c.returnedForkContext
		}
	}
	return s.returned()
}

// throwContext returns the try statement that a throw inside it goes to:
// the innermost one whose try block holds the throw, or whose catch block
// holds it when there is a finally block. It returns nil when a throw
// leaves the code path.
func (s *codePathState) throwContext() *tryContext {
	for c := s.tryContext; c != nil; c = c.upper {
		if c.position == "try" || (c.hasFinalizer && c.position == "catch") {
			return c
		}
	}
	return nil
}

func (s *codePathState) throwTarget() segmentAdder {
	if c := s.throwContext(); c != nil {
		return c.thrownForkContext
	}
	return s.thrown()
}

func (s *codePathState) continueContext(label string) *loopContext {
	if label == "" {
		return s.loopContext
	}
	for c := s.loopContext; c != nil; c = c.upper {
		if c.label == label {
			return c
		}
	}
	return nil
}

func (s *codePathState) breakContextFor(label string) *breakContext {
	for c := s.breakContext; c != nil; c = c.upper {
		if label != "" {
			if c.label == label {
				return c
			}
		} else if c.breakable {
			return c
		}
	}
	return nil
}

// removeFromSlice removes value from elements the way ESLint's
// removeFromArray does with splice(indexOf(value), 1): when value is
// missing, it removes the last element.
func removeFromSlice(elements []*CodePathSegment, value *CodePathSegment) []*CodePathSegment {
	i := -1
	for j, e := range elements {
		if e == value {
			i = j
			break
		}
	}
	if len(elements) == 0 {
		return elements
	}
	if i < 0 {
		i = len(elements) - 1
	}
	out := make([]*CodePathSegment, 0, len(elements)-1)
	out = append(out, elements[:i]...)
	return append(out, elements[i+1:]...)
}

// disconnectSegments removes the links between each pair of segments at
// the same index of prevSegments and nextSegments.
func disconnectSegments(prevSegments, nextSegments []*CodePathSegment) {
	for i, prev := range prevSegments {
		next := nextSegments[i]
		prev.NextSegments = removeFromSlice(prev.NextSegments, next)
		prev.AllNextSegments = removeFromSlice(prev.AllNextSegments, next)
		next.PrevSegments = removeFromSlice(next.PrevSegments, prev)
		next.AllPrevSegments = removeFromSlice(next.AllPrevSegments, prev)
	}
}

// makeLooped links each segment of from to the segment at the same index of
// to, as the end of a loop goes back to its start.
func (s *codePathState) makeLooped(unflattenedFrom, unflattenedTo []*CodePathSegment) {
	from := flattenUnusedSegments(unflattenedFrom)
	to := flattenUnusedSegments(unflattenedTo)
	end := min(len(from), len(to))
	for i := 0; i < end; i++ {
		f, t := from[i], to[i]
		if t.Reachable {
			f.NextSegments = append(f.NextSegments, t)
		}
		if f.Reachable {
			t.PrevSegments = append(t.PrevSegments, f)
		}
		f.AllNextSegments = append(f.AllNextSegments, t)
		t.AllPrevSegments = append(t.AllPrevSegments, f)
		if len(t.AllPrevSegments) >= 2 {
			markPrevSegmentAsLooped(t, f)
		}
		s.notifyLooped(f, t)
	}
}

// finalizeTestSegmentsOfFor adds the false paths of the test of a for
// loop to the paths that leave the loop and sets the true paths as the
// start of the body.
func finalizeTestSegmentsOfFor(context *loopContext, choice *choiceContext, head []*CodePathSegment) {
	if !choice.processed {
		choice.trueForkContext.add(head)
		choice.falseForkContext.add(head)
		choice.nullishForkContext.add(head)
	}
	if !context.testIsTrue() {
		context.brokenForkContext.addAll(choice.falseForkContext)
	}
	context.endOfTestSegments = choice.trueForkContext.makeNext(0, -1)
}

//------------------------------------------------------------------------------
// ConditionalExpression, LogicalExpression, IfStatement

func (s *codePathState) pushChoiceContext(kind string, isForkingAsResult bool) {
	s.choiceContext = newChoiceContext(s.choiceContext, kind, isForkingAsResult, s.forkContext)
}

func (s *codePathState) popChoiceContext() *choiceContext {
	popped := s.choiceContext
	fc := s.forkContext
	head := fc.head()
	s.choiceContext = popped.upper

	switch popped.kind {
	case "&&", "||", "??":
		if !popped.processed {
			popped.trueForkContext.add(head)
			popped.falseForkContext.add(head)
			popped.nullishForkContext.add(head)
		}
		if popped.isForkingAsResult {
			parent := s.choiceContext
			parent.trueForkContext.addAll(popped.trueForkContext)
			parent.falseForkContext.addAll(popped.falseForkContext)
			parent.nullishForkContext.addAll(popped.nullishForkContext)
			parent.processed = true
			return popped
		}
	case "test":
		if !popped.processed {
			popped.trueForkContext.clear()
			popped.trueForkContext.add(head)
		} else {
			popped.falseForkContext.clear()
			popped.falseForkContext.add(head)
		}
	case "loop":
		return popped
	default:
		panic(assertionError("unreachable"))
	}

	combined := popped.trueForkContext
	combined.addAll(popped.falseForkContext)
	fc.replaceHead(combined.makeNext(0, -1))
	return popped
}

func (s *codePathState) makeLogicalRight() {
	choice := s.choiceContext
	fc := s.forkContext

	if choice.processed {
		var prev *forkContext
		switch choice.kind {
		case "&&":
			prev = choice.trueForkContext
		case "||":
			prev = choice.falseForkContext
		case "??":
			prev = choice.nullishForkContext
		default:
			panic(assertionError("unreachable"))
		}
		fc.replaceHead(prev.makeNext(0, -1))
		prev.clear()
		choice.processed = false
	} else {
		switch choice.kind {
		case "&&":
			choice.falseForkContext.add(fc.head())
			choice.nullishForkContext.add(fc.head())
		case "||":
			choice.trueForkContext.add(fc.head())
		case "??":
			choice.trueForkContext.add(fc.head())
			choice.falseForkContext.add(fc.head())
		default:
			panic(assertionError("unreachable"))
		}
		fc.replaceHead(fc.makeNext(-1, -1))
	}
}

func (s *codePathState) makeIfConsequent() {
	choice := s.choiceContext
	fc := s.forkContext
	if !choice.processed {
		choice.trueForkContext.add(fc.head())
		choice.falseForkContext.add(fc.head())
		choice.nullishForkContext.add(fc.head())
	}
	choice.processed = false
	fc.replaceHead(choice.trueForkContext.makeNext(0, -1))
}

func (s *codePathState) makeIfAlternate() {
	choice := s.choiceContext
	fc := s.forkContext
	choice.trueForkContext.clear()
	choice.trueForkContext.add(fc.head())
	choice.processed = true
	fc.replaceHead(choice.falseForkContext.makeNext(0, -1))
}

//------------------------------------------------------------------------------
// ChainExpression

func (s *codePathState) pushChainContext() {
	s.chainContext = &chainContext{upper: s.chainContext}
}

func (s *codePathState) popChainContext() {
	c := s.chainContext
	s.chainContext = c.upper
	for i := c.choiceContextCount; i > 0; i-- {
		s.popChoiceContext()
	}
}

func (s *codePathState) makeOptionalNode() {
	if s.chainContext != nil {
		s.chainContext.choiceContextCount++
		s.pushChoiceContext("??", false)
	}
}

func (s *codePathState) makeOptionalRight() {
	if s.chainContext != nil {
		s.makeLogicalRight()
	}
}

//------------------------------------------------------------------------------
// SwitchStatement

func (s *codePathState) pushSwitchContext(hasCase bool, label string) {
	s.switchContext = &switchContext{upper: s.switchContext, hasCase: hasCase}
	s.pushBreakContext(true, label)
}

func (s *codePathState) popSwitchContext() {
	context := s.switchContext
	s.switchContext = context.upper

	fc := s.forkContext
	broken := s.popBreakContext().brokenForkContext

	if context.forkCount == 0 {
		if !broken.empty() {
			broken.add(fc.makeNext(-1, -1))
			fc.replaceHead(broken.makeNext(0, -1))
		}
		return
	}

	lastSegments := fc.head()
	s.forkBypassPath()
	lastCaseSegments := fc.head()

	broken.add(lastSegments)

	if !context.lastIsDefault {
		if context.defaultBodySegments != nil {
			disconnectSegments(context.defaultSegments, context.defaultBodySegments)
			s.makeLooped(lastCaseSegments, context.defaultBodySegments)
		} else {
			broken.add(lastCaseSegments)
		}
	}

	for i := 0; i < context.forkCount; i++ {
		s.forkContext = s.forkContext.upper
	}
	s.forkContext.replaceHead(broken.makeNext(0, -1))
}

func (s *codePathState) makeSwitchCaseBody(isCaseBodyEmpty, isDefaultCase bool) {
	context := s.switchContext
	if !context.hasCase {
		return
	}

	parent := s.forkContext
	fc := s.pushForkContext(false)
	fc.add(parent.makeNext(0, -1))

	if isDefaultCase {
		context.defaultSegments = parent.head()
		if isCaseBodyEmpty {
			context.foundEmptyDefault = true
		} else {
			context.defaultBodySegments = fc.head()
		}
	} else if !isCaseBodyEmpty && context.foundEmptyDefault {
		context.foundEmptyDefault = false
		context.defaultBodySegments = fc.head()
	}

	context.lastIsDefault = isDefaultCase
	context.forkCount++
}

//------------------------------------------------------------------------------
// TryStatement

func (s *codePathState) pushTryContext(hasFinalizer bool) {
	c := &tryContext{
		upper:             s.tryContext,
		hasFinalizer:      hasFinalizer,
		position:          "try",
		thrownForkContext: newEmptyForkContext(s.forkContext, false),
	}
	if hasFinalizer {
		c.returnedForkContext = newEmptyForkContext(s.forkContext, false)
	}
	s.tryContext = c
}

func (s *codePathState) popTryContext() {
	context := s.tryContext
	s.tryContext = context.upper

	if context.position == "catch" {
		s.popForkContext()
		return
	}

	originalReturned := context.returnedForkContext
	originalThrown := context.thrownForkContext

	if originalReturned.empty() && originalThrown.empty() {
		return
	}

	headSegments := s.forkContext.head()
	s.forkContext = s.forkContext.upper
	half := len(headSegments) / 2
	normalSegments := headSegments[:half:half]
	leavingSegments := headSegments[half:]

	if !originalReturned.empty() {
		s.returnTarget().add(leavingSegments)
	}
	if !originalThrown.empty() {
		s.throwTarget().add(leavingSegments)
	}

	s.forkContext.replaceHead(normalSegments)

	if !context.lastOfTryIsReachable && !context.lastOfCatchIsReachable {
		s.forkContext.makeUnreachableWithoutRange()
	}
}

func (s *codePathState) makeCatchBlock() {
	context := s.tryContext
	fc := s.forkContext
	originalThrown := context.thrownForkContext

	context.position = "catch"
	context.thrownForkContext = newEmptyForkContext(fc, false)
	context.lastOfTryIsReachable = fc.reachable()

	originalThrown.add(fc.head())
	thrownSegments := originalThrown.makeNext(0, -1)

	s.pushForkContext(false)
	s.forkBypassPath()
	s.forkContext.add(thrownSegments)
}

func (s *codePathState) makeFinallyBlock() {
	context := s.tryContext
	fc := s.forkContext
	originalReturned := context.returnedForkContext
	originalThrown := context.thrownForkContext
	headOfLeavingSegments := fc.head()

	if context.position == "catch" {
		s.popForkContext()
		fc = s.forkContext
		context.lastOfCatchIsReachable = fc.reachable()
	} else {
		context.lastOfTryIsReachable = fc.reachable()
	}

	context.position = "finally"

	if originalReturned.empty() && originalThrown.empty() {
		return
	}

	segments := fc.makeNext(-1, -1)
	for i := 0; i < fc.count; i++ {
		prev := []*CodePathSegment{headOfLeavingSegments[i]}
		for _, list := range originalReturned.segmentsList {
			prev = append(prev, list[i])
		}
		for _, list := range originalThrown.segmentsList {
			prev = append(prev, list[i])
		}
		segments = append(segments, newNextSegment(s.idGenerator.next(), prev))
	}

	s.pushForkContext(true)
	s.forkContext.add(segments)
}

func (s *codePathState) makeFirstThrowablePathInTryBlock() {
	fc := s.forkContext
	if !fc.reachable() {
		return
	}
	context := s.throwContext()
	if context == nil || context.position != "try" || !context.thrownForkContext.empty() {
		return
	}
	context.thrownForkContext.add(fc.head())
	fc.replaceHead(fc.makeNext(-1, -1))
}

//------------------------------------------------------------------------------
// Loop statements

func (s *codePathState) pushLoopContext(typ, label string) {
	fc := s.forkContext
	bc := s.pushBreakContext(true, label)
	c := &loopContext{
		upper:             s.loopContext,
		typ:               typ,
		label:             label,
		brokenForkContext: bc.brokenForkContext,
	}
	switch typ {
	case "WhileStatement", "ForStatement":
		s.pushChoiceContext("loop", false)
	case "DoWhileStatement":
		s.pushChoiceContext("loop", false)
		c.continueForkContext = newEmptyForkContext(fc, false)
	case "ForInStatement", "ForOfStatement":
	default:
		panic(assertionError(`unknown type: "` + typ + `"`))
	}
	s.loopContext = c
}

func (s *codePathState) popLoopContext() {
	context := s.loopContext
	s.loopContext = context.upper

	fc := s.forkContext
	broken := s.popBreakContext().brokenForkContext

	switch context.typ {
	case "WhileStatement", "ForStatement":
		s.popChoiceContext()
		s.makeLooped(fc.head(), context.continueDestSegments)
	case "DoWhileStatement":
		choice := s.popChoiceContext()
		if !choice.processed {
			choice.trueForkContext.add(fc.head())
			choice.falseForkContext.add(fc.head())
		}
		if !context.testIsTrue() {
			broken.addAll(choice.falseForkContext)
		}
		for _, segments := range choice.trueForkContext.segmentsList {
			s.makeLooped(segments, context.entrySegments)
		}
	case "ForInStatement", "ForOfStatement":
		broken.add(fc.head())
		s.makeLooped(fc.head(), context.leftSegments)
	default:
		panic(assertionError("unreachable"))
	}

	if broken.empty() {
		fc.replaceHead(fc.makeUnreachable(-1, -1))
	} else {
		fc.replaceHead(broken.makeNext(0, -1))
	}
}

func (s *codePathState) makeWhileTest(known, test bool) {
	context := s.loopContext
	fc := s.forkContext
	testSegments := fc.makeNext(0, -1)
	context.testKnown, context.test = known, test
	context.continueDestSegments = testSegments
	fc.replaceHead(testSegments)
}

func (s *codePathState) makeWhileBody() {
	context := s.loopContext
	choice := s.choiceContext
	fc := s.forkContext
	if !choice.processed {
		choice.trueForkContext.add(fc.head())
		choice.falseForkContext.add(fc.head())
	}
	if !context.testIsTrue() {
		context.brokenForkContext.addAll(choice.falseForkContext)
	}
	fc.replaceHead(choice.trueForkContext.makeNext(0, -1))
}

func (s *codePathState) makeDoWhileBody() {
	context := s.loopContext
	fc := s.forkContext
	bodySegments := fc.makeNext(-1, -1)
	context.entrySegments = bodySegments
	fc.replaceHead(bodySegments)
}

func (s *codePathState) makeDoWhileTest(known, test bool) {
	context := s.loopContext
	fc := s.forkContext
	context.testKnown, context.test = known, test
	if !context.continueForkContext.empty() {
		context.continueForkContext.add(fc.head())
		fc.replaceHead(context.continueForkContext.makeNext(0, -1))
	}
}

func (s *codePathState) makeForTest(known, test bool) {
	context := s.loopContext
	fc := s.forkContext
	endOfInitSegments := fc.head()
	testSegments := fc.makeNext(-1, -1)
	context.testKnown, context.test = known, test
	context.endOfInitSegments = endOfInitSegments
	context.testSegments = testSegments
	context.continueDestSegments = testSegments
	fc.replaceHead(testSegments)
}

func (s *codePathState) makeForUpdate() {
	context := s.loopContext
	choice := s.choiceContext
	fc := s.forkContext

	if context.testSegments != nil {
		finalizeTestSegmentsOfFor(context, choice, fc.head())
	} else {
		context.endOfInitSegments = fc.head()
	}

	updateSegments := fc.makeDisconnected(-1, -1)
	context.updateSegments = updateSegments
	context.continueDestSegments = updateSegments
	fc.replaceHead(updateSegments)
}

func (s *codePathState) makeForBody() {
	context := s.loopContext
	choice := s.choiceContext
	fc := s.forkContext

	if context.updateSegments != nil {
		context.endOfUpdateSegments = fc.head()
		if context.testSegments != nil {
			s.makeLooped(context.endOfUpdateSegments, context.testSegments)
		}
	} else if context.testSegments != nil {
		finalizeTestSegmentsOfFor(context, choice, fc.head())
	} else {
		context.endOfInitSegments = fc.head()
	}

	bodySegments := context.endOfTestSegments
	if bodySegments == nil {
		prev := newEmptyForkContext(fc, false)
		prev.add(context.endOfInitSegments)
		if context.endOfUpdateSegments != nil {
			prev.add(context.endOfUpdateSegments)
		}
		bodySegments = prev.makeNext(0, -1)
	}

	if context.continueDestSegments == nil {
		context.continueDestSegments = bodySegments
	}
	fc.replaceHead(bodySegments)
}

func (s *codePathState) makeForInOfLeft() {
	context := s.loopContext
	fc := s.forkContext
	leftSegments := fc.makeDisconnected(-1, -1)
	context.prevSegments = fc.head()
	context.leftSegments = leftSegments
	context.continueDestSegments = leftSegments
	fc.replaceHead(leftSegments)
}

func (s *codePathState) makeForInOfRight() {
	context := s.loopContext
	fc := s.forkContext
	temp := newEmptyForkContext(fc, false)
	temp.add(context.prevSegments)
	rightSegments := temp.makeNext(-1, -1)
	context.endOfLeftSegments = fc.head()
	fc.replaceHead(rightSegments)
}

func (s *codePathState) makeForInOfBody() {
	context := s.loopContext
	fc := s.forkContext
	temp := newEmptyForkContext(fc, false)
	temp.add(context.endOfLeftSegments)
	bodySegments := temp.makeNext(-1, -1)
	s.makeLooped(fc.head(), context.leftSegments)
	context.brokenForkContext.add(fc.head())
	fc.replaceHead(bodySegments)
}

//------------------------------------------------------------------------------
// Control statements

func (s *codePathState) pushBreakContext(breakable bool, label string) *breakContext {
	s.breakContext = &breakContext{
		upper:             s.breakContext,
		breakable:         breakable,
		label:             label,
		brokenForkContext: newEmptyForkContext(s.forkContext, false),
	}
	return s.breakContext
}

func (s *codePathState) popBreakContext() *breakContext {
	context := s.breakContext
	fc := s.forkContext
	s.breakContext = context.upper

	if !context.breakable {
		broken := context.brokenForkContext
		if !broken.empty() {
			broken.add(fc.head())
			fc.replaceHead(broken.makeNext(0, -1))
		}
	}
	return context
}

func (s *codePathState) makeBreak(label string) {
	fc := s.forkContext
	if !fc.reachable() {
		return
	}
	if context := s.breakContextFor(label); context != nil {
		context.brokenForkContext.add(fc.head())
	}
	fc.replaceHead(fc.makeUnreachable(-1, -1))
}

func (s *codePathState) makeContinue(label string) {
	fc := s.forkContext
	if !fc.reachable() {
		return
	}
	if context := s.continueContext(label); context != nil {
		if context.continueDestSegments != nil {
			s.makeLooped(fc.head(), context.continueDestSegments)
			if context.typ == "ForInStatement" || context.typ == "ForOfStatement" {
				context.brokenForkContext.add(fc.head())
			}
		} else {
			context.continueForkContext.add(fc.head())
		}
	}
	fc.replaceHead(fc.makeUnreachable(-1, -1))
}

func (s *codePathState) makeReturn() {
	fc := s.forkContext
	if fc.reachable() {
		s.returnTarget().add(fc.head())
		fc.replaceHead(fc.makeUnreachable(-1, -1))
	}
}

func (s *codePathState) makeThrow() {
	fc := s.forkContext
	if fc.reachable() {
		s.throwTarget().add(fc.head())
		fc.replaceHead(fc.makeUnreachable(-1, -1))
	}
}

func (s *codePathState) makeFinal() {
	segments := s.currentSegments
	if len(segments) > 0 && segments[0].Reachable {
		s.returned().add(segments)
	}
}
