// Cases written for this port: elements after an element whose text has an
// emoji, which upstream tests from the lastIndex its global regular
// expression keeps from the previous match, and an element alone next to
// them. generate/extract-react-rule-cases.js records them in
// testdata/extra.
const { RuleTester } = require('eslint');
const rule = require('eslint-plugin-jsx-a11y').rules['accessible-emoji'];

new RuleTester().run('accessible-emoji', rule, {
  valid: [],
  invalid: [
    { code: '<div>🐼</div>', errors: 1 },
    { code: '<div><span>🐼</span><i>🐼</i></div>', errors: 2 },
    { code: '<p>🐼</p>; <p>🐼</p>; <p>🐼</p>', errors: 3 },
    { code: '<p>a 🐼</p>; <p>🐼</p>', errors: 2 },
    { code: '<p>🐼</p>; <p>abcdef 🐼</p>', errors: 2 },
  ],
});
