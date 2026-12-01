package reactcompiler

import (
	"fmt"
	"testing"
)

func TestDisjointSet_unions_sets_and_builds_them_in_the_order_of_their_first_items(t *testing.T) {
	s := NewDisjointSet[string]()
	s.Union([]string{"a", "b"})
	s.Union([]string{"c"})
	s.Union([]string{"d", "b"})
	s.Union([]string{"c", "e"})
	// The root of a union is that of its first item; the set of b joins
	// it.
	if root, _ := s.Find("b"); root != "d" {
		t.Errorf("root of b is %q, want d", root)
	}
	if !s.Has("e") || s.Has("f") || s.Size() != 5 {
		t.Errorf("Has(e) %v, Has(f) %v, Size %d", s.Has("e"), s.Has("f"), s.Size())
	}
	var got []string
	for _, set := range s.BuildSets() {
		got = append(got, fmt.Sprint(set.Values()))
	}
	if want := []string{"[a b d]", "[c e]"}; fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("sets %v, want %v", got, want)
	}
}

func TestDisjointSet_union_of_no_items_raises_an_invariant(t *testing.T) {
	err := RecoverCompilerError(func() { NewDisjointSet[int]().Union(nil) })
	if err == nil || err.Details[0].Reason() != "Expected set to be non-empty" {
		t.Errorf("error %v", err)
	}
}
