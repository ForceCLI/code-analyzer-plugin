// Cases of prefer-exact-props for which upstream throws: a read of
// Component.propTypes that is not assigned, with an exact prop wrapper
// in settings.propWrapperFunctions.
'use strict';

const {RuleTester} = require('eslint');
const rule = require('eslint-plugin-react').rules['prefer-exact-props'];

const settings = {propWrapperFunctions: [{property: 'exact', exact: true}]};

new RuleTester().run('prefer-exact-props', rule, {
	valid: [
		{
			code: `
class Component extends React.Component {
  render() { return <div />; }
}
Component.propTypes = exact({ foo: PropTypes.string });
const types = Component.propTypes;
`,
			settings,
		},
	],
	invalid: [
		{
			code: `
class Component extends React.Component {
  render() { return <div />; }
}
Component.propTypes = { foo: PropTypes.string };
const types = Component.propTypes;
`,
			settings,
		},
	],
});
