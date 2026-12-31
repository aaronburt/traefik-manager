import { TYPES, CONDITIONS, condition, conditionsFor, isKeyed, newAddress, bare, rule, routeDef, routeYaml, serviceDef, middlewareDef, middlewareForm, middlewareCode, tlsDef, lines, codes, showAddr, PAGE_HTML } from './model.js';
import { S, V, e, ic, many, all, find, id, form, screen, screenOf, shell, notes, gate, gerr, ssoFailed, pluginId, pluginPage, shortText, visitsOf, routeFlow, tryUrl, tryAs, tryResult, breachList, asRoute, asYaml, tlsRules, gutter, isAdmin, navList, logRows, AI_MODEL } from './views.js';

import { patch } from './ui/ui.js';

const $ = s => document.querySelector(s);
const enc = encodeURIComponent;

class Failed extends Error { constructor(status, message, problems) { super(message); this.status = status; this.problems = problems || []; } }
const api = async (method, path, body, background) => {
  const headers = {}, files = body instanceof FormData;
  if (body && !files) headers['Content-Type'] = 'application/json';
  if (background) headers['X-Background'] = '1';
  let r, out = null;
  try {
    r = await fetch(path, { method, headers, body: files ? body : body && JSON.stringify(body) });
    const t = await r.text();
    if (t && r.headers.get('Content-Type')?.includes('json')) out = JSON.parse(t);
  } catch { throw new Failed(0, "The panel can't be reached. Check your connection and try again."); }
  if (r.ok) return out;
  if (r.status === 401 && S.D) toGate({ error: 'You were signed out. Sign in again.' });
  if (!out?.error) throw new Failed(0, `The panel can't be reached (${r.status}). Try again in a moment.`);
  throw new Failed(r.status, out.error, out.problems);
};
const at = (kind, name) => `/api/config/${kind}/${enc(name)}`;

let stream = null, syncs = 0, timer = 0, offline = false, lost = false;
const unreachable = () => new Failed(0, "The panel can't be reached. Check your connection and try again.");

const byName = (a, b) => a.name < b.name ? -1 : a.name > b.name ? 1 : 0;
const merge = (D, m) => {
  const out = { ...D, ...m.set };
  for (const [part, kinds] of Object.entries(m.items || {})) {
    out[part] = { ...out[part] };
    for (const [kind, c] of Object.entries(kinds)) {
      const l = new Map(out[part][kind].map(i => [i.name, i]));
      (c.remove || []).forEach(n => l.delete(n));
      (c.set || []).forEach(i => l.set(i.name, i));
      out[part][kind] = c.all || [...l.values()].sort(byName);
    }
  }
  return out;
};

const connect = () => {
  const cut = new AbortController(), s = { id: '', synced: -1, waits: [], over: null };
  let quiet = 0;
  s.end = x => {
    if (s.over) return;
    s.over = x || unreachable(); clearTimeout(quiet); cut.abort();
    if (stream === s) stream = null;
    s.waits.splice(0).forEach(w => w.no(s.over));
  };
  s.wait = n => new Promise((ok, no) => n <= s.synced ? ok() : s.over ? no(s.over) : s.waits.push({ n, ok, no }));
  const dropped = x => {
    if (s.over) return;
    const was = s.synced >= 0;
    s.end(x);
    if (!was || !S.D) return;
    if (s.over.status === 401) return toGate({ error: 'You were signed out. Sign in again.' });
    offline = true; keepBar(); poll(3000);
  };
  const hear = m => {
    if (m.gone) return dropped(new Failed(401, 'Sign in first.'));
    if (m.error) return dropped(new Failed(500, m.error));
    const shown = !S.gate && $('#app'), news = m.set || m.items;
    if (m.state) { s.id = m.id; S.D = m.state; s.synced = 0; }
    else { if (news) S.D = merge(S.D, m); if (m.sync) s.synced = m.sync; }
    if ((m.state || news) && shown) update();
    s.waits = s.waits.filter(w => w.n > s.synced || w.ok());
  };
  const beat = () => { clearTimeout(quiet); quiet = setTimeout(() => dropped(unreachable()), 10000); };
  (async () => {
    beat();
    const r = await fetch('/api/events', { headers: { 'X-Background': '1' }, signal: cut.signal });
    if (!r.ok) return dropped(r.status === 401 ? new Failed(401, 'Sign in first.') : unreachable());
    const read = r.body.pipeThrough(new TextDecoderStream()).getReader();
    for (let text = '';;) {
      const { value, done } = await read.read();
      if (done || s.over) break;
      beat(); text += value;
      for (let end; (end = text.indexOf('\n\n')) >= 0; text = text.slice(end + 2)) if (text.startsWith('data: ')) hear(JSON.parse(text.slice(6, end)));
    }
    dropped(unreachable());
  })().catch(() => dropped(unreachable()));
  return s;
};

const load = async () => {
  let s = stream;
  try {
    if (!s) await (s = stream = connect()).wait(0);
    else {
      await s.wait(0);
      const n = ++syncs;
      await api('POST', `/api/events/${s.id}/sync`, { n }, true);
      await s.wait(n);
    }
  } catch (x) {
    s.end(x);
    if (x.status === 404) return load();
    if (S.D && x.status !== 401) { offline = true; keepBar(); }
    throw x;
  }
  if (offline) {
    offline = false;
    if (!S.gate && $('#app')) update();
    if (lost) { lost = false; if (!S.D.lastApplied) toast('The panel is back. The change was undone.'); }
  }
};
const poll = wait => {
  clearTimeout(timer);
  timer = setTimeout(async () => {
    if (!S.D) return;
    if (!document.hidden && (!stream || offline || S.D.lastApplied?.confirmBy)) try { await load(); } catch { }
    if (S.D) poll();
  }, wait ?? 3000);
};
const LISTS = ['routes', 'services', 'middlewares', 'certificates'];
const redraw = () => { patch($('#main'), V[S.view]()); };
const relist = change => { const l = S.lists[S.view]; Object.assign(l, { page: 1 }, change); redraw(); say(many(l.found, S.view.slice(0, -1)) + ' shown'); };
const update = () => {
  if (running && S.D.version !== running) return location.reload();
  running = S.D.version;
  frame();
  if (screenOf(S.view) || pluginId(S.view) || ['access', 'alerts', 'phones', 'passkeys', 'sessions', 'failed-sign-ins', 'plugins', 'assist', 'updates', 'restart', 'request-counts', 'preferences', 'logs'].includes(S.view) || visitsOf(S.view) != null) return;
  const a = document.activeElement, inside = $('#main')?.contains(a) && a !== $('#main');
  const same = !inside ? '' : a.id ? '#' + CSS.escape(a.id) : a.getAttribute('href') ? `#main a[href="${CSS.escape(a.getAttribute('href'))}"]` : a.dataset.a ? `#main [data-a="${a.dataset.a}"]${a.dataset.id ? `[data-id="${CSS.escape(a.dataset.id)}"]` : ''}` : '#main h1';
  if (LISTS.includes(S.view)) return redraw();
  const open = [...document.querySelectorAll('#main details')].map(d => d.open), y = scrollY;
  render();
  document.querySelectorAll('#main details').forEach((d, i) => { d.open = !!open[i]; });
  if (same) ($(same) || $('#main h1'))?.focus({ preventScroll: true });
  scrollTo(0, y);
};

let undoFn = null, running = '';
const toast = (msg, label, fn) => { undoFn = fn; $('#toasts').innerHTML = `<div class="toast"><span>${e(msg)}</span>${label ? `<button data-a="toastgo">${e(label)}</button>` : ''}<button class="icon bare" data-a="toastx" aria-label="Dismiss message">${ic('x')}</button></div>`; };
const say = t => { $('#say').textContent = ''; setTimeout(() => { $('#say').textContent = t; }, 30); };
let busy = false;
const bytes = s => Uint8Array.from(atob(s.replace(/-/g, '+').replace(/_/g, '/')), c => c.charCodeAt(0));
const text64 = b => btoa(Array.from(new Uint8Array(b), c => String.fromCharCode(c)).join('')).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
const PASSKEY_FAILED = { NotAllowedError: 'No passkey was used. Try again.', InvalidStateError: 'There is already a passkey for this account there.', SecurityError: "Passkeys only work at the panel's own address." };
const passkeyFailure = x => PASSKEY_FAILED[x.name] || (/not allowed|abort/i.test(x.message) ? PASSKEY_FAILED.NotAllowedError : /'rp\.id'/.test(x.message) ? PASSKEY_FAILED.SecurityError : 'The passkey did not work. Try again.');
let asking = null;
const dropPasskey = () => { asking?.abort(); asking = null; };
const askPasskey = async (o, make, signal) => {
  const ids = l => l?.map(c => ({ ...c, id: bytes(c.id) })), publicKey = { ...o, challenge: bytes(o.challenge) };
  if (make) Object.assign(publicKey, { user: { ...o.user, id: bytes(o.user.id) }, excludeCredentials: ids(o.excludeCredentials) });
  let c;
  try { c = await navigator.credentials[make ? 'create' : 'get']({ publicKey, signal }); }
  catch (x) { throw new Failed(0, passkeyFailure(x)); }
  if (!c) throw new Failed(0, PASSKEY_FAILED.NotAllowedError);
  const r = c.response, response = { clientDataJSON: text64(r.clientDataJSON) };
  if (make) Object.assign(response, { attestationObject: text64(r.attestationObject), transports: r.getTransports?.() || [] });
  else Object.assign(response, { authenticatorData: text64(r.authenticatorData), signature: text64(r.signature), userHandle: r.userHandle ? text64(r.userHandle) : '' });
  return { id: text64(c.rawId), rawId: text64(c.rawId), type: 'public-key', clientExtensionResults: {}, response };
};

const run = async (button, fn, onError = x => toast(x.message)) => {
  if (busy) return;
  busy = true;
  if (button) button.disabled = true;
  try { await fn(); } catch (x) { if (!(x instanceof Failed)) { console.error(x); x = new Failed(0, 'Something went wrong in this page. Reload it and try again.'); } if (S.D || S.gate) onError(x); }
  finally { busy = false; if (button?.isConnected) button.disabled = false; }
};
const passkey = async (button, path, make, done, onError) => {
  dropPasskey();
  const mine = asking = new AbortController();
  let token, credential;
  try {
    const a = await api('POST', path + '/start');
    if (asking !== mine) return;
    token = a.token;
    credential = await askPasskey(a.options, make, mine.signal);
  } catch (x) { if (asking === mine) { asking = null; onError(x); } return; }
  if (asking !== mine) return;
  asking = null;
  run(button, async () => { await api('POST', path, { token, credential }); await done(); }, onError);
};

const keepBar = () => {
  const box = $('#keepbox'); if (!box) return;
  const l = S.D?.lastApplied, left = l?.confirmBy ? Math.ceil((new Date(l.confirmBy) - Date.now()) / 1000) : 0;
  const key = offline ? 'offline' : left > 0 ? l.id : '';
  if (box.dataset.key !== key) {
    box.dataset.key = key;
    box.innerHTML = !key ? '' : `<div id="keep"${offline ? ' role="status"' : ' role="alert"'}><p>${offline ? "<b>The panel can't be reached.</b> Trying again." : `<b>Can you still use this page?</b> The change is undone in <span id="secs" aria-hidden="true"></span><span class="vh">about a minute</span> unless you keep it.`}</p>${offline || !isAdmin() ? '' : `<button class="go" data-a="keep" data-id="${e(l.id)}">Keep changes</button><button data-a="undo" data-id="${e(l.id)}">Undo now</button>`}</div>`;
  }
  if (!offline && left > 0) { $('#secs').textContent = many(left, 'second'); setTimeout(keepBar, 1000); }
};

const elbow = (x1, y1, mid, y2, x2) => {
  const d = Math.sign(y2 - y1), q = Math.min(8, Math.abs(y2 - y1) / 2);
  return q < 1 ? `M${x1} ${y1}L${x2} ${y2}` : `M${x1} ${y1}H${mid - q}Q${mid} ${y1} ${mid} ${y1 + d * q}V${y2 - d * q}Q${mid} ${y2} ${mid + q} ${y2}H${x2}`;
};
const drawMap = () => {
  const m = $('#fm'); if (!m || !m.offsetParent) return;
  const b = m.getBoundingClientRect(), box = x => { const r = x.getBoundingClientRect(); return { l: r.left - b.left, r: r.right - b.left, y: r.top - b.top + r.height / 2 }; };
  const named = (root, n) => root.querySelector(`[data-n="${CSS.escape(n)}"]`);
  let base = '', hot = '';
  for (const g of m.querySelectorAll('.grp')) {
    const mw = g.querySelector('.chain'), mid = mw?.offsetParent && box(mw);
    for (const el of g.querySelectorAll('.crt .node')) {
      const r = box(el), c = el.dataset.c, to = el.dataset.s && named(g, el.dataset.s);
      const path = (a, z, cls = '') => `<path data-r="${e(el.dataset.route)}" class="${cls}" d="${elbow(a.r, a.y, z.l - 18, z.y, z.l)}"/>`;
      for (const name of JSON.parse(el.dataset.ep)) { const from = named(m, 'e-' + name); if (from) base += path(box(from), r); }
      if (!to) continue;
      const out = mid ? path(r, mid, c) + path(mid, box(to), c) : path(r, box(to), c);
      if (c === 'bad' || c === 'warn') hot += out; else base += out;
    }
  }
  m.querySelector('svg').innerHTML = base + hot;
};
const trace = t => {
  const m = $('#fm'); if (!m) return;
  const route = t?.closest?.('#fm [data-route]'), chain = t?.closest?.('#fm .chain');
  const keys = new Set(route ? [route.dataset.route] : chain ? [...chain.closest('.grp').querySelectorAll('[data-route]')].map(x => x.dataset.route) : []);
  m.classList.toggle('on', keys.size > 0);
  m.querySelectorAll('path').forEach(p => { const hit = keys.has(p.dataset.r); p.classList.toggle('hot', hit); if (hit) p.parentNode.append(p); });
};

let noteHtml = '';
const frame = () => {
  const [n, html] = notes(), list = $('#notes');
  $('#belln').textContent = n; $('#belln').classList.toggle('zero', !n);
  $('#bell').setAttribute('aria-label', `Notifications, ${n}`);
  $('#menu').setAttribute('aria-label', n ? `Menu, ${many(n, 'notification')}` : 'Menu'); $('#menu').classList.toggle('dot', !!n);
  if (html !== noteHtml || !list.innerHTML) { const had = list.contains(document.activeElement); noteHtml = html; list.innerHTML = html; if (had) $('#notesx').focus(); }
  keepBar();
};
let editors = [], dressing = 0;
const undress = () => { dressing++; editors.splice(0).forEach(x => x.close()); };
const dress = async () => {
  const mine = dressing, plain = () => [...document.querySelectorAll('.code:not(.live) > textarea')].filter(t => !t.closest('details:not([open])'));
  if (!matchMedia('(pointer: fine)').matches || !plain().length) return;
  let editor;
  try { editor = await import('./editor/editor.js'); } catch { return; }
  if (mine !== dressing) return;
  if (!$('#editorcss')) document.head.insertAdjacentHTML('beforeend', '<link id="editorcss" rel="stylesheet" href="editor/editor.css">');
  for (const t of plain()) {
    const box = t.closest('.code'), had = document.activeElement === t, host = document.createElement('div'), look = getComputedStyle(t);
    box.append(host); box.classList.add('live');
    const ed = editor.open(host, {
      value: t.value, language: box.dataset.lang, label: t.labels[0].textContent, invalid: $(`#${t.id}-e`)?.textContent, size: parseFloat(look.fontSize), family: look.fontFamily,
      onChange: v => { t.value = v; t.dispatchEvent(new Event('input', { bubbles: true })); },
    });
    t.tabIndex = -1; t.setAttribute('aria-hidden', 'true'); t.addEventListener('focus', ed.focus);
    editors.push(ed);
    if (had) ed.focus();
  }
};
document.addEventListener('toggle', ev => { if (ev.target.open && ev.target.querySelector?.('.code')) dress(); }, true);
let showing = 0;
const showPage = (wait = 0) => {
  clearTimeout(showing);
  showing = setTimeout(() => {
    const d = form(), box = $('#shown'); if (!box || d?.html == null) return;
    const frame = document.createElement('iframe'), f = document.createElement('form');
    Object.assign(frame, { name: 'shown' + Date.now(), title: 'Preview of the page' }); frame.setAttribute('sandbox', 'allow-scripts');
    box.replaceChildren(frame);
    Object.assign(f, { method: 'post', action: '/api/error-pages/preview', target: frame.name, hidden: true });
    for (const [name, value] of [['html', d.html], ['status', String(d.v.status ?? '').match(/[1-5]\d\d/)?.[0] || '503']]) { const t = document.createElement('textarea'); t.name = name; t.value = value; f.append(t); }
    document.body.append(f); f.submit(); f.remove();
  }, wait);
};
const loadPage = async () => {
  const d = form();
  if (d?.type !== 'errors' || d.html != null) return;
  if (!d.page) { d.html = PAGE_HTML; d.v.status ||= '500-599'; return render('#type'); }
  try { d.html = d.kept = (await api('GET', '/api/error-pages/' + enc(d.page))).html; }
  catch (x) { if (!S.D) return; d.html = PAGE_HTML; d.err = { html: x.message }; }
  if (form() === d) render(d.err.html ? '#errs' : '');
};
const storePage = async d => {
  if (d.type !== 'errors' || d.html == null || d.html === d.kept) return;
  const r = await api('POST', '/api/error-pages', { name: d.id || d.name, html: d.html, service: d.service || '' });
  Object.assign(d, r, { page: r.query.split('/')[2], kept: d.html });
};
const render = focus => {
  undress();
  if (S.gate) { $('#root').innerHTML = gate(); document.title = (S.gate.step === 'offline' ? 'Not loaded' : 'Sign in') + ' | Traefik Manager'; $(focus || 'h1')?.focus(); return; }
  if (!$('#app')) { $('#root').innerHTML = shell(); noteHtml = ''; }
  const sc = screenOf(S.view);
  const plug = pluginId(S.view);
  const seen = visitsOf(S.view);
  $('#main').innerHTML = sc ? screen(sc) : plug ? pluginPage(plug) : seen != null ? V.visitors(seen) : V[S.view]();
  const list = sc ? sc.list : plug ? 'plugins' : seen != null ? 'overview' : S.view, sec = list === 'request-counts' ? 'routes' : ['access', 'alerts', 'phones', 'passkeys', 'sessions', 'failed-sign-ins', 'policies', 'plugins', 'assist', 'updates', 'restart'].includes(list) ? 'preferences' : list;
  document.querySelectorAll('[data-nav]').forEach(a => a.dataset.nav === sec ? a.setAttribute('aria-current', 'page') : a.removeAttribute('aria-current'));
  document.querySelectorAll('[data-w]').forEach(x => { x.style.width = x.dataset.w + '%'; });
  document.querySelectorAll('[data-h]').forEach(x => { x.style.height = x.dataset.h + '%'; });
  frame();
  if (sc) { loadFull(sc); loadPage(); dress(); showPage(); }
  if ($('#try')) testAddress();
  if ($('#breaks')) checkPolicy();
  if (S.view === 'overview') requestAnimationFrame(drawMap);
  if (focus) ($(focus) || $('#main h1'))?.focus();
  document.title = ($('#main h1')?.textContent || '') + ' | Traefik Manager';
};
let fetching = '';
const loadFull = async sc => {
  if (sc.kind !== 'middlewares' || sc.args.length < 2) return;
  const [proto, name] = sc.args, it = find(proto, sc.kind, name), of = it?.kind + '/' + it?.name;
  if (!it?.long || S.full?.of === of || fetching === of) return;
  fetching = of;
  try {
    const whole = await api('GET', at(it.kind, it.name));
    if (screenOf(S.view)?.args[1] === name) { S.full = { of, it: whole }; render('#main h1'); }
  } catch (x) { if (S.D) toast(x.message); }
  finally { fetching = ''; }
};
const refresh = () => {
  if ($('#breaks')) checkPolicy();
  const d = form(); if (!$('#flow') || !d) return;
  $('#flow').innerHTML = routeFlow(d); $('#yml').textContent = routeYaml(d);
  if ($('#rulep')) $('#rulep').textContent = rule(d);
  if ($('#prio')) $('#prio').placeholder = `Automatic (${rule(d).length})`;
  if ($('#try')) {
    const t = tryAs(d);
    for (const [k, v] of [['#try', tryUrl(d)], ['#trym', t.method], ['#tryip', t.ip], ['#tryh', t.headers]]) if ($(k).value !== v) $(k).value = v;
  }
  testAddress();
};
let polAsk = 0, polTimer = 0;
const policyOf = d => ({ name: d.name.trim(), all: !!d.all, routes: d.all ? d.except : d.chosen, middlewares: d.mw, local: d.local });
const checkPolicy = () => {
  clearTimeout(polTimer);
  const n = ++polAsk, p = policyOf(form());
  const show = r => { if (n === polAsk && $('#breaks')) { const h = breachList(r); if ($('#breaks').innerHTML !== h) $('#breaks').innerHTML = h; } };
  if (!p.local && !p.middlewares.length || !p.all && !p.routes.length) return show(null);
  polTimer = setTimeout(async () => {
    try { show(await api('POST', '/api/policies/check', { ...p, name: 'x' })); } catch (x) { show({ error: x.message }); }
  }, 250);
};
const savePolicy = (button, d) => {
  const p = policyOf(d), E = d.err = {};
  if (!p.name) E.name = 'Enter a name.';
  if (!p.all && !p.routes.length) E['rt-0'] = 'Choose at least one route.';
  if (!p.local && !p.middlewares.length) E.local = 'Choose at least one.';
  if (Object.keys(E).length) return render('#errs');
  run(button, async () => {
    const view = S.view;
    await api(d.isNew ? 'POST' : 'PUT', '/api/policies' + (d.isNew ? '' : '/' + enc(d.id)), p);
    d.dirty = false; await load(); delete S.forms[view]; go('policies'); toast('Policy saved.');
  }, formError(d));
};
const removePolicy = (button, d) => run(button, async () => {
  const { id, ...was } = S.D.policies.rules.find(p => p.id === d.id);
  await api('DELETE', '/api/policies/' + enc(id));
  d.dirty = false; await load(); back();
  toast(`${was.name} deleted.`, 'Undo', () => run(null, async () => { await api('POST', '/api/policies', was); await load(); render('#main h1'); }));
}, formError(d));
let asked = 0, askTimer = 0;
const testAddress = () => {
  clearTimeout(askTimer);
  const n = ++asked;
  askTimer = setTimeout(async () => {
    const url = $('#try')?.value.trim(), d = form(), show = (r, me) => { if (n === asked && $('#tryout')) { const h = tryResult(r, me); if ($('#tryout').innerHTML !== h) $('#tryout').innerHTML = h; } };
    if (!url) return show(null);
    const me = d ? d.id || d.name || 'this route' : screenOf(S.view)?.args[1];
    const ready = d && (d.custom != null ? d.custom.trim() : d.addr.every(a => a.host.trim()));
    if (d && !ready) return show(null);
    const as = { method: $('#trym').value.trim(), ip: $('#tryip').value.trim(), headers: Object.fromEntries($('#tryh').value.split('\n').filter(l => l.includes(':')).map(l => [l.slice(0, l.indexOf(':')).trim(), l.slice(l.indexOf(':') + 1).trim()])) };
    try { show(await api('POST', '/api/test-address', d ? { ...as, url, name: me, route: { ...payload('routers', d), extra: '' } } : { ...as, url }), me); }
    catch (x) { show({ error: x.message }); }
  }, 300);
};

const menu = o => { const n = $('#nav'); if (!n) return; n.classList.toggle('open', o); $('#menu').setAttribute('aria-expanded', o); };
const go = h => location.hash === '#' + h ? nav() : location.hash = h;
const back = () => { const c = screenOf(S.view); delete S.forms[S.view]; go(c?.list || 'overview'); };
const nav = first => {
  let h = location.hash.slice(1) || 'overview';
  if (h === 'main') return;
  if (h.startsWith('setup-')) return startSetup(h.slice(6));
  if (S.gate) return;
  if (!V[h] && !screenOf(h) && !pluginId(h) && visitsOf(h) == null) h = 'overview';
  const old = S.view;
  if (h === 'changes' && old !== 'changes') S.from = screenOf(old)?.list || old || 'overview';
  if (old && old !== h) {
    S.applyError = null; S.sure = ''; S.full = null;
    if (pluginId(old)) S.plugin = S.pform = null;
    if (old === 'access' && h !== 'access') S.link = null;
    if (old === 'updates') S.updates = null;
    if (old === 'assist') S.assist = S.aform = null;
    if (old === 'logs') { clearTimeout(logTimer); logAsk++; S.log.data = null; S.log.paused = false; }
    if ((old === 'restart' || old === 'request-counts') && S.restart?.state !== 'restarting') S.restart = null;
    if (old === 'request-counts') S.setup = null;
    if (visitsOf(old) != null) { clearTimeout(visitTimer); S.visits = S.setup = null; S.vis.domain = ''; if (S.restart?.state !== 'restarting') S.restart = null; }
    if (S.forms[old]) {
      if (S.forms[old].dirty) { const n = S.forms[old].id; toast(`Your unsaved edits${n ? ' to ' + bare(n) : ''} are kept.`, 'Go back', () => { location.hash = old; }); } else delete S.forms[old];
    }
    if (screenOf(h) || h === 'changes') $('#toasts').innerHTML = '';
  }
  for (const x of ['#notes', '#me']) try { $(x)?.hidePopover(); } catch { }
  dropPasskey();
  S.view = h; menu(false);
  if (first) render(); else { render('#main h1'); scrollTo(0, 0); }
  if (h === 'access' && isAdmin()) loadPeople();
  if (h === 'alerts' && isAdmin()) loadHooks();
  if (h === 'phones') { S.pair = null; S.phones = null; loadPhones(); } else clearInterval(phonePoll);
  if (h === 'passkeys') { S.passkeys = null; loadPasskeys(); }
  if (h === 'sessions') { S.sessions = null; loadSessions(); }
  if (h === 'failed-sign-ins' && isAdmin()) { S.failed = null; loadFailed(); }
  if (h === 'plugins' && isAdmin()) loadPlugins();
  if (h === 'assist' && isAdmin()) loadAssist();
  if (pluginId(h) && isAdmin()) loadPlugin(pluginId(h));
  if (h === 'updates' && isAdmin() && S.D.canUpdate) watchUpdates();
  if (h === 'restart' && isAdmin() && S.D.canRestart) watchRestart();
  if (h === 'request-counts' && isAdmin()) loadSetup();
  if (h === 'logs' && isAdmin()) loadLog();
  if (visitsOf(h) != null && isAdmin()) { loadVisits(true); watchRestart(); }
};
const loadPeople = async focus => {
  try { [S.people, S.settings] = await Promise.all([api('GET', '/api/people'), api('GET', '/api/settings')]); if (S.view === 'access') render(focus || '#main h1'); }
  catch (x) { if (S.D) toast(x.message); }
};

const loadHooks = async focus => {
  try { S.hooks = await api('GET', '/api/webhooks'); if (S.view === 'alerts') render(focus || '#main h1'); }
  catch (x) { if (S.D) toast(x.message); }
};

const loadPasskeys = async focus => {
  try { S.passkeys = await api('GET', '/api/passkeys'); if (S.view === 'passkeys') render(focus || '#main h1'); }
  catch (x) { if (S.D) toast(x.message); }
};

const loadSessions = async focus => {
  try { S.sessions = await api('GET', '/api/sessions'); if (S.view === 'sessions') render(focus || '#main h1'); }
  catch (x) { if (S.D) toast(x.message); }
};
const loadFailed = async focus => {
  try { [S.failed, S.settings] = await Promise.all([api('GET', '/api/sign-ins'), api('GET', '/api/settings')]); if (S.view === 'failed-sign-ins') render(focus || '#main h1'); }
  catch (x) { if (S.D) toast(x.message); }
};

let phonePoll = 0;
const loadPhones = async focus => {
  try { S.phones = await api('GET', '/api/devices'); if (S.view === 'phones') render(focus || '#main h1'); }
  catch (x) { if (S.D) toast(x.message); }
};
const watchPhones = () => {
  const had = new Set((S.phones || []).map(x => x.id)), until = Date.now() + 3e5;
  clearInterval(phonePoll);
  phonePoll = setInterval(async () => {
    if (S.view !== 'phones' || !S.pair || Date.now() > until) return clearInterval(phonePoll);
    const l = await api('GET', '/api/devices').catch(() => null);
    if (l?.some(x => !had.has(x.id))) { clearInterval(phonePoll); S.phones = l; S.pair = null; render('#main h1'); toast('Phone added.'); }
  }, 3000);
};

const loadSetup = async () => {
  try { S.setup = await api('GET', '/api/counts/setup'); }
  catch (x) { S.setup = { error: x.message }; }
  if (S.view === 'request-counts') { render('#main h1'); watchRestart(); }
};

let visitTimer = 0, visitAsk = 0;
const showVisits = focus => {
  const open = new Set([...document.querySelectorAll('#main details[open]')].map(d => d.dataset.k)), a = document.activeElement, y = scrollY;
  const same = a?.id ? '#' + CSS.escape(a.id) : a?.closest?.('#main details') ? `#main details[data-k="${CSS.escape(a.closest('details').dataset.k)}"] summary` : '';
  render();
  document.querySelectorAll('#main details').forEach(d => { d.open = open.has(d.dataset.k); });
  if (focus) $('#main h1')?.focus();
  else if (same) $(same)?.focus({ preventScroll: true });
  if (!focus) scrollTo(0, y);
};
const loadVisits = async first => {
  clearTimeout(visitTimer);
  const view = S.view, route = visitsOf(view), n = ++visitAsk;
  if (route == null || !isAdmin()) return;
  if (!document.hidden && $('#main')) try {
    const q = new URLSearchParams({ period: S.vis.period, domain: S.vis.domain, route });
    const v = await api('GET', '/api/visits?' + q, null, true);
    let setup = S.setup;
    if (v.state === 'off' && !setup) setup = await api('GET', '/api/visits/setup', null, true).catch(x => ({ error: x.message }));
    if (n !== visitAsk || S.view !== view) return;
    const before = JSON.stringify([S.visits, S.setup]);
    S.visits = v; S.setup = setup;
    if (v.domain) S.vis.domain = v.domain;
    if (before !== JSON.stringify([v, setup])) showVisits(first);
  } catch (x) { if (x.status === 401 || x.status === 403) return; if (n === visitAsk && !S.visits && S.view === view) { S.visits = { state: 'broken', error: x.message }; showVisits(first); } }
  if (n === visitAsk && S.view === view) visitTimer = setTimeout(loadVisits, 10000);
};

let logTimer = 0, logAsk = 0, logTyping = 0;
const showLog = () => {
  const box = $('#lines'); if (!box) return;
  const html = logRows();
  if (box.dataset.was === html) return;
  const open = new Set([...box.querySelectorAll('details[open]')].map(d => d.dataset.k)), at = box.contains(document.activeElement) && document.activeElement.closest('details')?.dataset.k;
  box.innerHTML = html; box.dataset.was = html;
  box.querySelectorAll('details').forEach(d => { d.open = open.has(d.dataset.k); if (at && d.dataset.k === at) d.querySelector('summary').focus({ preventScroll: true }); });
};
const reading = () => S.log.paused || document.hidden || scrollY > 200 || !!$('#lines details[open]') || !!$('#lines')?.contains(getSelection().anchorNode) && !getSelection().isCollapsed;
const loadLog = async tick => {
  clearTimeout(logTimer);
  if (S.view !== 'logs' || !isAdmin()) return;
  const n = ++logAsk, l = S.log;
  if (tick !== 'tick' || !reading()) try {
    const d = await api('GET', `/api/logs/${l.view}?` + new URLSearchParams({ level: l.level[l.view], q: l.q.trim() }), null, true);
    if (n !== logAsk || S.view !== 'logs') return;
    if (tick !== 'tick' || !reading()) { l.data = d; showLog(); }
    if (tick === 'filter') say(many((d.lines || d.requests || []).length, 'entry', 'entries') + ' shown');
  } catch (x) { if (n !== logAsk || S.view !== 'logs' || x.status === 401 || x.status === 403) return; if (!l.data) { l.data = { state: 'broken', error: x.message }; showLog(); } }
  if (n === logAsk && S.view === 'logs') logTimer = setTimeout(loadLog, 5000, 'tick');
};

const loadAssist = async () => {
  try { const a = await api('GET', '/api/settings/assist'); if (S.view === 'assist') { S.assist = a; S.aform = null; render('#main h1'); } }
  catch (x) { if (S.D) toast(x.message); }
};
const askAssist = async t => {
  const box = t.closest('.ask'), q = box.dataset.q, item = box.parentElement.dataset.k;
  if (S.answers.get(q)?.busy) return;
  const here = () => [...document.querySelectorAll('#lines details')].find(d => d.dataset.k === item)?.querySelector('.ask');
  const put = a => { S.answers.set(q, a); if (S.view === 'logs') showLog(); };
  put({ busy: true });
  here()?.closest('details').querySelector('summary').focus({ preventScroll: true });
  try { const r = await api('POST', '/api/logs/explain', { text: q }); put({ text: r.answer, model: r.model }); if (S.view === 'logs' && here()?.closest('details').contains(document.activeElement)) here().querySelector('[tabindex]').focus({ preventScroll: true }); }
  catch (x) { if (S.D) put({ error: x.message }); }
};
const loadPlugins = async () => {
  try { S.plugins = await api('GET', '/api/plugins'); if (S.view === 'plugins') render('#main h1'); }
  catch (x) { if (S.D) toast(x.message); }
};
const loadPlugin = async id => {
  try { S.plugin = await api('GET', '/api/plugins/' + enc(id)); S.pform = null; if (pluginId(S.view) === id) render('#main h1'); }
  catch (x) { if (S.D) { toast(x.message); go('plugins'); } }
};

const toGate = async (g = {}) => {
  dropPasskey();
  clearTimeout(timer);
  Object.assign(S, { D: null, view: '', forms: {}, full: null, people: null, hooks: null, settings: null, passkeys: null, sessions: null, failed: null, plugins: null, plugin: null, assist: null, aform: null, answers: new Map(), updates: null, pform: null, link: null, restart: null, gate: { step: 'password', ...g } });
  stream?.end(); offline = false; noteHtml = ''; $('#toasts').innerHTML = ''; if ($('#pal').open) $('#pal').close();
  const mine = S.gate;
  render();
  try { const o = await api('GET', '/api/sign-in'); if (S.gate !== mine) return; Object.assign(mine, o); if ((o.plugins.length || o.passkeys || o.needsFirstAdmin) && mine.step === 'password') { const typed = ['user', 'pass'].map(i => [i, $('#' + i)?.value]), at = document.activeElement?.id; render(); for (const [i, v] of typed) if (v && $('#' + i)) $('#' + i).value = v; if (at === 'user' || at === 'pass') $('#' + at)?.focus(); } }
  catch (x) { if (S.gate === mine) $('#gerr') && ($('#gerr').innerHTML = gerr(x.message)); }
};
const startSetup = async token => {
  clearTimeout(timer);
  try { const s = await api('POST', '/api/setup/start', { token }); S.D = null; S.view = ''; S.gate = { step: 'setup', token, ...s }; }
  catch (x) { S.D = null; S.gate = { step: 'badlink', error: x.message }; }
  history.replaceState(null, '', '#overview');
  render();
};
let told = 0;
const active = () => {
  if (!S.D || Date.now() - told < 60000) return;
  told = Date.now();
  api('GET', '/api/me').catch(() => {});
};
for (const type of ['pointerdown', 'keydown', 'wheel']) document.addEventListener(type, active, { capture: true, passive: true });
const enter = async () => { dropPasskey(); await load(); told = 0; running = S.D.version; S.gate = null; $('#root').innerHTML = ''; S.view = ''; nav(true); $('#main h1')?.focus(); active(); poll(); };
const notLoaded = x => x.status === 401 ? toGate() : toGate({ step: 'offline', error: x.message });
const gateErr = field => x => { $('#gerr').innerHTML = gerr(x.message); field && $(field)?.focus(); };

const payload = (kind, d) => {
  if (d.yaml != null && (kind === 'services' || d.type === 'yaml')) return { yaml: d.yaml };
  if (kind === 'services') return { definition: serviceDef(d), extra: d.extra };
  if (kind === 'middlewares') return { definition: middlewareDef(d), extra: d.extra };
  if (kind === 'options') return { definition: tlsDef(d), extra: d.extra };
  const v = routeDef(d);
  if (d.custom != null || d.proto === 'udp') return { definition: v, extra: d.extra };
  delete v.rule;
  return { definition: v, addresses: d.proto === 'tcp' ? d.addr.map(a => ({ host: a.host, match: 'all', path: '', also: a.also.map(condition) })) : d.addr.map(a => ({ ...a, also: a.also.map(condition) })), extra: d.extra };
};
const kindOf = (c, d) => c.kind === 'options' || c.kind === 'certificates' ? 'tls/' + c.kind : `${d.proto}/${c.kind}`;
const HOST = /^(\*\.)?([a-z0-9_]([a-z0-9_-]*[a-z0-9_])?\.)*[a-z0-9_]([a-z0-9_-]*[a-z0-9_])?$/;
const cleanAddress = (a, http) => {
  a.host = a.host.trim().replace(/^https?:\/\//i, '').toLowerCase();
  const m = a.host.match(/^([^/]+)(\/.*)$/);
  if (m) { a.host = m[1]; if (http && m[2] !== '/' && a.match === 'all') { a.match = 'prefix'; a.path = m[2]; } }
};
const wrongCondition = (c, k, E) => {
  c.value = c.value.trim(); c.key = c.key.trim();
  const { type, values } = condition(c), at = k + 'v';
  if (isKeyed(type) && !c.key) E[k + 'k'] = 'Enter a name.';
  else if (c.key.includes('`')) E[k + 'k'] = 'Remove the backtick.';
  if (!values.length && type !== 'Query') E[at] = 'Enter a value.';
  else if (c.value.includes('`')) E[at] = 'Remove the backtick.';
  else if (/^Path(Prefix)?$/.test(type) && !c.value.startsWith('/')) E[at] = 'Start the path with a slash, such as /shop.';
  else if (type === 'ClientIP' && values.some(x => !/^[0-9a-f.:]+(\/\d+)?$/i.test(x))) E[at] = 'Use IP addresses or ranges, such as 10.0.0.0/8.';
  else if (type === 'Method' && values.some(x => !/^[A-Z-]+$/.test(x))) E[at] = 'Use methods such as GET or POST.';
};
const WRONG = {
  routers: d => {
    const E = {}, tcp = d.proto === 'tcp';
    if (d.proto !== 'udp') {
      if (d.custom != null) { if (!d.custom.trim()) E.custom = 'Enter a rule.'; }
      else d.addr.forEach((a, i) => {
        cleanAddress(a, !tcp);
        if (!a.host) E['h' + i] = 'Enter a domain, or * for any domain.';
        else if (a.host !== '*' && (!HOST.test(a.host) || tcp && a.host.startsWith('*'))) E['h' + i] = `"${a.host}" is not a valid domain. Use a form like app.example.com.`;
        else for (const r of S.D.draft[d.proto + '/routers']) if (r.name !== d.id && (r.addresses || r.matches) && !d.prio && !r.definition.priority && (r.addresses || r.matches).some(b => showAddr(b) === showAddr(a)) && (!d.ep.length || !r.definition.entryPoints || r.definition.entryPoints.some(p => d.ep.includes(p)))) E['h' + i] = `${r.name} already uses this address. Change it, or set a priority.`;
        if (!tcp && a.match !== 'all') { a.path = a.path.trim(); if (a.match !== 'regex' && !a.path.startsWith('/')) E['p' + i] = 'Start the path with a slash, such as /shop.'; else if (!a.path) E['p' + i] = 'Enter a pattern.'; else if (a.path.includes('`')) E['p' + i] = 'Remove the backtick from the path.'; }
        a.also.forEach((c, j) => wrongCondition(c, `c${i}-${j}`, E));
      });
    }
    if (!d.svc) E.svc = 'Choose a service.';
    else if (!find(d.proto, 'services', d.svc) && !d.svc.endsWith('@internal')) E.svc = `${d.svc} does not exist. Choose another service.`;
    if (!d.ep.length && !d.anyEp && $('#ep-0')) E['ep-0'] = 'Choose at least one entry point.';
    if (d.prio && !/^\d+$/.test(d.prio = d.prio.trim())) E.prio = 'Priority must be a whole number.';
    return E;
  },
  services: d => {
    const E = {};
    if (d.yaml != null) { if (!d.yaml.trim()) E.yaml = 'Enter the settings.'; return E; }
    d.servers.forEach((s, i) => { s.url = s.url.trim(); if (!(d.proto === 'http' ? /^(https?|h2c):\/\/[^\s/]+/ : /^\S+:\d+$/).test(s.url)) E['u' + i] = d.proto === 'http' ? 'Enter a full address, such as http://10.0.0.5:8080.' : 'Enter a host and port, such as 10.0.0.5:5432.'; });
    d.check = d.check?.trim() ?? '';
    if (d.check && !d.check.startsWith('/')) E.sc = 'Start the path with a slash, such as /healthz.';
    return E;
  },
  middlewares: d => {
    const E = {};
    if (d.type === 'yaml') { if (!d.yaml?.trim()) E.yaml = 'Enter the settings.'; return E; }
    for (const [k, , t] of TYPES[d.type][1]) {
      const y = t === 'bool' ? '' : String(d.v[k] ?? '').trim(), f = 'v-' + k, l = lines(y);
      if (t === 'num') d.v[k] = y;
      if (t === 'codes' && (!y || codes(y).some(c => !/^[1-5]\d\d(-[1-5]\d\d)?$/.test(c)))) E[f] = 'Enter codes or ranges, such as 404, 500-599.';
      if (t === 'num' && y && !/^\d+$/.test(y)) E[f] = 'Enter a whole number.';
      else if (t === 'list' && !y || k === 'average' && !y) E[f] = 'Fill this in.';
      else if (k === 'sourceRange' && l.some(x => !/^[0-9a-f.:]+(\/\d+)?$/i.test(x))) E[f] = 'Use IP addresses or ranges, such as 10.0.0.0/8.';
      else if (k === 'prefixes' && l.some(x => !x.startsWith('/'))) E[f] = 'Start each prefix with a slash.';
      else if (k === 'users' && l.some(x => !/^[^:]+:.+/.test(x))) E[f] = 'Write each user as name:password.';
    }
    if (d.type === 'errors' && !d.html?.trim()) E.html = 'Write the page.';
    return E;
  },
  options: () => ({}),
};
const scrambled = /^(\$(2[abxy]?|apr1)\$|\{SHA\})/;
const hashUsers = async d => {
  if (d.type !== 'basicAuth') return;
  d.v.users = (await Promise.all(lines(d.v.users).map(async l => { const i = l.indexOf(':'), p = l.slice(i + 1); return scrambled.test(p) ? l : `${l.slice(0, i)}:${(await api('POST', '/api/hash', { password: p })).hash}`; }))).join('\n');
};
const formError = d => x => { d.err = { all: { message: x.message, problems: x.problems } }; render('#errs'); };
const review = () => go('changes');
const saved = what => toast(S.D.changes.length ? `${what} saved. Apply it when you are ready.` : `${what} is the same as before.`, S.D.changes.length ? 'Review' : '', review);

const saveForm = button => {
  const c = screenOf(S.view), d = form();
  if (!d) return;
  if (c.kind === 'certificates') return saveCert(button, d);
  if (c.list === 'access') return savePerson(button, d);
  if (c.list === 'alerts') return saveHook(button, d);
  if (c.list === 'policies') return savePolicy(button, d);
  const E = d.err = WRONG[c.kind](d);
  if (d.isNew) {
    d.name = d.name.trim();
    if (!/^[A-Za-z0-9][\w.-]*$/.test(d.name)) E.name = d.name ? 'Use letters, numbers, hyphens, dots and underscores only.' : 'Enter a name.';
    else if ((S.D.draft[kindOf(c, d)] || []).some(i => i.name === d.name)) E.name = 'That name is already used.';
  }
  if (Object.keys(E).length) return render('#errs');
  run(button, async () => {
    const name = d.id || d.name, view = S.view;
    await hashUsers(d); await storePage(d);
    await api(d.isNew || d.unset ? 'POST' : 'PUT', at(kindOf(c, d), name), payload(c.kind, d));
    d.dirty = false; await load(); delete S.forms[view]; go(c.list); saved(name);
  }, formError(d));
};
const saveCert = (button, d) => {
  const cert = $('#cc').files[0], key = $('#ck').files[0];
  if (!cert || !key) { d.err = { ...(!cert && { cc: 'Choose a certificate file.' }), ...(!key && { ck: 'Choose a private key file.' }) }; const keep = [$('#cc').files, $('#ck').files]; render('#errs'); $('#cc').files = keep[0]; $('#ck').files = keep[1]; return; }
  const body = new FormData();
  body.set('certificate', cert); body.set('key', key); if (d.id) body.set('replace', d.id);
  run(button, async () => { const r = await api('POST', '/api/certificates', body); await load(); back(); saved(r.domains[0] || 'Certificate'); }, formError(d));
};
const savePerson = (button, d) => run(button, async () => {
  const r = await api('POST', '/api/people', { name: d.name, email: d.email, role: d.role });
  delete S.forms[S.view]; go('access'); S.link = { name: d.name.trim(), url: r.setupLink }; loadPeople('#link');
}, formError(d));

const saveHook = (button, d) => run(button, async () => {
  await api('POST', '/api/webhooks', { name: d.name, format: d.format, url: d.url, token: d.format === 'discord' ? '' : d.token });
  delete S.forms[S.view]; S.hooks = null; go('alerts'); toast('Webhook added. Send a test to check it.');
}, formError(d));

const removeItem = (button, kind, it, done, failed) => run(button, async () => {
  const name = it.name ?? it.id;
  await api('DELETE', at(kind, name));
  await load(); done();
  if (it.change === 'added') {
    const again = it.yaml && (() => run(null, async () => { await api('POST', at(kind, name), { yaml: it.yaml }); await load(); render('#main h1'); }));
    return toast(`${name} deleted.`, again ? 'Undo' : '', again);
  }
  toast(`${name} will be deleted when you apply.`, 'Undo', () => run(null, async () => {
    await api('DELETE', '/api/changes/' + kind + '/' + enc(name));
    if (it.change && it.yaml) await api('PUT', at(kind, name), { yaml: it.yaml });
    await load(); render('#main h1');
  }));
}, failed);
const remove = button => {
  if (screenOf(S.view).list === 'policies') return removePolicy(button, form());
  const c = screenOf(S.view), d = form(), kind = kindOf(c, d);
  const it = c.kind === 'certificates' ? S.D.certificates.find(x => x.id === d.id) : c.kind === 'options' ? tlsRules().find(o => o.name === d.id) : d.it;
  removeItem(button, kind, { ...it, name: d.id }, () => { d.dirty = false; back(); }, formError(d));
};
const undo = button => run(button, async () => { await api('POST', `/api/applied/${button.dataset.id}/undo`); await load(); render('#main h1'); toast('Undone. Your files are back to how they were.'); });

const watchRestart = async () => {
  try { const r = await api('GET', '/api/restart', null, true); if (r.state || S.restart?.state) S.restart = r; }
  catch (x) { if (x.status === 401 || x.status === 403 || S.restart?.state !== 'restarting') return; }
  if (S.view !== 'restart' && S.view !== 'request-counts' && visitsOf(S.view) == null) return;
  const on = S.restart?.state === 'restarting';
  if (S.restart?.state && $('#rstate') && $('#rstate').dataset.now !== S.restart.state) { render('#main h1'); $('#rstate').dataset.now = S.restart.state; if (visitsOf(S.view) != null && S.restart.state === 'running') loadVisits(); }
  if (on) setTimeout(watchRestart, 1000);
};

let updateTimer = 0;
const showUpdates = u => {
  const a = document.activeElement, at = a?.dataset.a ? `[data-a="${a.dataset.a}"]${a.dataset.id ? `[data-id="${a.dataset.id}"]` : ''}` : '';
  const same = JSON.stringify(u) === JSON.stringify(S.updates);
  S.updates = u;
  if (same || S.view !== 'updates') return;
  render();
  if (at) ($(at + ':not(:disabled)') || $('#main h1'))?.focus({ preventScroll: true });
};
const watchUpdates = async () => {
  clearTimeout(updateTimer);
  try { showUpdates(await api('GET', '/api/updates', null, true)); }
  catch (x) { if (x.status === 401 || x.status === 403) return; if (!S.updates?.busy) showUpdates({ error: x.message }); }
  if (S.view === 'updates' && S.updates?.busy) updateTimer = setTimeout(watchUpdates, 1500);
};
const startUpdates = (t, path) => run(t, async () => { showUpdates(await api('POST', path)); updateTimer = setTimeout(watchUpdates, 1000); }, x => showUpdates({ error: x.message, problems: x.problems }));

const copy = async (from, done) => {
  try { await navigator.clipboard.writeText(from.value ?? from.textContent); toast(done); }
  catch { if (from.select) from.select(); else getSelection().selectAllChildren(from); toast('Your browser blocked copying. The text is selected, so copy it yourself.'); }
};

const edit = (fn, focus) => { const d = form(); fn(d); d.dirty = true; render(focus); };
const ACT = {
  leave: () => go(V[S.from] ? S.from : 'overview'), cancel: back, skip: () => $('#main').focus(),
  menu: () => { const o = !$('#nav').classList.contains('open'); menu(o); if (o) $('#nav a').focus(); },
  quiet: () => { S.quiet = !S.quiet; render('#main [data-a=quiet]'); }, mwmore: t => { const k = t.dataset.id; S.mwOpen[k] = !S.mwOpen[k]; render(`#main [data-a=mwmore][data-id="${CSS.escape(k)}"]`); },
  toastgo: () => { const f = undoFn; $('#toasts').innerHTML = ''; f?.(); }, toastx: () => { $('#toasts').innerHTML = ''; $('#main')?.focus(); },
  clear: () => { Object.assign(S.lists[S.view], { q: '', page: 1 }, S.lists[S.view].levels ? { levels: [] } : {}); render('#q'); },
  remove: t => { const [p, w] = t.dataset.kind.split('/'), it = find(p, w, t.dataset.name); if (it) removeItem(null, it.kind, it, () => render('#main h1')); },
  jump: t => { const x = $('#' + t.dataset.id); const box = x?.closest('details'); if (box) box.open = true; x?.focus(); x?.scrollIntoView({ block: 'center' }); },
  addaddr: () => edit(d => d.addr.push(newAddress()), '#h' + form().addr.length),
  deladdr: t => { edit(d => { d.addr.splice(+t.dataset.i, 1); d.err = {}; }, '#h0'); say('Address removed'); },
  addcond: t => { const i = +t.dataset.i, d = form(); edit(d => d.addr[i].also.push({ type: conditionsFor(d.proto)[0], not: 'is', key: '', value: '' }), `#c${i}-${d.addr[i].also.length}t`); },
  delcond: t => { const i = +t.dataset.i; edit(d => { d.addr[i].also.splice(+t.dataset.j, 1); d.err = {}; }, '#addcond' + i); say('Condition removed'); },
  custom: () => edit(d => { d.addr.forEach(a => cleanAddress(a, d.proto === 'http')); d.custom = d.addr.some(a => a.host) ? rule(d) : ''; d.err = {}; }, '#custom'),
  simple: () => edit(d => { d.custom = null; d.err = {}; }, '#h0'),
  mv: t => { if (t.getAttribute('aria-disabled') === 'true') return; const i = +t.dataset.i, n = +t.dataset.d, j = i + n; edit(d => { [d.mw[i], d.mw[j]] = [d.mw[j], d.mw[i]]; }, `#${n < 0 ? 'up' : 'dn'}${j}`); say(`${form().mw[j]} is now ${j + 1} of ${form().mw.length}`); },
  delmw: t => { const m = form().mw[+t.dataset.i]; edit(d => d.mw.splice(+t.dataset.i, 1), '#addmw'); say(m + ' removed'); },
  addmw: () => { const m = $('#addmw').value; edit(d => d.mw.push(m), '#addmw'); say(`${m} added as number ${form().mw.length}`); },
  copy: t => copy($('#' + t.dataset.from), 'YAML copied.'), copylink: () => copy($('#linkv'), 'Link copied.'),
  addurl: () => edit(d => d.servers.push({ url: '', rest: {} }), '#u' + form().servers.length),
  delurl: t => edit(d => { d.servers.splice(+t.dataset.i, 1); d.err = {}; }, '#u0'),
  codemode: t => {
    const d = form();
    if (d.type === 'errors' && d.isNew && !d.name?.trim()) { d.err = { name: 'Enter a name.' }; return render('#name'); }
    run(t, async () => {
      if (d.type !== 'yaml') { await hashUsers(d); await storePage(d); Object.assign(d, { was: d.type, yaml: middlewareCode(d), type: 'yaml' }); }
      else if (!d.yaml?.trim()) Object.assign(d, { type: d.was || 'headers', v: {}, extra: '', yaml: undefined });
      else {
        const { definition } = await api('POST', '/api/yaml', { yaml: d.yaml });
        const f = middlewareForm({ kind: d.proto + '/middlewares', name: d.id, definition });
        if (f.type === 'yaml') { d.err = { yaml: "The form can't show this, so it stays in code." }; return render('#yaml'); }
        Object.assign(d, { type: f.type, v: f.v, scheme: f.scheme, extra: f.extra, yaml: undefined, page: f.page, service: f.service, query: f.query, html: undefined });
      }
      d.err = {}; d.dirty = true; render('[data-a=codemode]');
    }, x => { d.err = { yaml: x.message }; render('#yaml'); });
  },
  asyaml: () => edit(d => { d.yaml = asYaml(d); d.err = {}; }, '#yaml'),
  del: remove, undo,
  ask: t => askAssist(t),
  delassist: t => {
    if (S.sure !== 'assist') { S.sure = 'assist'; render('[data-a=delassist]'); say('Press again to remove'); return; }
    run(t, async () => { await api('DELETE', '/api/settings/assist'); S.sure = ''; S.answers.clear(); toast('Assist removed.'); await loadAssist(); });
  },
  logpause: t => { S.log.paused = !S.log.paused; t.setAttribute('aria-pressed', S.log.paused); if (!S.log.paused) loadLog(); },
  countson: t => run(t, async () => { S.restart = await api('POST', '/api/counts/setup', { sum: S.setup.sum }); render('#main h1'); setTimeout(watchRestart, 1000); }, x => { toast(x.message); S.setup = null; render('#main h1'); loadSetup(); }),
  visitson: t => run(t, async () => { S.restart = await api('POST', '/api/visits/setup', { sum: S.setup.sum }); render('#main h1'); setTimeout(watchRestart, 1000); }, x => { toast(x.message); S.setup = S.visits = null; render('#main h1'); loadVisits(true); }),
  keep: t => run(t, async () => { await api('POST', `/api/applied/${t.dataset.id}/confirm`); await load(); update(); $('#main').focus(); toast('Changes kept.'); }),
  drop: t => run(t, async () => { await api('DELETE', `/api/changes/${t.dataset.kind}/${enc(t.dataset.id)}`); await load(); S.applyError = null; render('#main h1'); say('Change discarded'); }),
  apply: t => run(t, async () => {
    t.textContent = 'Applying';
    const r = await api('POST', '/api/apply');
    await load(); S.applyError = null; poll();
    const to = V[S.from] && S.from !== 'changes' ? S.from : 'overview';
    const text = r.landed ? `${many(r.applied, 'change')} applied. Traefik is using ${r.applied === 1 ? 'it' : 'them'} now.` : `${many(r.applied, 'change')} written, but Traefik hasn't picked ${r.applied === 1 ? 'it' : 'them'} up yet.${r.problems?.length ? ' ' + r.problems[0].message : ''}`;
    go(to); toast(text, 'Undo', () => undo({ dataset: { id: r.id } }));
  }, async x => {
    if (x.status && !offline) { S.applyError = x; await load().catch(() => {}); if (S.D) render('#errs'); return; }
    offline = lost = true; keepBar(); poll(1000); toast("The connection dropped while applying. If the panel doesn't come back, the change is undone after 60 seconds.");
  }),
  out: () => run(null, async () => { stream?.end(); await api('POST', '/api/sign-out'); history.replaceState(null, '', '#overview'); toGate(); }),
  gate: () => toGate(),
  retry: b => run(b, () => { b.textContent = 'Loading'; return enter(); }, notLoaded),
  copykey: async t => {
    try { await navigator.clipboard.writeText(S.gate.secret); t.textContent = 'Copied'; say('Setup key copied'); }
    catch { getSelection().selectAllChildren($('#skey')); say('Setup key selected. Copy it from the page.'); }
  },
  peek: t => { const p = $('#pass'), s = p.type === 'password'; p.type = s ? 'text' : 'password'; t.textContent = s ? 'Hide' : 'Show'; t.setAttribute('aria-pressed', s); },
  reset: t => run(t, async () => { const p = S.people.find(p => p.id === t.dataset.id), r = await api('POST', `/api/people/${enc(p.id)}/reset`); S.link = { name: p.name, url: r.setupLink }; render('#link'); }),
  delperson: t => {
    const i = t.dataset.id, again = `[data-a=delperson][data-id="${CSS.escape(i)}"]`;
    if (S.sure !== i) { S.sure = i; render(again); say('Press again to remove'); return; }
    run(t, async () => { const p = S.people.find(p => p.id === i); await api('DELETE', '/api/people/' + enc(i)); S.sure = ''; if (S.link?.name === p.name) S.link = null; toast(p.name + ' removed.'); await loadPeople(); });
  },
  passkey: t => passkey(t, '/api/sign-in/passkey', false, () => enter().catch(notLoaded), gateErr()),
  addpasskey: t => passkey(t, '/api/passkeys', true, async () => { toast('Passkey added.'); await loadPasskeys(); }, x => toast(x.message)),
  delpasskey: t => {
    const i = t.dataset.id, again = `[data-a=delpasskey][data-id="${CSS.escape(i)}"]`;
    if (S.sure !== i) { S.sure = i; render(again); say('Press again to remove'); return; }
    run(t, async () => { await api('DELETE', '/api/passkeys/' + enc(i)); S.sure = ''; toast('Passkey removed.'); await loadPasskeys(); });
  },
  endsession: t => run(t, async () => { await api('DELETE', '/api/sessions/' + enc(t.dataset.id)); toast('Signed out.'); await loadSessions(); }),
  endall: t => {
    const here = $('#endhere').checked, phones = !!$('#endphones')?.checked;
    if (t.dataset.sure !== '1') { t.dataset.sure = '1'; t.textContent = 'Confirm'; say('Press again to sign out'); return; }
    run(t, async () => { await api('POST', '/api/sessions/end', { here, phones }); if (here) { stream?.end(); return toGate(); } toast('Signed out everywhere else.'); await loadSessions(); });
  },
  clearfailed: t => {
    if (S.sure !== 'failed') { S.sure = 'failed'; render('[data-a=clearfailed]'); say('Press again to clear'); return; }
    run(t, async () => { await api('DELETE', '/api/sign-ins'); S.sure = ''; await loadFailed(); });
  },
  addphone: t => run(t, async () => { S.pair = await api('POST', '/api/devices/pair'); render('#pair'); watchPhones(); }),
  donephone: () => { S.pair = null; loadPhones(); },
  delphone: t => {
    const i = t.dataset.id, again = `[data-a=delphone][data-id="${CSS.escape(i)}"]`;
    if (S.sure !== i) { S.sure = i; render(again); say('Press again to remove'); return; }
    run(t, async () => { await api('DELETE', '/api/devices/' + enc(i)); S.sure = ''; toast('Phone removed.'); await loadPhones(); });
  },
  testhook: t => {
    const i = t.dataset.id, again = `[data-a=testhook][data-id="${CSS.escape(i)}"]`;
    run(t, async () => { await api('POST', `/api/webhooks/${enc(i)}/test`); toast('Test sent.'); await loadHooks(again); }, async x => { await loadHooks(again); toast(x.message); });
  },
  delhook: t => {
    const i = t.dataset.id, again = `[data-a=delhook][data-id="${CSS.escape(i)}"]`;
    if (S.sure !== i) { S.sure = i; render(again); say('Press again to remove'); return; }
    run(t, async () => { await api('DELETE', '/api/webhooks/' + enc(i)); S.sure = ''; toast('Webhook removed.'); await loadHooks(); });
  },
  restart: t => run(t, async () => { S.restart = await api('POST', '/api/restart'); render('#main h1'); setTimeout(watchRestart, 1000); }, x => { S.restart = { error: x.message, problems: x.problems }; render('#errs'); }),
  checkupdates: t => { S.sure = ''; startUpdates(t, '/api/updates/check'); },
  doupdate: t => {
    const i = t.dataset.id;
    if (S.sure !== 'update-' + i) { S.sure = 'update-' + i; render(`[data-a=doupdate][data-id="${i}"]`); say('Press again to update'); return; }
    S.sure = ''; startUpdates(t, '/api/updates/' + i);
  },
  find: () => palette(), pick: t => pick(t.dataset.h), palx: () => $('#pal').close(),
};
const code = () => $('#code').value.replace(/\s/g, '');
const badCode = () => { if (/^\d{6}$/.test(code())) return false; gateErr('#code')({ message: 'Enter all 6 digits of the code.' }); return true; };
const SUBMIT = {
  form: saveForm,
  signin: b => {
    const user = $('#user').value.trim(), password = $('#pass').value;
    if (!user || !password) return gateErr(user ? '#pass' : '#user')({ message: 'Enter your username and password.' });
    run(b, async () => { const r = await api('POST', '/api/sign-in', { user, password }); Object.assign(S.gate, { step: 'code', token: r.token, error: '' }); render('#code'); }, gateErr('#pass'));
  },
  codef: b => { if (!badCode()) run(b, async () => { await api('POST', '/api/sign-in/code', { token: S.gate.token, code: code() }); await enter().catch(notLoaded); }, x => /password again/.test(x.message) ? toGate({ error: x.message }) : gateErr('#code')(x)); },
  setup: b => {
    const password = $('#np').value;
    if ([...password].length < 12) return gateErr('#np')({ message: 'Use a password of at least 12 characters.' });
    if (!badCode()) run(b, async () => { await api('POST', '/api/setup/finish', { token: S.gate.token, name: $('#sname')?.value, email: $('#semail')?.value, password, code: code() }); await enter().catch(notLoaded); }, gateErr('#code'));
  },
  passf: b => {
    const current = $('#pold').value, password = $('#pnew').value, err = at => x => { $('#passerr').innerHTML = gerr(x.message); $(at).focus(); };
    if (!current) return err('#pold')({ message: 'Enter your current password.' });
    if ([...password].length < 12) return err('#pnew')({ message: 'Use a password of at least 12 characters.' });
    run(b, async () => { await api('POST', '/api/password', { current, password, phones: !!$('#passphones')?.checked }); toast('Password changed. Your other browsers are signed out.'); await loadSessions(); }, err('#pold'));
  },
  assistf: b => run(b, async () => {
    const o = S.aform;
    S.assist = await api('PUT', '/api/settings/assist', { ...o, address: o.provider === 'openai' ? o.address : '' });
    S.aform = null; S.answers.clear(); render('#main h1'); toast(S.assist.on ? 'Assist is on. Open a warning in the log to use it.' : 'Assist is off.');
  }, x => { $('#aerr').innerHTML = gerr(x.message); $('#aerr').scrollIntoView({ block: 'nearest' }); }),
  plugf: b => {
    const id = S.plugin.plugin.id, o = S.pform, missing = o.on && S.plugin.fields.find(f => f.required && !o.settings[f.key].trim());
    const err = (m, at) => { $('#perr').innerHTML = gerr(m); $(at)?.focus(); };
    if (missing) return err('Fill in every field that is needed.', '#pf-' + missing.key);
    run(b, async () => { await api('PUT', '/api/plugins/' + enc(id), o); S.plugins = null; toast('Plugin saved.'); go('plugins'); }, x => err(x.message, '#pon'));
  },
};

let pi = 0, pl = [];
const palList = q => {
  const l = [...navList().map(n => [n[1], 'Page', n[0]]), ['Settings', 'Page', 'preferences'], ['Phones', 'Page', 'phones'], ['Passkeys', 'Page', 'passkeys'], ['Sessions', 'Page', 'sessions'], ...(isAdmin() ? [['People and sign-in', 'Page', 'access'], ['Failed sign-ins', 'Page', 'failed-sign-ins'], ['Route policies', 'Page', 'policies'], ['Alerts', 'Page', 'alerts'], ['Plugins', 'Page', 'plugins'], ['Assist', 'Page', 'assist'], ...(S.D.canUpdate ? [['Updates', 'Page', 'updates']] : []), ['Restart Traefik', 'Page', 'restart']] : []),
    ...all('routers').map(r => [r.name + ' ' + ((r.addresses || r.matches)?.[0]?.host || ''), 'Route', id('route', r)]), ...all('services').map(r => [r.name, 'Service', id('service', r)]), ...all('middlewares').map(r => [r.name, 'Middleware', id('middleware', r)]), ...(isAdmin() ? [['Add route', 'Action', 'new-route']] : [])];
  pl = l.filter(x => x.join(' ').toLowerCase().includes(q.toLowerCase())).slice(0, 8); pi = 0; palDraw();
};
const palDraw = () => {
  $('#opts').innerHTML = pl.map((x, i) => `<div role="option" id="o${i}" aria-selected="${i === pi}" data-a="pick" data-h="${e(x[2])}"><span class="any">${e(x[0])}</span><span class="soft">${x[1]}</span></div>`).join('');
  const c = $('#pq'); pl.length ? c.setAttribute('aria-activedescendant', 'o' + pi) : c.removeAttribute('aria-activedescendant');
  $('#pcount').textContent = pl.length ? many(pl.length, 'result') : 'Nothing matches. Try a route name or a domain.';
};
const palette = () => {
  if ($('#pal').open || !S.D) return;
  $('#pal').innerHTML = '<div class="db"><div class="f"><label for="pq">Search routes, services and pages</label><div class="srow"><input id="pq" role="combobox" aria-expanded="true" aria-controls="opts" aria-autocomplete="list" autocomplete="off"><button data-a="palx">Close</button></div></div><div id="opts" role="listbox" aria-label="Results"></div><p id="pcount" class="soft" role="status"></p></div>';
  $('#pal').showModal(); $('#pq').focus(); palList('');
};
const pick = h => { $('#pal').close(); go(h); };

$('#pal').addEventListener('close', () => setTimeout(() => { if (document.activeElement === document.body) $('#main h1')?.focus(); }));
document.addEventListener('click', ev => {
  const t = ev.target.closest('[data-a]');
  const line = !ev.target.closest('a,button,input,select,summary') && !String(getSelection()) && ev.target.closest('tr[data-go]:not(.u-table *)');
  if (t) { if (t.tagName === 'A') ev.preventDefault(); ACT[t.dataset.a]?.(t); }
  else if (line) go(line.dataset.go);
  else if ($('#nav')?.classList.contains('open') && !ev.target.closest('#nav')) menu(false);
  if (ev.target.id === 'pal') { const r = ev.target.getBoundingClientRect(); if (ev.clientY < r.top || ev.clientY > r.bottom || ev.clientX < r.left || ev.clientX > r.right) ev.target.close(); }
});
document.addEventListener('submit', ev => { ev.preventDefault(); SUBMIT[ev.target.id]?.(ev.submitter || ev.target.querySelector('button:not([type=button])')); });
document.addEventListener('scroll', ev => { if (ev.target.matches?.('.code > textarea')) ev.target.previousElementSibling && (ev.target.previousElementSibling.scrollTop = ev.target.scrollTop); }, true);
document.addEventListener('keydown', ev => {
  const t = ev.target;
  if (t.matches?.('.code > textarea') && ev.key === 'Enter' && !ev.ctrlKey && !ev.metaKey && !ev.isComposing) {
    ev.preventDefault(); const line = t.value.slice(0, t.selectionStart).split('\n').pop();
    t.setRangeText('\n' + line.match(/^ */)[0] + (line.endsWith(':') ? '  ' : ''), t.selectionStart, t.selectionEnd, 'end'); t.dispatchEvent(new Event('input', { bubbles: true })); return;
  }
  if ((ev.ctrlKey || ev.metaKey) && ev.key.toLowerCase() === 'k' && S.D) { ev.preventDefault(); palette(); }
  if (ev.key === 'Escape' && $('#nav')?.classList.contains('open')) { menu(false); $('#menu').focus(); }
  if (t.id === 'pq') {
    const n = pl.length;
    if (n && (ev.key === 'ArrowDown' || ev.key === 'ArrowUp')) { ev.preventDefault(); pi = (pi + (ev.key === 'ArrowDown' ? 1 : n - 1)) % n; palDraw(); }
    if (ev.key === 'Enter' && pl[pi]) { ev.preventDefault(); pick(pl[pi][2]); }
  }
});
const reshape = (d, f, c) => {
  if (f === 'proto' && c.kind === 'routers') { const eps = S.D.overview.entryPoints.filter(p => p.name !== 'traefik' && (p.protocol === 'udp') === (d.proto === 'udp')); Object.assign(d, { ep: d.proto === 'http' ? d.ep.filter(n => eps.some(p => p.name === n)) : eps.length === 1 ? [eps[0].name] : [], svc: '', mw: [], custom: null, addr: d.addr.map(a => ({ ...a, also: a.also.filter(c => conditionsFor(d.proto).includes(c.type)) })), tls: 'off', err: {} }); }
  if (f === 'proto' && c.kind === 'middlewares') Object.assign(d, d.proto === 'http' ? { type: 'headers', v: {}, extra: '', yaml: undefined } : { type: 'yaml', yaml: '' }, { err: {} });
  if (f === 'type') Object.assign(d, { v: {}, extra: '', yaml: undefined, html: undefined, err: {} });
};
document.addEventListener('beforeinput', ev => { if ('fixed' in ev.target.dataset) ev.preventDefault(); });
document.addEventListener('input', ev => {
  const t = ev.target, f = t.dataset.f;
  if (t.id === 'pq') return palList(t.value);
  if (t.dataset.list) return relist({ q: t.value });
  if (t.closest('#levels')) return relist({ levels: [...document.querySelectorAll('#levels :checked')].map(x => x.value) });
  if (t.id === 'lq') { S.log.q = t.value; clearTimeout(logTyping); logTyping = setTimeout(loadLog, 250, 'filter'); return; }
  if (/^try(m|ip|h)?$/.test(t.id)) { const d = form(); if (d) d[t.id === 'try' ? 'tryv' : t.id] = t.value; return testAddress(); }
  if (t.closest('#plugf')) { if (t.id === 'pon') S.pform.on = t.checked; else S.pform.settings[t.dataset.pf] = t.value; return; }
  if (t.dataset.af) {
    const k = t.dataset.af, o = S.aform;
    o[k] = t.type === 'checkbox' ? t.checked : t.value;
    if (k === 'provider') { const same = S.assist.provider === t.value; Object.assign(o, { model: same && S.assist.model || AI_MODEL[t.value], address: same ? S.assist.address : '', key: '' }); render('#aprov'); }
    return;
  }
  const d = form();
  if (!f || !d || !t.closest('#form')) return;
  if (t.closest('.code')) t.closest('.code').firstElementChild.textContent = gutter(t.value);
  d.dirty = true;
  if (f === 'ep') { d.ep = [...document.querySelectorAll('[data-f=ep]:checked')].map(x => x.value); }
  else if (f === 'routes' || f === 'mw') d[f === 'mw' ? 'mw' : d.all ? 'except' : 'chosen'] = [...document.querySelectorAll(`[data-f=${f}]:checked`)].map(x => x.value);
  else { const p = f.split('.'), last = p.pop(); p.reduce((o, k) => o[k], d)[last] = t.type === 'checkbox' ? t.checked : t.value; }
  if (d.type === 'errors') showPage(500);
  if ('r' in t.dataset) { reshape(d, f, screenOf(S.view)); render('#' + t.id); } else refresh();
});
document.addEventListener('change', ev => {
  const t = ev.target;
  if (t.name === 'vper' || t.name === 'vby') { S.vis[t.name === 'vper' ? 'period' : 'by'] = t.value; render('#' + t.id); loadVisits(); }
  if (t.name === 'lview') { S.log.view = t.value; S.log.data = null; render('#' + t.id); loadLog(); }
  if (t.id === 'llev') { S.log.level[S.log.view] = t.value; loadLog('filter'); }
  if (t.id === 'vdom') { S.vis.domain = t.value; loadVisits(); }
  if (t.name === 'mper') { S.f.per = t.value; S.bar = -1; render('#' + t.id); }
  if (t.id === 'fper') { S.f.per = t.value; redraw(); say(shortText() || 'Counts updated'); }
  if (t.name === 'zoom') { S.prefs.zoom = t.value; applyPrefs(); }
  if (t.id === 'contrast' || t.id === 'motion') { S.prefs[t.id] = t.checked ? (t.id === 'contrast' ? 'more' : 'less') : ''; applyPrefs(); }
  if (t.dataset.role) run(t, async () => { await api('PATCH', '/api/people/' + enc(t.dataset.role), { role: t.value }); S.people.find(p => p.id === t.dataset.role).role = t.value; toast('Role changed.'); }, x => { toast(x.message); render('#' + CSS.escape(t.id)); });
  if (t.dataset.rule) run(t, async () => {
    const k = t.dataset.rule, v = t.type === 'checkbox' ? t.checked : +t.value;
    await api('PUT', '/api/settings/sign-in', { [k]: v }); S.settings.signIn[k] = v; toast('Sign-in rules saved.');
    if (k === 'keepDays') await loadFailed('#' + t.id);
  }, x => { toast(x.message); render('#' + t.id); });
  if (t.id === 'polon') run(t, async () => { await api('PUT', '/api/policies', { on: t.checked }); await load(); render('#polon'); toast(t.checked ? 'Policies are on.' : 'Policies are off.'); }, x => { toast(x.message); render('#polon'); });
  if (t.id === 'idle') run(t, async () => { await api('PUT', '/api/settings/idle', { minutes: +t.value }); S.settings.idleMinutes = +t.value; toast('Sign-in rules saved.'); });
});
document.addEventListener('ui-sort', ev => { if (S.lists[ev.target.id]) { S.lists[ev.target.id].sort = ev.detail; relist(); } });
document.addEventListener('ui-page', ev => { if (S.lists[ev.target.id]) { S.lists[ev.target.id].page = ev.detail.page; redraw(); scrollTo(0, 0); } });
const pickBar = i => {
  const bars = [...document.querySelectorAll('#chart i')];
  const k = Math.max(0, Math.min(bars.length - 1, i));
  if (!bars[k] || bars[k].hasAttribute('data-off')) return;
  S.bar = k;
  bars.forEach((b, k) => b.classList.toggle('on', k === S.bar));
  $('#read').textContent = bars[S.bar].dataset.t;
};
for (const type of ['pointerdown', 'pointermove']) document.addEventListener(type, ev => {
  const box = ev.target.closest?.('#chart .bars'); if (!box) return;
  const r = box.getBoundingClientRect();
  pickBar(Math.floor((ev.clientX - r.left) / r.width * box.children.length));
});
document.addEventListener('keydown', ev => {
  if (ev.target.id !== 'chart' || !['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(ev.key)) return;
  ev.preventDefault();
  const n = document.querySelectorAll('#chart i').length, at = S.bar < 0 ? n : S.bar;
  pickBar(ev.key === 'Home' ? [...document.querySelectorAll('#chart i')].findIndex(b => !b.hasAttribute('data-off')) : ev.key === 'End' ? n - 1 : at + (ev.key === 'ArrowLeft' ? -1 : 1));
});
document.addEventListener('mouseover', ev => trace(ev.target));
document.addEventListener('focusin', ev => trace(ev.target));
document.addEventListener('visibilitychange', () => { if (document.hidden) stream?.end(); else if (S.D) poll(0); });
addEventListener('hashchange', () => nav());
addEventListener('beforeunload', ev => { if (Object.values(S.forms).some(d => d.dirty)) ev.preventDefault(); });
new ResizeObserver(() => S.D && drawMap()).observe($('#root'));
document.fonts?.ready.then(() => S.D && drawMap());

const applyPrefs = () => {
  const d = document.documentElement;
  for (const [k, v] of Object.entries(S.prefs)) v ? d.dataset[k] = v : delete d.dataset[k];
  try { localStorage.traefikManager = JSON.stringify(S.prefs); } catch { }
};
try { Object.assign(S.prefs, JSON.parse(localStorage.traefikManager || '{}')); } catch { }
applyPrefs();

const failedSSO = location.hash.match(/^#sign-in-failed-(\w+)$/);
if (failedSSO) history.replaceState(null, '', '#overview');
if (location.hash.startsWith('#setup-')) startSetup(location.hash.slice(7));
else if (failedSSO) toGate({ error: ssoFailed(failedSSO[1]) });
else enter().catch(notLoaded);
