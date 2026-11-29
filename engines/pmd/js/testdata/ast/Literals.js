// line comment
var s = 'a<b & c>"d"', t = "it's", u = "tab\tnl\n";
var n = [1, 1.50, 0x1F, 1e21, .5, 0.1, , 2];
var r = /a[<>&]/gi;
var tl = `x ${s} y
z`;
/* block
   comment */
/** doc <&> 'q' */
function f(a, b) {
	return a < b && b > a ? a : b;
}
var o = { k: 1, 'q': f, 3: null, get g() { return this; } };
f(1, 2), o.k++, delete o.q;
for (var i in o) { if (!i) { continue; } else break; }
switch (n.length) { case 1: s += 1; break; default: }
try { throw new Error('x'); } catch (e) { debugger; } finally { u = void 0; }
x => x * 2;
label: while (true) { break label; }
