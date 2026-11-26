package jsregex

import (
	"sort"
	"sync"
	"unicode"
)

// Characters whose String.prototype.toUpperCase result is longer than one
// code unit (the unconditional mappings of SpecialCasing.txt).  For these
// the Canonicalize operation of the ECMAScript specification returns the
// character unchanged.
var multiCharUppercase = charSet{
	{0x00DF, 0x00DF}, {0x0149, 0x0149}, {0x01F0, 0x01F0}, {0x0390, 0x0390},
	{0x03B0, 0x03B0}, {0x0587, 0x0587}, {0x1E96, 0x1E9A}, {0x1F50, 0x1F50},
	{0x1F52, 0x1F52}, {0x1F54, 0x1F54}, {0x1F56, 0x1F56}, {0x1F80, 0x1FAF},
	{0x1FB2, 0x1FB4}, {0x1FB6, 0x1FB7}, {0x1FBC, 0x1FBC}, {0x1FC2, 0x1FC4},
	{0x1FC6, 0x1FC7}, {0x1FCC, 0x1FCC}, {0x1FD2, 0x1FD3}, {0x1FD6, 0x1FD7},
	{0x1FE2, 0x1FE4}, {0x1FE6, 0x1FE7}, {0x1FF2, 0x1FF4}, {0x1FF6, 0x1FF7},
	{0x1FFC, 0x1FFC}, {0xFB00, 0xFB06}, {0xFB13, 0xFB17},
}

// canonicalizeNonUnicode is the Canonicalize operation for a pattern
// without the u or v flag: the upper case of the code unit when that is
// one code unit and does not map a non-ASCII character to ASCII.
func canonicalizeNonUnicode(c rune) rune {
	if c >= 0xD800 && c <= 0xDFFF || multiCharUppercase.contains(c) {
		return c
	}
	u := unicode.ToUpper(c)
	if u > 0xFFFF || c >= 128 && u < 128 {
		return c
	}
	return u
}

// simpleCaseFoldKey returns a key that is equal for two characters exactly
// when their simple case foldings (CaseFolding.txt statuses C and S) are
// equal, which is the Canonicalize operation for a pattern with the u or v
// flag.
func simpleCaseFoldKey(r rune) rune {
	if r == 0x130 || r == 0x131 {
		return r
	}
	return unicode.ToLower(unicode.ToUpper(r))
}

type caseGroups struct {
	// groups holds each set of two or more characters that match each
	// other without regard to case, each sorted.
	groups [][]rune
	// groupOf maps a character to its index in groups.
	groupOf map[rune]int
}

var (
	nonUnicodeGroupsOnce sync.Once
	nonUnicodeGroups     caseGroups
	unicodeGroupsOnce    sync.Once
	unicodeGroups        caseGroups
)

func buildCaseGroups(candidates []rune, key func(rune) rune) caseGroups {
	byKey := map[rune]map[rune]bool{}
	for _, r := range candidates {
		k := key(r)
		if byKey[k] == nil {
			byKey[k] = map[rune]bool{}
		}
		byKey[k][r] = true
	}
	var g caseGroups
	g.groupOf = map[rune]int{}
	keys := make([]rune, 0, len(byKey))
	for k := range byKey {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	for _, k := range keys {
		members := byKey[k]
		if len(members) < 2 {
			continue
		}
		group := make([]rune, 0, len(members))
		for r := range members {
			group = append(group, r)
		}
		sort.Slice(group, func(i, j int) bool { return group[i] < group[j] })
		for _, r := range group {
			g.groupOf[r] = len(g.groups)
		}
		g.groups = append(g.groups, group)
	}
	return g
}

func caseGroupsFor(unicodeMode bool) *caseGroups {
	if unicodeMode {
		unicodeGroupsOnce.Do(func() {
			var candidates []rune
			for _, cr := range unicode.CaseRanges {
				for r := rune(cr.Lo); r <= rune(cr.Hi); r++ {
					candidates = append(candidates, r, unicode.ToUpper(r), unicode.ToLower(r), simpleCaseFoldKey(r))
				}
			}
			unicodeGroups = buildCaseGroups(candidates, simpleCaseFoldKey)
		})
		return &unicodeGroups
	}
	nonUnicodeGroupsOnce.Do(func() {
		candidates := make([]rune, 0, 0x10000)
		for r := rune(0); r <= 0xFFFF; r++ {
			candidates = append(candidates, r)
		}
		nonUnicodeGroups = buildCaseGroups(candidates, canonicalizeNonUnicode)
	})
	return &nonUnicodeGroups
}

// caseClosure adds to s every character that matches a character of s
// without regard to case.
func caseClosure(s charSet, unicodeMode bool) charSet {
	g := caseGroupsFor(unicodeMode)
	var extra []runeRange
	for _, group := range g.groups {
		found := false
		for _, r := range group {
			if s.contains(r) {
				found = true
				break
			}
		}
		if !found {
			continue
		}
		for _, r := range group {
			extra = append(extra, runeRange{r, r})
		}
	}
	if len(extra) == 0 {
		return s
	}
	return s.union(normalize(extra))
}

// caseVariants returns the characters that match r without regard to case,
// including r.
func caseVariants(r rune, unicodeMode bool) charSet {
	g := caseGroupsFor(unicodeMode)
	i, ok := g.groupOf[r]
	if !ok {
		return singleChar(r)
	}
	var ranges []runeRange
	for _, m := range g.groups[i] {
		ranges = append(ranges, runeRange{m, m})
	}
	return normalize(ranges)
}
