// Generates loaded.json and formatted.json from the message files of the
// plugin with the Messages class of @salesforce/core that sf uses.
//
// Usage: node gen.mjs [messages folder]
// The default messages folder is ../../messages.
import {createRequire} from 'node:module';
import fs from 'node:fs';
import path from 'node:path';

// SF_CODE_ANALYZER_ROOT is the folder of the code-analyzer plugin installed
// in sf, by default the one in sf's data folder.
const pluginRoot = process.env.SF_CODE_ANALYZER_ROOT ?? path.join(process.env.HOME, '.local/share/sf/node_modules/@salesforce/plugin-code-analyzer');
const require = createRequire(path.join(pluginRoot, 'package.json'));
const {Messages} = require('@salesforce/core');
const util = require('node:util');

const here = path.dirname(new URL(import.meta.url).pathname);
const folder = process.argv[2] ?? path.join(here, '..', '..', 'messages');
const pkg = 'code-analyzer-plugin-test';

const loaded = {};
const bundles = {};
for (const file of fs.readdirSync(folder).filter(f => f.endsWith('.md')).sort()) {
	const bundle = path.basename(file, '.md');
	Messages.importMessageFile(pkg, path.join(folder, file));
	const messages = Messages.loadMessages(pkg, bundle);
	bundles[bundle] = messages;
	loaded[bundle] = Object.fromEntries([...messages.messages.entries()]);
}
fs.writeFileSync(path.join(here, 'loaded.json'), JSON.stringify(loaded, null, '\t') + '\n');

// Messages formatted with tokens, as the plugin's getMessage and
// getMessages call them.
const calls = [
	['progress-event-listener', 'selection-spinner.in-progress-status', ['retire-js, regex', 42, 3]],
	['progress-event-listener', 'execution-spinner.engine-progress', ['regex', 50]],
	['progress-event-listener', 'execution-spinner.engine-progress-with-message', ['regex', 50, 'scanning']],
	['run-command', 'error.invalid-severity-threshold', ['9', '["Critical","High","Moderate","Low","Info",1,2,3,4,5]']],
	['run-action', 'error.severity-threshold-exceeded', [3, 'High']],
	['action-summary-viewer', 'run-action.violations-total', [12, 3]],
	['action-summary-viewer', 'run-action.violations-total', [12]],
	['action-summary-viewer', 'run-action.violations-total', []],
	['action-summary-viewer', 'run-action.violations-total', [1, 2, 3]],
	['results-viewer', 'summary.detail.violation-header', [1, 'Rule']],
	['progress-event-listener', 'execution-spinner.progress-summary', [1, 2, 5]],
	['config-model', 'template.last-calculated-as', ['"/a/b"']],
	['workspace-util', 'error.negative-globs-unsupported', ['Workspace', '!foo']],
	['run-command', 'command.examples', ['ignored']],
	['shared', 'log.give-us-feedback', []],
	['ast-dump-command', 'error.fileNotFound', ['/a/b.cls']],
	['ast-dump-command', 'error.unsupportedLanguage', ['/a/b.py']],
	['ast-dump-command', 'error.parseFailed', ['Language not supported: javascript']],
	['ast-dump-command', 'command.examples', []],
];
const formatted = calls.map(([bundle, key, tokens]) => ({
	bundle, key, tokens,
	message: bundles[bundle].getMessage(key, tokens),
	messages: bundles[bundle].getMessages(key, tokens),
}));
fs.writeFileSync(path.join(here, 'formatted.json'), JSON.stringify(formatted, null, '\t') + '\n');

// util.format results for the specifiers getMessage passes through.
const formats = [
	['%s %s 100%%', 'a'], ['%s and %s', 'a'], ['%d%', '5'], ['%d%%', 5], ['%d%;', 7.5],
	['%i', '12abc'], ['%i', '3.9'], ['%i', -3.9], ['%i', 'abc'], ['%f', '12.5abc'], ['%f', 'abc'],
	['%d', '12abc'], ['%d', ''], ['%d', ' 4 '], ['%d', true], ['%d', 1e21], ['%d', 0.1],
	['%x %s', 'a'], ['%%s', 'a'], ['%s', null], ['%s', true], ['%s', 2.50],
	['%j', 'x"<'], ['%j', [1, 'a']], ['%c%s', 'css', 'b'], ['%s', 'a', 'b', 3], ['100%'], ['%s %%'],
	['%s%', 'a'], ['%', 'a'], ['a %s', 'b', 'c'],
	['%f', ' 1.5e3x'], ['%f', '5.'], ['%f', '-Infinityx'], ['%f', '.5'], ['%i', '0x1A'], ['%i', '-0x10'], ['%i', '  -7 apples'], ['%i', true],
];
fs.writeFileSync(path.join(here, 'format.json'), JSON.stringify(formats.map(([f, ...args]) => ({format: f, args, result: util.format(f, ...args)})), null, '\t') + '\n');
