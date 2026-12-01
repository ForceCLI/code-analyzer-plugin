'use strict';
import React, {useState as useS} from 'react';
import * as ns from './ns';
export default function App({a, b = 1, ...rest}) {
	const [x, setX] = useS(0);
	let y = a?.b?.[c]?.(d);
	y ??= 1n;
	label: for (const k in rest) { if (k) continue label; else break; }
	for (let i = 0; i < 10; i++) {}
	for (const v of [1, , 2]) {}
	while (false) {}
	do {} while (false);
	switch (x) { case 1: break; default: }
	try { throw new Error(`a${x}b`); } catch ({message}) {} finally {}
	try {} catch {}
	const o = {a, [b]: 2, get c() { return 1; }, set c(v) {}, async *d() {}, 'e': 0x1F, 1e3: /re/gu};
	class C extends B { #p = 1; static s; constructor() { super(); } m() { return #p in this; } get g() {} static async *h() {} }
	const f = async (p) => await p;
	function* g() { yield* g(); }
	new.target;
	import.meta.url;
	import('x');
	x = a ? b : c, typeof a, void 0, delete a.b, !a, -a, +a, ~a, ++y, y--;
	return <div className="x" {...rest}><span>{x}</span>&nbsp;text<>frag</><a:b c:d="e" />{/* c */}</div>;
}
export const z = 1, w = 2;
export {ns, React as R};
export * from './all';
export * as all2 from './all2';
tag`a${1}\unicode`;
debugger;
;
