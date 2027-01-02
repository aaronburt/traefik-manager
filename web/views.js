import { TYPES, MATCH, CONDITIONS, conditionsFor, condition, isKeyed, newAddress, STRATEGIES, get, bare, yaml, rule, showAddr, routeForm, routeYaml, serviceForm, serversOf, middlewareForm, middlewareDef, serviceDef, typeOf, lines, facts, entryTls, tlsName, tlsForm, diff } from './model.js';

import * as u from './ui/parts.js';
import { columns, stack, fields, condition as conditionLine, sides, stages, quietButton, panelFrame, overviewPage, listPage, editPage, indexPage, menuPage, settingPage, gatePage } from './ui/layout.js';
import { attrs, html, raw } from './ui/html.js';
import * as past from './history.js';
import { askButton, askCode, askPanel, askRule, reviewing } from './assist.js';

export const S = {
  vis: { period: '24h', by: 'address', domain: '', on: '' }, visits: null,
  log: { view: 'traefik', q: '', only: '', paused: false, data: null }, assist: null, aform: null, answers: new Map(),
  D: null, view: '', from: '', forms: {}, f: { per: '1' }, lists: { routes: { q: '', only: '', sort: { by: 'hits', dir: -1 }, page: 1 }, services: { q: '', only: '', sort: { by: 'name', dir: 1 }, page: 1 }, middlewares: { q: '', only: '', sort: { by: 'name', dir: 1 }, page: 1 }, certificates: { q: '', only: '', page: 1 }, versions: { q: '', only: '', page: 1 }, failed: { page: 1 } }, setup: null, bar: -1,
  versionsAs: '', quiet: false, picked: '', index: {}, gate: null, people: null, hooks: null, settings: null, passkeys: null, sessions: null, failed: null, plugins: null, plugin: null, updates: null, link: null, restart: null,
  prefs: { zoom: '90', contrast: '', motion: '' },
};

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
const resolver = n => /^(le|lets?-?encrypt)$/i.test(n) && S.D.overview.resolvers.filter(r => /^(le|lets?-?encrypt)$/i.test(r.name)).length < 2 ? "Let's Encrypt" : n;
const entryPoints = d => {
  const known = S.D.overview.entryPoints.filter(p => (p.protocol === 'udp') === (d.proto === 'udp') && (p.name !== 'traefik' || d.ep.includes(p.name)));
  return [...known, ...d.ep.filter(n => !known.some(p => p.name === n)).map(name => ({ name, port: 0 }))];
};
const mwLabel = it => { const t = it && (typeOf(it.definition) || Object.keys(it.definition)[0]); return !it ? 'Missing' : TYPES[t]?.[0] || (t ? 'Custom' : 'Empty'); };
export const blankRoute = () => {
  const o = S.D.overview, eps = o.entryPoints.filter(p => p.protocol !== 'udp' && p.name !== 'traefik'), ep = eps.find(p => p.port === 443) || eps.find(p => p.tls) || eps.find(p => !p.redirectsTo) || eps[0];
  const r = o.resolvers.find(r => r.challenge === 'dns') || o.resolvers[0];
  return { isNew: true, name: '', proto: 'http', addr: [newAddress()], custom: null, ep: ep ? [ep.name] : [], svc: '', mw: [], tls: ep?.tls ? 'off' : r ? 'r:' + r.name : ep?.port === 443 ? 'file' : 'off', tlsRest: {}, opt: 'default', prio: '', extra: '', err: {} };
};

const PAGE = { overview: 'Overview', routes: 'Routes', services: 'Services', middlewares: 'Middlewares', certificates: 'Certificates', logs: 'Logs', notifications: 'Notifications', changes: 'Review changes', preferences: 'Settings', access: 'People', passkeys: 'Passkeys', phones: 'Phones', sessions: 'Sessions', 'sign-in-rules': 'Sign-in rules', policies: 'Route policies', plugins: 'Plugins', 'request-counts': 'Request counts', versions: 'Versions', restart: 'Restart Traefik', display: 'Display', alerts: 'Alerts', history: 'History', assist: 'Assist', updates: 'Updates' };
export const trailTo = (...l) => l.map(x => typeof x === 'string' ? { to: x, label: PAGE[x] } : x);
const changed = c => c ? u.tag(c === 'added' ? 'New, not applied' : 'Edited, not applied', { tone: 'new' }) : '';
const protoTag = it => u.tag(protoOf(it).toUpperCase());
const marks = it => [it.readOnly ? u.tag('Read-only', { icon: 'lock' }) : '', protoOf(it) === 'http' || it.kind.endsWith('/routers') ? '' : protoTag(it), changed(it.change)];
const someRoutes = l => u.used(l.map(x => ({ label: bare(x), to: routeLink(x) })));
const routeLink = name => { const r = all('routers').find(r => r.name === bare(name)); return r ? id('route', r) : 'routes'; };
const routeRows = l => u.pairs(l.map(x => { const r = all('routers').find(r => r.name === bare(x)); return { label: bare(x), to: r ? id('route', r) : '', note: r ? brief(shown(r)) : '' }; }), { ruled: true, none: 'No routes' });
const adding = (to, label, icon) => isAdmin() ? { to, label, icon } : null;
const errors = d => d.err?.all ? failed(d.err.all.message, d.err.all.problems) : '';
const extraBox = d => u.more({ label: 'Advanced YAML', open: !!(d.extra || d.err.extra), body: html`<div class="u-stack">${yamlBox(d, { id: 'extra', name: 'extra', aria: 'Advanced YAML', value: d.extra || '', error: d.err.extra })}</div>` });
const yamlBox = (d, o) => askCode(S.D.assist, d, o, answer);
const day = t => new Date(t).toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' });
const daysTo = t => Math.floor((new Date(t) - Date.now()) / 864e5);

const factsOf = (c, side) => {
  const v = c[side];
  if (v && c.certificate) return { Covers: c.certificate.domains, Issuer: c.certificate.issuer, Expires: day(c.certificate.notAfter) };
  return facts(c.kind, v, c[side + 'Addresses'], resolver, isAdmin(), S.D.overview.entryPoints);
};
const none = v => v == null || v === '' || Array.isArray(v) && !v.length;
const CODE = new Set(['Hand-written rule', 'Other settings', 'Settings']);
const factList = f => u.facts(Object.entries(f).filter(([, v]) => !none(v)).map(([k, v]) => [k, [].concat(v).map(x => html`<div class="${CODE.has(k) ? 'u-mono code-line' : ''}">${x}</div>`)]));
export const inRows = c => {
  const A = factsOf(c, 'before'), B = factsOf(c, 'after');
  return [...new Set([...Object.keys(A), ...Object.keys(B)])].filter(f => JSON.stringify(A[f] ?? '') !== JSON.stringify(B[f] ?? '') && !((none(A[f]) || A[f] === 'Automatic') && none(B[f]))).map(f => ({ label: f.replace(', in order', ''), before: A[f] === 'Automatic' ? '' : A[f], after: B[f], mono: CODE.has(f) }));
};

export const KINDS = { routers: 'Route', services: 'Service', middlewares: 'Middleware', serversTransports: 'Server transport', options: 'TLS rules', stores: 'TLS store', certificates: 'Certificate' };

export const V = {};
const routeKey = it => `${protoOf(it)}/${it.name}`;
const addrOf = it => it.addresses || it.matches;
const brief = t => t.replace(/(\/.*)\*$/, '$1');
const shown = it => addrOf(it)?.length ? showAddr(addrOf(it)[0], protoOf(it)) + (addrOf(it).length > 1 ? ` and ${addrOf(it).length - 1} more` : '') : String(get(it.definition, 'rule') ?? (protoOf(it) === 'udp' ? 'All UDP traffic' : ''));
const epsOf = it => { const l = get(it.definition, 'entryPoints'); return l?.length ? l : S.D.overview.entryPoints.filter(p => p.name !== 'traefik' && (p.protocol === 'udp') === (protoOf(it) === 'udp')).map(p => p.name); };

const RANK = { bad: 0, warn: 1, wait: 2, ok: 3 };
const ill = l => l === 'bad' || l === 'warn' ? l : '';
const hits = r => counting() && hitsNow(r) || 0;
const RANGE = ['1h', '24h', '72h', '7d', '30d'];
const share = x => x ? x < .001 ? '<0.1%' : (x * 100).toFixed(1) + '%' : '0%';
const ranges = id => u.segments({ id, label: 'Count requests over', value: S.f.per, options: PERIODS.map(([l], i) => ({ value: i, label: RANGE[i], long: 'Last ' + l })) });
const BARS = [['5 minutes', 1 / 12], ['hour', 1], ['3 hours', 3], ['6 hours', 6], ['day', 24]];
const agoText = h => h === 0 ? 'now' : h < 1 ? `${Math.round(h * 60)} minutes ago` : h < 48 ? `${many(Math.round(h), 'hour')} ago` : `${Math.round(h / 24)} days ago`;
const barText = (n, ago, each) => n < 0 ? `${cap(agoText(ago))}: not counted yet` : `${ago === 0 ? 'Latest ' + each : cap(agoText(ago))}: ${num(n)} ${n === 1 ? 'request' : 'requests'}`;
const chart = i => {
  const list = S.D.counts.series[i], [each, hours] = BARS[i];
  return u.bars({ id: 'chart-' + i, label: 'Requests per ' + each, ends: [agoText(list.length * hours), 'now'], items: list.map((n, k) => ({ value: n, text: barText(n, (list.length - 1 - k) * hours, each) })) });
};
const failedShare = (r, i) => { const n = hitsOf(r, i); return n ? (S.D.counts.failed[r.name]?.[i] ?? 0) / n : 0; };
const recording = () => counting() && past.ready();
const period = () => recording() ? RANGE.indexOf(past.range()) : +S.f.per;
const hitsNow = r => {
  const sums = recording() && past.sums();
  return hitsOf(r, 0) == null ? null : sums ? Math.round(sums[r.name]?.requests || 0) : period() < 0 ? 0 : hitsOf(r, period());
};
const shareNow = r => {
  const sums = recording() && past.sums(), sum = sums && sums[r.name];
  return sums ? sum?.requests ? sum.errors / sum.requests : 0 : period() < 0 ? 0 : failedShare(r, period());
};
const picked = () => S.picked && all('routers', S.D.live).find(r => routeKey(r) === S.picked);
const figures = () => {
  const i = Math.max(0, period()), c = S.D.counts, r = picked(), n = r && hitsOf(r, i);
  const total = r ? n : c.series[i].reduce((a, n) => a + Math.max(0, n), 0), bad = r ? failedShare(r, i) : c.errors[i];
  return u.stats([{ label: 'Requests', value: total == null ? 'Not counted' : num(total) }, { label: 'Server errors', value: total == null ? '–' : share(bad), tone: bad > .01 ? 'bad' : '' }, ...(r ? [] : [{ label: 'Average response', value: c.ms[i] < 0 ? 'No data' : num(c.ms[i]), unit: c.ms[i] < 0 ? '' : 'ms' }])]);
};
const why = r => { const s = find(protoOf(r), 'services', svcOf(r), S.D.live), down = s ? serversOf(s).filter(x => s.serverStatus?.[x] && s.serverStatus[x] !== 'UP').length : 0; return !s && !builtIn(svcOf(r)) ? `${svcOf(r)} missing` : down ? `${down} of ${serversOf(s).length} servers down` : r.status.text; };
const trafficMap = (routes, hidden) => {
  const set = S.D.live, list = routes.filter(r => !hidden.includes(r)), known = S.D.overview.entryPoints.map(p => ({ id: p.name, port: p.port }));
  const taken = new Set(list.filter(r => protoOf(r) === 'http').flatMap(r => [svcOf(r), ...mwOf(r)])), plain = (r, n) => protoOf(r) !== 'http' && taken.has(n) ? `${n} (${protoOf(r)})` : n;
  const entry = r => epsOf(r)[0] || known[0]?.id || '', target = r => svcOf(r) && plain(r, svcOf(r));
  return u.map({
    id: 'traffic', label: 'Where traffic goes', selected: S.picked, figure: counting() ? 'Requests' : '', entries: known,
    routes: list.map(r => {
      const n = counting() ? hitsNow(r) : 0, bad = n ? shareNow(r) : 0, t = ill(r.status.level);
      return { id: routeKey(r), label: bare(r.name), address: brief(shown(r)), entry: entry(r), middlewares: mwOf(r).map(m => plain(r, m)), service: target(r), requests: n, text: n == null ? protoOf(r).toUpperCase() : counting() ? num(n) : '', tone: t, why: t === 'bad' ? 'Not working' : bad > .01 ? share(bad) + ' errors' : '', ...(t ? { note: why(r) } : {}), to: id('route', r) };
    }),
    services: [...new Map(list.filter(svcOf).map(r => [target(r), r]))].map(([sid, r]) => {
      const name = svcOf(r), s = find(protoOf(r), 'services', name, set), l = s ? serversOf(s) : [], h = s ? health(s) : null, gone = !s && !builtIn(name);
      return { id: sid, missing: gone, tone: h ? ill(h.level) : '', note: gone ? '' : h?.down ? `${h.down} of ${l.length} down` : l.length > 1 ? many(l.length, 'server') : s ? '' : elsewhere(name), to: s && s.source !== 'internal' ? id('service', s) : '' };
    }),
    middlewares: Object.fromEntries(list.flatMap(r => mwOf(r).filter(m => find(protoOf(r), 'middlewares', m)).map(m => [plain(r, m), { to: linkTo(`${protoOf(r)}/middlewares`, m) }]))),
  });
};
V.overview = () => {
  const routes = all('routers', S.D.live).sort((a, b) => RANK[a.status.level] - RANK[b.status.level] || (protoOf(a) !== 'http') - (protoOf(b) !== 'http') || hits(b) - hits(a));
  if (!routes.length) return String(listPage({ title: 'Overview', body: u.empty({ title: 'No routes yet' }), add: adding('new-route', 'Add route') }));
  const still = counting() && age() >= 24 ? routes.filter(r => protoOf(r) === 'http' && !ill(r.status.level) && hitsOf(r, 1) <= 10) : [], quiet = still.length < routes.length ? still : [];
  const one = picked(), web = !one || protoOf(one) === 'http', of = one && web ? [one.name, svcOf(one)] : [];
  return String(overviewPage({
    notice: counting() ? '' : countsNote(), figures: !counting() ? '' : recording() && web ? past.figures(...of) : figures(), quiet: quiet.length ? quietButton({ count: quiet.length, open: S.quiet, act: 'quiet' }) : '',
    range: recording() ? past.ranges() : counting() ? ranges('mper') : '', zoom: recording() ? past.zoom() : '',
    graph: recording() ? html`${past.overviewGraph(...of)}${past.follow()}` : counting() ? chart(+S.f.per) : '', map: trafficMap(routes, S.quiet ? [] : quiet),
  }));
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
  if (c.state === 'on') return !recording() && shortText() ? html`<p class="u-soft">${shortText()}</p>` : '';
  if (c.state === 'broken') return u.note({ tone: 'warn', title: "Request counts can't be read.", body: c.error });
  return isAdmin() ? u.note({ title: 'Request counts are off.', act: u.button({ label: 'Turn on', to: 'request-counts' }) }) : '';
};
const LEVELS = { bad: 'Not working', warn: 'Warning' };
export const pick = (id, options, value) => u.filter({ id, label: 'Show', value, options });
const listing = ({ key, one, screen, items, columns, text, level, value, row, range = '', notice = '', add, filters }) => {
  const l = S.lists[key], per = new Map(), lvl = level || (() => '');
  if (l.sort && !columns.some(c => c.id === l.sort.by)) l.sort = { by: 'name', dir: 1 };
  for (const it of items) per.set(lvl(it), (per.get(lvl(it)) || 0) + 1);
  const some = filters || Object.entries(LEVELS).filter(([k]) => per.get(k) || l.only === k).map(([k, label]) => ({ value: k, label, count: per.get(k) || 0, tone: k }));
  const { rows, page } = u.slice(items.filter(it => !l.only || lvl(it) === l.only), { q: l.q, text, sort: l.sort, value: (it, k) => k === 'name' ? it.name : value(it, k), page: l.page, size: 50, first: it => 2 - (RANK[lvl(it)] ?? 2) });
  l.found = page.total;
  return String(listPage({
    title: PAGE[key], notice, add,
    ...(items.length ? { search: u.search({ id: 'q', label: `Search ${key}`, value: l.q, data: { list: key } }), filters: some.length ? [pick('only', some, l.only)] : [], range } : {}),
    body: u.table({
      id: key, label: PAGE[key], of: one, sort: l.sort, page: page.pages > 1 ? page : null, columns,
      empty: items.length ? nothing(key) : u.empty({ title: `No ${key} yet` }),
      rows: rows.map(it => ({ id: it.kind + '/' + it.name, name: it.name, to: id(screen, it), tone: lvl(it), after: marks(it), cells: row(it) })),
    }),
  }));
};
export const nothing = what => u.empty({ title: `No ${what} match.`, act: u.button({ label: 'Clear filters', act: 'clear' }) });
const noHttps = r => !get(r.definition, 'tls') && !entryTls(S.D.overview.entryPoints, get(r.definition, 'entryPoints'));
const address = r => addrOf(r)?.length ? addrOf(r).map(a => html`<div>${protoOf(r) === 'http' && a.host !== '*' ? html`<span class="u-soft">${noHttps(r) ? 'http://' : 'https://'}</span>` : ''}${brief(showAddr(a, protoOf(r)))}${protoOf(r) === 'http' ? '' : html` ${protoTag(r)}`}</div>`) : html`<code>${shown(r)}</code>${protoOf(r) === 'http' ? '' : html` ${protoTag(r)}`}`;
V.routes = () => {
  const routes = all('routers'), on = counting(), top = Math.max(1, ...routes.map(hits));
  return listing({
    key: 'routes', one: 'route', screen: 'route', items: routes, add: adding('new-route', 'Add route'), level: r => ill(r.status.level), range: recording() ? html`${past.ranges()}${past.follow()}` : on ? ranges('fper') : '', notice: countsNote(),
    columns: [{ id: 'name', label: 'Route', sort: true }, { id: 'addr', label: 'Address', sort: true, phone: 'bare' }, { id: 'mw', label: 'Middlewares', sort: true, wide: true }, { id: 'svc', label: 'Service', sort: true, phone: 'sub' }, ...(on ? [{ id: 'err', label: 'Server errors', sort: -1, num: true, wide: true }, { id: 'hits', label: 'Requests', sort: -1, num: true, phone: 'side' }] : [])],
    text: r => `${r.name} ${shown(r)} ${get(r.definition, 'rule') ?? ''} ${svcOf(r)} ${mwOf(r).join(' ')}`,
    value: (r, k) => ({ addr: shown, svc: svcOf, mw: r => mwOf(r).join(), err: shareNow, hits: r => hitsNow(r) ?? -1 })[k](r),
    row: r => {
      const n = on ? hitsNow(r) : 0, bad = on ? shareNow(r) : 0, t = ill(r.status.level);
      return [r.name, address(r), soft(mwOf(r).join(', ')), t ? u.status(t, why(r)) : svcOf(r), ...(on ? [n ? html`<span class="${bad > .01 ? 'u-bad' : 'u-soft'}">${(bad * 100).toFixed(1)}%</span>` : '', n == null ? soft('Not counted') : u.load({ value: n, max: top, text: num(n), tone: t })] : [])];
    },
  });
};

const serverState = (s, u) => { const v = s.serverStatus?.[u]; return !get(get(s.definition, 'loadBalancer'), 'healthCheck') ? ['wait', 'Not checked'] : !v ? ['wait', 'First check pending'] : v === 'UP' ? ['ok', 'Up'] : ['bad', 'Down']; };
const health = s => {
  if (!get(s.definition, 'loadBalancer')) return { level: 'ok', html: soft('Not checked') };
  const l = serversOf(s), states = l.map(x => serverState(s, x)), down = states.filter(x => x[0] === 'bad').length, wait = states.find(x => x[0] === 'wait'), level = down ? down === l.length ? 'bad' : 'warn' : 'ok';
  if (down) return { down, level, html: u.status(level, `${down} of ${l.length} down`) };
  return { down, level, html: !l.length ? soft('No servers') : !wait ? u.status('ok', 'Up') : wait[1] === 'Not checked' && protoOf(s) === 'http' && isAdmin() && !s.readOnly ? html`<span class="u-soft"><a href="#${id('service', s)}">Add health check</a></span>` : soft(wait[1]) };
};
const checks = s => !!get(get(s.definition, 'loadBalancer'), 'healthCheck');
V.services = () => listing({
  key: 'services', one: 'service', screen: 'service', items: all('services').filter(s => s.source !== 'internal'), add: adding('new-service', 'Add service'), level: s => ill(health(s).level),
  columns: [{ id: 'name', label: 'Service', sort: true }, { id: 'servers', label: 'Servers' }, ...(past.ready() ? [{ id: 'month', label: 'Last 30 days', sort: true }] : []), { id: 'health', label: 'Now' }, { id: 'used', label: 'Used by', wide: true }],
  text: s => `${s.name} ${serversOf(s).join(' ')} ${s.usedBy.join(' ')}`, value: s => checks(s) ? parseFloat(past.percent(s.name)) || 0 : 101,
  row: s => [s.name, get(s.definition, 'loadBalancer') ? u.addresses(serversOf(s).map(x => ({ url: x, bad: serverState(s, x)[0] === 'bad' }))) : soft(cap(Object.keys(s.definition)[0] || 'Empty')), ...(past.ready() ? [checks(s) ? html`<div data-h="uptime">${past.lastMonth(s.name)}</div>` : ''] : []), health(s).html, someRoutes(s.usedBy)],
});

const mwSum = it => {
  const d = middlewareForm(it), v = d.v;
  if (d.type === 'yaml') return Object.keys(it.definition)[0] || '';
  return {
    headers: () => [v.stsSeconds && 'HTTPS enforced', v.frameDeny && 'no framing', v.contentTypeNosniff && 'no type guessing', d.extra && 'custom headers'].filter(Boolean).join(', '),
    compress: () => 'Gzip, Brotli and Zstandard', rateLimit: () => `${v.average || 'No limit'} a second${v.burst ? ', bursts of ' + v.burst : ''}`,
    stripPrefix: () => lines(v.prefixes).join(', '), ipAllowList: () => lines(v.sourceRange).join(', '),
    redirectScheme: () => v.permanent ? 'Permanent' : 'Temporary', basicAuth: () => many(lines(v.users).length, 'user'), errors: () => v.status,
  }[d.type]();
};
const KIND_ICON = { headers: 'shield', rateLimit: 'wait', compress: 'fit', stripPrefix: 'route', ipAllowList: 'lock', redirectScheme: 'right', basicAuth: 'keyi', errors: 'bad' };
V.middlewares = () => listing({
  key: 'middlewares', one: 'middleware', screen: 'middleware', items: all('middlewares').filter(m => m.source !== 'internal'), add: adding('new-middleware', 'Add middleware'),
  columns: [{ id: 'name', label: 'Middleware', sort: true }, { id: 'what', label: 'What it does', sort: true }, ...(isAdmin() ? [{ id: 'set', label: 'Settings' }] : []), { id: 'used', label: 'Used by' }],
  text: m => `${m.name} ${mwLabel(m)} ${m.usedBy.join(' ')}`, value: mwLabel,
  row: m => [m.name, u.kind(KIND_ICON[typeOf(m.definition)] || 'code', mwLabel(m)), ...(isAdmin() ? [soft(mwSum(m))] : []), someRoutes(m.usedBy)],
});

const FROM = c => c.source === 'file' ? 'Uploaded certificate' : c.source === 'unknown' ? c.issuer || 'Traefik' : resolver(c.source);
const SOON = 14;
const certTone = c => !c.notAfter ? c.error ? 'bad' : '' : daysTo(c.notAfter) < 0 ? 'bad' : c.error || daysTo(c.notAfter) < SOON ? 'warn' : '';
const expiry = c => {
  if (!c.notAfter) return c.error ? u.status('bad', c.source === 'file' ? "Can't be read" : 'Not issued') : u.status('wait', 'Not issued yet');
  const n = daysTo(c.notAfter);
  return u.left({ value: Math.max(0, n), max: 365, tone: certTone(c), label: n < 0 ? 'Expired' : many(n, 'day'), note: day(c.notAfter) });
};
export const tlsRules = () => { const l = S.D.draft['tls/options'] || []; return l.some(o => o.name === 'default') ? l : [{ name: 'default', kind: 'tls/options', definition: {}, usedBy: [], unset: true }, ...l]; };
V.certificates = () => {
  const l = S.lists.certificates, edit = isAdmin(), q = l.q.trim().toLowerCase(), has = (...t) => t.join(' ').toLowerCase().includes(q);
  const tlsTo = o => edit && !o.readOnly ? 'tls-rules/' + encodeURIComponent(o.name) : '';
  const certs = S.D.certificates.filter(c => (!l.only || certTone(c)) && has(...c.domains, c.id, FROM(c), ...c.usedBy.map(bare))), rules = l.only ? [] : tlsRules().filter(o => has(o.name, tlsName(tlsForm(o.name, o.definition).min), ...o.usedBy.map(bare)));
  l.found = certs.length + rules.length;
  const certTable = u.table({
    id: 'certificates', label: 'Certificates', empty: u.empty({ title: 'No certificates yet' }),
    columns: [{ id: 'covers', label: 'Covers' }, { id: 'from', label: 'Comes from' }, { id: 'expires', label: 'Time left', width: '32%' }, { id: 'used', label: 'Used by', wide: true }, { id: 'act', label: 'Actions', act: true }],
    rows: certs.map(c => ({ id: c.id, tone: certTone(c), after: changed(c.change), under: c.error ? u.status(certTone(c), c.error) : '', cells: [
      c.domains.length ? c.domains.map(d => html`<div>${d}</div>`) : c.id, FROM(c), expiry(c), someRoutes(c.usedBy),
      c.source === 'file' ? edit && !c.readOnly ? u.button({ label: 'Replace', small: true, to: 'replace-certificate/' + encodeURIComponent(c.id), attrs: { 'aria-label': `Replace certificate for ${c.domains[0] || c.id}` } }) : soft('Read-only') : soft(!c.notAfter ? '' : c.error ? 'Renewal failing' : c.source === 'unknown' ? '' : 'Renews itself')] })),
  });
  const ruleTable = u.table({
    id: 'tls-rules', label: 'TLS rules', columns: [{ id: 'name', label: 'Name' }, { id: 'min', label: 'Oldest version allowed' }, { id: 'sni', label: 'Unknown domains' }, { id: 'used', label: 'Used by', wide: true }],
    rows: rules.map(o => { const f = tlsForm(o.name, o.definition); return { id: o.name, to: tlsTo(o), after: changed(o.change), cells: [o.name, tlsName(f.min), f.sni ? 'Refused' : 'Get the default certificate', someRoutes(o.usedBy)] }; }),
  });
  return String(listPage({
    title: 'Certificates', add: adding('upload-certificate', 'Upload certificate', 'upload'),
    search: u.search({ id: 'q', label: 'Search certificates', value: l.q, data: { list: 'certificates' } }), filters: [pick('only', [{ value: 'warn', label: 'Expiring soon', count: S.D.certificates.filter(certTone).length, tone: 'warn' }], l.only)],
    body: !certs.length && !rules.length ? nothing('certificates') : html`${certs.length || !q && !l.only ? certTable : ''}${rules.length ? u.section({ title: 'TLS rules', end: edit && !q ? u.button({ label: 'Add TLS rules', icon: 'plus', small: true, to: 'new-tls-rules' }) : '', body: ruleTable }) : ''}`,
  }));
};

V.changes = () => {
  const { changes: p, lastApplied: last } = S.D, edit = isAdmin(), title = p.length ? `Review ${many(p.length, 'change')}` : 'No pending changes';
  const body = p.map(c => {
    const name = c.certificate ? c.certificate.domains[0] || c.name : c.name, rows = inRows(c);
    return u.changes({ id: c.kind + '/' + c.name, title: `${KINDS[c.kind.split('/')[1]]} ${name}`, note: `${c.action} by ${c.by}`, rows, end: edit ? u.button({ label: 'Discard', act: 'drop', small: true, data: { kind: c.kind, id: c.name }, attrs: { 'aria-label': 'Discard change to ' + name } }) : '',
      notice: c.conflict ? u.note({ tone: 'warn', body: c.conflict }) : rows.length ? '' : soft(edit ? 'Only the layout of the file changes.' : 'Only admins can see what changed.') });
  });
  return String(editPage({ id: 'review', trail: trailTo('notifications'), here: 'Review changes', title, errors: S.applyError ? failed(S.applyError.message, S.applyError.problems) : '',
    body: p.length ? body : html`<p class="u-empty">${title}</p>${u.buttons(last && edit ? html`${u.button({ label: 'Undo last apply', act: 'undo', data: { id: last.id } })}<span class="u-soft">By ${last.by}, ${since(last.at)}</span>` : '', edit ? u.button({ label: 'Versions', to: 'versions' }) : '', u.button({ label: 'Back to overview', to: 'overview' }))}`,
    save: !p.length ? '' : edit ? u.saveBar({ save: `Apply ${many(p.length, 'change')}`, cancel: 'Keep for later' }) : u.buttons(u.button({ label: 'Keep for later', act: 'leave' })) }));
};
V.notifications = () => {
  const items = notices();
  return String(listPage({ title: 'Notifications', body: u.notices({ items }) }));
};

const inherited = d => d.proto === 'http' && d.tls === 'off' ? entryTls(S.D.overview.entryPoints, d.ep) : undefined;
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
const listens = (d, url) => {
  let at; try { at = new URL(url); } catch { return null; }
  const eps = S.D.overview.entryPoints.filter(p => d.ep.includes(p.name)), port = +at.port || (at.protocol === 'https:' ? 443 : 80), ep = S.D.overview.entryPoints.find(p => p.port === port && p.protocol !== 'udp');
  return !d.ep.length || !ep || eps.some(p => p.port === port) ? { https: at.protocol === 'https:' } : { stop: 'ep', text: `This route doesn't listen on ${ep.name}` };
};
export const tryResult = (r, me, d, url) => {
  const no = (stop, text) => ({ stop, body: u.status('bad', text) });
  if (!r) return { body: '' };
  if (r.error) return { stop: 'ep', body: u.status('bad', r.error) };
  const [a, b] = r.matches, mine = r.matches.some(h => h.name === me), at = listens(d, url), https = d.tls !== 'off' || !!inherited(d);
  if (mine && a.name !== me) return { stop: 'match', body: html`${u.status('warn', bare(a.name) + ' answers instead')}<p class="u-soft">Both match, and ${bare(a.name)} has the higher priority (${a.priority}).</p>` };
  if (!mine) {
    if (at?.stop) return no(at.stop, at.text);
    if (at && at.https !== https) return no('tls', https ? 'This route only answers https' : 'HTTPS is off for this route');
    return a ? { stop: 'match', body: html`${u.status('warn', bare(a.name) + ' answers instead')}<p class="u-soft">This route does not match that address.</p>` } : no('match', 'This route does not match that address');
  }
  if (!d.svc) return no('svc', 'No service chosen');
  if (!find(d.proto, 'services', d.svc) && !builtIn(d.svc)) return no('svc', `Service ${d.svc} is missing`);
  return { passed: true, body: html`${u.status('good', d.svc + ' answers')}${b ? html`<p class="u-soft">${bare(b.name)} also matches, but its priority is lower (${b.priority} against ${a.priority}).</p>` : ''}` };
};
const tryMore = d => { const t = tryAs(d); return u.more({ label: 'Request details', open: d.custom == null && d.addr.some(a => a.also.length), body: html`<div class="u-stack"><div class="u-two">${u.text({ id: 'trym', label: 'Method', value: t.method })}${u.text({ id: 'tryip', label: 'Visitor IP', value: t.ip })}</div>${u.area({ id: 'tryh', label: 'Headers, one on each line', rows: 2, mono: true, placeholder: 'X-Name: value', value: t.headers })}</div>` }); };
const PROTO = { http: 'Web (HTTP)', tcp: 'Other (TCP)', udp: 'Other (UDP)' };
const again = { r: '' };
const side = d => html`${d.proto === 'http' ? u.section({ title: 'Test an address', body: html`${u.text({ id: 'try', aria: 'Web address', mode: 'url', value: tryUrl(d), placeholder: 'https://' })}${tryMore(d)}<div class="result" id="tryout" role="status" data-keep></div>` }) : ''}${isAdmin() ? u.more({ label: 'Generated YAML', body: u.block({ id: 'yml', label: 'Generated YAML', body: routeYaml(d) }) }) : ''}`;
const nameAndType = (d, label, protos) => d.isNew ? columns(html`${u.text({ id: 'name', name: 'name', label, value: d.name, placeholder: 'Letters, numbers and dashes', error: d.err.name })}${u.select({ id: 'proto', name: 'proto', label: 'Traffic type', options: from(protos), value: d.proto, data: again })}`, { gap: 4 }) : '';
const dropRow = (id, i, label, off) => u.button({ label, icon: 'x', only: true, kind: 'quiet', act: 'droprow', off, data: { id, i } });
const conditionRow = (d, i, c, j) => {
  const k = `c${i}-${j}`, f = `addr.${i}.also.${j}.`, [label, hint] = CONDITIONS[c.type], n = `condition ${j + 1} of address ${i + 1}`, keyed = isKeyed(c.type), regex = /regex$/.test(label);
  return html`<div class="${keyed ? 'keyed' : ''}" role="group" data-key="${k}" aria-label="${label}, ${n}">${conditionLine(html`${u.select({ id: k + 't', name: f + 'type', aria: `Type, ${n}`, options: conditionsFor(d.proto).map(t => ({ value: t, label: CONDITIONS[t][0] })), value: c.type, data: again })}
 ${u.select({ id: k + 'n', name: f + 'not', aria: `Is or is not, ${n}`, options: from(regex ? { is: 'matches', not: "doesn't match" } : { is: 'is', not: 'is not' }), value: c.not })}
 ${keyed ? u.text({ id: k + 'k', name: f + 'key', aria: `Name, ${n}`, value: c.key, placeholder: c.type.startsWith('Header') ? 'X-Name' : 'name', error: d.err[k + 'k'] }) : ''}${u.text({ id: k + 'v', name: f + 'value', aria: `Value, ${n}`, value: c.value, placeholder: hint, error: d.err[k + 'v'] })}${dropRow('conds-' + i, j, `Remove ${n}`)}`)}</div>`;
};
const addressRow = (d, a, i) => {
  const tcp = d.proto === 'tcp', regex = a.match === 'regex', last = i === d.addr.length - 1, small = { small: true, kind: 'quiet' };
  return html`<div class="address" role="group" data-key="address-${i}" aria-label="Address ${i + 1}">${fields(html`${u.text({ id: 'h' + i, name: `addr.${i}.host`, label: 'Domain', mode: 'url', value: a.host, placeholder: tcp && d.tls === 'off' ? '*' : 'app.example.com or *', error: d.err['h' + i] })}
 ${tcp ? '' : html`${u.select({ id: 'm' + i, name: `addr.${i}.match`, label: 'Paths', options: from(MATCH), value: a.match, data: again })}${a.match === 'all' ? '' : u.text({ id: 'p' + i, name: `addr.${i}.path`, label: regex ? 'Pattern' : 'Path', value: a.path, placeholder: regex ? '^/item/[0-9]+$' : '/shop', error: d.err['p' + i] })}`}${d.addr.length > 1 ? dropRow('addresses', i, `Remove address ${i + 1}`) : ''}`)}
 ${a.also.map((c, j) => conditionRow(d, i, c, j))}${u.buttons(u.button({ id: 'addcond-' + i, label: 'Condition', icon: 'plus', act: 'addrow', data: { id: 'conds-' + i }, ...small }), last ? html`${u.button({ id: 'addaddress', label: 'Address', icon: 'plus', act: 'addrow', data: { id: 'addresses' }, ...small })}${u.button({ id: 'byhand', label: 'Write by hand', act: 'custom', ...small })}${askButton(S.D.assist, d, 'rule', small)}` : '')}</div>`;
};
export const ruleBox = d => d.addr.some(a => a.host || a.path || a.also.length) || askRule(S.D.assist, d) ? u.rule(askRule(S.D.assist, d) || rule(d)) : '';
const ruleAsk = d => askPanel(S.D.assist, d, 'rule', answer);
const addressBox = d => d.custom != null
  ? html`<div${attrs({ inert: reviewing(S.D.assist, d, 'rule') })}>${stack(html`${u.area({ id: 'custom', name: 'custom', aria: 'Rule', mono: true, rows: 3, value: d.custom, error: d.err.custom })}${u.buttons(u.button({ id: 'byhand', label: 'Use fields', small: true, kind: 'quiet', act: 'simple' }), askButton(S.D.assist, d, 'rule', { kind: 'quiet' }))}`, { gap: 3 })}</div>${ruleAsk(d)}`
  : html`<div${attrs({ inert: reviewing(S.D.assist, d, 'rule') })}>${d.addr.map((a, i) => addressRow(d, a, i))}</div>${ruleAsk(d)}<div id="rulep">${ruleBox(d)}</div>`;
const mwNote = (d, m) => builtIn(m) ? elsewhere(m) : mwLabel(find(d.proto, 'middlewares', m));
const answers = d => {
  const s = find(d.proto, 'services', d.svc);
  if (!s) return !d.svc ? '' : builtIn(d.svc) ? soft(elsewhere(d.svc)) : u.status('bad', "This service doesn't exist. Pick another one.");
  return u.pairs(serversOf(s).map(x => { const [t, l] = serverState(s, x); return { label: html`<code>${x}</code>`, note: t === 'wait' ? l : u.status(t, l) }; }));
};
export const routeSteps = (d, result = d.result || {}) => {
  const E = d.err, udp = d.proto === 'udp', svcs = S.D.draft[d.proto + '/services'] || [], mws = (S.D.draft[d.proto + '/middlewares'] || []).map(m => m.name), eps = entryPoints(d);
  const options = [...svcs.map(s => ({ value: s.name, label: s.name, note: serversOf(s)[0] })), ...(d.svc && !svcs.some(s => s.name === d.svc) ? [{ value: d.svc, label: d.svc, note: builtIn(d.svc) ? elsewhere(d.svc) : 'Missing' }] : [])];
  const tls = [...new Set([...S.D.overview.resolvers.map(r => 'r:' + r.name), ...(d.tls.startsWith('r:') ? [d.tls] : []), 'file', 'off'])], off = inherited({ ...d, tls: 'off' }), rules = tlsRules();
  const left = mws.filter(m => !d.mw.includes(m));
  const steps = [
    { id: 'ep', icon: 'door', title: 'Arrives on', body: eps.length ? u.chips({ id: 'ep', name: 'ep', label: 'Entry points', options: eps.map(p => ({ value: p.name, label: p.name, note: p.port ? 'port ' + p.port : '' })), value: d.ep, error: E.ep }) : soft(S.D.overview.connected ? `Traefik has no ${d.proto.toUpperCase()} entry points.` : "Traefik can't be reached, so its entry points aren't listed.") },
    { id: 'match', icon: 'route', title: 'Matches', body: addressBox(d) },
    { id: 'tls', icon: 'lock', title: 'HTTPS', body: html`${u.chips({ id: 'tls', name: 'tls', label: 'HTTPS', one: true, options: tls.map(v => ({ value: v, label: v === 'file' ? 'Uploaded certificate' : v !== 'off' ? resolver(v.slice(2)) : off ? 'From entry point ' + off.name : 'Off' })), value: d.tls, data: again })}${d.tls === 'off' ? '' : html`${u.select({ id: 'opt', name: 'opt', label: 'TLS rules', options: [...rules.map(o => ({ value: o.name, label: `${o.name}: ${tlsName(get(o.definition, 'minVersion'))} or newer` })), ...(rules.some(o => o.name === d.opt) ? [] : [d.opt])], value: d.opt })}`}` },
    { id: 'mw', icon: 'mw', title: 'Goes through', body: html`${d.mw.length ? u.list({ id: 'chain', label: 'Middlewares, in order', items: d.mw.map(m => ({ id: m, label: m, note: mwNote(d, m) })) }) : ''}${left.length ? u.select({ id: 'addmw', aria: 'Add a middleware', options: [{ value: '', label: 'Add a middleware' }, ...left.map(m => ({ value: m, label: `${m} (${mwNote(d, m)})` }))], value: '' }) : d.mw.length ? '' : soft('No middlewares yet.')}` },
    { id: 'svc', icon: 'serv', title: 'Answered by', body: html`${u.select({ id: 'svc', name: 'svc', aria: 'Service', options: [...(d.svc ? [] : [{ value: '', label: 'Choose a service' }]), ...options.map(o => ({ value: o.value, label: o.note === 'Missing' ? o.label + ' (missing)' : o.label }))], value: d.svc, error: E.svc, data: again })}${answers(d)}` },
  ].filter(x => !udp || x.id === 'ep' || x.id === 'svc');
  const at = steps.findIndex(x => x.id === result.stop);
  return stages({ label: 'Path of a request', items: steps.map((x, i) => ({ ...x, stop: x.id === result.stop, passed: !!result.passed || i < at })) });
};
const routeBody = d => ({
  side: side(d), sideLabel: 'Test and YAML', save: 'Save route', remove: 'Delete route',
  body: html`${nameAndType(d, 'Route name', PROTO)}${routeSteps(d)}${u.text({ id: 'prio', name: 'prio', label: 'Priority', number: true, short: true, value: d.prio, placeholder: `Automatic (${rule(d).length})`, error: d.err.prio })}${extraBox(d)}`,
});

const monthPart = s => past.ready() && checks(s) ? u.section({ title: 'Last 30 days', body: html`<div data-h="uptime">${past.beats(s.name)}</div><p class="ends"><span>${past.percent(s.name)} up</span><a href="#uptime/${protoOf(s)}/${encodeURIComponent(s.name)}">See outages</a></p>` }) : '';
const serviceBody = d => {
  const E = d.err, http = d.proto === 'http', known = STRATEGIES[d.strategy] ? STRATEGIES : { ...STRATEGIES, [d.strategy]: d.strategy }, one = d.it && get(get(d.it.definition, 'loadBalancer'), 'healthCheck');
  const servers = () => html`<fieldset class="servers"><legend>Servers</legend><ul>${d.servers.map((s, i) => { const [t, l] = one && s.url ? serverState(d.it, s.url) : []; return html`<li data-key="server-${i}">${u.text({ id: 'u' + i, name: `servers.${i}.url`, aria: `Server ${i + 1}`, mono: true, value: s.url, placeholder: http ? 'http://10.0.0.5:8080' : '10.0.0.5:5432', error: E['u' + i] })}${t && t !== 'wait' ? u.status(t, l) : ''}${dropRow('servers', i, `Remove server ${i + 1}`, d.servers.length < 2 ? 'At least one is needed' : false)}</li>`; })}</ul>${u.buttons(u.button({ id: 'addserver', label: 'Add server', icon: 'plus', small: true, kind: 'quiet', act: 'addrow', data: { id: 'servers' } }))}</fieldset>`;
  return {
    save: 'Save service', remove: 'Delete service', sideLabel: 'About this service',
    side: d.isNew ? '' : html`${d.it ? monthPart(d.it) : ''}${u.section({ title: 'Used by', body: routeRows(d.it?.usedBy || []) })}`,
    body: html`${nameAndType(d, 'Service name', PROTO)}${d.yaml != null ? yamlBox(d, { id: 'yaml', name: 'yaml', label: 'Service settings', value: d.yaml, error: E.yaml }) : html`${servers()}
 ${http ? html`${u.text({ id: 'sc', name: 'check', label: 'Health check path', value: d.check, placeholder: '/healthz', error: E.sc, hint: d.check ? '' : 'Needed for uptime and for alerts when a server goes down.' })}${d.servers.length > 1 || d.sticky ? html`${u.select({ id: 'ss', name: 'strategy', label: 'Share requests by', options: from(known), value: d.strategy })}${u.toggle({ id: 'sk', name: 'sticky', label: 'Keep each visitor on the same server', on: d.sticky })}` : ''}` : ''}
 ${extraBox(d)}${d.isNew ? u.buttons(u.button({ label: 'Write by hand', act: 'asyaml', small: true, kind: 'quiet' })) : ''}`}`,
  };
};
const pageBody = d => d.html == null ? waiting() : html`<div class="page"><div>${u.code({ id: 'html', name: 'html', lang: 'html', lines: 17, label: 'Page HTML', value: d.html, error: d.err.html })}<p class="u-hint"><code>{{status}}</code> and <code>{{message}}</code> become the error's code and name.</p></div><div class="u-field"><b>Preview</b><div id="shown" data-keep></div></div></div>`;
const middlewareField = (d, [k, label, t]) => {
  const o = { id: 'v-' + k, name: 'v.' + k, label, value: d.v[k], error: d.err['v-' + k] };
  return t === 'bool' ? u.toggle({ ...o, on: d.v[k], value: null }) : t === 'list' ? u.area({ ...o, mono: true, hint: k === 'users' ? 'New passwords are stored scrambled.' : '' }) : t === 'codes' ? u.text({ ...o, placeholder: '404, 500-599' }) : u.text({ ...o, number: true, short: true });
};
const middlewareBody = d => {
  const T = TYPES[d.type], code = d.type === 'yaml', page = d.type === 'errors';
  return {
    save: 'Save middleware', remove: 'Delete middleware', under: d.isNew ? '' : mwLabel(d.it), sideLabel: 'About this middleware', wide: page,
    end: d.proto === 'http' ? u.button({ id: 'code', label: code ? 'Form' : 'Code', icon: code ? 'gear' : 'code', small: true, act: 'codemode' }) : '',
    side: d.isNew ? '' : u.section({ title: 'Used by', body: routeRows(d.it?.usedBy || []) }),
    body: html`${nameAndType(d, 'Middleware name', { http: PROTO.http, tcp: PROTO.tcp })}${d.isNew && d.proto === 'http' && !code ? u.kinds({ id: 'type', name: 'type', label: 'What it does', options: Object.entries(TYPES).map(([value, v]) => ({ value, label: v[0], icon: KIND_ICON[value] })), value: d.type, data: again }) : ''}
 ${T ? html`${T[1].length ? T[1].map(f => middlewareField(d, f)) : soft('Nothing to set up.')}${extraBox(d)}${page ? pageBody(d) : ''}` : yamlBox(d, { id: 'yaml', name: 'yaml', label: 'Middleware settings', value: d.yaml || '', error: d.err.yaml })}`,
  };
};
const certBody = d => ({ save: 'Save certificate', remove: d.id ? 'Delete certificate' : '', body: html`${u.file({ id: 'cc', label: 'Certificate file', placeholder: '.pem, .crt, .cer', accept: '.pem,.crt,.cer', error: d.err.cc })}${u.file({ id: 'ck', label: 'Private key file', placeholder: '.pem, .key', accept: '.pem,.key', error: d.err.ck })}` });
const tlsBody = d => ({ save: 'Save TLS rules', remove: d.isNew || d.unset || d.id === 'default' ? '' : 'Delete TLS rules', body: html`${d.isNew ? u.text({ id: 'name', name: 'name', label: 'Name', value: d.name, placeholder: 'Letters, numbers and dashes', error: d.err.name }) : ''}${u.chips({ id: 'om', name: 'min', label: 'Oldest version allowed', bare: false, one: true, options: from({ ...(/1[01]$/.test(d.min) ? { [d.min]: tlsName(d.min) } : {}), VersionTLS12: 'TLS 1.2', VersionTLS13: 'TLS 1.3' }), value: d.min, data: again })}${u.toggle({ id: 'os', name: 'sni', label: 'Refuse visitors asking for an unknown domain', on: d.sni })}${extraBox(d)}` });
const ROLES = [{ value: 'viewer', label: 'Viewer', note: 'can only look' }, { value: 'admin', label: 'Admin', note: 'can do everything' }];
const from = o => Object.entries(o).map(([value, label]) => ({ value, label }));
const personBody = d => ({ save: 'Add person', body: html`${u.text({ id: 'name', name: 'name', label: 'Name', value: d.name, error: d.err.name })}${u.text({ id: 'email', name: 'email', label: 'Email', type: 'email', value: d.email, error: d.err.email })}${u.chips({ id: 'role', name: 'role', label: 'Role', bare: false, one: true, options: ROLES, value: d.role, data: again })}` });

const FORMATS = { discord: 'Discord', ntfy: 'ntfy', json: 'Other (JSON)' };
const HOOK_URL = { discord: ['Webhook URL', 'https://discord.com/api/webhooks/…'], ntfy: ['Topic address', 'https://ntfy.sh/your-topic'], json: ['Webhook URL', 'https://example.com/hook'] };
const hookBody = d => ({ save: 'Add webhook', body: html`${u.chips({ id: 'format', name: 'format', label: 'Type', bare: false, one: true, options: from(FORMATS), value: d.format, data: again })}${u.text({ id: 'url', name: 'url', label: HOOK_URL[d.format][0], type: 'url', value: d.url, placeholder: HOOK_URL[d.format][1] })}${d.format === 'discord' ? '' : u.secret({ id: 'token', name: 'token', label: 'Access token', optional: true, value: d.token })}${u.text({ id: 'name', name: 'name', label: 'Name', optional: true, value: d.name })}` });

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
  return {
    save: 'Save policy', remove: 'Delete policy', sideLabel: 'Check', side: u.section({ title: 'Right now', body: html`<div id="breaks" role="status" data-keep></div>` }),
    body: html`${u.text({ id: 'name', name: 'name', label: 'Name', value: d.name, error: E.name })}
 ${u.chips({ id: 'all', name: 'all', label: 'Applies to', bare: false, one: true, options: [{ value: '1', label: 'Every route' }, { value: '', label: 'Only chosen routes' }], value: d.all, data: again })}
 ${u.combo({ id: 'routes', name: 'routes', label: d.all ? 'Except' : 'Routes', many: true, options: [...routes, ...lost], value: on, placeholder: 'Add a route', none: 'No route matches', error: E.routes })}
 ${u.combo({ id: 'mw', name: 'mw', label: 'Each route needs one of', many: true, options: [...known].sort(([a], [b]) => a < b ? -1 : 1).map(([value, note]) => ({ value, label: value, note })), value: d.mw, placeholder: 'Add a middleware', none: 'No middleware matches', error: E.mw })}
 ${u.toggle({ id: 'local', name: 'local', label: 'Or local addresses only', on: d.local })}`,
  };
};
V.policies = () => {
  if (!isAdmin()) return adminOnly('policies', 'see this');
  const { on, rules } = S.D.policies, live = all('routers', S.D.live), names = p => p.routes.map(k => k.split('/').slice(1).join('/')).join(', ');
  const rows = rules.map(p => {
    const l = live.filter(r => r.breaks?.some(b => b.policy === p.id));
    return { id: p.id, name: p.name, to: 'policy/' + encodeURIComponent(p.id), tone: on && l.length ? 'warn' : '', cells: [p.name, p.all ? 'Every route' + (p.routes.length ? ` except ${p.routes.length}` : '') : names(p), needs(p).join(', '),
      !on ? soft('Off') : !S.D.overview.connected ? soft('Not checked') : l.length ? u.status('warn', many(l.length, 'route breaks it', 'routes break it')) : u.status('ok', 'Followed')] };
  });
  return inSettings('policies', !rules.length ? u.empty({ title: 'No policies yet', body: 'A policy says what routes must have, such as a sign-in middleware.' }) : html`${u.toggle({ id: 'polon', label: 'Use policies', on })}
 ${u.table({ id: 'policies', label: 'Route policies', columns: [{ id: 'name', label: 'Policy' }, { id: 'to', label: 'Applies to' }, { id: 'needs', label: 'Needs one of' }, { id: 'now', label: 'Now' }], rows })}
 <p class="u-soft">Edits that break a policy are refused here. Changes made to the files by hand show a warning.</p>`, { to: 'new-policy', label: 'Add policy' });
};

const readOnly = it => html`<div class="u-stack">${it.readOnly ? u.note({ body: it.readOnly }) : ''}${factList(facts(it.kind, it.definition, addrOf(it), resolver, isAdmin(), S.D.overview.entryPoints))}${isAdmin() ? u.more({ label: 'Show as YAML', body: u.block({ id: 'asyml', label: 'YAML', body: it.yaml }) }) : ''}</div>`;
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
  { re: /^tls-rules\/(.+)$/, list: 'certificates', kind: 'options', admin: 1, make: n => { const o = tlsRules().find(o => o.name === n && !o.readOnly); return o && { ...tlsForm(n, o.definition), unset: o.unset }; }, title: d => `${d.id} TLS rules`, body: tlsBody },
  { re: /^new-policy$/, list: 'policies', kind: 'policy', admin: 1, make: () => ({ isNew: true, name: '', all: '1', except: [], chosen: [], mw: [], local: false, err: {} }), title: () => 'Add policy', body: policyBody },
  { re: /^policy\/(.+)$/, list: 'policies', kind: 'policy', admin: 1, make: i => { const p = S.D.policies.rules.find(p => p.id === i); return p && { id: i, name: p.name, all: p.all ? '1' : '', except: p.all ? p.routes : [], chosen: p.all ? [] : p.routes, mw: p.middlewares, local: p.local, err: {} }; }, title: d => S.D.policies.rules.find(p => p.id === d.id)?.name || 'Edit policy', body: policyBody },
  { re: /^new-webhook$/, list: 'alerts', admin: 1, make: () => ({ isNew: true, name: '', format: 'discord', url: '', token: '', err: {} }), title: () => 'Add webhook', body: hookBody },
  { re: /^new-person$/, list: 'access', admin: 1, make: () => ({ isNew: true, name: '', email: '', role: 'viewer', err: {} }), title: () => 'Add person', body: personBody },
];
export const screenOf = v => { for (const c of SCREENS) { const m = (v || '').match(c.re); if (m) return { ...c, args: m.slice(1).map(x => { try { return decodeURIComponent(x); } catch { return x; } }) }; } return null; };
export const form = () => S.forms[S.view];
const versionsTab = (screen, proto, name) => isAdmin() && find(proto, Object.keys(SCREEN).find(k => SCREEN[k] === screen), name)?.source === 'file' ? [{ to: `versions/${screen}/${proto}/${encodeURIComponent(name)}`, label: 'Versions' }] : [];
const routeTabs = (proto, name, on) => {
  const n = encodeURIComponent(name), items = [{ to: `route/${proto}/${n}`, label: 'Settings' }, ...(past.ready() && proto === 'http' ? [{ to: `history/http/${n}`, label: 'History' }] : []), ...(isAdmin() && proto === 'http' ? [{ to: 'visitors/' + n, label: "Who's requesting" }] : []), ...versionsTab('route', proto, name)];
  return items.length > 1 ? { label: 'Route ' + name, on, items } : null;
};
const serviceTabs = (proto, name, on) => {
  const n = encodeURIComponent(name), items = [{ to: `service/${proto}/${n}`, label: 'Settings' }, ...(past.ready() ? [{ to: `uptime/${proto}/${n}`, label: 'Uptime' }] : []), ...versionsTab('service', proto, name)];
  return items.length > 1 ? { label: 'Service ' + name, on, items } : null;
};
const middlewareTabs = (proto, name, on) => {
  const items = [{ to: `middleware/${proto}/${encodeURIComponent(name)}`, label: 'Settings' }, ...versionsTab('middleware', proto, name)];
  return items.length > 1 ? { label: 'Middleware ' + name, on, items } : null;
};
export const itemTabs = { route: routeTabs, service: serviceTabs, middleware: middlewareTabs };
export const pastOf = v => { const m = (v || '').match(/^(history|uptime)\/(\w+)\/(.+)$/); if (!m) return null; try { return { tab: m[1], proto: m[2], name: decodeURIComponent(m[3]) }; } catch { return null; } };
export const pastPage = ({ tab, proto, name }) => {
  const route = tab === 'history', list = route ? 'routes' : 'services', it = find(proto, route ? 'routers' : 'services', name);
  const show = (here, body, tabs) => String(listPage({ trail: trailTo(list), here, title: here, tabs, body }));
  if (!it) return show('Not found', soft('It may have been deleted or renamed.'));
  const body = !past.ready() ? u.empty({ title: 'Prometheus is not recording.', act: isAdmin() ? u.button({ label: 'History settings', to: 'history' }) : '' })
    : route ? past.routeHistory(it.name, svcOf(it)) : past.uptimeTab(it.name, { checks: checks(it), to: isAdmin() && !it.readOnly && proto === 'http' ? id('service', it) : '' });
  return show(bare(it.name), body, (route ? routeTabs : serviceTabs)(proto, it.name, S.view));
};
export const screen = c => {
  const trail = trailTo(...(['access', 'alerts', 'policies'].includes(c.list) ? ['preferences', c.list] : [c.list])), tabsOf = c.args.length > 1 && { routers: routeTabs, services: serviceTabs, middlewares: middlewareTabs }[c.kind];
  const show = (here, x) => String(editPage({ id: 'form', trail, here, title: here, tabs: tabsOf ? tabsOf(c.args[0], c.args[1], S.view) : null, ...x }));
  const plain = (here, body, side = '', sideLabel) => show(here, { body, side, sideLabel });
  const allowed = !(c.admin && !isAdmin()), d = allowed && (S.forms[S.view] ||= c.make(...c.args)), route = c.kind === 'routers';
  if (!d) { delete S.forms[S.view]; return show('Not found', { tabs: null, body: soft(allowed ? 'It may have been deleted or renamed.' : 'Your role does not allow this.') }); }
  if (d.loading) { delete S.forms[S.view]; return plain(bare(d.loading.name), waiting()); }
  const broken = route && d.it ? breaksNote(find(protoOf(d.it), 'routers', d.it.name)) : '';
  if (d.readOnly) { delete S.forms[S.view]; return plain(bare(d.it.name), html`${broken}${readOnly(d.it)}`, route && protoOf(d.it) === 'http' ? side(asRoute(d.it)) : c.kind === 'services' ? monthPart(d.it) : '', route ? 'Test and YAML' : 'About this service'); }
  const { body, side: aside, sideLabel, save, remove, end, under, wide } = c.body(d), own = route && d.id && d.id === S.D.overview.self;
  return show(bare(c.title(d)), {
    body, side: aside, sideLabel, end, under, wide, save: u.saveBar({ save, remove: d.isNew ? '' : remove, sure: 'Confirm' }),
    errors: html`${errors(d)}${own && !d.err.all ? u.note({ tone: 'warn', title: 'This route serves this page.', body: 'If you lose access, the change is undone after 60 seconds.' }) : ''}${broken}`,
  });
};
export const asRoute = it => { const d = routeForm(it); return { ...d, svc: svcOf(it), mw: mwOf(it), id: it.name }; };

export const soft = t => html`<span class="u-soft">${t}</span>`;
export const waiting = () => u.loading({ rows: 3 });
const since = t => {
  const m = Math.round((Date.now() - new Date(t)) / 6e4), f = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' });
  return m < 1 ? 'just now' : m < 60 ? f.format(-m, 'minute') : m < 1440 ? f.format(-Math.round(m / 60), 'hour') : f.format(-Math.round(m / 1440), 'day');
};
const first = s => s && cap(s);
const onOff = v => v == null ? '' : v ? 'On' : 'Off';
const settingsGroups = () => {
  const x = S.index, n = (l, ...w) => l ? many(l.length, ...w) : '', admin = isAdmin();
  return [
    { title: 'Sign-in', icon: 'lock', items: [...(admin ? [['access', n(x.people, 'person', 'people')]] : []), ['passkeys', n(x.passkeys?.passkeys, 'passkey')], ['phones', n(x.phones, 'phone')], ['sessions', x.sessions ? x.sessions.sessions.length + ' signed in' : ''], ...(admin ? [['sign-in-rules', x.failed ? x.failed.reduce((a, f) => a + f.n, 0) + ' failed sign-ins' : '']] : [])] },
    ...(admin ? [{ title: 'Traefik', icon: 'route', items: [['policies', S.D.policies.on ? many(S.D.policies.rules.length, 'policy', 'policies') : 'Off'], ['plugins', x.plugins ? x.plugins.filter(p => p.on).length + ' on' : ''], ['request-counts', S.D.counts.state === 'broken' ? "Can't be read" : onOff(counting())], ['versions', x.versions ? x.versions.on ? many(x.versions.count, 'version') : 'Off' : ''], ['restart', S.D.overview.connected ? 'Running' : "Can't be reached"]] }] : []),
    { title: 'Manager', icon: 'gear', items: [['display', S.prefs.zoom + '%'], ...(admin ? [['alerts', n(x.hooks, 'webhook')], ['history', past.missing() ? 'Off' : past.historyValue()], ['assist', onOff(x.assist?.on)], ...(S.D.canUpdate ? [['updates', x.updates?.items ? many(x.updates.items.filter(u => u.state === 'available').length, 'update') : '']] : [])] : [])] },
  ].map(g => ({ ...g, items: g.items.map(([to, value]) => ({ to, label: PAGE[to], value })) }));
};
export const settingsList = () => settingsGroups().flatMap(g => g.items.map(x => ({ ...x, group: g.title + ' settings' })));
V.preferences = () => String(indexPage({ title: 'Settings', groups: settingsGroups() }));
export const inSettings = (cur, body, add, extra) => String(settingPage({ trail: trailTo('preferences'), title: PAGE[cur], body, add: isAdmin() || cur === 'phones' || cur === 'passkeys' ? add : null, ...extra }));
V.display = () => inSettings('display', html`${u.segments({ id: 'zoom', label: 'Zoom', bare: false, options: ['80', '90', '100', '115', '130'].map(value => ({ value, label: value + '%' })), value: S.prefs.zoom })}
 <div>${u.toggle({ id: 'contrast', label: 'Stronger contrast', on: S.prefs.contrast })}${u.toggle({ id: 'motion', label: 'Less motion', on: S.prefs.motion })}</div>
 <p class="u-soft">Traefik Manager ${S.D.version}. <a href="${S.D.source}" target="_blank" rel="noopener">Source code</a>, AGPL-3.0</p>`);
const seenAt = t => !t ? 'Never' : Date.now() - new Date(t) < 3e5 ? 'Active now' : first(since(t));
const SHORT = { viewer: 'Viewer', admin: 'Admin' };
const minutes = n => n % 60 ? many(n, 'minute') : many(n / 60, 'hour');
export const adminOnly = (cur, what) => inSettings(cur, soft(`Only admins can ${what}.`));
const remove = (act, id, what) => u.button({ label: 'Remove', sure: 'Confirm', act, small: true, data: { id }, attrs: { 'aria-label': `Remove ${what}` } });
const ACTIONS = { id: 'act', label: 'Actions', act: true };
V.access = () => {
  if (!isAdmin()) return adminOnly('access', 'see this');
  const P = S.people, l = S.link;
  const rows = () => P.map(p => { const me = p.id === S.D.me.id; return { id: p.id, name: p.name, cells: [
    html`${p.name}${me ? html` <span class="u-soft u-light">(you)</span>` : ''}<div class="u-hint">${p.email}</div>`,
    me ? SHORT[p.role] : u.select({ id: 'role-' + p.id, label: `Role for ${p.name}`, bare: true, short: true, options: from(SHORT), value: p.role, data: { role: p.id } }),
    p.ready ? 'Password and TOTP' + (p.passkeys ? `, ${many(p.passkeys, 'passkey')}` : '') : soft('Not set up yet'), seenAt(p.lastActive),
    u.buttons(u.button({ label: 'New link', act: 'reset', small: true, data: { id: p.id }, attrs: { 'aria-label': `New setup link for ${p.name}` } }), me ? '' : remove('delperson', p.id, p.name))] }; });
  return inSettings('access', !P ? waiting() : html`${l ? html`<div id="link" tabindex="-1">${u.note({ tone: 'key', title: `Setup link for ${l.name}`, body: html`<p>Send it to them privately. It works once, for 3 days.</p>${u.text({ id: 'linkv', aria: `Setup link for ${l.name}`, value: l.url, fixed: true, mono: true, copy: true })}` })}</div>` : ''}
 ${u.table({ id: 'people', label: 'People', columns: [{ id: 'name', label: 'Name' }, { id: 'role', label: 'Role' }, { id: 'with', label: 'Signs in with' }, { id: 'seen', label: 'Last active' }, ACTIONS], rows: rows() })}`, { to: 'new-person', label: 'Add person' });
};
const pickRule = (k, label, list, v, bare) => u.select({ id: 'rule-' + k, label, bare, options: from(v in list ? list : { ...list, [v]: v }), value: v, data: { rule: k } });
const checkRule = (k, label, on) => u.toggle({ id: 'rule-' + k, label, on, data: { rule: k } });
const HIDDEN = {
  untrusted: "The manager doesn't trust the proxy in front of it. Set <code>TRUSTED_PROXIES</code> to that proxy's network.",
  proxy: "Traefik doesn't trust the proxy in front of it. Add that proxy to <code>forwardedHeaders.trustedIPs</code> on the entry point.",
  docker: "This looks like Docker's own address.",
};
const addressNote = a => a.problem ? u.note({ tone: 'warn', title: `Visitors may all look like ${a.yours}, so they share one limit.`, body: raw(HIDDEN[a.problem]) }) : html`<p class="u-soft">Your address here is <span class="u-mono u-any">${a.yours}</span>.</p>`;
const MISSED = { password: 'Wrong password', code: 'Right password, wrong code', passkey: 'Passkey refused', pairing: 'Wrong phone code', account: 'No account for this email', blocked: 'Made to wait' };
V['sign-in-rules'] = () => {
  if (!isAdmin()) return adminOnly('sign-in-rules', 'see this');
  const l = S.failed, C = S.settings;
  if (!l || !C) return inSettings('sign-in-rules', waiting());
  const who = x => x.several ? soft('Several') : x.name ? html`${x.name}${x.known ? '' : html` <span class="u-hint">(no such person)</span>`}` : soft('Not given');
  const { rows, page } = u.slice(l, { page: S.lists.failed.page, size: 50 });
  return inSettings('sign-in-rules', html`${columns(html`${u.select({ id: 'idle', label: 'Sign out after no activity for', options: [...new Set([15, 30, 240, C.idleMinutes])].sort((a, b) => a - b).map(n => ({ value: n, label: minutes(n) })), value: C.idleMinutes })}
 ${pickRule('tries', 'Wrong tries before a wait', { 3: 3, 5: 5, 10: 10 }, C.signIn.tries)}${pickRule('waitMinutes', 'Length of the wait', { 5: '5 minutes', 15: '15 minutes', 60: '1 hour' }, C.signIn.waitMinutes)}${pickRule('alertAfter', 'Send an alert after', { 0: 'Never', 10: '10 in 15 minutes', 20: '20 in 15 minutes', 50: '50 in 15 minutes' }, C.signIn.alertAfter)}`, { min: 's', gap: 4 })}
 <div>${checkRule('remember', 'Give browsers that signed in before their own tries', C.signIn.remember)}${checkRule('limitPerson', 'After 50 wrong passwords for one person, make new browsers wait', C.signIn.limitPerson)}</div>${addressNote(C.address)}
 ${u.section({ title: 'Failed sign-ins', end: html`${pickRule('keepDays', 'Keep the list for', { 0: 'Keep nothing', 7: 'Keep for 7 days', 30: 'Keep for 30 days', 90: 'Keep for 90 days' }, C.signIn.keepDays, true)}${l.length ? u.button({ label: 'Clear list', sure: 'Confirm', act: 'clearfailed' }) : ''}`, body: u.table({
    id: 'failed', label: 'Failed sign-ins', of: 'entry', page: page.pages > 1 ? page : null, empty: u.empty({ title: C.signIn.keepDays ? 'No failed sign-ins.' : 'The list is off.' }),
    columns: [{ id: 'who', label: 'Address' }, { id: 'name', label: 'Username' }, { id: 'why', label: 'What happened' }, { id: 'when', label: 'When' }, { id: 'n', label: 'Times' }],
    rows: rows.map((x, i) => ({ id: `${x.address}-${x.why}-${x.name || i}`, cells: [html`<span class="u-mono u-light">${x.address}</span>`, who(x), x.why === 'code' ? u.status('warn', MISSED.code) : MISSED[x.why] || x.why, html`<time datetime="${x.last}" title="${new Date(x.last).toLocaleString()}">${first(since(x.last))}</time>`, num(x.n)] })),
  }) })}`);
};
V.sessions = () => {
  const l = S.sessions;
  if (!l) return inSettings('sessions', waiting());
  const phones = many(l.phones, 'phone'), secret = (id, label, autocomplete, hint) => u.secret({ id, label, hint, attrs: { autocomplete } });
  return inSettings('sessions', html`${u.table({
    id: 'sessions', label: 'Signed in', columns: [{ id: 'app', label: 'Browser' }, { id: 'at', label: 'Address' }, { id: 'made', label: 'Signed in' }, { id: 'seen', label: 'Last used' }, ACTIONS],
    rows: l.sessions.map(x => { const app = x.agent ? appOf(x.agent) : 'Unknown browser'; return { id: x.id, cells: [html`${app}${x.current ? html` <span class="u-soft u-light">(this one)</span>` : ''}`, x.address ? html`<span class="u-mono">${x.address}</span>` : soft('Not recorded'), first(since(x.created)), x.current ? 'Just now' : first(since(x.seen)),
      x.current ? '' : u.button({ label: 'Sign out', sure: 'Confirm', act: 'endsession', small: true, data: { id: x.id }, attrs: { 'aria-label': `Sign out ${app}, ${x.address}` } })] }; }),
  })}${columns(html`${l.password ? u.section({ title: 'Change password', body: u.form({ id: 'passf', body: html`<div id="passerr" class="u-slot" data-keep></div>${secret('pold', 'Current password', 'current-password')}${secret('pnew', 'New password', 'new-password', 'At least 12 characters. Signs out your other browsers.')}${l.phones ? u.toggle({ id: 'passphones', label: `Remove my ${phones} too` }) : ''}${u.buttons(u.button({ label: 'Change password', type: 'submit' }))}` }) }) : ''}
 ${u.section({ title: 'Sign out everywhere', body: html`<div>${u.toggle({ id: 'endhere', label: 'This browser too' })}${l.phones ? u.toggle({ id: 'endphones', label: `Remove my ${phones} too` }) : ''}</div>${u.buttons(u.button({ label: 'Sign out everywhere', sure: 'Confirm', act: 'endall' }))}` })}`, { min: 'l', gap: 7 })}`);
};
const lastSent = h => !h.sent ? soft('Nothing sent yet') : h.error ? html`${u.status('bad', 'Failed ' + since(h.sent))}<div class="u-hint u-any">${h.error}</div>` : u.status('ok', 'Sent ' + since(h.sent));
V.alerts = () => {
  if (!isAdmin()) return adminOnly('alerts', 'see this');
  const l = S.hooks;
  return inSettings('alerts', html`<p class="u-soft">Sent when a certificate is about to expire or fails to renew, a route or server goes down, or Traefik can't be reached, and again when it's fixed.</p>${!l ? waiting() : u.table({
    id: 'hooks', label: 'Webhooks', empty: u.empty({ title: 'No webhooks yet.' }), columns: [{ id: 'name', label: 'Name' }, { id: 'type', label: 'Type' }, { id: 'at', label: 'Address' }, { id: 'last', label: 'Last message' }, ACTIONS],
    rows: l.map(h => ({ id: h.id, cells: [h.name, FORMATS[h.format], html`<span class="u-mono">${h.address}</span>`, html`<div>${lastSent(h)}</div>`, u.buttons(u.button({ label: 'Send test', act: 'testhook', small: true, data: { id: h.id }, attrs: { 'aria-label': `Send a test to ${h.name}` } }), remove('delhook', h.id, h.name))] })),
  })}`, { to: 'new-webhook', label: 'Add webhook' });
};
V.phones = () => {
  const l = S.phones, p = S.pair;
  return inSettings('phones', html`${p ? html`<div id="pair" tabindex="-1">${u.note({ tone: 'key', body: html`<div class="pair">${u.qr({ src: p.qr, label: 'QR code that signs in the app' })}<div><p>In the Traefik Manager app, choose <b>Scan a QR code</b>. The code works once, for 5 minutes.</p>${u.buttons(u.button({ label: 'Done', act: 'donephone' }), u.button({ label: 'Open in the app on this phone', href: p.link, kind: 'quiet' }))}</div></div>` })}</div>` : ''}${!l ? waiting() : u.table({
    id: 'phones', label: 'Phones', empty: u.empty({ title: 'No phones yet.' }), columns: [{ id: 'name', label: 'Name' }, { id: 'who', label: 'Person' }, { id: 'seen', label: 'Last used' }, ACTIONS],
    rows: l.map(x => ({ id: x.id, cells: [x.name, x.person, first(since(x.seen)), remove('delphone', x.id, x.name)] })),
  })}`, { act: 'addphone', label: 'Add phone' });
};
V.passkeys = () => {
  const l = S.passkeys, can = l?.available && window.PublicKeyCredential;
  return inSettings('passkeys', !l ? waiting() : html`${can ? '' : u.note({ tone: 'off', body: l.available ? "This browser can't use passkeys here." : 'Passkeys need the panel to be on https with a domain name.' })}${l.passkeys.length || can ? u.table({
    id: 'passkeys', label: 'Passkeys', empty: u.empty({ title: 'No passkeys yet.' }), columns: [{ id: 'name', label: 'Saved in' }, { id: 'made', label: 'Added' }, { id: 'seen', label: 'Last used' }, ACTIONS],
    rows: l.passkeys.map(x => ({ id: x.id, cells: [x.name, day(x.created), x.used ? first(since(x.used)) : 'Never', remove('delpasskey', x.id, `${x.name}, added ${day(x.created)}`)] })),
  }) : ''}`, can ? { act: 'addpasskey', label: 'Add passkey' } : null);
};
export const pluginId = v => v?.match(/^plugin\/([a-z0-9-]+)$/)?.[1];
V.plugins = () => {
  if (!isAdmin()) return adminOnly('plugins', 'see this');
  const l = S.plugins;
  return inSettings('plugins', !l ? waiting() : html`${u.table({
    id: 'plugins', label: 'Plugins', empty: u.empty({ title: 'No plugins yet.' }), columns: [{ id: 'name', label: 'Name' }, { id: 'type', label: 'Type' }, { id: 'v', label: 'Version' }, { id: 'now', label: 'Status' }],
    rows: l.map(p => ({ id: p.id, to: 'plugin/' + p.id, cells: [p.name, p.type === 'sign-in' ? 'Sign-in' : '', p.version, !p.reachable ? u.status('bad', 'Not reachable') : p.on ? u.status('ok', 'On') : u.status('off', 'Off')] })),
  })}<p class="u-soft">Add plugins in your compose file.</p>`);
};
const pluginField = (f, o) => u[f.kind === 'secret' ? 'secret' : 'text']({ id: 'pf-' + f.key, label: f.label, type: f.kind === 'url' ? 'url' : 'text', saved: f.saved, required: f.required, value: o.settings[f.key], data: { pf: f.key } });
export const pluginPage = id => {
  const d = S.plugin?.plugin.id === id ? S.plugin : null, name = d ? d.plugin.name : id;
  const page = x => String(editPage({ id: 'plugf', trail: trailTo('preferences', 'plugins'), title: name, ...x }));
  if (!isAdmin()) return page({ body: soft('Only admins can see this.') });
  if (!d) return page({ body: waiting() });
  const o = S.pform ||= { on: d.plugin.on, settings: Object.fromEntries(d.fields.map(f => [f.key, f.value])) };
  return page({
    body: html`<div id="perr" class="u-slot"></div>${d.plugin.reachable ? '' : u.note({ tone: 'warn', body: 'The plugin is not reachable, so it can only be turned off.' })}${u.toggle({ id: 'pon', label: 'Turn on', on: o.on })}${d.fields.map(f => pluginField(f, o))}
 ${d.plugin.reachable ? html`<div class="u-field"><b>Redirect address to give your provider</b>${u.copyRow({ id: 'pback', value: d.callback })}</div>` : ''}`, save: u.saveBar({ save: 'Save plugin', to: 'plugins' }),
  });
};
const AI = { anthropic: 'Anthropic', gemini: 'Google Gemini', openai: 'Other (OpenAI compatible)' };
export const AI_MODEL = { anthropic: 'claude-opus-5-6', gemini: 'gemini-helium', openai: '' };
const AI_MODELS = { anthropic: ['claude-opus-5-6', 'claude-sonnet-5-6', 'claude-haiku-5-5'], gemini: ['gemini-helium', 'gemini-4-hydrogen', 'gemini-4-neon', 'gemini-4-carbon'], openai: [] };
V.assist = () => {
  if (!isAdmin()) return adminOnly('assist', 'see this');
  const was = S.assist, page = body => inSettings('assist', html`<p class="u-soft">Explains warnings in Traefik's log, and suggests changes to rules and YAML. You choose what to merge.</p>${body}`);
  if (!was) return page(waiting());
  const o = S.aform ||= { on: was.on, provider: was.provider, address: was.address, model: was.model || AI_MODEL[was.provider], key: '', places: was.places }, other = o.provider === 'openai';
  const model = { id: 'amodel', label: 'Model', value: o.model, data: { af: 'model' } };
  return page(u.form({ id: 'assistf', body: html`<div id="aerr" class="u-slot"></div>${u.toggle({ id: 'aon', label: 'Turn on', on: o.on, data: { af: 'on' } })}
 ${u.select({ id: 'aprov', label: 'Provider', options: from(AI), value: o.provider, data: { af: 'provider' } })}
 ${other ? u.text({ id: 'aaddr', label: 'Address', type: 'url', value: o.address, placeholder: 'https://api.openai.com/v1', data: { af: 'address' } }) : ''}
 ${other ? u.text(model) : u.combo({ ...model, free: true, options: AI_MODELS[o.provider] })}
 ${u.secret({ id: 'akey', label: 'API key', optional: other, value: o.key, saved: was.hasKey && was.provider === o.provider && was.address === o.address, data: { af: 'key' }, hint: 'Only the log entry, rule or YAML you ask about is sent, when you press Ask Assist. Domains, IP addresses, emails and secrets are masked first.' })}
 ${u.chips({ id: 'aplaces', label: 'Show Ask Assist on', bare: false, options: [{ value: 'logs', label: 'Logs' }, { value: 'rules', label: 'Route rules' }, { value: 'yaml', label: 'YAML editors' }], value: o.places, data: { af: 'places' } })}
 ${u.buttons(u.button({ label: 'Save', kind: 'main', type: 'submit' }), was.model ? u.button({ label: 'Remove key and settings', sure: 'Confirm', kind: 'danger', act: 'delassist' }) : '')}` }));
};
const turnOn = (act, { note, done, back } = {}) => {
  const p = S.setup, r = S.restart || {}, now = r.state === 'restarting' ? ['wait', 'Restarting Traefik'] : r.state === 'running' && done ? ['ok', done] : null;
  return html`<div id="rstate" role="status" data-now="${r.state}">${now ? u.status(...now) : ''}</div>${r.state === 'failed' ? failed(r.error, r.problems) : ''}${now ? u.buttons(u.button({ label: `Back to ${PAGE[back].toLowerCase()}`, to: back }))
    : !p ? waiting() : p.error ? failed(p.error, p.problems) : html`${note ? html`<p>${note}</p>` : ''}${u.section({ title: "Changes to Traefik's main config file", body: u.diff(diff(p.before, p.after)) })}<p>Traefik restarts, so your sites stop answering for a few seconds.</p>${u.buttons(u.button({ label: 'Apply and restart Traefik', kind: 'main', act }), u.button({ label: 'Cancel', to: back }))}`}`;
};
V.history = () => isAdmin() ? inSettings('history', past.historySettings({ counts: 'request-counts' }), null, past.missing() ? { title: 'Add Prometheus' } : {}) : adminOnly('history', 'see this');
V['request-counts'] = () => {
  const c = S.D.counts;
  if (!isAdmin()) return adminOnly('request-counts', 'see this');
  if (c.state === 'broken') return inSettings('request-counts', failed("Request counts can't be read.", c.error ? [{ message: c.error }] : []));
  if (c.state === 'on' && !S.restart?.state) return inSettings('request-counts', html`${u.status('ok', 'Traefik is counting requests')}${c.since ? html`<p class="u-soft">Counting started on ${day(c.since)}.</p>` : ''}`);
  return inSettings('request-counts', turnOn('countson', { done: 'Traefik is running again. Counting has started.', back: 'preferences' }));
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
const visitGroups = v => {
  const byApp = S.vis.by === 'app', groups = new Map();
  for (const r of v.rows) {
    const app = appOf(r.agent), key = byApp ? app : r.address + ' ' + r.agent;
    const g = groups.get(key) || { key, title: byApp ? app : r.address, app, sub: app + (r.local ? ', Your network' : ''), n: 0, errors: 0, agent: r.agent, paths: new Map(), from: new Map() };
    g.n += r.n; g.errors += r.errors; g.from.set(r.address, (g.from.get(r.address) || 0) + r.n);
    for (const p of r.paths) { const k = p.status + ' ' + p.path; g.paths.set(k, { ...p, n: (g.paths.get(k)?.n || 0) + p.n }); }
    groups.set(key, g);
  }
  return [...groups.values()].sort((a, b) => b.n - a.n);
};
const visitPair = v => {
  const byApp = S.vis.by === 'app', list = visitGroups(v), on = list.find(g => g.key === S.vis.on) || list[0], facts = byApp
    ? [...on.from].sort((a, b) => b[1] - a[1]).map(([a, n]) => [html`<span class="u-mono">${a}</span>`, num(n)])
    : [['App', on.app], ['Requests', num(on.n)], ['Errors', num(on.errors)], ['Sent as', html`<span class="u-any">${on.agent || 'Nothing'}</span>`]];
  const code = s => html`<span class="${s >= 500 ? 'u-bad' : s >= 400 ? 'u-t-warn u-tone' : 'u-soft'}">${s}</span>`;
  return html`${sides({ main: html`${u.ranking({ label: byApp ? 'Apps' : 'Visitors', unit: 'requests', items: list.map(g => ({ id: g.key, label: g.title, mono: !byApp, value: g.n, note: byApp ? many(g.from.size, 'address', 'addresses') : g.sub, aside: g.errors ? many(g.errors, 'error') : '', asideTone: 'bad', act: 'visitor', on: g === on })) })}${v.more ? html`<p class="u-hint">${many(v.more, 'quieter visitor')} not listed.</p>` : ''}`,
 side: html`<h2 id="who" class="${byApp ? '' : 'u-mono'}">${on.title}</h2>${u.facts(facts)}<h3>Most requested</h3>${u.lines([...on.paths.values()].sort((a, b) => b.n - a.n).slice(0, 5).map(p => [p.path, code(p.status), num(p.n)]))}` })}`;
};
V.visitors = route => {
  const v = S.visits, name = v?.route || route, it = name && all('routers').find(r => r.name === name);
  const show = (body, tools) => String(listPage({ trail: trailTo('routes'), here: name ? bare(name) : 'Visitors', title: name ? `Who's requesting ${bare(name)}` : 'Visitors', tabs: it ? routeTabs(protoOf(it), it.name, 'visitors/' + encodeURIComponent(it.name)) : null, ...tools, body }));
  if (!isAdmin()) return show(soft('Only admins can see this.'));
  if (v?.state === 'off' || S.restart?.state === 'restarting') return String(settingPage({ trail: trailTo('routes'), title: 'Turn on visitor details', body: turnOn('visitson', { back: 'routes', note: "Keeps each visitor's address, app and paths for 7 days. Only admins see it." }) }));
  if (!v) return show(waiting());
  if (v.state === 'broken') return show(failed(v.error));
  const pick = v.domains.some(d => d.name === v.domain) || !v.domain ? v.domains : [...v.domains, { name: v.domain }];
  return show(html`${v.broken ? u.note({ tone: 'warn', title: "Visitor details can't be read.", body: cap(v.broken) + '.' }) : ''}${v.unable ? u.note({ tone: 'warn', title: "The access log isn't being emptied, so it keeps growing.", body: v.unable }) : ''}${v.n ? visitPair(v) : u.empty({ title: 'No requests in this time.' })}`,
    { filters: [u.segments({ id: 'vby', label: 'Group by', value: S.vis.by, options: [{ value: 'address', label: 'Address' }, { value: 'app', label: 'App' }] }), pick.length > 1 ? u.select({ id: 'vdom', label: 'Domain', bare: true, short: true, options: pick.map(d => d.name), value: v.domain }) : ''], range: u.segments({ id: 'vper', label: 'Time shown', value: S.vis.period, options: [['1h', '1 hour'], ['24h', '24 hours'], ['7d', '7 days']].map(([value, long]) => ({ value, label: value, long })) }) });
};

const logTime = t => { if (!t) return ''; const d = new Date(t), at = d.toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23' }); return html`<time datetime="${t}">${d.toDateString() === new Date().toDateString() ? '' : d.toLocaleDateString(undefined, { day: 'numeric', month: 'short' }) + ' '}${at}</time>`; };
const logFacts = l => u.facts(l.filter(([, v]) => v !== '' && v != null).map(([k, v]) => [k, html`<span class="u-pre">${v}</span>`]));
const took = ms => ms < 1 ? '<1 ms' : ms < 1000 ? `${Math.round(ms)} ms` : `${(ms / 1000).toFixed(1)} s`;
const LOG_LEVEL = { error: ['bad', 'Error'], warn: ['warn', 'Warning'], info: ['', 'Info'], debug: ['', 'Debug'] };
const traefikLine = l => {
  const [tone, t] = LOG_LEVEL[l.level] || LOG_LEVEL.info, [top, ...rest] = l.text.split('\n'), code = v => html`<code>${v}</code>`;
  return { tone, level: tone ? u.status(tone, t) : soft(t), body: top, under: l.error, end: l.times > 1 ? '×' + num(l.times) : '', facts: [['Level', l.level], ...(l.times > 1 ? [['Repeated', html`${num(l.times)} times since ${logTime(l.since)}`]] : []), ...(rest.length ? [['Details', rest.join('\n')]] : []), ...(l.fields || []).map(f => [f.name, code(f.value)])] };
};
const requestLine = q => {
  const it = q.route && find('http', 'routers', q.route), tone = q.status >= 500 ? 'bad' : q.status >= 400 ? 'warn' : '';
  return { tone, level: html`<b class="${tone ? 'u-tone' : ''}">${q.status || '–'}</b>`, body: html`${soft(q.method)} <b>${q.domain}</b>${q.path}`, under: `${q.address}, ${appOf(q.agent)}`, end: took(q.ms),
    facts: [['Route', it ? html`<a href="#${id('route', it)}">${q.route}</a>` : q.route || 'No route matched'], ['Address', q.address], ['App', appOf(q.agent)], ['Sent as', q.agent], ['Took', took(q.ms)]] };
};
export const question = l => `Traefik: ${S.D.overview.version}\n${l.ask}`;
const answer = t => {
  const mark = s => s.split(/(\*\*.+?\*\*|`[^`]+`)/).map(x => /^\*\*.+\*\*$/.test(x) ? html`<b>${x.slice(2, -2)}</b>` : /^`.+`$/.test(x) ? html`<code>${x.slice(1, -1)}</code>` : x), out = [];
  for (const l of t.split('\n').map(l => l.trim()).filter(Boolean)) {
    const item = l.match(/^(?:[-*•]|\d+[.)])\s+(.+)/);
    if (!item) out.push(html`<p>${mark(l)}</p>`);
    else if (Array.isArray(out.at(-1))) out.at(-1).push(item[1]);
    else out.push([item[1]]);
  }
  return out.map(x => Array.isArray(x) ? html`<ul>${x.map(i => html`<li>${mark(i)}</li>`)}</ul>` : x);
};
const assistBox = (l, who) => {
  if (!who || !l.ask) return '';
  const q = question(l), a = S.answers.get(q) || {};
  return html`<div class="ask" data-q="${q}">${a.text ? html`<div class="answer" tabindex="-1">${answer(a.text)}<p class="u-hint">Written by ${a.model}. It can be wrong, so check before you change anything.</p></div>`
    : html`${a.error ? html`<p class="u-error" role="alert">${u.icon('bad')}<span>${a.error}</span></p>` : ''}<div class="u-row">${a.busy ? '' : u.button({ label: a.error ? 'Try again' : 'Ask Assist', icon: 'spark', act: 'ask', small: true })}<span role="status">${a.busy ? u.status('wait', 'Asking ' + who) : ''}</span></div>`}${u.more({ label: `${a.text || a.busy ? 'What was sent' : 'What gets sent'} to ${who}`, body: html`<pre>${q}</pre>` })}</div>`;
};
export const logRows = () => {
  const d = S.log.data, isReq = S.log.view === 'requests';
  if (!d) return waiting();
  if (d.state === 'broken' || d.state === 'off' && d.error) return failed(d.error);
  if (d.state === 'off') return u.empty({ title: 'Requests are not being logged', body: 'This uses the same access log as visitor details.', act: u.button({ label: 'Turn on', kind: 'main', to: 'visitors' }) });
  const list = (isReq ? d.requests : d.lines) || [], seen = new Map();
  const quiet = d.quiet && !isReq ? u.note({ body: "Traefik only logs errors now. To see more, set the log level to INFO in Traefik's main config file and restart it." }) : '';
  if (!list.length) return html`${quiet}${S.log.q || S.log.only ? u.empty({ title: 'Nothing matches.', act: u.button({ label: 'Clear filters', act: 'clearlog' }) }) : u.empty({ title: 'Nothing logged yet' })}`;
  return html`${quiet}${u.entries({ label: isReq ? 'Requests' : "Traefik's log", kind: S.log.view, items: list.map(x => {
    const { facts: about, ...row } = isReq ? requestLine(x) : traefikLine(x), base = isReq ? `${x.time} ${x.address} ${x.path}` : x.times > 1 ? `${x.text} ${x.error || ''}` : `${x.time} ${x.text} ${x.error || ''}`, n = (seen.get(base) || 0) + 1;
    seen.set(base, n);
    return { id: base + ' ' + n, time: logTime(x.time), ...row, more: html`${logFacts(about)}${isReq ? '' : assistBox(x, d.assist)}` };
  }) })}${d.more ? html`<p class="u-hint">Only the newest ${list.length} are shown. Search to find older ones.</p>` : ''}`;
};
const LOG_PICK = { traefik: [['error', 'Error', 'bad'], ['warn', 'Warning', 'warn'], ['info', 'Info'], ['debug', 'Debug']], requests: [['failed', 'Failed (5xx)', 'bad'], ['refused', 'Refused (4xx)', 'warn'], ['ok', 'OK']] };
export const logPick = () => pick('lonly', LOG_PICK[S.log.view].map(([value, label, tone]) => ({ value, label, tone, count: S.log.data?.counts?.[value] ?? null })), S.log.only);
V.logs = () => {
  if (!isAdmin()) return String(listPage({ title: 'Logs', body: soft('Only admins can see this.') }));
  const l = S.log;
  return String(listPage({
    title: 'Logs',
    search: u.search({ id: 'lq', label: 'Search the log', value: l.q }), end: u.button({ id: 'lpause', label: l.paused ? 'Resume' : 'Pause', act: 'logpause' }),
    filters: [u.segments({ id: 'lview', label: 'Log', value: l.view, options: [{ value: 'traefik', label: 'Traefik' }, { value: 'requests', label: 'Requests' }] }), logPick()],
    body: html`<div id="lines">${logRows()}</div>`,
  }));
};
export const failed = (title, list = []) => u.problems({ title, items: list.map(p => ({ text: (p.file ? p.file + ': ' : '') + p.message })) });
const UPDATE_OF = { traefik: 'Traefik', manager: 'Traefik Manager', restarter: 'Restarter', prometheus: 'Prometheus' };
const updateState = (it, x) => x.busy === 'updating' && x.which === it.id ? ['wait', 'Updating'] : { available: ['warn', it.latest && it.latest !== it.version ? `${it.latest} is available` : 'A newer image is available'], current: ['ok', 'Up to date'], updated: ['ok', 'Updated'], failed: ['bad', 'Failed'], pinned: ['ok', 'Pinned to one image'] }[it.state];
V.updates = () => {
  if (!isAdmin()) return adminOnly('updates', 'do this');
  if (!S.D.canUpdate) return inSettings('updates', html`<p>Updates are not turned on. The README explains how.</p>`);
  const x = S.updates, page = (body, busy) => inSettings('updates', html`${x ? u.buttons(u.button({ label: 'Check for updates', act: 'checkupdates', busy: busy === 'checking', off: busy === 'updating' })) : ''}${body}`);
  if (!x) return page(waiting());
  if (x.error) return page(failed(x.error, x.problems));
  const items = x.items || [];
  return page(html`<div role="status">${u.table({ id: 'updates', label: 'Updates', columns: [{ id: 'name', label: 'Name' }, { id: 'v', label: 'Version' }, { id: 'now', label: 'Status' }, ACTIONS], rows: items.map(it => { const s = updateState(it, x); return { id: it.id, cells: [UPDATE_OF[it.id] || it.id, it.version || '', html`<div>${!s ? '' : it.state === 'available' && s[0] === 'warn' ? html`<b>${s[1]}</b>` : u.status(...s)}${it.error ? html`<div class="u-hint u-any">${it.error}</div>` : ''}</div>`,
    it.state === 'available' ? u.button({ label: 'Update', sure: 'Confirm', act: 'doupdate', small: true, off: !!x.busy, data: { id: it.id }, attrs: { 'aria-label': `Update ${UPDATE_OF[it.id] || it.id}` } }) : ''] }; }) })}</div>${items.some(it => it.state === 'available' && it.id !== 'restarter') ? html`<p class="u-soft">Updating restarts it, so your sites or this panel stop answering for a moment.</p>` : ''}`, x.busy);
};
V.restart = () => {
  const r = S.restart || {}, now = { restarting: ['wait', 'Restarting'], running: ['ok', 'Traefik is running again'], failed: ['bad', "Traefik didn't come back"] }[r.state];
  if (!isAdmin()) return adminOnly('restart', 'do this');
  return inSettings('restart', html`<div id="rstate" role="status">${now ? u.status(...now) : ''}</div>${r.error ? failed(r.error, r.problems) : ''}${!S.D.canRestart ? html`<p>Restarting is not set up. The README explains how.</p>` : r.state === 'restarting' ? '' : html`<p>Your sites stop answering for a few seconds.</p>${u.buttons(u.button({ label: 'Restart Traefik', sure: 'Confirm', act: 'restart' }))}`}`);
};

export const NAV = [['overview', 'Overview', 'home'], ['routes', 'Routes', 'route'], ['services', 'Services', 'serv'], ['middlewares', 'Middlewares', 'mw'], ['certificates', 'Certificates', 'cert'], ['logs', 'Logs', 'logs']];
export const navList = () => NAV.filter(n => n[0] !== 'logs' || isAdmin());
const SETTINGS = ['access', 'passkeys', 'phones', 'sessions', 'sign-in-rules', 'policies', 'plugins', 'request-counts', 'versions', 'version-options', 'restart', 'display', 'alerts', 'history', 'assist', 'updates'];
const placeOf = v => { const at = screenOf(v)?.list || (pluginId(v) ? 'plugins' : visitsOf(v) != null ? 'routes' : pastOf(v) ? { history: 'routes', uptime: 'services' }[pastOf(v).tab] : /^version\//.test(v) ? 'versions' : /^versions\//.test(v) ? v.split('/')[1] + 's' : v); return SETTINGS.includes(at) ? 'preferences' : at === 'changes' ? 'notifications' : at; };
const notices = () => {
  const go = x => x.kind === 'file' || x.kind === 'overview' ? '' : linkTo(x.kind, x.name), n = S.D.changes.length;
  return [...(n ? [{ id: 'changes', tone: '', icon: 'edit', title: `${many(n, 'change')} to review`, body: 'Not live until you apply', to: 'changes' }] : []), ...S.D.notifications.map(x => ({ id: `${x.kind}/${x.name}/${x.title}`, tone: x.level, title: x.title, body: x.text, to: go(x) }))];
};
const more = () => [['notifications', 'Notifications', 'belli'], ['preferences', 'Settings', 'gear']];
const account = () => ({ name: S.D.me.name, note: SHORT[S.D.me.role] });
V.menu = () => {
  const n = notices().length, me = account();
  return String(menuPage({ items: [...NAV.slice(3, 5).map(([to, label, icon]) => ({ to, label, icon })), ...more().map(([to, label, icon]) => ({ to, label, icon, ...(to === 'notifications' && n ? { count: n, of: 'notifications' } : {}) }))], me: { ...me, end: u.button({ label: 'Sign out', small: true, act: 'out' }) } }));
};
export const shell = () => {
  const n = notices().length, on = placeOf(S.view), item = ([to, label, icon]) => ({ to, label, icon }), onBar = ['overview', 'routes', 'services', 'logs'], list = navList();
  return panelFrame({
    on, items: list.map(item), find: 'find', bar: html`<div id="keepbox" data-keep></div>`,
    end: more().map(x => ({ ...item(x), ...(x[0] === 'notifications' && n ? { count: n, of: 'notifications' } : {}) })),
    me: { ...account(), items: [...(isAdmin() ? [{ label: 'People', icon: 'ppl', to: 'access' }] : []), { label: 'Sessions', icon: 'keyi', to: 'sessions' }, { label: 'Sign out', icon: 'door', act: 'out' }] },
    tabs: [...list.filter(x => onBar.includes(x[0])).map(item), { to: 'menu', label: 'Menu', icon: 'bars', alert: n ? many(n, 'notification') : '', covers: ['menu', 'middlewares', 'certificates', 'notifications', 'preferences'] }],
  });
};

const SSO_FAILED = { provider: 'The sign-in provider did not answer as expected. Try again, or use your password.', expired: 'Sign-in took too long. Try again.', email: "Your provider hasn't verified your email address.", unknown: 'No account here uses that email address. Ask an admin to add you.' };
export const gerr = t => String(html`<p class="u-error" role="alert">${u.icon('bad')}<span>${t}</span></p>`);
const gateForm = (id, body) => html`<form id="${id}" novalidate>${body}</form>`;
export const gate = () => {
  const g = S.gate, key = g.passkeys && window.PublicKeyCredential, sso = g.plugins?.length || key;
  const err = html`<div id="gerr" class="u-slot">${g.error ? raw(gerr(g.error)) : ''}</div>`;
  const submit = (label, kind = 'main') => u.button({ label, kind, type: 'submit' });
  const code = (label, hint) => u.text({ id: 'code', label, hint, mode: 'numeric', attrs: { name: 'code', autocomplete: 'one-time-code', maxlength: 7 } });
  const [title, body] = {
    password: () => ['Sign in', html`${sso ? html`${key ? u.button({ label: 'Sign in with a passkey', icon: 'lock', kind: 'main', act: 'passkey' }) : ''}${(g.plugins || []).map(p => u.button({ label: p.button, icon: 'keyi', kind: key ? 'plain' : 'main', href: '/auth/start/' + encodeURIComponent(p.id) }))}${u.divider('or use a password')}` : ''}${g.needsFirstAdmin ? html`<p>There is no account yet. Open the setup link that the manager printed in its log.</p>` : gateForm('signin', html`${err}${u.text({ id: 'user', label: 'Email or username', attrs: { name: 'username', autocomplete: 'username' } })}${u.secret({ id: 'pass', label: 'Password', attrs: { name: 'password', autocomplete: 'current-password' } })}${submit('Continue', sso ? 'plain' : 'main')}`)}`],
    code: () => ['Enter your code', gateForm('codef', html`${err}${code('6-digit code', 'From your authenticator app.')}${submit('Sign in')}${u.button({ label: 'Back', kind: 'quiet', act: 'gate' })}`)],
    offline: () => ["The panel didn't load", html`${err}${u.button({ label: 'Try again', kind: 'main', act: 'retry' })}`],
    badlink: () => ["This link doesn't work", html`<p>${g.error}</p>${u.button({ label: 'Go to sign-in', act: 'gate' })}`],
    setup: () => [g.first ? 'Create the first admin' : 'Set up your account', gateForm('setup', html`${err}${g.first ? html`${u.text({ id: 'sname', label: 'Name', attrs: { autocomplete: 'name', autocapitalize: 'words' } })}${u.text({ id: 'semail', label: 'Email', type: 'email', attrs: { autocomplete: 'username' } })}` : u.text({ id: 'semail', label: 'Email', type: 'email', value: g.email, hint: 'Set by your admin.', attrs: { name: 'username', autocomplete: 'username', 'data-fixed': true } })}${u.secret({ id: 'np', label: 'New password', hint: 'At least 12 characters.', attrs: { autocomplete: 'new-password' } })}<div class="u-field"><b>Add this panel to your authenticator app</b><div class="pair">${u.qr({ src: g.qr, label: 'QR code for your authenticator app' })}<div><span class="u-hint">Setup key</span><code id="skey" data-text="${g.secret}">${g.secret.replace(/(.{4})(?=.)/g, '$1 ')}</code>${u.button({ label: 'Copy setup key', icon: 'copy', small: true, data: { copy: 'skey' } })}</div></div></div>${code('6-digit code from the app')}${submit('Finish and sign in')}`)],
  }[g.step]();
  return gatePage({ title, body, quiet: g.step === 'password' });
};
export const ssoFailed = k => SSO_FAILED[k] || SSO_FAILED.provider;
export const asYaml = d => yaml(d.type ? middlewareDef(d) : serviceDef(d));
