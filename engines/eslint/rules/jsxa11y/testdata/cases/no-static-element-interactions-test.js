// Cases written for this port: code that makes the installed rule throw, and
// nearby code that it accepts. generate/extract-react-rule-cases.js records
// them in testdata/extra.
const { RuleTester } = require('eslint');
const rule = require('eslint-plugin-jsx-a11y').rules['no-static-element-interactions'];

new RuleTester().run('no-static-element-interactions', rule, {
  valid: [
    { code: '<input type="true" onClick={f} />' },
  ],
  invalid: [],
});
