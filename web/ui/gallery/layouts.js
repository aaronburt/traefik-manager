import * as u from '../ui.js';
import * as l from '../layout.js';
const { html, button, status } = u;

const SEC = 'secure-headers', SIGN = 'sign-in';
const ROUTES = [['wiki', 0, 'wiki-old', [SEC]], ['photos', 41230, 'immich', [SEC], .2], ['media', 38904, 'jellyfin', [SEC], .1], ['files', 9871, 'nextcloud', [SEC], .1], ['blog', 2764, 'static', [SEC], 0, 'www'], ['docs', 1918, 'static', [SEC], 0], ['api', 8502, 'api', ['rate-limit'], 15.6], ['vault', 3120, 'vaultwarden', ['rate-limit'], 0], ['home', 28455, 'home-assistant', [SEC, SIGN], 0], ['git', 2486, 'forgejo', [SEC, SIGN], 0], ['traefik', 164, 'manager', [SEC, SIGN], 0], ['printer', 38, 'printer', ['lan-only'], 0], ['db', null, 'postgres', []]]
  .map(([id, requests, service, middlewares, errors, host]) => ({ id, requests, service, middlewares, errors, address: id === 'printer' ? 'printer.lan' : `${host || id}.example.com${id === 'api' ? '/v1' : ''}`, entry: { printer: 'web', db: 'postgres' }[id] || 'websecure', tone: { wiki: 'bad', api: 'warn' }[id], note: { wiki: 'Service wiki-old is missing', api: '1 of 2 servers down' }[id] || service, why: { wiki: 'Not working', api: '15.6% errors' }[id], to: 'edit' }));
const RANGES = [['1h', 'Last hour'], ['24h', 'Last 24 hours'], ['72h', 'Last 72 hours'], ['7d', 'Last 7 days'], ['30d', 'Last 30 days'], ['1y', 'Last year']];
const range = (id, list = RANGES) => u.segments({ id, label: 'Time shown', value: '24h', options: list.map(([value, long]) => ({ value, label: value, long })) });
const HOURS = [5210, 4870, 5360, 4120, 3980, 2710, 2240, 1690, 920, 410, 380, 290, 860, 1180, 1420, 2130, 2480, 3350, 3910, 4260, 4040, 4480, 4730, 5120];
const number = n => n.toLocaleString('en-GB'), rank = r => ({ bad: 2, warn: 1 })[r.tone] || 0;
const S = { selected: '' };

const overview = () => l.overviewPage({
  figures: u.stats([['Requests', '137,455'], ['Server errors', '1.0%'], ['Slowest 5%', '205 ms']].map(([label, value], i) => ({ label, value, act: 'none', on: !i }))),
  quiet: l.quietButton({ count: 6, act: 'none' }), range: range('g-time'),
  zoom: [['Zoom in', 'plus'], ['Zoom out', 'minus'], ['Reset zoom', 'fit']].map(([label, icon], i) => button({ label, icon, only: true, off: i > 0 })),
  graph: u.bars({ id: 'g-bars', label: 'Requests per hour', ends: ['24 hours ago', 'now'], items: HOURS.map((value, i) => ({ value, text: `${i === 23 ? 'Latest hour' : 23 - i + ' hours ago'}: ${number(value)} requests` })) }),
  map: u.map({ id: 'g-map', selected: S.selected, entries: [{ id: 'websecure', port: 443 }, { id: 'web', port: 80 }, { id: 'postgres', port: 5432 }], routes: ROUTES.map(r => ({ ...r, text: r.requests == null ? 'TCP' : number(r.requests) })), services: ROUTES.filter(r => r.id !== 'wiki').map(r => ({ id: r.service, to: 'edit', tone: r.tone, note: { api: '1 of 2 down', static: '2 servers' }[r.service] })), middlewares: Object.fromEntries([SEC, SIGN, 'rate-limit', 'lan-only'].map(m => [m, { to: 'edit' }])) }),
});
const TOP = Math.max(...ROUTES.map(r => r.requests || 0));
const routes = () => l.listPage({
  title: 'Routes', add: { label: 'Add route', to: 'edit' }, search: u.search({ id: 'g-find', label: 'Search routes' }), range: range('g-range'),
  filters: [u.filter({ id: 'g-show', label: 'Show', options: [{ value: 'bad', label: 'Not working', count: 1, tone: 'bad' }, { value: 'warn', label: 'Warning', count: 1, tone: 'warn' }] })],
  body: u.table({
    id: 'g-routes', label: 'Routes', of: 'route', sort: { by: 'hits', dir: -1 },
    columns: [{ id: 'name', label: 'Route', sort: true }, { id: 'host', label: 'Address', sort: true, phone: 'bare' }, { id: 'mw', label: 'Middlewares', sort: true, wide: true }, { id: 'service', label: 'Service', sort: true, phone: 'sub' }, { id: 'errors', label: 'Server errors', sort: -1, num: true, wide: true }, { id: 'hits', label: 'Requests', sort: -1, num: true, phone: 'side' }],
    rows: [...ROUTES].sort((a, b) => rank(b) - rank(a) || (b.requests ?? -1) - (a.requests ?? -1)).map(r => ({
      id: r.id, name: r.id, to: 'edit', tone: r.tone, after: r.id === 'photos' ? u.tag('Edited, not applied', { tone: 'new' }) : '',
      cells: [r.id, html`<span class="u-soft">${r.id === 'printer' ? 'http://' : r.id === 'db' ? '' : 'https://'}</span>${r.address}${r.id === 'db' ? html` ${u.tag('TCP')}` : ''}`, html`<span class="u-soft">${r.middlewares.join(', ')}</span>`, r.tone ? status(r.tone, r.id === 'wiki' ? 'wiki-old missing' : r.note) : r.service, r.requests ? html`<span class="${r.errors > 1 ? 'u-bad' : 'u-soft'}">${r.errors.toFixed(1)}%</span>` : '', r.requests == null ? html`<span class="u-soft">Not counted</span>` : u.load({ value: r.requests, max: TOP, tone: r.tone, text: number(r.requests) })],
    })),
  }),
});
const LOG = [['21:47:12', 'bad', 'Health check failed', 'http://api-2:7003/healthz: connection refused', 302], ['21:40:03', 'bad', 'The service "wiki-old@file" does not exist', '', 1], ['20:15:44', 'warn', 'The client is not using a post-quantum key exchange', '', 14], ['18:02:09', 'warn', 'The certificate for api.example.com expires in 11 days', '', 1], ['16:45:31', '', 'Health check recovered', 'http://nextcloud:80/status.php', 1], ['16:45:01', '', 'Configuration loaded', '', 3], ['06:00:00', '', 'Traefik version 3.8.2 started', '', 1]];
const logs = () => l.listPage({
  title: 'Logs', search: u.search({ id: 'g-log', label: 'Search the log' }), end: button({ label: 'Pause' }),
  filters: [u.segments({ id: 'g-which', label: 'Log', value: 'traefik', options: [{ value: 'traefik', label: 'Traefik' }, { value: 'requests', label: 'Requests' }] }), u.filter({ id: 'g-level', label: 'Show', options: [{ value: 'error', label: 'Error', count: 2, tone: 'bad' }, { value: 'warn', label: 'Warning', count: 2, tone: 'warn' }, { value: 'info', label: 'Info', count: 3 }, { value: 'debug', label: 'Debug', count: 1 }] })],
  body: u.entries({ label: 'Traefik log', items: LOG.map(([time, tone, body, under, times], id) => ({ id, time, tone, body, under, end: times > 1 ? '×' + times : '', level: tone ? status(tone, tone === 'bad' ? 'Error' : 'Warning') : html`<span class="u-soft">Info</span>`, more: html`${u.facts([['Level', tone || 'info']])}${tone ? button({ label: 'Ask Assist', icon: 'spark', small: true }) : ''}` })) }),
});
const SERVICES = ROUTES.map(r => r.service);
const edit = () => l.editPage({
  id: 'g-form', trail: [{ to: 'list', label: 'Routes' }], title: 'api', sideLabel: 'Test an address', tabs: { label: 'Route api', on: 'edit', items: [{ to: 'edit', label: 'Settings' }, { to: 'log', label: 'History' }, { to: 'visitors', label: "Who's requesting" }] },
  body: html`${l.stages({ label: 'Path of a request', items: [
    { id: 'in', icon: 'door', title: 'Arrives on', body: u.chips({ id: 'g-ep', label: 'Entry points', value: ['websecure'], options: [['websecure', 443], ['web', 80], ['postgres', 5432]].map(([value, port]) => ({ value, label: value, note: 'port ' + port })) }) },
    { id: 'match', icon: 'route', title: 'Matches', body: html`${l.fields([u.text({ id: 'g-host', label: 'Domain', value: 'api.example.com' }), u.select({ id: 'g-paths', label: 'Paths', value: 'prefix', options: [{ value: 'any', label: 'Any path' }, { value: 'prefix', label: 'Starts with' }, { value: 'exact', label: 'Exactly' }] }), u.text({ id: 'g-path', label: 'Path', value: '/v1' })])}${l.row([button({ label: 'Condition', icon: 'plus', small: true }), button({ label: 'Address', icon: 'plus', small: true }), button({ label: 'Write by hand', small: true })])}${u.rule('Host(`api.example.com`) && PathPrefix(`/v1`)')}` },
    { id: 'tls', icon: 'lock', title: 'HTTPS', body: html`${u.chips({ id: 'g-tls', label: 'HTTPS', one: true, value: 'file', options: [{ value: 'le', label: "Let's Encrypt" }, { value: 'file', label: 'Uploaded certificate' }, { value: 'off', label: 'Off' }] })}${u.select({ id: 'g-rules', label: 'TLS rules', options: ['default: TLS 1.2 or newer', 'modern: TLS 1.3 or newer'] })}` },
    { id: 'mw', icon: 'mw', title: 'Goes through', body: html`${u.list({ id: 'g-chain', label: 'Middlewares, in order', items: [{ id: 'rate-limit', label: 'rate-limit', note: 'Rate limit' }] })}${u.select({ id: 'g-add', aria: 'Add a middleware', placeholder: 'Add a middleware', options: ['compress', SEC, SIGN] })}` },
    { id: 'out', icon: 'serv', title: 'Answered by', body: html`${u.select({ id: 'g-svc', aria: 'Service', value: 'api', options: [...new Set(SERVICES)] })}${u.pairs([{ label: html`<code>http://api-1:7002</code>`, note: status('ok', 'Up') }, { label: html`<code>http://api-2:7003</code>`, note: status('bad', 'Down') }])}` },
  ].map(x => ({ ...x, passed: true })) })}${u.text({ id: 'g-prio', label: 'Priority', number: true, short: true, placeholder: 'Automatic (44)' })}${u.more({ label: 'Advanced YAML', body: u.area({ id: 'g-yaml', aria: 'Advanced YAML', mono: true, placeholder: 'Settings that have no field here' }) })}`,
  save: u.saveBar({ save: 'Save route', to: 'list', remove: 'Delete route' }),
  side: html`${u.section({ title: 'Test an address', body: html`${u.text({ id: 'g-test', aria: 'Web address', value: 'https://api.example.com/v1/' })}${u.more({ label: 'Request details', body: u.text({ id: 'g-method', label: 'Method', value: 'GET' }) })}<div>${status('good', 'api answers')}</div>` })}${u.more({ label: 'Generated YAML', body: u.block({ id: 'g-gen', label: 'Generated YAML', body: 'http:\n  routers:\n    api:' }) })}`,
});
const review = () => l.editPage({
  id: 'g-review', trail: [{ to: 'notices', label: 'Notifications' }], title: 'Review changes',
  body: [u.changes({ id: 'c1', title: 'Route photos', note: 'edited by Sam', end: button({ label: 'Discard', small: true }), rows: [{ label: 'Middlewares', before: [SEC], after: [SEC, 'compress'] }, { label: 'Priority', after: '50' }] }), u.changes({ id: 'c2', title: 'Middleware rate-limit', note: 'edited by Sam', end: button({ label: 'Discard', small: true }), rows: [{ label: 'Extra requests allowed in a burst', before: '40', after: '60' }] })],
  save: u.saveBar({ save: 'Apply 2 changes', cancel: 'Keep for later', to: 'overview' }),
});
const notices = () => l.listPage({ title: 'Notifications', body: u.notices({ items: [{ id: 'n0', title: '2 changes to review', body: 'Not live until you apply', to: 'review' }, { id: 'n1', tone: 'bad', title: "wiki isn't working", body: 'Service wiki-old is missing', to: 'edit' }, { id: 'n2', tone: 'warn', title: 'api has a server down', body: '1 of 2 servers down', to: 'edit' }, { id: 'n3', tone: 'warn', title: 'api.example.com expires in 11 days', body: 'Uploaded certificate', to: 'edit' }] }) });
const visitors = () => l.listPage({
  title: "Who's requesting photos", trail: [{ to: 'list', label: 'Routes' }], here: 'photos', tabs: { label: 'Route photos', on: 'visitors', items: [{ to: 'edit', label: 'Settings' }, { to: 'log', label: 'History' }, { to: 'visitors', label: "Who's requesting" }] },
  filters: [u.segments({ id: 'g-by', label: 'Group by', value: 'address', options: [{ value: 'address', label: 'Address' }, { value: 'app', label: 'App' }] })], range: range('g-seen', [RANGES[0], RANGES[1], RANGES[3]]),
  body: l.sides({
    main: u.ranking({ label: 'Visitors, busiest first', items: [['192.168.1.14', 18141, 'Python script, Your network', 25], ['203.0.113.58', 9483, 'Immich on Android', 27], ['192.168.1.31', 6185, 'git, Your network', 9], ['198.51.100.7', 4123, 'Safari on iOS', 12]].map(([label, value, note, bad], id) => ({ id, label, mono: true, value, text: number(value), note, aside: bad + ' errors', asideTone: 'bad', act: 'none', on: !id })) }),
    side: html`<h2 class="u-mono">192.168.1.14</h2>${u.facts([['App', 'Python script'], ['Requests', '18,141'], ['Errors', '25']])}<h3>Most requested</h3>${u.lines([['/api/timeline/buckets', html`<span class="u-soft">200</span>`, '9,071'], ['/login', html`<span class="u-soft">200</span>`, '4,535'], ['/robots.txt', html`<span class="u-tone u-t-warn">404</span>`, '2,721']])}`,
  }),
});
const SETTINGS = [
  ['Sign-in', 'lock', [['People', '3 people'], ['Passkeys', '1 passkey'], ['Phones', '2 phones'], ['Sessions', '3 signed in'], ['Sign-in rules', '45 failed sign-ins']]],
  ['Traefik', 'route', [['Route policies', '2 policies'], ['Plugins', '0 on'], ['Request counts', 'On'], ['Restart Traefik', 'Running']]],
  ['Manager', 'gear', [['Display', '90%'], ['Alerts', '2 webhooks'], ['History', '1 year'], ['Assist', 'Off'], ['Updates', '2 updates']]],
].map(([title, icon, items]) => ({ title, icon, items: items.map(([label, value]) => ({ label, value, to: 'setting' })) }));
const settings = () => l.indexPage({ title: 'Settings', groups: SETTINGS });
const people = () => l.settingPage({
  trail: [{ to: 'index', label: 'Settings' }], title: 'People', add: { label: 'Add person', act: 'none' },
  body: u.table({ id: 'g-people', label: 'People', columns: [{ id: 'name', label: 'Name' }, { id: 'role', label: 'Role' }, { id: 'with', label: 'Signs in with' }, { id: 'seen', label: 'Last active' }, { id: 'act', label: 'Actions', act: true }], rows: [['Sam', 'Password and TOTP, 1 passkey', 'Active now'], ['Kim', 'Password and TOTP', 'Yesterday'], ['Alex', '', 'Never']].map(([who, how, seen], i) => ({ id: who, under: who.toLowerCase() + '@example.com', cells: [who, i ? u.select({ id: 'g-role-' + i, aria: 'Role for ' + who, options: ['Viewer', 'Admin'] }) : 'Admin', how || html`<span class="u-soft">Not set up yet</span>`, seen, u.buttons(button({ label: 'New link', small: true }), i ? button({ label: 'Remove', small: true, sure: 'Confirm' }) : '')] })) }),
});
const ME = { name: 'Sam', note: 'Admin', items: [{ label: 'People', to: 'setting' }, { label: 'Sessions', to: 'setting' }, { label: 'Sign out', act: 'none' }] };
const phoneMenu = () => l.menuPage({ items: [{ label: 'Middlewares', icon: 'mw', to: 'list' }, { label: 'Certificates', icon: 'cert', to: 'list' }, { label: 'Notifications', icon: 'belli', count: 4, of: 'notifications', to: 'notices' }, { label: 'Settings', icon: 'gear', to: 'index' }], me: { ...ME, end: button({ label: 'Sign out', small: true }) } });
const gate = () => l.gatePage({ title: 'Sign in', quiet: true, body: html`${button({ label: 'Sign in with a passkey', icon: 'lock', kind: 'main' })}${u.divider('or use a password')}<form novalidate>${u.text({ id: 'g-user', label: 'Email or username' })}${u.secret({ id: 'g-pass', label: 'Password' })}${button({ label: 'Continue', type: 'submit' })}</form>` });
const waiting = () => l.listPage({ title: 'Services', add: { label: 'Add service', act: 'none' }, body: u.loading({ rows: 6, label: 'Loading services' }) });
const nothing = () => l.listPage({ title: 'Services', add: { label: 'Add service', act: 'none' }, body: u.empty({ title: 'No services yet.', act: button({ label: 'Add service' }) }) });

const NAV = [['overview', 'Overview', 'home'], ['list', 'Routes', 'route'], ['services', 'Services', 'serv'], ['middlewares', 'Middlewares', 'mw'], ['certificates', 'Certificates', 'cert'], ['log', 'Logs', 'logs']].map(([to, label, icon]) => ({ to, label, icon }));
const inside = (on, body) => l.panelFrame({
  on, body, items: NAV, find: 'none', me: ME,
  end: [{ to: 'notices', label: 'Notifications', icon: 'belli', count: 4, of: 'notifications' }, { to: 'index', label: 'Settings', icon: 'gear' }],
  tabs: [...[0, 1, 2, 5].map(i => NAV[i]), { to: 'menu', label: 'Menu', icon: 'bars', alert: '4 notifications', covers: ['menu', 'index', 'notices', 'middlewares', 'certificates'] }],
});

export const pick = id => { S.selected = S.selected === id ? '' : id; };
export const LAYOUTS = {
  overview: { title: 'Overview', use: 'The first screen', screen: () => inside('overview', overview()) },
  list: { title: 'List', use: 'Routes, Services, Middlewares, Certificates', screen: () => inside('list', routes()) },
  log: { title: 'List, as a log', use: 'Logs', screen: () => inside('log', logs()) },
  notices: { title: 'List, as notices', use: 'Notifications', screen: () => inside('notices', notices()) },
  visitors: { title: 'List beside a detail', use: "Who's requesting", screen: () => inside('list', visitors()) },
  edit: { title: 'Editor', use: 'Route, service, middleware, certificate', screen: () => inside('list', edit()) },
  review: { title: 'Editor, as a review', use: 'Review changes', screen: () => inside('notices', review()) },
  index: { title: 'Cards', use: 'Settings', screen: () => inside('index', settings()) },
  setting: { title: 'Single setting', use: 'Every page inside Settings', screen: () => inside('index', people()) },
  menu: { title: 'Phone menu', use: 'What the bottom bar leaves out', screen: () => inside('menu', phoneMenu()) },
  gate: { title: 'Sign-in', use: 'Sign-in, code, account setup', screen: gate },
  loading: { title: 'Waiting', use: 'Any list before its data arrives', screen: () => inside('services', waiting()) },
  empty: { title: 'Nothing yet', use: 'Any list with no rows', screen: () => inside('services', nothing()) },
};
