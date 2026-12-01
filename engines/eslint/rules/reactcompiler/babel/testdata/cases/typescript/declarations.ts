interface I<T> extends A.B<T>, C { a: T; readonly b?: string; m?<U>(x: number): void; new (x): I<T>; (y): void; [k: string]: any; get g(): number; set s(v); }
enum E { A = 1, B, "C" }
declare const enum F {}
namespace N.M { export const x = 1; }
declare module "m" { }
declare global { }
module Q {}
type T<in out X extends string = "a"> = X extends `a${infer Y extends string}b` ? Y : never;
type U = | A | B; type V = & A; type W = (string); type Z = { readonly [K in keyof T as `x`]-?: T[K] }; type Tu = [a: string, b?: number, ...c: any[]]; type Tu2 = [string?, ...number[]];
type Fn = <T>(a: T, ...b: any[]) => void; type Ctor = abstract new () => X; type L = -1 | "s" | true | 1n; type Q = typeof import("x").y<T>; type Im = import("x", {with: {}});
type O = keyof T; type Uq = unique symbol; type Ro = readonly string[]; type Ia = T["a"]; type Tq = typeof a.b<c>;
function f(this: Window, x?: number, ...rest: any[]): asserts x is number {}
function g(x): x is string { return 1 }
function h(x): asserts x {}
declare function g2(): void;
function over(a: string): void;
function over(a) {}
let v = <T,>(x: T): T => x!;
let w = a satisfies B as C;
let i = f<string>;
export import Z = A.B;
import R = require("r");
export as namespace NS;
import type {A} from "a"; import {type B, C} from "b"; export type {D}; export {type E2}; export type * from "x";
type D = 1; type E2 = 2;
