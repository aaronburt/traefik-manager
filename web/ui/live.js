import { html, patch } from './html.js';
import { button, icon, picked } from './parts.js';

const reach = (t, s) => t instanceof Element ? t.closest(s) : null;
const send = (el, type, detail) => el.dispatchEvent(new CustomEvent(type, { bubbles: true, detail }));
const typed = el => { for (const t of ['input', 'change']) el.dispatchEvent(new Event(t, { bubbles: true })); };
const only = (ev, ...keys) => keys.includes(ev.key) && !ev.ctrlKey && !ev.metaKey && !ev.altKey;
const add = markup => { document.body.insertAdjacentHTML('beforeend', String(markup)); return document.body.lastElementChild; };

let voice;
export const say = text => { voice ||= add('<div class="u-hide" aria-live="polite"></div>'); voice.textContent = ''; setTimeout(() => { voice.textContent = text; }, 40); };

export const place = (box, by, { side = 'below', align = 'start', wide, gap = 6 } = {}) => {
  const a = by.getBoundingClientRect(), edge = 8, off = 16;
  if (wide) box.style.minWidth = a.width + 'px';
  if (side === 'beside') box.style.maxHeight = innerHeight - 2 * off + 'px';
  const w = box.offsetWidth, h = box.offsetHeight;
  if (side === 'beside' && a.right + 2 * off + w <= innerWidth) { box.style.left = a.right + off + 'px'; box.style.top = Math.max(off, Math.min(a.top, innerHeight - off - h)) + 'px'; return; }
  const under = innerHeight - a.bottom - gap - edge, over = a.top - gap - edge;
  const below = side === 'below' ? h <= under || under >= over : !(h <= over || over >= under);
  const x = align === 'middle' ? a.left + a.width / 2 - w / 2 : align === 'end' ? a.right - w : a.left;
  box.style.maxHeight = Math.max(120, below ? under : over) + 'px';
  box.style.left = Math.max(edge, Math.min(innerWidth - w - edge, x)) + 'px';
  box.style.top = (below ? a.bottom + gap : Math.max(edge, a.top - gap - Math.min(h, Math.max(120, over)))) + 'px';
};
const shown = new Map();
const follow = () => { for (const [box, at] of shown) if (at.by.isConnected && box.isConnected) place(box, at.by, at); else { shown.delete(box); if (box.isConnected) box.hidePopover(); } };
addEventListener('resize', follow);
addEventListener('scroll', follow, { capture: true, passive: true });
document.addEventListener('ui-patched', follow);

let tip, tipFor = null, tipTimer = 0;
const hideTip = () => { clearTimeout(tipTimer); if (!tipFor) return; tipFor.removeAttribute('aria-describedby'); tipFor = null; shown.delete(tip); tip.hidePopover(); };
const showTip = el => {
  if (tipFor === el) return clearTimeout(tipTimer);
  hideTip();
  tip ||= add('<div id="u-tip" class="u-tip" role="tooltip" popover="manual"></div>');
  tip.textContent = el.dataset.tip; tipFor = el;
  if (el.getAttribute('aria-label') !== el.dataset.tip) el.setAttribute('aria-describedby', 'u-tip');
  if (el.closest('dialog')) el.closest('dialog').append(tip); else if (tip.parentNode !== document.body) document.body.append(tip);
  tip.showPopover(); const at = { by: el, side: 'above', align: 'middle' }; place(tip, el, at); shown.set(tip, at);
};
document.addEventListener('pointerover', ev => {
  if (ev.pointerType === 'touch') return;
  if (tip && tip.contains(ev.target)) return clearTimeout(tipTimer);
  const el = reach(ev.target, '[data-tip]'); clearTimeout(tipTimer);
  if (el === tipFor && el) return;
  tipTimer = setTimeout(() => el && el.isConnected ? showTip(el) : hideTip(), el ? 350 : 120);
});
document.addEventListener('focusin', ev => { const el = reach(ev.target, '[data-tip]'); if (el?.matches(':focus-visible')) showTip(el); else if (!el) hideTip(); });
document.addEventListener('pointerdown', ev => { if (!reach(ev.target, '[aria-disabled=true]')) hideTip(); });
document.addEventListener('keydown', ev => { if (ev.key === 'Escape') hideTip(); });
document.addEventListener('ui-patched', () => { if (tipFor && !tipFor.isConnected) hideTip(); });

let sureTimer = 0;
const calm = () => { clearTimeout(sureTimer); document.querySelectorAll('[data-asked]').forEach(b => b.removeAttribute('data-asked')); };
document.addEventListener('click', ev => {
  const b = reach(ev.target, 'button,a,[role=menuitem]');
  if (b && (b.getAttribute('aria-disabled') === 'true' || b.getAttribute('aria-busy') === 'true')) {
    ev.preventDefault(); ev.stopImmediatePropagation();
    if (b.dataset.tip && b.getAttribute('aria-busy') !== 'true') showTip(b);
    return;
  }
  if (!b?.dataset.ask) return calm();
  if ('asked' in b.dataset) return calm();
  ev.preventDefault(); ev.stopImmediatePropagation();
  calm(); b.dataset.asked = ''; say(`${b.dataset.ask}. ${b.textContent.trim().replace(b.dataset.ask, '')}`); sureTimer = setTimeout(calm, 5000);
}, true);
document.addEventListener('focusout', ev => { if (reach(ev.target, '[data-asked]')) calm(); });

export const work = async (b, fn) => {
  if (b?.getAttribute('aria-busy') === 'true') return;
  b?.setAttribute('aria-busy', 'true');
  try { return await fn(); } finally { b?.removeAttribute('aria-busy'); }
};

let shelf;
export const toast = (text, { label, run, tone, keep } = {}) => {
  shelf ||= add('<div class="u-toasts" role="status"></div>');
  const t = document.createElement('div'); t.className = 'u-toast' + (tone ? ' u-t-' + tone : '');
  t.innerHTML = html`${tone ? icon(tone) : ''}<span>${text}</span>${label ? button({ label, data: { run: '' }, small: true }) : ''}${button({ label: 'Dismiss', icon: 'x', only: true, kind: 'quiet', small: true, data: { close: '' } })}`;
  let timer = 0;
  const gone = () => { clearTimeout(timer); const had = t.contains(document.activeElement); t.remove(); if (had) (document.querySelector('main') || document.body).focus?.(); };
  const start = () => { clearTimeout(timer); if (!label && !keep && tone !== 'bad') timer = setTimeout(gone, Math.max(5000, text.length * 90)); };
  t.addEventListener('click', ev => { if (reach(ev.target, '[data-run]')) { gone(); run?.(); } else if (reach(ev.target, '[data-close]')) gone(); });
  for (const e of ['pointerenter', 'focusin']) t.addEventListener(e, () => clearTimeout(timer));
  for (const e of ['pointerleave', 'focusout']) t.addEventListener(e, start);
  shelf.append(t); while (shelf.children.length > 3) shelf.firstChild.remove();
  start();
  return gone;
};

export const ask = ({ title, body, yes = 'Continue', no = 'Cancel', tone }) => new Promise(done => {
  const d = add(html`<dialog class="u-dialog" aria-labelledby="u-ask"><h2 id="u-ask">${title}</h2>${body ? html`<div>${body}</div>` : ''}<div class="u-row u-right">${button({ label: no, data: { no: '' }, attrs: { autofocus: true } })}${button({ label: yes, kind: tone === 'bad' ? 'danger' : 'main', data: { yes: '' } })}</div></dialog>`);
  let ok = false;
  d.addEventListener('click', ev => {
    if (reach(ev.target, '[data-yes]')) ok = true; else if (!reach(ev.target, '[data-no]')) {
      const r = d.getBoundingClientRect();
      if (ev.target !== d || !ev.detail || ev.clientX >= r.left && ev.clientX <= r.right && ev.clientY >= r.top && ev.clientY <= r.bottom) return;
    }
    d.close();
  });
  d.addEventListener('close', () => { d.remove(); done(ok); });
  d.showModal();
});

document.addEventListener('beforetoggle', ev => {
  const box = ev.target; if (!box.matches?.('.u-menu,.u-panel')) return;
  const by = ev.source || document.querySelector(`[popovertarget="${CSS.escape(box.id)}"]`);
  if (ev.newState === 'closed') { shown.delete(box); by?.setAttribute('aria-expanded', 'false'); return; }
  if (!by) return;
  hideTip(); by.setAttribute('aria-expanded', 'true');
  const at = { by, side: box.dataset.side, align: by.getBoundingClientRect().left > innerWidth / 2 ? 'end' : 'start' };
  shown.set(box, at); requestAnimationFrame(() => { if (!shown.has(box)) return; place(box, by, at); if (box.matches('.u-menu')) box.querySelector('.u-item')?.focus(); });
}, true);
const drawn = () => { const by = document.querySelector('[data-drawer][aria-expanded=true]'); return by && by.getClientRects().length ? by : null; };
export const drawer = open => {
  const by = open ? open : document.querySelector('[data-drawer][aria-expanded=true]'), box = by && document.getElementById(by.dataset.drawer); if (!box) return;
  box.classList.toggle('u-open', !!open); by.setAttribute('aria-expanded', !!open);
  if (open) box.querySelector('a,button')?.focus();
};
document.addEventListener('click', ev => {
  const by = drawn(), box = by && document.getElementById(by.dataset.drawer), to = reach(ev.target, '[data-drawer]');
  if (by && !box.contains(ev.target) && !reach(ev.target, 'dialog,.u-toasts')) { ev.preventDefault(); ev.stopImmediatePropagation(); drawer(); by.focus(); }
  else if (to) drawer(to);
  else if (by && reach(ev.target, 'a[href]')) drawer();
}, true);
document.addEventListener('keydown', ev => { const by = drawn(); if (by && ev.key === 'Escape' && !reach(ev.target, 'dialog') && !document.querySelector('.u-pop:popover-open')) { drawer(); by.focus(); } });
document.addEventListener('focusin', ev => { const by = drawn(); if (by && ev.target !== by && !document.getElementById(by.dataset.drawer).contains(ev.target) && !reach(ev.target, 'dialog,.u-toasts')) drawer(); });
document.addEventListener('click', ev => { const t = reach(ev.target, '[data-skip]'); if (t) { ev.preventDefault(); document.getElementById(t.dataset.skip).focus(); } });

let letters = '', letterTimer = 0;
document.addEventListener('keydown', ev => {
  const box = reach(ev.target, '.u-menu'); if (!box) return;
  const items = [...box.querySelectorAll('.u-item')], i = items.indexOf(document.activeElement), n = items.length;
  const to = { ArrowDown: (i + 1) % n, ArrowUp: (i - 1 + n) % n, Home: 0, End: n - 1 }[ev.key];
  if (to != null) { ev.preventDefault(); items[to].focus(); }
  else if (ev.key === 'Tab') box.hidePopover();
  else if (ev.key.length === 1 && ev.key !== ' ' && !ev.ctrlKey && !ev.metaKey) {
    clearTimeout(letterTimer); letterTimer = setTimeout(() => { letters = ''; }, 600); letters += ev.key.toLowerCase();
    const from = letters.length > 1 ? Math.max(0, i) : i + 1;
    [...items.slice(from), ...items.slice(0, from)].find(x => x.textContent.trim().toLowerCase().startsWith(letters))?.focus();
  }
});
document.addEventListener('keydown', ev => {
  const by = reach(ev.target, '[aria-haspopup=menu]');
  if (by && only(ev, 'ArrowDown', 'ArrowUp') && by.getAttribute('aria-expanded') !== 'true') { ev.preventDefault(); by.click(); }
});
document.addEventListener('click', ev => { reach(ev.target, '.u-panel a[href]')?.closest('.u-panel').hidePopover(); const x = reach(ev.target, '.u-menu .u-item'); if (x && x.getAttribute('aria-disabled') !== 'true') x.closest('.u-menu').hidePopover(); });

const parts = c => ({ store: c.querySelector('[data-value]'), field: c.querySelector('[role=combobox]'), list: c.querySelector('[role=listbox]'), options: [...c.querySelectorAll('[role=option]')], many: c.hasAttribute('data-many'), free: c.hasAttribute('data-free') });
const listOf = p => { try { return JSON.parse(p.store.value || '[]'); } catch { return []; } };
const nameOf = (p, v) => p.options.find(o => o.dataset.v === v)?.dataset.t ?? v;
const isOpen = p => p.field.getAttribute('aria-expanded') === 'true';
const point = (p, o) => {
  p.options.forEach(x => x.classList.toggle('u-at', x === o));
  if (o) { p.field.setAttribute('aria-activedescendant', o.id); o.scrollIntoView({ block: 'nearest' }); } else p.field.removeAttribute('aria-activedescendant');
};
const visible = p => p.options.filter(o => !o.hidden && o.getAttribute('aria-disabled') !== 'true');
const filter = (p, q) => {
  const words = q.toLowerCase().split(/\s+/).filter(Boolean); let any = false, group = null, some = false;
  for (const x of p.list.children) {
    if (x.dataset.g != null) { if (group) group.hidden = !some; group = x; some = false; }
    else if (x.dataset.v != null) { const t = (x.textContent + ' ' + x.dataset.v).toLowerCase(); x.hidden = !words.every(w => t.includes(w)); if (!x.hidden) any = some = true; }
    else x.hidden = any || p.free;
  }
  if (group) group.hidden = !some;
  p.list.classList.toggle('u-gone', p.free && !any);
};
const openCombo = (p, q = '') => {
  if (!isOpen(p)) { p.field.setAttribute('aria-expanded', 'true'); p.list.showPopover(); }
  filter(p, q); const at = { by: p.field.closest('.u-box'), wide: true, gap: 4 }; place(p.list, at.by, at); shown.set(p.list, at);
  const now = visible(p); point(p, q ? p.free ? null : now[0] : p.many ? null : now.find(o => o.dataset.v === p.store.value));
};
const closeCombo = p => { if (!isOpen(p)) return; p.field.setAttribute('aria-expanded', 'false'); shown.delete(p.list); p.list.hidePopover(); point(p, null); };
const settle = (p, v) => { if (p.store.value === v) return; p.store.value = v; p.options.forEach(o => o.setAttribute('aria-selected', p.many ? listOf(p).includes(o.dataset.v) : o.dataset.v === v)); typed(p.store); };
const setMany = (c, p, l) => { settle(p, JSON.stringify(l)); patch(c.querySelector('.u-picked'), l.map(v => String(picked(v, nameOf(p, v)))).join('')); };
const take = (c, p, v) => {
  if (!p.many) { settle(p, v); p.field.value = nameOf(p, v); closeCombo(p); return; }
  const l = listOf(p), had = l.includes(v);
  p.field.value = ''; setMany(c, p, had ? l.filter(x => x !== v) : [...l, v]); say(nameOf(p, v) + (had ? ' removed' : ' added'));
  if (isOpen(p)) { const at = p.options.find(o => o.dataset.v === v); openCombo(p); point(p, at); }
};
const leave = (c, p) => {
  closeCombo(p); const t = p.field.value.trim();
  const hit = t && p.options.find(o => o.dataset.t.toLowerCase() === t.toLowerCase());
  if (p.many) { if (t && (hit || p.free)) { const v = hit ? hit.dataset.v : t; if (!listOf(p).includes(v)) take(c, p, v); } p.field.value = ''; }
  else if (hit) take(c, p, hit.dataset.v); else if (p.free) settle(p, t); else p.field.value = nameOf(p, p.store.value);
};
document.addEventListener('input', ev => { const c = reach(ev.target, '.u-combo'); if (!c || ev.target.getAttribute('role') !== 'combobox') return; const p = parts(c); openCombo(p, ev.target.value); if (p.free && !p.many) settle(p, p.options.find(o => o.dataset.t === ev.target.value)?.dataset.v ?? ev.target.value); });
document.addEventListener('pointerdown', ev => { if (reach(ev.target, '.u-list') && !reach(ev.target, 'dialog.u-finder')) ev.preventDefault(); });
document.addEventListener('mousedown', ev => { if (reach(ev.target, '.u-combo .u-list')) ev.preventDefault(); });
document.addEventListener('click', ev => {
  const c = reach(ev.target, '.u-combo'); if (!c) return;
  const p = parts(c), o = reach(ev.target, '[role=option]'), x = reach(ev.target, '[data-drop]');
  if (o) { if (o.getAttribute('aria-disabled') !== 'true') take(c, p, o.dataset.v); }
  else if (x) { const v = x.dataset.drop; setMany(c, p, listOf(p).filter(y => y !== v)); say(nameOf(p, v) + ' removed'); p.field.focus(); }
  else if (reach(ev.target, '.u-box')) { p.field.focus(); if (isOpen(p)) closeCombo(p); else { p.field.select(); openCombo(p); } }
});
document.addEventListener('focusout', ev => { const c = reach(ev.target, '.u-combo'); if (c && !c.contains(ev.relatedTarget)) leave(c, parts(c)); });
document.addEventListener('keydown', ev => {
  const c = reach(ev.target, '.u-combo'); if (!c || ev.target.getAttribute('role') !== 'combobox' || ev.isComposing) return;
  const p = parts(c), open = isOpen(p), l = visible(p), at = l.findIndex(o => o.classList.contains('u-at'));
  if (only(ev, 'ArrowDown', 'ArrowUp')) {
    ev.preventDefault();
    if (!open) openCombo(p); else if (l.length) point(p, l[at < 0 ? ev.key === 'ArrowDown' ? 0 : l.length - 1 : (at + (ev.key === 'ArrowDown' ? 1 : l.length - 1)) % l.length]);
  } else if (only(ev, 'Enter')) {
    if (open && at >= 0) { ev.preventDefault(); take(c, p, l[at].dataset.v); }
    else if (p.many && p.free && p.field.value.trim()) { ev.preventDefault(); take(c, p, p.field.value.trim()); }
    else if (open) { ev.preventDefault(); leave(c, p); }
  } else if (ev.key === 'Escape' && open) { ev.preventDefault(); ev.stopPropagation(); closeCombo(p); if (p.many) p.field.value = ''; else if (!p.free) p.field.value = nameOf(p, p.store.value); }
  else if (ev.key === 'Backspace' && p.many && !p.field.value && listOf(p).length) { const all = listOf(p), v = all.pop(); setMany(c, p, all); say(nameOf(p, v) + ' removed'); }
});
document.addEventListener('ui-patched', () => { const f = document.querySelector('.u-combo [aria-expanded=true]'); if (f) { const p = parts(f.closest('.u-combo')), was = p.options.find(o => o.id === f.getAttribute('aria-activedescendant')); filter(p, p.many || f.value !== nameOf(p, p.store.value) ? f.value : ''); point(p, was && !was.hidden ? was : null); } });

const orderOf = ol => [...ol.children].map(x => x.dataset.id);
const tidy = ol => [...ol.children].forEach((li, i, all) => li.querySelectorAll('[data-step]').forEach(b => (b.dataset.step < 0 ? i === 0 : i === all.length - 1) ? b.setAttribute('aria-disabled', 'true') : b.removeAttribute('aria-disabled')));
const moved = (li, ol, from) => { const ids = orderOf(ol), to = ids.indexOf(li.dataset.id); tidy(ol); if (to === from) return; say(`${li.dataset.name}, ${to + 1} of ${ids.length}`); send(ol.parentNode, 'ui-order', { ids, from, to }); };
document.addEventListener('click', ev => {
  const box = reach(ev.target, '.u-order'); if (!box) return;
  const ol = box.firstElementChild, li = reach(ev.target, '.u-order>ol>li'), step = reach(ev.target, '[data-step]');
  if (step) { const from = orderOf(ol).indexOf(li.dataset.id), n = +step.dataset.step; ol.insertBefore(li, n < 0 ? li.previousElementSibling : li.nextElementSibling?.nextElementSibling || null); step.focus(); moved(li, ol, from); }
  else if (reach(ev.target, '[data-remove]')) { const index = orderOf(ol).indexOf(li.dataset.id); say(li.dataset.name + ' removed'); send(box, 'ui-remove', { id: li.dataset.id, index }); const next = ol.children[Math.min(index, ol.children.length - 1)]; (next?.querySelector(':scope>.u-tools [data-remove]') || box.querySelector(':scope>.u-row [data-add]'))?.focus(); }
  else if (reach(ev.target, '[data-add]')) { const n = ol.children.length; send(box, 'ui-add', {}); if (ol.children.length > n) ol.lastElementChild.querySelector('input,select,textarea')?.focus(); }
});
document.addEventListener('pointerdown', ev => {
  const grip = reach(ev.target, '.u-grip'); if (!grip || ev.button) return;
  ev.preventDefault();
  const li = grip.closest('li'), ol = li.parentNode, start = [...ol.children], from = start.indexOf(li), stop = new AbortController(), on = (t, f) => document.addEventListener(t, f, { signal: stop.signal, capture: true });
  li.classList.add('u-drag');
  on('pointermove', e => {
    if (!ol.isConnected) return stop.abort();
    const others = [...ol.children].filter(x => x !== li), next = others.find(x => { const r = x.getBoundingClientRect(); return e.clientY < r.top + r.height / 2; }) || null;
    if (li.nextElementSibling !== next) ol.insertBefore(li, next);
  });
  const end = back => { stop.abort(); li.classList.remove('u-drag'); if (back) start.forEach(x => ol.append(x)); moved(li, ol, from); };
  on('pointerup', () => end(false)); on('pointercancel', () => end(true)); on('keydown', e => { if (e.key === 'Escape') { e.stopPropagation(); end(true); } });
});

const showTab = (t, focus) => {
  const box = t.closest('.u-tabs');
  t.parentNode.querySelectorAll('[role=tab]').forEach(x => { const on = x === t; x.setAttribute('aria-selected', on); x.tabIndex = on ? 0 : -1; document.getElementById(x.getAttribute('aria-controls')).hidden = !on; });
  if (focus) t.focus(); t.scrollIntoView({ block: 'nearest', inline: 'nearest' }); send(box, 'ui-tab', { id: t.dataset.tab });
};
document.addEventListener('click', ev => { const t = reach(ev.target, '[role=tab]'); if (t?.closest('.u-tabs')) showTab(t); });
document.addEventListener('keydown', ev => {
  const t = reach(ev.target, '[role=tab]'); if (!t?.closest('.u-tabs')) return;
  const l = [...t.parentNode.querySelectorAll('[role=tab]')], i = l.indexOf(t), to = { ArrowRight: (i + 1) % l.length, ArrowLeft: (i - 1 + l.length) % l.length, Home: 0, End: l.length - 1 }[ev.key];
  if (to != null) { ev.preventDefault(); showTab(l[to], true); }
});

export const copy = async el => {
  const text = el.dataset.text ?? el.value ?? el.textContent;
  try { await navigator.clipboard.writeText(text); toast('Copied.'); }
  catch { if (el.select) el.select(); else getSelection().selectAllChildren(el); toast('Your browser blocked copying. The text is selected, so copy it yourself.', { tone: 'warn' }); }
};
document.addEventListener('click', ev => {
  const b = reach(ev.target, 'button,a'), d = b?.dataset; if (!b) return;
  if (d.copy) copy(document.getElementById(d.copy));
  if (d.peek) { const f = document.getElementById(d.peek), show = f.type === 'password'; f.type = show ? 'text' : 'password'; b.setAttribute('aria-pressed', show); }
  if (d.clear) { const f = document.getElementById(d.clear); f.value = ''; typed(f); f.focus(); }
  if (d.jump) { ev.preventDefault(); const f = document.getElementById(d.jump), box = f?.closest('details'); if (box) box.open = true; const to = f?.matches('fieldset') ? f.querySelector('input') : f; to?.focus(); to?.scrollIntoView({ block: 'center' }); }
  const t = b.closest('.u-table');
  if (t && d.sort) { const th = b.closest('th'); send(t, 'ui-sort', { by: d.sort, dir: th.getAttribute('aria-sort') === 'ascending' ? -1 : 1 }); }
  if (t && d.page) send(t, 'ui-page', { page: +d.page });
});
document.addEventListener('click', ev => {
  const row = reach(ev.target, '.u-table tr[data-go]');
  if (row && !reach(ev.target, 'a,button,input,select,summary,label,.u-pick') && !String(getSelection())) row.querySelector('th a').click();
});
document.addEventListener('change', ev => {
  const t = ev.target, box = reach(t, '.u-table');
  if (box && t.hasAttribute('data-sortby')) { const [by, dir] = t.value.split(' '); send(box, 'ui-sort', { by, dir: +dir }); }
  if (box && (t.hasAttribute('data-all') || t.hasAttribute('data-pick'))) {
    const l = [...box.querySelectorAll('[data-pick]')], all = box.querySelector('[data-all]');
    if (t === all) l.forEach(x => { x.checked = t.checked; });
    const ids = l.filter(x => x.checked).map(x => x.dataset.pick);
    send(box, 'ui-pick', { ids, shown: l.map(x => x.dataset.pick) }); all.indeterminate = ids.length > 0 && ids.length < l.length;
  }
  if (t.type === 'file' && reach(t, '.u-drop')) { const s = t.parentNode.querySelector('[data-name]'), size = n => n < 1024 ? n + ' B' : n < 1048576 ? (n / 1024).toFixed(1) + ' KB' : (n / 1048576).toFixed(1) + ' MB'; s.textContent = [...t.files].map(f => `${f.name}, ${size(f.size)}`).join(' and ') || s.dataset.empty; }
});
for (const [type, on] of [['dragenter', true], ['dragleave', false], ['drop', false]]) document.addEventListener(type, ev => reach(ev.target, '.u-drop')?.classList.toggle('u-over', on));

document.addEventListener('input', ev => { const c = reach(ev.target, '.u-code'); if (c && ev.target.parentNode === c && !c.classList.contains('u-live')) { const p = c.firstElementChild; p.textContent = ev.target.value.split('\n').map((_, i) => i + 1).join('\n'); p.scrollTop = ev.target.scrollTop; } });
document.addEventListener('scroll', ev => { if (ev.target.matches?.('.u-code>textarea')) ev.target.previousElementSibling.scrollTop = ev.target.scrollTop; }, true);
document.addEventListener('keydown', ev => {
  const t = ev.target; if (!t.matches?.('.u-code>textarea') || ev.isComposing || !only(ev, 'Enter')) return;
  ev.preventDefault(); const line = t.value.slice(0, t.selectionStart).split('\n').pop();
  t.setRangeText('\n' + line.match(/^ */)[0] + (line.endsWith(':') ? '  ' : ''), t.selectionStart, t.selectionEnd, 'end'); t.dispatchEvent(new Event('input', { bubbles: true }));
});

export const finder = ({ label, items, none = 'Nothing matches' }) => {
  if (document.querySelector('dialog.u-finder')) return;
  const d = add(html`<dialog class="u-dialog u-finder" aria-label="${label}"><div class="u-box u-search">${icon('look')}<input type="text" role="combobox" aria-expanded="true" aria-controls="u-found" aria-autocomplete="list" aria-label="${label}" placeholder="${label}" autocomplete="off">${button({ label: 'Close', icon: 'x', only: true, kind: 'quiet', data: { shut: '' } })}</div><ul id="u-found" role="listbox" aria-label="Results"></ul><p class="u-soft" role="status"></p></dialog>`);
  const field = d.querySelector('input'), box = d.querySelector('ul'), told = d.querySelector('p'); let hits = [], at = 0;
  const draw = () => {
    box.innerHTML = hits.map((x, i) => String(html`<li role="option" class="u-item${i === at ? ' u-at' : ''}" id="u-f${i}" aria-selected="${String(i === at)}">${x.icon ? icon(x.icon) : ''}<span class="u-any">${x.label}</span><small>${x.note}</small></li>`)).join('');
    hits.length ? field.setAttribute('aria-activedescendant', 'u-f' + at) : field.removeAttribute('aria-activedescendant'); box.children[at]?.scrollIntoView({ block: 'nearest' });
    told.textContent = hits.length ? `${hits.length} ${hits.length === 1 ? 'result' : 'results'}` : none; told.classList.toggle('u-hide', hits.length > 0);
  };
  const look = () => { const words = field.value.toLowerCase().split(/\s+/).filter(Boolean); hits = items.filter(x => { const t = `${x.label} ${x.note || ''} ${x.words || ''}`.toLowerCase(); return words.every(w => t.includes(w)); }).slice(0, 50); at = 0; draw(); };
  const go = x => { d.close(); if (!x) return; if (x.run) x.run(); else location.hash = x.to; };
  field.addEventListener('input', look);
  d.addEventListener('keydown', ev => {
    if (hits.length && only(ev, 'ArrowDown', 'ArrowUp')) { ev.preventDefault(); at = (at + (ev.key === 'ArrowDown' ? 1 : hits.length - 1)) % hits.length; draw(); }
    if (only(ev, 'Enter') && ev.target === field && hits[at]) { ev.preventDefault(); go(hits[at]); }
  });
  d.addEventListener('click', ev => { const o = reach(ev.target, '[role=option]'); if (o) go(hits[[...box.children].indexOf(o)]); else if (reach(ev.target, '[data-shut]') || ev.target === d) d.close(); });
  d.addEventListener('close', () => d.remove());
  d.showModal(); field.focus(); look();
};
