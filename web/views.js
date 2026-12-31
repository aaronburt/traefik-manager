import { TYPES, MATCH, CONDITIONS, conditionsFor, condition, isKeyed, newAddress, STRATEGIES, get, bare, yaml, rule, showAddr, routeForm, routeYaml, serviceForm, serversOf, middlewareForm, middlewareDef, serviceDef, typeOf, lines, facts, entryTls, tlsName, tlsForm, diff } from './model.js';

import * as u from './ui/parts.js';
import { html, raw } from './ui/html.js';

export const S = {
  vis: { period: '24h', by: 'address', domain: '' }, visits: null,
  log: { view: 'traefik', q: '', level: { traefik: 'debug', requests: '' }, paused: false, data: null }, assist: null, aform: null, answers: new Map(),
  D: null, view: '', from: '', forms: {}, f: { per: '1' }, lists: { routes: { q: '', levels: [], sort: { by: 'name', dir: 1 }, page: 1 }, services: { q: '', levels: [], sort: { by: 'name', dir: 1 }, page: 1 }, middlewares: { q: '', sort: { by: 'name', dir: 1 }, page: 1 }, failed: { page: 1 } }, setup: null, bar: -1,
  quiet: false, mwOpen: {}, gate: null, people: null, hooks: null, settings: null, passkeys: null, sessions: null, failed: null, plugins: null, plugin: null, updates: null, link: null, restart: null,
  prefs: { zoom: '90', contrast: '', motion: '' },
};

export const e = s => String(s ?? '').replace(/[&<>"']/g, c => '&#' + c.charCodeAt(0) + ';');
export const ic = n => `<svg class="i" aria-hidden="true"><use href="#i-${n}"/></svg>`;
export const many = (n, w, p) => `${n} ${n === 1 ? w : p || w + 's'}`;
export const isAdmin = () => S.D.me.role === 'admin';
const cap = s => s[0].toUpperCase() + s.slice(1);

const PROTOS = ['http', 'tcp', 'udp'];
export const all = (what, set = S.D.draft) => PROTOS.flatMap(p => set[`${p}/${what}`] || []);
export const find = (proto, what, name, set = S.D.draft) => (set[`${proto}/${what}`] || []).find(i => i.name === bare(name));
const full = (it, n) => bare(String(n ?? ''));
const protoOf = it => it.kind.split('/')[0];
const builtIn = n => /@(?!file$)[^@]+$/.test(n);
const elsewhere = n => n.endsWith('@internal') ? 'Part of Traefik' : 'Not in the config files';
const svcOf = it => full(it, get(it.definition, 'service'));
const mwOf = it => (get(it.definition, 'middlewares') || []).map(m => full(it, m));
export const id = (screen, it) => `${screen}/${protoOf(it)}/${encodeURIComponent(it.name)}`;
const SCREEN = { routers: 'route', services: 'service', middlewares: 'middleware' };
export const linkTo = (kind, name) => { const [p, w] = kind.split('/'); return SCREEN[w] ? `${SCREEN[w]}/${p}/${encodeURIComponent(name)}` : w === 'options' ? 'tls-rules/' + encodeURIComponent(name) : 'certificates'; };
const covers = (d, h) => d === h || (d.startsWith('*.') && h.split('.').slice(1).join('.') === d.slice(2));
const resolver = n => { const r = S.D.overview.resolvers.find(r => r.name === n); return `Automatic, ${n}` + (r?.challenge ? ` (${r.challenge.toUpperCase()} challenge)` : ''); };
const entryPoints = d => {
  const known = S.D.overview.entryPoints.filter(p => (p.protocol === 'udp') === (d.proto === 'udp') && (p.name !== 'traefik' || d.ep.includes(p.name)));
  return [...known, ...d.ep.filter(n => !known.some(p => p.name === n)).map(name => ({ name, port: 0 }))];
};
const port = n => { const p = S.D.overview.entryPoints.find(p => p.name === n); return p ? `${n}, port ${p.port}` : n; };
const mwLabel = it => { const t = it && (typeOf(it.definition) || Object.keys(it.definition)[0]); return !it ? 'Missing' : TYPES[t]?.[0] || (t ? 'Written in code' : 'Empty'); };
export const blankRoute = () => {
  const o = S.D.overview, eps = o.entryPoints.filter(p => p.protocol !== 'udp' && p.name !== 'traefik'), ep = eps.find(p => p.port === 443) || eps.find(p => p.tls) || eps.find(p => !p.redirectsTo) || eps[0];
  const r = o.resolvers.find(r => r.challenge === 'dns') || o.resolvers[0];
  return { isNew: true, name: '', proto: 'http', addr: [newAddress()], custom: null, ep: ep ? [ep.name] : [], svc: '', mw: [], tls: ep?.tls ? 'off' : r ? 'r:' + r.name : ep?.port === 443 ? 'file' : 'off', tlsRest: {}, opt: 'default', prio: '', extra: '', err: {} };
};

const st = ([c, t]) => `<span class="st ${c}">${ic(c)}${e(t)}</span>`;
const stOf = it => [it.status.level, it.status.text];
export const fld = (i, label, html, hint, err) => `<div class="f"><label for="${i}">${label}</label>${hint ? `<span class="hint" id="${i}-h">${hint}</span>` : ''}${html}${err ? `<span class="err" id="${i}-e">${ic('bad')}${e(err)}</span>` : ''}</div>`;
const opt = (o, v) => Object.entries(o).map(([k, t]) => `<option value="${e(k)}"${k === String(v) ? ' selected' : ''}>${e(t)}</option>`).join('');
const plain = 'autocomplete="off" autocapitalize="none" spellcheck="false"';
const table = (caption, cols, rows, cls = [], to = [], kind = '') => `<table role="table"${kind ? ` class="${kind}"` : ''}><caption class="vh">${caption}</caption><thead role="rowgroup"><tr role="row">${cols.map(c => `<th role="columnheader" scope="col"${c.num ? ' class="n"' : ''}${c.sort ? ` aria-sort="${c.sort}"` : ''}>${c.h || c}</th>`).join('')}</tr></thead><tbody role="rowgroup">${rows.map((r, n) => `<tr role="row"${cls[n] ? ` class="${cls[n]}"` : ''}${to[n] ? ` data-go="${e(to[n])}"` : ''}>${r.map((c, i) => i ? `<td role="cell"${cols[i].act ? ' class="act"' : `${cols[i].num ? ' class="n"' : ''} data-l="${e(cols[i].l || cols[i])}"`}>${c}</td>` : `<th role="rowheader" scope="row">${c}</th>`).join('')}</tr>`).join('')}</tbody></table>`;
const act = { act: 1, h: '<span class="vh">Actions</span>' };
const PAGE = { 'request-counts': 'Turn on request counts', overview: 'Overview', routes: 'Routes', services: 'Services', middlewares: 'Middlewares', certificates: 'Certificates', preferences: 'Settings', access: 'People and sign-in', alerts: 'Alerts', phones: 'Phones', passkeys: 'Passkeys', sessions: 'Sessions', 'failed-sign-ins': 'Failed sign-ins', policies: 'Route policies', plugins: 'Plugins', assist: 'Assist', updates: 'Updates', restart: 'Restart Traefik' };
const crumbs = (trail, here) => `<nav class="crumbs" aria-label="Breadcrumb"><ol>${trail.map(h => `<li><a href="#${h}">${PAGE[h]}</a>${ic('chev')}</li>`).join('')}<li aria-current="page">${e(here)}</li></ol></nav>`;
const head = (t, p, b = '') => `<div class="head"><div><h1 tabindex="-1">${e(t)}</h1>${p ? `<p class="soft">${e(p)}</p>` : ''}</div>${b ? `<div class="row acts">${b}</div>` : ''}</div>`;
const add = (h, t) => isAdmin() ? `<a class="btn go" href="#${h}">${ic('plus')}${t}</a>` : '';
const changed = c => c ? u.tag(c === 'added' ? 'New, not applied' : 'Edited, not applied', { tone: 'new' }) : '';
const marks = it => [it.readOnly ? u.tag('Read-only', { icon: 'lock' }) : '', protoOf(it) === 'http' ? '' : u.tag(protoOf(it).toUpperCase()), changed(it.change)];
const usedBy = it => it.usedBy.length ? it.usedBy.slice(0, it.usedBy.length > 6 ? 5 : 6).map(bare).join(', ') + (it.usedBy.length > 6 ? ` and ${it.usedBy.length - 5} more` : '') : html`<span class="u-soft">No routes</span>`;
const addButton = (to, label) => isAdmin() ? u.button({ label, icon: 'plus', kind: 'main', to }) : '';
const noteBox = (c, html) => `<div class="note ${c}">${ic(c || 'lock')}<div>${html}</div></div>`;
const problems = (title, list) => String(failed(title, list));
const errors = d => {
  const l = Object.entries(d.err || {}).filter(([k]) => k !== 'all').map(([field, text]) => ({ field, text })).sort((a, b) => (b.field === 'name') - (a.field === 'name'));
  return d.err?.all ? failed(d.err.all.message, d.err.all.problems) : l.length ? u.problems({ title: many(l.length, 'field needs', 'fields need') + ' fixing', items: l }) : '';
};
const extraBox = (d, label) => u.more({ label: 'Advanced YAML', open: !!(d.extra || d.err.extra), body: u.code({ id: 'extra', name: 'extra', label, value: d.extra || '', error: d.err.extra }) });
const day = t => new Date(t).toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' });
const daysTo = t => Math.floor((new Date(t) - Date.now()) / 864e5);

const diffHtml = (a, b) => `<div class="diff">${diff(a, b).map(([s, l]) => `<div class="${{ '+': 'a', '-': 'd', ' ': '' }[s]}">${s === '+' ? '<span class="vh">Added: </span>' : s === '-' ? '<span class="vh">Removed: </span>' : ''}<span aria-hidden="true">${s} </span>${e(l)}</div>`).join('')}</div>`;
const factsOf = (c, side) => {
  const v = c[side];
  if (v && c.certificate) return { Covers: c.certificate.domains, Issuer: c.certificate.issuer, Expires: day(c.certificate.notAfter) };
  return facts(c.kind, v, c[side + 'Addresses'], resolver, isAdmin(), S.D.overview.entryPoints);
};
const none = v => v == null || v === '' || Array.isArray(v) && !v.length;
const CODE = new Set(['Hand-written rule', 'Other settings', 'Settings']);
const factList = f => u.facts(Object.entries(f).filter(([, v]) => !none(v)).map(([k, v]) => [k, [].concat(v).map(x => html`<div class="${CODE.has(k) ? 'u-mono code-line' : ''}">${x}</div>`)]));
const compare = c => {
  const A = factsOf(c, 'before'), B = factsOf(c, 'after');
  const rows = [...new Set([...Object.keys(A), ...Object.keys(B)])].filter(f => JSON.stringify(A[f] ?? '') !== JSON.stringify(B[f] ?? '') && !(none(A[f]) && none(B[f])));
  if (c.before && c.after && !rows.length && !isAdmin()) return soft('Only admins can see what changed.');
  return html`${c.before && c.after ? rows.map(f => u.change({ label: f, before: A[f], after: B[f], mono: CODE.has(f) })) : factList(c.after ? B : A)}${isAdmin() ? u.more({ label: 'Show as YAML', body: u.diff(diff(c.beforeYaml, c.afterYaml)) }) : ''}`;
};

const KINDS = { routers: 'Route', services: 'Service', middlewares: 'Middleware', serversTransports: 'Server transport', options: 'TLS rules', stores: 'TLS store', certificates: 'Certificate' };

export const V = {};
const routeKey = it => `${protoOf(it)}/${it.name}`;
const addrOf = it => it.addresses || it.matches;
const shown = it => addrOf(it)?.length ? showAddr(addrOf(it)[0], protoOf(it)) + (addrOf(it).length > 1 ? ` and ${addrOf(it).length - 1} more` : '') : String(get(it.definition, 'rule') ?? (protoOf(it) === 'udp' ? 'All UDP traffic' : ''));
const epsOf = it => { const l = get(it.definition, 'entryPoints'); return l?.length ? l : S.D.overview.entryPoints.filter(p => p.name !== 'traefik' && (p.protocol === 'udp') === (protoOf(it) === 'udp')).map(p => p.name); };
const redirects = () => S.D.overview.entryPoints.flatMap(p => { const to = S.D.overview.entryPoints.find(q => q.name === p.redirectsTo || p.redirectsTo === ':' + q.port); return to ? [[p.name, to.name]] : []; });

const RANK = { bad: 0, warn: 1, wait: 2, ok: 3 };
const picked = r => counting() ? hitsOf(r, +S.f.per) : null;
const trafficOrder = () => all('routers', S.D.live).sort((a, b) => RANK[a.status.level] - RANK[b.status.level] || (protoOf(a) !== 'http') - (protoOf(b) !== 'http') || (picked(b) || 0) - (picked(a) || 0));
const through = r => `<span class="vh">Middlewares: </span>${mwOf(r).map(e).join(', ')}`;

const BARS = [['5 minutes', 1 / 12], ['hour', 1], ['3 hours', 3], ['6 hours', 6], ['day', 24]];
const agoText = h => h === 0 ? 'now' : h < 1 ? `${Math.round(h * 60)} minutes ago` : h < 48 ? `${many(Math.round(h), 'hour')} ago` : `${Math.round(h / 24)} days ago`;
const nice = v => { const b = 10 ** Math.floor(Math.log10(v)); return [1, 1.2, 1.5, 2, 2.5, 3, 4, 5, 6, 8, 10].map(k => k * b).find(x => x >= v); };
const barText = (n, ago, each) => n < 0 ? `${cap(agoText(ago))}: not counted yet` : `${ago === 0 ? 'Latest ' + each : cap(agoText(ago))}: ${num(n)} ${n === 1 ? 'request' : 'requests'}`;
const share = x => x ? x < .001 ? '<0.1%' : (x * 100).toFixed(1) + '%' : '0%';
const chart = i => {
  const list = S.D.counts.series[i], [each, hours] = BARS[i], top = nice(Math.max(4, ...list)), at = S.bar;
  const texts = list.map((n, k) => barText(n, (list.length - 1 - k) * hours, each));
  return `<p id="read" class="soft" aria-live="polite">${e(texts[at] ?? 'Requests per ' + each)}</p>
 <div id="chart" tabindex="0" role="application" aria-label="Requests per ${each}. Use left and right arrows to read each bar."><span class="ymax" aria-hidden="true">${num(top)}</span><div class="bars">${list.map((n, k) => `<i${k === at ? ' class="on"' : ''}${n < 0 ? ' data-off' : ''} data-t="${e(texts[k])}"><b data-h="${n > 0 ? Math.max(2, n / top * 100) : 0}"></b></i>`).join('')}</div></div>
 <div class="axis" aria-hidden="true"><span>${agoText(list.length * hours)}</span><span>now</span></div>`;
};
const failures = (rows, i) => {
  const list = rows.map(([r, n]) => [r, S.D.counts.failed[r.name]?.[i] ?? 0, n]).filter(x => x[1]).sort((a, b) => b[1] - a[1]), most = list[0]?.[1];
  if (!list.length) return S.D.counts.errors[i] ? '<h2>Server errors by route</h2><p class="soft">Not recorded by route for these errors.</p>' : '';
  return `<h2>Server errors by route</h2><ol class="top failed">${list.map(([r, bad, n]) => `<li><a href="#${id('route', r)}"><span>${e(bare(r.name))}</span><span>${num(bad)}<span class="vh"> server errors,</span> <span class="soft">(${share(bad / n)})</span></span><i aria-hidden="true"><b data-w="${Math.max(1, bad / most * 100)}"></b></i></a></li>`).join('')}</ol>`;
};
const epText = p => `${p.port}${p.protocol === 'udp' ? ' UDP' : ''}`;
const metrics = () => {
  if (!counting()) return `<div class="off">${countsNote()}</div>`;
  const i = +S.f.per, c = S.D.counts, total = c.series[i].reduce((a, n) => a + Math.max(0, n), 0);
  const errs = failures(all('routers', S.D.live).map(r => [r, hitsOf(r, i)]).filter(x => x[1] != null), i);
  return `<div class="dash">
 <div><fieldset class="seg"><legend class="vh">Time shown</legend>${PERIODS.map(([l], k) => `<label><input type="radio" id="mper${k}" name="mper" value="${k}"${i === k ? ' checked' : ''}><span aria-hidden="true">${['1h', '24h', '72h', '7d', '30d'][k]}</span><span class="vh">Last ${l}</span></label>`).join('')}</fieldset>
 <dl class="figs"><div class="big"><dt>Requests</dt><dd>${num(total)}</dd></div><div><dt>Server errors</dt><dd>${share(c.errors[i])}</dd></div><div><dt>Average response</dt><dd>${c.ms[i] < 0 ? 'No data' : num(c.ms[i]) + ' ms'}</dd></div></dl>
 ${short(i) ? `<p class="hint">Counting began ${began()} ago.</p>` : ''}</div>
 <div>${chart(i)}</div>
 ${errs ? `<div class="errs">${errs}</div>` : ''}</div>`;
};
const attention = routes => {
  const bad = routes.filter(r => r.status.level === 'bad' || r.status.level === 'warn');
  return bad.length ? `<div class="attention"><h2>Needs attention</h2><ul class="plist">${bad.map(r => `<li><a class="node s-${r.status.level}" href="#${id('route', r)}"><span class="what"><b>${e(bare(r.name))}</b>${st(stOf(r))}</span></a></li>`).join('')}</ul></div>` : '';
};
const phone = (routes, eps) => {
  const i = +S.f.per, rows = counting() ? routes.map(r => [r, hitsOf(r, i)]).filter(x => x[1] != null).sort((a, b) => b[1] - a[1]) : [], most = Math.max(1, rows[0]?.[1] || 0);
  return `<div class="pm">${rows.length ? `<h2>Busiest routes</h2><ol class="top">${rows.map(([r, n]) => `<li><a href="#${isAdmin() ? 'visitors/' + encodeURIComponent(r.name) : id('route', r)}"><span>${e(bare(r.name))}</span><span>${num(n)}<span class="vh"> requests</span></span><i aria-hidden="true"><b data-w="${n ? Math.max(1, n / most * 100) : 0}"></b></i></a></li>`).join('')}</ol>` : ''}
 <h2>Entry points</h2><ul class="chips">${eps.map(p => `<li class="node"><b>${e(p.name)}</b> <small>${epText(p)}${p.redirectsTo ? ` ${ic('chev')}<span class="vh">redirects to </span>${e(p.redirectsTo.replace(/^:/, ''))}` : ''}</small></li>`).join('')}</ul></div>`;
};

const mwList = (key, routes) => {
  const r = routes[0], p = protoOf(r), mw = mwOf(r), open = S.mwOpen[key], cut = mw.length > 3 && !open, who = routes.map(x => bare(x.name)).join(', ');
  return `<ol aria-label="Middlewares for ${e(who)}, in order">${(cut ? mw.slice(0, 2) : mw).map((m, i) => `<li>${i ? ic('chev') : ''}${find(p, 'middlewares', m) ? `<a href="#${linkTo(`${p}/middlewares`, m)}">${e(m)}</a>` : e(m)}</li>`).join('')}${mw.length > 3 ? `<li><button class="more" data-a="mwmore" data-id="${e(key)}" aria-expanded="${!!open}">${open ? 'Less' : `+${mw.length - 2}`}<span class="vh"> middlewares for ${e(who)}</span></button></li>` : ''}</ol>`;
};
const flow = (routes, eps) => {
  const i = +S.f.per, n = r => counting() ? hitsOf(r, i) : null;
  const still = age() >= 24 ? routes.filter(r => r.status.level === 'ok' && n(r) === 0) : [];
  const quiet = still.length < routes.length ? still : [], visible = S.quiet ? routes : routes.filter(r => !quiet.includes(r));
  const redirected = redirects(), names = new Map(eps.map((p, k) => [p.name, k]));
  const on = r => [...epsOf(r)].sort((a, b) => (names.get(a) ?? eps.length) - (names.get(b) ?? eps.length));
  const groups = new Map();
  for (const r of visible) {
    const key = JSON.stringify([protoOf(r), on(r), mwOf(r)]);
    (groups.get(key) || groups.set(key, []).get(key)).push(r);
  }
  const worst = l => Math.min(...l.map(r => RANK[r.status.level])), sum = l => l.reduce((a, r) => a + (n(r) || 0), 0);
  const list = [...groups].sort(([, a], [, b]) => (protoOf(a[0]) !== 'http') - (protoOf(b[0]) !== 'http') || worst(a) - worst(b) || sum(b) - sum(a));
  const used = new Set(routes.flatMap(on)), folded = new Set(redirected.filter(([from, to]) => from !== to && !used.has(from)).map(([from]) => from)), drawn = new Set();
  const entry = name => {
    if (drawn.has(name)) return '';
    drawn.add(name);
    const p = eps[names.get(name)];
    return `<div class="node${p ? '' : ' bad'}" data-n="e-${e(name)}"><div><b>${e(name)}</b><small>${p ? `Port ${epText(p)}` : 'Missing'}</small></div></div>${redirected.filter(([from, to]) => to === name && from !== name).map(([from]) => `<p class="also">${folded.has(from) ? `${e(from)} ${eps[names.get(from)]?.port ?? ''} redirects here` : `Also receives redirects from ${e(from)}`}</p>`).join('')}`;
  };
  const node = r => {
    const k = e(routeKey(r)), [c, t] = stOf(r), v = n(r), s = svcOf(r);
    return `<li><a class="node s-${c}" data-route="${k}" data-c="${c}" data-ep="${e(JSON.stringify(on(r)))}"${s ? ` data-s="s-${e(s)}"` : ''} href="#${id('route', r)}"><span class="what"><b>${e(bare(r.name))}</b><small${addrOf(r) || !get(r.definition, 'rule') ? '' : ' class="mono"'}>${e(shown(r))}</small>${mwOf(r).length ? `<small class="inmw">${through(r)}</small>` : ''}${c === 'ok' ? `<span class="vh">${e(t)}.</span>` : st(stOf(r))}<span class="vh">${s ? ` Goes to ${e(s)}.` : ''}</span></span>${v == null ? '' : `<span class="rate">${num(v)}<span class="vh"> requests in the last ${PERIODS[i][0]}</span></span>`}</a></li>`;
  };
  const svc = (p, name) => {
    const s = find(p, 'services', name, S.D.live), l = s ? serversOf(s).length : 0, level = s?.status.level, sick = level === 'warn' || level === 'bad';
    const note = !s ? builtIn(name) ? elsewhere(name) : 'Missing' : sick ? s.status.text : get(s.definition, 'loadBalancer') ? many(l, 'server') : cap(Object.keys(s.definition)[0] || '');
    return `<li><div class="node${s ? sick ? ' s-' + level : '' : builtIn(name) ? '' : ' bad'}" data-n="s-${e(name)}"><div><b>${e(name)}</b><small>${e(note)}</small></div></div></li>`;
  };
  const rows = list.map(([key, g]) => `<div class="grp"><div class="cep">${on(g[0]).map(entry).join('')}</div><ul class="crt">${g.map(node).join('')}</ul><div class="cmw">${mwOf(g[0]).length ? `<div class="node chain">${mwList(key, g)}</div>` : ''}</div><ul class="csv">${[...new Set(g.map(svcOf))].filter(Boolean).map(s => svc(protoOf(g[0]), s)).join('')}</ul></div>`).join('');
  const rest = eps.filter(p => !drawn.has(p.name) && !folded.has(p.name)).map(p => entry(p.name)).join('');
  return `<section class="wide" aria-labelledby="mh"><h2 id="mh" class="vh">Where traffic goes</h2>
 <div id="fm"><svg aria-hidden="true"></svg>
 <div class="fhead" aria-hidden="true"><span>Entry point</span><span class="rh">Route${counting() ? `<span>Requests, ${['1h', '24h', '72h', '7d', '30d'][i]}</span>` : ''}</span><span class="cmw">Middlewares</span><span>Service</span></div>
 ${rows}${rest ? `<div class="grp"><div class="cep">${rest}</div></div>` : ''}</div>
 ${quiet.length ? `<button class="quietb" data-a="quiet" aria-expanded="${!!S.quiet}">${S.quiet ? 'Hide' : 'Show'} ${many(quiet.length, 'quiet route')}</button>` : ''}</section>`;
};

V.overview = () => {
  const routes = trafficOrder(), eps = S.D.overview.entryPoints.filter(p => p.name !== 'traefik' || routes.some(r => (get(r.definition, 'entryPoints') || []).includes(p.name)));
  const h = '<h1 class="vh" tabindex="-1">Overview</h1>';
  if (!routes.length) return h + `<div class="empty"><h2>No routes yet</h2>${add('new-route', 'Add route')}</div>`;
  return h + `<div class="ov">${attention(routes)}${metrics()}${flow(routes, eps)}${phone(routes, eps)}</div>`;
};

export const PERIODS = [['1 hour', 1], ['24 hours', 24], ['72 hours', 72], ['7 days', 168], ['30 days', 720]];
const counting = () => S.D.counts.state === 'on';
const num = n => n.toLocaleString();
const hitsOf = (it, i) => protoOf(it) !== 'http' || it.change === 'added' ? null : S.D.counts.routes[it.name]?.[i] ?? 0;
const age = () => S.D.counts.since ? (Date.now() - new Date(S.D.counts.since)) / 36e5 : 0;
const short = i => age() < PERIODS[i][1];
const began = () => { const h = age(); return h < 1 ? 'less than an hour' : h < 48 ? many(Math.floor(h), 'hour') : many(Math.floor(h / 24), 'day'); };
export const shortText = () => short(+S.f.per) ? `Counting began ${began()} ago, so this is less than ${PERIODS[+S.f.per][0]}.` : '';
const countsNote = () => {
  const c = S.D.counts;
  if (c.state === 'on') return `<p class="soft gap-b" id="short">${shortText()}</p>`;
  if (c.state === 'broken') return noteBox('warn', `<p><b>Request counts can't be read.</b> ${e(c.error)}</p>`);
  return isAdmin() ? noteBox('', '<p>Request counts are off.</p><a class="btn" href="#request-counts">Turn on</a>') : '';
};
const hitSide = it => {
  if (!counting() || !it) return '';
  const box = body => u.section({ title: 'Requests', body });
  if (protoOf(it) !== 'http') return box(html`<p class="u-soft">Only web routes are counted.</p>`);
  if (it.change === 'added') return box(html`<p class="u-soft">Counting starts when you apply.</p>`);
  return box(html`${u.facts(PERIODS.map(([l], i) => [html`Last ${l}${short(i) ? html`<sup aria-hidden="true">*</sup>${u.hidden(', incomplete')}` : ''}`, html`<span class="u-num">${num(hitsOf(it, i))}</span>`]))}${PERIODS.some((_, i) => short(i)) ? html`<p class="u-hint">* Counting began ${began()} ago.</p>` : ''}`);
};
const LEVELS = { ok: 'Working', warn: 'Warning', bad: 'Not working', wait: 'Not checked yet' };
const rowMenu = (it, screen, more = []) => u.menu({ id: 'm-' + it.kind.replace('/', '-') + '-' + it.name.replace(/[^\w-]/g, c => '_' + c.charCodeAt(0)), label: 'Actions for ' + it.name, small: true, items: [
  { label: it.readOnly ? 'View' : 'Edit', icon: it.readOnly ? 'eye' : 'edit', to: id(screen, it) }, ...more,
  ...(it.readOnly ? [] : ['-', { label: 'Delete', icon: 'bin', tone: 'bad', act: 'remove', data: { kind: it.kind, name: it.name } }]),
] });
const listing = ({ key, title, one, screen, items, columns, text, level, value, row, more, tools = '', under = '', plus }) => {
  const l = S.lists[key], per = new Map();
  if (!columns.some(c => c.id === l.sort.by)) l.sort = { by: 'name', dir: 1 };
  if (level) for (const it of items) per.set(level(it), (per.get(level(it)) || 0) + 1);
  const kinds = level ? Object.keys(LEVELS).filter(k => k !== 'ok' && per.get(k) || l.levels.includes(k)) : [], long = items.length > 8 || tools || l.q || l.levels?.length;
  const { rows, page } = u.slice(items.filter(it => !l.levels?.length || l.levels.includes(level(it))), { q: l.q, text, sort: l.sort, value: (it, k) => k === 'name' ? it.name : value(it, k), page: l.page, size: 50 });
  l.found = page.total;
  return String(html`<div class="listing"><div class="listbar"><h1 tabindex="-1">${title}</h1>${items.length && long ? html`<div class="finds" role="search">${u.search({ id: 'q', label: `Search ${key}`, value: l.q, data: { list: key } })}${kinds.length ? u.chips({ id: 'levels', label: 'Status', value: l.levels, options: kinds.map(k => ({ value: k, label: LEVELS[k], count: per.get(k) || 0 })) }) : ''}${tools}</div>` : ''}${plus}</div>${under}${u.table({
    id: key, label: title, of: one, sort: l.sort, brief: items.length <= 8, page: page.pages > 1 ? page : null,
    empty: items.length ? u.empty({ title: `No ${key} match`, act: u.button({ label: 'Clear filters', act: 'clear' }) }) : u.empty({ title: `No ${key} yet` }),
    columns: [...columns, { id: 'act', label: isAdmin() ? 'Actions' : 'Open', act: true }],
    rows: rows.map(it => { const r = row(it), [first, ...rest] = r.cells; return { id: it.kind + '/' + it.name, name: it.name, to: id(screen, it), tone: ['warn', 'bad'].includes(r.level) ? r.level : '', after: r.after || marks(it), under: r.under, cells: [first, ...rest, isAdmin() ? rowMenu(it, screen, more?.(it)) : u.icon('chev', 's')] }; }),
  })}</div>`);
};
const noHttps = r => protoOf(r) !== 'udp' && !get(r.definition, 'tls') && !(protoOf(r) === 'http' && entryTls(S.D.overview.entryPoints, get(r.definition, 'entryPoints')));
V.routes = () => listing({
  key: 'routes', title: 'Routes', one: 'route', screen: 'route', items: all('routers'), plus: addButton('new-route', 'Add route'), level: r => r.status.level,
  columns: [{ id: 'name', label: 'Route', sort: true }, { id: 'addr', label: 'Address', sort: true, phone: 'bare' }, { id: 'svc', label: 'Service', lead: 'to', sort: true, phone: 'lead' }, ...(counting() ? [{ id: 'hits', label: 'Requests', sort: true, num: true, phone: 'side' }] : [])],
  text: r => `${r.name} ${shown(r)} ${get(r.definition, 'rule') ?? ''} ${svcOf(r)}`, value: (r, k) => ({ addr: shown, svc: svcOf, hits: r => hitsOf(r, +S.f.per) ?? -1 })[k](r),
  tools: counting() ? u.select({ id: 'fper', label: 'Count requests over', bare: true, options: PERIODS.map(([l], i) => ({ value: i, label: 'Last ' + l })), value: S.f.per }) : '', under: raw(countsNote()),
  more: r => protoOf(r) === 'http' && r.change !== 'added' ? [{ label: "Who's requesting", icon: 'ppl', to: 'visitors/' + encodeURIComponent(r.name) }] : [],
  row: r => {
    const n = counting() ? hitsOf(r, +S.f.per) : 0;
    return { level: r.status.level, after: [...marks(r), noHttps(r) ? u.tag('No HTTPS') : ''], under: r.status.level === 'ok' ? '' : u.status(r.status.level, r.status.text),
      cells: [r.name, addrOf(r) ? addrOf(r).map(a => html`<div>${showAddr(a, protoOf(r))}</div>`) : html`<code>${shown(r)}</code>`, svcOf(r), ...(counting() ? [n == null ? html`<span class="u-soft">Not counted</span>` : num(n)] : [])] };
  },
});

const serverState = (s, u) => { const v = s.serverStatus?.[u]; return !get(get(s.definition, 'loadBalancer'), 'healthCheck') ? ['wait', 'Not checked'] : !v ? ['wait', 'First check pending'] : v === 'UP' ? ['ok', 'Up'] : ['bad', 'Down']; };
const health = s => {
  if (!get(s.definition, 'loadBalancer')) return { level: 'ok', html: html`<span class="u-soft">Not checked</span>` };
  const l = serversOf(s), states = l.map(x => serverState(s, x)), down = states.filter(x => x[0] === 'bad').length, wait = states.find(x => x[0] === 'wait');
  if (down) return { down, level: down === l.length ? 'bad' : 'warn', html: u.status(down === l.length ? 'bad' : 'warn', l.length === 1 ? 'Down' : `${down} of ${l.length} down`) };
  return { down, level: 'ok', html: wait || !l.length ? html`<span class="u-soft">${wait ? wait[1] : 'No servers'}</span>` : u.status('ok', 'Up') };
};
const HEALTH = { ok: 2, warn: 1, bad: 0 };
V.services = () => listing({
  key: 'services', title: 'Services', one: 'service', screen: 'service', items: all('services').filter(s => s.source !== 'internal'), plus: addButton('new-service', 'Add service'), level: s => health(s).level,
  columns: [{ id: 'name', label: 'Service', sort: true }, { id: 'servers', label: 'Servers', phone: 'bare' }, { id: 'health', label: 'Health', sort: true, phone: 'side' }, { id: 'used', label: 'Used by', phone: 'lead' }],
  text: s => `${s.name} ${serversOf(s).join(' ')} ${s.usedBy.join(' ')}`, value: s => HEALTH[health(s).level],
  row: s => {
    const l = serversOf(s), h = health(s);
    return { level: h.level, cells: [s.name, get(s.definition, 'loadBalancer') ? html`<ul class="srv">${l.map(x => { const [c, t] = serverState(s, x); return html`<li><span class="u-mono">${x}</span>${l.length > 1 && h.down && c !== 'wait' ? u.status(c, t) : ''}</li>`; })}</ul>` : html`<span class="u-soft">${cap(Object.keys(s.definition)[0] || 'Empty')}</span>`, h.html, usedBy(s)] };
  },
});

const mwSum = it => {
  const d = middlewareForm(it), v = d.v;
  if (d.type === 'yaml') return html`<code>${yaml(Object.values(it.definition)[0] || {}).trim().split('\n').slice(0, 2).join(', ')}</code>`;
  return {
    headers: () => [v.stsSeconds && 'HTTPS enforced', v.frameDeny && 'no framing', v.contentTypeNosniff && 'no type guessing', d.extra && 'custom headers'].filter(Boolean).join(', '),
    compress: () => 'Gzip, Brotli and Zstandard', rateLimit: () => `${v.average || 'No limit'} a second${v.burst ? ', bursts of ' + v.burst : ''}`,
    stripPrefix: () => lines(v.prefixes).join(', '), ipAllowList: () => lines(v.sourceRange).join(', '),
    redirectScheme: () => v.permanent ? 'Permanent' : 'Temporary', basicAuth: () => many(lines(v.users).length, 'user'), errors: () => v.status,
  }[d.type]();
};
V.middlewares = () => listing({
  key: 'middlewares', title: 'Middlewares', one: 'middleware', screen: 'middleware', items: all('middlewares').filter(m => m.source !== 'internal'), plus: addButton('new-middleware', 'Add middleware'),
  columns: [{ id: 'name', label: 'Name', sort: true }, { id: 'what', label: 'What it does', sort: true, phone: 'bare' }, ...(isAdmin() ? [{ id: 'set', label: 'Settings', phone: 'bare' }] : []), { id: 'used', label: 'Used by', phone: 'lead' }],
  text: m => `${m.name} ${mwLabel(m)} ${m.usedBy.join(' ')}`, value: mwLabel,
  row: m => ({ cells: [m.name, mwLabel(m), ...(isAdmin() ? [mwSum(m)] : []), usedBy(m)] }),
});

const FROM = c => c.source === 'file' ? 'Uploaded certificate' : c.source === 'unknown' ? c.issuer || 'Traefik' : resolver(c.source);
const expiry = c => {
  if (!c.notAfter) return c.error ? ['bad', u.status('bad', c.source === 'file' ? "Can't be read" : 'Not issued')] : ['', u.status('wait', 'Not issued yet')];
  const n = daysTo(c.notAfter), life = (new Date(c.notAfter) - new Date(c.notBefore)) / 864e5, tone = n < 0 ? 'bad' : c.error || n < 14 ? 'warn' : '';
  return [tone, html`<div>${u.status(tone || 'ok', n < 0 ? 'Expired' : 'In ' + many(n, 'day'))}<div class="u-hint">${day(c.notAfter)}</div>${u.meter({ label: `${many(Math.max(0, n), 'day')} of ${Math.round(life)} left`, value: n, max: life, tone })}</div>`];
};
export const tlsRules = () => { const l = S.D.draft['tls/options'] || []; return l.some(o => o.name === 'default') ? l : [{ name: 'default', kind: 'tls/options', definition: {}, usedBy: [], unset: true }, ...l]; };
V.certificates = () => {
  const edit = isAdmin(), tlsTo = o => edit && !o.readOnly ? 'tls-rules/' + encodeURIComponent(o.name) : '';
  return String(html`<div class="listing"><div class="listbar"><h1 tabindex="-1">Certificates</h1>${addButton('upload-certificate', 'Upload certificate')}</div>${u.table({
    id: 'certificates', label: 'Certificates', empty: u.empty({ title: 'No certificates yet' }),
    columns: [{ id: 'covers', label: 'Covers' }, { id: 'from', label: 'Comes from', phone: 'bare' }, { id: 'expires', label: 'Expires' }, { id: 'used', label: 'Used by' }, { id: 'act', label: 'Actions', act: true }],
    rows: S.D.certificates.map(c => { const [tone, left] = expiry(c); return { id: c.id, tone, after: changed(c.change), under: c.error ? u.status(tone, c.error) : '', cells: [
      c.domains.length ? c.domains.map(d => html`<div>${d}</div>`) : c.id, FROM(c), left, usedBy(c),
      c.source === 'file' ? edit && !c.readOnly ? u.button({ label: 'Replace', small: true, to: 'replace-certificate/' + encodeURIComponent(c.id), attrs: { 'aria-label': `Replace certificate for ${c.domains[0] || c.id}` } }) : html`<span class="u-soft">Read-only</span>` : html`<span class="u-soft">${!c.notAfter ? '' : c.error ? 'Renewal failing' : c.source === 'unknown' ? '' : 'Renews itself'}</span>`] }; }),
  })}${u.section({ title: 'TLS rules', end: edit ? u.button({ label: 'Add TLS rules', icon: 'plus', to: 'new-tls-rules' }) : '', body: u.table({
    id: 'tls-rules', label: 'TLS rules', columns: [{ id: 'name', label: 'Name' }, { id: 'min', label: 'Oldest version allowed' }, { id: 'sni', label: 'Unknown domains' }, { id: 'used', label: 'Used by' }, { id: 'act', label: 'Open', act: true }],
    rows: tlsRules().map(o => { const f = tlsForm(o.name, o.definition); return { id: o.name, to: tlsTo(o), after: changed(o.change), cells: [o.name, tlsName(f.min), f.sni ? 'Refused' : 'Get the default certificate', usedBy(o), tlsTo(o) ? u.icon('chev', 's') : ''] }; }),
  }) })}</div>`);
};

V.changes = () => {
  const { changes: p, lastApplied: last } = S.D, from = PAGE[S.from] ? S.from : 'overview', edit = isAdmin();
  return String(u.page(html`${trailOf([from], 'Review changes')}${u.heading({ title: p.length ? `Review ${many(p.length, 'change')}` : 'No pending changes' })}<div class="u-form reviewed">${S.applyError ? failed(S.applyError.message, S.applyError.problems) : ''}${p.map(c => {
    const name = c.certificate ? c.certificate.domains[0] || c.name : c.name;
    return u.section({ title: `${KINDS[c.kind.split('/')[1]]} ${name}: ${c.action}`, end: edit ? u.button({ label: 'Discard', act: 'drop', data: { kind: c.kind, id: c.name }, attrs: { 'aria-label': 'Discard change to ' + name } }) : '',
      body: html`<p class="u-soft">By ${c.by}</p>${c.conflict ? u.note({ tone: 'warn', body: c.conflict }) : ''}${compare(c)}` });
  })}<div class="u-save">${p.length && edit ? u.button({ label: `Apply ${many(p.length, 'change')}`, kind: 'main', act: 'apply' }) : ''}${u.button({ label: p.length ? 'Keep for later' : 'Back', act: 'leave' })}${!p.length && last && edit ? html`${u.button({ label: 'Undo last apply', act: 'undo', data: { id: last.id } })}<span class="u-soft">${last.by}, ${new Date(last.at).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })}</span>` : ''}</div></div>`));
};

const inherited = d => d.proto === 'http' && d.tls === 'off' ? entryTls(S.D.overview.entryPoints, d.ep) : undefined;
const certsFor = d => d.tls === 'off' && !inherited(d) ? [] : [...new Set(d.addr.flatMap(a => { const m = S.D.certificates.filter(c => c.notAfter && c.domains.some(x => covers(x, a.host))); return m.slice(0, 1); }))];
export const routeFlow = d => {
  const open = d.custom != null || d.addr.some(a => a.host === '*' && d.proto === 'http'), c = open ? [] : certsFor(d), svc = find(d.proto, 'services', d.svc), known = svc || builtIn(d.svc), udp = d.proto === 'udp';
  const from = inherited(d), pending = d.tls !== 'file' && (!from || from.certResolver);
  return u.path({ label: 'Path of a request', steps: [
    [d.ep.length ? d.ep.map(port).join(' and ') : 'Any entry point', 'Arrives on'],
    ...(udp ? [] : [[d.custom != null ? d.custom || 'No rule yet' : d.addr.map(a => showAddr(a, d.proto) || 'No address yet').join(' or '), 'Matches', d.custom != null ? !d.custom : d.addr.some(a => !a.host), d.custom != null]]),
    ...(d.tls === 'off' && !from || udp ? [] : [[c.length ? 'Certificate for ' + c.flatMap(x => x.domains).join(', ') : open ? 'The certificate that fits the address' : get(d.tlsRest, 'passthrough') ? 'The service itself' : pending ? 'A new certificate, requested on apply' : from ? 'Traefik\'s default certificate' : 'No uploaded certificate covers this address', 'Secured by', !c.length && d.tls === 'file' && !open && !get(d.tlsRest, 'passthrough')]]),
    ...d.mw.map(m => { const it = find(d.proto, 'middlewares', m); return [m, it || builtIn(m) ? it ? mwLabel(it) : elsewhere(m) : 'This middleware is missing', !it && !builtIn(m)]; }),
    [d.svc || 'No service chosen', svc ? get(svc.definition, 'loadBalancer') ? 'Answered by ' + many(serversOf(svc).length, 'server') : 'Answered by' : known ? elsewhere(d.svc) : d.svc ? 'This service does not exist' : 'Choose where visitors go', !known],
  ].map(([label, note, bad, mono]) => ({ label, note, bad, mono })) });
};
const wants = (d, type) => d.custom == null ? d.addr[0].also.map(condition).find(c => c.type === type && !c.not) : undefined;
export const tryUrl = d => {
  if (d.tryv != null) return d.tryv;
  const a = d.addr[0]; if (d.custom != null || !a.host) return '';
  const path = ['prefix', 'exact'].includes(a.match) ? a.path : (wants(d, 'Path') || wants(d, 'PathPrefix'))?.values[0] || '/';
  const query = a.also.map(condition).filter(c => c.type === 'Query' && !c.not && c.key).map(c => `${encodeURIComponent(c.key)}=${encodeURIComponent(c.values[0] || '')}`).join('&');
  return (d.tls === 'off' && !inherited(d) ? 'http://' : 'https://') + (a.host === '*' ? wants(d, 'Host')?.values[0] || 'any.example.com' : a.host.replace('*', 'any')) + path + (query ? '?' + query : '');
};
export const tryAs = d => ({
  method: d.trym ?? (wants(d, 'Method')?.values[0] || 'GET'), ip: d.tryip ?? (wants(d, 'ClientIP')?.values[0] || '').split('/')[0],
  headers: d.tryh ?? (d.custom == null ? d.addr[0].also.map(condition).filter(c => c.type === 'Header' && !c.not && c.key).map(c => `${c.key}: ${c.values[0] || ''}`).join('\n') : ''),
});
export const tryResult = (r, me) => {
  const says = t => html`<p class="u-soft">${t}</p>`;
  if (!r) return says('Enter an address.');
  if (r.error) return u.status('bad', r.error);
  const [a, b] = r.matches;
  if (!a) return html`${u.status('bad', 'No route matches')}${says('Visitors would see a 404 page.')}`;
  if (a.name === me) return html`${u.status('ok', 'This route answers')}${b ? says(`${b.name} also matches, but its priority is lower (${b.priority} against ${a.priority}).`) : ''}`;
  return html`${u.status('warn', bare(a.name) + ' answers instead')}${says(r.matches.some(h => h.name === me) ? `Both match, and ${a.name} has the higher priority (${a.priority}).` : 'This route does not match that address.')}`;
};
const tryMore = d => { const t = tryAs(d); return u.more({ label: 'Request details', open: d.custom == null && d.addr.some(a => a.also.length), body: html`<div class="u-stack"><div class="u-two">${u.text({ id: 'trym', label: 'Method', value: t.method })}${u.text({ id: 'tryip', label: 'Visitor IP', value: t.ip })}</div>${u.area({ id: 'tryh', label: 'Headers, one on each line', rows: 2, mono: true, placeholder: 'X-Name: value', value: t.headers })}</div>` }); };
const side = d => html`${d.isNew ? '' : hitSide(find(d.proto, 'routers', d.id))}${u.section({ title: 'Path of a request', body: html`<div id="flow">${routeFlow(d)}</div>` })}
 ${d.proto === 'http' ? u.section({ title: 'Test an address', body: html`${u.text({ id: 'try', label: 'Web address', mode: 'url', value: tryUrl(d) })}${tryMore(d)}<div class="result" id="tryout" role="status" data-keep></div>` }) : ''}
 ${isAdmin() ? u.more({ label: 'Traefik configuration', body: u.block({ id: 'yml', label: 'Generated YAML', body: routeYaml(d) }) }) : ''}`;

const PROTO = { http: 'Web (HTTP)', tcp: 'Other (TCP)', udp: 'Other (UDP)' };
const again = { r: '' };
const nameAndType = (d, label, protos) => d.isNew ? html`<div class="u-two">${u.text({ id: 'name', name: 'name', label, value: d.name, error: d.err.name })}${u.select({ id: 'proto', name: 'proto', label: 'Traffic type', options: from(protos), value: d.proto, data: again })}</div>` : '';
const conditionRow = (d, i, c, j) => {
  const k = `c${i}-${j}`, f = `addr.${i}.also.${j}.`, [label, hint] = CONDITIONS[c.type], n = `condition ${j + 1} of address ${i + 1}`, keyed = isKeyed(c.type), regex = /regex$/.test(label);
  return html`<div class="cond${keyed ? ' keyed' : ''}" role="group" aria-label="${label}, ${n}">${u.select({ id: k + 't', name: f + 'type', aria: `Type, ${n}`, options: conditionsFor(d.proto).map(t => ({ value: t, label: CONDITIONS[t][0] })), value: c.type, data: again })}
 ${u.select({ id: k + 'n', name: f + 'not', aria: `Is or is not, ${n}`, options: from(regex ? { is: 'matches', not: "doesn't match" } : { is: 'is', not: 'is not' }), value: c.not })}
 ${keyed ? u.text({ id: k + 'k', name: f + 'key', aria: `Name, ${n}`, value: c.key, placeholder: c.type.startsWith('Header') ? 'X-Name' : 'name', error: d.err[k + 'k'] }) : ''}${u.text({ id: k + 'v', name: f + 'value', aria: `Value, ${n}`, value: c.value, placeholder: hint, error: d.err[k + 'v'] })}</div>`;
};
const addressRow = (d, a, i) => {
  const tcp = d.proto === 'tcp', regex = a.match === 'regex';
  return html`<div class="address${tcp ? ' tcp' : ''}" role="group" aria-label="Address ${i + 1}">${u.text({ id: 'h' + i, name: `addr.${i}.host`, label: 'Domain', mode: 'url', value: a.host, placeholder: tcp && d.tls === 'off' ? '*' : 'app.example.com or *', error: d.err['h' + i] })}
 ${tcp ? '' : html`${u.select({ id: 'm' + i, name: `addr.${i}.match`, label: 'Paths', options: from(MATCH), value: a.match, data: again })}${a.match === 'all' ? '' : u.text({ id: 'p' + i, name: `addr.${i}.path`, label: regex ? 'Pattern' : 'Path', value: a.path, placeholder: regex ? '^/item/[0-9]+$' : '/shop', error: d.err['p' + i] })}`}
 <div class="conds">${u.list({ id: 'conds-' + i, label: `Conditions of address ${i + 1}`, move: false, quiet: true, add: 'Add condition', items: a.also.map((c, j) => ({ id: String(j), name: `condition ${j + 1} of address ${i + 1}`, body: conditionRow(d, i, c, j) })) })}</div></div>`;
};
const addressBox = d => d.custom != null
  ? u.section({ title: 'Rule', end: u.button({ label: 'Use address fields', small: true, act: 'simple' }), body: u.area({ id: 'custom', name: 'custom', aria: 'Rule', mono: true, value: d.custom, error: d.err.custom }) })
  : u.section({ title: 'Addresses', end: u.button({ label: 'Write the rule by hand', small: true, act: 'custom' }), body: html`${u.list({ id: 'addresses', label: 'Addresses', move: false, tall: true, least: 1, add: 'Add address', items: d.addr.map((a, i) => ({ id: String(i), name: `address ${i + 1}`, body: addressRow(d, a, i) })) })}
 <div><p class="u-hint">Resulting rule</p><p class="rule u-mono" id="rulep">${rule(d)}</p></div>` });
const mwNote = (d, m) => builtIn(m) ? elsewhere(m) : mwLabel(find(d.proto, 'middlewares', m));
const routeBody = d => {
  const E = d.err, udp = d.proto === 'udp', svcs = S.D.draft[d.proto + '/services'] || [], mws = (S.D.draft[d.proto + '/middlewares'] || []).map(m => m.name), eps = entryPoints(d);
  const options = [...svcs.map(s => ({ value: s.name, label: s.name, note: serversOf(s)[0] })), ...(d.svc && !svcs.some(s => s.name === d.svc) ? [{ value: d.svc, label: d.svc, note: builtIn(d.svc) ? elsewhere(d.svc) : 'Missing' }] : [])];
  const tls = [...new Set([...S.D.overview.resolvers.map(r => 'r:' + r.name), ...(d.tls.startsWith('r:') ? [d.tls] : []), 'file', 'off'])], off = inherited({ ...d, tls: 'off' }), rules = tlsRules();
  const choice = [...mws, ...d.mw.filter(m => !mws.includes(m))];
  return u.split({ label: 'Route preview', side: side(d), main: u.form({ id: 'form', body: html`${nameAndType(d, 'Route name', PROTO)}
 ${udp ? '' : addressBox(d)}
 ${u.combo({ id: 'svc', name: 'svc', label: 'Service', options, value: d.svc, placeholder: 'Choose a service', none: 'No service matches', error: E.svc })}
 ${udp ? '' : html`${u.choices({ id: 'tls', name: 'tls', label: 'HTTPS', inline: true, options: tls.map(v => ({ value: v, label: v === 'file' ? 'Uploaded certificate' : v !== 'off' ? resolver(v.slice(2)) : off ? 'From entry point ' + off.name : 'Off' })), value: d.tls, data: again })}
 ${d.tls === 'off' ? '' : u.select({ id: 'opt', name: 'opt', label: 'TLS rules', options: [...rules.map(o => ({ value: o.name, label: `${o.name}: ${tlsName(get(o.definition, 'minVersion'))} or newer` })), ...(rules.some(o => o.name === d.opt) ? [] : [d.opt])], value: d.opt })}
 ${u.section({ title: 'Middlewares', body: html`${d.mw.length ? u.list({ id: 'chain', label: 'Middlewares, in order', items: d.mw.map(m => ({ id: m, label: m, note: mwNote(d, m) })) }) : ''}${choice.length ? u.combo({ id: 'mw', name: 'mw', label: 'Add a middleware', many: true, quiet: true, options: choice.map(m => ({ value: m, label: m, note: mwNote(d, m) })), value: d.mw, placeholder: 'Search middlewares', none: 'No middleware matches', data: again }) : html`<p class="u-soft">No middlewares yet.</p>`}` })}`}
 ${u.choices({ id: 'ep', name: 'ep', label: 'Entry points', many: true, inline: true, options: eps.map(p => ({ value: p.name, label: p.name, note: p.port ? 'Port ' + p.port : '' })), value: d.ep, error: E.ep, data: again, hint: eps.length ? '' : S.D.overview.connected ? `Traefik has no ${d.proto.toUpperCase()} entry points.` : "Traefik can't be reached, so its entry points aren't listed." })}
 ${udp ? '' : u.text({ id: 'prio', name: 'prio', label: 'Priority', number: true, short: true, value: d.prio, placeholder: `Automatic (${rule(d).length})`, error: E.prio })}
 ${extraBox(d, 'Extra router settings')}
 ${u.saveBar({ save: 'Save route', remove: d.isNew ? '' : 'Delete route', sure: null })}` }) });
};

const serviceBody = d => {
  const E = d.err, http = d.proto === 'http', known = STRATEGIES[d.strategy] ? STRATEGIES : { ...STRATEGIES, [d.strategy]: d.strategy };
  return editForm(d, 'Save service', html`${nameAndType(d, 'Service name', PROTO)}
 ${d.yaml != null ? u.code({ id: 'yaml', name: 'yaml', label: 'Service settings', value: d.yaml, error: E.yaml }) : html`${u.section({ title: 'Servers', body: u.list({ id: 'servers', label: 'Servers', move: false, least: 1, add: 'Add server', items: d.servers.map((s, i) => ({ id: String(i), name: `server ${i + 1}`, body: u.text({ id: 'u' + i, name: `servers.${i}.url`, aria: `Server ${i + 1}`, mono: true, value: s.url, placeholder: http ? 'http://10.0.0.5:8080' : '10.0.0.5:5432', error: E['u' + i] }) })) }) })}
 ${http ? html`${u.text({ id: 'sc', name: 'check', label: 'Health check path', value: d.check, placeholder: '/healthz', error: E.sc })}${u.select({ id: 'ss', name: 'strategy', label: 'Share requests by', options: from(known), value: d.strategy })}${u.check({ id: 'sk', name: 'sticky', label: 'Keep each visitor on the same server', on: d.sticky })}` : ''}
 ${extraBox(d, 'Extra loadBalancer settings')}${d.isNew ? u.buttons(u.button({ label: 'Write it as YAML', act: 'asyaml', small: true })) : ''}`}`, d.isNew ? '' : 'Delete service');
};
const pageBody = d => d.html == null ? waiting() : html`<div class="page"><div>${u.code({ id: 'html', name: 'html', lang: 'html', lines: 20, label: 'Page HTML', value: d.html, error: d.err.html })}<p class="u-hint"><code>{{status}}</code> and <code>{{message}}</code> become the error's code and name.</p></div><div class="u-field"><b>Preview</b><div id="shown" data-keep></div></div></div>`;
const middlewareField = (d, [k, label, t]) => {
  const o = { id: 'v-' + k, name: 'v.' + k, label, value: d.v[k], error: d.err['v-' + k] };
  return t === 'bool' ? u.check({ ...o, on: d.v[k], value: null }) : t === 'list' ? u.area({ ...o, mono: true, hint: k === 'users' ? 'New passwords are stored scrambled.' : '' }) : t === 'codes' ? u.text({ ...o, placeholder: '404, 500-599' }) : u.text({ ...o, number: true, short: true });
};
const middlewareBody = d => {
  const T = TYPES[d.type], code = d.type === 'yaml', page = d.type === 'errors';
  return u.form({ id: 'form', wide: page, body: html`${nameAndType(d, 'Middleware name', { http: PROTO.http, tcp: PROTO.tcp })}
 ${d.isNew && d.proto === 'http' && !code ? u.select({ id: 'type', name: 'type', label: 'What it does', options: Object.entries(TYPES).map(([value, v]) => ({ value, label: v[0] })), value: d.type, data: again }) : ''}
 ${d.proto === 'http' ? u.buttons(u.button({ label: 'Code', icon: 'code', small: true, pressed: code, act: 'codemode' })) : ''}
 ${T ? html`${T[1].length ? T[1].map(f => middlewareField(d, f)) : html`<p class="u-soft">Nothing to set up.</p>`}${page ? pageBody(d) : ''}${extraBox(d, `Extra ${d.type} settings`)}` : u.code({ id: 'yaml', name: 'yaml', label: 'Middleware settings', value: d.yaml || '', error: d.err.yaml })}
 ${u.saveBar({ save: 'Save middleware', remove: d.isNew ? '' : 'Delete middleware', sure: null })}` });
};
const certBody = d => editForm(d, 'Save certificate', html`${d.id ? html`<p class="u-soft">Now covers ${d.domains.join(', ')}</p>` : ''}${u.file({ id: 'cc', label: 'Certificate file', accept: '.pem,.crt,.cer', error: d.err.cc })}${u.file({ id: 'ck', label: 'Private key file', accept: '.pem,.key', error: d.err.ck })}`, d.id ? 'Delete certificate' : '');
const tlsBody = d => editForm(d, 'Save TLS rules', html`${d.isNew ? u.text({ id: 'name', name: 'name', label: 'Name', value: d.name, error: d.err.name }) : ''}${u.select({ id: 'om', name: 'min', label: 'Oldest version allowed', options: from({ ...(/1[01]$/.test(d.min) ? { [d.min]: tlsName(d.min) } : {}), VersionTLS12: 'TLS 1.2', VersionTLS13: 'TLS 1.3' }), value: d.min })}${u.check({ id: 'os', name: 'sni', label: 'Refuse visitors asking for an unknown domain', on: d.sni })}${extraBox(d, 'Extra TLS settings')}`, d.isNew || d.unset || d.id === 'default' ? '' : 'Delete TLS rules');
const ROLES = { viewer: 'Viewer: can only look', admin: 'Admin: can do everything' };
const from = o => Object.entries(o).map(([value, label]) => ({ value, label }));
const editForm = (d, save, body, remove) => u.form({ id: 'form', body: html`${body}${u.saveBar({ save, remove, sure: null })}` });
const personBody = d => editForm(d, 'Add person', html`${u.text({ id: 'name', name: 'name', label: 'Name', value: d.name, error: d.err.name })}${u.text({ id: 'email', name: 'email', label: 'Email', type: 'email', value: d.email, error: d.err.email })}${u.choices({ id: 'role', name: 'role', label: 'Role', options: from(ROLES), value: d.role })}`);

const FORMATS = { discord: 'Discord', ntfy: 'ntfy', json: 'Other (JSON)' };
const HOOK_URL = { discord: ['Webhook URL', 'https://discord.com/api/webhooks/…'], ntfy: ['Topic address', 'https://ntfy.sh/your-topic'], json: ['Webhook URL', 'https://example.com/hook'] };
const hookBody = d => editForm(d, 'Add webhook', html`${u.select({ id: 'format', name: 'format', label: 'Type', options: from(FORMATS), value: d.format, data: { r: '' } })}${u.text({ id: 'url', name: 'url', label: HOOK_URL[d.format][0], type: 'url', value: d.url, placeholder: HOOK_URL[d.format][1] })}${d.format === 'discord' ? '' : u.secret({ id: 'token', name: 'token', label: 'Access token', optional: true, value: d.token })}${u.text({ id: 'name', name: 'name', label: 'Name', optional: true, value: d.name })}`);

const allRoutes = () => all('routers').map(r => [routeKey(r), r.name, r]);
const needs = p => [...p.middlewares, ...(p.local ? ['Local addresses only'] : [])];
const breaksNote = it => it?.breaks?.length ? u.note({ tone: 'warn', body: it.breaks.map(b => html`<p>${b.message}${isAdmin() ? html` <a href="#policy/${encodeURIComponent(b.policy)}">See policy${u.hidden(' for this route')}</a>` : ''}</p>`) }) : '';
export const breachList = r => String(!r ? html`<p class="u-soft">Choose what routes need to check them.</p>` : r.error ? html`<p class="u-soft">${r.error}</p>`
  : !r.breaches.length ? u.status('ok', 'Every route follows it')
    : html`${u.status('warn', many(r.breaches.length, 'route breaks it', 'routes break it'))}<ul class="broken">${r.breaches.map(b => html`<li><a class="u-any" href="#${linkTo(b.kind, b.route)}">${b.route}</a></li>`)}</ul>`);
const policyBody = d => {
  const E = d.err, on = d.all ? d.except : d.chosen, routes = allRoutes().map(([value, label, r]) => ({ value, label, note: shown(r) }));
  const lost = on.filter(k => !routes.some(r => r.value === k)).map(k => ({ value: k, label: k.split('/').slice(1).join('/'), note: 'Missing' }));
  const known = new Map(all('middlewares').map(m => [m.name, mwLabel(m)]));
  for (const m of all('routers').flatMap(mwOf)) if (m.includes('@') && !known.has(m)) known.set(m, elsewhere(m));
  for (const m of d.mw) if (!known.has(m)) known.set(m, 'Missing');
  return u.split({ label: 'Check', side: u.section({ title: 'Right now', body: html`<div id="breaks" role="status" data-keep></div>` }), main: editForm(d, 'Save policy', html`${u.text({ id: 'name', name: 'name', label: 'Name', value: d.name, error: E.name })}
 ${u.choices({ id: 'all', name: 'all', label: 'Applies to', inline: true, options: [{ value: '1', label: 'Every route' }, { value: '', label: 'Only chosen routes' }], value: d.all, data: { r: '' } })}
 ${u.combo({ id: 'routes', name: 'routes', label: d.all ? 'Except' : 'Routes', optional: !!d.all, many: true, options: [...routes, ...lost], value: on, placeholder: 'Search routes', none: 'No route matches', error: E.routes })}
 ${u.combo({ id: 'mw', name: 'mw', label: 'Each route needs one of', many: true, options: [...known].sort(([a], [b]) => a < b ? -1 : 1).map(([value, note]) => ({ value, label: value, note })), value: d.mw, placeholder: 'Search middlewares', none: 'No middleware matches', error: E.mw })}
 ${u.check({ id: 'local', name: 'local', label: 'Or local addresses only', on: d.local })}`, d.isNew ? '' : 'Delete policy') });
};
V.policies = () => {
  if (!isAdmin()) return adminOnly('policies', 'see this');
  const { on, rules } = S.D.policies, live = all('routers', S.D.live), names = p => p.routes.map(k => k.split('/').slice(1).join('/')).join(', ');
  const rows = rules.map(p => {
    const l = live.filter(r => r.breaks?.some(b => b.policy === p.id));
    return { id: p.id, name: p.name, to: 'policy/' + encodeURIComponent(p.id), tone: on && l.length ? 'warn' : '', cells: [p.name, p.all ? 'Every route' + (p.routes.length ? ` except ${names(p)}` : '') : names(p), needs(p).join(', '),
      !on ? soft('Off') : !S.D.overview.connected ? soft('Not checked') : l.length ? u.status('warn', many(l.length, 'route breaks it', 'routes break it')) : u.status('ok', 'Followed'), u.icon('chev', 's')] };
  });
  return inSettings('policies', u.section({ title: 'Route policies', end: u.button({ label: 'Add policy', icon: 'plus', kind: 'main', to: 'new-policy' }), body: !rules.length ? u.empty({ title: 'No policies yet', body: 'A policy says what routes must have, such as a sign-in middleware.' }) : html`${u.toggle({ id: 'polon', label: 'Use policies', on })}
 ${u.table({ id: 'policies', label: 'Route policies', columns: [{ id: 'name', label: 'Policy' }, { id: 'to', label: 'Applies to' }, { id: 'needs', label: 'Needs one of' }, { id: 'now', label: 'Now' }, { id: 'act', label: 'Open', act: true }], rows })}
 <p class="u-hint">Edits that break a policy are refused here. Changes made to the files by hand show a warning.</p>` }));
};

const readOnly = (it, extra) => {
  const body = html`<div class="u-stack">${it.readOnly ? u.note({ body: it.readOnly }) : ''}${factList(facts(it.kind, it.definition, addrOf(it), resolver, isAdmin(), S.D.overview.entryPoints))}${isAdmin() ? u.more({ label: 'Show as YAML', body: u.block({ id: 'asyml', label: 'YAML', body: it.yaml }) }) : ''}</div>`;
  return extra ? u.split({ main: body, side: extra, label: 'Route preview' }) : body;
};
const editing = (what, form) => (proto, name) => {
  const it = find(proto, what, name);
  if (!it) return null;
  if (it.long && S.full?.of !== it.kind + '/' + it.name) return { loading: it };
  const whole = it.long ? S.full.it : it;
  return whole.readOnly || !isAdmin() ? { it: whole, readOnly: true } : { ...form(whole), id: whole.name, it: whole };
};
export const SCREENS = [
  { re: /^new-route$/, list: 'routes', kind: 'routers', admin: 1, make: blankRoute, title: () => 'Add route', body: routeBody },
  { re: /^route\/(\w+)\/(.+)$/, list: 'routes', kind: 'routers', make: editing('routers', routeForm), title: d => d.id, body: routeBody },
  { re: /^new-service$/, list: 'services', kind: 'services', admin: 1, make: () => ({ isNew: true, name: '', proto: 'http', servers: [{ url: '', rest: {} }], check: '', checkRest: {}, strategy: 'wrr', sticky: false, extra: '', err: {} }), title: () => 'Add service', body: serviceBody },
  { re: /^service\/(\w+)\/(.+)$/, list: 'services', kind: 'services', make: editing('services', serviceForm), title: d => d.id, body: serviceBody },
  { re: /^new-middleware$/, list: 'middlewares', kind: 'middlewares', admin: 1, make: () => ({ isNew: true, name: '', proto: 'http', type: 'headers', v: {}, extra: '', err: {} }), title: () => 'Add middleware', body: middlewareBody },
  { re: /^middleware\/(\w+)\/(.+)$/, list: 'middlewares', kind: 'middlewares', make: editing('middlewares', middlewareForm), title: d => d.id, body: middlewareBody },
  { re: /^upload-certificate$/, list: 'certificates', kind: 'certificates', admin: 1, make: () => ({ isNew: true, err: {} }), title: () => 'Upload certificate', body: certBody },
  { re: /^replace-certificate\/(.+)$/, list: 'certificates', kind: 'certificates', admin: 1, make: n => { const c = S.D.certificates.find(c => c.id === n && !c.readOnly); return c && { id: n, domains: c.domains, err: {} }; }, title: () => 'Replace certificate', body: certBody },
  { re: /^new-tls-rules$/, list: 'certificates', kind: 'options', admin: 1, make: () => ({ isNew: true, name: '', min: 'VersionTLS12', sni: false, extra: '', err: {} }), title: () => 'Add TLS rules', body: tlsBody },
  { re: /^tls-rules\/(.+)$/, list: 'certificates', kind: 'options', admin: 1, make: n => { const o = tlsRules().find(o => o.name === n && !o.readOnly); return o && { ...tlsForm(n, o.definition), unset: o.unset }; }, title: d => `Edit ${d.id} TLS rules`, body: tlsBody },
  { re: /^new-policy$/, list: 'policies', kind: 'policy', admin: 1, make: () => ({ isNew: true, name: '', all: '1', except: [], chosen: [], mw: [], local: false, err: {} }), title: () => 'Add policy', body: policyBody },
  { re: /^policy\/(.+)$/, list: 'policies', kind: 'policy', admin: 1, make: i => { const p = S.D.policies.rules.find(p => p.id === i); return p && { id: i, name: p.name, all: p.all ? '1' : '', except: p.all ? p.routes : [], chosen: p.all ? [] : p.routes, mw: p.middlewares, local: p.local, err: {} }; }, title: () => 'Edit policy', body: policyBody },
  { re: /^new-webhook$/, list: 'alerts', admin: 1, make: () => ({ isNew: true, name: '', format: 'discord', url: '', token: '', err: {} }), title: () => 'Add webhook', body: hookBody },
  { re: /^new-person$/, list: 'access', admin: 1, make: () => ({ isNew: true, name: '', email: '', role: 'viewer', err: {} }), title: () => 'Add person', body: personBody },
];
export const screenOf = v => { for (const c of SCREENS) { const m = (v || '').match(c.re); if (m) return { ...c, args: m.slice(1).map(x => { try { return decodeURIComponent(x); } catch { return x; } }) }; } return null; };
export const form = () => S.forms[S.view];
const trailOf = (trail, here) => u.crumbs(trail.map(to => ({ to, label: PAGE[to] })), here);
export const screen = c => {
  const show = (title, body, end) => String(u.page(html`${trailOf(['access', 'alerts', 'policies'].includes(c.list) ? ['preferences', c.list] : [c.list], title.here ?? title)}${u.heading({ title: title.head ?? title, end })}${body}`));
  const allowed = !(c.admin && !isAdmin()), d = allowed && (S.forms[S.view] ||= c.make(...c.args)), route = c.kind === 'routers';
  if (!d) { delete S.forms[S.view]; return show('Not found', html`<p class="u-soft">${allowed ? 'It may have been deleted or renamed.' : 'Your role does not allow this.'}</p>`); }
  if (d.loading) { delete S.forms[S.view]; return show(bare(d.loading.name), waiting()); }
  const broken = route && d.it ? breaksNote(find(protoOf(d.it), 'routers', d.it.name)) : '';
  if (d.readOnly) { delete S.forms[S.view]; return show(bare(d.it.name), html`${broken}${readOnly(d.it, route && protoOf(d.it) === 'http' ? side(asRoute(d.it)) : '')}`); }
  const t = c.title(d), web = d.id && route && d.proto === 'http', own = web && d.id === S.D.overview.self;
  return show({ here: t, head: d.id && d.id === t ? 'Edit ' + bare(t) : t }, html`${own ? u.note({ tone: 'warn', title: 'This route serves this page.', body: 'If you lose access, the change is undone after 60 seconds.' }) : ''}${broken}${errors(d)}${c.body(d)}`,
    web && isAdmin() ? u.button({ label: "Who's requesting", to: 'visitors/' + encodeURIComponent(d.id) }) : '');
};
export const asRoute = it => { const d = routeForm(it); return { ...d, svc: svcOf(it), mw: mwOf(it), id: it.name }; };

const soft = t => html`<span class="u-soft">${t}</span>`;
const waiting = () => u.loading({ rows: 3 });
const settingsPages = () => [['preferences', 'Display', 'eye'], ['sessions', 'Sessions', 'door'], ['phones', 'Phones', 'keyi'], ['passkeys', 'Passkeys', 'lock'], ...(isAdmin() ? [['access', 'People and sign-in', 'ppl'], ['failed-sign-ins', 'Failed sign-ins', 'bad'], ['policies', 'Route policies', 'shield'], ['alerts', 'Alerts', 'belli'], ['plugins', 'Plugins', 'plug'], ['assist', 'Assist', 'spark'], ...(S.D.canUpdate ? [['updates', 'Updates', 'up']] : []), ['restart', 'Restart Traefik', 'wait']] : [])];
const inSettings = (cur, body) => String(html`<div class="settings">${u.heading({ title: 'Settings' })}${u.nav({ label: 'Settings', across: true, on: cur, items: settingsPages().map(([to, label, icon]) => ({ to, label, icon })) })}${body}</div>`);
V.preferences = () => inSettings('preferences', html`<div class="u-form">${u.segments({ id: 'zoom', label: 'Zoom', bare: false, options: ['80', '90', '100', '115', '130'].map(value => ({ value, label: value + '%' })), value: S.prefs.zoom })}
 <div>${u.toggle({ id: 'contrast', label: 'Stronger contrast', on: S.prefs.contrast })}${u.toggle({ id: 'motion', label: 'Less motion', on: S.prefs.motion })}</div>
 <p class="u-soft">${S.D.version} · <a href="${S.D.source}" target="_blank" rel="noopener">Source code</a> · AGPL-3.0</p></div>`);
const ago = t => {
  if (!t) return 'Never';
  const m = (Date.now() - new Date(t)) / 6e4, f = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' });
  return m < 5 ? 'Active now' : m < 60 ? f.format(-Math.round(m), 'minute') : m < 1440 ? f.format(-Math.round(m / 60), 'hour') : f.format(-Math.round(m / 1440), 'day');
};
const SHORT = { viewer: 'Viewer', admin: 'Admin' };
const minutes = n => n % 60 ? many(n, 'minute') : many(n / 60, 'hour');
const adminOnly = (cur, what) => inSettings(cur, soft(`Only admins can ${what}.`));
const remove = (act, id, what) => u.button({ label: 'Remove', sure: 'Confirm', act, small: true, data: { id }, attrs: { 'aria-label': `Remove ${what}` } });
const ACTIONS = { id: 'act', label: 'Actions', act: true };
V.access = () => {
  if (!isAdmin()) return adminOnly('access', 'see this');
  const P = S.people, C = S.settings, l = S.link;
  const rows = () => P.map(p => { const me = p.id === S.D.me.id; return { id: p.id, name: p.name, cells: [
    html`${p.name}${me ? html` <span class="u-soft u-light">(you)</span>` : ''}<div class="u-hint">${p.email}</div>`,
    me ? SHORT[p.role] : u.select({ id: 'role-' + p.id, label: `Role for ${p.name}`, bare: true, short: true, options: from(SHORT), value: p.role, data: { role: p.id } }),
    p.ready ? 'Password and TOTP' + (p.passkeys ? `, ${many(p.passkeys, 'passkey')}` : '') : soft('Not set up yet'), ago(p.lastActive),
    u.buttons(u.button({ label: 'New link', act: 'reset', small: true, data: { id: p.id }, attrs: { 'aria-label': `New setup link for ${p.name}` } }), me ? '' : remove('delperson', p.id, p.name))] }; });
  return inSettings('access', html`${u.section({ title: 'People', end: u.button({ label: 'Add person', icon: 'plus', kind: 'main', to: 'new-person' }), body: !P || !C ? waiting() : html`${l ? html`<div id="link" tabindex="-1">${u.note({ tone: 'key', body: u.text({ id: 'linkv', label: `Setup link for ${l.name}`, hint: 'Send it to them privately. It works once, for 3 days.', value: l.url, fixed: true, mono: true, copy: true }) })}</div>` : ''}
 ${u.table({ id: 'people', label: 'People', columns: [{ id: 'name', label: 'Name' }, { id: 'role', label: 'Role' }, { id: 'with', label: 'Signs in with' }, { id: 'seen', label: 'Last active' }, ACTIONS], rows: rows() })}` })}
 ${P && C ? u.section({ title: 'Sign-in rules', body: html`<div class="u-form"><div class="u-two">${u.select({ id: 'idle', label: 'Sign out after no activity for', options: [...new Set([15, 30, 240, C.idleMinutes])].sort((a, b) => a - b).map(n => ({ value: n, label: minutes(n) })), value: C.idleMinutes })}
 ${pickRule('tries', 'Wrong tries before a wait', { 3: 3, 5: 5, 10: 10 }, C.signIn.tries)}${pickRule('waitMinutes', 'Length of the wait', { 5: '5 minutes', 15: '15 minutes', 60: '1 hour' }, C.signIn.waitMinutes)}</div>
 <div>${checkRule('remember', 'Give browsers that signed in before their own tries', C.signIn.remember)}${checkRule('limitPerson', 'After 50 wrong passwords for one person, make new browsers wait', C.signIn.limitPerson)}</div>${addressNote(C.address)}</div>` }) : ''}`);
};
const pickRule = (k, label, list, v) => u.select({ id: 'rule-' + k, label, options: from(v in list ? list : { ...list, [v]: v }), value: v, data: { rule: k } });
const checkRule = (k, label, on) => u.toggle({ id: 'rule-' + k, label, on, data: { rule: k } });
const HIDDEN = {
  untrusted: "The manager doesn't trust the proxy in front of it. Set <code>TRUSTED_PROXIES</code> to that proxy's network.",
  proxy: "Traefik doesn't trust the proxy in front of it. Add that proxy to <code>forwardedHeaders.trustedIPs</code> on the entry point.",
  docker: "This looks like Docker's own address.",
};
const addressNote = a => a.problem ? u.note({ tone: 'warn', title: `Visitors may all look like ${a.yours}, so they share one limit.`, body: raw(HIDDEN[a.problem]) }) : html`<p class="u-hint">Your address here is <span class="u-mono u-any">${a.yours}</span>.</p>`;
const MISSED = { password: 'Wrong password', code: 'Right password, wrong code', passkey: 'Passkey refused', pairing: 'Wrong phone code', account: 'No account for this email', blocked: 'Made to wait' };
V['failed-sign-ins'] = () => {
  if (!isAdmin()) return adminOnly('failed-sign-ins', 'see this');
  const l = S.failed, C = S.settings;
  if (!l || !C) return inSettings('failed-sign-ins', u.section({ title: 'Failed sign-ins', body: waiting() }));
  const who = x => x.several ? soft('Several') : x.name ? html`${x.name}${x.known ? '' : html`<div class="u-hint">No such person</div>`}` : soft('Not given');
  const { rows, page } = u.slice(l, { page: S.lists.failed.page, size: 50 });
  return inSettings('failed-sign-ins', html`${C.address.problem ? addressNote(C.address) : ''}
 ${u.section({ title: 'Failed sign-ins', end: l.length ? u.button({ label: 'Clear list', sure: 'Confirm', act: 'clearfailed' }) : '', body: u.table({
    id: 'failed', label: 'Failed sign-ins', of: 'entry', page: page.pages > 1 ? page : null, empty: u.empty({ title: C.signIn.keepDays ? 'No failed sign-ins' : 'The list is off' }),
    columns: [{ id: 'who', label: 'Address' }, { id: 'name', label: 'Username' }, { id: 'why', label: 'What happened' }, { id: 'when', label: 'When' }, { id: 'n', label: 'Times', num: true, phone: 'side' }],
    rows: rows.map((x, i) => ({ id: `${x.address}-${x.why}-${x.name || i}`, cells: [html`<span class="u-mono u-light">${x.address}</span>`, who(x), x.why === 'code' ? u.status('warn', MISSED.code) : MISSED[x.why] || x.why, html`<time datetime="${x.last}" title="${new Date(x.last).toLocaleString()}">${since(x.last)}</time>`, num(x.n)] })),
  }) })}
 <div class="u-form"><div class="u-two">${pickRule('keepDays', 'Keep the list for', { 0: 'Off', 7: '7 days', 30: '30 days', 90: '90 days' }, C.signIn.keepDays)}${pickRule('alertAfter', 'Send an alert after', { 0: 'Never', 10: '10 in 15 minutes', 20: '20 in 15 minutes', 50: '50 in 15 minutes' }, C.signIn.alertAfter)}</div><p class="u-hint">Goes to your <a href="#alerts">webhooks</a> and phones.</p></div>`);
};
V.sessions = () => {
  const l = S.sessions;
  if (!l) return inSettings('sessions', u.section({ title: 'Signed in', body: waiting() }));
  const phones = many(l.phones, 'phone'), secret = (id, label, autocomplete, hint) => u.secret({ id, label, hint, attrs: { autocomplete } });
  return inSettings('sessions', html`${u.section({ title: 'Signed in', body: u.table({
    id: 'sessions', label: 'Signed in', columns: [{ id: 'app', label: 'Browser' }, { id: 'at', label: 'Address' }, { id: 'made', label: 'Signed in' }, { id: 'seen', label: 'Last used' }, ACTIONS],
    rows: l.sessions.map(x => { const app = x.agent ? appOf(x.agent) : 'Unknown browser'; return { id: x.id, cells: [html`${app}${x.current ? html` <span class="u-soft u-light">(this one)</span>` : ''}`, x.address ? html`<span class="u-mono">${x.address}</span>` : soft('Not recorded'), since(x.created), x.current ? 'just now' : since(x.seen),
      x.current ? '' : u.button({ label: 'Sign out', act: 'endsession', small: true, data: { id: x.id }, attrs: { 'aria-label': `Sign out ${app}, ${x.address}` } })] }; }),
  }) })}
 ${u.section({ title: 'Sign out everywhere', body: html`<div>${u.check({ id: 'endhere', label: 'This browser too' })}${l.phones ? u.check({ id: 'endphones', label: `Remove my ${phones} too` }) : ''}</div>${u.buttons(u.button({ label: 'Sign out everywhere', sure: 'Confirm', act: 'endall' }))}` })}
 ${l.password ? u.section({ title: 'Change password', body: u.form({ id: 'passf', body: html`<div id="passerr" data-keep></div>${secret('pold', 'Current password', 'current-password')}${secret('pnew', 'New password', 'new-password', 'At least 12 characters. Signs out your other browsers.')}${l.phones ? u.check({ id: 'passphones', label: `Remove my ${phones} too` }) : ''}${u.buttons(u.button({ label: 'Change password', kind: 'main', type: 'submit' }))}` }) }) : ''}`);
};
const since = t => {
  const m = Math.round((Date.now() - new Date(t)) / 6e4), f = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' });
  return m < 1 ? 'just now' : m < 60 ? f.format(-m, 'minute') : m < 1440 ? f.format(-Math.round(m / 60), 'hour') : f.format(-Math.round(m / 1440), 'day');
};
const lastSent = h => !h.sent ? soft('Nothing sent since the last restart') : h.error ? html`${u.status('bad', 'Failed ' + since(h.sent))}<div class="u-hint u-any">${h.error}</div>` : u.status('ok', 'Sent ' + since(h.sent));
V.alerts = () => {
  if (!isAdmin()) return adminOnly('alerts', 'see this');
  const l = S.hooks;
  return inSettings('alerts', u.section({ title: 'Webhooks', end: u.button({ label: 'Add webhook', icon: 'plus', kind: 'main', to: 'new-webhook' }), body: html`<p class="u-soft">Sent when a certificate is about to expire or fails to renew, a route or server goes down, or Traefik can't be reached, and again when it's fixed.</p>${!l ? waiting() : u.table({
    id: 'hooks', label: 'Webhooks', empty: u.empty({ title: 'No webhooks yet' }), columns: [{ id: 'name', label: 'Name' }, { id: 'type', label: 'Type' }, { id: 'at', label: 'Address' }, { id: 'last', label: 'Last message' }, ACTIONS],
    rows: l.map(h => ({ id: h.id, cells: [h.name, FORMATS[h.format], html`<span class="u-mono">${h.address}</span>`, html`<div>${lastSent(h)}</div>`, u.buttons(u.button({ label: 'Send test', act: 'testhook', small: true, data: { id: h.id }, attrs: { 'aria-label': `Send a test to ${h.name}` } }), remove('delhook', h.id, h.name))] })),
  })}` }));
};
V.phones = () => {
  const l = S.phones, p = S.pair;
  return inSettings('phones', u.section({ title: 'Phones', end: u.button({ label: 'Add phone', icon: 'plus', kind: 'main', act: 'addphone' }), body: html`${p ? html`<div id="pair" tabindex="-1">${u.note({ tone: 'key', body: html`In the Traefik Manager app, choose <b>Scan a QR code</b>. The code works once, for 5 minutes.<img class="qr" src="${p.qr}" alt="QR code that signs in the app" width="220" height="220">`, act: u.buttons(html`<a class="u-btn u-plain" href="${p.link}">Open in the app on this phone</a>`, u.button({ label: 'Done', act: 'donephone' })) })}</div>` : ''}${!l ? waiting() : u.table({
    id: 'phones', label: 'Phones', empty: u.empty({ title: 'No phones yet' }), columns: [{ id: 'name', label: 'Name' }, { id: 'who', label: 'Person' }, { id: 'seen', label: 'Last used' }, ACTIONS],
    rows: l.map(x => ({ id: x.id, cells: [x.name, x.person, since(x.seen), remove('delphone', x.id, x.name)] })),
  })}` }));
};
V.passkeys = () => {
  const l = S.passkeys, can = l?.available && window.PublicKeyCredential;
  return inSettings('passkeys', u.section({ title: 'Passkeys', end: can ? u.button({ label: 'Add passkey', icon: 'plus', kind: 'main', act: 'addpasskey' }) : '', body: !l ? waiting() : html`${can ? '' : u.note({ tone: 'off', body: l.available ? "This browser can't use passkeys here." : 'Passkeys need the panel to be on https with a domain name.' })}${l.passkeys.length || can ? u.table({
    id: 'passkeys', label: 'Passkeys', empty: u.empty({ title: 'No passkeys yet' }), columns: [{ id: 'name', label: 'Saved in' }, { id: 'made', label: 'Added' }, { id: 'seen', label: 'Last used' }, ACTIONS],
    rows: l.passkeys.map(x => ({ id: x.id, cells: [x.name, day(x.created), x.used ? since(x.used) : 'Never', remove('delpasskey', x.id, `${x.name}, added ${day(x.created)}`)] })),
  }) : ''}` }));
};
export const pluginId = v => v?.match(/^plugin\/([a-z0-9-]+)$/)?.[1];
V.plugins = () => {
  if (!isAdmin()) return adminOnly('plugins', 'see this');
  const l = S.plugins;
  return inSettings('plugins', u.section({ title: 'Plugins', body: !l ? waiting() : html`${u.table({
    id: 'plugins', label: 'Plugins', empty: u.empty({ title: 'No plugins yet' }), columns: [{ id: 'name', label: 'Name' }, { id: 'type', label: 'Type' }, { id: 'v', label: 'Version' }, { id: 'now', label: 'Status', phone: 'side' }, { id: 'act', label: 'Open', act: true }],
    rows: l.map(p => ({ id: p.id, to: 'plugin/' + p.id, cells: [p.name, p.type === 'sign-in' ? 'Sign-in' : '', p.version, !p.reachable ? u.status('bad', 'Not reachable') : p.on ? u.status('ok', 'On') : u.status('off', 'Off'), u.icon('chev', 's')] })),
  })}<p class="u-hint">Add plugins in your compose file.</p>` }));
};
const pluginField = (f, o) => u[f.kind === 'secret' ? 'secret' : 'text']({ id: 'pf-' + f.key, label: f.label, type: f.kind === 'url' ? 'url' : 'text', saved: f.saved, required: f.required, value: o.settings[f.key], data: { pf: f.key } });
export const pluginPage = id => {
  const d = S.plugin?.plugin.id === id ? S.plugin : null, name = d ? d.plugin.name : id;
  const page = body => String(html`<div class="settings">${u.crumbs([{ to: 'preferences', label: 'Settings' }, { to: 'plugins', label: 'Plugins' }], name)}${u.heading({ title: name })}${body}</div>`);
  if (!isAdmin()) return page(soft('Only admins can see this.'));
  if (!d) return page(waiting());
  const o = S.pform ||= { on: d.plugin.on, settings: Object.fromEntries(d.fields.map(f => [f.key, f.value])) };
  return page(u.form({ id: 'plugf', body: html`<div id="perr"></div>${d.plugin.reachable ? '' : u.note({ tone: 'warn', body: 'The plugin is not reachable, so it can only be turned off.' })}${u.toggle({ id: 'pon', label: 'Turn on', on: o.on })}${d.fields.map(f => pluginField(f, o))}
 ${d.plugin.reachable ? u.text({ id: 'pback', label: 'Redirect address to give your provider', value: d.callback, fixed: true, mono: true, copy: true }) : ''}${u.saveBar({ save: 'Save plugin', to: 'plugins' })}` }));
};
const AI = { anthropic: 'Anthropic', gemini: 'Google Gemini', openai: 'Other (OpenAI compatible)' };
export const AI_MODEL = { anthropic: 'claude-opus-5-6', gemini: 'gemini-helium', openai: '' };
const AI_MODELS = { anthropic: ['claude-opus-5-6', 'claude-sonnet-5-6', 'claude-haiku-5-5'], gemini: ['gemini-helium', 'gemini-4-hydrogen', 'gemini-4-neon', 'gemini-4-carbon'], openai: [] };
V.assist = () => {
  if (!isAdmin()) return adminOnly('assist', 'see this');
  const was = S.assist, page = body => inSettings('assist', u.section({ title: 'Assist', body: html`<p class="u-soft">Explains warnings and errors in Traefik's log, and what to do about them.</p>${body}` }));
  if (!was) return page(waiting());
  const o = S.aform ||= { on: was.on, provider: was.provider, address: was.address, model: was.model || AI_MODEL[was.provider], key: '' }, other = o.provider === 'openai';
  const model = { id: 'amodel', label: 'Model', value: o.model, data: { af: 'model' } };
  return page(u.form({ id: 'assistf', body: html`<div id="aerr"></div>${u.toggle({ id: 'aon', label: 'Turn on', on: o.on, data: { af: 'on' } })}
 ${u.select({ id: 'aprov', label: 'Provider', options: from(AI), value: o.provider, data: { af: 'provider' } })}
 ${other ? u.text({ id: 'aaddr', label: 'Address', type: 'url', value: o.address, placeholder: 'https://api.openai.com/v1', data: { af: 'address' } }) : ''}
 ${u.secret({ id: 'akey', label: 'API key', optional: other, value: o.key, saved: was.hasKey && was.provider === o.provider && was.address === o.address, data: { af: 'key' } })}
 ${other ? u.text(model) : u.combo({ ...model, free: true, options: AI_MODELS[o.provider] })}
 <p class="u-hint">An entry is only sent when you press Ask Assist on it. Domains, IP addresses, emails and anything that looks like a secret are masked first.</p>
 ${u.buttons(u.button({ label: 'Save', kind: 'main', type: 'submit' }), was.model ? html`<span class="u-end">${u.button({ label: 'Remove key and settings', sure: 'Confirm', kind: 'danger', act: 'delassist' })}</span>` : '')}` }));
};
V['request-counts'] = () => {
  const trail = crumbs(['routes'], PAGE['request-counts']) + head(PAGE['request-counts']);
  if (!isAdmin()) return trail + '<p class="soft">Only admins can do this.</p>';
  const p = S.setup, r = S.restart || {};
  const state = r.state === 'restarting' ? st(['wait', 'Restarting Traefik']) : r.state === 'running' ? st(['ok', 'Traefik is running again. Counting has started.']) : '';
  const body = r.state === 'restarting' || r.state === 'running' ? '<div class="row"><a class="btn" href="#routes">Back to routes</a></div>'
    : !p ? '<p class="soft" role="status">Loading</p>' : p.error ? problems(p.error)
      : `<h2>Changes to Traefik's main config file</h2>${diffHtml(p.before, p.after)}<p>Traefik restarts, so your sites stop answering for a few seconds.</p><div class="save"><button class="go" data-a="countson">Apply and restart Traefik</button><a class="btn" href="#routes">Cancel</a></div>`;
  return trail + `<div class="form"><div id="rstate" role="status">${state}</div>${r.state === 'failed' ? problems(r.error) : ''}${body}</div>`;
};

export const visitsOf = v => { const m = (v || '').match(/^visitors(?:\/(.*))?$/); if (!m) return null; try { return decodeURIComponent(m[1] || ''); } catch { return m[1]; } };
const APPS = [[/forgejo-runner|act_runner/i, 'Forgejo or Gitea runner'], [/^git\//i, 'git'], [/netbird/i, 'NetBird'], [/immich.*android/i, 'Immich on Android'], [/immich.*ios/i, 'Immich on iOS'], [/^curl\//i, 'curl'], [/^wget/i, 'Wget'], [/^grpc-go/i, 'gRPC client'], [/^go-http-client/i, 'Go program'], [/^python/i, 'Python script'], [/bot|crawler|spider/i, 'Bot']];
const BROWSERS = [[/Edg(e|A|iOS)?\//, 'Edge'], [/OPR\//, 'Opera'], [/Vivaldi\//, 'Vivaldi'], [/(Firefox|FxiOS)\//, 'Firefox'], [/(Chrome|CriOS)\//, 'Chrome'], [/Safari\//, 'Safari']];
const SYSTEMS = [[/Android/, 'Android'], [/iPhone|iPad/, 'iOS'], [/Windows/, 'Windows'], [/Mac OS X/, 'macOS'], [/Linux/, 'Linux']];
const appOf = ua => {
  if (!ua) return 'No app name';
  if (/^Mozilla\//.test(ua) && !/bot|crawler|spider/i.test(ua)) { const b = BROWSERS.find(x => x[0].test(ua)), o = SYSTEMS.find(x => x[0].test(ua)); if (b) return b[1] + (o ? ' on ' + o[1] : ''); }
  return APPS.find(x => x[0].test(ua))?.[1] || ua.split(/[\/ ]/)[0];
};
const seg = (name, legend, list, cur) => `<fieldset class="seg"><legend class="vh">${legend}</legend>${list.map(([v, l]) => `<label><input type="radio" id="${name}-${v}" name="${name}" value="${v}"${v === cur ? ' checked' : ''}><span>${l}</span></label>`).join('')}</fieldset>`;
const visitRows = v => {
  const byApp = S.vis.by === 'app', groups = new Map();
  for (const r of v.rows) {
    const app = appOf(r.agent), key = byApp ? app : r.address + ' ' + r.agent;
    const g = groups.get(key) || { key, title: byApp ? app : r.address, sub: byApp ? '' : app + (r.local ? ' · your network' : ''), n: 0, errors: 0, agent: r.agent, paths: new Map(), from: new Map() };
    g.n += r.n; g.errors += r.errors; g.from.set(r.address, (g.from.get(r.address) || 0) + r.n);
    for (const p of r.paths) { const k = p.status + ' ' + p.path; g.paths.set(k, { ...p, n: (g.paths.get(k)?.n || 0) + p.n }); }
    groups.set(key, g);
  }
  const list = [...groups.values()].sort((a, b) => b.n - a.n), most = Math.max(1, list[0]?.n || 0);
  const line = (a, b, n) => `<div class="hit"><span class="mono any">${e(a)}</span><span>${b}</span><span>${num(n)}</span></div>`;
  return `<ol class="vl">${list.map(g => `<li><details data-k="${e(g.key)}"><summary><b class="any">${e(g.title)}</b><span class="n">${num(g.n)}<span class="vh"> requests</span></span><small>${e(byApp ? many(g.from.size, 'address', 'addresses') : g.sub)}</small><small>${g.errors ? many(g.errors, 'error') : ''}</small><i aria-hidden="true"><b data-w="${Math.max(1, g.n / most * 100)}"></b></i></summary><div class="more">${byApp ? `<h3>Addresses</h3>${[...g.from].sort((a, b) => b[1] - a[1]).map(([a, n]) => line(a, '', n)).join('')}` : `<h3>Sent as</h3><p class="mono any">${e(g.agent || 'Nothing')}</p>`}<h3>Most requested</h3>${[...g.paths.values()].sort((a, b) => b.n - a.n).slice(0, 5).map(p => line(p.path, p.status, p.n)).join('')}</div></details></li>`).join('')}</ol>${v.more ? `<p class="hint">${many(v.more, 'quieter visitor')} not listed.</p>` : ''}`;
};
V.visitors = route => {
  const v = S.visits, shownRoute = v?.route || route, it = shownRoute && find('http', 'routers', shownRoute);
  const trail = crumbs(['overview'], shownRoute || 'Visitors');
  if (!isAdmin()) return trail + head('Visitors') + '<p class="soft">Only admins can see this.</p>';
  const r = S.restart || {};
  if (r.state === 'restarting') return trail + head('Turn on visitor details') + `<div id="rstate" role="status">${st(['wait', 'Restarting Traefik'])}</div>`;
  if (!v) return trail + head('Visitors') + '<p class="soft" role="status">Loading</p>';
  if (v.state === 'broken') return trail + head('Visitors') + problems(v.error);
  if (v.state === 'off') {
    const p = S.setup || {};
    return trail + head('Turn on visitor details') + `<div class="form"><div id="rstate" role="status"></div>${r.state === 'failed' ? problems(r.error) : ''}<p>Keeps each visitor's address, app and paths for 7 days. Only admins see it.</p>${p.error ? problems(p.error) : `<h2>Changes to Traefik's main config file</h2>${diffHtml(p.before, p.after)}<p>Traefik restarts, so your sites stop answering for a few seconds.</p><div class="save"><button class="go" data-a="visitson">Apply and restart Traefik</button><a class="btn" href="#overview">Cancel</a></div>`}</div>`;
  }
  const pick = v.domains.some(d => d.name === v.domain) || !v.domain ? v.domains : [...v.domains, { name: v.domain }];
  return trail + `<div class="head"><div><h1 tabindex="-1">Who's requesting</h1></div>${it ? `<div class="row acts"><a class="btn" href="#${id('route', it)}">Edit route</a></div>` : ''}</div><div class="visits">
 ${v.broken ? noteBox('warn', `<p><b>Visitor details can't be read.</b> ${e(v.broken[0].toUpperCase() + v.broken.slice(1))}.</p>`) : ''}${v.unable ? noteBox('warn', `<p><b>The access log isn't being emptied, so it keeps growing.</b> ${e(v.unable)}</p>`) : ''}
 ${pick.length ? `<div class="f"><label for="vdom">Domain</label><select id="vdom">${v.domain ? '' : '<option value="">Choose a domain</option>'}${pick.map(d => `<option${d.name === v.domain ? ' selected' : ''}>${e(d.name)}</option>`).join('')}</select></div>` : ''}
 ${seg('vper', 'Time shown', [['1h', '1 hour'], ['24h', '24 hours'], ['7d', '7 days']], S.vis.period)}
 ${v.n ? `${seg('vby', 'Group by', [['address', 'Address'], ['app', 'App']], S.vis.by)}<dl class="figs"><div><dt>Requests</dt><dd>${num(v.n)}</dd></div><div><dt>Errors</dt><dd>${share(v.errors / v.n)}</dd></div></dl>${visitRows(v)}` : '<p class="soft" role="status">No requests in this time.</p>'}</div>`;
};

const logTime = t => { if (!t) return ''; const d = new Date(t), at = d.toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit', second: '2-digit' }); return `<time datetime="${e(t)}">${d.toDateString() === new Date().toDateString() ? '' : `<span>${d.toLocaleDateString(undefined, { day: 'numeric', month: 'short' })}</span> `}${at}</time>`; };
const logFacts = l => `<dl class="more lf">${l.filter(([, v]) => v !== '' && v != null).map(([k, v, raw]) => `<div><dt>${e(k)}</dt><dd class="any">${raw ? v : e(v)}</dd></div>`).join('')}</dl>`;
const took = ms => ms < 1 ? '<1 ms' : ms < 1000 ? `${Math.round(ms)} ms` : `${(ms / 1000).toFixed(1)} s`;
const LOG_LEVEL = { error: ['bad', 'Error'], warn: ['warn', 'Warning'], info: ['', 'Info'], debug: ['', 'Debug'] };
const traefikLine = l => {
  const [c, t] = LOG_LEVEL[l.level] || LOG_LEVEL.info, [first, ...rest] = l.text.split('\n');
  return [c, `${logTime(l.time)}<span class="lm">${c ? st([c, t]) : `<span class="vh">${t}</span>`} <span class="any">${e(first)}</span>${l.error ? `<small class="any">${e(l.error)}</small>` : ''}</span>`,
    [['Level', t], ...(rest.length ? [['Details', rest.join('\n')]] : []), ...(l.fields || []).map(f => [f.name, f.value])]];
};
const requestLine = q => {
  const c = q.status >= 500 ? 'bad' : q.status >= 400 ? 'warn' : '', it = q.route && find('http', 'routers', q.route);
  return [c, `${logTime(q.time)}<span class="lm"><b class="lc">${q.status || '–'}</b> <span class="any">${e(q.method)} <b>${e(q.domain)}</b>${e(q.path)}</span><small class="any">${e(q.address)} · ${e(appOf(q.agent))} · ${took(q.ms)}</small></span>`,
    [['Route', it ? `<a href="#${id('route', it)}">${e(q.route)}</a>` : e(q.route || 'No route matched'), 1], ['Sent as', q.agent]]];
};
export const question = l => `Traefik: ${S.D.overview.version}\n${l.ask}`;
const answerHtml = t => {
  const mark = s => e(s).replace(/\*\*(.+?)\*\*/g, '<b>$1</b>').replace(/`([^`]+)`/g, '<code>$1</code>'), out = [];
  for (const l of t.split('\n').map(l => l.trim()).filter(Boolean)) {
    const item = l.match(/^(?:[-*•]|\d+[.)])\s+(.+)/);
    if (!item) out.push(`<p>${mark(l)}</p>`);
    else if (Array.isArray(out.at(-1))) out.at(-1).push(item[1]);
    else out.push([item[1]]);
  }
  return out.map(x => Array.isArray(x) ? `<ul>${x.map(i => `<li>${mark(i)}</li>`).join('')}</ul>` : x).join('');
};
const assistBox = (l, who, key) => {
  if (!who || !l.ask) return '';
  const q = question(l), a = S.answers.get(q) || {};
  return `<div class="more ask" data-q="${e(q)}">${a.text ? `<div class="stackv" tabindex="-1">${answerHtml(a.text)}</div><p class="hint">Written by ${e(a.model)}. It can be wrong, so check before you change anything.</p>`
    : a.busy ? `<p role="status">${st(['wait', 'Asking ' + e(who)])}</p>` : `${a.error ? `<p class="err" role="alert">${ic('bad')}${e(a.error)}</p>` : ''}<div class="row"><button data-a="ask">${ic('spark')}${a.error ? 'Try again' : 'Ask Assist'}</button></div>`}<details data-k="${e(key)} sent"><summary>${a.text || a.busy ? 'What was sent' : 'What gets sent'} to ${e(who)}</summary><pre class="mono">${e(q)}</pre></details></div>`;
};
export const logRows = () => {
  const d = S.log.data, isReq = S.log.view === 'requests';
  if (!d) return '<p class="soft" role="status">Loading</p>';
  if (d.state === 'broken' || d.state === 'off' && d.error) return problems(d.error);
  if (d.state === 'off') return '<div class="empty"><h2>Requests are not being logged</h2><p class="soft">This uses the same access log as visitor details.</p><a class="btn go" href="#visitors">Turn on</a></div>';
  const list = (isReq ? d.requests : d.lines) || [], seen = new Map();
  const quiet = d.quiet && !isReq ? noteBox('', "<p>Traefik only logs errors now. To see more, set the log level to INFO in Traefik's main config file and restart it.</p>") : '';
  if (!list.length) return quiet + `<div class="empty"><h2>${S.log.q || S.log.level[S.log.view] !== (isReq ? '' : 'debug') ? 'Nothing matches' : 'Nothing logged yet'}</h2></div>`;
  return quiet + `<ol class="ll">${list.map(x => {
    const [c, head, facts] = isReq ? requestLine(x) : traefikLine(x), base = isReq ? `${x.time} ${x.address} ${x.path}` : `${x.time} ${x.text} ${x.error || ''}`, n = (seen.get(base) || 0) + 1;
    seen.set(base, n);
    return `<li${c ? ` class="r-${c}"` : ''}><details data-k="${e(base + ' ' + n)}"><summary>${head}</summary>${logFacts(facts)}${isReq ? '' : assistBox(x, d.assist, base + ' ' + n)}</details></li>`;
  }).join('')}</ol>${d.more ? `<p class="hint gap-s">Only the newest ${list.length} are shown. Search to find older ones.</p>` : ''}`;
};
const LOG_PICK = { traefik: { debug: 'Every level', info: 'Info and above', warn: 'Warnings and errors', error: 'Errors only' }, requests: { '': 'Any status', error: 'Errors (4xx, 5xx)', server: 'Server errors (5xx)' } };
V.logs = () => {
  if (!isAdmin()) return head('Logs') + '<p class="soft">Only admins can see this.</p>';
  const l = S.log;
  return `<div class="bar logbar"><h1 tabindex="-1">Logs</h1>${seg('lview', 'Log', [['traefik', 'Traefik'], ['requests', 'Requests']], l.view)}<div class="tools" role="search"><div class="f"><label class="vh" for="lq">Search the log</label><input id="lq" type="search" placeholder="Search the log" value="${e(l.q)}" autocomplete="off"></div><div class="f"><label class="vh" for="llev">${l.view === 'requests' ? 'Status' : 'Level'}</label><select id="llev">${opt(LOG_PICK[l.view], l.level[l.view])}</select></div><button id="lpause" class="toggle" data-a="logpause" aria-pressed="${l.paused}">Pause</button></div></div><div id="lines">${logRows()}</div>`;
};

const UPDATE_OF = { traefik: 'Traefik', manager: 'Traefik Manager', restarter: 'Restarter' };
const updateState = (it, x) => x.busy === 'updating' && x.which === it.id ? ['wait', 'Updating'] : { available: ['warn', it.latest && it.latest !== it.version ? `${it.latest} is available` : 'A newer image is available'], current: ['ok', 'Up to date'], updated: ['ok', 'Updated'], failed: ['bad', 'Failed'], pinned: ['ok', 'Pinned to one image'] }[it.state];
const failed = (title, list = []) => u.problems({ title, items: list.map(p => ({ text: (p.file ? p.file + ': ' : '') + p.message })) });
V.updates = () => {
  if (!isAdmin()) return adminOnly('updates', 'do this');
  if (!S.D.canUpdate) return inSettings('updates', html`<p>Updates are not turned on. The README explains how.</p>`);
  const x = S.updates, page = (body, busy) => inSettings('updates', u.section({ title: 'Updates', end: x ? u.button({ label: 'Check for updates', kind: 'main', act: 'checkupdates', busy: busy === 'checking', off: busy === 'updating' }) : '', body }));
  if (!x) return page(waiting());
  if (x.error) return page(failed(x.error, x.problems));
  const items = x.items || [];
  return page(html`<div role="status">${u.table({ id: 'updates', label: 'Updates', columns: [{ id: 'name', label: 'Name' }, { id: 'v', label: 'Version' }, { id: 'now', label: 'Status' }, ACTIONS], rows: items.map(it => { const s = updateState(it, x); return { id: it.id, cells: [UPDATE_OF[it.id], it.version || '', html`<div>${s ? u.status(...s) : ''}${it.error ? html`<div class="u-hint u-any">${it.error}</div>` : ''}</div>`,
    it.state === 'available' ? u.button({ label: 'Update', sure: 'Confirm', act: 'doupdate', small: true, off: !!x.busy, data: { id: it.id }, attrs: { 'aria-label': `Update ${UPDATE_OF[it.id]}` } }) : ''] }; }) })}</div>${items.some(it => it.state === 'available' && it.id !== 'restarter') ? html`<p class="u-hint">Updating restarts it, so your sites or this panel stop answering for a moment.</p>` : ''}`, x.busy);
};
V.restart = () => {
  const r = S.restart || {}, now = { restarting: ['wait', 'Restarting'], running: ['ok', 'Traefik is running again'], failed: ['bad', "Traefik didn't come back"] }[r.state];
  if (!isAdmin()) return adminOnly('restart', 'do this');
  return inSettings('restart', u.section({ title: 'Restart Traefik', body: html`<div id="rstate" role="status">${now ? u.status(...now) : ''}</div>${r.error ? failed(r.error, r.problems) : ''}${S.D.canRestart ? html`<p>Your sites stop answering for a few seconds.</p>${u.buttons(u.button({ label: 'Restart Traefik', kind: 'main', act: 'restart', busy: r.state === 'restarting' }))}` : html`<p>Restarting is not set up. The README explains how.</p>`}` }));
};

export const NAV = [['overview', 'Overview', 'home'], ['routes', 'Routes', 'route'], ['services', 'Services', 'serv'], ['middlewares', 'Middlewares', 'mw'], ['certificates', 'Certificates', 'cert'], ['logs', 'Logs', 'logs']];
export const navList = () => NAV.filter(n => n[0] !== 'logs' || isAdmin());
const mark = '<svg viewBox="0 0 36 36" aria-hidden="true"><rect width="36" height="36" rx="7" fill="var(--key)"/><path d="M18 30V7M18 10h8l3 3-3 3h-8M18 18h-8l-3 3 3 3h8" fill="none" stroke="var(--keyink)" stroke-width="3" stroke-linejoin="round" stroke-linecap="round"/></svg>';
const initials = n => n.split(/\s+/).map(w => [...w][0] || '').slice(0, 2).join('').toUpperCase();
export const shell = () => {
  const m = S.D.me;
  return `<a class="skip" href="#main" data-a="skip">Skip to main content</a><div id="app"><nav id="nav" aria-label="Main"><div class="brand">${mark}<span>Traefik Manager</span></div><button id="find" data-a="find">${ic('look')}<span>Search</span><kbd>Ctrl K</kbd></button><ul>${navList().map(([h, t, i]) => `<li><a href="#${h}" data-nav="${h}">${ic(i)}<span>${t}</span></a></li>`).join('')}</ul><p class="foot"></p><div class="navend"><button id="bell" class="bare" popovertarget="notes">${ic('belli')}<span>Notifications</span><span class="pend" id="belln"></span></button><a id="setl" class="btn bare" href="#preferences" data-nav="preferences">${ic('gear')}<span>Settings</span></a><button id="who" class="bare" popovertarget="me" aria-label="Account: ${e(m.name)}, ${SHORT[m.role]}"><span class="av" aria-hidden="true">${e(initials(m.name))}</span><span><b>${e(m.name)}</b><small>${SHORT[m.role]}</small></span>${ic('more')}</button></div><div id="me" popover role="region" aria-label="Your account"><p><b>${e(m.name)}</b><br><span class="soft">${SHORT[m.role]}</span></p>${isAdmin() ? '<a class="btn" href="#access">People and sign-in</a>' : ''}<button data-a="out">Sign out</button></div><div id="notes" popover role="region" aria-labelledby="nh"></div></nav>
 <div><header id="top"><button id="menu" class="icon" data-a="menu" aria-expanded="false" aria-controls="nav" aria-label="Menu">${ic('bars')}</button><a class="brand" href="#overview">${mark}<span>Traefik Manager</span></a><button class="icon" data-a="find" aria-label="Search">${ic('look')}</button></header><div id="keepbox"></div><main id="main" tabindex="-1"></main></div></div>`;
};
export const notes = () => {
  const l = S.D.notifications, p = S.D.changes.length, n = l.length + (p ? 1 : 0);
  const go = x => x.kind === 'file' || x.kind === 'overview' ? '' : x.kind === 'tls/certificates' ? ['certificates', 'View certificates'] : [linkTo(x.kind, x.name), 'Open ' + bare(x.name)];
  return [n, `<div class="nt"><h2 id="nh">Notifications</h2><button class="icon bare" id="notesx" popovertarget="notes" popovertargetaction="hide" aria-label="Close notifications">${ic('x')}</button></div>${n ? `<ul>${p ? `<li class="pending">${ic('wait')}<div><h3>${many(p, 'pending change')}</h3><a class="btn go" href="#changes">Review</a></div></li>` : ''}${l.map(x => { const g = go(x); return `<li class="${x.level}">${ic(x.level)}<div><h3>${e(x.title)}</h3>${x.text ? `<p class="soft any">${e(x.text)}</p>` : ''}${g ? `<a class="btn" href="#${g[0]}">${e(g[1])}</a>` : ''}</div></li>`; }).join('')}</ul>` : '<p class="soft none">Nothing needs fixing.</p>'}`];
};

const SSO_FAILED = { provider: 'The sign-in provider did not answer as expected. Try again, or use your password.', expired: 'Sign-in took too long. Try again.', email: "Your provider hasn't verified your email address.", unknown: 'No account here uses that email address. Ask an admin to add you.' };
export const gerr = t => String(html`<p class="u-error" role="alert">${u.icon('bad')}<span>${t}</span></p>`);
export const gate = () => {
  const g = S.gate, code = l => fld('code', l, '<input id="code" name="code" inputmode="numeric" autocomplete="one-time-code" maxlength="7">');
  const err = `<div id="gerr">${g.error ? gerr(g.error) : ''}</div>`, key = g.passkeys && window.PublicKeyCredential, sso = g.plugins?.length || key;
  const body = {
    password: () => `<h1 tabindex="-1">Sign in</h1>${sso ? `${key ? `<button class="go" data-a="passkey">${ic('lock')}Sign in with a passkey</button>` : ''}${g.plugins.map(p => `<a class="btn${key ? '' : ' go'}" href="/auth/start/${e(p.id)}">${ic('keyi')}${e(p.button)}</a>`).join('')}<p class="or">or use a password</p>` : ''}${g.needsFirstAdmin ? '<p>There is no account yet. Open the setup link that the manager printed in its log.</p>' : `<form id="signin" novalidate>${err}${fld('user', 'Email or username', '<input id="user" name="username" autocomplete="username" autocapitalize="none" spellcheck="false">')}<div class="f"><label for="pass">Password</label><div class="srow"><input id="pass" name="password" type="password" autocomplete="current-password"><button type="button" data-a="peek" aria-pressed="false">Show</button></div></div><button class="${sso ? '' : 'go'}">Continue</button></form>`}`,
    code: () => `<h1 tabindex="-1">Enter your code</h1><form id="codef" novalidate>${err}${code('6-digit code')}<button class="go">Sign in</button><button type="button" class="bare" data-a="gate">Back</button></form>`,
    offline: () => `<h1 tabindex="-1">The panel didn't load</h1>${err}<button class="go" data-a="retry">Try again</button>`,
    badlink: () => `<h1 tabindex="-1">This link doesn't work</h1><p>${e(g.error)}</p><button data-a="gate">Go to sign-in</button>`,
    setup: () => `<h1 tabindex="-1">${g.first ? 'Create the first admin' : 'Set up your account'}</h1><form id="setup" novalidate>${err}${g.first ? fld('sname', 'Name', '<input id="sname" autocomplete="name">') + fld('semail', 'Email', '<input id="semail" type="email" autocomplete="username">') : fld('semail', 'Email', `<input id="semail" name="username" type="email" autocomplete="username" value="${e(g.email)}" data-fixed aria-describedby="semail-h">`, 'Set by your admin.')}${fld('np', 'New password', '<input id="np" type="password" autocomplete="new-password" aria-describedby="np-h">', 'At least 12 characters.')}<div class="f"><h2>Add this panel to your authenticator app</h2><img class="qr" src="${e(g.qr)}" alt="QR code for your authenticator app"><p>Setup key: <code id="skey">${e(g.secret.replace(/(.{4})(?=.)/g, '$1 '))}</code></p><button type="button" data-a="copykey">Copy setup key</button></div>${code('6-digit code from the app')}<button class="go">Finish and sign in</button></form>`,
  }[g.step]();
  return `<div id="gate"><div class="art"><svg viewBox="0 0 600 900" preserveAspectRatio="xMidYMid slice" aria-hidden="true"><g fill="none" stroke-width="46" stroke="#121417"><path d="M-40 760C260 760 200 450 340 450S480 170 680 170"/><path d="M-40 450H680"/><path d="M-40 140C240 140 200 450 340 450S460 730 680 730"/></g><g fill="none" stroke="#e6e8eb" stroke-width="5" stroke-dasharray="26 22"><path d="M-40 760C260 760 200 450 340 450S480 170 680 170"/><path d="M-40 140C240 140 200 450 340 450S460 730 680 730"/></g><circle cx="340" cy="450" r="62" fill="#121417"/><circle cx="340" cy="450" r="34" fill="var(--key)"/></svg></div><main id="main"><div class="brand">${mark}<span>Traefik Manager</span></div>${body}</main></div>`;
};
export const ssoFailed = k => SSO_FAILED[k] || SSO_FAILED.provider;
export const asYaml = d => yaml(d.type ? middlewareDef(d) : serviceDef(d));
