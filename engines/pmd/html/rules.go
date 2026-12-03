package html

// The Java rules of PMD 7.29.0's HTML category bestpractices
// (pmd-html/src/main/java/net/sourceforge/pmd/lang/html/rule/
// bestpractices/UnnecessaryTypeAttributeRule.java and
// UseAltAttributeForImagesRule.java, BSD-style license). Each returns the
// nodes the rule reports with the rule's message.

import "strings"

// Elements returns the element nodes of the tree in document order.
func Elements(root *Node) []*Node {
	var out []*Node
	var walk func(n *Node)
	walk = func(n *Node) {
		if n.Type == ElementNode {
			out = append(out, n)
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
	return out
}

// UnnecessaryTypeAttribute is UnnecessaryTypeAttributeRule: a script
// element with a type attribute, and a link element with a type attribute
// and rel "stylesheet". Element and attribute names and the value of rel
// are compared ignoring case.
func UnnecessaryTypeAttribute(root *Node) []*Node {
	var out []*Node
	for _, n := range Elements(root) {
		switch {
		case strings.EqualFold(n.Name, "link"):
			rel, _ := n.Attribute("rel")
			if n.HasAttribute("type") && strings.EqualFold(rel, "stylesheet") {
				out = append(out, n)
			}
		case strings.EqualFold(n.Name, "script"):
			if n.HasAttribute("type") {
				out = append(out, n)
			}
		}
	}
	return out
}

// UseAltAttributeForImages is UseAltAttributeForImagesRule: an img
// element without an alt attribute. PMD selects only elements named "img"
// in lower case (RuleTargetSelector.forXPathNames); the port selects the
// name in any case, as the rule compares the attribute's name ignoring
// case (PORT_NOTES.md, "Upstream bugs not reproduced").
func UseAltAttributeForImages(root *Node) []*Node {
	var out []*Node
	for _, n := range Elements(root) {
		if strings.EqualFold(n.Name, "img") && !n.HasAttribute("alt") {
			out = append(out, n)
		}
	}
	return out
}
