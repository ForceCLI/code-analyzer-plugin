// Cases written for the Go port of the eslint-plugin-import rules, for
// branches the plugin's tests do not cover with the node resolver: export
// star cycles, imported namespaces, package "module" entries, parse
// errors, CommonJS modules with dynamic imports and the resolver
// settings. They import the fixtures of tests/files/port-cases, which are
// written for these cases and are not files of eslint-plugin-import.
// generate/extract-import-rule-cases.js records what the installed plugin
// reports for them in testdata/extra; each export of this module is the
// cases of one rule.
'use strict';

module.exports = {
	default: {
		valid: [
			"import d from 'fs';",
			"import d from './port-cases/ns';",
			{code: "import d from './port-cases/inner';", settings: {'import/ignore': ['inner']}},
			{code: "import d from './port-cases/inner';", settings: {'import/extensions': ['.jsx']}},
			{code: "import d from './port-cases/inner';", settings: {'import/core-modules': ['./port-cases/inner']}},
			{code: "import d from 'modpkg';", filename: 'port-cases/pkg/bar.js'},
		],
		invalid: [
			"import d from './port-cases/dyn';",
			"import d, { x } from './port-cases/inner';",
			"import d from './port-cases/syntax-error';",
			{code: "import d from './port-cases/inner'; import e from './port-cases/dyn';", settings: {'import/resolver': 'webpack'}},
			{code: "import d from './port-cases/inner';", settings: {'import/resolver': {node: {extensions: ['.js']}}}},
		],
	},
	named: {
		valid: [
			"import { x, y, p, r, s } from './port-cases/inner';",
			"import { inner, star } from './port-cases/ns';",
			"import { something } from './port-cases/dyn';",
			"import { fromModule } from 'modpkg';",
			{code: "import { fromModule } from 'modpkg';", filename: 'port-cases/pkg/bar.js'},
			{code: "const { x } = require('./port-cases/inner');", options: [{commonjs: true}]},
		],
		invalid: [
			"import { a, b } from './port-cases/a';",
			"import { zz } from './port-cases/a';",
			"import { y } from './port-cases/syntax-error';",
			"export { nope, x as 'z' } from './port-cases/inner';",
			{code: "import { fromMain } from 'modpkg';", filename: 'port-cases/pkg/bar.js'},
			{code: "const { x, nope, ...rest } = require('./port-cases/inner'); const { q } = require('./port-cases/ns');", options: [{commonjs: true}]},
			{code: "const { a } = require();", options: [{commonjs: true}]},
		],
	},
	namespace: {
		valid: [
			"import * as ns from './port-cases/ns'; function f(ns) { ns.zz; }",
			{code: "import * as ns from './port-cases/inner'; ns[x];", options: [{allowComputed: true}]},
		],
		invalid: [
			"import * as ns from './port-cases/ns'; ns.inner.x; ns.inner.zz; ns.zz; ns['x']; ns.inner = 1; ns.star.q;",
			"import * as ns from './port-cases/ns'; const { inner: { x, q }, [k]: v, ...rest } = ns; const { nope } = ns;",
			"import * as ns from './port-cases/ns'; const a = <ns.inner />; const b = <ns.nope />;",
			"import { inner } from './port-cases/ns'; inner.x; inner.nope;",
			"import def from './port-cases/ns'; def.y; def.q;",
			"import * as ns from './port-cases/dyn'; import * as cycle from './port-cases/a';",
			"import * as bad from './port-cases/syntax-error';",
			"import * as ns from './port-cases/reexport-missing'; const { nope, x } = ns; ns.nope.y;",
		],
	},
	export: {
		valid: ["export * as star from './port-cases/inner'; export const star2 = 1;"],
		invalid: [
			"export * from './port-cases/inner'; export const x = 2;",
			"export * from './port-cases/dyn';",
			"export * as 'str' from './port-cases/inner'; export const y = 1;",
			"export * from './port-cases/syntax-error';",
			"export * from './port-cases/inner'; export * from './port-cases/ns';",
			"const p = 1; export { p }; export * from './port-cases/inner';",
			"export * from './port-cases/a';",
			{code: "export * from './b';\nexport const a = 1;\n", filename: 'port-cases/a.js'},
		],
	},
};
