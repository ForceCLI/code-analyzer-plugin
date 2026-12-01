// Cases written for this port, recorded with the installed plugin
// (generate/extract-css-rule-cases.js). The names of the cases whose
// upstream result the port does not reproduce start with "bug:" or
// "throws:" (../differences.json).
module.exports = [
	{
		rule: 'no-duplicate-imports',
		valid: [
			{name: 'imports with media queries', code: '@import url(a.css) screen;\n@import "b.css" print;'},
			{name: 'throws: an import without a prelude', code: '@import;\n@import;'},
			{name: 'throws: an import of an identifier', code: '@import foo;\n@import foo;'},
			{name: 'throws: imports whose media queries do not parse', code: '@import url(a.css) screen 1px;\n@import url(a.css) screen 1px;'},
		],
		invalid: [
			{name: 'duplicate imports with media queries', code: '@import url(a.css) screen;\n@import url(a.css) print and (color);'},
			{name: 'a string and a url with layers and media queries', code: '@import "a.css" layer(x) screen;\n@import url("a.css") layer screen;'},
		],
	},
	{
		rule: 'no-important',
		valid: [
			{name: 'throws: a flag other than important', code: 'a { color: red !ie; }'},
		],
		invalid: [
			{name: 'bug: important after a carriage return', code: 'a {\r  color: red\r    !important;\r}'},
			{name: 'important after a carriage return and line feed', code: 'a {\r\n  color: red\r\n    !important;\r\n}'},
			{name: 'a comment between ! and important', code: 'a { color: red ! /* x */ important; }'},
			{name: 'important in upper case', code: 'a { color: red !IMPORTANT; }'},
			{name: 'a value with characters outside the BMP', code: 'a { content: "\u{1F600}\u{1F600}" !important; }'},
		],
	},
	{
		rule: 'prefer-logical-properties',
		valid: [
			{name: 'throws: a value without children', code: 'a { text-align: ; }'},
			{name: 'bug: a value named after an Object.prototype property', code: 'a { float: constructor; }'},
			{name: 'a media range with an equals sign, which CSSTree gives as raw', code: '@media (width = 50vw) { a { color: red; } }'},
		],
		invalid: [
			{name: 'a unit in a media query', code: '@media (min-width: 50vw) { a { color: red; } }'},
			{name: 'a unit in a container query', code: '@container (min-width: 50vh) { a { color: red; } }'},
			{name: 'a unit in a supports condition', code: '@supports (width: 50vw) { a { color: red; } }'},
			{name: 'units in a media range', code: '@media (50vw < width <= 60vh) { a { color: red; } }'},
			{name: 'a unit in a media query of an import', code: '@import url(a.css) (min-width: 50vw);'},
			{name: 'a unit in a nested media query', code: 'a { @media (min-height: 10vh) { color: red; } }'},
			{name: 'units in a container query with a name and style()', code: '@container card style(width: 50vw) and (height > 10vh) { a { color: red; } }'},
		],
	},
	{
		rule: 'use-layers',
		valid: [
			{name: 'a layer name that matches the pattern after a comment', code: '@layer /* x */ foo, bar.baz { a { color: red; } }', options: [{layerNamePattern: '^[a-z]+$'}]},
			{name: 'an import with a layer and a media query', code: '@import url(a.css) layer(x) screen;'},
			{name: 'an import with an unnamed layer and a media query', code: '@import url(a.css) layer screen;', options: [{allowUnnamedLayers: true}]},
			{name: 'an import with a layer and a media query list', code: '@import url(a.css) layer(x) screen, (min-width: 1px);'},
		],
		invalid: [
			{name: 'layer names in a statement', code: '@layer Foo, bar.Baz, qux;', options: [{layerNamePattern: '^[a-z]+$'}]},
			{name: 'layer names in a block at-rule', code: '@layer Foo.bar {\n  a { color: red; }\n}', options: [{layerNamePattern: '^[a-z]+$'}]},
			{name: 'layer names after a line break', code: '@layer\n  a,\n  B.c;', options: [{layerNamePattern: '^[a-z]+$'}]},
			{name: 'a layer prelude CSSTree does not parse', code: '@layer Foo Bar;', options: [{layerNamePattern: '^[a-z]+$'}]},
			{name: 'a layer prelude with a space before a dot', code: '@layer Foo .bar;', options: [{layerNamePattern: '^[a-z]+$'}]},
			{name: 'a layer name of an import', code: '@import url(a.css) layer(Foo.bar);', options: [{layerNamePattern: '^[a-z]+$'}]},
			{name: 'a layer name of an import with a media query', code: '@import url(a.css) layer(Foo.bar) screen;', options: [{layerNamePattern: '^[a-z]+$'}]},
			{name: 'an import with a media query', code: '@import url(a.css) screen;'},
			{name: 'an import with an unnamed layer and a media query', code: '@import url(a.css) layer screen;'},
			{name: 'throws: an import without a prelude', code: '@import;'},
			{name: 'throws: an import whose media query does not parse', code: '@import url(a.css) layer(Foo) screen 1px;', options: [{layerNamePattern: '^[a-z]+$'}]},
			{name: 'a layer name of an import with a media query list', code: '@import url(a.css) layer(Foo) screen, (min-width: 1px);', options: [{layerNamePattern: '^[a-z]+$'}]},
		],
	},
	{
		rule: 'use-baseline',
		valid: [
			{name: 'throws: a supports declaration with a raw value', code: '@supports (--x: 1) { a { color: red; } }'},
			{name: 'throws: a supports selector list', code: '@supports selector(:has(a), b) { a { color: red; } }'},
			{name: 'a property tested in supports', code: '@supports (accent-color: auto) { a { accent-color: auto; } }'},
			{name: 'a media condition in nested parentheses', code: '@media ((color-gamut: srgb)) { a { color: red; } }'},
			{name: 'a media condition of an import', code: '@import url(a.css) (color-gamut: srgb);'},
			{name: 'a media condition in a range', code: '@media (color-gamut > 1) { a { color: red; } }'},
		],
		invalid: [
			{name: 'a media condition after a media type', code: '@media screen and (color-gamut: srgb) { a { color: red; } }'},
			{name: 'media conditions of several media queries', code: '@media screen, (device-posture: folded), not print and (color-gamut: p3) { a { color: red; } }'},
			{name: 'a media condition in a nested media rule', code: 'a { @media (color-gamut: srgb) { color: red; } }'},
			{name: 'a year of availability', code: 'a { accent-color: auto; }', options: [{available: 2020}]},
			{name: 'a pseudo element', code: 'a::backdrop { color: red; }', options: [{available: 2020}]},
			{name: 'nesting', code: 'a { & b { color: red; } }', options: [{available: 2022}]},
		],
	},
	{
		rule: 'no-invalid-at-rules',
		valid: [
			{name: 'a valid media query list', code: '@media screen and (min-width: 600px), print { a { color: red; } }'},
			{name: 'a valid container query', code: '@container sidebar (min-width: 400px) { a { color: red; } }'},
			{name: 'a valid layer list', code: '@layer a, b.c;'},
			{name: 'a valid media range', code: '@media (400px <= width <= 700px) { a { color: red; } }'},
			{name: 'a valid media feature with a ratio', code: '@media (min-aspect-ratio: 16/9) { a { color: red; } }'},
			{name: 'a valid container query with style()', code: '@container card style(--x: y) { a { color: red; } }'},
		],
		invalid: [
			{name: 'an invalid media query whose nodes CSSTree builds', code: '@media dark (&:is(.dark *)) { a { color: red; } }'},
			{name: 'an invalid media query with a space after a colon', code: '@media (min-width: 600px) and foo bar { a { color: red; } }'},
			{name: 'an invalid media query CSSTree leaves raw', code: '@media "foo" { a { color: red; } }'},
			{name: 'an invalid layer prelude', code: '@layer a b;'},
			{name: 'a media range with an equals sign', code: '@media (width = 600px) { a { color: red; } }'},
			{name: 'an invalid container query', code: '@container card (min-width: 400px) foo { a { color: red; } }'},
			{name: 'an invalid media query of an import', code: '@import url(a.css) screen and (min-width:);'},
			{name: 'an invalid media query on a later line', code: '@media screen,\n  (min-width: 1px) and foo { a { color: red; } }'},
			{name: 'a nest rule', code: 'a { @nest .b & { color: red; } }'},
			{name: 'an at-rule with a vendor prefix', code: '@-webkit-keyframes 1x { from { color: red; } }'},
			{name: 'a descriptor with a vendor prefix', code: '@font-face { -webkit-font-display: foo; }'},
			{name: 'a page without a prelude', code: '@page { margin: foo; }'},
			{name: 'a value on a later line', code: '@font-face {\n  font-display:\n    foo bar;\n}'},
		],
	},
	{
		rule: 'no-invalid-properties',
		valid: [
			{name: 'var without arguments', code: 'a { color: var(); }'},
			{name: 'a variable used in a nested rule', code: ':root { --c: red; }\na { b { color: var(--c); } }'},
		],
		invalid: [
			{name: 'a variable with a fallback', code: ':root { --c: red; }\na { color: var(--c, blue); }'},
			{name: 'a variable whose value does not match', code: ':root { --w: red; }\na {\n  width: 1px var(--w);\n}'},
			{name: 'a value after characters outside the BMP', code: 'a { content: "\u{1F600}"; color: "\u{1F600}" red; }'},
			{name: 'a property with a vendor prefix', code: 'a { -webkit-width: foo; }'},
			{name: 'a property with a hack prefix', code: 'a { *width: foo; }'},
			{name: 'a property in upper case', code: 'a { WIDTH: foo; }'},
			{name: 'a value on a later line', code: 'a {\n  width:\n    1px\n    foo;\n}'},
			{name: 'a variable defined twice', code: ':root { --c: red; --c: 1px; }\na { color: var(--c); }'},
			{name: 'a math function', code: 'a { width: calc(1px + foo); height: min(1px, 2px) foo; }'},
			{name: 'an IE hack', code: 'a { width: 1px\\9; height: 1px\\9 foo; }'},
		],
	},
	{
		rule: 'relative-font-units',
		valid: [
			{name: 'a percentage allowed', code: 'a { font: 50% serif; }', options: [{allowUnits: ['%']}]},
		],
		invalid: [
			{name: 'a font shorthand with a percentage and a dimension', code: 'a { font: italic 12px/50% serif; }'},
			{name: 'a font size identifier', code: 'a { font-size: larger; }', options: [{allowUnits: ['em']}]},
		],
	},
	{
		rule: 'no-empty-blocks',
		valid: [],
		invalid: [
			{name: 'an empty block of an at-rule', code: '@media screen {}\n@font-face {}'},
		],
	},
];
