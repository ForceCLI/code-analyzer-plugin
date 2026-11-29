/** function */
function f(/** a */ a, b /** after b */) {
	/** statement */
	return a;
}
/** var */
var v = 1, /** w */ w = 2;
/** let */
let l /** after l */ = 3;
/** const */ const c = /** fn expr */ function () {};
/** assignment */
exports.x = 1;
/** dead code */
C.prototype.y;
var o = /** object */ {
	/** key */
	k: 1,
	// line
	/** after a line comment */
	m: function () {},
	/** method */
	n() {},
	/** getter */
	get g() { return 1; },
	/** dangling */ h: 2 /** after h */
};
var cast = /** @type {Foo} */ (bar);
var p = (/** inner */ baz);
var arrow = /** arrow */ x => x;
var arrow2 = /** parens */ (x, y) => x;
var arrow3 = () => /** body */ 1;
/** try */
try { t(); } catch (/** e */ e) {}
/** if */
if (a) { b(); }
/** call */ call();
x = a ? b : /** alt */ c;
for (/** init */ i = 0; /** test */ i < 1; i++) {}
var /** first */ q;
/**/ var empty;
/** last */
