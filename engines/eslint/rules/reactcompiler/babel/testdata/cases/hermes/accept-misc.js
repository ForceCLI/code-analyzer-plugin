class A {
	get a() { return 1; }
	set a(v) {}
	static get b() { return 2; }
	static static() {}
	async async() {}
	*gen() {}
	static async *agen() {}
	'quoted'() {}
	123() {}
	[computed]() {}
	static [computed2] = 1;
	get() {}
	set() {}
	static = 1;
	async = 2;
}
const o = { __proto__: null, 'q': 1, 2: 3, [k]: 4, async, get, set, m() { return super.m(); } };
export default class X {}
export { default as dd } from 'm';
export { default as y, z } from 'n';
label: { break label; }
if (a) b; else if (c) d; else { e; }
x?.[0]?.y.z?.(1)(2);
a?.b.c.d;
(a?.b)?.c;
delete a?.b;
new A;
new A.B(1)(2);
`${`${a}`}`;
