package rules

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// This file ports net.sourceforge.pmd.lang.apex.rule.internal.Helper.

// anyMethod is Helper.ANY_METHOD.
const anyMethod = "*"

// dmlKinds are the kinds of the DML statements.
var dmlKinds = []string{
	"DmlUpsertStatement", "DmlUpdateStatement", "DmlUndeleteStatement",
	"DmlMergeStatement", "DmlInsertStatement", "DmlDeleteStatement",
}

// isTestMethodOrClass is Helper.isTestMethodOrClass: a ModifierNode child
// of the node is a test (@IsTest or testMethod).
func isTestMethodOrClass(n *apex.Node) bool {
	for _, m := range n.ChildrenOf("ModifierNode") {
		if m.BoolAttr("Test") {
			return true
		}
	}
	return false
}

// foundAnySOQLorSOSL is Helper.foundAnySOQLorSOSL.
func foundAnySOQLorSOSL(n *apex.Node) bool {
	return n.HasDescendant("SoqlExpression") || n.HasDescendant("SoslExpression")
}

// foundAnyDML is Helper.foundAnyDML.
func foundAnyDML(n *apex.Node) bool {
	return n.HasDescendant(dmlKinds...)
}

// isDML reports "instanceof AbstractDmlStatement".
func isDML(n *apex.Node) bool { return n.Is(dmlKinds...) }

// isMethodNameOf is Helper.isMethodName(methodNode, className, methodName).
func isMethodNameOf(call *apex.Node, className, methodName string) bool {
	ref := call.FirstChild("ReferenceExpression")
	if ref == nil {
		return false
	}
	names := ref.ReferenceNames()
	return len(names) == 1 && strings.EqualFold(names[0], className) &&
		(methodName == anyMethod || isMethodName(call, methodName))
}

// isMethodName is Helper.isMethodName(m, methodName).
func isMethodName(call *apex.Node, methodName string) bool {
	return strings.EqualFold(call.Attr("MethodName"), methodName)
}

// isMethodCallChain is Helper.isMethodCallChain.
func isMethodCallChain(call *apex.Node, methodNames ...string) bool {
	methodName := methodNames[len(methodNames)-1]
	if isMethodName(call, methodName) {
		ref := call.FirstChild("ReferenceExpression")
		if ref != nil {
			nested := ref.FirstChild("MethodCallExpression")
			if nested != nil {
				return isMethodCallChain(nested, methodNames[:len(methodNames)-1]...)
			}
			if len(methodNames)-1 == 1 {
				return isMethodNameOf(call, methodNames[0], methodName)
			}
		}
	}
	return false
}

// fqVariableName is Helper.getFQVariableName for the node kinds it has an
// overload for.
func fqVariableName(n *apex.Node) string {
	switch n.Kind {
	case "VariableExpression":
		objectName := ""
		if ref := n.FirstChild("ReferenceExpression"); ref != nil {
			if names := ref.ReferenceNames(); len(names) == 1 {
				objectName = names[0] + "."
			}
		}
		return n.DefiningType() + ":" + objectName + n.Image()
	case "Field":
		return n.DefiningType() + ":" + n.Attr("Name")
	case "NewKeyValueObjectExpression", "NewObjectExpression":
		return n.DefiningType() + ":" + n.Attr("Type")
	}
	// VariableDeclaration, FieldDeclaration and Parameter.
	return n.DefiningType() + ":" + n.Image()
}

// isSystemLevelClass is Helper.isSystemLevelClass: the class implements
// Queueable, Database.Batchable or InstallHandler (in any case).
func isSystemLevelClass(class *apex.Node) bool {
	for _, name := range class.ListAttr("InterfaceNames") {
		switch strings.ToLower(name) {
		case "queueable", "database.batchable", "installhandler":
			return true
		}
	}
	return false
}

// isAnyDatabaseMethodCall is Helper.isAnyDatabaseMethodCall.
func isAnyDatabaseMethodCall(call *apex.Node) bool {
	return isMethodNameOf(call, "Database", anyMethod)
}

// mapKeyType is Helper.getMapKeyType: the key type of a Map<K, V> type
// name, or "" with ok false.
func mapKeyType(typeName string) (string, bool) {
	t := JavaTrim(typeName)
	if !strings.HasPrefix(t, "Map<") {
		return "", false
	}
	start := strings.IndexByte(t, '<')
	depth := 1
	i := start + 1
	keyStart := i
	for i < len(t) && depth > 0 {
		switch t[i] {
		case '<':
			depth++
		case '>':
			depth--
		case ',':
			if depth == 1 {
				return JavaTrim(t[keyStart:i]), true
			}
		}
		i++
	}
	return "", false
}
