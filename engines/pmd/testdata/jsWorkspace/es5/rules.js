// Each PMD JavaScript rule on code that Rhino 1.7.15 parses without errors.
var counter = 0;
total = 1;
function assign(a, b) {
    if (a = b) {
        return 1;
    }
    while ((b = next())) {
        b++;
    }
    var c = a ? b = 1 : 2;
    return c;
}
function consistent(x) {
    if (x) {
        return 1;
    }
    return;
}
with (Math) {
    counter = PI;
}
for (key in obj) {
    print(key);
}
var n = parseInt("10");
for (var i = 0; i < 3; i++) i++;
if (n) n++; else n--;
if (n) n++;
function noElse(x) {
    if (x) {
        return 1;
    } else {
        return 2;
    }
}
{
    counter++;
}
var p = ((n));
function unreachable() {
    return 1;
    counter++;
}
function trailingComment() {
    return 1;
    // a comment after the return is a node of the block
}
while (n) n--;
var trailing = { a: 1, };
var list = [1, 2, ];
if (n == 1) {
    counter = 2;
}
var big = 9007199254740993;
console.log("x");
window.console.log("y");
var event = new CustomEvent("x", { bubbles: true, composed: true });
