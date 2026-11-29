// lead comment
/** jsdoc */
function f(a, b) {
  // inner
  var x = 1; /* trailing */
  if (a) return x;
  return;
}
var o = { a: 1, b: [1,2,], get c() { return 1; } , m() { return 2; }};
