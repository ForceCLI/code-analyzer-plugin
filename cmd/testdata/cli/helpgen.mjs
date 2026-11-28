// Generates the help goldens of cmd/help_test.go with the help classes of
// the installed sf CLI (SfHelp, SfCommandHelp and @oclif/core's
// CommandHelp), fed with command definitions built from the 5.16.0 message
// files and the flag definitions of src/commands/code-analyzer/*.ts.
//
// Usage: node helpgen.mjs [code-analyzer checkout] [output folder]
//
// Colors are off (FORCE_COLOR=0 and no theme), so the goldens hold the text
// sf prints when stdout is not a terminal.  Each command is rendered for
// --help and -h at widths 80 and 120.
import {createRequire} from 'node:module';
import * as fs from 'node:fs';
import * as path from 'node:path';

process.env.FORCE_COLOR = '0';

// SF_CLI_ROOT is the folder of the installed @salesforce/cli package.
const sfRoot = process.env.SF_CLI_ROOT;
if (!sfRoot) {
	throw new Error('set SF_CLI_ROOT to the folder of the installed @salesforce/cli package');
}
const require = createRequire(path.join(sfRoot, 'package.json'));
const {Messages} = require('@salesforce/core');
const {default: SfHelp} = await import(path.join(sfRoot, 'dist/help/sfHelp.js'));

const upstream = process.argv[2] ?? path.join(process.env.HOME, 'git/code-analyzer');
const outDir = process.argv[3] ?? path.dirname(new URL(import.meta.url).pathname);

Messages.importMessagesDirectory(upstream, false, '@salesforce/plugin-code-analyzer');
const bundle = (name) => Messages.loadMessages('@salesforce/plugin-code-analyzer', name);

const flagsDir = {
	name: 'flags-dir',
	type: 'option',
	summary: 'Import flag values from a directory.',
	helpGroup: 'GLOBAL',
	multiple: false,
};

// option builds the cached form of an oclif flag: Flags.string, Flags.file
// and Flags.directory are all option flags.
function option(messages, name, props) {
	return {
		name,
		type: 'option',
		multiple: false,
		summary: messages.getMessage(`flags.${name}.summary`),
		description: messages.getMessage(`flags.${name}.description`),
		...props,
	};
}

function boolean(messages, name, props) {
	return {
		name,
		type: 'boolean',
		allowNo: false,
		summary: messages.getMessage(`flags.${name}.summary`),
		description: messages.getMessage(`flags.${name}.description`),
		...props,
	};
}

// jsonFlag is the flag SfCommand adds when enableJsonFlag is true; oclif
// lists it before the other base flags.
const jsonFlag = {
	name: 'json',
	type: 'boolean',
	summary: 'Format output as json.',
	helpGroup: 'GLOBAL',
	allowNo: false,
};

function command(id, bundleName, flagList, enableJsonFlag = false) {
	const messages = bundle(bundleName);
	const flags = enableJsonFlag ? {json: jsonFlag, 'flags-dir': flagsDir} : {'flags-dir': flagsDir};
	for (const flag of flagList(messages)) {
		flags[flag.name] = flag;
	}
	return {
		id,
		summary: messages.getMessage('command.summary'),
		description: messages.getMessage('command.description'),
		examples: messages.getMessages('command.examples'),
		flags,
		args: {},
		aliases: [],
		pluginName: '@salesforce/plugin-code-analyzer',
	};
}

const views = ['detail', 'table'];

const commands = {
	run: command('code-analyzer:run', 'run-command', (m) => [
		option(m, 'workspace', {char: 'w', multiple: true, delimiter: ',', default: ['.']}),
		option(m, 'target', {char: 't', multiple: true, delimiter: ','}),
		option(m, 'target-org', {char: 'o'}),
		option(m, 'rule-selector', {char: 'r', multiple: true, default: ['Recommended']}),
		option(m, 'severity-threshold', {char: 's'}),
		option(m, 'view', {char: 'v', options: views}),
		option(m, 'output-file', {char: 'f', multiple: true, delimiter: ','}),
		option(m, 'config-file', {char: 'c'}),
		boolean(m, 'include-fixes', {default: false}),
		boolean(m, 'include-suggestions', {default: false}),
		boolean(m, 'no-suppressions', {default: false, required: false}),
	]),
	rules: command('code-analyzer:rules', 'rules-command', (m) => [
		option(m, 'workspace', {char: 'w', multiple: true, delimiter: ','}),
		option(m, 'target', {char: 't', multiple: true, delimiter: ','}),
		option(m, 'rule-selector', {char: 'r', multiple: true, default: ['Recommended']}),
		option(m, 'config-file', {char: 'c'}),
		option(m, 'output-file', {char: 'f', multiple: true, delimiter: ','}),
		option(m, 'view', {char: 'v', options: views}),
	]),
	config: command('code-analyzer:config', 'config-command', (m) => [
		option(m, 'workspace', {char: 'w', multiple: true, delimiter: ','}),
		option(m, 'target', {char: 't', multiple: true, delimiter: ','}),
		option(m, 'rule-selector', {char: 'r', multiple: true, default: ['all']}),
		option(m, 'config-file', {char: 'c'}),
		option(m, 'output-file', {char: 'f'}),
		boolean(m, 'include-unmodified-rules', {}),
		boolean(m, 'no-suppressions', {}),
	]),
	'ast-dump': command('code-analyzer:ast-dump', 'ast-dump-command', (m) => [
		option(m, 'file', {required: true}),
		option(m, 'language', {char: 'l', options: ['apex', 'visualforce', 'html', 'xml', 'javascript'], default: 'apex'}),
		option(m, 'format', {options: ['json', 'xml'], default: 'xml'}),
		option(m, 'output-file', {}),
	], true),
};

// config is the part of an oclif Config that the help classes read.
const config = {
	bin: 'sf',
	topicSeparator: ' ',
	platform: 'linux',
	shell: 'bash',
	theme: undefined,
	pjson: {oclif: {}},
	plugins: new Map(),
	topics: [],
	commands: Object.values(commands),
	commandIDs: Object.values(commands).map((c) => c.id),
};

for (const [name, cmd] of Object.entries(commands)) {
	for (const width of [80, 120]) {
		for (const [mode, flag] of [['full', '--help'], ['short', '-h']]) {
			let output = '';
			const help = new SfHelp(config, {maxWidth: width});
			help.showShortHelp = flag === '-h';
			// Help.log writes each argument on its own line to stdout.
			help.log = (...args) => {
				output += args.join('\n') + '\n';
			};
			await help.showCommandHelp(structuredClone(cmd));
			fs.writeFileSync(path.join(outDir, `help-${name}-${mode}-${width}.txt`), output);
		}
	}
}
