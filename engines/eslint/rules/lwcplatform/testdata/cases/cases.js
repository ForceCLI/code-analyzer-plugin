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
};

for (const [rule, method] of Object.entries(interopMethods)) {
	cases[rule] = methodCases(method, 'aura');
}

module.exports = cases;
