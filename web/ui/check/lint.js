import { ESLint } from 'eslint';
import globals from 'globals';
import { fileURLToPath } from 'node:url';

const eslint = new ESLint({
  cwd: fileURLToPath(new URL('../../', import.meta.url)), overrideConfigFile: true,
  overrideConfig: [{ ignores: ['editor/', 'ui/check/'] }, { files: ['**/*.js'], languageOptions: { globals: globals.browser }, rules: { 'no-undef': 'error', 'no-unused-vars': 'error' } }],
});
const results = await eslint.lintFiles(['**/*.js']);
console.log(results.length + ' files read for missing and unused names');
const text = await (await eslint.loadFormatter()).format(results);
if (text) { console.log(text); process.exit(1); }
