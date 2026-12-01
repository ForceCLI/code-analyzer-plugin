// Cases for branches of the @lwc/eslint-plugin-lwc rules that the plugin's
// tests do not cover: nodes for which the rules read a property of
// undefined and throw, private names, string literal import names, keys of
// Object.prototype, file names, options and the reachability analysis of
// the SSR rules. generate/extract-plugin-rule-cases.js records
// what the installed plugin reports for them in testdata/extra.
'use strict';

module.exports = {
	'no-api-reassignments': {
		valid: [],
		invalid: ['class Foo { static {} @api foo; bar() { this.foo = 1; } }'],
	},
	'valid-api': {
		valid: [
			'class Foo { @api #onfoo; static { } }',
			"class Foo { @api 'onfoo' = true; @api [onbar] = 1 }",
		],
		invalid: [
			'@api class Foo {}',
			'class Foo { @api static foo = true; @api(1) bar; @api get dataFoo() {} }',
			'class Foo { @api foo_Bar; @api ondata; @api tabindex; @api slot }',
			{code: 'class Foo { @api foo_Bar; @api fooBar_ }', options: [{disallowUnderscoreUppercaseMix: true}]},
			'class Foo { @api foo; @api foo() {} @api "foo"; @api #foo }',
		],
	},
	'valid-track': {
		valid: ['class Foo { @track #x; @track.foo y }'],
		invalid: ['@track class Foo {}', 'class Foo { @track static x; @track get y() {} @track() w }'],
	},
	'valid-wire': {
		valid: [],
		invalid: [
			'@wire(getFoo) class Foo {}',
			'class Foo { @wire(getFoo, config) a; @wire(...args) b; @wire(getFoo) static c; @wire(getFoo) get d() {} @wire f }',
		],
	},
	'no-leading-uppercase-api-name': {
		valid: ['class Foo { @api foo; @api "Bar"; @api #Baz }'],
		invalid: ['class Foo { @api _foo; @api $bar; @api Élan; @api ünder }', 'class Foo { static {} @api Foo }'],
	},
	'valid-graphql-wire-adapter-callback-parameters': {
		valid: [
			'class Foo { @wire(graphql) foo({errors}) {} @wire(other) bar({error}) {} }',
			'class Foo { @wire(graphql) foo(a, {data}, {error}) {} }',
		],
		invalid: [
			'class Foo { @wire(graphql) foo(a, {error}) {} }',
			'class Foo { @wire(graphql) foo({...rest}) {} }',
			'class Foo { @dec(graphql, 1) foo({data, error: e}) {} }',
			'class Foo { @(new Wire(graphql)) foo({error}) {} }',
		],
	},
	'no-template-children': {
		valid: ['const {foo} = this.template; const {template: t} = this; const {template: {bar}} = this;'],
		invalid: [
			'const {...rest} = this.template;',
			'const {...rest} = this;',
			'const {template: {...rest}} = this;',
			'const {foo, children, firstChild} = this.template;',
			'const {template: {foo, lastChild}} = this;',
			'this.template.childNodes; this.template["children"]; this["template"].children;',
		],
	},
	'no-deprecated': {
		valid: [
			"import { LightningElement as LE } from 'lwc'; class Foo extends LE { static ['observedAttributes'] = []; attributeChangedCallback = 1; static attributeChangedCallback() {} }",
			"import { api } from 'lwc'; import { LightningElement } from 'lwc'; class Foo extends LightningElement { static observedAttributes = [] }",
		],
		invalid: [
			"import { LightningElement as LE } from 'lwc'; class Foo extends LE { static observedAttributes = []; static get observedAttributes() {} attributeChangedCallback() {} static {} }",
			"import lwc, { LightningElement } from 'lwc'; class Foo extends LightningElement {}",
			"import { 'LightningElement' as LE, LightningElement } from 'lwc'; class Foo extends LightningElement { attributeChangedCallback() {} }",
		],
	},
	'no-attributes-during-construction': {
		valid: [
			"import { LightningElement } from 'lwc'; class Foo extends LightningElement { #title; get role() {} constructor() { super(); this.role = 1; this['title'] = 2; } }",
		],
		invalid: [
			"import { LightningElement } from 'lwc'; class Foo extends LightningElement { #id; constructor() { super(); this.#id = 1; this.title = 2; this.ariaLabel = 3; [this.lang] = []; } }",
			"import { LightningElement } from 'lwc'; const Foo = class extends LightningElement { 'hidden' = 1; constructor() { this.hidden = true; } }",
		],
	},
	'no-disallowed-lwc-imports': {
		valid: [{code: "import 'lwc'; export * from 'lwc'; export {foo} from 'lwc';", options: [{allowBareImports: true, allowExports: true}]}],
		invalid: [
			"import { 'api' as a, foo } from 'lwc'; export { 'track' as t, bar } from 'lwc'; export {} from 'lwc';",
			{code: "import { undefined as u } from 'lwc';", options: [{allowlist: ['undefined']}]},
		],
	},
	'newer-version-available': {
		valid: ["import foo from 'lightning/graphql';"],
		invalid: [
			"import { 'refreshGraphQL' as r, gql } from 'lightning/uiGraphQLApi';",
			"import * as api from 'lightning/uiGraphQLApi';",
			"import x from 'toString';",
			{code: "import { a, b } from 'old';", options: [{modulesWithNewerVersions: {old: {replacement: 'new', message: 'Use new.', removedExports: ['a']}}}]},
			{code: "import { b } from 'old';", options: [{modulesWithNewerVersions: {old: {replacement: '', message: 'Use new.'}}}]},
		],
	},
	'no-async-operation': {
		valid: ['function f(setTimeout) { setTimeout(); } let window; window.setInterval();'],
		invalid: ['setTimeout(); window["requestAnimationFrame"](); window.setInterval?.(); window?.setTimeout(); { requestAnimationFrame(); }'],
	},
	'prefer-custom-event': {
		valid: ['class Event {} new Event();'],
		invalid: ['new Event("x"); function f() { new Event(); }'],
	},
	'no-unknown-wire-adapters': {
		valid: [
			{code: "import { getRecord } from 'lightning/uiRecordApi'; class Foo { @wire(getRecord) a; }", options: [{adapters: [{module: 'lightning/**', identifier: '*'}]}]},
		],
		invalid: [
			{code: "import { 'getRecord' as g } from 'lightning/uiRecordApi'; class Foo { @wire(g) a; }", options: [{adapters: [{module: 'other', identifier: '*'}]}]},
			{code: 'const getFoo = 1; class Foo { @wire(getFoo) a; @wire(unknown) b; }', options: [{adapters: []}]},
			{code: "import * as ns from 'adapter'; class Foo { @wire(ns) a; }", options: [{adapters: [{module: 'adapter', identifier: '*'}]}]},
			{code: 'class Foo { @wire(window) a; }', languageOptions: {globals: {window: 'readonly'}}, options: [{adapters: []}]},
			{code: "import getFoo from 'adapter-foo'; @wire(getFoo) class Foo {} @wire(other) class Bar {}", options: [{adapters: [{module: 'adapter-foo', identifier: 'default'}]}]},
			"import { getFoo } from 'adapter'; class Foo { @wire(getFoo) a; }",
		],
	},
	'no-unexpected-wire-adapter-usages': {
		valid: [
			{code: "import { 'getRecord' as g } from 'lightning/uiRecordApi'; g();", options: [{adapters: [{module: 'lightning/uiRecordApi', identifier: 'getRecord'}]}]},
		],
		invalid: [
			"import { getRecord } from 'lightning/uiRecordApi'; getRecord();",
			{code: "import getRecord, * as ns from 'lightning/uiRecordApi'; getRecord(); class A { @wire(getRecord) a; @wire() b; @foo(getRecord) c; } const x = <getRecord />;", options: [{adapters: [{module: 'lightning/uiRecordApi', identifier: 'default'}]}]},
		],
	},
	'no-dupe-class-members': {
		valid: [
			'class A { get #a() {} set #a(v) {} }',
			'class A { static {} foo() {} static {} }',
			'class A { foo() { class B { foo() {} } } bar() {} }',
			'class A { [`a`]() {} a() {} [1]; 1() {} }',
		],
		invalid: [
			'class A { 1n() {} 1() {} 0x10() {} 16() {} 1.0() {} 1e21() {} "1e+21"() {} 0.0000001() {} "1e-7"() {} }',
			'class A { "\\u0066oo"() {} foo() {} null() {} "null"() {} __proto__() {} "__proto__"() {} }',
			'class A { static {} foo() {} static {} foo; }',
			'class A { @api foo; @api foo; @api get bar() {} @track bar; }',
			'class A { foo() { class B { foo() {} foo; } } foo; }',
			'class A {\n  foo() {}\n  foo() {\n    return 1;\n  }\n}',
			'class A { get foo() {} get foo() {} set foo(v) {} set foo(v) {} static set foo(v) {} static set foo(v) {} }',
			// Upstream names every private member '', so members with
			// different private names are reported as duplicates.
			'class A { #a; #b; }',
			'class A { #a() {} get #b() {} set #c(v) {} static #d; static #e() {} }',
			'class A { #a; ""() {} a; }',
		],
	},
	'consistent-component-name': {
		valid: [
			{code: "import { LightningElement } from 'lwc'; export class Foo extends LightningElement {}", filename: 'foo.js'},
			{code: "import { LightningElement } from 'lwc'; export default class Foo extends lwc.LightningElement {}", filename: 'bar.js'},
			{code: "import { LightningElement } from 'lwc'; const Bar = class extends LightningElement {};", filename: 'foo.js'},
			{code: "import { foo } from 'lwc'; import { LightningElement } from 'lwc'; class Bar extends LightningElement {}", filename: 'foo.js'},
			{code: "import { 'LightningElement' as LE } from 'lwc'; class Bar extends LE {}", filename: 'foo.js'},
			{code: "import { LightningElement } from 'lwc'; class Foo extends LightningElement {}", filename: 'some.dir/foo.js'},
		],
		invalid: [
			"import { LightningElement } from 'lwc'; class Foo extends LightningElement {}",
			{code: "import { LightningElement as LE } from 'lwc'; export default class Bar extends LE {}", filename: 'a/b/myCmp/myCmp.js'},
			{code: "import { LightningElement } from 'lwc'; export default @api class extends LightningElement {}", filename: 'foo.js'},
			{code: "import { LightningElement } from 'lwc'; export default class /* c */ extends LightningElement {}", filename: 'foo.js'},
			{code: "import { LightningElement } from 'lwc'; class Foo extends LightningElement {}", filename: 'ßtraße.js'},
			{code: "import { LightningElement } from 'lwc'; class Foo extends LightningElement {}", filename: 'ŉx.js'},
			{code: "import { LightningElement } from 'lwc'; class Foo extends LightningElement {}", filename: 'éclair.js'},
			{code: "import { LightningElement } from 'lwc'; class Foo extends LightningElement {}", filename: '\u{1F600}x.js'},
			{code: "import { LightningElement } from 'lwc'; class Foo extends LightningElement {}", filename: '.hidden.js'},
			{code: "import { LightningElement } from 'lwc'; class Foo extends LightningElement {}", filename: 'a.b.c.js'},
			{code: "import { LightningElement } from 'lwc'; class Foo extends LightningElement {}", filename: 'some.dir/bar.d.js'},
			{code: "import lwc, { LightningElement } from 'lwc'; class Foo extends LightningElement {}", filename: 'bar.js'},
			{code: "import { LightningElement } from 'lwc'; class Foo extends LightningElement {} class Baz extends LightningElement {} export default class extends LightningElement {}", filename: 'baz.js'},
		],
	},
	'no-async-await': {
		valid: ['function* g() { yield 1; } const f = () => {};'],
		invalid: ['class A { async m() {} static async *g() {} } const o = { async p() {}, q: async function () {} }; (async () => {})(); async function f() {}'],
	},
	'no-for-of': {
		valid: [],
		invalid: ['async function f() { for await (const x of y) {} for (const [a, b] of c) for (x of d); }'],
	},
	'no-rest-parameter': {
		valid: ['f(...args); const o = {...p}; const a = [...b];'],
		invalid: ['const {a, ...rest} = obj; const [b, ...more] = arr; function f(x, ...args) {} const g = (...[c, d]) => {}; ({...e} = obj);'],
	},
	'no-leaky-event-listeners': {
		valid: [
			"window.addEventListener('x', ...handlers);",
			"window['addEventListener']('x', () => {});",
			"window.addEventListener('x', h['bind'](this));",
			"window.addEventListener('x', h.bind);",
			"function f(window) { window.addEventListener('x', () => {}); }",
			"globalThis.addEventListener('x', () => {});",
			"this.template.addEventListener('x', () => {});",
			"window.addEventListener(() => {});",
			"const addEventListener = f; addEventListener('x', () => {});",
		],
		invalid: [
			"window?.addEventListener('x', () => {});",
			"window.addEventListener?.('x', function () {});",
			"document.querySelector('a').addEventListener('x', h.bind(this));",
			"addEventListener('x', () => {}, true); removeEventListener('x', function () {});",
			"(window).addEventListener('x', async () => {});",
			"window.document.body.removeEventListener('x', () => {});",
			"window.foo().bar[0].addEventListener('x', () => {});",
			"class A { m() { document.addEventListener('x', this.h.bind(this)); } f = () => window.addEventListener('y', () => {}); }",
			"window.addEventListener('x', h.bind?.(this));",
		],
	},
	'ssr-no-disallowed-lwc-imports': {
		valid: [
			"import * as lwc from 'lwc'; import { readonly } from 'lwc/foo'; import readonly2 from 'lwc';",
			{code: "import { readonly } from 'lwc';", options: [{disallowlist: []}]},
		],
		invalid: [
			"import { readonly as r, 'readonly' as s, default as d, api } from 'lwc';",
			{code: "import api, { wire, track, 'api' as a } from 'lwc';", options: [{disallowlist: ['wire', 'api', 'default']}]},
			{code: "import { default as d } from 'lwc';", options: [{disallowlist: ['default']}]},
		],
	},
	'ssr-no-form-factor': {
		valid: ["export * from '@salesforce/client/formFactor'; import x from '@salesforce/client/formFactorX'; import('@salesforce/client/formFactor');"],
		invalid: ["import x from '@salesforce/client/formFactor'; import '@salesforce/client/formFactor';"],
	},
	'ssr-no-static-imports-of-user-specific-scoped-modules': {
		valid: ["import x from '@salesforce/userPermission'; export * from '@salesforce/user/Id'; import('@salesforce/user/Id');"],
		invalid: ["import '@salesforce/user/Id'; import y from '@salesforce/customPermission/a.b'; import * as z from '@salesforce/userPermission/c';"],
	},
	'ssr-no-host-mutation-in-connected-callback': {
		valid: [
			"import { LightningElement } from 'lwc'; function f() { class A { connectedCallback() { this.setAttribute('a', 1); } } } export default class extends LightningElement {}",
			"if (!import.meta.env.SSR) { class A { connectedCallback() { this.setAttribute('a', 1); } } }",
			"class A { 'connectedCallback'() { this.setAttribute('a', 1); } connectedCallback = () => { this.setAttribute('a', 1); }; }",
			"class A { connectedCallback() { this.classList['add']('x'); this['setAttribute']('a'); const x = this.setAttribute('a'); } }",
		],
		invalid: [
			"function f() { class A { connectedCallback() { this.setAttribute('a', 1); } } }",
			"class A { connectedCallback() { this.classList.add('x'); foo.setAttribute(); x.y.classList.add(); this.template.querySelector('div').setAttribute('a', 1); this.classList?.add('y'); } }",
			"class A { [connectedCallback]() { this.setAttribute('a', 1); } static connectedCallback() { this.setAttribute('b', 1); } }",
			"import { LightningElement } from 'lwc'; export default class extends LightningElement { 'foo'() { this.bar(); } bar() {} connectedCallback() { this.setAttribute('a', 1); } }",
			"import { LightningElement } from 'lwc'; export default class extends LightningElement { #bar() { this.baz(); } connectedCallback() { this.setAttribute('a', 1); } }",
			"const f = function () { class A { connectedCallback() { this.setAttribute('a', 1); } } };",
		],
	},
	'ssr-no-node-env': {
		valid: [
			"process.env['NODE_ENV']; globalThis.process.env.NODE_ENV; process.env.NODE_ENV_X;",
			"if (!import.meta.env.SSR) { process.env.NODE_ENV; }",
			"!import.meta.env.SSR ? process.env.NODE_ENV : null;",
		],
		invalid: [
			"process.env.NODE_ENV; process?.env.NODE_ENV; process.env?.NODE_ENV; process.env[NODE_ENV];",
			"if (x && !import.meta.env.SSR) { if (!import.meta.env.SSR) {} process.env.NODE_ENV; }",
			"import { LightningElement } from 'lwc'; export default class extends LightningElement { 'foo'() { this.bar(); } bar() {} connectedCallback() { process.env.NODE_ENV; } }",
			"import { LightningElement } from 'lwc'; export default class extends LightningElement { #bar() { this.baz(); } bar() {} baz() { process.env.NODE_ENV; } connectedCallback() { this.bar(); } }",
			"import { LightningElement } from 'lwc'; export default class extends LightningElement { #helper() { this.baz(); } baz() {} connectedCallback() { this.#helper(); process.env.NODE_ENV; } }",
		],
	},
	'ssr-no-restricted-browser-globals': {
		valid: [
			"foo(globalThis); globalThis.document?.title; globalThis.addEventListener?.('x'); globalThis?.document.title;",
			"if (!import.meta.env.SSR) { window.foo(); }",
			"if (typeof window !== 'undefined' && x) { window.foo(); } x && typeof document !== 'undefined' ? document.title : null;",
			{code: 'document.title; window.foo;', options: [{'restricted-globals': {document: false, window: false}}]},
			"function f(window, document) { window.foo; document.bar(); foo(document); }",
		],
		invalid: [
			{code: 'window.foo;', options: [{}]},
			{code: 'window.foo;', options: [{other: 1}]},
			{code: 'document.title; navigator.userAgent; process.env; foo(process); window.location.href;', options: [{'restricted-globals': {document: false, process: true}}]},
			'a[window.location]; window.location[0]; window.location[foo]; window["foo"]; window[foo]; window["foo"].bar;',
			"if (!import.meta.env.SSR) { if (!import.meta.env.SSR) {} window.foo(); }",
			"addEventListener('resize', f); x = addEventListener; window = 1;",
			'value instanceof Element; Element instanceof value; value in Element;',
			"globalThis.document.title; globalThis.addEventListener('x'); globalThis.location?.href; window.location?.href; window?.location.href; foo(window, document);",
			"import { LightningElement } from 'lwc'; export default class extends LightningElement { 'foo'() { this.bar(); } bar() { window.x(); } connectedCallback() { this.foo(); window.y(); } }",
			"import { LightningElement } from 'lwc'; export default class extends LightningElement { #helper() { this.bar(); } bar() { window.x(); } connectedCallback() { this.#helper(); } }",
			"import { LightningElement } from 'lwc'; export default class extends LightningElement { #bar() { this.baz(); } bar() {} baz() { window.x(); } connectedCallback() { this.bar(); } }",
			"import { LightningElement } from 'lwc'; function helper() { window.a(); } const h2 = () => document.title; const h3 = function () { window.b(); }; function unused() { window.c(); } export default class extends LightningElement { connectedCallback() { helper(); h2(); h3(); } renderedCallback() { unused(); } get foo() { return window.d; } field = window.e.f; [connectedCallback]() { window.g(); } }",
			"import { LightningElement } from 'lwc'; export default class extends LightningElement { connectedCallback() { class B { m() {} } window.x(); } render() { const o = { m() {} }; window.y(); } }",
			"import { LightningElement } from 'lwc'; export default class Foo extends LightningElement { connectedCallback() { this.a(); } a() { if (!import.meta.env.SSR) { this.b(); } this.c(); } b() { window.b(); } c() { window.c(); } } class Other { connectedCallback() { window.d(); } }",
			"class A extends LightningElement { connectedCallback() { window.x(); } } function f() { function g() { window.y(); } window.z(); }",
		],
	},
	'ssr-no-unsupported-node-api': {
		valid: [
			"!import.meta.env.SSR ? fs.x() : 0; if (!import.meta.env.SSR) require('fs');",
			"import { LightningElement } from 'lwc'; export default class extends LightningElement { foo() { require('fs'); } }",
		],
		invalid: [
			"require('fs'); fs.readFileSync(); fs['x'](); child_process.exec(); perf_hooks.now?.(); fs?.y(); class A extends B { m() { super.x(); fs.z(); } }",
			"import { LightningElement } from 'lwc'; function helper() { fs.a(); } export default class extends LightningElement { connectedCallback() { helper(); } }",
		],
	},
	'ssr-no-unsupported-properties': {
		valid: [
			"import { LightningElement } from 'lwc'; export default class extends LightningElement { foo() { this.querySelector('a'); } connectedCallback() { this['querySelector'](); this.#children; } #children; }",
			"this.querySelector('a'); function f() { this.children.x; }",
		],
		invalid: [
			"class A { m() { this.children.x; this.querySelector('a'); this.querySelector?.('b'); this.childNodes[0]; const c = this.firstChild; } }",
			"import { LightningElement } from 'lwc'; export default class extends LightningElement { connectedCallback() { class B { m() {} } this.children.x; } render() { this.children.y; this.a(); } a() { this.children.z; } }",
			"import { LightningElement } from 'lwc'; export default class extends LightningElement { 'foo'() { this.bar(); } bar() {} connectedCallback() { this.children.x; } }",
		],
	},
};
