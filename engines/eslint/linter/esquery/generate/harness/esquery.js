// A wrapper of esquery for extract-esquery-cases.sh that records the calls of
// the tests: queries with the paths of the nodes they return, and parses.
import { createRequire } from 'node:module';
const require = createRequire(import.meta.url);
const real = require(process.env.NM + "/esquery");
const rec = (entry) => { globalThis.__cases.push({test: globalThis.__testName.join(' '), ...entry}); };
function rootOf(node) {
	for (const [ast] of globalThis.__sources) { if (globalThis.__path(ast, node)) return ast; }
	return null;
}
function query(ast, selector, options) {
	let result, error;
	try { result = real(ast, selector, options); } catch (e) { error = e.message; }
	const code = globalThis.__sources.get(ast);
	if (code !== undefined && !options) rec({kind: 'query', code, selector, result: result && result.map(n => globalThis.__path(ast, n)), error});
	if (error) throw new Error(error);
	return result;
}
query.parse = (selector) => {
	let result, error;
	try { result = real.parse(selector); } catch (e) { error = e.message; }
	rec({kind: 'parse', selector, result: result === undefined ? null : JSON.parse(JSON.stringify(result, (k, v) => v instanceof RegExp ? {regexp: v.source, flags: v.flags} : v)), error: error || null});
	if (error) throw new Error(error);
	return result;
};
query.matches = (node, selector, ancestry, options) => {
	const result = real.matches(node, selector, ancestry, options);
	const ast = node && rootOf(node);
	if (ast && !options) rec({kind: 'matches', code: globalThis.__sources.get(ast), selector: globalThis.__selectorSource.get(selector) ?? null, node: globalThis.__path(ast, node), ancestry: (ancestry || []).map(a => globalThis.__path(ast, a)), result});
	return result;
};
query.match = (ast, selector, options) => {
	const result = real.match(ast, selector, options);
	const code = globalThis.__sources.get(ast);
	if (code !== undefined && !options) rec({kind: 'query', code, selector: globalThis.__selectorSource.get(selector) ?? null, result: result.map(n => globalThis.__path(ast, n))});
	return result;
};
query.traverse = real.traverse;
query.query = query;
const realParse = real.parse;
real.parse = (s) => { const r = realParse(s); if (r && typeof r === "object") globalThis.__selectorSource.set(r, s); return r; };
export default query;
