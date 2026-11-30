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

// GetSymbolAtLocation is the parser services' getSymbolAtLocation.
func (s *Services) GetSymbolAtLocation(n ast.Node) *tsapi.Symbol {
	return s.Checker().GetSymbolAtLocation(s.ESTreeNodeToTSNode(n))
}
