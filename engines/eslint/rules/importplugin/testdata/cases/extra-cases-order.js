// Cases written for the Go port of the eslint-plugin-import rules order,
// newline-after-import, first and imports-first: the cases of the plugin's
// tests that the recording leaves out because they name another parser but
// that parse with code analyzer's Babel options, and cases for options and
// branches the recorded tests do not cover (pathGroups with minimatch
// options, named, cjsExports, consolidateIslands, the fixes around
// comments, considerComments with require calls). imports-first, the
// deprecated name of first, has no tests of its own; it gets first's
// cases. generate/extract-import-rule-cases.js records what the installed
// plugin reports for them in testdata/extra; each export of this module is
// the cases of one rule.
'use strict';

const firstCases = {
	valid: [
		"import { x } from './foo'; import { y } from 'bar';",
		{code: "import { x } from 'foo'; import { y } from './bar';", options: ['absolute-first']},
		{code: "import { x } from './foo'; import { y } from 'bar';", options: ['disable-absolute-first']},
		"'use strict';\n'use asm';\nimport a from 'a';\nfoo();",
	],
	invalid: [
		{code: "import { x } from './foo'; import { y } from 'bar'; import z from '../z';", options: ['absolute-first']},
		"'use strict';\nfoo();\nimport a from 'a';",
		"foo();\nimport a from 'a';\nbar();\nimport b from 'b';",
		"x();\nimport { x } from 'a';\nimport b from 'b';",
		"var s = '\u{1F600}';\nimport a from 'a'; /* after */\nvar t = 2;\n  import b from 'b';",
		"import a from 'a';\nvar s = '\u{1F600}';\nimport b from 'b';\nb();\nimport c from 'c';",
		"import a from 'a';\nfoo();\nimport { b } from 'b';\nb();\nimport c from 'c';\nimport { d } from 'd';\nexport { d };",
	],
};

module.exports = {
	order: {
		valid: [
			// Cases of the plugin's tests with another parser that parse
			// with Babel.
			"\n          import async, {foo1} from 'async';\n          import relParent2, {foo2} from '../foo/bar';\n          import sibling, {foo3} from './foo';\n          var fs = require('fs');\n          var util = require(\"util\");\n          var relParent1 = require('../foo');\n          var relParent3 = require('../');\n          var index = require('./');\n        ",
			"import './a';\nimport fs from 'fs';",
			{code: "import a from 'a';\nimport b from 'B';", options: [{alphabetize: {order: 'asc', caseInsensitive: true}}]},
			{code: "import { b, a } from 'x';", options: [{named: true}]},
			{code: "var module = {};\nmodule.exports = { b, a };", options: [{named: true, alphabetize: {order: 'asc'}}]},
			{code: "function f(exports) { exports.b = 1; exports.a = 2; }", options: [{named: true, alphabetize: {order: 'asc'}}]},
			{code: "import a from '#a';\nimport fs from 'fs';", options: [{pathGroups: [{pattern: '#a', group: 'builtin', position: 'before'}], pathGroupsExcludedImportTypes: []}]},
			{code: "import a from '#a';\nimport fs from 'fs';", options: [{pathGroups: [{pattern: '#a', group: 'builtin', position: 'before', patternOptions: {dot: true}}], pathGroupsExcludedImportTypes: []}]},
			{code: "import a from 'pkg/a';\nimport fs from 'fs';", options: [{pathGroups: [{pattern: '  pkg/**  ', group: 'builtin', position: 'before'}], pathGroupsExcludedImportTypes: []}]},
			{code: "const { a, b } = require('x');\nconst c = require('y')();\nconst d = require('z').d;", options: [{named: true}]},
			{code: "function f() { var b = require('b'); var a = require('./a'); var fs = require('fs'); }"},
			{code: "const { a, ...rest } = require('x');", options: [{named: true}]},
			{code: "const { [a]: b, c = 1 } = require('x');", options: [{named: true}]},
			{code: "module.exports = { b, ...a };\nmodule.exports = { c() {}, a };", options: [{named: true, alphabetize: {order: 'asc'}}]},
		],
		invalid: [
			"\n          var async = require('async');\n          var fs = require('fs');\n        ",
			{
				code: "\n        import { cfg } from 'path/path/path/src/Cfg';\n        import { l10n } from 'path/src/l10n';\n        import { helpers } from 'path/path/path/helpers';\n        import { tip } from 'path/path/tip';\n\n        import { controller } from '../../../../path/path/path/controller';\n        import { component } from '../../../../path/path/path/component';\n      ",
				options: [{
					groups: [['builtin', 'external'], 'internal', ['sibling', 'parent'], 'object', 'type'],
					pathGroups: [
						{pattern: 'react', group: 'builtin', position: 'before', patternOptions: {matchBase: true}},
						{pattern: '*.+(css|svg)', group: 'type', position: 'after', patternOptions: {matchBase: true}},
					],
					pathGroupsExcludedImportTypes: [],
					alphabetize: {order: 'asc'},
					'newlines-between': 'always',
				}],
			},
			// Upstream sorts the indexes of the two statements as strings
			// (10 before 2) and offers a fix that moves the require across
			// the calls between them.
			"foo();\nbar();\nvar a = require('./a');\nx();\nx();\nx();\nx();\nx();\nx();\nx();\nvar fs = require('fs');",
			"foo();\nvar a = require('./a');\nx();\nvar fs = require('fs');",
			// The first of ten pathGroups before a group of rank 0 gives a
			// rank of -1, which upstream treats as no rank.
			{
				code: "import b from 'b';\nimport a from 'p0';",
				options: [{
					pathGroups: [0, 1, 2, 3, 4, 5, 6, 7, 8, 9].map((i) => ({pattern: 'p' + i, group: 'builtin', position: 'before'})),
					pathGroupsExcludedImportTypes: [],
				}],
			},
			{
				code: "import b from 'b';\nimport a from 'p1';",
				options: [{
					pathGroups: [0, 1, 2, 3, 4, 5, 6, 7, 8, 9].map((i) => ({pattern: 'p' + i, group: 'builtin', position: 'before'})),
					pathGroupsExcludedImportTypes: [],
				}],
			},
			{code: "import fs from 'fs';\nimport a from '#a';", options: [{pathGroups: [{pattern: '#a', group: 'builtin', position: 'before'}], pathGroupsExcludedImportTypes: []}]},
			{code: "import fs from 'fs';\nimport a from '!a';", options: [{pathGroups: [{pattern: '!a', group: 'builtin', position: 'before', patternOptions: {nonegate: true}}], pathGroupsExcludedImportTypes: []}]},
			{code: "import fs from 'fs';\nimport a from 'b';", options: [{pathGroups: [{pattern: '!a', group: 'builtin', position: 'before'}], pathGroupsExcludedImportTypes: []}]},
			{code: "import fs from 'fs';\nimport a from 'a';", options: [{pathGroups: [{pattern: '!a', group: 'builtin', position: 'before', patternOptions: {flipNegate: true}}], pathGroupsExcludedImportTypes: []}]},
			{code: "import fs from 'fs';\nimport a from 'x/.hidden';", options: [{pathGroups: [{pattern: 'x/*', group: 'builtin', position: 'before', patternOptions: {dot: true}}], pathGroupsExcludedImportTypes: []}]},
			{code: "import fs from 'fs';\nimport a from 'x/y/z.css';", options: [{pathGroups: [{pattern: '*.css', group: 'builtin', position: 'before', patternOptions: {matchBase: true}}], pathGroupsExcludedImportTypes: []}]},
			{code: "import fs from 'fs';\nimport a from 'pkg/a';", options: [{pathGroups: [{pattern: '  pkg/**  ', group: 'builtin', position: 'before'}], pathGroupsExcludedImportTypes: []}]},
			{code: "import fs from 'fs';\nimport a from 'b';\nimport c from 'c';", options: [{pathGroups: [{pattern: 'b', group: 'builtin', position: 'after'}, {pattern: 'c', group: 'builtin', position: 'after'}], pathGroupsExcludedImportTypes: [], distinctGroup: false, 'newlines-between': 'always'}]},
			{code: "import a from '@İa/x';\nimport b from '@ĭ/x';", options: [{alphabetize: {order: 'asc', caseInsensitive: true}}]},
			{code: "import a from 'a';\nimport b from 'b';\nimport c from 'C';", options: [{alphabetize: {order: 'desc'}}]},
			{code: "import a from 'a';\nimport b from 'b';\nimport c from 'C';", options: [{alphabetize: {order: 'desc', orderImportKind: 'asc', caseInsensitive: true}}]},
			{code: "import { b, a as c, a } from 'x';", options: [{named: true, alphabetize: {order: 'asc'}}]},
			{code: "import { a as c, a as b } from 'x';", options: [{named: true, alphabetize: {order: 'asc'}}]},
			{code: "import {\n  c,\n  b, // b\n  a\n} from 'x';", options: [{named: {import: true}, alphabetize: {order: 'asc'}}]},
			{code: "import { b, a } from 'x';", options: [{named: {enabled: true, types: 'types-first'}, alphabetize: {order: 'asc'}}]},
			{code: "import { b, a } from 'x';\nconst c = 1, d = 2;\nexport { d, c as e };", options: [{named: {enabled: true, import: false, types: 'types-last'}, alphabetize: {order: 'asc'}}]},
			{code: "export { b, a } from 'x';\nconst c = 1, d = 2;\nexport { d as y, c as x };", options: [{named: {export: true}, alphabetize: {order: 'desc'}}]},
			{code: "const { b, a: c, a } = require('x');", options: [{named: {require: true}, alphabetize: {order: 'asc'}}]},
			{code: "module.exports = { b, a: c, a };", options: [{named: {cjsExports: true}, alphabetize: {order: 'asc'}}]},
			{code: "module.exports.b = 1;\nmodule.exports.a = 2;\nexports.c.d = 3;\nexports.c.a = 4;\nfunction f() { exports.y = 1; exports.x = 2; }", options: [{named: true, alphabetize: {order: 'asc'}}]},
			{code: "module.exports.b = 1;\nfoo();\nmodule.exports.a = 2;\nmodule.exports[x] = 3;", options: [{named: true, alphabetize: {order: 'asc'}}]},
			{code: "import './b';\nimport a from './a';\nimport fs from 'fs';", options: [{warnOnUnassignedImports: true}]},
			{code: "import a from 'my-lib/a';\nimport fs from 'fs';\nimport b from 'b';", settings: {'import/internal-regex': '^my-lib'}, options: [{groups: ['builtin', 'internal', 'external']}]},
			{code: "import a from './a';\nimport x from 'x';\nimport fs from 'fs';", options: [{groups: [['index', 'sibling'], 'unknown', 'object', 'builtin']}]},
			{code: "import a from './a';\nimport fs from 'fs';", options: [{groups: []}]},
			{code: "const b = require('b').x;\nconst x = require('./x')();\nconst fs = require('fs');"},
			{code: "/* first */ import a from './a'; // a\nimport fs from 'fs'; // fs\n"},
			{code: "import a from './a';\nimport fs from 'fs';\nimport path from 'path';\nimport util from 'util';"},
			{code: "import fs from 'fs'; // fs\nimport a from './a';", options: [{'newlines-between': 'always'}]},
			{code: "import fs from 'fs';\n\nimport a from './a';\n\nimport b from './b';", options: [{'newlines-between': 'never'}]},
			{code: "import fs from 'fs';\n\nimport path from 'path';\nimport a from './a';", options: [{'newlines-between': 'always'}]},
			{code: "import fs from 'fs';\n\n// comment\nimport path from 'path';", options: [{'newlines-between': 'always'}]},
			{code: "import fs from 'fs';\n\nimport path from 'path';\nimport a from './a';", options: [{'newlines-between': 'always-and-inside-groups'}]},
			{code: "import fs from 'fs';\nimport {\n  a,\n} from './a';\nimport b from './b';\n\nimport c from './c';", options: [{'newlines-between': 'always-and-inside-groups', consolidateIslands: 'inside-groups'}]},
			{code: "import fs from 'fs';\nimport path from 'path';\nimport a from './a';\nimport b from './b';", options: [{'newlines-between': 'always', distinctGroup: false}]},
			{code: "var fs = require('fs');\n\nvar path = require('path');\nvar a = require('./a');", options: [{'newlines-between': 'always'}]},
		],
	},
	'newline-after-import': {
		valid: [
			// Cases of the plugin's tests with another parser that parse
			// with Babel.
			"//issue 592\n        export default\n        @SomeDecorator(require('./some-file'))\n        class App {}\n      ",
			"var foo = require('foo');\n\n@SomeDecorator(foo)\nclass Foo {}",
			"\n          import stub from './stub';\n\n          export {\n              stub\n          }\n        ",
			"import a from 'a';\n\nexport @dec class A {}",
			"import a from 'a';\n\nexport default @dec class A {}",
			"var a = { b: require('b') };\nfoo();",
			"function f() { var a = require('a');\nfoo(); }",
			{code: "import a from 'a';\n\n\nfoo();", options: [{count: 2, exactCount: true}]},
			{code: "var a = require('a');\n\n// c\nfoo();", options: [{considerComments: true}]},
		],
		invalid: [
			"import foo from 'foo';\n@SomeDecorator(foo)\nclass Foo {}",
			"var foo = require('foo');\n@SomeDecorator(foo)\nclass Foo {}",
			"import a from 'a';\nexport @dec\nclass A {}",
			"import a from 'a';\nexport default @dec class A {}",
			"class A { x = require('x') }\nfoo();",
			"var a = require('a'), b = require('b');\nfoo();",
			"if (x) require('a');\nfoo();",
			"import a from 'a'; foo();",
			"import {\n  a\n} from 'a';\nfoo();",
			{code: "import a from 'a';\n\n\n\nfoo();", options: [{count: 2, exactCount: true}]},
			{code: "import a from 'a';\nfoo();", options: [{count: 3}]},
			{code: "var a = require('a');\n// c\nfoo();", options: [{considerComments: true}]},
			{code: "import a from 'a'; // trailing\n\nfoo();", options: [{considerComments: true}]},
			{code: "var a = require('a');\n/* c */ foo();", options: [{considerComments: true, count: 2}]},
		],
	},
	first: firstCases,
	'imports-first': firstCases,
};
