// Cases written for this port: code that makes the installed rule throw, and
// nearby code that it accepts. generate/extract-react-rule-cases.js records
// them in testdata/extra.
const { RuleTester } = require('eslint');
const rule = require('eslint-plugin-jsx-a11y').rules['prefer-tag-over-role'];

new RuleTester().run('prefer-tag-over-role', rule, {
  valid: [
    { code: '<div role={1} />' },
    { code: '<div role />' },
    { code: '<div role={{}} />' },
    { code: '<div role={["button"]} />' },
    { code: '<div role={["a", " ", "button"]} />' },
    { code: '<div role="button " />' },
    { code: '<div role={0} />' },
    { code: '<div role="" />' },
  ],
  invalid: [
    { code: '<div role="foo button" />', errors: 1 },
    { code: '<div role={`combobox`} />', errors: 1 },
    { code: '<div role={button} />', errors: 1 },
    { code: '<div role="textbox" />', errors: 1 },
  ],
});
