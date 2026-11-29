// Rhino 1.7.15 parses this file without errors; the port differs from sf
// where PORT_NOTES.md lists an upstream bug.
var n = 1;
function arrows() {
    var g = function (x) {
        var y;
        y = x;
    };
    var h = (x) => {
        var y;
        y = x;
    };
}
function caught() {
    try {
        n++;
    } catch (e) {
        e = 1;
    }
}
function destructured(o) {
    var {p} = o;
    p = 2;
}
if (n) n++; else !n && go();
if (n) throw new Error("x")
if (n) n = () => 1
go();
if (n) do n--; while (n)
var z = n ? n : n ? (n = 1) : n;
for (key in n) {
    go(key);
}
function rhs(o) {
    o.x = undefined;
    var local = window;
    local = undefined;
}
