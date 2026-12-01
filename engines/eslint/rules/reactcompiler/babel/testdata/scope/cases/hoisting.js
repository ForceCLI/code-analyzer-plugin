function useHook() {
	f();
	var a = 1, b;
	function f() { return a + b; }
	for (var i = 0; i < 2; i++) { var inner = i; }
	for (var k in obj) {}
	for (const v of list) { v; }
	while (true) { var w; break; }
	g = 3;
	delete obj.p;
	a += 1;
	[a, b] = [b, a];
	({a, c: b} = obj);
	return inner;
}
var top = 1;
top = 2;
