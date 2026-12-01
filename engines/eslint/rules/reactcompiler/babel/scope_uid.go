package babel

import (
	"regexp"
	"strconv"
)

// GenerateUid is scope.generateUid(name) of @babel/traverse 7.29.7: a name
// of the form _<name>, _<name>2, … that no label, binding, global or
// reference of the program uses, which it then records as a reference and
// a uid of the program scope. Babel's default name, for a call without an
// argument, is "temp"; pass it explicitly.
func (s *Scope) GenerateUid(name string) string {
	name = uidLeadingUnderscores.ReplaceAllString(Installed.ToIdentifier(name), "")
	name = uidTrailingDigits.ReplaceAllString(name, "")
	var uid string
	for i := 0; ; i++ {
		uid = "_" + name
		switch {
		case i >= 11:
			uid += strconv.Itoa(i - 1)
		case i >= 9:
			uid += strconv.Itoa(i - 9)
		case i >= 1:
			uid += strconv.Itoa(i + 1)
		}
		if !(s.HasLabel(uid) || s.HasBinding(uid) || s.HasGlobal(uid) || s.HasReference(uid)) {
			break
		}
	}
	program := s.GetProgramParent()
	program.References.Set(uid, true)
	program.Uids.Set(uid, true)
	return uid
}

// GenerateUidIdentifier is scope.generateUidIdentifier(name): an
// Identifier node, as @babel/types' identifier builder makes it, named by
// GenerateUid.
func (s *Scope) GenerateUidIdentifier(name string) *Node {
	return &Node{Type: "Identifier", Props: []Prop{{Key: "name", Value: s.GenerateUid(name)}}}
}

var (
	uidLeadingUnderscores = regexp.MustCompile(`^_+`)
	uidTrailingDigits     = regexp.MustCompile(`\d+$`)
)
