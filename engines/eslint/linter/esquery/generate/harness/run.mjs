// Runs esquery's tests with stand-ins for mocha and chai and writes the
// calls the esquery wrapper recorded to the file given as argument.
import fs from 'node:fs';
globalThis.__sources = new Map();
globalThis.__cases = [];
globalThis.__testName = [];
globalThis.__selectorSource = new WeakMap();
globalThis.__path = function (root, target) {
	const seen = new Set();
	function walk(node, p) {
		if (node === target) return p;
		if (!node || typeof node !== 'object' || seen.has(node)) return null;
		seen.add(node);
		for (const key of Object.keys(node)) {
			if (['parent', 'loc', 'range', 'start', 'end', 'tokens', 'comments'].includes(key)) continue;
			const v = node[key];
			if (Array.isArray(v)) { for (let i = 0; i < v.length; i++) { const f = walk(v[i], p.concat([key, String(i)])); if (f) return f; } }
			else if (v && typeof v === 'object') { const f = walk(v, p.concat([key])); if (f) return f; }
		}
		return null;
	}
	const r = walk(root, []);
	return r && r.join('.');
};
globalThis.assert = new Proxy({}, {get: (_, name) => (...args) => { if (name === 'throws' && typeof args[0] === 'function') { try { args[0](); } catch {} } }});
globalThis.describe = (name, fn) => { __testName.push(name); fn(); __testName.pop(); };
globalThis.it = (name, fn) => { __testName.push(name); try { fn(); } catch (e) {} __testName.pop(); };
for (const f of fs.readdirSync('./tests').filter(f => f.endsWith('.js'))) {
	await import('./tests/' + f);
}
fs.writeFileSync(process.argv[2], JSON.stringify(__cases, null, 1) + '\n');
console.log(__cases.length);
