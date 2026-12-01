package importplugin

import (
	"reflect"
	"sort"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// nodeKind returns node[key] for importKind and exportKind as the parser of
// the file gives it, with "" for undefined: Babel without the Flow or
// TypeScript plugins leaves both out.
func nodeKind(sc *linter.SourceCode, node ast.Node, key string) string {
	if node == nil {
		return ""
	}
	s, _ := sc.Property(node, key).(string)
	return s
}

// nodeIsNil reports whether a node is nil or a typed nil pointer.
func nodeIsNil(n ast.Node) bool {
	if n == nil {
		return true
	}
	rv := reflect.ValueOf(n)
	return rv.Kind() == reflect.Pointer && rv.IsNil()
}

// nodeParent returns the parent of a node, or nil.
func nodeParent(n ast.Node) ast.Node {
	if nodeIsNil(n) {
		return nil
	}
	p := n.GetParent()
	if nodeIsNil(p) {
		return nil
	}
	return p
}

// nodeHasBody ports node.body != null.
func nodeHasBody(n ast.Node) bool {
	v, ok := n.Prop("body")
	if !ok || v == nil {
		return false
	}
	switch b := v.(type) {
	case []ast.Node:
		return true
	case ast.Node:
		return !nodeIsNil(b)
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Map, reflect.Func:
		return !rv.IsNil()
	}
	return true
}

// nodeBody returns node.body when it is a list of statements.
func nodeBody(n ast.Node) ([]ast.Node, bool) {
	if nodeIsNil(n) {
		return nil, false
	}
	v, ok := n.Prop("body")
	if !ok {
		return nil, false
	}
	body, ok := v.([]ast.Node)
	return body, ok
}

// jsSlice ports String.prototype.slice for UTF-16 offsets.
func jsSlice(sc *linter.SourceCode, start, end int) string {
	length := sc.Length()
	norm := func(i int) int {
		if i < 0 {
			i += length
			if i < 0 {
				i = 0
			}
		}
		if i > length {
			i = length
		}
		return i
	}
	start, end = norm(start), norm(end)
	if start >= end {
		return ""
	}
	return sc.Slice(start, end)
}

// jsSubstring ports String.prototype.substring for UTF-16 offsets.
func jsSubstring(sc *linter.SourceCode, start, end int) string {
	length := sc.Length()
	start = min(max(start, 0), length)
	end = min(max(end, 0), length)
	if start > end {
		start, end = end, start
	}
	if start == end {
		return ""
	}
	return sc.Slice(start, end)
}

// jsUnitAt returns the UTF-16 code unit of the text at offset i, or -1.
func jsUnitAt(sc *linter.SourceCode, i int) int {
	if i < 0 || i >= sc.Length() {
		return -1
	}
	s := sc.Slice(i, i+1)
	if s == "" {
		return -1
	}
	r := []rune(s)[0]
	if r >= 0x10000 {
		// The first unit of a surrogate pair.
		return 0xD800 + ((int(r) - 0x10000) >> 10)
	}
	return int(r)
}

// jsTrimEnd ports String.prototype.trimEnd.
func jsTrimEnd(s string) string {
	return strings.TrimRightFunc(s, jsvalue.IsWhiteSpaceOrLineTerminator)
}

// jsIsBlank ports /^\s*$/.test(s).
func jsIsBlank(s string) bool {
	return strings.TrimFunc(s, jsvalue.IsWhiteSpaceOrLineTerminator) == ""
}

// v8V8Sort sorts items as V8's Array.prototype.sort does in Node.js 25:
// up to 7 items by binary insertion; up to 63 items by extending the
// first run (ascending, or strictly descending and then reversed) by
// binary insertion. The result differs from other stable sorts only for
// comparisons that are not consistent. Longer lists use a stable merge
// sort.
func v8V8Sort[T any](items []T, compare func(a, b T) float64) {
	n := len(items)
	if n < 2 {
		return
	}
	if n >= 64 {
		sort.SliceStable(items, func(i, j int) bool { return compare(items[i], items[j]) < 0 })
		return
	}
	if n <= 7 {
		v8BinaryInsertionSort(items, 1, compare)
		return
	}
	runLength := 2
	descending := compare(items[1], items[0]) < 0
	for idx := 2; idx < n; idx++ {
		order := compare(items[idx], items[idx-1])
		if descending {
			if order >= 0 {
				break
			}
		} else if order < 0 {
			break
		}
		runLength++
	}
	if descending {
		for i, j := 0, runLength-1; i < j; i, j = i+1, j-1 {
			items[i], items[j] = items[j], items[i]
		}
	}
	v8BinaryInsertionSort(items, runLength, compare)
}

// v8BinaryInsertionSort inserts items[start:] into the sorted items before
// them, after the last item that does not compare greater.
func v8BinaryInsertionSort[T any](items []T, start int, compare func(a, b T) float64) {
	for ; start < len(items); start++ {
		left, right := 0, start
		pivot := items[start]
		for left < right {
			mid := left + ((right - left) >> 1)
			if compare(pivot, items[mid]) < 0 {
				right = mid
			} else {
				left = mid + 1
			}
		}
		copy(items[left+1:start+1], items[left:start])
		items[left] = pivot
	}
}
