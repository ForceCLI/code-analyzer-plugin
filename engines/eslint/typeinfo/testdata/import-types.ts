const m = require('x') as typeof import('x');
type A = typeof import('x').default;
type B = import('x').Foo<string>;
let c: typeof import('x', { with: { 'resolution-mode': 'import' } });
