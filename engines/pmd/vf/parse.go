package vf

// Parse parses the text of a Visualforce file, normalized as PMD
// normalizes it (NormalizeText), into PMD's tree, without data types. The
// error is a *LexError or a *ParseError.
func Parse(text string) (root *Node, err error) {
	doc := newDocument(text)
	p := newParser(doc)
	defer func() {
		if r := recover(); r != nil {
			a, ok := r.(abort)
			if !ok {
				panic(r)
			}
			root, err = nil, a.err
		}
	}()
	root = p.CompilationUnit()
	setCoordinates(root)
	return root, nil
}

func setCoordinates(n *Node) {
	n.BeginLine, n.BeginColumn, n.EndLine, n.EndColumn = n.doc.location(n.First.Start, n.Last.End)
	for _, c := range n.Children {
		setCoordinates(c)
	}
}

// openTag is OpenTagRegister.openTag: the element is registered when its
// start tag is read, whether or not it ends with "/>".
func (p *parser) openTag(n *Node) {
	p.tagRegister = append(p.tagRegister, n)
}

// closeTag is OpenTagRegister.closeTag: it looks for the most recently
// registered element of the name (case-sensitive). When it finds one, that
// element is closed and not empty, the elements registered after it are
// marked empty, and unclosed unless they were empty, and all of them are
// removed from the register. It reports whether it found one.
func (p *parser) closeTag(name string) bool {
	found := -1
	for i := len(p.tagRegister) - 1; i >= 0; i-- {
		if p.tagRegister[i].Name == name {
			found = i
			break
		}
	}
	if found < 0 {
		// The elements were marked as they were passed, as the Java
		// loop marks them, but stay registered.
		for _, e := range p.tagRegister {
			if !e.Empty {
				e.Unclosed = true
			}
			e.Empty = true
		}
		return false
	}
	for _, e := range p.tagRegister[found+1:] {
		if !e.Empty {
			e.Unclosed = true
		}
		e.Empty = true
	}
	e := p.tagRegister[found]
	e.Unclosed = false
	e.Empty = false
	p.tagRegister = p.tagRegister[:found]
	return true
}
