const open = new Map();
let source = '';

const wrongOf = t => document.getElementById(t.id + '-e')?.textContent || '';
const shut = (t, x) => {
  const had = x.host.contains(document.activeElement);
  open.delete(t); t.removeEventListener('focus', x.ed.focus); x.ed.close(); x.host.remove();
  t.parentNode?.classList.remove('u-live'); t.removeAttribute('tabindex'); t.removeAttribute('aria-hidden');
  if (had && t.isConnected) t.focus();
};
const plain = () => [...document.querySelectorAll('.u-code:not(.u-live)>textarea')].filter(t => !t.closest('details:not([open])'));

export const dress = async () => {
  for (const [t, x] of open) if (!t.isConnected || x.text !== t.value || x.wrong !== wrongOf(t)) shut(t, x);
  if (!source || !matchMedia('(pointer: fine)').matches || !plain().length) return;
  let editor;
  try { editor = await import(source + 'editor.js'); } catch { return; }
  if (!document.getElementById('u-editor')) document.head.insertAdjacentHTML('beforeend', `<link id="u-editor" rel="stylesheet" href="${source}editor.css">`);
  for (const t of plain()) {
    const box = t.parentNode, had = document.activeElement === t, host = document.createElement('div'), look = getComputedStyle(t), x = { host, text: t.value, wrong: wrongOf(t) };
    host.dataset.own = ''; box.append(host); box.classList.add('u-live');
    x.ed = editor.open(host, {
      value: t.value, language: box.dataset.lang, label: t.labels[0]?.textContent || '', invalid: x.wrong, size: parseFloat(look.fontSize), family: look.fontFamily,
      onChange: v => { t.value = v; x.text = t.value; t.dispatchEvent(new Event('input', { bubbles: true })); },
    });
    t.tabIndex = -1; t.setAttribute('aria-hidden', 'true'); t.addEventListener('focus', x.ed.focus);
    open.set(t, x);
    if (had) x.ed.focus();
  }
};
export const editors = from => { source = from; dress(); };
document.addEventListener('ui-patched', dress);
document.addEventListener('toggle', ev => { if (ev.target.open && ev.target.querySelector?.('.u-code')) dress(); }, true);
