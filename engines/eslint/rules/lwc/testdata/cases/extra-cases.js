// Cases for branches of the @lwc/eslint-plugin-lwc rules that the plugin's
// tests do not cover: nodes for which the rules read a property of
// undefined and throw, private names, string literal import names and
// keys of Object.prototype. generate/extract-plugin-rule-cases.js records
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
};
