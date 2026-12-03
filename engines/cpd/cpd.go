package cpd

import (
	"slices"
	"sort"
)

// This file ports the duplicate detection of PMD 7.29.0's CPD
// (pmd-core/src/main/java/net/sourceforge/pmd/cpd): Tokens, TokenEntry,
// MatchAlgorithm, MatchCollector, Match and Mark.  The names of the Java
// classes and methods are kept.

// tokenEntry is TokenEntry.  Its index is its position in tokenSet.entries.
type tokenEntry struct {
	// identifier is the id of the token's image; 0 marks the end of a
	// file (TokenEntry.EOF).
	identifier int32
	file       int32

	beginLine, beginColumn, endLine, endColumn int32
}

func (t *tokenEntry) isEOF() bool { return t.identifier == 0 }

// tokenSet is Tokens: the tokens of all files of one language, each file
// followed by an EOF entry, and the ids of the images.
type tokenSet struct {
	entries    []tokenEntry
	images     map[string]int32
	curImageID int32
}

func newTokenSet() *tokenSet {
	return &tokenSet{images: map[string]int32{}, curImageID: 1}
}

// imageID is getImageId: images get ids in the order they first occur.
func (t *tokenSet) imageID(image string) int32 {
	if id, ok := t.images[image]; ok {
		return id
	}
	id := t.curImageID
	t.curImageID++
	t.images[image] = id
	return id
}

// fileToken is a token that a lexer recorded, with the id of its image
// among the images of its file.
type fileToken struct {
	image                                      int32
	beginLine, beginColumn, endLine, endColumn int32
}

// tokenFactory is the TokenFactory of Tokens.factoryForFile.  It keeps
// the tokens of one file, with ids of their images that are local to the
// file; tokenSet.addFile adds them when the file was read without error.
// PMD adds the tokens as they come and removes them, and the image ids
// they created, when the file fails (Tokens.State), which gives the same
// ids.
type tokenFactory struct {
	tokens []fileToken
	images []string
	ids    map[string]int32
}

// recordToken adds a token with 1-based coordinates.
func (f *tokenFactory) recordToken(image string, beginLine, beginColumn, endLine, endColumn int) {
	id, ok := f.ids[image]
	if !ok {
		if f.ids == nil {
			f.ids = map[string]int32{}
		}
		id = int32(len(f.images))
		f.ids[image] = id
		f.images = append(f.images, image)
	}
	f.tokens = append(f.tokens, fileToken{image: id, beginLine: int32(beginLine),
		beginColumn: int32(beginColumn), endLine: int32(endLine), endColumn: int32(endColumn)})
}

// addFile adds the tokens of a file followed by its EOF entry, which is
// at the end of its last token (TokenFactory.close).  Images get their
// ids in the order in which they first occur.
func (t *tokenSet) addFile(file int32, f *tokenFactory) {
	global := make([]int32, len(f.images))
	for _, ft := range f.tokens {
		id := global[ft.image]
		if id == 0 {
			id = t.imageID(f.images[ft.image])
			global[ft.image] = id
		}
		t.entries = append(t.entries, tokenEntry{identifier: id, file: file,
			beginLine: ft.beginLine, beginColumn: ft.beginColumn, endLine: ft.endLine, endColumn: ft.endColumn})
	}
	eof := tokenEntry{file: file, beginLine: 1, beginColumn: 1, endLine: 1, endColumn: 1}
	if len(f.tokens) > 0 {
		last := f.tokens[len(f.tokens)-1]
		eof.beginLine, eof.beginColumn = last.endLine, last.endColumn
		eof.endLine, eof.endColumn = last.endLine, last.endColumn
	}
	t.entries = append(t.entries, eof)
}

// match is Match: a block of tokenCount tokens that occurs at each mark.
// marks holds the indexes of the first token of each occurrence, in
// ascending order (Match keeps its marks in a TreeSet ordered by index).
type match struct {
	tokenCount int
	marks      []int
}

func (m *match) addMark(index int) {
	i, found := slices.BinarySearch(m.marks, index)
	if !found {
		m.marks = slices.Insert(m.marks, i, index)
	}
}

const matchModulus = 37

// findMatches is MatchAlgorithm.findMatches: the matches of at least
// minTileSize tokens, sorted by decreasing token count and then by the
// index of their first mark.  phaseUpdate receives CPDListener's phases.
func findMatches(tokens *tokenSet, minTileSize int, phaseUpdate func(phase int)) []*match {
	code := tokens.entries
	collector := &matchCollector{code: code, minTileSize: minTileSize, matchTree: map[int][]*match{}}

	// PMD hashes all windows and then collects the groups; the phases are
	// reported in the same order.
	phaseUpdate(phaseHash)
	phaseUpdate(phaseMatch)
	hashGroups(code, minTileSize, collector.collect)

	phaseUpdate(phaseGrouping)
	matches := collector.matches()
	sort.SliceStable(matches, func(i, j int) bool {
		a, b := matches[i], matches[j]
		if a.tokenCount != b.tokenCount {
			return a.tokenCount > b.tokenCount
		}
		return a.marks[0] < b.marks[0]
	})
	phaseUpdate(phaseDone)
	return matches
}

// hashGroups is MatchAlgorithm.hash: it computes the rolling hash of each
// window of minTileSize tokens that does not cross the end of a file and
// calls collect for each group of windows with the same hash that has
// more than one member, with the indexes of its windows in ascending
// order.  PMD's map treats tokens with the same hash as equal keys, so a
// group can hold windows whose tokens differ; MatchCollector compares the
// tokens.  The order in which groups are collected does not change the
// matches: each token index belongs to one group, and MatchCollector keeps
// its state per index.  The groups are found by sorting the windows by
// hash and index, which for the tens of millions of tokens of large
// projects is faster than PMD's hash map.
func hashGroups(code []tokenEntry, minTileSize int, collect func(group []int)) {
	lastMod := int32(1)
	for base, n := int32(matchModulus), minTileSize; n > 0; n >>= 1 {
		if n&1 == 1 {
			lastMod *= base
		}
		base *= base
	}
	keys := make([]uint64, 0, len(code))
	lastHash := int32(0)
	for i := len(code) - 1; i >= 0; i-- {
		token := &code[i]
		if !token.isEOF() {
			last := code[i+minTileSize].identifier
			lastHash = matchModulus*lastHash + token.identifier - lastMod*last
			keys = append(keys, uint64(uint32(lastHash))<<32|uint64(i))
		} else {
			lastHash = 0
			for end := max(0, i-minTileSize+1); i > end; i-- {
				token = &code[i-1]
				lastHash = matchModulus*lastHash + token.identifier
				if token.isEOF() {
					break
				}
			}
		}
	}
	radixSort(keys)
	var group []int
	for start := 0; start < len(keys); {
		end := start + 1
		for end < len(keys) && keys[end]>>32 == keys[start]>>32 {
			end++
		}
		if end-start > 1 {
			group = group[:0]
			for _, k := range keys[start:end] {
				group = append(group, int(uint32(k)))
			}
			collect(group)
		}
		start = end
	}
}

// radixSort sorts the keys in ascending order, sixteen bits at a time.
func radixSort(keys []uint64) {
	if len(keys) < 2 {
		return
	}
	buf := make([]uint64, len(keys))
	var counts [1 << 16]int
	src, dst := keys, buf
	for shift := uint(0); shift < 64; shift += 16 {
		counts = [1 << 16]int{}
		for _, k := range src {
			counts[(k>>shift)&0xFFFF]++
		}
		if counts[(src[0]>>shift)&0xFFFF] == len(src) {
			continue
		}
		sum := 0
		for i, c := range counts {
			counts[i] = sum
			sum += c
		}
		for _, k := range src {
			d := (k >> shift) & 0xFFFF
			dst[counts[d]] = k
			counts[d]++
		}
		src, dst = dst, src
	}
	if &src[0] != &keys[0] {
		copy(keys, src)
	}
}

// matchCollector is MatchCollector.  Its tokenMatchSets, the BitSet of
// the token indexes each token was matched with, only ever relate the
// members of one group of marks, so they are kept per group: sets[i] is
// the set of the group's i-th mark, with bit k for its k-th mark, and
// mins[i] the smallest member or -1; both are nil until the group
// reports a match.
type matchCollector struct {
	code        []tokenEntry
	minTileSize int
	matchTree   map[int][]*match

	marks []int
	sets  [][]uint64
	mins  []int
}

func (c *matchCollector) collect(marks []int) {
	c.marks = marks
	c.sets, c.mins = nil, nil
	skipped := 0
	for i := 0; i < len(marks)-1; i += skipped + 1 {
		skipped = 0
		mark1 := marks[i]
		for j := i + 1; j < len(marks); j++ {
			mark2 := marks[j]
			diff := mark1 - mark2
			if -diff < c.minTileSize {
				skipped++
				continue
			}
			if c.hasPreviousDupe(mark1, mark2) {
				continue
			}
			dupes := c.countDuplicateTokens(mark1, mark2)
			if dupes < c.minTileSize {
				continue
			}
			// The blocks overlap.
			if diff+dupes >= 1 {
				continue
			}
			c.reportMatch(i, j, dupes)
		}
	}
}

func (c *matchCollector) isRegistered(i, j int) bool {
	if c.sets == nil {
		return false
	}
	set := c.sets[i]
	return set != nil && set[j/64]&(1<<(j%64)) != 0
}

// register adds j to the set of i.  The sets of a group are made when
// the group reports its first match.
func (c *matchCollector) register(i, j int) {
	if c.sets == nil {
		c.sets = make([][]uint64, len(c.marks))
		c.mins = make([]int, len(c.marks))
		for k := range c.mins {
			c.mins[k] = -1
		}
	}
	if c.sets[i] == nil {
		c.sets[i] = make([]uint64, (len(c.marks)+63)/64)
	}
	c.sets[i][j/64] |= 1 << (j % 64)
	if c.mins[i] < 0 || j < c.mins[i] {
		c.mins[i] = j
	}
}

// reportMatch reports the match of dupes tokens at the group's marks i
// and j.
func (c *matchCollector) reportMatch(i, j, dupes int) {
	mark1, mark2 := c.marks[i], c.marks[j]
	if c.isRegistered(i, j) {
		return
	}
	lowestKey := mark1
	if c.mins != nil && c.mins[i] >= 0 && c.marks[c.mins[i]] < lowestKey {
		lowestKey = c.marks[c.mins[i]]
	}
	matches := c.matchTree[lowestKey]
	for k := 0; k < len(matches); k++ {
		m := matches[k]
		for _, other := range m.marks {
			if other == mark1 {
				continue
			}
			if other < mark2 && other+m.tokenCount >= mark2+dupes {
				// The new match is contained in this one.
				c.matchTree[lowestKey] = matches
				return
			} else if mark2 < other && mark2+dupes >= other+m.tokenCount {
				// This match is contained in the new one.  The list
				// is stored back on every return, as Java removes the
				// match from the list that the tree holds.
				matches = slices.Delete(matches, k, k+1)
				k--
				break
			} else if dupes == m.tokenCount {
				// Both lists are sorted, so the positions of the marks
				// are found in one pass.
				pos := 0
				for _, o := range m.marks {
					for c.marks[pos] != o {
						pos++
					}
					c.registerTokenMatch(pos, j)
				}
				m.addMark(mark2)
				c.matchTree[lowestKey] = matches
				return
			}
		}
	}
	c.matchTree[lowestKey] = append(matches, &match{tokenCount: dupes, marks: []int{mark1, mark2}})
	c.registerTokenMatch(i, j)
}

func (c *matchCollector) registerTokenMatch(i, j int) {
	c.register(i, j)
	c.register(j, i)
}

// matches is getMatches: the matches in the order of their keys.
func (c *matchCollector) matches() []*match {
	keys := make([]int, 0, len(c.matchTree))
	for k := range c.matchTree {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	var result []*match
	for _, k := range keys {
		result = append(result, c.matchTree[k]...)
	}
	return result
}

func (c *matchCollector) hasPreviousDupe(mark1, mark2 int) bool {
	return mark1 != 0 && !c.matchEnded(mark1-1, mark2-1)
}

func (c *matchCollector) countDuplicateTokens(mark1, mark2 int) int {
	index := 0
	for !c.matchEnded(mark1+index, mark2+index) {
		index++
	}
	return index
}

func (c *matchCollector) matchEnded(i1, i2 int) bool {
	t1, t2 := &c.code[i1], &c.code[i2]
	return t1.identifier != t2.identifier || t1.isEOF() || t2.isEOF()
}

// CPDListener's phases.
const (
	phaseInit     = 0
	phaseHash     = 1
	phaseMatch    = 2
	phaseGrouping = 3
	phaseDone     = 4
)
