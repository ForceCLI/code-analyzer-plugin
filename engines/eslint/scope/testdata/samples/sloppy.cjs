var x = 1;
function outer(a) {
    with (a) {
        x = y;
        var fromWith = z;
    }
    eval('x');
    return x;
}
function evaluating() {
    var local = 1;
    eval('local');
    return function inner() { return local + x; };
}
function argsDefault(p = arguments) { return p; }
if (x) {
    function inBlock() { return 1; }
    let blockLet = inBlock();
}
inBlock();
implicitGlobal = 5;
({ a: implicitProp, b: [implicitElem] } = {});
implicitGlobal += 1;
undeclaredRead;
this.prop = 1;
return;
