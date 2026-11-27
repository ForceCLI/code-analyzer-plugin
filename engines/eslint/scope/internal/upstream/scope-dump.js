// Writes the scope analysis of eslint-scope (or of a scope manager with
// the same model) as plain JSON. Used by dump-scope.js and
// capture-eslint-scope-tests.mjs; TestUpstreamParity and
// TestESLintScopeTests read the output.
//
// Nodes are written as [type, start, end] with UTF-16 offsets, variables
// as [scope index, name] (names are unique in a scope) and references as
// indexes into the references list, which lists the references of every
// scope in scope order.

'use strict';

const crypto = require('node:crypto');

function nodeId(n) {
	if (n === null || n === undefined) {
		return null;
	}
	return [n.type, n.range[0], n.range[1]];
}

// dumpScopeManager returns the analysis of sm for the tree ast. keys are
// the visitor keys used to walk ast; getScopeOf, when given, is ESLint's
// SourceCode#getScope.
function dumpScopeManager(sm, ast, keys, getScopeOf) {
	const scopeIndex = new Map(sm.scopes.map((s, i) => [s, i]));
	const refs = [];
	const refIndex = new Map();
	for (const s of sm.scopes) {
		for (const r of s.references) {
			if (!refIndex.has(r)) {
				refIndex.set(r, refs.length);
				refs.push(r);
			}
		}
	}
	// Variables are written as [scope index, name]; names are unique in a
	// scope.
	const variableIds = new Map();
	sm.scopes.forEach((s, si) => s.variables.forEach(v => variableIds.set(v, [si, v.name])));

	const refId = r => {
		if (!refIndex.has(r)) {
			refIndex.set(r, refs.length);
			refs.push(r);
		}
		return refIndex.get(r);
	};
	const defOut = d => {
		const o = {type: d.type, name: nodeId(d.name), node: nodeId(d.node)};
		if (d.parent) {
			o.parent = nodeId(d.parent);
		}
		if (d.index !== null && d.index !== undefined) {
			o.index = d.index;
		}
		if (d.kind) {
			o.kind = d.kind;
		}
		if (d.rest) {
			o.rest = true;
		}
		return o;
	};
	const varOut = v => {
		const o = {name: v.name};
		if (v.identifiers.length) {
			o.identifiers = v.identifiers.map(nodeId);
		}
		if (v.defs.length) {
			o.defs = v.defs.map(defOut);
		}
		if (v.references.length) {
			o.references = v.references.map(refId);
		}
		if (v.tainted) {
			o.tainted = true;
		}
		if (!v.stack) {
			o.stack = false;
		}
		if (v.eslintUsed) {
			o.eslintUsed = true;
		}
		if (v.eslintImplicitGlobalSetting !== undefined) {
			o.eslintImplicitGlobalSetting = v.eslintImplicitGlobalSetting;
		}
		if (v.eslintExplicitGlobal) {
			o.eslintExplicitGlobal = true;
		}
		if (v.eslintExplicitGlobalComments) {
			o.eslintExplicitGlobalComments = v.eslintExplicitGlobalComments.map(c => c.range);
		}
		if (v.writeable !== undefined) {
			o.writeable = v.writeable;
		}
		return o;
	};
	// A global variable that only the configuration declares, that has no
	// references and that no comment declares is a plain global. The plain
	// globals are written as their count and the SHA-1 of their names,
	// settings and writeable flags, in order, to keep the dumps small.
	const isPlainGlobal = v => v.scope.type === 'global' && v.identifiers.length === 0 && v.defs.length === 0 &&
		v.references.length === 0 && !v.eslintExplicitGlobal && !v.eslintUsed && v.eslintImplicitGlobalSetting !== undefined;
	const scopes = sm.scopes.map(s => {
		const plain = s.variables.filter(isPlainGlobal);
		const o = {
			type: s.type,
			block: nodeId(s.block),
			isStrict: s.isStrict,
			upper: s.upper ? scopeIndex.get(s.upper) : null,
			variableScope: scopeIndex.get(s.variableScope),
			childScopes: s.childScopes.map(c => scopeIndex.get(c)),
			variables: s.variables.filter(v => !isPlainGlobal(v)).map(varOut),
			references: s.references.map(refId),
			through: s.through.map(refId)
		};
		if (plain.length) {
			const hash = crypto.createHash('sha1');
			for (const v of plain) {
				hash.update(v.name + '=' + v.eslintImplicitGlobalSetting + '=' + v.writeable + '\n');
			}
			o.plainGlobals = {count: plain.length, sha1: hash.digest('hex')};
		}
		if (s.functionExpressionScope) {
			o.functionExpressionScope = true;
		}
		if (s.dynamic) {
			o.dynamic = true;
		}
		if (s.directCallToEvalScope) {
			o.directCallToEvalScope = true;
		}
		if (s.thisFound) {
			o.thisFound = true;
		}
		if (s.taints && s.taints.size) {
			o.taints = [...s.taints.keys()].sort();
		}
		const setNames = [...s.set.keys()];
		const varNames = s.variables.map(v => v.name);
		if (setNames.join('\n') !== varNames.join('\n')) {
			o.set = setNames;
		}
		if (s.implicit) {
			o.implicit = {
				variables: s.implicit.variables.map(varOut),
				left: (s.implicit.left || s.implicit.leftToBeResolved || []).map(refId)
			};
		}
		return o;
	});
	const references = [];
	for (let i = 0; i < refs.length; i++) {
		const r = refs[i];
		const o = {identifier: nodeId(r.identifier), name: r.identifier.name, from: scopeIndex.get(r.from), flag: (r.isRead() ? 1 : 0) | (r.isWrite() ? 2 : 0)};
		if (r.resolved) {
			o.resolved = variableIds.get(r.resolved) || null;
		}
		if (r.isWrite()) {
			o.writeExpr = nodeId(r.writeExpr);
			if (r.partial) {
				o.partial = true;
			}
			if (r.init) {
				o.init = true;
			}
		}
		if (r.tainted) {
			o.tainted = true;
		}
		if (r.isTypeReference) {
			o.isTypeReference = true;
		}
		if (r.isValueReference === false) {
			o.isValueReference = false;
		}
		references.push(o);
	}

	// Every node with scopes, declared variables, or a getScope result
	// different from its parent's.
	const nodeScopes = [];
	const declared = [];
	const getScope = [];
	const walk = (node, parentScope) => {
		const all = sm.acquireAll ? sm.acquireAll(node) : sm.nodeToScope.get(node);
		if (all && all.length) {
			nodeScopes.push([nodeId(node), all.map(s => scopeIndex.get(s))]);
		}
		const vars = sm.getDeclaredVariables(node);
		if (vars.length) {
			declared.push([nodeId(node), vars.map(v => variableIds.get(v) || [-1, v.name])]);
		}
		const scope = getScopeOf ? getScopeOf(node) : null;
		if (getScopeOf && scope !== parentScope) {
			getScope.push([nodeId(node), scopeIndex.get(scope)]);
		}
		for (const key of keys[node.type] || []) {
			const child = node[key];
			if (Array.isArray(child)) {
				for (const c of child) {
					if (c && typeof c.type === 'string') {
						walk(c, scope);
					}
				}
			} else if (child && typeof child.type === 'string') {
				walk(child, scope);
			}
		}
	};
	walk(ast, null);

	const out = {sourceType: ast.sourceType, scopes, references, nodeScopes, declared};
	if (getScopeOf) {
		out.getScope = getScope;
	}
	return out;
}

module.exports = {nodeId, dumpScopeManager};
