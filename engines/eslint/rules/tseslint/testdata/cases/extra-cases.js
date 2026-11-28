// Cases written for this port, recorded with
// generate/extract-tseslint-rule-cases.js "<rule>:<this file>".
'use strict';

module.exports = {
	'consistent-type-imports': {
		valid: [],
		invalid: [
			// Upstream keeps the imports of each source in a plain object, so a
			// source named like an Object.prototype property throws.
			"import Foo from 'toString';\nlet x: Foo;",
			"import { Foo } from '__proto__';\nlet x: Foo;",
			"import Foo from 'constructor';\nlet x: Foo;",
			"import Foo from 'foo';\nlet x: Foo;",
		],
	},
};
