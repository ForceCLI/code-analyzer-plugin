var fs = require('fs');
let path = 'out';
console.log(fs, path);
function run(a, b, c) {
    if (a) {
        return b;
    }
    return c;
}
run();
