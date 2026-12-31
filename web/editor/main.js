import 'monaco-editor/features/bracketMatching/register.js';
import 'monaco-editor/features/caretOperations/register.js';
import 'monaco-editor/features/clipboard/register.js';
import 'monaco-editor/features/codelens/register.js';
import 'monaco-editor/features/comment/register.js';
import 'monaco-editor/features/cursorUndo/register.js';
import 'monaco-editor/features/dropOrPasteInto/register.js';
import 'monaco-editor/features/find/register.js';
import 'monaco-editor/features/folding/register.js';
import 'monaco-editor/features/format/register.js';
import 'monaco-editor/features/hover/register.js';
import 'monaco-editor/features/indentation/register.js';
import 'monaco-editor/features/linesOperations/register.js';
import 'monaco-editor/features/linkedEditing/register.js';
import 'monaco-editor/features/multicursor/register.js';
import 'monaco-editor/features/smartSelect/register.js';
import 'monaco-editor/features/snippet/register.js';
import 'monaco-editor/editor/contrib/suggest/browser/suggestController.js';
import 'monaco-editor/features/toggleTabFocusMode/register.js';
import 'monaco-editor/features/wordOperations/register.js';
import 'monaco-editor/languages/definitions/css/register.js';
import 'monaco-editor/languages/definitions/html/register.js';
import 'monaco-editor/languages/definitions/javascript/register.js';
import 'monaco-editor/languages/definitions/yaml/register.js';
import 'monaco-editor/languages/features/html/register.js';
import { editor } from 'monaco-editor/editor.js';

self.MonacoEnvironment = {
  getWorker: (_, label) => new Worker(new URL(label === 'html' ? 'html.worker.js' : 'editor.worker.js', import.meta.url), { type: 'module' }),
};

const theme = () => {
  const css = getComputedStyle(document.documentElement);
  const c = n => { const v = css.getPropertyValue('--' + n).trim(); return v.length === 4 ? '#' + [...v.slice(1)].map(x => x + x).join('') : v; };
  const rule = (token, name) => ({ token, foreground: c(name).slice(1) });
  editor.defineTheme('panel', {
    base: 'vs-dark', inherit: false,
    rules: [{ token: '', foreground: c('ink').slice(1), background: c('nav').slice(1) }, rule('comment', 'soft'), rule('type', 'key'), rule('tag', 'key'), rule('keyword', 'key'), rule('metatag', 'soft'), rule('attribute.name', 'soft'), rule('delimiter', 'soft')],
    colors: {
      'editor.background': c('nav'), 'editor.foreground': c('ink'), 'editorCursor.foreground': c('ink'), focusBorder: c('key'),
      'editorLineNumber.foreground': c('soft'), 'editorLineNumber.activeForeground': c('ink'), 'editorIndentGuide.background1': c('line'), 'editorIndentGuide.activeBackground1': c('edge'),
      'editor.findMatchBackground': c('key') + '66', 'editor.findMatchHighlightBackground': c('key') + '33', 'editor.selectionBackground': c('key') + '55', 'editor.lineHighlightBorder': c('raise'), 'editorBracketMatch.border': c('edge'), 'editorBracketMatch.background': c('raise'),
      'editorWidget.background': c('panel'), 'editorWidget.foreground': c('ink'), 'editorWidget.border': c('edge'), 'input.background': c('nav'), 'input.foreground': c('ink'), 'input.border': c('edge'),
      'editorSuggestWidget.selectedBackground': c('raise'), 'editorSuggestWidget.highlightForeground': c('key'), 'list.hoverBackground': c('raise'),
      'menu.background': c('panel'), 'menu.foreground': c('ink'), 'menu.selectionBackground': c('raise'), 'menu.selectionForeground': c('ink'), 'menu.border': c('edge'),
    },
  });
};

export const open = (host, { value, language, label, invalid, size, family, onChange }) => {
  theme();
  const ed = editor.create(host, {
    value, language, theme: 'panel', ariaLabel: label, fontFamily: family, fontSize: size, lineHeight: 1.6, fontLigatures: false,
    automaticLayout: true, minimap: { enabled: false }, scrollBeyondLastLine: false, tabSize: 2, insertSpaces: true, detectIndentation: false,
    wordWrap: language === 'html' ? 'on' : 'off', padding: { top: 12, bottom: 12 }, overviewRulerLanes: 0, stickyScroll: { enabled: false }, fixedOverflowWidgets: true,
    quickSuggestions: language === 'html', wordBasedSuggestions: 'off', 'bracketPairColorization.enabled': false, contextmenu: false, scrollbar: { alwaysConsumeMouseWheel: false }, 'semanticHighlighting.enabled': false,
  });
  if (invalid) ed.updateOptions({ ariaLabel: `${label}. ${invalid}` });
  ed.onDidChangeModelContent(() => onChange(ed.getValue()));
  return { focus: () => ed.focus(), close: () => { const model = ed.getModel(); ed.dispose(); model?.dispose(); } };
};
