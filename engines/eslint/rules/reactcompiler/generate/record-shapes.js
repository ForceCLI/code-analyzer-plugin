#!/usr/bin/env node
// Records the React Compiler's built-in shapes and globals and the type
// lookups of its Environment from the installed eslint-plugin-react-hooks
// bundle, as the expected values of the Go tests of object_shape.go,
// globals.go and environment.go:
//
//   - "counters": the module-level type and shape id counters after the
//     bundle is loaded;
//   - "builtinShapes": the ids of BUILTIN_SHAPES in order;
//   - "shapes" and "globals": DEFAULT_SHAPES and DEFAULT_GLOBALS;
//   - "modules": installTypeConfig of what defaultModuleTypeProvider gives
//     for each module it knows, and getReanimatedModuleType;
//   - "lookups": Environment's getGlobalDeclaration, getPropertyType,
//     getFallthroughPropertyType and getFunctionSignature for an
//     environment built from the plugin's lint options (with changes per
//     case), with the error each throws.
//
// Shape and type ids that are created after the bundle is loaded depend on
// how many were created before, so in "modules" and "lookups" they are
// written relative to the counters at the start of the case:
// <generated_+N> and "+N".
//
// Usage:
//   node record-shapes.js <node_modules folder> <output file>

'use strict';

const fs = require('node:fs');

const [nodeModules, outputFile] = process.argv.slice(2);
if (!nodeModules || !outputFile) {
	console.error('usage: node record-shapes.js <node_modules folder> <output file>');
	process.exit(2);
}

const rc = require('./bundle-internals.js')(nodeModules);

const counters = {typeCounter: rc.typeCounter(), nextAnonId: rc.nextAnonId()};

let base = null;

function shapeId(id) {
	if (id == null) {
		return null;
	}
	const m = /^<generated_(\d+)>$/.exec(id);
	if (base != null && m && Number(m[1]) >= base.nextAnonId) {
		return `<generated_+${Number(m[1]) - base.nextAnonId}>`;
	}
	return id;
}

function typeId(id) {
	if (base != null && id >= base.typeCounter) {
		return '+' + (id - base.typeCounter);
	}
	return id;
}

function serializeType(t) {
	switch (t.kind) {
		case 'Object':
			return {kind: 'Object', shapeId: shapeId(t.shapeId)};
		case 'Function':
			return {kind: 'Function', shapeId: shapeId(t.shapeId), return: serializeType(t.return), isConstructor: t.isConstructor};
		case 'Type':
			return {kind: 'Type', id: typeId(t.id)};
		default:
			if (Object.keys(t).length !== 1) {
				throw new Error('unexpected type ' + JSON.stringify(t));
			}
			return {kind: t.kind};
	}
}

function serializePlace(p) {
	const id = p.identifier;
	if (p.kind !== 'Identifier' || p.effect !== rc.Effect.Unknown || p.reactive !== false || p.loc !== rc.GeneratedSource ||
		id.loc !== rc.GeneratedSource || id.name !== null || id.scope !== null || id.mutableRange.start !== 0 ||
		id.mutableRange.end !== 0 || id.declarationId !== id.id) {
		throw new Error('unexpected place');
	}
	return {id: id.id, type: serializeType(id.type)};
}

function serializeEffect(e) {
	const out = {kind: e.kind};
	for (const [k, v] of Object.entries(e)) {
		if (k === 'kind') {
			continue;
		}
		if (k === 'loc') {
			out.loc = v === rc.GeneratedSource ? 'generated' : v;
		} else if (k === 'args') {
			out.args = v.map(a => a.kind === 'Identifier' ? serializePlace(a) : a.kind === 'Spread' ? {kind: 'Spread', place: serializePlace(a.place)} : {kind: a.kind});
		} else if (v !== null && typeof v === 'object' && v.kind === 'Identifier') {
			out[k] = serializePlace(v);
		} else {
			out[k] = v;
		}
	}
	return out;
}

function serializeSignature(fn) {
	if (fn == null) {
		return null;
	}
	const known = new Set(['positionalParams', 'restParam', 'returnType', 'returnValueKind', 'returnValueReason', 'calleeEffect',
		'hookKind', 'noAlias', 'mutableOnlyIfOperandsAreMutable', 'impure', 'knownIncompatible', 'canonicalName', 'aliasing']);
	for (const k of Object.keys(fn)) {
		if (!known.has(k)) {
			throw new Error('unexpected signature field ' + k);
		}
	}
	const a = fn.aliasing;
	return {
		positionalParams: fn.positionalParams,
		restParam: fn.restParam,
		returnType: serializeType(fn.returnType),
		returnValueKind: fn.returnValueKind,
		returnValueReason: fn.returnValueReason ?? null,
		calleeEffect: fn.calleeEffect,
		hookKind: fn.hookKind,
		noAlias: fn.noAlias === true,
		mutableOnlyIfOperandsAreMutable: fn.mutableOnlyIfOperandsAreMutable === true,
		impure: fn.impure === true,
		knownIncompatible: fn.knownIncompatible ?? null,
		canonicalName: fn.canonicalName ?? null,
		aliasing: a == null ? null : {
			receiver: a.receiver,
			params: a.params,
			rest: a.rest,
			returns: a.returns,
			temporaries: a.temporaries.map(serializePlace),
			effects: a.effects.map(serializeEffect),
		},
	};
}

function serializeShape(shape) {
	return {
		properties: [...shape.properties.entries()].map(([k, t]) => [k, serializeType(t)]),
		functionType: serializeSignature(shape.functionType),
	};
}

function serializeShapes(registry, except) {
	const out = [];
	for (const [id, shape] of registry) {
		if (except == null || !except.has(id)) {
			out.push([shapeId(id), serializeShape(shape)]);
		}
	}
	return out;
}

function begin() {
	base = {typeCounter: rc.typeCounter(), nextAnonId: rc.nextAnonId()};
}

function end() {
	const out = {typeIds: rc.typeCounter() - base.typeCounter, shapeIds: rc.nextAnonId() - base.nextAnonId};
	base = null;
	return out;
}

const shapes = serializeShapes(rc.DEFAULT_SHAPES);
const globals = [...rc.DEFAULT_GLOBALS.entries()].map(([k, t]) => [k, serializeType(t)]);

const modules = [];
for (const name of ['react-hook-form', '@tanstack/react-table', '@tanstack/react-virtual', 'lodash']) {
	begin();
	const globalsCopy = new Map(rc.DEFAULT_GLOBALS);
	const shapesCopy = new Map(rc.DEFAULT_SHAPES);
	const config = rc.defaultModuleTypeProvider(name);
	let type = null;
	if (config != null) {
		const parsed = rc.TypeSchema.safeParse(config);
		if (!parsed.success) {
			throw new Error('default module type does not parse');
		}
		type = serializeType(rc.installTypeConfig(globalsCopy, shapesCopy, parsed.data, name, rc.GeneratedSource));
	}
	const added = serializeShapes(shapesCopy, rc.DEFAULT_SHAPES);
	modules.push({module: name, type, shapes: added, ...end()});
}
{
	begin();
	const shapesCopy = new Map(rc.DEFAULT_SHAPES);
	const type = serializeType(rc.getReanimatedModuleType(shapesCopy));
	modules.push({module: 'reanimated', type, shapes: serializeShapes(shapesCopy, rc.DEFAULT_SHAPES), ...end()});
}

const lintEnvironment = rc.parsePluginOptions(Object.assign({}, rc.COMPILER_OPTIONS, {
	environment: Object.assign({}, rc.COMPILER_OPTIONS.environment),
})).environment;

function newEnvironment(changes) {
	const config = Object.assign({}, lintEnvironment, changes);
	return new rc.Environment(null, 'Component', 'lint', config, new Set(), null, null, '/project/a.js', '', null);
}

const loc = {start: {line: 1, column: 2, index: 2}, end: {line: 1, column: 9, index: 9}, filename: '/project/a.ts'};

function serializeError(e) {
	if (!(e instanceof rc.CompilerError)) {
		return {thrown: String(e)};
	}
	return {
		message: e.message,
		details: e.details.map(d => ({
			class: d instanceof rc.CompilerDiagnostic ? 'CompilerDiagnostic' : 'CompilerErrorDetail',
			category: d.category,
			reason: d.reason,
			description: d.description ?? null,
			loc: d.primaryLocation() === rc.GeneratedSource ? 'generated' : d.primaryLocation() ?? null,
		})),
	};
}

const bindings = [
	{kind: 'Global', name: 'useState'},
	{kind: 'Global', name: 'Math'},
	{kind: 'Global', name: 'Object'},
	{kind: 'Global', name: 'React'},
	{kind: 'Global', name: 'globalThis'},
	{kind: 'Global', name: 'useFoo'},
	{kind: 'Global', name: 'use'},
	{kind: 'Global', name: 'foo'},
	{kind: 'Global', name: 'use1'},
	{kind: 'Global', name: 'usefoo'},
	{kind: 'ModuleLocal', name: 'useX'},
	{kind: 'ModuleLocal', name: 'useState'},
	{kind: 'ModuleLocal', name: 'x'},
	{kind: 'ImportSpecifier', module: 'react', imported: 'useState', name: 'useState'},
	{kind: 'ImportSpecifier', module: 'React', imported: 'useBlah', name: 'x'},
	{kind: 'ImportSpecifier', module: 'react-dom', imported: 'x', name: 'useY'},
	{kind: 'ImportSpecifier', module: 'react', imported: 'createElement', name: 'h'},
	{kind: 'ImportSpecifier', module: 'react-hook-form', imported: 'useForm', name: 'useForm'},
	{kind: 'ImportSpecifier', module: 'react-hook-form', imported: 'watch', name: 'w'},
	{kind: 'ImportSpecifier', module: 'react-hook-form', imported: 'watch', name: 'useW'},
	{kind: 'ImportSpecifier', module: '@tanstack/react-table', imported: 'useReactTable', name: 't'},
	{kind: 'ImportSpecifier', module: '@tanstack/react-virtual', imported: 'useVirtualizer', name: 'useVirtualizer'},
	{kind: 'ImportSpecifier', module: 'lodash', imported: 'map', name: 'map'},
	{kind: 'ImportSpecifier', module: 'lodash', imported: 'useMap', name: 'map'},
	{kind: 'ImportSpecifier', module: 'react-native-reanimated', imported: 'useSharedValue', name: 'useSharedValue'},
	{kind: 'ImportDefault', module: 'react', name: 'React'},
	{kind: 'ImportDefault', module: 'react', name: 'useThing'},
	{kind: 'ImportDefault', module: 'react-hook-form', name: 'RHF'},
	{kind: 'ImportDefault', module: 'react-hook-form', name: 'useRHF'},
	{kind: 'ImportNamespace', module: 'react-hook-form', name: 'RHF'},
	{kind: 'ImportNamespace', module: 'React', name: 'R'},
	{kind: 'ImportNamespace', module: 'useThing', name: 'thing'},
	{kind: 'ImportNamespace', module: 'lodash', name: 'useLodash'},
];

const environments = [
	{name: 'lint', changes: {}},
	{name: 'mutating hooks', changes: {enableAssumeHooksFollowRulesOfReact: false}},
	{name: 'reanimated', changes: {enableCustomTypeDefinitionForReanimated: true}},
	{name: 'custom hooks', changes: {customHooks: new Map([
		['useMyHook', {effectKind: rc.Effect.Read, valueKind: rc.ValueKind.Frozen, noAlias: false, transitiveMixedData: true}],
		['useOther', {effectKind: rc.Effect.Mutate, valueKind: rc.ValueKind.Mutable, noAlias: true, transitiveMixedData: false}],
	])}},
	{name: 'custom hook redefining a global', changes: {customHooks: new Map([
		['useState', {effectKind: rc.Effect.Read, valueKind: rc.ValueKind.Frozen, noAlias: false, transitiveMixedData: false}],
	])}},
	{name: 'module type provider that is not a function', changes: {moduleTypeProvider: 'x'}},
	{name: 'flow type provider', changes: {flowTypeProvider: 1}},
];

const receivers = [
	{kind: 'Object', shapeId: 'BuiltInArray'},
	{kind: 'Object', shapeId: 'BuiltInMixedReadonly'},
	{kind: 'Object', shapeId: 'BuiltInRefValue'},
	{kind: 'Object', shapeId: 'BuiltInObject'},
	{kind: 'Object', shapeId: 'Missing'},
	{kind: 'Object', shapeId: null},
	{kind: 'Function', shapeId: 'BuiltInSetState', return: {kind: 'Primitive'}, isConstructor: false},
	{kind: 'Poly'},
	{kind: 'Primitive'},
];
const properties = ['map', 'length', 'current', 'foo', 'useFoo', 0, '*', 'toString'];

const lookups = [];
for (const {name, changes} of environments) {
	begin();
	let env;
	try {
		env = newEnvironment(changes);
	} catch (e) {
		lookups.push({environment: name, constructor: serializeError(e), ...end()});
		continue;
	}
	const results = [];
	for (const binding of bindings) {
		try {
			const t = env.getGlobalDeclaration(binding, loc);
			results.push({binding, type: t == null ? null : serializeType(t)});
		} catch (e) {
			results.push({binding, error: serializeError(e)});
		}
	}
	if (name === 'lint') {
		for (const receiver of receivers) {
			for (const property of properties) {
				const r = {receiver, property};
				try {
					const t = env.getPropertyType(receiver, property);
					r.type = t == null ? null : serializeType(t);
				} catch (e) {
					r.error = serializeError(e);
				}
				try {
					const t = env.getFallthroughPropertyType(receiver, {kind: 'Primitive'});
					r.fallthrough = t == null ? null : serializeType(t);
				} catch (e) {
					r.fallthroughError = serializeError(e);
				}
				if (receiver.kind === 'Function') {
					try {
						r.signature = serializeSignature(env.getFunctionSignature(receiver));
					} catch (e) {
						r.signatureError = serializeError(e);
					}
				}
				results.push(r);
			}
		}
		for (const id of [0, 1, 2]) {
			results.push({ids: [env.nextIdentifierId, env.nextBlockId, env.nextScopeId]});
		}
		results.push({
			enableDropManualMemoization: env.enableDropManualMemoization,
			enableMemoization: env.enableMemoization,
			enableValidations: env.enableValidations,
		});
	}
	lookups.push({environment: name, results, ...end()});
}

const out = {counters, builtinShapes: [...rc.BUILTIN_SHAPES.keys()], shapes, globals, modules, lookups};
fs.writeFileSync(outputFile, JSON.stringify(out, null, '\t') + '\n');
console.error(`${shapes.length} shapes, ${globals.length} globals, ${modules.length} modules, ${lookups.length} environments`);
