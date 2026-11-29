var a = 1, b, c = function () {};
let d = 2;
const e = 3;
if (a) b = 1; else if (c) b = 2; else { b = 3; }
for (var i = 0; i < 3; i++) {}
for (;;) { break; }
for (i = 0, b = 1; ; ) break;
for (var k in o) {}
for (k in o) continue;
for (let v of list) {}
while (a) a--;
do a++; while (a < 3);
do { a++; } while (a < 3)
switch (a) {
    case 1:
    case 2: b = 1; break;
    default: b = 2;
}
try { a(); } catch (err) { b(); } finally { c(); }
try { a(); } catch (err) {}
outer: inner: while (a) { continue outer; }
with (o) { a = b; }
debugger;
;
throw new Error("x");
function f() { return; }
function g() { return a, b; }
