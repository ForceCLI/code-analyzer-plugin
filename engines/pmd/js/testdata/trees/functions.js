function f(a, b) { return a + b; }
var g = function named(a) { return a; };
var h = function () {};
var i = (a, b) => a + b;
var j = a => { return a; };
var k = () => ({});
var l = ({ p, q }, [r, s]) => p;
var m = { get v() { return 1; }, set v(x) {}, method(a) { return a; }, prop: function () {} };
function* gen() { yield 1; yield* other(); var y = yield; }
(function () { return 1; })();
(function () { return 1; }());
f(x => x + 1);
f(function (a) { if (a) { return 1; } return; });
