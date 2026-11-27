// A stand-in for esprima that parses with espree, for
// extract-esquery-cases.sh.
const espree = require(process.env.NM + "/espree");
exports.parse = function (code, options) {
	const ast = espree.parse(code, {ecmaVersion: "latest", sourceType: (options && options.sourceType) || "script", ...(options && options.jsx ? {ecmaFeatures: {jsx: true}} : {})});
	globalThis.__sources.set(ast, code);
	return ast;
};
exports.parseScript = exports.parse;
exports.parseModule = (code, options) => exports.parse(code, {...options, sourceType: "module"});
