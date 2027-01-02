import * as u from '../ui.js';
import * as l from '../layout.js';
const { html, button, status } = u;

const APPS = [['photos', 'immich', 41230], ['media', 'jellyfin', 38904], ['home', 'home-assistant', 28455], ['files', 'nextcloud', 9871], ['api', 'api', 8502, 'warn', '1 of 2 servers down'], ['vault', 'vaultwarden', 3120], ['git', 'forgejo', 2486], ['wiki', 'wiki-old', 0, 'bad', 'wiki-old is missing']];
const RANGES = [['1h', 'Last hour'], ['24h', 'Last 24 hours'], ['72h', 'Last 72 hours'], ['7d', 'Last 7 days'], ['30d', 'Last 30 days']];
const ROUTES = APPS.map(([id, service, hits, tone, why]) => ({ id, service, hits, tone, why, host: id + '.example.com' })).sort((a, b) => !!b.tone - !!a.tone);
const range = id => u.segments({ id, label: 'Time shown', value: '24h', options: RANGES.map(([value, long]) => ({ value, label: value, long })) });
const HOURS = [5210, 4870, 5360, 4120, 3980, 2710, 2240, 1690, 920, 410, 380, 290, 860, 1180, 1420, 2130, 2480, 3350, 3910, 4260, 4040, 4480, 4730, 5120];

const figures = () => u.stats([['Requests', '137,455'], ['Server errors', '1.1%'], ['Average response', '84', 'ms']].map(([label, value, unit], i) => ({ label, value, unit, act: 'none', on: !i })));
const graph = () => u.bars({ id: 'g-bars', label: 'Requests per hour', ends: ['24 hours ago', 'now'], items: HOURS.map((value, i) => ({ value, text: `${i === 23 ? 'Latest hour' : 23 - i + ' hours ago'}: ${value.toLocaleString('en-GB')} requests` })) });
const map = () => {
  const of = list => list.map(id => ROUTES.find(r => r.id === id));
  const route = (r, via) => html`<li>${u.node({ label: r.id, note: r.host, end: r.hits.toLocaleString('en-GB'), tone: r.tone, under: r.tone ? status(r.tone, r.why) : '', to: 'edit', line: r.id, from: ['e-web'], via, into: 's-' + r.service })}</li>`;
  const service = r => html`<li>${u.node({ label: r.service, note: r.tone === 'bad' ? 'Missing' : r.tone ? r.why : '1 server', tone: r.tone === 'warn' ? 'warn' : '', missing: r.tone === 'bad', name: 's-' + r.service })}</li>`;
  const lane = (id, routes, chain, first) => ({ id, cells: [first ? u.node({ label: 'websecure', note: 'Port 443', name: 'e-web' }) : '', html`<ul class="u-nodes">${of(routes).map(r => route(r, 'm-' + id))}</ul>`, u.node({ name: 'm-' + id, body: html`<ol class="u-steps">${chain.map((m, i) => html`<li>${i ? u.icon('chev', 's') : ''}<a href="#edit">${m}</a></li>`)}</ol>` }), html`<ul class="u-nodes">${of(routes).map(service)}</ul>`] });
  return u.flow({ id: 'g-flow', columns: [{ label: 'Entry point' }, { label: 'Route', end: 'Requests' }, { label: 'Middlewares', fold: true }, { label: 'Service' }], lanes: [lane('a', ['wiki', 'photos', 'media', 'files'], ['secure-headers'], true), lane('b', ['api', 'vault'], ['rate-limit']), lane('c', ['home', 'git'], ['secure-headers', 'sign-in'])] });
};
const busiest = () => u.section({ title: 'Routes', body: u.ranking({ label: 'Routes, busiest first', unit: 'requests', items: [...ROUTES].sort((a, b) => b.hits - a.hits).map(r => ({ id: r.id, label: r.id, value: r.hits, to: 'edit', note: r.why || r.host })) }) });

const routes = () => l.listPage({
  title: 'Routes', end: button({ label: 'Add route', icon: 'plus', kind: 'main', to: 'edit' }),
  tools: html`${u.search({ id: 'g-find', label: 'Search routes' })}${u.chips({ id: 'g-chips', label: 'Status', options: [{ value: 'warn', label: 'Warning', count: 1 }, { value: 'bad', label: 'Not working', count: 1 }] })}<div class="l-push">${range('g-range')}</div>`,
  body: u.table({
    id: 'g-routes', label: 'Routes', of: 'route', sort: { by: 'hits', dir: -1 },
    columns: [{ id: 'name', label: 'Route', sort: true }, { id: 'host', label: 'Address', phone: 'bare' }, { id: 'service', label: 'Service', sort: true, phone: 'lead', lead: 'to' }, { id: 'hits', label: 'Requests', sort: true, num: true, phone: 'side' }, { id: 'act', label: 'Actions', act: true }],
    rows: ROUTES.map(r => ({ id: r.id, name: r.id, to: 'edit', tone: r.tone, under: r.tone ? status(r.tone, r.why) : '', cells: [r.id, 'https://' + r.host, r.service, r.hits.toLocaleString('en-GB'), u.menu({ id: 'g-m-' + r.id, label: 'Actions for ' + r.id, small: true, items: [{ label: 'Edit', icon: 'edit', to: 'edit' }, { label: "Who's requesting", icon: 'ppl', act: 'none' }, '-', { label: 'Delete', icon: 'bin', tone: 'bad', act: 'none' }] })] })),
  }),
});
const logs = () => l.listPage({
  title: 'Logs', end: button({ label: 'Pause', pressed: false }),
  tools: html`${u.search({ id: 'g-log', label: 'Search the log' })}<div class="l-push">${u.segments({ id: 'g-which', label: 'Log', value: 'traefik', options: [{ value: 'traefik', label: 'Traefik' }, { value: 'requests', label: 'Requests' }] })}</div>`,
  body: u.entries({ label: 'Traefik log', items: [{ id: 1, time: '10:42:07', tone: 'bad', body: html`${status('bad', 'Error')} Unable to obtain a certificate for wiki.example.com`, more: u.facts([['Provider', 'letsencrypt']]) }, { id: 2, time: '10:41:30', tone: 'warn', body: html`${status('warn', 'Warning')} Server api is down`, more: u.facts([['Service', 'api']]) }, ...['Configuration loaded from manager.yml', 'Starting provider file', 'Server configuration reloaded on :443', 'Traefik version 3.8 started'].map((body, i) => ({ id: i + 3, time: '10:40:0' + (6 - i), body, more: u.facts([['Level', 'Info']]) }))] }),
});
const edit = () => l.editPage({
  id: 'g-form', trail: [{ to: 'list', label: 'Routes' }], here: 'api', title: 'Edit api', tabs: { label: 'Route api', on: 'edit', items: [{ to: 'edit', label: 'Settings' }, { to: 'log', label: "Who's requesting" }] }, end: button({ label: 'YAML', icon: 'code', small: true, pressed: false }), sideLabel: 'Test and requests',
  body: l.stages({ label: 'Path of a request', items: [
    { id: 'in', icon: 'door', title: 'Arrives on', passed: true, body: u.chips({ id: 'g-ep', label: 'Entry points', value: ['websecure'], options: [{ value: 'websecure', label: 'websecure, port 443' }, { value: 'web', label: 'web, port 80' }] }) },
    { id: 'match', icon: 'route', title: 'Matches', passed: true, body: html`${l.columns(html`${u.text({ id: 'g-host', label: 'Domain', value: 'api.example.com' })}${u.select({ id: 'g-paths', label: 'Paths', value: 'prefix', options: [{ value: 'any', label: 'Any path' }, { value: 'prefix', label: 'Starts with' }, { value: 'exact', label: 'Exactly' }] })}${u.text({ id: 'g-path', label: 'Path', value: '/v1', mono: true })}`, { min: 's', gap: 3 })}${u.buttons(button({ label: 'Address', icon: 'plus', kind: 'quiet', small: true }), button({ label: 'Condition', icon: 'plus', kind: 'quiet', small: true }))}` },
    { id: 'tls', icon: 'lock', title: 'HTTPS', passed: true, body: u.choices({ id: 'g-tls', label: 'HTTPS', bare: true, inline: true, value: 'le', options: [{ value: 'le', label: "Let's Encrypt" }, { value: 'file', label: 'Uploaded certificate' }, { value: 'off', label: 'Off' }] }) },
    { id: 'mw', icon: 'mw', title: 'Goes through', passed: true, body: u.list({ id: 'g-chain', label: 'Middlewares, in order', items: [{ id: 'rate-limit', label: 'rate-limit', note: 'Rate limit' }, { id: 'compress', label: 'compress', note: 'Compress' }], add: 'Add middleware', quiet: true }) },
    { id: 'out', icon: 'serv', title: 'Answered by', passed: true, body: html`${u.combo({ id: 'g-svc', aria: 'Service', value: 'api', options: ROUTES.map(r => r.service) })}${u.facts([['10.0.0.5:8080', status('ok', 'Up')], ['10.0.0.6:8080', status('bad', 'Down')]])}` },
  ] }),
  save: u.saveBar({ save: 'Save route', to: 'list', remove: 'Delete route' }),
  side: html`${u.section({ title: 'Test an address', body: html`${u.text({ id: 'g-test', aria: 'Web address', value: 'https://api.example.com/v1/users' })}<p>${status('ok', 'api answers')}</p>` })}${u.section({ title: 'Requests', body: u.facts([['Last hour', '410'], ['Last 24 hours', '8,502'], ['Last 7 days', '56,960']].map(([k, v]) => [k, html`<span class="u-num">${v}</span>`])) })}`,
});
const SETTINGS = [
  { title: 'Sign-in', items: [['People', 'ppl', '2 people'], ['Passkeys', 'lock', '1 passkey'], ['Phones', 'keyi', '1 phone'], ['Sessions', 'door', '3 signed in'], ['Failed sign-ins', 'off', '4']] },
  { title: 'Traefik', items: [['Route policies', 'shield', '2 policies'], ['Plugins', 'plug', '1 on'], ['Restart Traefik', 'wait']] },
  { title: 'Traefik Manager', items: [['Display', 'eye', '90%'], ['Alerts', 'belli', '1 webhook'], ['Assist', 'spark', 'Off'], ['Updates', 'up', 'Up to date']] },
].map(g => ({ ...g, items: g.items.map(([label, icon, value]) => ({ label, icon, value, to: 'setting' })) }));
const settings = () => l.indexPage({ title: 'Settings', groups: SETTINGS });
const setting = () => l.settingPage({ trail: [{ to: 'index', label: 'Settings' }], title: 'Display', body: html`${u.segments({ id: 'g-zoom', label: 'Zoom', bare: false, value: '90', options: ['80', '90', '100', '115', '130'].map(value => ({ value, label: value + '%' })) })}<div>${u.toggle({ id: 'g-more', label: 'Stronger contrast' })}${u.toggle({ id: 'g-less', label: 'Less motion' })}</div>` });
const phoneMenu = () => l.indexPage({ title: 'Menu', groups: [{ items: [{ label: 'Search', icon: 'look', to: 'menu' }, { label: 'Middlewares', icon: 'mw', value: '6', to: 'list' }, { label: 'Certificates', icon: 'cert', value: '3', to: 'list' }, { label: 'Notifications', icon: 'belli', count: 2, of: 'notifications', to: 'menu' }, { label: 'Settings', icon: 'gear', to: 'index' }] }] });
const gate = () => l.gatePage({ title: 'Sign in', body: html`<form class="u-form" novalidate>${button({ label: 'Sign in with a passkey', icon: 'lock' })}${u.text({ id: 'g-user', label: 'Email or username' })}${u.secret({ id: 'g-pass', label: 'Password' })}${button({ label: 'Continue', kind: 'main', type: 'submit' })}</form>` });
const waiting = () => l.listPage({ title: 'Services', end: button({ label: 'Add service', icon: 'plus', kind: 'main' }), body: u.loading({ rows: 6, label: 'Loading services' }) });
const nothing = () => l.listPage({ title: 'Services', body: u.empty({ title: 'No services yet', act: button({ label: 'Add service', icon: 'plus', kind: 'main' }) }) });

const ME = { name: 'Sam', note: 'Admin', items: [{ label: 'Sign out', icon: 'door', act: 'none' }] };
const NAV = [['overview', 'Overview', 'home'], ['list', 'Routes', 'route'], ['services', 'Services', 'serv'], ['middlewares', 'Middlewares', 'mw'], ['certificates', 'Certificates', 'cert'], ['log', 'Logs', 'logs']].map(([to, label, icon]) => ({ to, label, icon }));
const inside = (on, body) => l.panelFrame({
  on, body, items: NAV, find: 'none', me: ME,
  end: [{ to: 'menu', label: 'Notifications', icon: 'belli', count: 2, of: 'notifications' }, { to: 'index', label: 'Settings', icon: 'gear' }],
  tabs: [...[0, 1, 2, 5].map(i => NAV[i]), { to: 'menu', label: 'Menu', icon: 'bars', alert: '2 notifications', covers: ['menu', 'index', 'middlewares', 'certificates'] }],
});

export const LAYOUTS = {
  overview: { title: 'Overview', use: 'The first screen', screen: () => inside('overview', l.overviewPage({ figures: figures(), range: range('g-time'), graph: graph(), map: map(), phone: busiest() })) },
  list: { title: 'List', use: 'Routes, Services, Middlewares, Certificates', screen: () => inside('list', routes()) },
  log: { title: 'List, as a log', use: "Logs, Who's requesting", screen: () => inside('log', logs()) },
  edit: { title: 'Editor', use: 'Route, service, middleware, certificate, Review changes', screen: () => inside('list', edit()) },
  index: { title: 'Index', use: 'Settings, and Menu on a phone', screen: () => inside('index', settings()) },
  setting: { title: 'Single setting', use: 'Every page inside Settings', screen: () => inside('index', setting()) },
  menu: { title: 'Phone menu', use: 'What the bottom bar leaves out', screen: () => inside('menu', phoneMenu()) },
  gate: { title: 'Sign-in', use: 'Sign-in, code, account setup', screen: gate },
  loading: { title: 'Waiting', use: 'Any list before its data arrives', screen: () => inside('services', waiting()) },
  empty: { title: 'Nothing yet', use: 'Any list with no rows', screen: () => inside('services', nothing()) },
};
