package vf

import "testing"

// The cases of PMD's OpenTagRegisterTest.

type registerTest struct {
	p *parser
}

func newRegisterTest() *registerTest { return &registerTest{p: &parser{}} }

func (r *registerTest) element(name string) *Node {
	n := &Node{Kind: Element, Name: name}
	return n
}

func (r *registerTest) open(n *Node)  { r.p.openTag(n) }
func (r *registerTest) close(n *Node) { r.p.closeTag(n.Name) }
func expectUnclosed(t *testing.T, n *Node, want bool) {
	t.Helper()
	if n.Unclosed != want {
		t.Errorf("%s: unclosed %v, want %v", n.Name, n.Unclosed, want)
	}
}

// <a> <b> </a>
func TestOpenTagRegister_marks_an_element_closed_by_its_parent_unclosed(t *testing.T) {
	r := newRegisterTest()
	a, b := r.element("a"), r.element("b")
	r.open(a)
	r.open(b)
	r.close(a)
	expectUnclosed(t, a, false)
	expectUnclosed(t, b, true)
}

// <a> <b> <b> </a>
func TestOpenTagRegister_marks_nested_elements_closed_by_their_ancestor_unclosed(t *testing.T) {
	r := newRegisterTest()
	a, b, b2 := r.element("a"), r.element("b"), r.element("b")
	r.open(a)
	r.open(b)
	r.open(b2)
	r.close(a)
	expectUnclosed(t, a, false)
	expectUnclosed(t, b, true)
	expectUnclosed(t, b2, true)
}

// <x> <a> <b> <b> </x> </a> </x>
func TestOpenTagRegister_ignores_end_tags_of_elements_closed_before(t *testing.T) {
	r := newRegisterTest()
	x, a, b, b2 := r.element("x"), r.element("a"), r.element("b"), r.element("b")
	r.open(x)
	r.open(a)
	r.open(b)
	r.open(b2)
	r.close(x)
	r.close(a)
	r.close(b)
	r.close(x)
	expectUnclosed(t, x, false)
	expectUnclosed(t, a, true)
	expectUnclosed(t, b, true)
	expectUnclosed(t, b2, true)
}

// <x> <a> <b> <b> </z> </a> </x>
func TestOpenTagRegister_closes_elements_after_an_end_tag_without_a_start_tag(t *testing.T) {
	r := newRegisterTest()
	x, a, b, b2, z := r.element("x"), r.element("a"), r.element("b"), r.element("b"), r.element("z")
	r.open(x)
	r.open(a)
	r.open(b)
	r.open(b2)
	r.close(z)
	r.close(a)
	r.close(x)
	expectUnclosed(t, x, false)
	expectUnclosed(t, a, false)
	expectUnclosed(t, b, true)
	expectUnclosed(t, b2, true)
}

// <a> <x> <a> <b> <b> </z> </a> </x>
func TestOpenTagRegister_closes_the_most_recent_element_of_the_name(t *testing.T) {
	r := newRegisterTest()
	a, x, a2, b, b2, z := r.element("a"), r.element("x"), r.element("a"), r.element("b"), r.element("b"), r.element("z")
	r.open(a)
	r.open(x)
	r.open(a2)
	r.open(b)
	r.open(b2)
	r.close(z)
	r.close(a2)
	r.close(x)
	expectUnclosed(t, a, true)
	expectUnclosed(t, x, false)
	expectUnclosed(t, a2, false)
	expectUnclosed(t, b, true)
	expectUnclosed(t, b2, true)
}
