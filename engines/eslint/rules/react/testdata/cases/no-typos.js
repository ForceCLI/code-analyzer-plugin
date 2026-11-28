// Cases of no-typos for which upstream throws: a method of a component
// whose key is a number.
'use strict';

const {RuleTester} = require('eslint');
const rule = require('eslint-plugin-react').rules['no-typos'];

new RuleTester().run('no-typos', rule, {
	valid: [
		{
			code: `
class Component extends React.Component {
  1() {}
  render() { return <div />; }
}
`,
		},
		{
			code: `
const Component = createReactClass({
  1: function () {},
  render() { return <div />; }
});
`,
		},
	],
	invalid: [
		{
			code: `
class Component extends React.Component {
  1() {}
  componentdidmount() {}
  render() { return <div />; }
}
`,
		},
	],
});
