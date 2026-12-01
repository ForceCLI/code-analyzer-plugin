// Cases for the rules of @lwc/eslint-plugin-lwc-platform 6.3.0, whose
// tests are not published, covering the branches of each rule. The
// no-inline-disable cases name rules that do not exist, which ESLint and
// this port report alike.
// generate/extract-plugin-rule-cases.js records what the installed plugin
// reports for them in testdata.
'use strict';

const interopMethods = {
	'no-interop-create': 'createComponent',
	'no-interop-dispatch': 'dispatchGlobalEvent',
	'no-interop-execute': 'executeGlobalController',
	'no-interop-execute-controller-with-client-def': 'executeControllerWithClientSideActionDef',
	'no-interop-execute-privileged': 'unstable_executeGlobalControllerPrivileged',
	'no-interop-execute-raw-response': 'executeGlobalControllerRawResponse',
	'no-interop-execute-with-callback': 'executeGlobalControllerWithCallback',
	'no-interop-get-event': 'getEventDef',
	'no-interop-get-module': 'getModule',
	'no-interop-is-external-definition': 'isExternalDefinition',
	'no-interop-load-definitions': 'unstable_loadComponentDefs',
	'no-interop-register': 'registerModule',
	'no-interop-render': 'renderComponent',
	'no-interop-sanitize': 'sanitizeDOM',
};

function methodCases(method, module) {
	return {
		valid: [
			`import { ${method} } from 'other';`,
			`import ${method} from '${module}';`,
			`import * as ns from '${module}'; ns.${method}();`,
			`import { other } from '${module}';`,
			`import { '${method}' as m } from '${module}';`,
			`export { ${method} } from '${module}';`,
		],
		invalid: [
			`import { ${method} } from '${module}';`,
			`import def, { ${method} as m, other } from '${module}';`,
		],
	};
}

function moduleCases(module) {
	return {
		valid: [`import foo from '${module}/sub';`, `import foo from 'other'; const m = import('${module}');`, `export * from '${module}';`],
		invalid: [
			`import '${module}';`,
			`import def from '${module}';`,
			`import * as ns from '${module}';`,
			`import def, * as ns from '${module}';`,
			`import def, { a, b } from '${module}';`,
			`import { a } from '${module}';`,
		],
	};
}

const cases = {
	'no-aura': {
		valid: ['const A = 1; a.A;', '$A_x; A$;'],
		invalid: ['$A.get("x");', 'const $A = 1; foo.$A; ({$A: 1}); function f($A) {}'],
	},
	'no-aura-libs': {
		valid: ["import a from 'c/foo';", "import a from 'a:b:c';", "import a from 'a-b:c';", "import a from ':b';", "import a from 'a:b\\n';"],
		invalid: ["import a from 'c:foo';", "import 'ui_x:lib9';", "import * as a from 'A1:_';"],
	},
	'no-community-import': {
		valid: ["import a from 'salesforce/community';", "import a from '@salesforce/site/Id';"],
		invalid: ["import a from '@salesforce/community/Id';", "import '@salesforce/communityX';"],
	},
	'no-site-import': {
		valid: ["import a from '@salesforce/community/Id';"],
		invalid: ["import a from '@salesforce/site/Id';", "import '@salesforce/sites';"],
	},
	'no-create-context-provider': methodCases('createContextProvider', 'lwc'),
	'no-lds-aura-controller-method': methodCases('UnstableAuraControllerMethod', 'force/ldsAuraControllerMethod'),
	'no-interop': moduleCases('aura'),
	'no-interop-module-instrumentation': moduleCases('aura-instrumentation'),
	'no-interop-module-storage': moduleCases('aura-storage'),
	'no-wire-service': {
		valid: ["import a from 'wire-service/x';", "export * from 'wire-service';"],
		invalid: ["import 'wire-service';", "import { register } from 'wire-service';"],
	},
	'no-deprecated-module-import': {
		valid: [
			"import a from 'old';",
			{code: "import a from 'new'; export const x = 1;", options: [{deprecated: ['old']}]},
			{code: 'const a = 1; export { a };', options: [{deprecated: ['old']}]},
		],
		invalid: [
			{code: "import a from 'old'; export * from 'old'; export { b } from 'old'; export * as c from 'old';", options: [{deprecated: ['old', 'other']}]},
			{code: "import a from 'old';", options: [{}]},
			{code: 'const x = 1;', options: [{}]},
		],
	},
	'no-dynamic-import-identifier': {
		valid: ["import('a');", 'import(`a`);', "import('a', { with: { type: 'json' } });"],
		invalid: ['import(a);', "import('a' + b);", 'import(`a${b}`);', 'import(a.b);', 'import(f());'],
	},
	'no-restricted-namespaces': {
		valid: [
			"import a from 'c/foo';",
			"import a from './forcegen/x';",
			"import a from '../forcegen/x';",
			"import a from 'forcegen';",
			'import(`forcegen/${x}`);',
			'import(a);',
			{code: "import a from 'forcegen/x';", options: [{namespaces: ['other']}]},
		],
		invalid: [
			"import a from 'forcegen/x';",
			"export * from 'forcegen/x'; export { a } from 'forcegen/a/b';",
			"import('forcegen/x'); import(`forcegen/y`);",
			{code: "import a from '/x'; import b from 'ns/y';", options: [{namespaces: ['', 'ns']}]},
		],
	},
	'no-inline-disable': {
		valid: [
			'/* eslint-disable-line rule-a */',
			'// eslint-disable-line',
			'// eslint-disable-next-line   ',
			'// eslint-disable rule-a',
			'//eslint-enable-line rule-a',
			{code: 'foo(); // eslint-disable-line rule-a', filename: 'src/a.js', options: [{whitelist: {'rule-a': ['src/**']}}]},
			{code: 'foo(); // eslint-disable-line rule-a', filename: 'src/.a/b.js', options: [{whitelist: {'rule-a': ['src/**']}}]},
		],
		invalid: [
			'foo(); // eslint-disable-line rule-a',
			'// eslint-disable-next-line rule-a, rule-b\nfoo();',
			'  foo(); //   eslint-disable-line  a,,b ',
			'// eslint-disable-lines foo',
			'// eslint-disable-line -- reason',
			'// eslint-disable-line rule-a',
			{code: 'foo(); // eslint-disable-line rule-a, rule-b', filename: 'src/a.js', options: [{whitelist: {'rule-a': ['lib/**'], 'rule-b': ['src/*.js']}}]},
		],
	},
	'no-process-env': {
		valid: [
			'const process = {}; process.env.FOO;',
			'foo.process; process(); x.process.env;',
			'process.env["FOO"];',
			'function f() { var process; process.env.X; }',
		],
		invalid: [
			'process;',
			'process.env.FOO;',
			'process.exit();',
			"process['env'];",
			'process.env;',
			'const x = process.env;',
			'a[process.env];',
			'global.process;',
			'global.process.env;',
			'global.process.env.FOO;',
			'const process = 1; function f() { process.env.X; process; }',
			'x = global.process.env["a"];',
		],
	},
	'valid-dynamic-import-hint': {
		valid: [
			"import('a');",
			"import('a' /* \"@salesforce/client/formFactor\": \"SMALL\" */);",
			"import('a' /*\"@salesforce/client/formFactor\" : \"LARGE\"*/);",
			"import('a') /* comment */;",
			"import(/* before */ 'a');",
		],
		invalid: [
			"import('a' /* comment */);",
			"import('a' // comment\n);",
			"import('a' /* \"@salesforce/client/formFactor\": \"MEDIUM\" */);",
			"import('a' /* \"key\": \"value\" */);",
			"import(a /* \"@salesforce/client/formFactor\": \"SMALL\" */);",
			"import(`a` /* \"x\": \"\" */ /* second */);",
			"import('a' /* \"a b\": \"c\" */);",
			"import('a' /* \"toString\": \"c\" */);",
		],
	},
	'no-dynamic-import': {
		valid: [
			'const a = 1;',
			{code: "import('a');", options: [{allowStringLiteral: true}]},
			{code: "import('./a', { with: { type: 'json' } });", options: [{allowStringLiteral: true}]},
		],
		invalid: [
			"import('a');",
			'import(a);',
			"import(\n  'a'\n);",
			"async function f() { await import('a'); return import(`b`); }",
			{code: 'import(`a`);', options: [{allowStringLiteral: true}]},
			{code: 'import(a);', options: [{allowStringLiteral: true}]},
			{code: 'import(1);', options: [{allowStringLiteral: true}]},
			{code: "import('a' + b);", options: [{allowStringLiteral: true}]},
			{code: "import('a');", options: [{allowStringLiteral: false}]},
			{code: "import('a');", options: [{}]},
		],
	},
	'no-dynamic-import-relative-path-string': {
		valid: [
			"import('a');",
			"import('@salesforce/x');",
			"import('.a');",
			"import('/a');",
			"import('..');",
			"import('.');",
			"import('.\\\\a');",
			'import(`./a`);',
			'import(a);',
			"import('./' + a);",
			"import a from './a';",
			"export * from '../a';",
		],
		invalid: [
			"import('./a');",
			"import('../a');",
			"import('./');",
			"import(\n  '../a/b.js'\n);",
			"import('./a', { with: { type: 'json' } });",
			"async function f() { return [await import('./a'), await import('../b')]; }",
			// Literals that are not strings: upstream calls startsWith on
			// the value and throws.
			'import(1);',
			'import(null);',
			'import(true);',
			'import(/a/);',
			'import(1n);',
		],
	},
	'valid-offline-wire': offlineWireCases(),
};

// offlineWireCases are the cases of valid-offline-wire. Upstream reads its
// options without a check: without options, and with options for an
// adapter that is not imported, it throws.
function offlineWireCases() {
	const options = [
		{
			adapters: [
				{module: 'lightning/uiRecordApi', identifier: 'getRecord'},
				{module: 'lightning/uiGraphQLApi', identifier: 'graphql'},
				{module: 'lightning/uiGraphQLApi', identifier: 'gql'},
				{module: 'lightning/ui*Api', identifier: 'get{ObjectInfo,PicklistValues}'},
			],
			ignoredadapters: [{module: 'c/ignored', identifier: '*'}],
		},
	];
	const empty = [{adapters: [], ignoredadapters: []}];
	const header = "import { LightningElement, api, wire } from 'lwc';\nimport { getRecord } from 'lightning/uiRecordApi';\n";
	const withOptions = code => ({code: header + code, options});
	return {
		valid: [
			'class A { @api x; @foo() y; @wire() z; }',
			withOptions("export default class A extends LightningElement {\n  @api recordId;\n  @wire(getRecord, { recordId: '$recordId', fields: ['Account.Name'] }) record;\n}"),
			withOptions("class A { @wire(getRecord, { recordId: '$recordId.id', layoutTypes: ['Full', 1, null, true, /x/], a: { b: 'c', d: ['$recordId'] } }) r; @api recordId; }"),
			withOptions("class A { @wire(getRecord, { recordId: '$other.data.Id' }) r; @wire(getRecord) other; }"),
			withOptions("class A { @wire(getRecord, { recordId: '$handler' }) r; @wire(getRecord, {}) handler() {} }"),
			withOptions("class A { get id() { const x = 1; return '001'; } @wire(getRecord, { recordId: '$id' }) r; }"),
			withOptions("import USER_ID from '@salesforce/user/Id';\nclass A { @wire(getRecord, { recordId: USER_ID }) r; }"),
			withOptions("import { getRecord as getIt } from 'lightning/uiRecordApi';\nclass A { @wire(getIt, { recordId: 'a' }) r; }"),
			withOptions("import { getObjectInfo } from 'lightning/uiObjectInfoApi';\nclass A { @wire(getObjectInfo, { objectApiName: 'Account' }) r; }"),
			withOptions("import { foo } from 'c/ignored';\nclass A { @wire(foo, { a: b }) r; }"),
			withOptions("import { gql, graphql } from 'lightning/uiGraphQLApi';\nclass A { get query() { return gql`query { a }`; } @wire(graphql, { query: '$query' }) r; }"),
			withOptions("import { gql as q, graphql } from 'lightning/uiGraphQLApi';\nclass A { get query() { return q`query { a }`; } @wire(graphql, { query: '$query' }) r; }"),
			withOptions("import { gql, graphql } from 'lightning/uiGraphQLApi';\nclass A { @wire(graphql, { query: gql`query { a }`, variables: { a: gql`x` } }) r; }"),
			withOptions("class A { @wire(getRecord, { recordId, fields: x }) a; @wire(getRecord, { [k]: x }) b; @wire(getRecord, { m() {}, fields: x }) c; @wire(getRecord, { ...x, fields: y }) d; }"),
			withOptions("class A { @wire(getRecord, { a: { b, c: x } }) a; @wire(getRecord, { a: { [b]: 1, c: x } }) b; @wire(getRecord, { a: { ...b } }) c; }"),
			withOptions("class A { @wire(getRecord, { a: x }) @api b; @track @wire(getRecord, { a: x }) c; }"),
			withOptions('class A { @wire(getRecord, config) a; @wire(getRecord, []) b; }'),
			withOptions("class A { get id() { if (x) { return '1'; } return '2'; } @wire(getRecord, { recordId: '$id' }) a; }"),
			withOptions("class A { get id() { return '1'; return x; } @wire(getRecord, { recordId: '$id' }) a; }"),
		],
		invalid: [
			"fetch = 1; const XMLHttpRequest = 1; new XMLHttpRequest(); function f(fetch) { fetch(); } let window; window.fetch();",
			{code: "class A { @wire(api.getRecord, { a: 'b' }) a; @wire(...args) b; @wire('adapter') c; }", options: empty},
			"fetch('/x');\nwindow.fetch('/y');\nnew XMLHttpRequest();\nnew window.XMLHttpRequest();\nclass A { m() { return fetch; } }",
			"window['fetch']; window[fetch]; window.XMLHttpRequest; window?.fetch(); typeof XMLHttpRequest;",
			{code: 'fetch(); window.fetch();', options},
			{code: "fetch(); class A { @wire(getRecord, { a: 'b' }) a; }", options: empty},
			withOptions("import { getFoo } from 'c/foo';\nclass A { @wire(getFoo) a; @wire(getFoo, { a: x }) b; }"),
			withOptions("import { getRecord as getIt } from 'c/foo';\nclass A { @wire(getIt) a; }"),
			withOptions("import getFoo from 'lightning/uiRecordApi';\nclass A { @wire(getFoo) a; }"),
			withOptions("class A { @wire(getRecord, { recordId: '$missing' }) a; }"),
			withOptions("class A { @api recordId; @wire(getRecord, { recordId: '$recordId', fields: ['a', '$fields'] }) a; }"),
			withOptions("class A { get id() { return this.x; } @wire(getRecord, { recordId: '$id' }) a; }"),
			withOptions("class A { @wire(getRecord, { recordId: someVar }) a; }"),
			withOptions("import X from 'c/x';\nclass A { @wire(getRecord, { recordId: X }) a; }"),
			withOptions("import { X } from 'c/x';\nclass A { @wire(getRecord, { recordId: X }) a; }"),
			withOptions("import { X as Y } from 'c/x';\nclass A { @wire(getRecord, { recordId: Y }) a; }"),
			withOptions("class A { @wire(getRecord, { recordId: this.x }) a; }"),
			withOptions("class A { @wire(getRecord, { recordId: 'a', fields: `x` }) a; }"),
			withOptions("class A { @wire(getRecord, { a: /x/, b: f() }) a; }"),
			withOptions("class A { @wire(getRecord, { a: 1n, b: f() }) a; }"),
			withOptions("class A { @wire(getRecord, { a: 'x', b: [1, ...c] }) a; }"),
			withOptions("class A {\n  @wire(getRecord, {\n    a: x\n  })\n  handler({ data }) {}\n}"),
			withOptions("import { gql } from 'lightning/uiGraphQLApi';\nclass A { @wire(getRecord, { query: tag`x` }) a; @wire(getRecord, { query: gql`x` }) b; }"),
			{code: "import { gql, graphql } from 'lightning/uiGraphQLApi';\nclass A { @wire(graphql, { query: gql`x` }) a; }", options: [{adapters: [{module: 'lightning/uiGraphQLApi', identifier: 'graphql'}], ignoredadapters: []}]},
			{code: "class A { @wire(api.getRecord, { a: 'b' }) a; @wire(foo.bar) b; }", options: empty},
			{code: "import { getRecord } from 'lightning/uiRecordApi';\nclass A { @wire(getRecord, { a: 'b' }) a; }", options: empty},
			// Upstream keeps the message and the value of the last failed
			// parameter across decorators.
			withOptions("class A { @wire(getRecord, { a: someVar }) a; @wire(getRecord, { b: '$missing' }) b; }"),
			withOptions("class A { @wire(getRecord, { a: someVar }) a; @wire(getRecord, { b: this.x }) b; }"),
			withOptions("class A { get id() { return x; } @wire(getRecord, { a: '$id' }) a; @wire(getRecord, { b: '$missing' }) b; }"),
			withOptions("class A { @wire(getRecord, { a: 'x', b: this.y }) a; }"),
			// Upstream throws: without options it calls some on null; for an
			// adapter that is not imported it gives minimatch an undefined
			// module; for a hole in an array it reads type of null.
			"import { getRecord } from 'lightning/uiRecordApi';\nclass A { @wire(getRecord, { recordId: '$recordId' }) a; }",
			'class A { @wire(getFoo) a; }',
			withOptions('class A { @wire(getFoo) a; }'),
			withOptions('class A { @wire(api.getRecord) a; }'),
			withOptions("class A { @wire(getRecord, { fields: [, 'a'] }) a; }"),
		],
	};
}

for (const [rule, method] of Object.entries(interopMethods)) {
	cases[rule] = methodCases(method, 'aura');
}

module.exports = cases;
