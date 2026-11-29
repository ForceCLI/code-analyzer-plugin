// Valid JavaScript that Rhino 1.7.15 rejects.
var items = [1, 2];
for (const item of items) {
    total = item;
}
for ( // a comment in the for header
    var i = 0; i < 1; i++) {
    total = i;
}
function blocks(a) {
    if (a) {
        const b = 1;
        return b;
    } else {
        const b = 2;
        return b;
    }
}
var copy = [...items];
var maybe = items?.length ?? 0;
async function wait() {
    await blocks(1);
}
