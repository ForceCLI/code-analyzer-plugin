// Cases written for the Go port of the padding-around rules of
// eslint-plugin-jest, for branches the plugin's tests do not cover:
// comments between statements, semicolon-less style, switch cases,
// nested and labeled statements, CRLF line endings and several statements
// on one line. generate/extract-jest-rule-cases.js records what the
// installed plugin reports for them in testdata/extra; each export of
// this module is the cases of one rule.
'use strict';

const shared = {
	valid: [
		'test("a", () => {});\n// a comment\n\ntest("b", () => {});',
		'test("a", () => {});\n\n// a comment\ntest("b", () => {});',
		'const a = 1;\n\n/* block\n comment */\n\ndescribe("a", () => {});',
		'switch (x) {\n  case 1:\n    foo();\n\n    test("a", () => {});\n}',
		'const a = 1;\r\n\r\nafterAll(() => {});\r\n\r\nafterEach(() => {});\r\n\r\nbeforeAll(() => {});\r\n\r\nbeforeEach(() => {});',
		'function f() {\n  return 1;\n}\n\nit("a", () => {});',
	],
	invalid: [
		'const a = 1; test("a", () => {}); const b = 2;',
		'const a = 1; // trailing\ntest("a", () => {});',
		'const a = 1; /* one */ /* two */\n// next\ntest("a", () => {});',
		'const a = 1;\n// a comment\ntest("a", () => {});',
		'foo()\n;[1, 2].forEach(bar)\ndescribe("a", () => {})\nconst b = 2',
		'let a\ntest("a", () => {})\nlet b\n;describe("b", () => {})',
		'switch (x) {\n  case 1:\n    foo();\n    test("a", () => {});\n  case 2:\n    expect(a).toBe(1);\n    bar();\n}\nit("b", () => {});',
		'switch (x) {\n  case 1:\n    break;\n}\ntest("a", () => {});',
		'{\n  test("a", () => {});\n}\ndescribe("b", () => {});',
		'{\n  const a = 1;\n  {\n    afterAll(() => {});\n  }\n  beforeAll(() => {});\n}',
		'label:\ntest("a", () => {});\nouter: inner: describe("b", () => {});\nconst c = 1;',
		'const a = 1;\r\nafterEach(() => {});\r\nbeforeEach(() => {});\r\nafterAll(() => {});\r\nbeforeAll(() => {});',
		'async function f() {\n  const a = 1;\n  await expect(p).resolves.toBe(1);\n  expect(b).toBe(2);\n  return a;\n}',
		'if (a) {\n  foo();\n}\nxit("a", () => {});\nfdescribe("b", () => {});\nxtest("c", () => {});\nfit("d", () => {});\nxdescribe("e", () => {});',
		'describe("a", function () {\n  const x = 1;\n  it.each([1])("b", () => {});\n  test.skip("c", () => {});\n  class A {}\n  expect.assertions(1);\n  expect(x).toBe(1);\n});',
		'const a = 1;\n   \ntest("a", () => {});\n\t\nconst b = 2;\ntest("b", () => {});',
		'for (const x of y) test("a", () => {});\ntest("b", () => {});\nwhile (x) { test("c", () => {}); expect(1).toBe(1); }',
	],
};

module.exports = {
	'padding-around-all': shared,
	'padding-around-after-all-blocks': shared,
	'padding-around-after-each-blocks': shared,
	'padding-around-before-all-blocks': shared,
	'padding-around-before-each-blocks': shared,
	'padding-around-describe-blocks': shared,
	'padding-around-expect-groups': shared,
	'padding-around-test-blocks': shared,
};
