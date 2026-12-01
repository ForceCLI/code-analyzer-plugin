package babel

// File is what @babel/core's File gives the plugins of a transform: the
// AST, the program path and the program scope.
type File struct {
	// AST is the File node.
	AST  *Node
	Code string
	// Path is the path of the Program and Scope its scope.
	Path  *NodePath
	Scope *Scope
	hub   *Hub
	cache *traverseCache
}

// NewFile does what @babel/core's transformFromAstSync does before any
// plugin runs: the File constructor creates the program path
// (NodePath.get({hub, parentPath: null, parent: file, container: file, key:
// 'program'}).setContext()), which crawls the scope of the whole program.
// It returns the error that the crawl throws, such as Babel's
// `Duplicate declaration "x"`.
//
// @babel/core first clones the AST (cloneInputAst); the clone makes no
// difference to the result, so the given nodes are used.
func NewFile(ast *Node, code string) (*File, error) {
	f := &File{AST: ast, Code: code, cache: newTraverseCache()}
	f.hub = &Hub{File: f}
	err := CatchTraverseError(func() {
		f.Path = getPath(f.cache, f.hub, nil, ast, pathKey{key: "program"}).setContext(nil)
		f.Scope = f.Path.Scope
	})
	if err != nil {
		return nil, err
	}
	return f, nil
}

// Traverse is traverse(file.ast, visitor, file.scope), the traversal that
// @babel/core runs with the visitors of the plugins. A plugin's Program
// visitor gets f.Path.
func (f *File) Traverse(v *Visitor, state any) {
	traverse(f.cache, f.AST, v, f.Scope, state, nil)
}
