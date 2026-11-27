'use strict';
import * as ns from './ns';
import def, { a as alias, b } from './mod';
export { b as bee };
export * from './other';
export const exportedConst = 1, other = exportedConst + 1;
export function exportedFn(x = exportedConst, { y, z: [w] = [] } = {}, ...more) {
    return x + y + w + more.length + arguments.length;
}
export default function () { return ns.value + def + alias; }

let counter = 0;
counter += 1;
counter++;
--counter;
var hoisted;
outer: for (let i = 0, j = i; i < 10; i++) {
    for (const key in ns) {
        if (key) continue outer;
        break outer;
    }
}
for (hoisted of [1, 2]) {}
for ({ a: hoisted, b: counter = 5 } of []) {}
for (var v in {}) { v; }
switch (counter) {
    case 1: {
        let scoped = 1;
        scoped++;
        break;
    }
    case 2:
        const inSwitch = 2;
        counter = inSwitch;
}
try {
    throw new Error('x');
} catch ({ message, stack = message }) {
    counter = message + stack;
} finally {
    counter = null;
}
try {} catch {}
const named = function fact(n) { return n <= 1 ? 1 : n * fact(n - 1); };
const Cls = class Inner extends (named, Object) {
    constructor() { super(); this.self = Inner; new.target; }
    static create() { return new Cls(); }
    field = this.constructor;
    [counter] = 1;
};
async function* gen() {
    yield* gen();
    await Promise.all([]);
    for await (const item of gen()) { item; }
}
const arrow = async (p, q = p) => await p + q;
const expressionArrow = r => r?.s?.[counter]?.(counter);
const tagged = String.raw`a${counter}b${hoisted}`;
const obj = { counter, [counter]: counter, method() { return this; }, get g() { return 1; }, ...ns };
({ counter } = obj);
[counter, hoisted] = [hoisted, counter];
counter ||= 1;
counter &&= 2;
counter ??= 3;
counter **= 2;
const meta = import.meta.url;
const dyn = import('./dyn');
function paramScope(a = b, b = 1, c = function () { return a; }) { var a; return a + b + c(); }
function shadow(a) { { let a = 2; a; } return a; }
function usesLater(x = later) { const later = 1; return x + later; }
undeclaredGlobal;
typeof alsoUndeclared;
class Base {}
class Derived extends Base { m() { return super.m(); } }
label: { break label; }
