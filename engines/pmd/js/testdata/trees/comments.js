// a comment before the first statement
var x = a + /* in an operator */ b;
f(/* in arguments */ a);
if (a) /* before the statement */ b();
if (a) { b(); } /* before else */ else { c(); }
var o = { /* in an object */ a: 1 /* after a value */ };
a; // inline comment of the statement
a; /* inline */ /* a second comment on the line */
foo(a,
    b); // not on the line of the statement's start
{ // first in a block
    a;
    // last in a block
}
function f() {
    // first in a function body
    return 1;
    // after a return
}
function g() {} // after a function declaration
if (a) b(); // taken by the inner statement
// after an if without else
while (a) { b(); } // inline of the block
do { a(); } while (a) // skipped by doLoop
try { a(); } catch (e) { b(); } // skipped while looking for finally
try { a(); } finally { b(); } // inline of the finally block
switch (a) {
    // before the first case
    case 1: // inline of the case
        b();
        // a statement of the case
    case 2:
        break; // inline of the break
    // after the last case
}
label: for (;;) { break label; } // inline of the loop
x = 1
// after a statement without a semicolon
var y = 2 // skipped by the declaration
var z;
/* last */
