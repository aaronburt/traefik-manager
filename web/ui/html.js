class Html { constructor(s) { this.s = s; } toString() { return this.s; } }

export const esc = s => String(s ?? '').replace(/[&<>"']/g, c => '&#' + c.charCodeAt(0) + ';');
export const raw = s => s instanceof Html ? s : new Html(String(s ?? ''));
const flat = v => v == null || v === true || v === false ? '' : v instanceof Html ? v.s : Array.isArray(v) ? v.map(flat).join('') : esc(v);
export const html = (parts, ...values) => new Html(parts.reduce((all, part, i) => all + flat(values[i - 1]) + part));

export const attrs = list => new Html(Object.entries(list).map(([k, v]) => {
  if (v == null || v === '' && k === 'class') return '';
  if (typeof v === 'boolean' && !k.startsWith('aria-')) return v ? ` ${k}` : '';
  return ` ${k}="${esc(v)}"`;
}).join(''));

const keyOf = n => n.nodeType === 1 ? n.dataset.key || n.id || '' : '';
const alike = (a, b) => a.nodeType === b.nodeType && a.nodeName === b.nodeName && a.type === b.type && keyOf(a) === keyOf(b);

const syncAttributes = (old, next) => {
  const own = (old.dataset.live || '').split(' ');
  for (const { name, value } of [...next.attributes]) if (!own.includes(name) && old.getAttribute(name) !== value) old.setAttribute(name, value);
  for (const { name } of [...old.attributes]) if (!own.includes(name) && !next.hasAttribute(name) && !(name === 'open' && old.nodeName === 'DETAILS')) old.removeAttribute(name);
};

const syncState = (old, next) => {
  if (old.nodeName === 'INPUT' && /^(checkbox|radio)$/.test(old.type)) old.checked = next.checked;
  else if (/^(INPUT|TEXTAREA|SELECT)$/.test(old.nodeName) && old.type !== 'file' && old !== document.activeElement && old.value !== next.value) old.value = next.value;
};

const sync = (old, next) => {
  if (old.nodeType !== 1) { if (old.nodeValue !== next.nodeValue) old.nodeValue = next.nodeValue; return; }
  if (old.hasAttribute('data-keep') && next.hasAttribute('data-keep')) return;
  const { value, defaultValue } = old, state = next.nodeName === 'SELECT' ? { nodeName: 'SELECT', value: next.value } : next;
  syncAttributes(old, next);
  if (old === document.activeElement && defaultValue !== undefined && old.value !== value) old.value = value;
  if (old.nodeName === 'TEXTAREA') { if (old.defaultValue !== next.defaultValue) old.defaultValue = next.defaultValue; }
  else syncChildren(old, next);
  syncState(old, state);
};

const syncChildren = (old, next) => {
  const keyed = new Map([...old.childNodes].filter(keyOf).map(n => [keyOf(n), n]));
  let at = old.firstChild;
  for (const n of [...next.childNodes]) {
    let hit = keyOf(n) ? keyed.get(keyOf(n)) : null;
    if (hit && !alike(hit, n)) hit = null;
    if (!hit && !keyOf(n)) for (let x = at; x; x = x.nextSibling) if (alike(x, n)) { hit = x; break; }
    if (!hit) { old.insertBefore(n, at); continue; }
    if (hit === at) at = at.nextSibling; else old.insertBefore(hit, at);
    sync(hit, n);
  }
  while (at) { const gone = at; at = at.nextSibling; if (gone.dataset?.own == null) gone.remove(); }
};

export const patch = (box, content) => {
  const next = document.createElement('template'), was = document.activeElement;
  next.innerHTML = String(content);
  syncChildren(box, next.content);
  if (was !== document.activeElement && was !== document.body && was?.isConnected) was.focus({ preventScroll: true });
  document.dispatchEvent(new Event('ui-patched'));
};
