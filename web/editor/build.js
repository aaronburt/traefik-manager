import { build } from 'esbuild';
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { gzipSync } from 'node:zlib';

const { outputFiles } = await build({
  entryPoints: { editor: 'main.js', 'editor.worker': 'monaco-editor/editor/editor.worker.js', 'html.worker': 'monaco-editor/languages/features/html/html.worker.js' },
  bundle: true, minify: true, format: 'esm', target: 'es2022', outdir: 'dist', write: false, legalComments: 'none',
  loader: { '.ttf': 'file' }, assetNames: '[name]',
});
mkdirSync('dist', { recursive: true });
for (const { path, contents } of outputFiles) writeFileSync(path + '.gz', gzipSync(contents, { level: 9 }));
const notices = ['LICENSE', 'ThirdPartyNotices.txt'].map(f => readFileSync('node_modules/monaco-editor/' + f, 'utf8')).join('\n\n');
writeFileSync('dist/LICENSES.txt', notices);
