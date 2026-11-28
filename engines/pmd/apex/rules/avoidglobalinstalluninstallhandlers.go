package rules

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// avoidGlobalInstallUninstallHandlers is GlobalInstallHandler
// (AppExchange): a global class that is not a test and implements
// InstallHandler or UninstallHandler (also with "System.", in any case).
type avoidGlobalInstallUninstallHandlers struct{}

func init() {
	Register(&Definition{
		Class: appExchangeClassPrefix + "GlobalInstallHandler",
		New:   func(Properties) (Rule, error) { return avoidGlobalInstallUninstallHandlers{}, nil },
	})
}

func (avoidGlobalInstallUninstallHandlers) Apply(root *apex.Node, ctx *Context) {
	for _, class := range root.DescendantsCrossing("UserClass") {
		if isTestMethodOrClass(class) {
			continue
		}
		global := class.Modifiers() != nil && class.Modifiers().BoolAttr("Global")
		for _, name := range class.ListAttr("InterfaceNames") {
			if (strings.EqualFold(name, "InstallHandler") || strings.EqualFold(name, "System.InstallHandler")) && global {
				ctx.AddViolationWithMessage(class, "Classes that extend InstallHandler should be public and not global")
				break
			}
			if (strings.EqualFold(name, "UninstallHandler") || strings.EqualFold(name, "System.UninstallHandler")) && global {
				ctx.AddViolationWithMessage(class, "Classes that extend UninstallHandler should be public and not global")
				break
			}
		}
	}
}
