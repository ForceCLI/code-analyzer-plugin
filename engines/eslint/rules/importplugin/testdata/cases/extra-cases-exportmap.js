// Cases written for the Go port of the eslint-plugin-import rules
// no-cycle, no-deprecated, no-named-as-default, no-named-as-default-member
// and no-self-import, for branches the plugin's tests do not cover with
// the node resolver and code analyzer's Babel options: dynamic imports
// (whose plugin tests use babel-eslint), ignoreExternal with the node
// resolver, side effect imports, doc comments that doctrine does not read
// to the end, doc styles, deep namespaces, re-exports of default and named
// exports, and computed properties. They import the fixtures of
// tests/files/port-cases/g2, which are written for these cases and are not
// files of eslint-plugin-import. generate/extract-import-rule-cases.js
// records what the installed plugin reports for them in testdata/extra;
// each export of this module is the cases of one rule.
'use strict';

const path = require('path');

// The node resolver finds "cycles/external/depth-one" from tests/files,
// which import/external-module-folders makes external.
const externalSettings = {
	'import/resolver': {node: {paths: [path.join(process.cwd(), 'tests', 'files')]}},
	'import/external-module-folders': ['cycles/external'],
};
const zero = 'cycles/depth-zero.js';

module.exports = {
	'no-cycle': {
		valid: [
			{code: 'import { foo } from "cycles/external/depth-one"', filename: zero, options: [{ignoreExternal: true}], settings: externalSettings},
			{code: 'import { foo } from "./external-depth-two"', filename: zero, options: [{ignoreExternal: true}], settings: externalSettings},
			{code: 'import("./es6/depth-three-star")', filename: zero, options: [{allowUnsafeDynamicCyclicDependency: true}]},
			{code: 'import { foo } from "./es6/depth-one-dynamic"', filename: zero, options: [{allowUnsafeDynamicCyclicDependency: true}]},
			{code: 'import { foo } from "../port-cases/g2/cycle/dyn-and-static"', filename: zero, options: [{allowUnsafeDynamicCyclicDependency: true}]},
			{code: 'import { foo } from "./es6/depth-one"', filename: zero, options: [{ignore: ['depth-one']}]},
			{code: 'import { foo } from "./es6/depth-two"', filename: zero, options: [{maxDepth: 1, disableScc: true}]},
			{code: 'var x = require("./es6/depth-one")', filename: zero},
			// Upstream keeps the components of every module of a computed
			// graph for the later files of the run. The graph of depth-one
			// on disk has depth-zero, whose code in the other cases differs
			// from the file on disk: other settings keep this case's
			// components apart from theirs.
			{code: 'import { foo } from "./es6/depth-one"', filename: 'cycles/es6/depth-one.js', settings: {'import/extensions': ['.js']}},
		],
		invalid: [
			{code: 'import { foo } from "cycles/external/depth-one"', filename: zero, settings: externalSettings},
			{code: 'import { foo } from "./external-depth-two"', filename: zero, settings: externalSettings},
			{code: 'import("./es6/depth-three-star")', filename: zero},
			{code: 'import("./es6/depth-three-indirect")', filename: zero},
			{code: 'function bar(){ return import("./es6/depth-one"); }', filename: zero},
			{code: 'import { foo } from "./es6/depth-one-dynamic"', filename: zero},
			{code: 'import { foo } from "../port-cases/g2/cycle/dyn-and-static"', filename: zero},
			{code: 'import { later } from "../port-cases/g2/cycle/static-and-dyn"', filename: zero},
			{code: 'import { foo } from "../port-cases/g2/cycle/export-from"', filename: zero},
			{code: 'export { foo } from "./es6/depth-one"', filename: zero},
			{code: 'export * from "./es6/depth-one"', filename: zero},
			{code: 'import { foo } from "./es6/depth-one"; import { bar } from "./es6/depth-two";', filename: zero},
			{code: 'import { v } from "../port-cases/g2/cycle/via-side-effect"', filename: zero},
			{code: 'import "./es6/depth-one"', filename: zero},
			{code: 'import { foo } from "./es6/depth-one" // not on disk', filename: 'cycles/not-on-disk.js'},
		],
	},
	'no-deprecated': {
		valid: [
			"import { hidden, wrongCase, plain } from './port-cases/g2/dep/tags';",
			"import { 'noDescription' as nd } from './port-cases/g2/dep/tags';",
			"export { noDescription } from './port-cases/g2/dep/tags';",
			"import { tomBlock } from './port-cases/g2/dep/tags';",
			"import { y } from './port-cases/g2/dep/module-without-tag';",
			"import * as ns from './port-cases/g2/dep/ns'; ns['inner']; ns.inner.hidden; ns.missing.y;",
			{code: "import { noDescription } from './port-cases/g2/dep/tags';", settings: {'import/docstyle': ['tomdoc']}},
			{code: "import { noDescription } from './port-cases/g2/dep/tags';", settings: {'import/docstyle': ['other', 'jsdoc']}},
		],
		invalid: [
			"import { noDescription, twoComments, lineAfter, declaratorDoc, Dashed, emptyReturns, applied } from './port-cases/g2/dep/tags';",
			"import def from './port-cases/g2/dep/tags'; def(); const o = { def };",
			"import { noDescription } from './port-cases/g2/dep/tags'; noDescription(); function f(noDescription) { noDescription(); } ({ noDescription: 1 });",
			"import * as ns from './port-cases/g2/dep/ns'; ns.inner.noDescription(); ns.noDescription(); ns.inner.twoComments.x;",
			"import { inner } from './port-cases/g2/dep/ns'; inner.lineAfter; inner.plain;",
			"import { x } from './port-cases/g2/dep/module-no-description';",
			"import { y } from './port-cases/g2/dep/module-no-description'; import d from './deprecated-file';",
			{code: "import { tomBlock, noDescription } from './port-cases/g2/dep/tags';", settings: {'import/docstyle': ['tomdoc']}},
			{code: "import { noDescription } from './port-cases/g2/dep/tags';", settings: {'import/docstyle': ['jsdoc', 'other']}},
			{code: "import { noDescription } from './port-cases/g2/dep/tags';", settings: {'import/docstyle': 'jsdoc'}},
		],
	},
	'no-named-as-default': {
		valid: [
			"import foo from './port-cases/g2/nad/same-binding';",
			"import foo from './port-cases/g2/nad/cjs';",
			"import bar from './port-cases/g2/nad/esm';",
			"import { default as foo } from './port-cases/g2/nad/esm';",
			"import * as foo from './port-cases/g2/nad/esm';",
		],
		invalid: [
			"import foo from './port-cases/g2/nad/esm';",
			"import foo from './port-cases/g2/nad/local-and-reexport';",
			"import foo from './port-cases/g2/nad/two-bindings';",
			"import foo from './port-cases/g2/nad/cjs-reexport';",
			"import foo, { foo as bar } from './port-cases/g2/nad/esm'; import foo2 from './port-cases/syntax-error';",
		],
	},
	'no-named-as-default-member': {
		valid: [
			"import bar from './bar'; bar['foo']; const { 'foo': x, ...rest } = bar;",
			"import bar from './bar'; bar.default; bar.baz.foo; foo.bar; this.foo;",
			"import foo from './port-cases/g2/nad/two-bindings'; foo.foo;",
			"import foo from './port-cases/g2/nad/cjs'; foo.foo;",
		],
		invalid: [
			"import bar from './bar'; bar[foo];",
			"import bar from './bar'; const { [foo]: x } = bar;",
			"import a from './bar'; import b from './named-exports'; b.a; a.foo; b.b; const { d, foo } = b;",
			"import bar from './malformed.js'; bar.foo;",
			"import foo from './port-cases/g2/nad/local-and-reexport'; foo.foo;",
		],
	},
	'no-self-import': {
		valid: [
			{code: "require('./no-self-import', 2)", filename: 'no-self-import.js'},
			{code: 'require(`./no-self-import`)', filename: 'no-self-import.js'},
			{code: "define(['./no-self-import'], function (s) {})", filename: 'no-self-import.js'},
			{code: "import x from './no-self-import.json'", filename: 'no-self-import.js'},
		],
		invalid: [
			{code: "import('./no-self-import')", filename: 'no-self-import.js'},
			{code: "export * from './no-self-import'", filename: 'no-self-import.js'},
			{code: "export { a } from './no-self-import.js'", filename: 'no-self-import.js'},
			{code: "import x from '.'", filename: 'no-self-import-folder/index.js'},
		],
	},
};
