// Generates the expected output of renderTable for each case in cases.json
// with the real @oclif/table 0.5.8 and the defaults sf-plugins-core adds.
//
// Run "node gen.mjs" in this folder.  It writes <case>.txt for each case by
// running "node gen.mjs <case>" in a child process with an environment that
// holds only PATH, HOME and the case's variables, because chalk reads the
// color settings when it is imported.
import {execFileSync} from 'node:child_process';
import {readFileSync, writeFileSync} from 'node:fs';
import {dirname, join} from 'node:path';
import {fileURLToPath} from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
// SF_CODE_ANALYZER_ROOT is the folder of the code-analyzer plugin installed
// in sf, by default the one in sf's data folder.
const pluginRoot = process.env.SF_CODE_ANALYZER_ROOT ?? join(process.env.HOME, '.local/share/sf/node_modules/@salesforce/plugin-code-analyzer');
const modules = join(pluginRoot, 'node_modules');
const cases = JSON.parse(readFileSync(join(here, 'cases.json'), 'utf8'));

const name = process.argv[2];
if (!name) {
	for (const c of cases) {
		const env = {PATH: process.env.PATH, HOME: process.env.HOME, ...c.env};
		const out = execFileSync(process.execPath, [fileURLToPath(import.meta.url), c.name], {env});
		writeFileSync(join(here, `${c.name}.txt`), out);
	}
} else {
	const c = cases.find((x) => x.name === name);
	// The plugin's Display sets this variable around each table call.
	process.env.SF_TABLE_BORDER_STYLE = 'headers-only-with-underline';
	const {printTable} = await import(`${modules}/@oclif/table/lib/index.js`);
	const {getDefaults} = await import(`${modules}/@salesforce/sf-plugins-core/lib/ux/table.js`);
	const options = {data: c.data, columns: c.columns, maxWidth: 'none', overflow: 'wrap'};
	printTable({...options, ...getDefaults(options)});
}
