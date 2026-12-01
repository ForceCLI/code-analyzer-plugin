// @uid 0 top
class A extends B { m() { return A; } static s = A; #p = 1; get [k]() {} }
const C = class D { n() { return D; } };
try { f(); } catch (e) { e; } finally {}
try {} catch ({message, ...rest}) { message; rest; }
outer: for (;;) { inner: while (x) { continue outer; } break outer; }
lbl: { break lbl; }
const fe = function named(a = named, b = a) { return arguments; };
const arrow = (p, {q, r: [s = p]} = {}, ...t) => p + q + s + t.length;
switch (x) { case 1: let y = 2; break; default: y; }
