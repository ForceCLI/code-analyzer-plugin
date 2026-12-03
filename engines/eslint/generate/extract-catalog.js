#!/usr/bin/env node
// Extracts the rule catalog of the eslint engine from the node_modules
// folder of an installation of code analyzer 5.17.0
// (@salesforce/plugin-code-analyzer/node_modules), which holds
// @salesforce/code-analyzer-eslint-engine 0.48.0 and the ESLint packages it
// depends on.
//
// Usage:
//   node extract-catalog.js [node_modules folder] [output file]
// The folder may also be given in ESLINT_ENGINE_NODE_MODULES.  The output
// defaults to ../catalog.json next to this script.
//
// The catalog holds:
//   - packages: the versions of the packages the data comes from;
//   - configs: the rule entries of the configurations that the engine's
//     base-config.ts composes (eslint:all, the LWC recommended configs,
//     typescript-eslint all, SLDS, React, React hooks, jsx-a11y strict);
//   - rules: for every rule those configurations name, and every other
//     rule of ESLint and of the plugins they load, which a user's flat
//     configuration file or a directive comment can turn on, its metadata
//     (description, url, type, fixable, suggestions, messages, schema,
//     default options), the severity and tags of the engine's rule
//     mappings, and what the rule needs from the parser and the analysis
//     infrastructure.
//
// The needs are found in two ways, and a need found either way is
// recorded with the way it was found:
//   - "static": the text of the rule's module (or of its create function
//     when the plugin is a single bundled file) is searched for the calls
//     and properties of the ESLint API that need tokens, comments, scope
//     analysis, code path analysis or parser services;
//   - "dynamic": the rules are run by ESLint with the engine's base
//     configuration on a corpus of JavaScript, JSX, TypeScript and TSX
//     files, with the SourceCode methods wrapped to record which rule
//     calls them.  This finds uses inside helper functions of the plugins.

'use strict';

const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const nodeModules = path.resolve(process.argv[2] || process.env.ESLINT_ENGINE_NODE_MODULES || '');
if (!process.argv[2] && !process.env.ESLINT_ENGINE_NODE_MODULES) {
	console.error('usage: node extract-catalog.js <node_modules folder> [output file]');
	process.exit(2);
}
const outputFile = path.resolve(process.argv[3] || path.join(__dirname, '..', 'catalog.json'));

// Packages are resolved from the engine's folder, as the engine resolves
// them: a version in the engine's own node_modules (globals in 5.17.0) comes
// before the one at the top of nodeModules.
const engineDir = path.join(nodeModules, '@salesforce', 'code-analyzer-eslint-engine');

function req(name) {
	return require(require.resolve(name, {paths: [engineDir]}));
}

// The engine takes eslint-plugin-jest from @salesforce/eslint-config-lwc's
// configurations, so its version is that of the copy eslint-config-lwc
// resolves: in 5.17.0 the 29.16.0 at the top of nodeModules, not the
// engine's own 29.17.2.
const loadedFrom = {
	'eslint-plugin-jest': path.join(nodeModules, '@salesforce', 'eslint-config-lwc'),
};

function packageVersion(name) {
	const from = loadedFrom[name] || engineDir;
	for (const dir of [path.join(from, 'node_modules'), nodeModules]) {
		const file = path.join(dir, name, 'package.json');
		if (fs.existsSync(file)) {
			return JSON.parse(fs.readFileSync(file, 'utf8')).version;
		}
	}
	throw new Error('package not found: ' + name);
}

const eslintModule = req('eslint');
const {builtinRules} = req('eslint/use-at-your-own-risk');
const eslintJs = req('@eslint/js');
const eslintTs = req('typescript-eslint');
const lwcPlatform = req('@lwc/eslint-plugin-lwc-platform');
const salesforceConfigLwc = req('@salesforce/eslint-config-lwc');
const slds = req('@salesforce-ux/eslint-plugin-slds');
const react = req('eslint-plugin-react');
const reactHooks = req('eslint-plugin-react-hooks');
const jsxA11y = req('eslint-plugin-jsx-a11y');

const engineDist = path.join(nodeModules, '@salesforce', 'code-analyzer-eslint-engine', 'dist');
// The tables of src/rule-mappings/*.ts in the order rule-mappings.ts
// spreads them into RULE_MAPPINGS, so that a later table wins here too.
const ruleSets = [
	['eslint-base', 'RULE_MAPPINGS_ESLINT_BASE'],
	['lwc', 'RULE_MAPPINGS_LWC'],
	['typescript-eslint', 'RULE_MAPPINGS_TYPESCRIPT_ESLINT'],
	['slds-html', 'RULE_MAPPINGS_SLDS_HTML'],
	['slds-css', 'RULE_MAPPINGS_SLDS_CSS'],
	['react', 'RULE_MAPPINGS_REACT'],
	['react-jsx-a11y', 'RULE_MAPPINGS_REACT_A11Y'],
];
const {RULE_MAPPINGS} = require(path.join(engineDist, 'rule-mappings.js'));
const mappings = {};
for (const [ruleSet, exportName] of ruleSets) {
	const table = require(path.join(engineDist, 'rule-mappings', ruleSet + '.js'))[exportName];
	for (const name of Object.keys(table)) {
		mappings[name] = {ruleSet, severity: RULE_MAPPINGS[name].severity, tags: RULE_MAPPINGS[name].tags};
	}
}
if (Object.keys(mappings).length !== Object.keys(RULE_MAPPINGS).length) {
	throw new Error('the rule mapping tables do not cover RULE_MAPPINGS');
}

// ---------------------------------------------------------------------
// Configurations
// ---------------------------------------------------------------------

function rulesOf(config) {
	const rules = {};
	for (const [name, entry] of Object.entries(config.rules || {})) {
		rules[name] = normalizeEntry(entry);
	}
	return rules;
}

// normalizeEntry returns [severity, ...options] with the severity as 0, 1
// or 2.
function normalizeEntry(entry) {
	const list = Array.isArray(entry) ? entry : [entry];
	let severity = list[0];
	if (typeof severity === 'string') {
		severity = {off: 0, warn: 1, error: 2}[severity.toLowerCase()];
	}
	return [severity, ...list.slice(1)];
}

function pluginNames(config) {
	return Object.keys(config.plugins || {});
}

const rawLwcConfigs = [...salesforceConfigLwc.configs.recommended, ...lwcPlatform.configs.recommended];
const reactHooksRules = {'react-hooks/rules-of-hooks': [2], 'react-hooks/exhaustive-deps': [1]};

const configs = {
	javascriptAll: {rules: rulesOf(eslintJs.configs.all)},
	lwcRecommended: rawLwcConfigs.map(c => ({plugins: pluginNames(c), rules: rulesOf(c)})),
	typescriptAll: eslintTs.configs.all.map(c => ({name: c.name, plugins: pluginNames(c), rules: rulesOf(c)})),
	sldsCss: slds.configs['flat/recommended-css'].map(c => ({plugins: pluginNames(c), rules: rulesOf(c)})),
	sldsHtml: slds.configs['flat/recommended-html'].map(c => ({plugins: pluginNames(c), rules: rulesOf(c)})),
	reactAll: {plugins: pluginNames(react.configs.flat.all), rules: rulesOf(react.configs.flat.all)},
	reactJsxRuntime: {rules: rulesOf(react.configs.flat['jsx-runtime'])},
	reactHooks: {plugins: pluginNames(reactHooks.configs.flat.recommended), rules: reactHooksRules},
	jsxA11yStrict: {plugins: pluginNames(jsxA11y.flatConfigs.strict), rules: rulesOf(jsxA11y.flatConfigs.strict)},
};

// ---------------------------------------------------------------------
// Rule definitions
// ---------------------------------------------------------------------

// Plugins by the prefix their rules are named with in the configurations.
const plugins = {};
function addPlugins(configList) {
	for (const config of configList) {
		for (const [name, plugin] of Object.entries(config.plugins || {})) {
			plugins[name] = plugin;
		}
	}
}
addPlugins(rawLwcConfigs);
addPlugins(eslintTs.configs.all);
addPlugins(slds.configs['flat/recommended-css']);
addPlugins(slds.configs['flat/recommended-html']);
addPlugins([react.configs.flat.all, reactHooks.configs.flat.recommended, jsxA11y.flatConfigs.strict]);

function ruleDefinition(ruleName) {
	const slash = ruleName.lastIndexOf('/');
	if (slash < 0) {
		return builtinRules.get(ruleName);
	}
	const plugin = plugins[ruleName.slice(0, slash)];
	return plugin && plugin.rules ? plugin.rules[ruleName.slice(slash + 1)] : undefined;
}

const configuredRuleNames = new Set();
for (const value of Object.values(configs)) {
	for (const config of Array.isArray(value) ? value : [value]) {
		for (const name of Object.keys(config.rules)) {
			configuredRuleNames.add(name);
		}
	}
}

// catalogRuleNames are the configured rules and every other rule of ESLint
// and of the plugins the configurations load.
const catalogRuleNames = new Set(configuredRuleNames);
for (const name of builtinRules.keys()) {
	catalogRuleNames.add(name);
}
for (const [prefix, plugin] of Object.entries(plugins)) {
	for (const name of Object.keys(plugin.rules || {})) {
		catalogRuleNames.add(prefix + '/' + name);
	}
}

// moduleFileOf returns the file of the module whose exports are the rule,
// or undefined when the rule is not the export of a module of its own.
function moduleFileOf(rule) {
	for (const [file, module] of Object.entries(require.cache)) {
		const exported = module.exports;
		if (exported === rule || (exported && exported.default === rule)) {
			return file;
		}
	}
	return undefined;
}

// ---------------------------------------------------------------------
// Static search
// ---------------------------------------------------------------------

const staticPatterns = {
	tokens: /\bget(First|Last)?Tokens?(Before|After|Between|ByRangeStart)?\s*\(|\bisSpaceBetween(Tokens)?\s*\(|\btokensAndComments\b|\bast\.tokens\b/,
	comments: /\bgetAllComments\s*\(|\bgetComments(Before|After|Inside)\s*\(|\bcommentsExistBetween\s*\(|\bgetJSDocComment\s*\(|\bincludeComments\s*:\s*true|\bast\.comments\b/,
	scope: /\bgetScope\s*\(|\bgetDeclaredVariables\s*\(|\bscopeManager\b|\bmarkVariableAsUsed\s*\(|\bisGlobalReference\s*\(|\bfindVariable\s*\(|\bgetVariableByName\s*\(|\bReferenceTracker\b/,
	codePath: /\bonCodePath\w*|\bonUnreachableCodePathSegment\w*/,
	parserServices: /\bparserServices\b|\bgetParserServices\b/,
};

function staticNeeds(text) {
	const found = [];
	for (const [need, pattern] of Object.entries(staticPatterns)) {
		if (pattern.test(text)) {
			found.push(need);
		}
	}
	return found;
}

// ---------------------------------------------------------------------
// Dynamic recording
// ---------------------------------------------------------------------

const dynamicNeeds = {};
let currentRule = null;

function record(need) {
	if (currentRule) {
		(dynamicNeeds[currentRule] ||= new Set()).add(need);
	}
}

const tokenMethods = ['getTokenByRangeStart', 'getFirstToken', 'getLastToken', 'getTokenBefore', 'getTokenAfter',
	'getFirstTokenBetween', 'getLastTokenBetween', 'getFirstTokens', 'getLastTokens', 'getTokensBefore',
	'getTokensAfter', 'getFirstTokensBetween', 'getLastTokensBetween', 'getTokens', 'getTokensBetween',
	'isSpaceBetween', 'isSpaceBetweenTokens'];
const commentMethods = ['commentsExistBetween', 'getCommentsBefore', 'getCommentsAfter', 'getCommentsInside',
	'getAllComments', 'getJSDocComment'];
const scopeMethods = ['getScope', 'getDeclaredVariables', 'markVariableAsUsed', 'isGlobalReference'];

function wrapMethod(prototype, name, need) {
	let owner = prototype;
	while (owner && !Object.prototype.hasOwnProperty.call(owner, name)) {
		owner = Object.getPrototypeOf(owner);
	}
	if (!owner) {
		return;
	}
	const original = owner[name];
	owner[name] = function (...args) {
		record(need);
		if (need === 'tokens') {
			const options = args[args.length - 1];
			if (options && typeof options === 'object' && options.includeComments) {
				record('comments');
			}
		}
		return original.apply(this, args);
	};
}

function wrapProperty(prototype, name, onGet) {
	const key = Symbol(name);
	Object.defineProperty(prototype, name, {
		configurable: true,
		get() {
			return onGet(this[key]);
		},
		set(value) {
			this[key] = value;
		},
	});
}

const SourceCode = eslintModule.SourceCode;
for (const name of tokenMethods) wrapMethod(SourceCode.prototype, name, 'tokens');
for (const name of commentMethods) wrapMethod(SourceCode.prototype, name, 'comments');
for (const name of scopeMethods) wrapMethod(SourceCode.prototype, name, 'scope');
wrapProperty(SourceCode.prototype, 'scopeManager', value => {
	record('scope');
	return value;
});
wrapProperty(SourceCode.prototype, 'parserServices', value => {
	if (!value || typeof value !== 'object' || !currentRule) {
		return value;
	}
	return new Proxy(value, {
		get(target, property, receiver) {
			if (currentRule && ['program', 'getTypeAtLocation', 'getSymbolAtLocation', 'esTreeNodeToTSNodeMap', 'tsNodeToESTreeNodeMap'].includes(property)) {
				record('parserServices');
			}
			return Reflect.get(target, property, receiver);
		},
	});
});

const visitorNeeds = {};

function wrapRule(ruleName, rule) {
	if (!rule || typeof rule.create !== 'function' || rule.create.__catalogWrapped) {
		return;
	}
	const create = rule.create;
	const wrapped = function (context) {
		const previous = currentRule;
		currentRule = ruleName;
		try {
			const visitor = create.call(this, context);
			const result = {};
			for (const [key, handler] of Object.entries(visitor || {})) {
				if (/^onCodePath|^onUnreachableCodePathSegment/.test(key)) {
					(visitorNeeds[ruleName] ||= new Set()).add('codePath');
				}
				result[key] = typeof handler !== 'function' ? handler : function (...args) {
					const outer = currentRule;
					currentRule = ruleName;
					try {
						return handler.apply(this, args);
					} finally {
						currentRule = outer;
					}
				};
			}
			return result;
		} finally {
			currentRule = previous;
		}
	};
	wrapped.__catalogWrapped = true;
	rule.create = wrapped;
}

// ---------------------------------------------------------------------
// Corpus
// ---------------------------------------------------------------------

function corpusFiles() {
	const files = [];
	const fromNodeModules = [
		'eslint/lib/rules/indent.js',
		'eslint/lib/rules/no-unused-vars.js',
		'eslint/lib/rules/utils/ast-utils.js',
		'eslint/lib/linter/linter.js',
		'eslint/lib/languages/js/source-code/source-code.js',
		'eslint/lib/linter/code-path-analysis/code-path-analyzer.js',
		'acorn/dist/acorn.mjs',
		'zod/src/v3/types.ts',
		'zod/src/v3/ZodError.ts',
		'tldts-core/src/extract-hostname.ts',
		'tldts-core/src/factory.ts',
		'@jridgewell/trace-mapping/src/trace-mapping.ts',
		'@jridgewell/gen-mapping/src/gen-mapping.ts',
		'tsconfig-paths/src/tsconfig-loader.ts',
	];
	for (const relative of fromNodeModules) {
		const file = path.join(nodeModules, relative);
		if (fs.existsSync(file)) {
			files.push({name: relative.replace(/[/@]/g, '_'), text: fs.readFileSync(file, 'utf8')});
		}
	}
	files.push({name: 'component.jsx', text: jsxCorpus});
	files.push({name: 'component.tsx', text: tsxCorpus});
	files.push({name: 'lwcComponent.js', text: lwcCorpus});
	files.push({name: 'module.cjs', text: cjsCorpus});
	return files;
}

const lwcCorpus = `import { LightningElement, api, track, wire } from 'lwc';
import getAccounts from '@salesforce/apex/AccountController.getAccounts';
import { refreshApex } from '@salesforce/apex';
import USER_ID from '@salesforce/user/Id';

export default class Example extends LightningElement {
	@api recordId;
	@api label = 'x';
	@track items = [];
	privateValue;

	@wire(getAccounts, { recordId: '$recordId' })
	wiredAccounts({ error, data }) {
		if (data) {
			this.items = data;
		} else if (error) {
			console.error(error);
		}
	}

	connectedCallback() {
		this.template.querySelector('div');
		setTimeout(() => { this.recordId = 1; }, 10);
		this.innerHTML = '<p></p>';
		document.querySelector('a');
		for (let i = 0; i < 10; i++) {
			if (i === 5) break;
		}
		const unused = 3;
		var self = this;
		eval('1');
		window.location.href = 'x';
		$A.get('e.force:refreshView').fire();
	}

	get computed() {
		return this.items.length > 0 ? this.items[0] : null;
	}

	handleClick(event) {
		this.dispatchEvent(new CustomEvent('select', { detail: event.target.value }));
		return refreshApex(this.wiredAccounts);
	}
}
`;

const jsxCorpus = `import React, { useState, useEffect, useCallback, useMemo, useRef } from 'react';
import PropTypes from 'prop-types';

function useCounter(initial) {
	const [count, setCount] = useState(initial);
	useEffect(() => {
		document.title = count;
	}, []);
	const increment = useCallback(() => setCount(count + 1), []);
	return [count, increment];
}

export function List({ items, onSelect }) {
	const ref = useRef(null);
	const sorted = useMemo(() => items.sort(), [items]);
	if (items.length === 0) {
		const [x] = useState(0);
		return null;
	}
	return (
		<ul ref={ref}>
			{sorted.map((item, index) => <li key={index} onClick={() => onSelect(item)}>{item}</li>)}
			<img src="a.png" />
			<a href="javascript:void(0)">link</a>
			<div onClick={onSelect} role="button">x</div>
			<input type="text" autoFocus />
			<label>name</label>
		</ul>
	);
}

List.propTypes = { items: PropTypes.array, onSelect: PropTypes.func };

export default class Panel extends React.Component {
	constructor(props) {
		super(props);
		this.state = { open: false };
	}
	componentDidMount() {
		this.setState({ open: !this.state.open });
	}
	componentWillReceiveProps() {}
	render() {
		const { title, children } = this.props;
		return (
			<React.Fragment>
				<h1 dangerouslySetInnerHTML={{ __html: title }} />
				<button onClick={this.handleClick.bind(this)}>{children}</button>
				<List items={[1, 2]} onSelect={() => {}} />
				<span style={{color: 'red'}} className="x" />
			</React.Fragment>
		);
	}
}
`;

const tsxCorpus = `import * as React from 'react';
import { useState } from 'react';

interface Props {
	readonly name: string;
	count?: number;
	onChange: (value: number) => void;
}

enum Color { Red, Green }

type Handler = (event: React.MouseEvent<HTMLButtonElement>) => void;

export const Counter: React.FC<Props> = ({ name, count = 0, onChange }: Props) => {
	const [value, setValue] = useState<number>(count);
	const handle: Handler = (event) => {
		setValue(value + 1);
		onChange(value as number);
		const anyValue: any = event;
		anyValue.foo.bar();
	};
	return <button onClick={handle}>{name}: {value}</button>;
};

export class Store<T extends object> {
	private items: Array<T> = [];
	constructor(private readonly key: string) {}
	public add(item: T): void {
		this.items.push(item);
	}
	async load(): Promise<T[]> {
		const response = await fetch(this.key);
		return response.json() as Promise<T[]>;
	}
	get size(): number { return this.items.length; }
}

namespace Legacy {
	export const value = 1;
}

declare module 'x' {
	export function f(): void;
}

function assertIsString(value: unknown): asserts value is string {
	if (typeof value !== 'string') throw new Error('not a string');
}

export function process(input: string | null, color: Color): string {
	assertIsString(input);
	// @ts-ignore
	const n: number = input!.length;
	for (const key in Legacy) {
		console.log(key);
	}
	switch (color) {
		case Color.Red: return 'red';
	}
	return input ?? '' + n;
}
`;

const cjsCorpus = `'use strict';
const path = require('path');
const { readFileSync } = require('fs');

module.exports = function load(file, callback) {
	try {
		const text = readFileSync(path.join(__dirname, file), 'utf8');
		callback(null, JSON.parse(text));
	} catch (error) {
		callback(error);
	} finally {
		label: for (var i = 0; i < 3; i++) {
			if (i) continue label;
		}
	}
	new Promise(async (resolve) => resolve(await Promise.resolve(1)));
	return void 0;
};
`;

async function runCorpus() {
	for (const name of configuredRuleNames) {
		wrapRule(name, ruleDefinition(name));
	}
	const {BaseConfigFactory} = require(path.join(engineDist, 'base-config.js'));
	const {DEFAULT_CONFIG} = require(path.join(engineDist, 'config.js'));
	const folder = fs.mkdtempSync(path.join(os.tmpdir(), 'eslint-catalog-'));
	try {
		const files = corpusFiles();
		for (const file of files) {
			fs.writeFileSync(path.join(folder, file.name), file.text);
		}
		fs.writeFileSync(path.join(folder, 'tsconfig.json'), JSON.stringify({
			compilerOptions: {target: 'es2022', module: 'esnext', moduleResolution: 'bundler', jsx: 'react', strict: true, noEmit: true, skipLibCheck: true},
			include: ['*.ts', '*.tsx'],
		}));
		const config = {...DEFAULT_CONFIG, config_root: folder};
		const baseConfig = new BaseConfigFactory(config).createBaseConfigArray();
		const eslint = new eslintModule.ESLint({
			cwd: folder,
			errorOnUnmatchedPattern: false,
			baseConfig,
			overrideConfigFile: true,
		});
		const results = await eslint.lintFiles(files.map(f => path.join(folder, f.name)));
		for (const result of results) {
			for (const message of result.messages) {
				if (!message.ruleId) {
					console.error(`corpus: ${path.basename(result.filePath)}: ${message.message}`);
				}
			}
		}
	} finally {
		fs.rmSync(folder, {recursive: true, force: true});
	}
}

// ---------------------------------------------------------------------
// Catalog
// ---------------------------------------------------------------------

// languagesOf returns the languages of the files a rule is configured for:
// css and html for the SLDS and CSS rules, javascript (which covers JSX and
// TypeScript) for the others.
function languagesOf(ruleName) {
	const languages = [];
	if (configs.sldsCss.some(c => ruleName in c.rules)) {
		languages.push('css');
	}
	if (configs.sldsHtml.some(c => ruleName in c.rules)) {
		languages.push('html');
	}
	if (languages.length > 0) {
		return languages;
	}
	// Rules no configuration of the engine names: the @eslint/css rules
	// check CSS; an SLDS rule checks the files of the element of the
	// plugin's own flat/recommended configuration that names it, and the
	// slds1 rules, which none names, check CSS declarations.
	if (ruleName.startsWith('css/')) {
		return ['css'];
	}
	if (ruleName.startsWith('@salesforce-ux/slds/')) {
		for (const element of slds.configs['flat/recommended']) {
			if (ruleName in (element.rules || {})) {
				languages.push(element.language === 'css/css' ? 'css' : 'html');
			}
		}
		return languages.length > 0 ? languages : ['css'];
	}
	return ['javascript'];
}

function jsonSafe(value) {
	return value === undefined ? undefined : JSON.parse(JSON.stringify(value));
}

async function main() {
	// Load every rule module before searching require.cache.
	const definitions = {};
	for (const name of [...catalogRuleNames].sort()) {
		definitions[name] = ruleDefinition(name);
	}
	const staticResults = {};
	for (const [name, rule] of Object.entries(definitions)) {
		if (!rule) {
			continue;
		}
		const file = moduleFileOf(rule);
		const bundled = !file || /eslint-plugin-react-hooks|eslint-plugin-lwc-platform[/\\]lib[/\\]index\.js$/.test(file);
		const text = bundled ? rule.create.toString() : fs.readFileSync(file, 'utf8');
		staticResults[name] = {source: bundled ? 'create function' : path.relative(nodeModules, file).split(path.sep).join('/'), needs: staticNeeds(text)};
	}
	await runCorpus();

	const rules = [];
	for (const [name, rule] of Object.entries(definitions)) {
		if (!rule) {
			console.error(`no definition for configured rule ${name}`);
			continue;
		}
		const meta = rule.meta || {};
		const docs = meta.docs || {};
		const mapping = mappings[name];
		const languages = languagesOf(name);
		const found = {};
		for (const need of staticResults[name].needs) {
			(found[need] ||= []).push('static');
		}
		for (const need of [...(dynamicNeeds[name] || []), ...(visitorNeeds[name] || [])]) {
			if (!(found[need] || []).includes('dynamic')) {
				(found[need] ||= []).push('dynamic');
			}
		}
		const requiresTypeChecking = docs.requiresTypeChecking === true;
		rules.push({
			name,
			ruleSet: mapping ? mapping.ruleSet : null,
			languages,
			severity: mapping ? mapping.severity : null,
			tags: mapping ? mapping.tags : null,
			type: meta.type || null,
			description: docs.description || '',
			url: docs.url || null,
			deprecated: !!meta.deprecated,
			fixable: meta.fixable || null,
			hasSuggestions: !!meta.hasSuggestions,
			requiresTypeChecking,
			needs: found,
			source: staticResults[name].source,
			messages: jsonSafe(meta.messages) || {},
			schema: jsonSafe(meta.schema === undefined ? null : meta.schema),
			defaultOptions: jsonSafe(meta.defaultOptions || rule.defaultOptions || null),
			// ESLint merges meta.defaultOptions with the options before it
			// validates them; the defaultOptions of rules made with
			// typescript-eslint's RuleCreator are merged by the rule.
			defaultOptionsInMeta: meta.defaultOptions !== undefined,
		});
	}

	const catalog = {
		packages: Object.fromEntries([
			'@salesforce/code-analyzer-eslint-engine', 'eslint', '@eslint/js', '@lwc/eslint-plugin-lwc',
			'@lwc/eslint-plugin-lwc-platform', '@salesforce/eslint-plugin-lightning', '@salesforce/eslint-config-lwc',
			'@salesforce-ux/eslint-plugin-slds', 'eslint-plugin-react', 'eslint-plugin-react-hooks',
			'eslint-plugin-jsx-a11y', 'typescript-eslint', '@typescript-eslint/eslint-plugin', 'eslint-plugin-import',
			'eslint-plugin-jest',
		].map(name => [name, packageVersion(name)])),
		configs,
		rules,
	};
	fs.writeFileSync(outputFile, JSON.stringify(catalog, null, '\t') + '\n');
	console.error(`wrote ${rules.length} rules to ${outputFile}`);
}

main().catch(error => {
	console.error(error);
	process.exit(1);
});
