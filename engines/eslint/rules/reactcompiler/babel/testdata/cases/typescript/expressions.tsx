#!/usr/bin/env node
'use strict';
import x, * as ns from 'm' with {type: 'json'};
const o = {a, b: 1, [c]: 2, get d() { return 1; }, set d(v) {}, async *e() {}, 'f': 0x1F, 1e3: /re/gu, ...g};
a?.b!.c; a?.[b]?.(c).d; (a?.b).c; f?.(x).y; import('x'); import.meta.url;
((a)); f((b)); f((c), d); if ((e)) {} (f) = 1; [(g)] = h; ({i} = j); x = () => ({});
`a${b}c`; tag`\unicode`; 1_000; 10n; 0x1fn; .5; 5.; 1e-7; 'a\n'; "\u{1F600}";
let {k = 1, ...l} = m, [n, , ...p] = q;
class C extends D { static { x; } #p = 1; static async *m() {} [k]() {} 'q'() {} get #g() { return #p in this; } }
export default class {}
export * as all from 'all';
export {x as default, ns as "string name"};
label: for (const k in o) { if (k) continue label; else break label; }
for await (const v of w) {}
try {} catch {} finally {}
function* gen() { yield; yield* gen(); }
async function af() { await 1; }
var el = <div a="b&amp;c" b={1} {...s} c><span>{x}</span>&nbsp;text{/* c */}<></><A.B /><a:b c:d="e" /></div>;
x ??= y || z && w ** 2;
