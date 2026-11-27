function f(){ try { return; } finally { a(); } b(); }
function g(){ try { throw x; } catch (e) { return 1; } finally { c(); } d(); }
function h(){ for (;;) { try { break; } finally { continue; } } }
function i(){ a: try { if (x) break a; return; } finally { z(); } y(); }
function j(){ switch (x) { default: a(); case 1: b(); break; case 2: } }
function k(){ switch (x) { case 1: default: case 2: b(); } }
function l(){ switch (x) { case 1: a(); default: } }
function m(){ switch (x) { default: } }
function n(){ switch (x) { default: break; } q(); }
const o = a?.b?.(c)?.[d] ?? e?.f;
const p = (a && b) ?? (c || d);
x ||= y; x &&= (z ??= w);
class Q { a = () => 1; static { if (x) y(); } [k] = v; static b = function(){}; }
lbl: { if (x) break lbl; y(); }
outer: for (const a of b) { inner: for (const c in d) { if (c) continue outer; if (d) break inner; } }
do { if (x) continue; } while (y);
do { } while (true); unreachable();
while (1) { } after();
for (let i = 0; ; i++) { if (i) break; }
for (; x; ) { }
function r({a = 1, b: [c = d()] = []} = {}) { return a ?? c; }
async function* s() { yield await x; for await (const y of z) { y(); } }
function t() { try { a(); } catch { b(); } finally { try { c(); } finally { return; } } }
new X(a?.b);
f(...args, a?.());
(a?.b).c;
