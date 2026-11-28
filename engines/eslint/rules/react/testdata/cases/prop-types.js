// Cases of prop-types for which upstream throws: a prop type that refers
// to itself, declared other than by an assignment to Component.propTypes
// (where upstream catches the RangeError).
'use strict';

const {RuleTester} = require('eslint');
const rule = require('eslint-plugin-react').rules['prop-types'];

const recursiveType = `
  const nodesType = PropTypes.arrayOf(
    PropTypes.shape({ children: nodesType }),
  );
`;

new RuleTester().run('prop-types', rule, {
	valid: [
		{
			code: recursiveType + `
class ProjectNode extends React.Component {
  static propTypes = { nodes: nodesType };
  render() {
    return <div>{this.props.nodes}</div>;
  }
}
`,
		},
	],
	invalid: [
		{
			code: recursiveType + `
class ProjectNode extends React.Component {
  static propTypes = { nodes: nodesType };
  render() {
    return <div>{this.props.nodes}{this.props.depth}</div>;
  }
}
`,
		},
		{
			code: recursiveType + `
const ProjectNode = createReactClass({
  propTypes: { nodes: nodesType },
  render() {
    return <div>{this.props.depth}</div>;
  }
});
`,
		},
	],
});
