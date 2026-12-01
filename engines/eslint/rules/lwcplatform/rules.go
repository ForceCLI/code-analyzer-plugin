// Package lwcplatform ports the rules of @lwc/eslint-plugin-lwc-platform
// 6.3.0 that code analyzer's LWC configuration turns on, and
// no-dynamic-import, no-dynamic-import-relative-path-string and
// valid-offline-wire, which a user configuration can turn on. The rules
// report literal messages, as upstream's do, except
// valid-dynamic-import-hint and valid-offline-wire, whose messages come
// from the catalog.
package lwcplatform

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
)

// Rules maps the names of the ported rules to their create functions.
var Rules = map[string]func(*linter.RuleContext) linter.Listeners{
	"@lwc/lwc-platform/no-aura":                                       noAura,
	"@lwc/lwc-platform/no-aura-libs":                                  noAuraLibs,
	"@lwc/lwc-platform/no-community-import":                           sourcePrefixRule("@salesforce/community"),
	"@lwc/lwc-platform/no-create-context-provider":                    noMethodFromModule("createContextProvider", "lwc"),
	"@lwc/lwc-platform/no-deprecated-module-import":                   noDeprecatedModuleImport,
	"@lwc/lwc-platform/no-dynamic-import":                             noDynamicImport,
	"@lwc/lwc-platform/no-dynamic-import-relative-path-string":        noDynamicImportRelativePathString,
	"@lwc/lwc-platform/no-dynamic-import-identifier":                  noDynamicImportIdentifier,
	"@lwc/lwc-platform/no-inline-disable":                             noInlineDisable,
	"@lwc/lwc-platform/no-interop":                                    noAuraModule(auraInteropModule),
	"@lwc/lwc-platform/no-interop-create":                             noMethodFromModule("createComponent", auraInteropModule),
	"@lwc/lwc-platform/no-interop-dispatch":                           noMethodFromModule("dispatchGlobalEvent", auraInteropModule),
	"@lwc/lwc-platform/no-interop-execute":                            noMethodFromModule("executeGlobalController", auraInteropModule),
	"@lwc/lwc-platform/no-interop-execute-controller-with-client-def": noMethodFromModule("executeControllerWithClientSideActionDef", auraInteropModule),
	"@lwc/lwc-platform/no-interop-execute-privileged":                 noMethodFromModule("unstable_executeGlobalControllerPrivileged", auraInteropModule),
	"@lwc/lwc-platform/no-interop-execute-raw-response":               noMethodFromModule("executeGlobalControllerRawResponse", auraInteropModule),
	"@lwc/lwc-platform/no-interop-execute-with-callback":              noMethodFromModule("executeGlobalControllerWithCallback", auraInteropModule),
	"@lwc/lwc-platform/no-interop-get-event":                          noMethodFromModule("getEventDef", auraInteropModule),
	"@lwc/lwc-platform/no-interop-get-module":                         noMethodFromModule("getModule", auraInteropModule),
	"@lwc/lwc-platform/no-interop-is-external-definition":             noMethodFromModule("isExternalDefinition", auraInteropModule),
	"@lwc/lwc-platform/no-interop-load-definitions":                   noMethodFromModule("unstable_loadComponentDefs", auraInteropModule),
	"@lwc/lwc-platform/no-interop-module-instrumentation":             noAuraModule("aura-instrumentation"),
	"@lwc/lwc-platform/no-interop-module-storage":                     noAuraModule("aura-storage"),
	"@lwc/lwc-platform/no-interop-register":                           noMethodFromModule("registerModule", auraInteropModule),
	"@lwc/lwc-platform/no-interop-render":                             noMethodFromModule("renderComponent", auraInteropModule),
	"@lwc/lwc-platform/no-interop-sanitize":                           noMethodFromModule("sanitizeDOM", auraInteropModule),
	"@lwc/lwc-platform/no-lds-aura-controller-method":                 noMethodFromModule("UnstableAuraControllerMethod", "force/ldsAuraControllerMethod"),
	"@lwc/lwc-platform/no-process-env":                                noProcessEnv,
	"@lwc/lwc-platform/no-restricted-namespaces":                      noRestrictedNamespaces,
	"@lwc/lwc-platform/no-site-import":                                sourcePrefixRule("@salesforce/site"),
	"@lwc/lwc-platform/no-wire-service":                               noWireService,
	"@lwc/lwc-platform/valid-dynamic-import-hint":                     validDynamicImportHint,
	"@lwc/lwc-platform/valid-offline-wire":                            validOfflineWire,
}
