import { esc } from './html.js';

const read = (box, at) => {
  const list = [...box.querySelectorAll('[data-t]')], field = box.querySelector('[role=slider]'), k = Math.max(0, Math.min(list.length - 1, at));
  if (!list[k] || 'off' in list[k].dataset) return;
  list.forEach((x, i) => x.classList.toggle('u-on', i === k));
  field.dataset.at = k; field.setAttribute('aria-valuenow', k); field.setAttribute('aria-valuetext', list[k].dataset.t);
  box.querySelector('[data-read]').textContent = list[k].dataset.t;
};
for (const type of ['pointerdown', 'pointermove']) document.addEventListener(type, ev => {
  const row = ev.target.closest?.('.u-bars [data-row]'); if (!row) return;
  const r = row.getBoundingClientRect();
  read(row.closest('.u-bars'), Math.floor((ev.clientX - r.left) / r.width * row.children.length));
});
document.addEventListener('focusin', ev => { const t = ev.target; if (t.matches('.u-bars [role=slider]:focus-visible') && !t.dataset.at) read(t.closest('.u-bars'), Infinity); });
document.addEventListener('keydown', ev => {
  const t = ev.target; if (!t.matches?.('.u-bars [role=slider]') || ev.ctrlKey || ev.metaKey || ev.altKey) return;
  const list = [...t.querySelectorAll('[data-t]')], at = +(t.dataset.at ?? list.length - 1);
  const to = { ArrowLeft: at - 1, ArrowDown: at - 1, ArrowRight: at + 1, ArrowUp: at + 1, PageDown: at - 10, PageUp: at + 10, Home: 0, End: Infinity }[ev.key];
  if (to == null) return;
  ev.preventDefault(); read(t.closest('.u-bars'), Math.max(to, list.findIndex(x => !('off' in x.dataset))));
});

const elbow = (x1, y1, mid, y2, x2) => {
  const d = Math.sign(y2 - y1), q = Math.min(8, Math.abs(y2 - y1) / 2);
  return q < 1 ? `M${x1} ${y1}L${x2} ${y2}` : `M${x1} ${y1}H${mid - q}Q${mid} ${y1} ${mid} ${y1 + d * q}V${y2 - d * q}Q${mid} ${y2} ${mid + q} ${y2}H${x2}`;
};
const named = (root, n) => n && root.querySelector(`[data-n="${CSS.escape(n)}"]`);
const draw = flow => {
  if (!flow.offsetParent) return;
  const b = flow.getBoundingClientRect(), box = x => { const r = x.getBoundingClientRect(); return { l: r.left - b.left, r: r.right - b.left, y: r.top - b.top + r.height / 2 }; };
  let under = '', over = '';
  for (const row of flow.querySelectorAll('.u-lane')) for (const el of row.querySelectorAll('[data-line]')) {
    const { line, from, via, to, tone } = el.dataset, r = box(el), stop = named(row, via), end = named(row, to);
    const path = (a, z, c = '') => `<path data-r="${esc(line)}"${c ? ` class="u-t-${esc(c)}"` : ''} d="${elbow(a.r, a.y, z.l - 18, z.y, z.l)}"/>`;
    for (const n of JSON.parse(from || '[]')) { const x = named(flow, n); if (x) under += path(box(x), r); }
    if (!end) continue;
    const out = stop?.offsetParent ? path(r, box(stop), tone) + path(box(stop), box(end), tone) : path(r, box(end), tone);
    if (tone) over += out; else under += out;
  }
  flow.querySelector('svg').innerHTML = under + over;
};
let near = null;
const light = () => {
  for (const flow of document.querySelectorAll('.u-flow')) {
    const at = near?.isConnected && flow.contains(near) ? near : null, n = at?.dataset.n, row = at?.closest('.u-lane');
    const on = !at ? [] : at.dataset.line ? [at] : [...flow.querySelectorAll('[data-line]')].filter(x => JSON.parse(x.dataset.from || '[]').includes(n) || row.contains(x) && (x.dataset.via === n || x.dataset.to === n));
    const lines = new Set(on.map(x => x.dataset.line));
    flow.classList.toggle('u-lit', lines.size > 0);
    flow.querySelectorAll('path').forEach(p => { const hit = lines.has(p.dataset.r); p.classList.toggle('u-hot', hit); if (hit) p.parentNode.append(p); });
  }
};
const point = ev => { const hit = ev.target.closest?.('.u-flow :is([data-line],[data-n])') || null; if (hit !== near) { near = hit; light(); } };
document.addEventListener('mouseover', point);
document.addEventListener('focusin', point);

const seen = new WeakSet(), sizes = new ResizeObserver(l => { l.forEach(x => draw(x.target)); light(); });
const drawAll = () => {
  document.querySelectorAll('.u-bars').forEach(box => { const t = box.querySelector('[role=slider]'); if (t.dataset.at) read(box, +t.dataset.at); else t.setAttribute('aria-valuetext', [...box.querySelectorAll('[data-t]')].at(-1)?.dataset.t || ''); });
  const flows = document.querySelectorAll('.u-flow'); if (!flows.length) return;
  flows.forEach(x => { draw(x); if (!seen.has(x)) { seen.add(x); sizes.observe(x); } });
  light();
};
document.addEventListener('ui-patched', drawAll);
document.fonts?.ready.then(drawAll);

const sum = l => l.reduce((a, b) => a + b, 0), rem = () => parseFloat(getComputedStyle(document.documentElement).fontSize);
const worst = t => ({ bad: 2, warn: 1 })[t] || 0, toned = t => t ? ` u-t-${esc(t)}` : '';
const mapKey = new WeakMap(), lit = new WeakMap();
const number = r => { const t = r.text ?? r.requests?.toLocaleString() ?? ''; return /\d/.test(t) ? esc(t) : `<span class="u-soft">${esc(t)}</span>`; };
const serviceName = (d, r) => d.services.find(x => x.id === r.service)?.label ?? r.service;
const short = (d, top) => `<ol class="u-ranking" aria-label="Routes">${[...d.routes].sort((a, b) => worst(b.tone) - worst(a.tone) || (b.requests || 0) - (a.requests || 0)).map(r => `<li class="${toned(r.tone).trim()}"><a href="#${esc(r.to)}"><b>${esc(r.label ?? r.id)}</b><b>${number(r)}</b><span class="u-soft">${esc(r.address)}</span><span class="${r.tone ? 'u-tone' + toned(r.tone) : 'u-soft'}">${esc(r.note ?? serviceName(d, r))}</span>${r.requests ? `<i aria-hidden="true" style="width:${Math.max(.8, r.requests / top * 100)}%"></i>` : ''}</a></li>`).join('')}</ol>`;
const glow = (box, ids) => {
  lit.set(box, ids); const wires = box.querySelector('svg'); if (!wires) return;
  box.classList.toggle('u-lit', !!ids);
  for (const x of box.querySelectorAll('[data-r]')) { const on = !!ids && x.dataset.r.split('\n').some(r => ids.includes(r)); x.classList.toggle('u-on', on); }
  if (ids) wires.append(...wires.querySelectorAll('.u-on'));
};
const drawMap = box => {
  const inner = box.firstElementChild, W = inner.clientWidth, m = rem(), now = `${W} ${m} ${box.dataset.map}`; if (!W || mapKey.get(box) === now) return;
  mapKey.set(box, now);
  const d = JSON.parse(box.dataset.map), had = box.contains(document.activeElement) && document.activeElement.id, at = e => d.entries.findIndex(x => x.id === e), top = Math.max(1, ...d.routes.map(r => r.requests || 0));
  const give = markup => { inner.innerHTML = markup; if (had) document.getElementById(had)?.focus({ preventScroll: true }); };
  if (W < 46 * m) return give(short(d, top));
  const step = 2.5 * m, tall = 2.1 * m, groups = new Map(), all = new Set([...d.entries.map(x => x.id), ...d.routes.map(r => r.entry)]), key = r => [r.entry, ...r.middlewares].join('|');
  for (const r of d.routes) { const k = key(r); groups.has(k) ? groups.get(k).push(r) : groups.set(k, [r]); }
  const rows = [...groups.values()].sort((a, b) => at(a[0].entry) - at(b[0].entry)).flat(), thick = r => Math.max(1.5, (r.requests || 0) / top * 1.55 * m), slim = W < 72 * m;
  const X = slim ? { e: [0, 7 * m], r: [W * .2, W * .29], m: [W * .575, W * .18], s: [W * .81, W * .19] } : { e: [0, 8.8 * m], r: [W * .165, W * .345], m: [W * .625, W * .135], s: [W * .825, W * .175] };
  const y = new Map(rows.map((r, i) => [r.id, i * step + tall / 2])), middle = l => (y.get(l[0].id) + y.get(l.at(-1).id)) / 2;
  const stacked = l => { let t = middle(l) - sum(l.map(thick)) / 2; return new Map(l.map(r => { const v = t + thick(r) / 2; t += thick(r); return [r.id, v]; })); };
  const wires = []; let nodes = '';
  const wire = (r, x1, y1, x2, y2) => { const k = (x2 - x1) / 2; wires[r.tone ? 'push' : 'unshift'](`<path data-r="${esc(r.id)}" class="${toned(r.tone).trim()}" stroke-width="${thick(r).toFixed(1)}" d="M${x1} ${y1}C${x1 + k} ${y1} ${x2 - k} ${y2} ${x2} ${y2}"/>`); };
  const spot = ([x, w], c, h) => `style="left:${x}px;width:${w}px;top:${c - h / 2}px;height:${h}px"`, of = l => `data-r="${esc(l.map(r => r.id).join('\n'))}"`, high = (l, extra, least) => Math.max(least, sum(l.map(thick)) + extra * m);
  const gate = new Map(), chain = new Map(), goal = new Map();
  for (const e of all) { const l = rows.filter(r => r.entry === e), port = d.entries[at(e)]?.port; if (!l.length || !e) continue; gate.set(e, stacked(l)); nodes += `<div class="u-stop u-entry${l.length < 2 ? ' u-single' : ''}" ${of(l)} ${spot(X.e, middle(l), high(l, .5, tall))}><b>${esc(e)}</b>${slim && l.length < 2 || port == null ? '' : `<span class="u-soft">:${esc(port)}</span>`}</div>`; }
  for (const [k, l] of groups) { const names = l[0].middlewares; if (!names.length) continue; chain.set(k, stacked(l)); nodes += `<div class="u-stop u-through" ${of(l)} ${spot(X.m, middle(l), high(l, .5, names.length * 1.55 * m + .6 * m))}>${names.map(n => { const x = d.middlewares?.[n] || {}; return x.to ? `<a href="#${esc(x.to)}">${esc(x.label ?? n)}</a>` : `<span>${esc(x.label ?? n)}</span>`; }).join('')}</div>`; }
  for (const id of new Set(rows.map(r => r.service).filter(Boolean))) { const l = rows.filter(r => r.service === id), s = d.services.find(x => x.id === id) || { missing: true }; goal.set(id, stacked(l)); const to = s.to || l[0].to; nodes += `<a class="u-stop u-goal${s.missing ? ' u-missing' : toned(s.tone)}" href="#${esc(to)}" ${of(l)} ${spot(X.s, middle(l), high(l, .3, tall))}><b>${esc(s.label ?? id)}</b><small>${esc(s.missing ? s.note || 'Missing' : s.note)}</small></a>`; }
  for (const r of rows) {
    const v = y.get(r.id), e = X.r[0] + X.r[1], end = goal.get(r.service)?.get(r.id), via = chain.get(key(r))?.get(r.id), on = d.selected === r.id;
    if (gate.has(r.entry)) wire(r, X.e[1], gate.get(r.entry).get(r.id), X.r[0], v);
    if (via != null) wire(r, e, v, X.m[0], via);
    if (end != null) via != null ? wire(r, X.m[0] + X.m[1], via, X.s[0], end) : wire(r, e, v, X.s[0], end);
    nodes += `<button type="button" class="u-stop u-pickable${toned(r.tone)}" id="${esc(box.id)}-${esc(r.id)}" data-r="${esc(r.id)}" data-to="${esc(r.to)}" aria-pressed="${on}"${on ? ' title="Open route"' : ''} ${spot(X.r, v, tall)}><b>${esc(r.label ?? r.id)}</b><span class="u-where">${esc(r.address)}</span>${r.why ? `<span class="u-alarm">${esc(r.why)}</span>` : ''}<span class="u-tally">${number(r)}</span></button>`;
  }
  give(`<div class="u-heads" aria-hidden="true"><span>Entry point</span><span style="left:${X.r[0] + .75 * m}px">Route</span><span style="right:${W - X.r[0] - X.r[1] + .75 * m}px">${esc(d.figure ?? 'Requests')}</span><span style="left:${X.m[0]}px">Middlewares</span><span style="left:${X.s[0]}px">Service</span></div><div class="u-wired${slim ? ' u-slim' : ''}" style="height:${rows.length * step}px"><svg aria-hidden="true">${wires.join('')}</svg>${nodes}</div>`);
  glow(box, d.selected ? [d.selected] : null);
};
const chosen = box => { const id = JSON.parse(box.dataset.map).selected; return id ? [id] : null; };
const sized = new ResizeObserver(l => l.forEach(x => drawMap(x.target)));
const maps = () => document.querySelectorAll('.u-map').forEach(x => { sized.observe(x); drawMap(x); });
document.addEventListener('ui-patched', maps); document.fonts?.ready.then(maps);
document.addEventListener('pointerover', ev => { if (ev.pointerType === 'touch') return; for (const box of document.querySelectorAll('.u-map')) { const x = box.contains(ev.target) ? ev.target.closest('.u-stop') : null, ids = x ? x.dataset.r.split('\n') : chosen(box); if (String(ids) !== String(lit.get(box) ?? null)) glow(box, ids); } });
const tell = (box, id) => box.dispatchEvent(new CustomEvent('ui-pick', { bubbles: true, detail: { id } }));
document.addEventListener('click', ev => {
  const b = ev.target.closest?.('.u-map .u-pickable'); if (b) { const box = b.closest('.u-map'); if (b.getAttribute('aria-pressed') === 'true') location.hash = b.dataset.to; else tell(box, b.dataset.r); return; }
  const box = document.querySelector('.u-map'); if (box && chosen(box) && ev.target.closest?.('main') && !ev.target.closest('a,button,label,input,[data-own],[role=group]:not(.u-map),.l-bar')) tell(box, '');
});
document.addEventListener('keydown', ev => { const box = document.querySelector('.u-map'); if (ev.key === 'Escape' && box && chosen(box) && !document.querySelector('.u-pop:popover-open,dialog[open]')) tell(box, ''); });
