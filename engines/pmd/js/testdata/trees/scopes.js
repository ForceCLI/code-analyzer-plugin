var top = 1;
top = 2;
undeclared = 3;
function f(param) {
    var local = 1;
    local = 2;
    param = 3;
    outer = 4;
    let blockLet = 5;
    blockLet = 6;
    const c = 7;
    for (var i = 0; i < 1; i++) { i = 2; }
    for (let j = 0; j < 1; j++) { j = 2; }
    { let inner = 1; inner = 2; }
    function nested() { local = 3; nestedLocal = 4; }
    var arrow = (a) => { a = 1; var b; b = a; local = 2; };
    try {} catch (e) { e = 1; }
    var { d } = {};
    d = 1;
}
