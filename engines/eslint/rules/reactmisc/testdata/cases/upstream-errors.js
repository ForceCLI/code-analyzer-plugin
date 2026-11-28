// Cases for which upstream's rules throw on valid code. Each rule's cases
// are recorded into testdata/<rule>--upstream-errors.json.
'use strict';

const {RuleTester} = require('eslint');
const rules = require('eslint-plugin-react').rules;
const tester = new RuleTester();

tester.run('no-adjacent-inline-elements', rules['no-adjacent-inline-elements'], {
	valid: [
		{code: "React.createElement('div', {}, [foo(), bar()]);"},
		{code: "React.createElement('div', {}, [, 'a']);"},
	],
	invalid: [
		{code: "React.createElement('div', {}, [foo(), React.createElement('a'), React.createElement('b')]);"},
	],
});

tester.run('no-unused-state', rules['no-unused-state'], {
	valid: [
		{code: 'const Foo = createReactClass({ getInitialState: function() {}, render() { return <div />; } });'},
		{code: 'const Foo = createReactClass({ getInitialState: function() { return; }, render() { return <div />; } });'},
	],
	invalid: [],
});

tester.run('no-invalid-html-attribute', rules['no-invalid-html-attribute'], {
	valid: [
		{code: '<link rel=<a /> />'},
	],
	invalid: [
		{code: "React.createElement('link', { rel: [, 'foo'] });"},
	],
});
