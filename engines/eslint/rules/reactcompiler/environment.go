package reactcompiler

import (
	"fmt"
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"
)

// ReactFunctionType is the kind of function being compiled: "Component",
// "Hook" or "Other".
type ReactFunctionType string

const (
	ReactFunctionComponent ReactFunctionType = "Component"
	ReactFunctionHook      ReactFunctionType = "Hook"
	ReactFunctionOther     ReactFunctionType = "Other"
)

// PrintFunctionType is the word for a function type in messages.
func PrintFunctionType(t ReactFunctionType) string {
	switch t {
	case ReactFunctionComponent:
		return "component"
	case ReactFunctionHook:
		return "hook"
	}
	return "function"
}

// CompilerOutputMode is the outputMode option: "ssr", "client" or "lint".
type CompilerOutputMode string

const (
	OutputModeSSR    CompilerOutputMode = "ssr"
	OutputModeClient CompilerOutputMode = "client"
	OutputModeLint   CompilerOutputMode = "lint"
)

// ReanimatedModuleName is the module whose types
// enableCustomTypeDefinitionForReanimated installs.
const ReanimatedModuleName = "react-native-reanimated"

// DefaultExport is the name of a module's default export.
const DefaultExport = "default"

var hookNamePattern = regexp.MustCompile(`^use[A-Z0-9]`)

// IsHookName reports whether a name is that of a hook: "use" followed by
// an upper-case letter or a digit.
func IsHookName(name string) bool {
	return hookNamePattern.MatchString(name)
}

// Environment is the state of the compilation of one function
// (HIR/Environment.ts): the configuration, the registries of globals and
// shapes, the id counters and the errors recorded so far. Phase 3 ports
// the parts that need neither Babel nor the HIR; phase 4 adds the Babel
// scope, the parent function, the context and hoisted identifiers,
// generateGloballyUniqueIdentifierName and the outlined functions, and
// phase 11 the ProgramContext.
type Environment struct {
	globals     *GlobalRegistry
	shapes      *ShapeRegistry
	moduleTypes *OrderedMap[Type]

	nextIdentifier int
	nextBlock      int
	nextScope      int

	Logger Logger
	// Filename and Code are nil for null.
	Filename   *string
	Code       *string
	Config     *EnvironmentConfig
	FnType     ReactFunctionType
	OutputMode CompilerOutputMode

	errors *CompilerError

	// The fields below are those of the Babel-dependent part of the
	// constructor; NewFunctionEnvironment sets them.
	scope              *babel.Scope
	outlinedFunctions  []OutlinedFunction
	ProgramContext     *ProgramContext
	contextIdentifiers *JSSet[*babel.Node]
	hoistedIdentifiers *JSSet[*babel.Node]
	// ParentFunction is the outermost function being compiled.
	ParentFunction *babel.NodePath
}

// OutlinedFunction is a function that a pass moved out of the compiled
// function. Type is "" for null.
type OutlinedFunction struct {
	Fn   *HIRFunction
	Type ReactFunctionType
}

// NewFunctionEnvironment is Environment's constructor: NewEnvironment
// followed by the Babel scope of the compiled function, its context
// identifiers (FindContextIdentifiers), the function path and the program
// context.
func NewFunctionEnvironment(scope *babel.Scope, fnType ReactFunctionType, outputMode CompilerOutputMode, config *EnvironmentConfig, contextIdentifiers *JSSet[*babel.Node], parentFunction *babel.NodePath, logger Logger, filename, code *string, programContext *ProgramContext) *Environment {
	env := NewEnvironment(fnType, outputMode, config, logger, filename, code)
	env.scope = scope
	env.ProgramContext = programContext
	env.ParentFunction = parentFunction
	env.contextIdentifiers = contextIdentifiers
	env.hoistedIdentifiers = NewJSSet[*babel.Node]()
	return env
}

// Scope is the Babel scope of the compiled function.
func (env *Environment) Scope() *babel.Scope {
	return env.scope
}

// IsContextIdentifier reports whether the declaring identifier node is that
// of a context variable.
func (env *Environment) IsContextIdentifier(node *babel.Node) bool {
	return env.contextIdentifiers.Has(node)
}

// IsHoistedIdentifier reports whether the declaring identifier node is that
// of a hoisted declaration.
func (env *Environment) IsHoistedIdentifier(node *babel.Node) bool {
	return env.hoistedIdentifiers.Has(node)
}

// AddHoistedIdentifier marks a declaring identifier node as hoisted, which
// also makes it a context identifier.
func (env *Environment) AddHoistedIdentifier(node *babel.Node) {
	env.contextIdentifiers.Add(node)
	env.hoistedIdentifiers.Add(node)
}

// GenerateGloballyUniqueIdentifierName is
// scope.generateUidIdentifier(name ?? undefined) on the function's Babel
// scope, which records the name in the program's uids. name nil is
// undefined, which Babel turns into "temp".
func (env *Environment) GenerateGloballyUniqueIdentifierName(name *string) *IdentifierName {
	n := "temp"
	if name != nil {
		n = *name
	}
	identifierNode := env.scope.GenerateUidIdentifier(n)
	return MakeIdentifierName(identifierNode.Name())
}

// OutlineFunction records an outlined function; fnType "" is null.
func (env *Environment) OutlineFunction(fn *HIRFunction, fnType ReactFunctionType) {
	env.outlinedFunctions = append(env.outlinedFunctions, OutlinedFunction{Fn: fn, Type: fnType})
}

// GetOutlinedFunctions returns the outlined functions in order.
func (env *Environment) GetOutlinedFunctions() []OutlinedFunction {
	return env.outlinedFunctions
}

// NewEnvironment is the part of Environment's constructor that phase 3
// ports. It panics with a CompilerError when a custom hook redefines a
// global. A FlowTypeProvider from the options is never a function, and
// upstream's FlowTypeEnv.init calls it, which throws a TypeError; the
// port panics with an error of that message.
func NewEnvironment(fnType ReactFunctionType, outputMode CompilerOutputMode, config *EnvironmentConfig, logger Logger, filename, code *string) *Environment {
	env := &Environment{
		FnType:      fnType,
		OutputMode:  outputMode,
		Config:      config,
		Filename:    filename,
		Code:        code,
		Logger:      logger,
		shapes:      DefaultShapes.Clone(),
		globals:     DefaultGlobals.Clone(),
		moduleTypes: NewOrderedMap[Type](),
		errors:      NewCompilerError(),
	}
	for _, hook := range config.CustomHooks {
		Invariant(!env.globals.Has(hook.Name), InvariantOptions{
			Reason: "[Globals] Found existing definition in global registry for custom hook " + hook.Name,
			Loc:    GeneratedSource,
		})
		var returnType Type = &PolyType{}
		if hook.TransitiveMixedData {
			returnType = objectType(BuiltInMixedReadonlyId)
		}
		env.globals.Set(hook.Name, AddHook(env.shapes, FunctionSignature{
			PositionalParams: []Effect{},
			RestParam:        hook.EffectKind,
			ReturnType:       returnType,
			ReturnValueKind:  hook.ValueKind,
			CalleeEffect:     EffectRead,
			HookKind:         HookKindCustom,
			NoAlias:          hook.NoAlias,
		}, nil, ""))
	}
	if config.EnableCustomTypeDefinitionForReanimated {
		env.moduleTypes.Set(ReanimatedModuleName, GetReanimatedModuleType(env.shapes))
	}
	if config.FlowTypeProvider != nil {
		panic(fmt.Errorf("TypeError: env.config.flowTypeProvider is not a function"))
	}
	return env
}

// EnableDropManualMemoization is true in every output mode.
func (env *Environment) EnableDropManualMemoization() bool {
	switch env.OutputMode {
	case OutputModeLint, OutputModeClient, OutputModeSSR:
		return true
	}
	panic(fmt.Errorf("Unexpected output mode '%s'", env.OutputMode))
}

// EnableMemoization is false only for server rendering.
func (env *Environment) EnableMemoization() bool {
	switch env.OutputMode {
	case OutputModeClient, OutputModeLint:
		return true
	case OutputModeSSR:
		return false
	}
	panic(fmt.Errorf("Unexpected output mode '%s'", env.OutputMode))
}

// EnableValidations is true in every output mode.
func (env *Environment) EnableValidations() bool {
	switch env.OutputMode {
	case OutputModeClient, OutputModeLint, OutputModeSSR:
		return true
	}
	panic(fmt.Errorf("Unexpected output mode '%s'", env.OutputMode))
}

// NextIdentifierId returns a new identifier id.
func (env *Environment) NextIdentifierId() IdentifierId {
	id := MakeIdentifierId(env.nextIdentifier)
	env.nextIdentifier++
	return id
}

// NextBlockId returns a new block id.
func (env *Environment) NextBlockId() BlockId {
	id := MakeBlockId(env.nextBlock)
	env.nextBlock++
	return id
}

// NextScopeId returns a new scope id.
func (env *Environment) NextScopeId() ScopeId {
	id := MakeScopeId(env.nextScope)
	env.nextScope++
	return id
}

// LogErrors logs a CompileError event for each detail of err when err is
// not nil and there is a logger.
func (env *Environment) LogErrors(err *CompilerError) {
	if err == nil || env.Logger == nil {
		return
	}
	for _, detail := range err.Details {
		env.Logger.LogEvent(env.Filename, &CompileErrorEvent{Detail: detail, FnLoc: nil})
	}
}

// RecordError records an error. An Invariant is not recorded: it panics
// with a CompilerError holding it, since invariants are internal errors.
func (env *Environment) RecordError(detail ErrorDetail) {
	if detail.Category() == ErrorCategoryInvariant {
		err := NewCompilerError()
		err.PushDetail(detail)
		panic(err)
	}
	env.errors.PushDetail(detail)
}

// RecordErrors records the details of err.
func (env *Environment) RecordErrors(err *CompilerError) {
	for _, detail := range err.Details {
		env.RecordError(detail)
	}
}

// HasErrors reports whether an error was recorded.
func (env *Environment) HasErrors() bool {
	return env.errors.HasAnyErrors()
}

// AggregateErrors returns the CompilerError holding the recorded errors.
func (env *Environment) AggregateErrors() *CompilerError {
	return env.errors
}

func (env *Environment) resolveModuleType(moduleName string, loc *SourceLocation) Type {
	moduleType, ok := env.moduleTypes.Get(moduleName)
	if ok {
		return moduleType
	}
	var provider ModuleTypeProvider
	switch p := env.Config.ModuleTypeProvider.(type) {
	case nil:
		provider = DefaultModuleTypeProvider
	case ModuleTypeProvider:
		provider = p
	case func(string) TypeConfig:
		provider = p
	default:
		ThrowInvalidConfig(CompilerErrorDetailOptions{
			Reason: "Expected a function for `moduleTypeProvider`",
			Loc:    loc,
		})
	}
	if config := provider(moduleName); config != nil {
		moduleType = InstallTypeConfig(env.globals, env.shapes, config, moduleName, loc)
	} else {
		moduleType = nil
	}
	env.moduleTypes.Set(moduleName, moduleType)
	return moduleType
}

// GetGlobalDeclaration returns the type of a binding declared outside the
// compiled function, or nil when it has none. It panics with a Config
// error when a module's type configuration is invalid.
func (env *Environment) GetGlobalDeclaration(binding NonLocalBinding, loc *SourceLocation) Type {
	switch binding.Kind {
	case NonLocalModuleLocal:
		if IsHookName(binding.Name) {
			return env.getCustomHookType()
		}
		return nil
	case NonLocalGlobal:
		if t, ok := env.globals.Get(binding.Name); ok {
			return t
		}
		if IsHookName(binding.Name) {
			return env.getCustomHookType()
		}
		return nil
	case NonLocalImportSpecifier:
		if isKnownReactModule(binding.Module) {
			if t, ok := env.globals.Get(binding.Imported); ok {
				return t
			}
			if IsHookName(binding.Imported) || IsHookName(binding.Name) {
				return env.getCustomHookType()
			}
			return nil
		}
		if moduleType := env.resolveModuleType(binding.Module, loc); moduleType != nil {
			if importedType := env.GetPropertyType(moduleType, binding.Imported); importedType != nil {
				expectHook := IsHookName(binding.Imported)
				isHook := GetHookKindForType(env, importedType) != ""
				if expectHook != isHook {
					ThrowInvalidConfig(CompilerErrorDetailOptions{
						Reason:      "Invalid type configuration for module",
						Description: Str("Expected type for `import {" + binding.Imported + "} from '" + binding.Module + "'` " + hookExpectation(expectHook) + " based on the exported name"),
						Loc:         loc,
					})
				}
				return importedType
			}
		}
		if IsHookName(binding.Imported) || IsHookName(binding.Name) {
			return env.getCustomHookType()
		}
		return nil
	case NonLocalImportDefault, NonLocalImportNamespace:
		if isKnownReactModule(binding.Module) {
			if t, ok := env.globals.Get(binding.Name); ok {
				return t
			}
			if IsHookName(binding.Name) {
				return env.getCustomHookType()
			}
			return nil
		}
		if moduleType := env.resolveModuleType(binding.Module, loc); moduleType != nil {
			var importedType Type
			if binding.Kind == NonLocalImportDefault {
				if defaultType := env.GetPropertyType(moduleType, DefaultExport); defaultType != nil {
					importedType = defaultType
				}
			} else {
				importedType = moduleType
			}
			if importedType != nil {
				expectHook := IsHookName(binding.Module)
				isHook := GetHookKindForType(env, importedType) != ""
				if expectHook != isHook {
					ThrowInvalidConfig(CompilerErrorDetailOptions{
						Reason:      "Invalid type configuration for module",
						Description: Str("Expected type for `import ... from '" + binding.Module + "'` " + hookExpectation(expectHook) + " based on the module name"),
						Loc:         loc,
					})
				}
				return importedType
			}
		}
		if IsHookName(binding.Name) {
			return env.getCustomHookType()
		}
		return nil
	}
	return nil
}

func hookExpectation(expectHook bool) string {
	if expectHook {
		return "to be a hook"
	}
	return "not to be a hook"
}

func isKnownReactModule(moduleName string) bool {
	lower := jsToLowerCase(moduleName)
	return lower == "react" || lower == "react-dom"
}

// KnownReactModules are the modules whose imports resolve to the globals.
var KnownReactModules = []string{"react", "react-dom"}

func (env *Environment) shapeOf(t Type) (*ObjectShape, bool) {
	var shapeId string
	switch t := t.(type) {
	case *ObjectType:
		shapeId = t.ShapeId
	case *FunctionType:
		shapeId = t.ShapeId
	}
	if shapeId == "" {
		return nil, false
	}
	shape, ok := env.shapes.Get(shapeId)
	Invariant(ok, InvariantOptions{
		Reason: "[HIR] Forget internal error: cannot resolve shape " + shapeId,
		Loc:    GeneratedSource,
	})
	return shape, true
}

// GetFallthroughPropertyType is the type of the "*" property of the
// receiver's shape: the type of any property.
func (env *Environment) GetFallthroughPropertyType(receiver Type, _ Type) Type {
	if shape, ok := env.shapeOf(receiver); ok {
		if t, ok := shape.Properties.Get("*"); ok {
			return t
		}
	}
	return nil
}

// GetPropertyType is the type of a property of the receiver: the shape's
// property, its "*" property, or for a hook-like name the type of a
// custom hook. property is a string or, for a numeric property, a
// float64 or int.
func (env *Environment) GetPropertyType(receiver Type, property any) Type {
	name, isString := property.(string)
	if shape, ok := env.shapeOf(receiver); ok {
		if isString {
			if t, ok := shape.Properties.Get(name); ok {
				return t
			}
			if t, ok := shape.Properties.Get("*"); ok {
				return t
			}
			if IsHookName(name) {
				return env.getCustomHookType()
			}
			return nil
		}
		if t, ok := shape.Properties.Get("*"); ok {
			return t
		}
		return nil
	}
	if isString && IsHookName(name) {
		return env.getCustomHookType()
	}
	return nil
}

// GetFunctionSignature is the call signature of a function type's shape,
// or nil when it has no shape.
func (env *Environment) GetFunctionSignature(t *FunctionType) *FunctionSignature {
	if t.ShapeId == "" {
		return nil
	}
	shape, ok := env.shapes.Get(t.ShapeId)
	Invariant(ok, InvariantOptions{
		Reason: "[HIR] Forget internal error: cannot resolve shape " + t.ShapeId,
		Loc:    GeneratedSource,
	})
	return shape.FunctionType
}

func (env *Environment) getCustomHookType() Type {
	if env.Config.EnableAssumeHooksFollowRulesOfReact {
		return DefaultNonmutatingHook
	}
	return DefaultMutatingHook
}
