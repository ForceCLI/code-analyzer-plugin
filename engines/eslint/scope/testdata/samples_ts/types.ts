import type { Foo } from './foo';
import Bar, { baz, type Qux } from './bar';
import * as ns from './ns';
import fs = require('fs');
import Alias = ns.inner.value;
export type { Foo };
export { baz as default2 };
export = Bar;

/* global gl */
declare const declared: number;
declare function declaredFn(x: string): void;
declare module 'ambient' {
    export const inside: Foo;
}
declare global {
    interface Window { custom: Qux; }
}

interface Shape<T extends object = {}> extends Base<T> {
    area(): number;
    [key: string]: unknown;
    readonly [Symbol.iterator]: () => Iterator<T>;
    new (x: T): Shape<T>;
    (call: number): T;
}
interface Base<U> { base: U; }
type Mapped<T> = { [K in keyof T as `get${string & K}`]?: T[K] };
type Cond<T> = T extends Promise<infer R> ? R : T extends (infer E)[] ? E : never;
type Fn = <A>(a: A, ...rest: A[]) => A;
type Ctor = new (x: number) => Shape<object>;
type Tuple = [first: string, second?: number];
type Query = typeof declared;
type QualifiedQuery = typeof ns.inner.value;
type Imported = import('./mod').T<string>;
type Pred = (x: unknown) => x is string;
type Asserts = (x: unknown) => asserts x;
type Tmpl = `prefix-${Cond<Foo>}`;

enum Color { Red, Green = Red + 1, 'Blue' = 4, }
const enum Flags { A = 1 << 0, B = A | 2 }
namespace NS {
    export const v = 1;
    export namespace Inner { export type T = string; }
}
namespace NS.Dotted { const w = v; }

abstract class Animal<T> implements Shape<T> {
    #secret = 1;
    static count: number = 0;
    protected abstract kind: string;
    abstract speak(this: Animal<T>): void;
    declare readonly tag: T;
    accessor size = 3;
    constructor(private readonly name: string, public age = Animal.count, @dec() other?: Foo) {
    }
    @dec() method<M>(@param() x: M, y: Foo = baz): M { return x as M; }
    get value(): T { return this.tag!; }
    static { Animal.count++; }
    [key: string]: any;
    area() { return 0; }
}
function dec(): any { return () => {}; }
function param(): any { return () => {}; }
function overload(x: string): string;
function overload(x: number): number;
function overload(x: any) { return x; }
const generic = <T,>(x: T): T => x;
let asserted = (declared as unknown) as Foo;
let nonNull = declared!;
let satisfied = { a: 1 } satisfies Record<string, number>;
let angle = <Foo>asserted;
(asserted as any) = 1;
(nonNull!) += 2;
const inst = generic<string>('x');
new Map<string, Foo>();
const tagged = String.raw<string>`x`;
for (const [k, v] of Object.entries(Color) as [string, Color][]) { k; v; }
try { } catch (e: unknown) { e; }
undeclaredTs = 5;
export default class {}
