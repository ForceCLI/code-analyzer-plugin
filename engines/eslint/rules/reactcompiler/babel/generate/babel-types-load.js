'use strict';

// Loads the two copies of @babel/types that the React Compiler rules of
// eslint-plugin-react-hooks 7.1.1 use:
//
//   - "installed": code analyzer's @babel/types (7.29.7), which
//     @babel/traverse and @babel/core use for paths, scopes and visitors;
//   - "bundled": the copy that the plugin's bundle contains, which the
//     compiler's own code calls (t.identifier(...), t.isExpression(...)).
//
// The bundle does not export its copy, so the bundle's text is compiled
// with an added statement that exports it (and its copy of
// @babel/code-frame), under the bundle's own file
// name so that its require calls resolve as in the plugin.

const fs = require('node:fs');
const path = require('node:path');
const Module = require('node:module');

function bundlePath(nodeModules) {
	return path.join(nodeModules, 'eslint-plugin-react-hooks/cjs/eslint-plugin-react-hooks.development.js');
}

function loadInstalled(nodeModules) {
	return Module.createRequire(path.join(nodeModules, 'x.js'))('@babel/types');
}

let bundleExports = null;

// loadBundle compiles the bundle with the statements that export its copies
// of @babel/types and @babel/code-frame.
function loadBundle(nodeModules) {
	if (bundleExports) {
		return bundleExports;
	}
	const file = bundlePath(nodeModules);
	const text = fs.readFileSync(file, 'utf8');
	const marker = 'module.exports = plugin;';
	if (!text.includes(marker)) {
		throw new Error(`${file} does not contain "${marker}"`);
	}
	const patched = text.replace(marker, marker + ' module.exports.__babelTypes = libExports$1; module.exports.__codeFrame = libExports;');
	const m = new Module(file, null);
	m.filename = file;
	m.paths = Module._nodeModulePaths(path.dirname(file));
	const saved = process.env.NODE_ENV;
	process.env.NODE_ENV = 'development';
	try {
		m._compile(patched, file);
	} finally {
		if (saved === undefined) {
			delete process.env.NODE_ENV;
		} else {
			process.env.NODE_ENV = saved;
		}
	}
	bundleExports = m.exports;
	return bundleExports;
}

function loadBundled(nodeModules) {
	const t = loadBundle(nodeModules).__babelTypes;
	if (!t || typeof t.identifier !== 'function') {
		throw new Error('the bundle did not export its @babel/types');
	}
	return t;
}

// loadBundledCodeFrame returns the bundle's copy of @babel/code-frame,
// which CompilerError.ts calls.
function loadBundledCodeFrame(nodeModules) {
	const codeFrame = loadBundle(nodeModules).__codeFrame;
	if (!codeFrame || typeof codeFrame.codeFrameColumns !== 'function') {
		throw new Error('the bundle did not export its @babel/code-frame');
	}
	return codeFrame;
}

module.exports = {loadInstalled, loadBundled, loadBundledCodeFrame, bundlePath};
