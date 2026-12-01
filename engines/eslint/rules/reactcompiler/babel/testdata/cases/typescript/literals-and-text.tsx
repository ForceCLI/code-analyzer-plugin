'use\x20strict';
"use strict";
let s1 = 'a\'b', s2 = "\u{1F600}", s3 = "😀x", s4 = `line1
line2\r`;
let n1 = 0b101, n2 = 0o17, n3 = 1e+21, n4 = .5e-3, n5 = 0xFFn, n6 = 1_000_000.5;
let r1 = /[/]\//gimsuy, r2 = /a/dv;
let el = <div title="a &lt; b &#60; &#x3C; &bogus; &amp" data-x='single'>
	text &amp;&#123;&nope
	{"str"}{`tpl`}
	<A.B.C />
	<x:y z:w="1" />
	{...rest}
</div>;
let frag = <>
</>;
let generic = <Comp<string> prop={1} />;
/* trailing */
// end
