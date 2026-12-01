// @rename 1 a renamed
function outer(a) {
	const obj = {a, [a]: a, b: a, method(a) { return a; }, get g() { return a; }};
	class K { [a]() { return a; } a() { return a; } static s = a; }
	switch (a) { case a: { let a = 1; a; } }
	const {a: aa = a} = obj;
	return obj;
}
