// Package typeinfo gives typescript-eslint's typed rules the parser
// services of typescript-eslint's project service: the TypeScript program
// of the file's project, its type checker, and the maps between the
// ESTree nodes that skyfire gives the file and TypeScript's syntax tree of
// it.
package typeinfo

import (
	"sync"

	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// ServicesKey is the key of the Services in SourceCode.ParserServices.
const ServicesKey = "typeinfo"

// ConfigKey is the key, in SourceCode.ParserServices, of the configuration
// file of the project that the project service gives a TypeScript file.
const ConfigKey = "typeinfo.config"

// Services are the parser services of a file with type information.
type Services struct {
	Program *tsapi.Program
	File    *tsapi.SourceFile
	program *ast.Program
	text    string

	mu      sync.Mutex
	checker *tsapi.Checker
	release func()
	nodes   *nodeMap
}

// NewServices returns the services of a file of a program. text is the
// text the ESTree program was parsed from, without a byte order mark.
func NewServices(program *tsapi.Program, file *tsapi.SourceFile, tree *ast.Program, text string) *Services {
	return &Services{Program: program, File: file, program: tree, text: text}
}

// Checker returns the type checker of the file. The first call acquires
// it from the program; Close releases it.
func (s *Services) Checker() *tsapi.Checker {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.checker == nil {
		s.checker, s.release = s.Program.Checker(s.File)
	}
	return s.checker
}

// Close releases the checker.
func (s *Services) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.release != nil {
		s.release()
		s.release = nil
		s.checker = nil
	}
}

func (s *Services) nodeMap() *nodeMap {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.nodes == nil {
		s.nodes = newNodeMap(s.program, s.File, s.text)
	}
	return s.nodes
}

// ESTreeNodeToTSNode is esTreeNodeToTSNodeMap.get: the TypeScript node
// that typescript-estree converts to the ESTree node, or nil.
func (s *Services) ESTreeNodeToTSNode(n ast.Node) *tsapi.Node {
	return s.nodeMap().esToTS[n]
}

// TSNodeToESTreeNode is tsNodeToESTreeNodeMap.get: the outermost ESTree
// node converted from the TypeScript node, or nil.
func (s *Services) TSNodeToESTreeNode(t *tsapi.Node) ast.Node {
	return s.nodeMap().tsToES[t]
}

// GetTypeAtLocation is the parser services' getTypeAtLocation: the type
// of the TypeScript node of an ESTree node.
func (s *Services) GetTypeAtLocation(n ast.Node) *tsapi.Type {
	return s.Checker().GetTypeAtLocation(s.ESTreeNodeToTSNode(n))
}

// GetSymbolAtLocation is the parser services' getSymbolAtLocation. The
// `import` of `import.meta` and the `new` of `new.target` have no
// TypeScript node (see the node maps in PORT_NOTES.md) and no symbol;
// TypeScript 5.9 gives them the transient symbol of a synthetic type
// (ImportMetaExpression, NewTargetExpression), which has no declarations,
// and TypeScript 7's checkMetaPropertyKeyword gives the error type.
func (s *Services) GetSymbolAtLocation(n ast.Node) *tsapi.Symbol {
	t := s.ESTreeNodeToTSNode(n)
	if t == nil {
		return nil
	}
	return s.Checker().GetSymbolAtLocation(t)
}

// GetTypeFromTypeNode is the parser services' getTypeFromTypeNode: the
// type of the TypeScript node of an ESTree type node.
func (s *Services) GetTypeFromTypeNode(n ast.Node) *tsapi.Type {
	return s.Checker().GetTypeFromTypeNode(s.ESTreeNodeToTSNode(n))
}

// GetContextualType is the parser services' getContextualType: the
// contextual type of the TypeScript node of an ESTree expression, or nil.
func (s *Services) GetContextualType(n ast.Node) *tsapi.Type {
	return s.Checker().GetContextualType(s.ESTreeNodeToTSNode(n), tsapi.ContextFlagsNone)
}

// GetResolvedSignature is the parser services' getResolvedSignature: the
// signature that the TypeScript node of an ESTree call, new or tagged
// template expression resolves to, or nil.
func (s *Services) GetResolvedSignature(n ast.Node) *tsapi.Signature {
	return s.Checker().GetResolvedSignature(s.ESTreeNodeToTSNode(n))
}
