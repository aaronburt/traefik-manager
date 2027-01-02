import { html } from './ui/html.js';
import { block, button, buttons, empty, icon, progress, section, segments, select, stats, status, table } from './ui/parts.js';
import { say } from './ui/live.js';

const HOUR = 3600, RANGES = { '1h': HOUR, '24h': 24 * HOUR, '72h': 72 * HOUR, '7d': 168 * HOUR, '30d': 720 * HOUR, '1y': 8760 * HOUR };
const LEAST = HOUR / 4;
const many = (n, one, more = one + 's') => `${n.toLocaleString()} ${n === 1 ? one : more}`;
const number = v => Math.round(v).toLocaleString('en-GB');
const H = { range: '24h', view: null, figure: 'requests', got: new Map(), last: new Map(), busy: new Set(), skew: 0, keep: null, change: null };
let host = { state: () => null, render() {}, toast() {} };

const now = () => Date.now() / 1000 + H.skew;
const span = () => RANGES[H.range];
const view = () => H.view || [now() - span(), now()];

const ask = async (method, path, body, quiet) => {
  let r, out = null;
  try {
    r = await fetch(path, { method, headers: { ...body && { 'Content-Type': 'application/json' }, ...quiet && { 'X-Background': '1' } }, body: body && JSON.stringify(body) });
    if (r.headers.get('Content-Type')?.includes('json')) out = await r.json();
  } catch { throw new Error("The panel can't be reached."); }
  if (!r.ok) throw new Error(out?.error || "The panel can't be reached.");
  return out;
};
const load = async (key, slot, path, quiet) => {
  if (H.busy.has(key)) return;
  H.busy.add(key);
  const was = H.got.get(key);
  try { H.got.set(key, { data: await ask('GET', path(), null, quiet), at: Date.now(), path, slot }); } catch (x) { H.got.set(key, { data: was?.data, error: x.message, at: Date.now(), path, slot }); }
  H.busy.delete(key);
  while (H.got.size > 40) H.got.delete(H.got.keys().next().value);
  const got = H.got.get(key);
  if (got?.data) H.last.set(slot, got.data);
  if (got?.data?.step && !H.view) H.skew = got.data.to - got.at / 1000;
  host.render();
};
const want = (key, slot, path) => {
  const got = H.got.get(key);
  if (!got) load(key, slot, path);
  return { key, data: got?.data || H.last.get(slot), error: got?.error };
};

const history = (route = '', service = '') => {
  const v = H.view, slot = `graph ${route}`;
  return want(`${slot} ${v ? v.map(Math.round).join('-') : H.range}`, slot, () => {
    const [a, b] = v || [now() - span(), now()], t = now();
    return '/api/history?' + new URLSearchParams({ from: Math.round(t - a), to: Math.max(0, Math.round(t - b)), route, service });
  });
};
const uptimes = () => want('uptime', 'uptime', () => '/api/uptime?' + new URLSearchParams({ zone: Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC' }));
const outagesOf = name => want(`outages ${name}`, `outages ${name}`, () => '/api/uptime/' + encodeURIComponent(name));

export const start = given => { host = given; };
export const ready = () => host.state()?.history?.state === 'on';
export const range = () => H.range;
export const sums = () => history().data?.routes || null;
export const follow = () => html`<i hidden data-h="${history().key}"></i>`;
export const whole = () => { H.view = null; at = null; };

const zoomButton = (way, label, face, off) => button({ label, icon: face, only: true, off, data: { zoom: way }, id: 'h-zoom-' + way });
export const ranges = () => segments({ id: 'h-range', label: 'Time shown', options: Object.keys(RANGES), value: H.range, fit: true });
export const zoom = () => html`<div class="h-zoom">${zoomButton('in', 'Zoom in', 'plus')}${zoomButton('out', 'Zoom out', 'minus', !H.view)}${zoomButton('all', 'Reset zoom', 'fit', !H.view)}</div>`;
export const controls = () => html`<div class="h-controls">${ranges()}${zoom()}</div>`;

const share = t => t.requests ? t.errors / t.requests * 100 : 0;
const NONE = '–';
const figureList = (t, pick) => [
  { id: 'requests', label: 'Requests', value: t ? number(t.requests) : NONE },
  { id: 'errors', label: 'Server errors', value: t ? html`<span class="${share(t) > 5 ? 'h-bad' : ''}">${share(t).toFixed(1)}%</span>` : NONE },
  { id: 'slow', label: 'Slowest 5%', value: t?.slow == null ? NONE : number(t.slow) + ' ms' },
].map(x => pick ? { ...x, act: 'history-figure', data: { figure: x.id }, on: H.figure === x.id } : x);
export const figures = (route = '', service = '') => html`<div class="h-figures">${stats(figureList(history(route, service).data?.total, true))}</div>`;

const TIP = '. Arrow keys read values, plus and minus zoom, Escape resets.';
const shown = new Map();
const plot = (id, label, kind, ask, big) => {
  shown.set(id, { kind, ...ask });
  return html`<div class="h-graph${big ? ' h-big' : ''}" id="${id}" tabindex="0" role="group" aria-label="${label}${TIP}" data-h="${ask.key}"><svg aria-hidden="true" data-keep></svg><div class="h-tip" data-keep hidden></div>${ask.error ? html`<p class="h-note">${status('bad', ask.error)}</p>` : ''}</div>`;
};
export const overviewGraph = (route = '', service = '') => plot('h-all', { requests: 'Requests', errors: 'Server errors', slow: 'Response time' }[H.figure], H.figure, history(route, service));

const legend = (...list) => html`<span class="h-legend">${list.map(([c, l]) => html`<span><i class="h-c-${c}"></i>${l}</span>`)}</span>`;
export const routeHistory = (name, service = '') => {
  const got = history(name, service);
  return html`<div class="h-bar"><div class="h-figures">${stats(figureList(got.data?.total))}</div>${controls()}</div>
${section({ title: 'Requests', end: legend(['key', 'Requests'], ['bad', 'Server errors']), body: plot('h-requests', 'Requests', 'both', got, true) })}
${section({ title: 'Response time', end: legend(['key', 'Typical'], ['dim', 'Slowest 5%']), body: plot('h-times', 'Response time', 'slow', got, true) })}`;
};

const lasted = s => {
  const m = Math.round(s / 60);
  return s < 60 ? `${Math.max(1, Math.round(s))} s` : m < 60 ? `${m} min` : m < 2880 ? `${Math.floor(m / 60)}h ${m % 60}m` : `${Math.floor(m / 1440)}d ${Math.floor(m % 1440 / 60)}h`;
};
const percentText = v => v == null ? NONE : v >= 100 ? '100%' : (Math.floor(v * 100) / 100).toFixed(2) + '%';
const upOf = name => uptimes().data?.[name];
export const checked = name => !!upOf(name);
export const percent = (name, days = 30) => percentText(upOf(name)?.[{ 1: 'day', 7: 'week', 30: 'month', 90: 'whole' }[days]]);
export const beats = (name, days = 30) => {
  const list = upOf(name)?.days?.slice(-days) || Array(days).fill(null);
  return html`<span class="h-beats" role="img" aria-label="${percent(name, days)} up over ${days} days">${list.map((s, i) => {
    const ago = days - 1 - i, what = s == null ? 'nothing recorded' : s ? `down ${lasted(s)}` : 'up all day';
    return html`<i title="${ago ? many(ago, 'day') + ' ago' : 'Today'}: ${what}" class="${s == null ? 'h-none' : s > 7200 ? 'h-down' : s ? 'h-part' : ''}"></i>`;
  })}</span>`;
};
export const lastMonth = name => html`<span class="h-month">${beats(name)}<span class="u-num">${percent(name)}</span></span>`;

const DAY = { day: 'numeric', month: 'short' }, TIME = { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' };
const when = t => { const d = new Date(t * 1000), today = new Date(now() * 1000).toDateString() === d.toDateString(); return (today ? 'Today' : d.toLocaleDateString('en-GB', DAY)) + ' ' + d.toLocaleTimeString('en-GB', TIME); };
export const uptimeTab = (name, { checks = true, to } = {}) => {
  if (!checks && !checked(name)) return empty({ title: "This service isn't checked, so there is no uptime.", act: to ? button({ label: 'Add a health check', to, kind: 'main' }) : '' });
  const got = outagesOf(name), list = got.data || [], open = list.filter(x => !x.to);
  const state = got.error ? status('bad', got.error) : open.length ? status('warn', `${many(open.length, 'server')} down for ${lasted(now() - Math.min(...open.map(x => x.from)))}`) : checked(name) ? status('ok', 'Up') : status('wait', 'Nothing recorded yet');
  return html`<div class="h-bar" data-h="${got.key}"><div class="h-figures">${stats([[1, '24 hours'], [7, '7 days'], [30, '30 days'], [90, '90 days']].map(([n, label]) => ({ label, value: percent(name, n) })))}</div>${state}</div>
<div class="h-wide" data-h="uptime">${beats(name, 90)}<p class="u-soft"><span>90 days ago</span><span>Today</span></p></div>
${section({ title: 'Outages', body: list.length ? table({
    id: 'outages', label: 'Outages', columns: [{ id: 'from', label: 'Started' }, { id: 'server', label: 'Server', mono: true }, { id: 'for', label: 'Lasted', num: true }],
    rows: list.map(x => ({ id: `${x.server} ${x.from}`, tone: x.to ? '' : 'warn', cells: [when(x.from), x.server, lasted((x.to || now()) - x.from) + (x.to ? '' : ' so far')] })),
  }) : got.data ? html`<p class="u-soft">None in the last 90 days.</p>` : '' })}`;
};

const DAYS = [[30, '30 days'], [90, '90 days'], [365, '1 year'], [730, '2 years']], SIZES = [5, 10, 20];
const size = b => b < 1e9 ? `${Math.max(1, Math.round(b / 2 ** 20))} MB` : `${(b / 2 ** 30).toFixed(1)} GB`;
const settings = (force, quiet) => { if (!H.keeping && Date.now() - (H.keptAt || 0) > 60000 || force) { H.keeping = true; H.keptAt = Date.now(); return ask('GET', '/api/settings/history', null, quiet).then(x => { H.keep = x; }, x => { H.keep = { ...H.keep, state: 'failed', error: x.message }; }).then(() => { H.keeping = false; host.render(); }); } };
export const missing = () => (H.keep || host.state()?.history)?.state === 'off';
export const historyValue = () => { settings(); return H.keep?.state === 'on' ? DAYS.find(x => x[0] === H.keep.days)?.[1] || '' : ''; };
const save = async next => {
  try { H.keep = await ask('PUT', '/api/settings/history', { days: next.days, gb: next.gb }); host.toast('Saved'); } catch (x) { host.toast(x.message, 'bad'); }
  H.change = null; host.render();
};
export const historySettings = (o = {}) => {
  settings();
  const k = H.keep; if (!k) return html`<div class="h-page"></div>`;
  if (k.state === 'off') return addPrometheus(o);
  const next = { ...k, ...H.change }, state = k.state === 'starting' ? status('wait', 'Prometheus is starting') : k.error ? status('bad', k.error) : status('ok', 'Prometheus is recording');
  return html`<div class="h-page">${state}
${k.used == null ? '' : html`<div class="h-used">${progress({ label: 'Space used', value: k.used / 2 ** 30, max: k.gb, text: `${size(k.used)} of ${k.gb} GB` })}</div>`}
<div class="h-pair">${select({ id: 'h-days', label: 'Keep history for', options: DAYS.map(([value, label]) => ({ value, label })), value: next.days })}${select({ id: 'h-gb', label: 'Space limit', hint: 'The oldest history goes first when this is full.', options: SIZES.map(value => ({ value, label: value + ' GB' })), value: next.gb })}</div>
${H.change ? html`<p>${next.days < k.days ? `History older than ${DAYS.find(x => x[0] === next.days)[1]} is deleted.` : `The oldest history is deleted once it takes more than ${next.gb} GB.`}</p>${buttons(button({ label: 'Save', kind: 'main', data: { keep: 'save' } }), button({ label: 'Cancel', data: { keep: 'cancel' } }))}` : ''}</div>`;
};

const COMPOSE = `services:
  prometheus:
    image: prom/prometheus:v3
    container_name: prometheus
    restart: unless-stopped
    read_only: true
    cap_drop: [ALL]
    security_opt: ["no-new-privileges:true"]
    mem_limit: 256m
    command:
      - --config.file=/config/prometheus.yml
      - --storage.tsdb.path=/prometheus
      - --web.enable-lifecycle
      - --enable-feature=created-timestamp-zero-ingestion
    volumes:
      - history:/prometheus
      - type: volume
        source: data
        target: /config
        read_only: true
        volume: {subpath: prometheus}
    networks: [control]

volumes:
  history:`;
export const addPrometheus = ({ counts } = {}) => {
  const off = host.state()?.counts?.state === 'off';
  return html`<div class="h-page"><p class="h-measure">Uptime and history need one more container. Request counts carry on as they are until it's running.</p>
${off ? html`<p class="h-measure">${icon('warn')} ${counts ? html`<a href="#${counts}">Turn on request counts</a>` : 'Turn on request counts'} first, because Prometheus reads the same figures.</p>` : ''}
<div class="h-snippet"><h2>Add to compose.yml</h2>${block({ id: 'h-compose', body: COMPOSE, label: 'Lines for compose.yml', copies: COMPOSE })}</div>
<p class="h-measure"><code>data</code> and <code>control</code> are the manager's own volume and network. Change them if yours have other names.</p>
<p>Then run <code>docker compose up -d</code>.</p>${button({ label: 'Check again', kind: 'main', data: { keep: 'check' } })}</div>`;
};

const LINES = {
  requests: d => [{ label: 'Requests', color: 'key', list: perMinute(d.requests, d), area: true }],
  errors: d => [{ label: 'Server errors', color: 'bad', list: d.errors.map((e, i) => d.requests[i] == null ? null : d.requests[i] ? e / d.requests[i] * 100 : 0), area: true }],
  both: d => [{ label: 'Requests', color: 'key', list: perMinute(d.requests, d), area: true }, { label: 'Server errors', color: 'bad', list: perMinute(d.errors, d) }],
  slow: d => [{ label: 'Slowest 5%', color: 'dim', list: d.slow }, { label: 'Typical', color: 'key', list: d.typical }],
};
const UNIT = { requests: '', both: '', errors: '%', slow: 'ms' };
const perMinute = (list, d) => list.map(v => v == null ? null : v * 60 / d.step);
const ticksBy = [1 / 12, 1 / 6, .25, .5, 1, 3, 6, 12, 24, 48, 120, 168, 336, 730, 1460];
const stamp = (t, wide, long) => new Date(t * 1000).toLocaleString('en-GB', long ? { ...DAY, ...wide < 2000 * HOUR ? TIME : {} } : wide <= 30 * HOUR ? TIME : wide < 2000 * HOUR ? DAY : { month: 'short' });
const rem = () => parseFloat(getComputedStyle(document.documentElement).fontSize);
const value = (v, unit) => v == null ? NONE : unit === '%' ? v.toFixed(1) + '%' : unit === 'ms' ? number(v) + ' ms' : v >= 100 ? number(v) : String(+v.toFixed(v < 1 ? 2 : 1));

let graphs = [], at = null, drag = null;
const draw = box => {
  const { kind, data: d } = shown.get(box.id) || {}, svg = box.querySelector('svg'), W = box.clientWidth, height = box.clientHeight;
  if (!W) return;
  if (!d) { svg.innerHTML = ''; return; }
  const lines = LINES[kind](d), unit = UNIT[kind], m = rem(), L = 4.1 * m, B = height - 1.6 * m, T = .6 * m, from = d.from, to = d.to, wide = to - from;
  const most = Math.max(0, ...lines.flatMap(l => l.list)), top = most ? Math.max(.01, most) : 1, p = 10 ** Math.floor(Math.log10(top)), max = [1, 1.5, 2, 3, 4, 5, 6, 8, 10].map(k => k * p).find(k => k >= top * .999);
  const mid = i => from + (i + .5) * d.step, x = t => L + (t - from) / wide * (W - L), y = v => B - v / max * (B - T);
  const scale = v => unit === '%' ? +v.toFixed(2) + '%' : unit === 'ms' ? number(v) + ' ms' : (v >= 100 ? number(v) : +v.toPrecision(2)) + (v === max ? '/min' : '');
  const each = ticksBy.find(s => wide / HOUR / s <= (W < 34 * m ? 4 : 8)) || 1460, off = new Date(to * 1000).getTimezoneOffset() * 60, ticks = [];
  for (let t = Math.ceil((from - off) / (each * HOUR)) * each * HOUR + off; t < to; t += each * HOUR) ticks.push(t);
  const runs = list => list.reduce((all, v, i) => { if (v == null) all.push([]); else all.at(-1).push([x(mid(i)).toFixed(1), y(v).toFixed(1)]); return all; }, [[]]).filter(r => r.length);
  const path = r => 'M' + r.map(q => q.join(' ')).join('L');
  const bands = (d.down || []).reduce((all, n, i) => { const was = all.at(-1); if (n > 0) { if (was?.end === i) { was.end = i + 1; was.most = Math.max(was.most, n); } else all.push({ start: i, end: i + 1, most: n }); } return all; }, []);
  svg.innerHTML = [max, max / 2].map(v => `<line x1="${L}" x2="${W}" y1="${y(v)}" y2="${y(v)}" class="h-grid"/><text x="${L - .6 * m}" y="${y(v) + .3 * m}" text-anchor="end">${most ? scale(v) : ''}</text>`).join('')
    + bands.map(b => { const u = x(from + b.start * d.step), v = x(from + b.end * d.step); return `<rect x="${u}" y="${T}" width="${Math.max(2, v - u)}" height="${B - T}" class="h-band"/>`; }).join('')
    + ticks.filter(t => x(t) > L + m && x(t) < W - 1.6 * m).map(t => `<text x="${x(t)}" y="${height - .25 * m}" text-anchor="middle">${stamp(t, wide)}</text>`).join('')
    + lines.map(l => runs(l.list).map(r => r.length === 1 ? `<circle cx="${r[0][0]}" cy="${r[0][1]}" r="2" class="h-dot h-f-${l.color}"/>` : (l.area ? `<path d="${path(r)}L${r.at(-1)[0]} ${B}L${r[0][0]} ${B}Z" class="h-area h-f-${l.color}"/>` : '') + `<path d="${path(r)}" class="h-line h-s-${l.color}"/>`).join('')).join('')
    + bands.filter(b => (b.end - b.start) * d.step / wide * (W - L) > 6.5 * m).map(b => `<text x="${x(from + b.start * d.step) + .6 * m}" y="${T + 1.2 * m}" class="h-bandtext">${many(b.most, 'server')} down</text>`).join('')
    + `<line x1="${L}" x2="${W}" y1="${B}" y2="${B}" class="h-base"/><rect class="h-pick" y="${T}" height="${B - T}" width="0"/><g></g>`;
  graphs.push({ box, svg, d, lines, unit, x, y, mid, L, W, T, B, wide, time: px => from + (Math.min(W, Math.max(L, px)) - L) / (W - L) * wide });
};
const read = (i, aloud) => {
  at = i;
  for (const g of graphs) {
    const tip = g.box.querySelector('.h-tip'), cross = g.svg.querySelector('g');
    if (i == null || i >= g.d.requests.length) { tip.hidden = true; cross.innerHTML = ''; continue; }
    const X = g.x(g.mid(i)), time = stamp(g.mid(i), g.wide, true), none = g.d.requests[i] == null;
    cross.innerHTML = `<line x1="${X}" x2="${X}" y1="${g.T}" y2="${g.B}" class="h-base"/>` + g.lines.filter(l => l.list[i] != null).map(l => `<circle cx="${X}" cy="${g.y(l.list[i])}" r="4" class="h-f-${l.color}"/>`).join('');
    tip.innerHTML = String(html`<span>${time}</span>${none ? html`<span>Nothing recorded</span>` : g.lines.map(l => html`<span><i class="h-c-${l.color}"></i>${l.label}<b class="u-num">${value(l.list[i], g.unit)}${g.unit || l.list[i] == null ? '' : '/min'}</b></span>`)}`);
    tip.hidden = false;
    tip.style.left = Math.max(0, X + 14 + tip.offsetWidth > g.W ? X - 14 - tip.offsetWidth : X + 14) + 'px';
    if (aloud && g.box === document.activeElement) say(`${time}. ${none ? 'Nothing recorded' : g.lines.map(l => `${l.label} ${value(l.list[i], g.unit)}`).join(', ')}`);
  }
};

const sizes = new ResizeObserver(() => drawAll()), watched = new WeakSet();
let drawing = false;
const drawAll = () => {
  if (drawing) return;
  drawing = true; graphs = [];
  for (const box of document.querySelectorAll('.h-graph')) { if (!watched.has(box)) { watched.add(box); sizes.observe(box); } draw(box); }
  if (graphs.length) read(at); else at = null;
  drawing = false;
};
document.addEventListener('ui-patched', drawAll);
document.fonts?.ready.then(() => drawAll());

const setView = (a, b) => {
  const end = now(), first = end - span();
  if (b - a < LEAST) { const c = (a + b) / 2; a = c - LEAST / 2; b = c + LEAST / 2; }
  if (b > end) { a -= b - end; b = end; }
  a = Math.max(a, first);
  H.view = b - a >= span() * .999 ? null : [Math.round(a), Math.round(b)];
  at = null; host.render();
};
const scaleBy = k => { const [a, b] = view(), c = at != null && graphs[0] ? graphs[0].mid(at) : (a + b) / 2, w = (b - a) * k / 2; setView(c - w, c + w); };
const reset = () => { H.view = null; at = null; host.render(); };

const graphAt = ev => { const box = ev.target.closest?.('.h-graph'); return box && graphs.find(g => g.box === box); };
const across = (g, ev) => ev.clientX - g.box.getBoundingClientRect().left;
const nearest = (g, ev) => Math.max(0, Math.min(g.d.requests.length - 1, Math.floor((g.time(across(g, ev)) - g.d.from) / g.d.step)));
document.addEventListener('pointerdown', ev => {
  const g = graphAt(ev); if (!g || ev.button) return;
  read(nearest(g, ev));
  if (ev.pointerType !== 'touch') { drag = { box: g.box, x: across(g, ev) }; g.box.setPointerCapture(ev.pointerId); }
});
document.addEventListener('pointermove', ev => {
  const g = drag ? graphs.find(q => q.box === drag.box) : graphAt(ev);
  if (!g) { if (at != null && !document.activeElement?.matches('.h-graph')) read(null); return; }
  read(nearest(g, ev));
  if (!drag) return;
  const x = Math.max(g.L, Math.min(g.W, across(g, ev))), from = Math.max(g.L, drag.x);
  for (const q of graphs) { const r = q.svg.querySelector('.h-pick'); r.setAttribute('x', Math.min(x, from)); r.setAttribute('width', Math.abs(x - from)); }
});
document.addEventListener('pointerup', ev => {
  if (!drag) return;
  const g = graphs.find(q => q.box === drag.box), x = drag.x; drag = null;
  if (!g) return;
  const z = across(g, ev);
  if (Math.abs(z - x) > 8) setView(g.time(Math.min(x, z)), g.time(Math.max(x, z)));
});
document.addEventListener('pointercancel', () => { drag = null; drawAll(); });
document.addEventListener('focusout', ev => { if (ev.target.matches?.('.h-graph')) read(null); });
document.addEventListener('keydown', ev => {
  const g = graphAt(ev); if (!g || ev.ctrlKey || ev.metaKey || ev.altKey) return;
  const end = g.d.requests.length - 1, i = at ?? end + 1;
  const to = { ArrowLeft: i - 1, ArrowRight: i + 1, PageUp: i - 10, PageDown: i + 10, Home: 0, End: end }[ev.key];
  if (to != null) read(Math.max(0, Math.min(end, to)), true);
  else if (ev.key === '+' || ev.key === '=') scaleBy(.5);
  else if (ev.key === '-') { if (H.view) scaleBy(2); } else if (ev.key === 'Escape' && H.view) reset();
  else return;
  ev.preventDefault();
});
document.addEventListener('click', ev => {
  const t = ev.target.closest?.('[data-zoom],[data-figure],[data-keep]');
  if (!t || t.getAttribute('aria-disabled') === 'true') return;
  const { zoom: way, figure, keep } = t.dataset;
  if (way === 'in') scaleBy(.5); else if (way === 'out') scaleBy(2); else if (way === 'all') reset();
  else if (figure) { H.figure = figure; host.render(); } else if (keep === 'save') save({ ...H.keep, ...H.change });
  else if (keep === 'cancel') { H.change = null; host.render(); } else if (keep === 'check') settings(true).then(() => { if (H.keep.state === 'off') host.toast("Prometheus isn't answering yet.", 'bad'); });
});
document.addEventListener('change', ev => {
  const t = ev.target;
  if (t.name === 'h-range') { H.range = t.value; H.view = null; at = null; host.render(); }
  if (!/^h-(days|gb)$/.test(t.id) || !H.keep) return;
  const next = { ...H.keep, ...H.change, [t.id.slice(2)]: +t.value };
  const less = next.days < H.keep.days || next.gb < H.keep.gb;
  H.change = { days: next.days, gb: next.gb };
  if (less || next.days === H.keep.days && next.gb === H.keep.gb) { if (!less) H.change = null; host.render(); } else save(next);
});
setInterval(() => {
  if (document.hidden) return;
  const keys = new Set([...document.querySelectorAll('[data-h]')].map(x => x.dataset.h));
  for (const key of keys) {
    const got = H.got.get(key); if (!got) continue;
    const old = (Date.now() - got.at) / 1000, still = got.data?.step && H.view && H.view[1] < now() - 120;
    if (!still && old > Math.min(300, Math.max(15, (got.data?.step || 30) / 2))) load(key, got.slot, got.path, true);
  }
}, 5000);
