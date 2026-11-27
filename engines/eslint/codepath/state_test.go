package codepath

import "testing"

func TestRemoveFromSlice_removes_the_last_element_when_the_value_is_missing(t *testing.T) {
	a, b, c, missing := &CodePathSegment{ID: "a"}, &CodePathSegment{ID: "b"}, &CodePathSegment{ID: "c"}, &CodePathSegment{ID: "x"}
	ids := func(segments []*CodePathSegment) []string {
		var out []string
		for _, s := range segments {
			out = append(out, s.ID)
		}
		return out
	}
	cases := []struct {
		name     string
		elements []*CodePathSegment
		value    *CodePathSegment
		want     []string
	}{
		{"present", []*CodePathSegment{a, b, c}, b, []string{"a", "c"}},
		{"missing", []*CodePathSegment{a, b, c}, missing, []string{"a", "b"}},
		{"empty", []*CodePathSegment{}, missing, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ids(removeFromSlice(c.elements, c.value)); !equalStrings(got, c.want) {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestMakeUnreachableWithoutRange_takes_ids_without_linking_segments(t *testing.T) {
	g := newIDGenerator("s1_")
	fc := newRootForkContext(g)
	segments := fc.makeUnreachableWithoutRange()
	if len(segments) != 1 || segments[0].ID != "s1_2" || len(segments[0].AllPrevSegments) != 0 || segments[0].Reachable {
		t.Errorf("unexpected segments %+v", segments)
	}
	if len(fc.head()[0].AllNextSegments) != 0 {
		t.Error("head segment was linked")
	}
}
