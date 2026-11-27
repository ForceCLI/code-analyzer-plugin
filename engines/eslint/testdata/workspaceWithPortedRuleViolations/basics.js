// Violations of the ported ESLint rules.
function check(a, b) {
    debugger;
    if (a === -0) {
        return 1;
    }
    const obj = { x: 1, y: 2, x: 3, 'y': 4, get z() { return 1; }, set z(v) {} , __proto__: null, ['x']: 5 };
    if (a) {
        b();
    } else if (b) {
        a();
    } else if (a) {
        b();
    }
    if (a || b) {
        a();
    } else if (a) {
        b();
    }
    if (x == NaN) {}
    if (NaN !== x) {}
    if (Number.NaN < x) {}
    switch (NaN) {
        case NaN:
            break;
    }
    switch (a) {}
    switch (b) { /* nothing */ }
    try { a(); } catch (e) {}
    while (a) {
        // comment
    }
    [1, 2].indexOf(NaN);
    return obj;
}

function lonely(a, b) {
    if (a) {
        b();
    } else {
        if (b) {
            a();
        }
    }
    if (a) {
        b();
    } else {
        // keep
        if (b) a();
    }
    if (a) {
        b();
    } else {
        if (b) a()
    }
    (function () {})();
}
