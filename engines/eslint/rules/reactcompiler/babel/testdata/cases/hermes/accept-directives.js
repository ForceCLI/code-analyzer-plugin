"use strict";
'use asm';
function f() { "use memo"; "a\x41"; g(); "not a directive"; }
const g = () => { "use no memo"; };
class C { m() { "in method"; } }
