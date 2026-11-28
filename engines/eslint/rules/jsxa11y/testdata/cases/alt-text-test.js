// Cases written for this port: code that makes the installed rule throw, and
// nearby code that it accepts. generate/extract-react-rule-cases.js records
// them in testdata/extra.
const { RuleTester } = require('eslint');
const rule = require('eslint-plugin-jsx-a11y').rules['alt-text'];

new RuleTester().run('alt-text', rule, {
  valid: [
    { code: '<div />', options: [{ elements: ['div'] }] },
    { code: '<Image />', options: [{ elements: ['img'], img: ['Image'] }] },
    { code: '<input type="image" />', options: [{ elements: ['img'] }] },
  ],
  invalid: [],
});
