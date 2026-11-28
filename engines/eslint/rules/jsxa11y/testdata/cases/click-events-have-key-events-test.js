// Cases written for this port: code that makes the installed rule throw, and
// nearby code that it accepts. generate/extract-react-rule-cases.js records
// them in testdata/extra.
const { RuleTester } = require('eslint');
const rule = require('eslint-plugin-jsx-a11y').rules['click-events-have-key-events'];

new RuleTester().run('click-events-have-key-events', rule, {
  valid: [
    { code: '<input type="true" onClick={f} />' },
    { code: '<input type={1} onClick={f} />' },
    { code: '<div type="true" onClick={f} />' },
  ],
  invalid: [],
});
