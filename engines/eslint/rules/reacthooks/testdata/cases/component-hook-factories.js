// Cases written for this port: eslint-plugin-react-hooks 7.1.1's
// component-hook-factories is deprecated and reports nothing, including on
// the component and hook factories that it reported before 7.1.0, and an
// option is rejected by its empty schema.
'use strict';

const {RuleTester} = require('eslint');
const plugin = require('eslint-plugin-react-hooks');

new RuleTester().run('component-hook-factories', plugin.default.rules['component-hook-factories'], {
	valid: [
		'function Component() { return <div />; }',
		'function createComponent() { return function Component() { return <div />; }; }',
		'function createHook() { return function useHook() { useState(0); }; }',
		'const factory = () => () => { useEffect(() => {}); };',
		{code: 'function Component() {}', options: [{}]},
	],
	invalid: [],
});
