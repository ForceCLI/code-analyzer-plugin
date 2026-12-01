// Cases written for the Go port of the eslint-plugin-import rules that
// check module paths and module syntax, for branches the plugin's tests do
// not cover with the node resolver and code analyzer's Babel options:
// options without recorded cases, the plugin's cases for other parsers
// that Babel parses, sourceType "module" (cases with "espree: true", which
// run with ESLint's default parser; code analyzer's Babel configuration
// leaves parserOptions.sourceType undefined, for which no-default-export
// and no-named-export do nothing), webpack magic comments that do not
// evaluate, and upstream bugs. They import the fixtures of
// tests/files/port-cases/p, which are written for these cases and are not
// files of eslint-plugin-import. generate/extract-import-rule-cases.js
// records what the installed plugin reports for them in testdata/extra;
// each export of this module is the cases of one rule.
'use strict';

const path = require('path');

const files = path.join(process.cwd(), 'tests', 'files');
const plugin2 = 'internal-modules/plugins/plugin2/index.js';
const restricted = path.join(files, 'port-cases', 'p', 'restricted');

module.exports = {
	'no-named-default': {
		valid: [
			"import bar, { foo } from './bar';",
		],
		invalid: [
			"import { default as bar, 'default' as baz } from './bar';",
		],
	},
	'no-named-export': {
		valid: [
			{code: 'export default function bar() {};', espree: true},
			{code: 'const foo = 1; export { foo as default }', espree: true},
			{code: "export { default } from './bar';", espree: true},
			"export const foo = 'foo';",
		],
		invalid: [
			{code: "export const foo = 'foo'; export function bar() {};", espree: true},
			{code: "export * from './foo';", espree: true},
			{code: "export * as ns from './foo';", espree: true},
			{code: 'const foo = 1; export { foo as default, foo as bar };', espree: true},
			{code: "export { 'default' as default, x as 'y' } from './foo';", espree: true},
		],
	},
	'no-default-export': {
		valid: [
			{code: "export const foo = 'foo';", espree: true},
			{code: "export { default as foo } from './bar';", espree: true},
			"export default function bar() {};",
		],
		invalid: [
			{code: 'export default function bar() {};', espree: true},
			{code: 'export default {};', espree: true},
			{code: 'const foo = 1; export { foo as default };', espree: true},
			{code: "export { default } from './bar';", espree: true},
			{code: "export { 'default' as default } from './bar';", espree: true},
		],
	},
	'no-anonymous-default-export': {
		valid: [
			{code: 'export default []', options: [{allowArray: true}]},
			{code: 'export default () => {}', options: [{allowArrowFunction: true}]},
			{code: 'export default class {}', options: [{allowAnonymousClass: true}]},
			{code: 'export default function () {}', options: [{allowAnonymousFunction: true}]},
			{code: 'export default 1', options: [{allowLiteral: true}]},
			{code: 'export default `a`', options: [{allowLiteral: true}]},
			{code: 'export default /a/', options: [{allowLiteral: true}]},
			{code: 'export default {}', options: [{allowObject: true}]},
			{code: 'export default new Foo()', options: [{allowNew: true}]},
			'export default foo()',
			'export default class Foo {}',
			'export default foo',
			'export default a + b',
		],
		invalid: [
			{code: 'export default foo()', options: [{allowCallExpression: false}]},
			'export default `a${b}`',
			'export default /a/',
			'export default null',
			{code: 'export default []', options: [{allowArray: false, allowObject: true}]},
		],
	},
	'no-mutable-exports': {
		valid: [
			'const a = 1; export { a }',
			'function f() {} export default f',
			"export { x } from './foo'",
			'class C {} export { C as D }',
		],
		invalid: [
			'let a = 1, b = 2; export { a, b as c }',
			'var a; export default a',
			'for (var i of []) {} export { i }',
		],
	},
	'no-commonjs': {
		valid: [
			{code: 'module.exports = function () {}', options: ['allow-primitive-modules']},
			{code: "var x = require('x')", options: [{allowRequire: true}]},
			"if (a) { require('x') }",
			"var x = a ? require('x') : null",
			"try { require('x') } catch (e) {}",
			"function f() { require('x') }",
			'require(x)',
			"require('x', 'y')",
			'function f(exports) { exports.a = 1 }',
			"module['exports'] = 1",
			'x = module.exports',
		],
		invalid: [
			{code: 'module.exports = {}', options: ['allow-primitive-modules']},
			{code: "if (a) { require('x') }", options: [{allowConditionalRequire: false}]},
			'require(`x`)',
			'module.exports.a = 1',
			'exports.a = 1',
			'module[exports] = 1',
		],
	},
	'no-amd': {
		valid: [
			"function f() { define(['a'], function (a) {}) }",
			"define('a', function () {})",
			"require(['a'])",
		],
		invalid: [
			"define(['a', 'b'], function (a, b) {})",
			"require([], function () {})",
		],
	},
	'no-unassigned-import': {
		valid: [
			{code: "import './styles.css'", options: [{allow: ['**/*.css']}]},
			{code: "require('./styles.css')", options: [{allow: ['**/styles.css']}]},
			{code: "import 'babel-register'", options: [{allow: ['babel-*']}]},
			{code: "import './a'", options: [{allow: ['tests/files/a']}]},
			"const a = require('a')",
			"require('a').b",
		],
		invalid: [
			{code: "import './styles.css'", options: [{allow: ['*.scss']}]},
			{code: "import 'lodash'", options: [{allow: []}]},
			"require('x'); import {} from 'y'",
		],
	},
	'no-namespace': {
		valid: [
			{code: "import * as ns from 'lib/foo';", options: [{ignore: ['foo']}]},
			{code: "import * as ns from './foo.css';", options: [{ignore: ['*.css']}]},
		],
		invalid: [
			"import * as ns from './foo'; ns.a; ns.b; ns.a;",
			"import * as ns from './foo'; const a = 1; ns.a;",
			"import * as ns from './foo'; const a = 1, ns_a = 2; ns.a;",
			"import * as ns from './foo'; ns['a b']; ns[0];",
			"import * as ns from './foo'; ns.b; ns[1]; ns[0];",
			"import * as ns from './foo'; ns.a(); f(ns);",
			"import * as ns from './foo';",
			// Upstream bugs: a computed member with an identifier, and the
			// name "constructor", which upstream finds on Object.prototype.
			"import * as ns from './foo'; ns[key];",
			"import * as ns from './foo'; ns.constructor;",
		],
	},
	'no-empty-named-blocks': {
		valid: [
			"import a, { b } from 'mod'",
			"import * as ns from 'mod'",
		],
		invalid: [
			"import{}from'mod'",
			"import a, {} from 'mod'",
			"import {  } from 'mod'",
			// Upstream bug: the suggestion takes the first "import" and
			// "from" tokens of the file.
			"import a from 'a';\nimport {} from 'mod';",
		],
	},
	'no-duplicates': {
		valid: [
			{code: "import x from './foo?a'; import y from './foo?b';", options: [{considerQueryString: true}]},
			"import * as ns from './foo'; import { y } from './foo';",
		],
		invalid: [
			"import x from './foo?a'; import y from './foo?b';",
			{code: "import x from './foo?a'; import { y } from './foo?a';", options: [{considerQueryString: true}]},
			{code: "import { x } from './foo'; import { y } from './foo';", options: [{'prefer-inline': true}]},
			"import './foo'; import x from './foo'; import { y } from './foo';",
			"import x from './foo'; import { y, z, } from './foo'; import {} from './foo';",
			"import { x, } from './foo'; import { y } from './foo';",
			"import {} from './foo'; import { y } from './foo';",
			"// comment\nimport { x } from './foo'; import { y } from './foo';",
			"import { x } from './foo'; import { y } from './foo'; // trailing",
			"import { x } from './foo'; import /* inside */ { y } from './foo';",
			"import x from './foo'; import y from './foo';",
			"import * as a from './foo'; import * as b from './foo';",
			"import { x } from 'fs'; import { y } from 'fs';",
			"import { x } from './bar'; import { x as z, y } from './bar';",
		],
	},
	'consistent-type-specifier-style': {
		valid: [
			"import { a, b } from 'mod';",
			{code: "import { a, b } from 'mod';", options: ['prefer-top-level']},
			{code: "import a, * as b from 'mod';", options: ['prefer-top-level']},
			{code: "import a from 'mod';", options: ['prefer-inline']},
			{code: "import {} from 'mod';", options: ['prefer-top-level']},
		],
		invalid: [],
	},
	'dynamic-import-chunkname': {
		valid: [
			'import(/* webpackChunkName: "a" */ "./a")',
			'import(/* webpackChunkName: "a", webpackPrefetch: true */ "./a")',
			'import(/* webpackMode: "eager" */ "./a")',
			{code: 'dynamicImport(/* webpackChunkName: "a" */ "./a")', options: [{importFunctions: ['dynamicImport']}]},
			{code: 'import("./a")', options: [{allowEmpty: true}]},
			{code: 'import(/* webpackChunkName: "Abc" */ "./a")', options: [{webpackChunknameFormat: '[A-Z][a-z]+'}]},
			'import(/* webpackChunkName: "a" + "b" */ "./a")',
			'import(/* webpackChunkName: Math.max(1, 2) */ "./a")',
			'import(/* webpackChunkName: String("a") */ "./a")',
			'import(/* webpackChunkName: typeof foo */ "./a")',
			'import(/* webpackChunkName: (() => foo) */ "./a")',
			'other(/* nothing */ "./a")',
		],
		invalid: [
			'import("./a")',
			'import(// webpackChunkName: "a"\n"./a")',
			'import(/*webpackChunkName: "a"*/ "./a")',
			'import(/* webpackChunkName: someName */ "./a")',
			'import(/* webpackChunkName: require("x") */ "./a")',
			'import(/* webpackChunkName: "a" + b */ "./a")',
			'import(/* webpackChunkName: (() => foo)() */ "./a")',
			'import(/* webpackChunkName: "a", */ "./a")',
			'import(/* webpackChunkName: "a" } */ "./a")',
			'import(/* webpackPrefetch: true */ "./a")',
			'import(/* webpackChunkName: "a" */ /* webpackMode: "eager" */ "./a")',
			'import(/* webpackChunkName: "a", webpackMode: "eager" */ "./a")',
			'import(/* webpackMode: "eager", webpackChunkName: "a" */ "./a")',
			{code: 'import(/* webpackChunkName: "abc" */ "./a")', options: [{webpackChunknameFormat: '[A-Z][a-z]+'}]},
			{code: 'dynamicImport("./a")', options: [{importFunctions: ['dynamicImport']}]},
			// Upstream bug: an import function called without arguments.
			{code: 'dynamicImport()', options: [{importFunctions: ['dynamicImport']}]},
		],
	},
	'no-nodejs-modules': {
		valid: [
			{code: "import fs from 'node:fs'", options: [{allow: ['node:fs']}]},
			{code: "require('path')", options: [{allow: ['path']}]},
			"import x from 'lodash'",
		],
		invalid: [
			"import fs from 'node:fs'",
			"import x from 'fs/promises'",
			"export * from 'path'",
			"import('os')",
			{code: "import x from 'foo'", settings: {'import/core-modules': ['foo']}},
		],
	},
	'enforce-node-protocol-usage': {
		valid: [
			{code: "import x from 'node:test'", options: ['never']},
			{code: "import x from 'fs'", options: ['always'], settings: {'import/node-version': '14.17.0'}},
			{code: "export { x } from 'node:fs'", options: ['always']},
			{code: 'export const a = 1', options: ['always']},
			{code: "require?.('fs')", options: ['always']},
			{code: 'import(`fs`)', options: ['always']},
		],
		invalid: [
			{code: "export { x } from 'fs'", options: ['always']},
			{code: "export { x } from 'node:fs'", options: ['never']},
			{code: "import('fs')", options: ['always']},
			{code: "import x from 'fs'", options: ['always'], settings: {'import/node-version': '16.0.0'}},
			{code: "import x from 'fs'", options: ['always'], settings: {'import/node-version': 'v16'}},
			{code: "import x from 'fs'", options: ['always'], settings: {'import/node-version': 16}},
		],
	},
	'no-absolute-path': {
		valid: [
			{code: "import x from '/foo'", options: [{esmodule: false}]},
			{code: "require('/foo')", options: [{commonjs: false}]},
			{code: "import x from '/foo'", options: [{ignore: ['^/foo']}]},
		],
		invalid: [
			// Files outside the fixtures, so that the fixes' relative paths do
			// not depend on where the repository is.
			{code: "define(['/foo'], function (foo) {})", options: [{amd: true}], filename: '/foo/bar/index.js'},
			{code: "import x from '/foo'", filename: '/some/deeper/folder/named.js'},
			{code: "import x from '/'", filename: '/foo/index.js'},
		],
	},
	'no-webpack-loader-syntax': {
		valid: [
			"define(['style!css!./a'], function (a) {})",
		],
		invalid: [
			"export * from 'style!css!./a'",
			"import('style!./a')",
		],
	},
	'no-dynamic-require': {
		valid: [
			'require()',
			'import(name)',
			'require(`a`)',
			{code: 'import(`a`)', options: [{esmodule: true}]},
			'foo(name)',
		],
		invalid: [
			{code: 'import(name)', options: [{esmodule: true}]},
			{code: 'import(`a${b}`)', options: [{esmodule: true}]},
			'require(`a${b}`)',
			'require(name, other)',
		],
	},
	'max-dependencies': {
		valid: [
			{code: "import a from './a'; import b from './b'", options: [{}]},
			{code: "import a from './a'; import a2 from './a'", options: [{max: 1}]},
		],
		invalid: [
			{code: "import a from './a'; const b = require('./b')", options: [{max: 1}]},
			{code: "import a from './a'; import('./b')", options: [{max: 1}]},
			{code: "import a from './a'; import b from './b'", options: [{max: 0.5}]},
			{code: "import a from './a'; import b from './b'", options: [{max: 1, ignoreTypeImports: true}]},
		],
	},
	extensions: {
		valid: [
			{code: "import a from './port-cases/p/amb'", options: ['never']},
			{code: "import a from './port-cases/p/amb.js?raw'", options: ['always']},
			{code: "import a from '#/a'", options: ['always', {pathGroupOverrides: [{pattern: '#/**', action: 'ignore'}]}]},
			{code: "import a from 'lib/a'", options: ['always', {pathGroupOverrides: [{pattern: 'LIB/**', patternOptions: {nocase: false}, action: 'ignore'}]}]},
			{code: "import a from './port-cases/p/amb'", options: [{pattern: {js: 'never'}}]},
			{code: "import a from './port-cases/p/amb.js'", options: ['never', {js: 'always'}]},
			{code: "import x from ''", options: ['always']},
		],
		invalid: [
			{code: "import a from './port-cases/p/amb?raw'", options: ['always']},
			{code: "import a from './port-cases/p/amb.js'", options: ['never']},
			{code: "import a from 'lodash/fp'", options: ['always', {pathGroupOverrides: [{pattern: 'lodash/**', action: 'enforce'}]}]},
			{code: "import a from '@scope/pkg/a'", options: ['ignorePackages']},
			{code: "import a from './port-cases/p/amb'", options: [{pattern: {js: 'always'}, ignorePackages: true}]},
			{code: "import a from './port-cases/p/amb'", options: [{checkTypeImports: true, pattern: {js: 'always'}}]},
			{code: "import a from 'fs/x'", options: ['always', {pathGroupOverrides: [{pattern: 'fs/*', action: 'enforce'}]}]},
		],
	},
	'no-useless-path-segments': {
		valid: [
			{code: "import a from './port-cases/p/amb/index.js'"},
			{code: "require('./port-cases/p/../p/amb')"},
		],
		invalid: [
			{code: "import a from './port-cases/p/amb/index.js'", options: [{noUselessIndex: true}]},
			{code: "import a from './port-cases/p/amb/index'", options: [{noUselessIndex: true}]},
			{code: "import a from './port-cases/p/amb/'", options: [{noUselessIndex: true}]},
			{code: "require('./port-cases/p/../p/amb')", options: [{commonjs: true}]},
			{code: "import a from '../files/port-cases/p/amb.js'"},
			{code: "import a from './port-cases//p/amb.js'"},
			{code: "import a from './index.js'", options: [{noUselessIndex: true}]},
		],
	},
	'no-relative-packages': {
		valid: [
			{code: "import a from './sub/thing'", filename: 'port-cases/p/pkg-inner/index.js'},
			{code: "import a from 'inner-pkg'", filename: 'port-cases/p/amb.js'},
		],
		invalid: [
			{code: "import a from './pkg-inner/sub/thing'", filename: 'port-cases/p/amb.js'},
			{code: "import a from './pkg-inner'", filename: 'port-cases/p/amb.js'},
			{code: "require('./pkg-inner/index.js')", filename: 'port-cases/p/amb.js', options: [{commonjs: true}]},
			{code: "import('../amb.js')", filename: 'port-cases/p/pkg-inner/index.js'},
		],
	},
	// The plugin's tests of no-relative-parent-imports use babel-eslint;
	// these are those cases, which Babel parses.
	'no-relative-parent-imports': {
		valid: [
			{code: 'import foo from "./internal.js"', filename: plugin2},
			{code: 'import foo from "./app/index.js"', filename: plugin2},
			{code: 'import foo from "package"', filename: plugin2},
			{code: 'require("./internal.js")', filename: plugin2, options: [{commonjs: true}]},
			{code: 'require("./app/index.js")', filename: plugin2, options: [{commonjs: true}]},
			{code: 'require("package")', filename: plugin2, options: [{commonjs: true}]},
			{code: 'import("./internal.js")', filename: plugin2},
			{code: 'import("./app/index.js")', filename: plugin2},
			{code: 'import(".")', filename: plugin2},
			{code: 'import("path")', filename: plugin2},
			{code: 'import("package")', filename: plugin2},
			{code: 'import("@scope/package")', filename: plugin2},
			{code: 'import foo from "../not-found"', filename: plugin2},
			{code: 'require("../plugin.js")', filename: plugin2},
		],
		invalid: [
			{code: 'import foo from "../plugin.js"', filename: plugin2},
			{code: 'require("../plugin.js")', filename: plugin2, options: [{commonjs: true}]},
			{code: 'import("../plugin.js")', filename: plugin2},
			{code: 'import foo from "./../plugin.js"', filename: plugin2},
			{code: 'import foo from "../../api/service"', filename: plugin2},
			{code: 'import("../../api/service")', filename: plugin2},
			{code: 'export * from "../plugin.js"', filename: plugin2},
		],
	},
	'no-internal-modules': {
		valid: [
			{code: "import a from './port-cases/p/amb/named'", options: [{allow: ['**/port-cases/p/amb/*']}]},
			{code: "import a from './port-cases/p/amb/named'", options: [{allow: ['./port-cases/{p,q}/amb/named']}]},
			{code: "import a from 'lodash/fp'", options: [{allow: ['lodash/*']}]},
			{code: "import a from './port-cases/p/amb/named'", options: [{forbid: ['#comment']}]},
		],
		invalid: [
			{code: "import a from './port-cases/p/amb/named'", options: [{allow: ['#comment']}]},
			{code: "import a from './port-cases/p/amb/named'", options: [{allow: ['port-cases/p/amb']}]},
			{code: "import a from './port-cases/p/amb/named'", options: [{forbid: ['port-cases/p/**']}]},
			{code: "import a from './port-cases/p/amb/named'", options: [{forbid: ['port-cases/*/amb/{named,other}']}]},
			{code: "import a from './port-cases/p/amb/named'", options: [{forbid: ['!**/nothing']}]},
			{code: "import a from './port-cases/p/amb/named'", options: [{forbid: ['*(port-cases)/p/amb/+(named)']}]},
			{code: "import a from './port-cases/p/amb/named'", options: [{forbid: ['port-cases/[a-p]/amb/nam?d']}]},
		],
	},
	'no-restricted-paths': {
		valid: [
			{code: "import a from '../server/one'", filename: 'port-cases/p/restricted/client/index.js', options: [{zones: [{target: path.join(restricted, 'client'), from: path.join(restricted, 'server'), except: ['./one.js']}]}]},
			{code: "import a from '../server/one'", filename: 'port-cases/p/restricted/client/index.js', options: [{zones: [{target: path.join(restricted, 'client'), from: path.join(restricted, 'server', '*.js'), except: ['**/one.js']}]}]},
			{code: "import a from '../server/one'", filename: 'port-cases/p/restricted/client/index.js', options: [{zones: [{target: path.join(restricted, 'other'), from: path.join(restricted, 'server')}]}]},
		],
		invalid: [
			{code: "import a from '../server/two'", filename: 'port-cases/p/restricted/client/index.js', options: [{zones: [{target: path.join(restricted, 'client'), from: path.join(restricted, 'server'), except: ['./one.js'], message: 'Use the API.'}]}]},
			{code: "import a from '../server/two'", filename: 'port-cases/p/restricted/client/index.js', options: [{zones: [{target: path.join(restricted, 'client'), from: [path.join(restricted, 'server'), path.join(restricted, 'server', '*.js')]}]}]},
			{code: "import a from '../server/two'", filename: 'port-cases/p/restricted/client/index.js', options: [{zones: [{target: path.join(restricted, 'client'), from: path.join(restricted, 'server', '*.js'), except: ['./one.js']}]}]},
			{code: "import a from '../server/two'", filename: 'port-cases/p/restricted/client/index.js', options: [{zones: [{target: path.join(restricted, 'client'), from: path.join(restricted, 'server'), except: ['../client']}]}]},
			{code: "import a from '../server/two'", filename: 'port-cases/p/restricted/client/index.js', options: [{basePath: restricted, zones: [{target: 'client', from: ['server', 'server']}]}]},
			{code: "import a from '../server/two'", filename: 'port-cases/p/restricted/client/index.js', options: [{zones: [{target: path.join(restricted, 'c*'), from: path.join(restricted, 'server')}, {target: path.join(restricted, 'client'), from: path.join(restricted, 'server', 'two.js')}]}]},
		],
	},
	'no-extraneous-dependencies': {
		valid: [
			{code: "import a from 'a'", options: [{packageDir: [path.join(files, 'port-cases', 'p', 'bundled-b'), path.join(files, 'port-cases', 'p', 'bundled-a')]}]},
			{code: "import x from 'chai'", options: [{devDependencies: ['**/foo.js']}]},
		],
		invalid: [
			// Upstream bug: the bundledDependencies arrays of the folders
			// are merged by index, so 'chai' of the first is lost.
			{code: "import chai from 'chai'", options: [{packageDir: [path.join(files, 'port-cases', 'p', 'bundled-a'), path.join(files, 'port-cases', 'p', 'bundled-b')]}]},
			{code: "import x from 'chai'", options: [{bundledDependencies: false, packageDir: path.join(files, 'port-cases', 'p', 'bundled-a')}]},
			{code: "import x from 'chai'", options: [{devDependencies: ['**/other.js']}]},
			{code: "import x from 'chai'", options: [{packageDir: path.join(files, 'port-cases', 'p', 'missing')}]},
			{code: "import x from 'chai'", options: [{packageDir: [path.join(files, 'port-cases', 'p', 'missing')]}]},
		],
	},
};
