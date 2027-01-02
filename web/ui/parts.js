import { html, raw, attrs } from './html.js';
import { ICONS } from './icons.js';

const TONES = { ok: 'ok', good: 'good', warn: 'warn', bad: 'bad', wait: 'wait', off: 'off' };
const cls = (...l) => l.filter(Boolean).join(' ');
const data = o => Object.fromEntries(Object.entries(o || {}).map(([k, v]) => ['data-' + k, v]));
const pair = o => typeof o === 'object' ? o : { value: o, label: o };
const string = v => String(v ?? '');
const plural = (n, one, more) => `${n.toLocaleString()} ${n === 1 ? one : more || one + 's'}`;

export const icon = (name, size) => raw(`<svg class="u-i${size ? ' u-i-' + size : ''}${name === 'x' ? ' u-x' : ''}" viewBox="0 0 24 24" aria-hidden="true">${ICONS[name] || ''}</svg>`);
export const hidden = text => html`<span class="u-hide">${text}</span>`;
export const count = (n, of) => html`<span class="u-count${n ? '' : ' u-zero'}">${n}${of ? hidden(' ' + of) : ''}</span>`;
export const key = (...keys) => html`<span class="u-keys">${keys.map(k => html`<kbd>${k}</kbd>`)}</span>`;

export const button = ({ label, icon: i, end, kind = 'plain', only, to, href = to && '#' + to, act, data: d, off, busy, sure, pressed, type = 'button', small, id, tip, menu, panel: opens, drawer, count: n, keys, dot, attrs: more }) => {
  const why = typeof off === 'string' ? off : '', shown = sure && !only;
  const face = html`${i ? icon(i) : ''}${only ? '' : shown ? html`<span class="u-swap"><span>${label}</span><span aria-hidden="true">${sure}</span></span>` : html`<span>${label}</span>`}${n == null ? '' : count(n)}${keys ? key(...keys) : ''}${end ? icon(end) : ''}<i class="u-spin" aria-hidden="true"></i>`;
  const pops = menu || opens, moves = pops || drawer;
  const all = {
    id, class: cls('u-btn', 'u-' + kind, only && 'u-only', small && 'u-small', dot && 'u-dot'), 'aria-label': only ? label : null, 'data-tip': why || tip || (only ? label : null), 'data-live': cls('aria-describedby', busy == null && 'aria-busy', sure && 'data-asked', moves && 'aria-expanded'),
    'data-a': off ? null : act, ...data(d), 'data-ask': sure, 'aria-disabled': off ? true : null, 'aria-busy': busy ? true : null, 'aria-pressed': pressed, popovertarget: pops, 'aria-haspopup': menu ? 'menu' : opens ? 'dialog' : null, 'aria-expanded': moves ? false : null, 'aria-controls': drawer, 'data-drawer': drawer, ...more,
  };
  return href && !off ? html`<a${attrs({ ...all, href })}>${face}</a>` : html`<button${attrs({ type, ...all })}>${face}</button>`;
};
export const buttons = (...list) => html`<div class="u-row">${list}</div>`;

const choicesIn = ({ id, label, items: list, side }) => html`<div id="${id}" class="u-pop u-menu" popover role="menu" aria-label="${label}" data-live="style"${attrs({ 'data-side': side })}>${list.map(x => x === '-' ? html`<hr role="separator">` : html`<${raw(x.to && !x.off ? 'a' : 'button')}${attrs({ role: 'menuitem', tabindex: -1, class: cls('u-item', x.tone === 'bad' && 'u-bad'), href: x.to && !x.off ? '#' + x.to : null, type: x.to && !x.off ? null : 'button', 'data-a': x.off ? null : x.act, ...data(x.data), 'aria-disabled': x.off ? true : null })}>${x.icon ? icon(x.icon) : ''}<span>${x.label}${typeof x.off === 'string' ? html`<small>${x.off}</small>` : ''}</span></${raw(x.to && !x.off ? 'a' : 'button')}>`)}</div>`;
export const menu = ({ id, label = 'More', items: list, side, icon: i = 'dots', kind = 'quiet', small, showLabel }) => html`${button({ id: id + '-b', label, icon: i, end: showLabel ? 'drop' : null, only: !showLabel, kind, small, menu: id })}${choicesIn({ id, label, items: list, side })}`;
export const account = ({ id, name, note, items: list, side = 'beside' }) => html`<button type="button" id="${id}-b" class="u-btn u-quiet u-account" popovertarget="${id}" aria-haspopup="menu" aria-expanded="false" data-live="aria-expanded"><span class="u-face" aria-hidden="true">${name.split(/\s+/).map(w => [...w][0] || '').slice(0, 2).join('').toUpperCase()}</span><span>${hidden('Account: ')}<b>${name}</b><small>${note}</small></span>${icon('more')}</button>${choicesIn({ id, label: 'Account', items: list, side })}`;

export const panel = ({ id, label, title, body, side, wide }) => html`<div id="${id}" class="u-pop u-panel${wide ? ' u-wide' : ''}" popover role="dialog" aria-label="${title || label}" data-live="style"${attrs({ 'data-side': side })}>${title ? html`<div class="u-between"><h2>${title}</h2>${button({ label: 'Close', icon: 'x', only: true, kind: 'quiet', small: true, attrs: { popovertarget: id, popovertargetaction: 'hide', 'data-tip': null } })}</div>` : ''}${body}</div>`;
export const notices = ({ items: list, none = 'Nothing needs fixing.' }) => list.length ? html`<ul class="u-notices">${list.map(x => {
  const face = html`${icon(x.icon || x.tone || 'edit')}<div><b>${x.title}</b>${x.body ? html`<span>${x.body}</span>` : ''}</div>${x.to ? icon('chev') : ''}`;
  return html`<li${attrs({ 'data-key': x.id, class: x.tone ? 'u-t-' + x.tone : null })}>${x.to ? html`<a href="#${x.to}">${face}</a>` : html`<div>${face}</div>`}</li>`;
})}</ul>` : html`<p>${none}</p>`;

const described = ({ id, hint, error }) => ({ 'aria-describedby': [hint && id + '-h', error && id + '-e'].filter(Boolean).join(' ') || null, 'aria-invalid': error ? true : null });
const TEXT = { autocomplete: 'off', autocapitalize: 'none', spellcheck: 'false' };
const wrong = (id, error) => error ? html`<p class="u-error" id="${id}-e">${error}</p>` : '';
const labelOf = o => html`<label for="${o.id}"${attrs({ class: o.bare ? 'u-hide' : null })}>${o.label}${o.optional ? html` <span class="u-soft">(optional)</span>` : ''}</label>`;
const around = (o, control) => html`<div class="u-field">${!o.label ? '' : o.end ? html`<div class="u-between">${labelOf(o)}${o.end}</div>` : labelOf(o)}${control}${o.hint ? html`<p class="u-hint" id="${o.id}-h">${o.hint}</p>` : ''}${wrong(o.id, o.error)}</div>`;
const control = o => ({ id: o.id, 'data-f': o.name, ...data(o.data), ...described(o), 'aria-required': o.required ? true : null, 'aria-label': o.label ? null : o.aria, ...o.attrs });

const beside = (box, end) => end ? html`<div class="u-beside">${box}${end}</div>` : box;
export const text = o => around(o, beside(html`<div class="u-box${o.mono ? ' u-mono' : ''}${o.short ? ' u-short' : ''}">${o.before ? html`<span class="u-unit">${o.before}</span>` : ''}<input${attrs({ type: o.type || 'text', value: string(o.value), placeholder: o.placeholder, inputmode: o.number ? 'numeric' : o.mode, readonly: !!o.fixed, ...TEXT, ...control(o) })}>${o.unit ? html`<span class="u-unit">${o.unit}</span>` : ''}</div>`, o.copy ? button({ label: 'Copy', icon: 'copy', data: { copy: o.id } }) : ''));
export const secret = o => around(o, beside(html`<div class="u-box"><input${attrs({ type: 'password', value: string(o.value), placeholder: o.saved ? 'Saved. Type to replace it.' : o.placeholder, 'data-live': 'type', ...TEXT, ...control(o) })}></div>`, button({ label: 'Show', pressed: false, data: { peek: o.id }, attrs: { 'aria-label': 'Show ' + (o.label || o.aria || '').toLowerCase(), 'data-live': 'aria-describedby aria-pressed' } })));
export const search = o => around({ ...o, bare: true }, html`<div class="u-box u-search"><input${attrs({ type: 'search', value: string(o.value), placeholder: o.placeholder || o.label, ...TEXT, ...control(o) })}>${button({ label: 'Clear search', icon: 'x', only: true, kind: 'quiet', data: { clear: o.id } })}</div>`);
export const area = o => around(o, html`<textarea${attrs({ class: cls('u-area', o.mono && 'u-mono'), rows: o.rows || 4, placeholder: o.placeholder, ...TEXT, ...control(o) })}>
${string(o.value)}</textarea>`);
export const select = o => around(o, html`<div class="u-box u-select${o.short ? ' u-short' : ''}"><select${attrs(control(o))}>${o.placeholder ? html`<option value="">${o.placeholder}</option>` : ''}${o.options.map(pair).map(x => html`<option${attrs({ value: x.value, selected: string(x.value) === string(o.value), disabled: !!x.off })}>${x.label}</option>`)}</select>${icon('drop', 's')}</div>`);

const optionRow = (id, x, on, many) => html`<li${attrs({ role: 'option', id, class: 'u-item', 'data-v': x.value, 'data-t': x.label, 'aria-selected': on, 'aria-disabled': x.off ? true : null })}>${many ? html`<span class="u-tick">${icon('tick', 's')}</span>` : ''}<span>${x.label}${x.note ? html`<small>${x.note}</small>` : ''}</span></li>`;
export const picked = (value, label) => html`<li data-key="p-${value}"><span>${label}</span><button type="button" data-drop="${value}" aria-label="Remove ${label}">${icon('x', 's')}</button></li>`;
export const combo = o => {
  const options = o.options.map(pair), many = !!o.many, on = many ? (o.value || []).map(string) : [string(o.value)];
  const named = v => options.find(x => string(x.value) === v)?.label ?? v, groups = [...new Set(options.map(x => x.group || ''))];
  let n = 0;
  return around(o, html`<div class="u-combo"${attrs({ 'data-many': many, 'data-free': !!o.free })}>
<input type="hidden" data-value${attrs({ 'data-f': o.name, ...data(o.data), value: many ? JSON.stringify(on) : on[0] })}>
${many ? html`<ul class="u-picked" aria-label="Chosen"${attrs({ hidden: !!o.quiet })}>${on.map(v => picked(v, named(v)))}</ul>` : ''}
<div class="u-box"><input${attrs({ type: 'text', role: 'combobox', 'aria-expanded': false, 'aria-controls': o.id + '-l', 'aria-autocomplete': 'list', 'data-live': 'aria-expanded aria-activedescendant', value: many ? '' : named(on[0]), placeholder: o.placeholder, ...TEXT, ...control({ ...o, name: null, data: null }) })}><span class="u-unit">${icon('drop', 's')}</span></div>
<ul class="u-pop u-list" id="${o.id}-l" popover="manual" role="listbox"${attrs({ 'aria-label': o.label || o.aria, 'aria-multiselectable': many ? true : null })} data-live="style">${groups.map(g => html`${g ? html`<li class="u-group" role="presentation" data-g="${g}">${g}</li>` : ''}${options.filter(x => (x.group || '') === g).map(x => optionRow(`${o.id}-o${n++}`, x, on.includes(string(x.value)), many))}`)}<li class="u-none" role="presentation" hidden>${o.none || 'Nothing matches'}</li></ul></div>`);
};

export const check = o => html`<div class="u-field"><label class="u-check"><input${attrs({ type: 'checkbox', checked: !!o.on, value: o.value, disabled: !!o.off, ...control(o), 'aria-label': null })}><span>${o.label}${o.note ? html`<small>${o.note}</small>` : ''}</span></label>${wrong(o.id, o.error)}</div>`;
export const toggle = o => html`<label class="u-check u-toggle"><input${attrs({ type: 'checkbox', role: 'switch', checked: !!o.on, disabled: !!o.off, ...control(o), 'aria-label': null })}><span>${o.label}${o.note ? html`<small>${o.note}</small>` : ''}</span></label>`;
const set = (o, body, more = '') => html`<fieldset class="u-set ${more}" id="${o.id}"${attrs(described(o))}><legend class="${o.bare ? 'u-hide' : ''}">${o.label}</legend>${body}${o.hint ? html`<p class="u-hint" id="${o.id}-h">${o.hint}</p>` : ''}${wrong(o.id, o.error)}</fieldset>`;
export const choices = o => {
  const many = !!o.many, on = [].concat(o.value ?? []).map(string);
  return set(o, html`<div class="u-choices${o.inline ? ' u-inline' : ''}${o.columns ? ' u-columns' : ''}">${o.options.map(pair).map((x, i) => html`<label class="u-check"><input${attrs({ type: many ? 'checkbox' : 'radio', name: many ? null : o.name || o.id, id: `${o.id}-${i}`, 'data-f': o.name, value: x.value, checked: on.includes(string(x.value)), disabled: !!x.off, ...data(o.data) })}><span>${x.label}${x.note ? html`<small>${x.note}</small>` : ''}</span></label>`)}</div>`);
};
const tone = x => x.tone ? 'u-t-' + x.tone : '';
const tally = n => n == null ? '' : html` <small>${n.toLocaleString()}</small>`;
export const segments = o => set({ ...o, bare: o.bare !== false }, html`<div class="${cls('u-segments', o.filter && 'u-filter')}">${o.options.map(pair).map((x, i) => html`<label${attrs({ class: tone(x) })}><input${attrs({ type: 'radio', name: o.name || o.id, id: `${o.id}-${i}`, 'data-f': o.name, value: x.value, checked: string(x.value) === string(o.value), disabled: !!x.off, 'aria-label': x.long, ...data(o.data) })}><span>${x.icon ? icon(x.icon, 's') : ''}${x.label}${tally(x.count)}</span></label>`)}</div>`);
export const filter = ({ all = 'All', options, value = '', ...o }) => segments({ ...o, value, filter: true, options: [{ value: '', label: all }, ...options] });
export const chips = o => {
  const on = [].concat(o.value ?? []).map(string);
  return set({ ...o, bare: o.bare !== false }, html`<div class="u-chips">${o.options.map(pair).map((x, i) => html`<label class="${cls('u-chip', tone(x))}"><input${attrs({ type: o.one ? 'radio' : 'checkbox', name: o.one ? o.name || o.id : null, id: `${o.id}-${i}`, 'data-f': o.name, value: x.value, checked: on.includes(string(x.value)), disabled: !!x.off, ...data(o.data) })}><span>${x.label}${x.note ? html` <small>${x.note}</small>` : ''}${tally(x.count)}</span></label>`)}</div>`);
};
export const kinds = o => set({ ...o, bare: !!o.bare }, html`<div class="u-kinds">${o.options.map((x, i) => html`<label><input${attrs({ type: 'radio', name: o.name || o.id, id: `${o.id}-${i}`, 'data-f': o.name, value: x.value, checked: string(x.value) === string(o.value), ...data(o.data) })}>${icon(x.icon)}<span>${x.label}</span></label>`)}</div>`);
export const file = o => html`<div class="u-field"><label class="u-drop"><input${attrs({ type: 'file', accept: o.accept, multiple: !!o.many, ...control(o) })}>${icon('upload')}<span><b>${o.label}</b><small data-name data-empty="${o.placeholder || (o.accept || '').replaceAll(',', ', ') || 'Choose a file or drop it here'}" data-keep>${o.placeholder || (o.accept || '').replaceAll(',', ', ') || 'Choose a file or drop it here'}</small></span></label>${o.hint ? html`<p class="u-hint" id="${o.id}-h">${o.hint}</p>` : ''}${wrong(o.id, o.error)}</div>`;
export const code = o => around({ ...o, end: html`<span class="u-hint u-leave">Ctrl+M, then Tab to leave</span>` }, html`<div class="u-code" data-live="class" data-lang="${o.lang || 'yaml'}"${attrs({ style: o.lines ? `--lines:${o.lines}` : null })}><pre aria-hidden="true">${string(o.value).split('\n').map((_, i) => i + 1).join('\n')}</pre><textarea${attrs({ wrap: 'off', 'data-live': 'tabindex aria-hidden', ...TEXT, ...control(o) })}>
${string(o.value)}</textarea></div>`);

export const list = ({ id, label, items, add, tall, move = true, least = 0 }) => html`<div class="${cls('u-order', tall && 'u-tall', !move && 'u-loose')}" id="${id}"><ol aria-label="${label}">${items.map((x, i) => html`<li data-key="${id}-${x.id}" data-id="${x.id}" data-name="${x.name || x.label}"><div class="${cls('u-grow', move && !x.body && 'u-grip')}">${x.body || html`<b>${x.label}</b>${x.note ? html` <span class="u-soft">${x.note}</span>` : ''}`}</div><div class="u-tools">${move ? html`${button({ label: `Move ${x.name || x.label} up`, icon: 'up', only: true, off: i === 0, data: { step: -1 } })}${button({ label: `Move ${x.name || x.label} down`, icon: 'down', only: true, off: i === items.length - 1, data: { step: 1 } })}` : ''}${button({ label: `Remove ${x.name || x.label}`, icon: 'x', only: true, off: items.length <= least ? 'At least one is needed' : false, data: { remove: '' } })}</div></li>`)}</ol>${add ? html`<div class="u-row">${button({ label: add, icon: 'plus', small: true, data: { add: '' } })}</div>` : ''}</div>`;
export const form = ({ id, body, wide }) => html`<form id="${id}" class="u-form${wide ? ' u-wide' : ''}" novalidate>${body}</form>`;
export const split = ({ main, side, label }) => html`<div class="u-split"><div>${main}</div><aside aria-label="${label}">${side}</aside></div>`;
export const page = body => html`<div class="u-page">${body}</div>`;
export const section = ({ title, end, body, tight }) => html`<section class="u-section${tight ? ' u-tight' : ''}"><div class="u-bar"><h2>${title}</h2>${end || ''}</div>${body}</section>`;
export const saveBar = ({ save = 'Save', cancel = 'Cancel', to, remove, sure = 'Confirm', note, busy }) => html`<div class="u-save">${button({ label: save, kind: 'main', type: 'submit', busy })}${button({ label: cancel, to, act: to ? null : 'cancel' })}${remove ? button({ label: remove, sure, kind: 'danger', act: 'del' }) : ''}${note ? html`<span class="u-soft">${note}</span>` : ''}</div>`;
export const problems = ({ title, items = [] }) => html`<div class="u-note u-t-bad" id="errs" tabindex="-1" role="alert">${icon('bad')}<div><b>${title}</b>${items.length ? html`<ul>${items.map(x => html`<li>${x.field ? html`<a href="#${x.field}" data-jump="${x.field}">${x.text}</a>` : x.text}</li>`)}</ul>` : ''}</div></div>`;

export const status = (tone, label) => { const t = TONES[tone] || 'off'; return html`<span class="u-status u-t-${t}">${icon(t === 'good' ? 'ok' : t)}<span>${label}</span></span>`; };
export const tag = (label, { icon: i, tone } = {}) => html`<span class="u-tag${tone ? ' u-t-' + tone : ''}">${i ? icon(i, 's') : ''}${label}</span>`;
export const note = ({ tone: t = '', title, body, act }) => html`<div class="u-note${t ? ' u-t-' + t : ''}"${attrs({ role: t === 'bad' ? 'alert' : null })}>${t ? icon(t === 'key' ? 'ok' : t) : ''}<div>${title ? html`<b>${title}</b>` : ''}${body ? html`<div>${body}</div>` : ''}${act || ''}</div></div>`;
export const empty = ({ title, body, act }) => html`<div class="u-empty"><p>${title}</p>${body ? html`<p>${body}</p>` : ''}${act || ''}</div>`;
export const loading = ({ label = 'Loading', rows = 3 } = {}) => html`<div class="u-loading" role="status">${hidden(label)}${Array.from({ length: rows }, () => html`<i aria-hidden="true"></i>`)}</div>`;
export const progress = ({ label, value, max = 100, text: t }) => html`<div class="u-progress"><div class="u-between"><span id="p-${label}">${label}</span><span class="u-num">${t ?? (value == null ? '' : Math.round(value / max * 100) + '%')}</span></div><progress aria-label="${label}"${attrs({ value, max })}></progress></div>`;
export const meter = ({ label, value, max = 100, tone }) => html`<span class="u-meter${tone ? ' u-t-' + tone : ''}" role="img" aria-label="${label}"><i style="width:${Math.max(2, Math.min(100, value / max * 100))}%"></i></span>`;

const sorter = (id, c, sort) => {
  const on = sort?.by === c.id;
  return html`<button type="button" id="${id}-s-${c.id}" data-sort="${c.id}"${attrs({ 'data-first': c.sort === -1 ? -1 : null })}>${c.label}${on ? icon(sort.dir < 0 ? 'down' : 'up', 's') : ''}</button>`;
};
export const pager = ({ id, page = 1, pages, total, size, of = 'row' }) => html`<div class="u-pager" data-for="${id}"><span class="u-soft">${total ? html`${((page - 1) * size + 1).toLocaleString()} to ${Math.min(total, page * size).toLocaleString()} of ${plural(total, of)}` : ''}</span><span class="u-row">${button({ label: 'Previous page', icon: 'back', only: true, off: page <= 1, data: { page: page - 1 } })}<span class="u-num">${page} / ${pages}</span>${button({ label: 'Next page', icon: 'chev', only: true, off: page >= pages, data: { page: page + 1 } })}</span></div>`;
export const table = ({ id, label, columns, rows, sort, pick, chosen = [], bulk, page, empty: none, busy, of = 'row' }) => {
  if (busy) return loading({ rows: 5 });
  if (!rows.length) return none || empty({ title: 'Nothing here yet' });
  const all = rows.every(r => chosen.includes(r.id));
  return html`<div class="u-table" id="${id}"><table role="table"><caption class="u-hide">${label}</caption><thead role="rowgroup"><tr role="row">${pick ? html`<th role="columnheader" scope="col" class="u-pick"><input type="checkbox" aria-label="Choose every ${of} shown" data-all${attrs({ checked: all })}></th>` : ''}${columns.map(c => html`<th role="columnheader" scope="col"${attrs({ class: cls(c.num && 'u-r', c.act && 'u-act', c.wide && 'u-far'), style: c.width && `width:${c.width}`, 'aria-sort': c.sort && sort?.by === c.id ? sort.dir > 0 ? 'ascending' : 'descending' : null })}>${c.act ? hidden(c.label) : c.sort ? sorter(id, c, sort) : c.label}</th>`)}</tr></thead>
<tbody role="rowgroup">${rows.map(r => html`<tr role="row"${attrs({ 'data-key': `${id}-${r.id}`, 'data-id': r.id, 'data-go': r.to, class: cls(r.tone && 'u-t-' + r.tone, chosen.includes(r.id) && 'u-chosen') })}>${pick ? html`<td role="cell" class="u-pick"><input type="checkbox" aria-label="Choose ${r.name || r.id}" data-pick="${r.id}"${attrs({ checked: chosen.includes(r.id) })}></td>` : ''}${columns.map((c, i) => i ? html`<td role="cell"${attrs({ class: cls(c.num && 'u-r', c.act && 'u-act', c.mono && 'u-mono', c.wide && 'u-far'), 'data-l': c.act ? null : c.label, 'data-phone': c.phone })}>${r.cells[i]}</td>` : html`<th role="rowheader" scope="row">${r.to ? html`<a href="#${r.to}">${r.cells[i]}</a>` : r.cells[i]}${r.after ? html` ${r.after}` : ''}${r.under ? html`<small class="u-under">${r.under}</small>` : ''}</th>`)}</tr>`)}</tbody></table>
${pick || page ? html`<div class="u-foot"><div class="u-bulk"${attrs({ 'data-on': chosen.length > 0 })}><span class="u-num" role="status">${chosen.length ? `${chosen.length} chosen` : ''}</span>${chosen.length ? bulk : ''}</div>${page ? pager({ id, ...page, of }) : ''}</div>` : ''}</div>`;
};
export const slice = (rows, { q = '', text: t, sort, value, first, page = 1, size = 25 }) => {
  const words = q.toLowerCase().split(/\s+/).filter(Boolean);
  const found = rows.filter(r => { const s = words.length ? t(r).toLowerCase() : ''; return words.every(w => s.includes(w)); });
  const order = (a, b) => { const x = value(a, sort.by), y = value(b, sort.by); return (typeof x === 'string' ? x.localeCompare(y, undefined, { numeric: true }) : x - y) * sort.dir; };
  if (sort || first) found.sort((a, b) => (first ? first(b) - first(a) : 0) || (sort ? order(a, b) : 0));
  const pages = Math.max(1, Math.ceil(found.length / size)), at = Math.min(Math.max(1, page), pages);
  return { rows: found.slice((at - 1) * size, at * size), page: { page: at, pages, size, total: found.length } };
};

export const facts = items => html`<dl class="u-facts">${items.map(([k, v]) => html`<div><dt>${k}</dt><dd>${v}</dd></div>`)}</dl>`;
export const stats = (items, { flat } = {}) => html`<div class="u-stats${flat ? ' u-flat' : ''}">${items.map(x => {
  const body = html`<span>${x.label}</span><b>${x.value}${x.unit ? html` <small>${x.unit}</small>` : ''}</b>${x.note ? html`<small${attrs({ class: x.tone ? 'u-t-' + x.tone : null })}>${x.note}</small>` : ''}`;
  return x.act ? html`<button type="button" class="u-stat"${attrs({ 'data-a': x.act, ...data(x.data), 'aria-pressed': !!x.on })}>${body}</button>` : html`<div class="u-stat">${body}</div>`;
})}</div>`;
export const ranking = ({ label, items, unit = '' }) => {
  const top = Math.max(1, ...items.map(x => x.value || 0)), picks = items.some(x => x.act);
  return html`<ol class="${cls('u-ranking', picks && 'u-picks')}" aria-label="${label}">${items.map(x => {
    const face = html`<b class="${x.mono ? 'u-mono' : ''}">${x.label}</b><b>${x.text ?? x.value.toLocaleString()}${unit ? hidden(' ' + unit) : ''}</b><span class="u-soft">${x.note}</span><span class="${x.asideTone ? 'u-tone u-t-' + x.asideTone : 'u-soft'}">${x.aside}</span>${x.value ? html`<i aria-hidden="true" style="width:${Math.max(.8, x.value / top * 100)}%"></i>` : ''}`;
    const line = x.act ? html`<button type="button"${attrs({ id: x.id == null ? null : 'v-' + x.id, 'data-a': x.act, ...data(x.data), 'aria-pressed': !!x.on })}>${face}</button>` : x.to ? html`<a href="#${x.to}">${face}</a>` : html`<div>${face}</div>`;
    return html`<li${attrs({ 'data-key': x.id == null ? null : 'r-' + x.id, class: x.tone ? 'u-t-' + x.tone : null })}>${x.body ? html`<details data-live="open"><summary>${face}</summary><div class="u-inset">${x.body}</div></details>` : line}</li>`;
  })}</ol>`;
};
export const bars = ({ id, label, idle, items, ends, scale = v => v.toLocaleString() }) => {
  const most = Math.max(4, ...items.map(x => x.value)), unit = 10 ** Math.floor(Math.log10(most)), top = [1, 1.2, 1.5, 2, 2.5, 3, 4, 5, 6, 8, 10].map(k => k * unit).find(x => x >= most);
  return html`<div class="u-bars" id="${id}"><p class="u-hint" data-read>${idle ?? label}</p><div role="slider" tabindex="0" aria-label="${label}" aria-valuemin="0" aria-valuemax="${items.length - 1}" aria-valuenow="${items.length - 1}" data-live="data-at aria-valuenow aria-valuetext"><span aria-hidden="true">${scale(top)}</span><div data-row>${items.map(x => html`<i${attrs({ 'data-t': x.text, 'data-off': x.value < 0 })}><b style="height:${x.value > 0 ? Math.max(2, x.value / top * 100) : 0}%"></b></i>`)}</div></div>${ends ? html`<div class="u-between u-hint" aria-hidden="true"><span>${ends[0]}</span><span>${ends[1]}</span></div>` : ''}</div>`;
};
export const entries = ({ label, items, kind: of }) => html`<ol class="${cls('u-entries', of === 'requests' && 'u-codes')}" aria-label="${label}">${items.map(x => html`<li${attrs({ 'data-key': 'n-' + x.id, class: x.tone ? 'u-t-' + x.tone : null })}><details data-live="open"><summary><span class="u-dim">${x.time}</span><span class="u-level">${x.level}</span><span class="u-said">${x.body}${x.under ? html`<small>${x.under}</small>` : ''}</span><span class="u-dim u-last">${x.end}</span></summary><div>${x.more}</div></details></li>`)}</ol>`;
export const load = ({ value, max, text: t, tone: c }) => html`<span class="${cls('u-load', c && 'u-t-' + c)}"><i aria-hidden="true" style="width:${value ? Math.max(1.5, value / max * 100) : 0}%"></i>${t ?? value.toLocaleString()}</span>`;
export const left = ({ value, max, label, note: n, tone: c }) => html`<span class="${cls('u-left', c && 'u-t-' + c)}"><i aria-hidden="true"><b style="width:${Math.min(100, value / max * 100)}%"></b></i><span><strong>${label}</strong> <span class="u-soft">${n}</span></span></span>`;
export const kind = (name, label) => html`<span class="u-kind">${icon(name)}${label}</span>`;
export const addresses = list => html`<span class="u-addresses">${list.map(x => html`<code class="${x.bad ? 'u-bad' : ''}">${x.url}</code>`)}</span>`;
export const used = (list, { most = 3, none = 'Nothing' } = {}) => list.length ? html`<span>${list.slice(0, most).map((x, i) => html`${i ? ', ' : ''}<a href="#${x.to}">${x.label}</a>`)}${list.length > most ? html` <span class="u-soft">and ${list.length - most} more</span>` : ''}</span>` : html`<span class="u-soft">${none}</span>`;
export const pairs = (items, { ruled, none } = {}) => items.length ? html`<ul class="${cls('u-pairs', ruled && 'u-ruled')}">${items.map(x => html`<li>${x.to ? html`<a href="#${x.to}">${x.label}</a>` : html`<span>${x.label}</span>`}<span class="u-soft">${x.note}</span></li>`)}</ul>` : html`<p class="u-soft">${none}</p>`;
export const rule = text => html`<code class="u-rule">${text}</code>`;
export const lines = items => html`<ul class="u-lines">${items.map(([text, mid, end]) => html`<li><code>${text}</code><span>${mid}</span><span>${end}</span></li>`)}</ul>`;
export const node = ({ label, note, mono, under, end, to, tone, missing, name, line, from, via, into, body }) => {
  const all = { class: cls('u-node', tone && 'u-t-' + tone, missing && 'u-missing'), 'data-n': name, 'data-line': line, 'data-from': from && JSON.stringify(from), 'data-via': via, 'data-to': into, 'data-tone': line ? tone : null };
  const face = body || html`<span class="u-grow"><b>${label}</b>${note ? html`<small class="${mono ? 'u-mono' : ''}">${note}</small>` : ''}${under || ''}</span>${end == null ? '' : html`<span class="u-num">${end}</span>`}`;
  return to ? html`<a${attrs({ ...all, href: '#' + to })}>${face}</a>` : html`<div${attrs(all)}>${face}</div>`;
};
export const flow = ({ id, columns, lanes }) => html`<div class="u-flow" id="${id}"><svg aria-hidden="true" data-keep></svg><div class="u-lane u-lanes" aria-hidden="true">${columns.map(c => html`<div class="${c.fold ? 'u-fold' : ''}"><b>${c.label}</b>${c.end ? html`<span>${c.end}</span>` : ''}</div>`)}</div>${lanes.map(l => html`<div class="u-lane" data-key="lane-${l.id}">${l.cells.map((x, i) => html`<div class="${columns[i].fold ? 'u-fold' : ''}">${x}</div>`)}</div>`)}</div>`;
export const path = ({ label, steps }) => html`<ol class="u-path" aria-label="${label}">${steps.map(x => html`<li class="${x.bad ? 'u-bad' : ''}"><span>${x.note}</span><b class="${x.mono ? 'u-mono' : ''}">${x.bad ? hidden('Problem: ') : ''}${x.label}</b></li>`)}</ol>`;
const words = (v, name) => { const t = [].concat(v ?? []).filter(x => x !== '').join('\n'); return t ? html`<${raw(name)}>${hidden(name === 'del' ? 'Was: ' : 'Now: ')}${t}</${raw(name)}>` : ''; };
const changed = ({ label, before, after, mono }) => { const was = words(before, 'del'), now = words(after, 'ins'); return html`<div${attrs({ class: mono ? 'u-mono' : null })}><dt>${label}</dt><dd>${was}${was && now ? icon('right') : ''}${now}</dd></div>`; };
export const changes = ({ title, note: n, end, rows, id, notice }) => html`<section class="u-changes"${attrs({ 'data-key': id })}><div class="u-bar"><h2>${title}${n ? html` <span class="u-soft">${n}</span>` : ''}</h2>${end || ''}</div>${notice || ''}${rows.length ? html`<dl>${rows.map(changed)}</dl>` : ''}</section>`;
export const change = x => html`<div class="u-changes"><dl>${changed(x)}</dl></div>`;
export const diff = lines => html`<div class="u-diff" tabindex="0" role="region" aria-label="Changes to the file">${lines.map(([s, l]) => html`<div class="${s === '+' ? 'u-new' : s === '-' ? 'u-old' : ''}">${s === '+' ? hidden('Added: ') : s === '-' ? hidden('Removed: ') : ''}<span aria-hidden="true">${s} </span>${l}</div>`)}</div>`;
export const copyRow = ({ id, value, label = 'Copy' }) => html`<div class="u-beside"><code id="${id}">${value}</code>${button({ label, icon: 'copy', small: true, data: { copy: id } })}</div>`;
export const block = ({ id, body, label, copies }) => html`<div class="u-block"><pre id="${id}" tabindex="0" aria-label="${label}"${attrs({ 'data-text': copies })}>${body}</pre>${button({ label: 'Copy', icon: 'copy', only: true, data: { copy: id } })}</div>`;

export const crumbs = (trail, here) => html`<nav class="${cls('u-crumbs', trail.length > 2 && 'u-deep')}" aria-label="Breadcrumb"><ol>${trail.map(x => html`<li><a href="#${x.to}">${x.label}</a>${icon('chev', 's')}</li>`)}<li><b aria-current="page">${here}</b></li></ol></nav>`;
export const heading = ({ title, end, under }) => html`<div class="u-head"><div><h1 tabindex="-1">${title}</h1>${under ? html`<p class="u-soft">${under}</p>` : ''}</div>${end ? html`<div class="u-row">${end}</div>` : ''}</div>`;
export const links = (list, on) => html`<ul class="u-links">${list.map(x => html`<li><a href="#${x.to}"${attrs({ 'aria-current': x.to === on ? 'page' : null })}>${x.icon ? icon(x.icon) : ''}<span>${x.label}</span>${x.count == null ? '' : count(x.count, x.of)}</a></li>`)}</ul>`;
export const nav = ({ label, items: list, on, across }) => html`<nav class="u-nav${across ? ' u-across' : ''}" aria-label="${label}">${links(list, on)}</nav>`;
export const tabs = ({ id, label, items, on = items[0].id }) => html`<div class="u-tabs" id="${id}"><div role="tablist" aria-label="${label}">${items.map(x => html`<button type="button" role="tab" id="${id}-${x.id}" data-tab="${x.id}" aria-controls="${id}-${x.id}-p" aria-selected="${String(x.id === on)}" tabindex="${x.id === on ? 0 : -1}">${x.label}${x.count == null ? '' : count(x.count)}</button>`)}</div>${items.map(x => html`<div role="tabpanel" id="${id}-${x.id}-p" aria-labelledby="${id}-${x.id}" tabindex="0"${attrs({ hidden: x.id !== on })}>${x.body}</div>`)}</div>`;
export const more = ({ id, label, body, open, end }) => html`<details class="u-more" data-live="open"${attrs({ id, open: !!open })}><summary>${icon('chev', 's')}<span>${label}</span>${end ? html`<span class="u-end">${end}</span>` : ''}</summary><div>${body}</div></details>`;

export const brand = ({ label, mark, to }) => html`<${raw(to ? 'a' : 'div')} class="u-brand"${attrs({ href: to && '#' + to })}>${mark}<span>${label}</span></${raw(to ? 'a' : 'div')}>`;
export const sidebar = ({ id, label, top, items: list, on, end }) => html`<nav id="${id}" class="u-side" aria-label="${label}" data-live="class">${top}${links(list, on)}<div class="u-side-end">${end}</div></nav>`;
export const frame = ({ id, side, top, bar, main, body, foot }) => html`<a class="u-skip" href="#${main}" data-skip="${main}">Skip to main content</a><div id="${id}" class="u-app">${side}<div>${top ? html`<header class="u-top">${top}</header>` : ''}${bar || ''}<main id="${main}" class="u-body" tabindex="-1"${attrs({ 'data-keep': body == null ? '' : null })}>${body || ''}</main></div>${foot || ''}</div>`;
export const banner = ({ tone = 'warn', body, acts, role = 'status' }) => html`<div class="u-banner u-t-${tone}" role="${role}"><p>${body}</p>${acts || ''}</div>`;
export const divider = label => html`<p class="u-or">${label}</p>`;
export const qr = ({ src, label }) => html`<img class="u-qr" src="${src}" alt="${label}">`;
export const gate = ({ id, art, brand: name, body }) => html`<div id="${id}" class="u-gate"><div class="u-art">${art}</div><main id="main">${name}${body}</main></div>`;
export const map = ({ id, label = 'Where requests go', ...rest }) => html`<div class="u-map" id="${id}" role="group" aria-label="${label}" data-map="${JSON.stringify(rest)}"><div data-keep></div></div>`;
