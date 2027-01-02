import * as u from '../ui.js';
import { LAYOUTS } from './layouts.js';
const { html, button, status, tag } = u;

const APPS = ['photos', 'git', 'vault', 'media', 'wiki', 'cloud', 'mail', 'feeds', 'books', 'music', 'notes', 'status'];
const ROUTES = APPS.map((n, i) => ({ id: n, host: `${n}.example.com`, service: ['immich', 'forgejo', 'vaultwarden', 'jellyfin', 'wikijs', 'nextcloud', 'stalwart', 'miniflux', 'kavita', 'navidrome', 'memos', 'gatus'][i], hits: [18204, 9120, 2210, 41833, 812, 6050, 1544, 377, 96, 2904, 0, 15210][i], level: n === 'cloud' ? 'warn' : n === 'books' ? 'bad' : 'ok', why: n === 'cloud' ? '1 of 2 servers down' : 'The service does not exist' }));
const S = { q: '', levels: [], sort: { by: 'name', dir: 1 }, page: 1, chosen: [], chain: ['sign-in', 'security-headers', 'compress'], servers: [{ id: 's1', url: 'http://10.0.0.5:8080' }, { id: 's2', url: 'http://10.0.0.6:8080' }], stat: 'requests', n: 3, look: { zoom: '90', contrast: '', motion: '' }, layout: 'overview', device: 'desktop' };
const NOTES = { 'sign-in': 'Password', 'security-headers': 'Security headers', compress: 'Compress', 'rate-limit': 'Rate limit' };
const LEVELS = { ok: 'Working', warn: 'Warning', bad: 'Not working' };

const routes = () => {
  const { rows, page } = u.slice(ROUTES.filter(r => !S.levels.length || S.levels.includes(r.level)), { q: S.q, text: r => `${r.id} ${r.host} ${r.service}`, sort: S.sort, value: (r, k) => ({ name: r.id, service: r.service, hits: r.hits })[k], page: S.page, size: 6 });
  return u.table({ id: 'routes', label: 'Routes', of: 'route', sort: S.sort, pick: true, chosen: S.chosen, page,
    bulk: button({ label: 'Delete', small: true, kind: 'danger', act: 'bulk' }),
    empty: u.empty({ title: 'No routes match', act: button({ label: 'Clear filters', act: 'clear' }) }),
    columns: [{ id: 'name', label: 'Route', sort: true }, { id: 'host', label: 'Address' }, { id: 'service', label: 'Service', sort: true }, { id: 'hits', label: 'Requests', sort: true, num: true }, { id: 'act', label: 'Actions', act: true }],
    rows: rows.map(r => ({ id: r.id, name: r.id, to: 'data', tone: r.level === 'ok' ? '' : r.level, under: r.level === 'ok' ? '' : status(r.level, r.why), cells: [r.id, r.host, r.service, r.hits.toLocaleString(), u.menu({ id: 'm-' + r.id, label: 'Actions for ' + r.id, small: true, items: [{ label: 'Edit', icon: 'edit', act: 'said', data: { say: 'Edit ' + r.id } }, { label: 'Copy address', icon: 'copy', act: 'said', data: { say: 'Copied ' + r.host } }, '-', { label: 'Delete', icon: 'bin', tone: 'bad', act: 'gone', data: { name: r.id } }] })] })) });
};
const chain = () => u.list({ id: 'chain', label: 'Middlewares, in order', items: S.chain.map(id => ({ id, label: id, note: NOTES[id] })), add: S.chain.length < 4 ? 'Add middleware' : '' });
const servers = () => u.list({ id: 'servers', label: 'Servers', move: false, least: 1, add: 'Add server', items: S.servers.map((s, i) => ({ id: s.id, name: 'server ' + (i + 1), body: u.text({ id: 'url-' + s.id, label: 'Server ' + (i + 1), bare: true, value: s.url, mono: true, placeholder: 'http://10.0.0.5:8080', data: { server: s.id } }) })) });
const stats = () => u.stats([{ id: 'requests', label: 'Requests', value: '98,360' }, { id: 'errors', label: 'Server errors', value: '0.4%', note: 'Up from 0.1%', tone: 'warn' }, { id: 'time', label: 'Average response', value: '84', unit: 'ms' }].map(x => ({ ...x, act: 'stat', data: { id: x.id }, on: S.stat === x.id })));
const HOURS = [310, 280, 190, 120, 90, 140, 260, 420, 610, 700, 680, 640];
const hourly = () => u.bars({ id: 'hourly', label: 'Requests per hour', ends: ['12 hours ago', 'now'], items: HOURS.map((value, i) => ({ value, text: `${i === 11 ? 'Latest hour' : 11 - i + ' hours ago'}: ${value} requests` })) });
const flow = () => u.flow({ id: 'flow', columns: [{ label: 'Entry point' }, { label: 'Route', end: 'Requests' }, { label: 'Middlewares', fold: true }, { label: 'Service' }], lanes: [
  { id: 'a', cells: [u.node({ label: 'websecure', note: 'Port 443', name: 'e-websecure' }), html`<ul class="u-nodes"><li>${u.node({ label: 'photos', note: 'photos.example.com', end: '4,210', to: 'data', line: 'photos', from: ['e-websecure'], via: 'm-a', into: 's-immich' })}</li><li>${u.node({ label: 'cloud', note: 'cloud.example.com', end: '920', tone: 'warn', under: status('warn', 'Server down'), to: 'data', line: 'cloud', from: ['e-websecure'], via: 'm-a', into: 's-nextcloud' })}</li></ul>`, u.node({ body: html`<ol class="u-steps"><li><a href="#data">sign-in</a></li><li>${u.icon('chev', 's')}<a href="#data">compress</a></li></ol>`, name: 'm-a' }), html`<ul class="u-nodes"><li>${u.node({ label: 'immich', note: '2 servers', name: 's-immich' })}</li><li>${u.node({ label: 'nextcloud', note: 'Server down', tone: 'warn', name: 's-nextcloud' })}</li></ul>`] },
  { id: 'b', cells: ['', html`<ul class="u-nodes"><li>${u.node({ label: 'git', note: 'git.example.com', end: '388', to: 'data', line: 'git', from: ['e-websecure'], into: 's-forgejo' })}</li></ul>`, '', html`<ul class="u-nodes"><li>${u.node({ label: 'forgejo', note: '1 server', name: 's-forgejo' })}</li></ul>`] },
] });

const demo = (title, body, all) => html`<div class="demo${all ? ' whole' : ''}"><h3>${title}</h3>${body}</div>`;
const COLOURS = [['bg', 'Page'], ['nav', 'Sidebar and fields'], ['panel', 'Raised surface'], ['raise', 'Hover and selected'], ['line', 'Divider'], ['edge', 'Control border'], ['soft', 'Second text'], ['ink', 'Text'], ['key', 'Main action, selection'], ['warn', 'Warning'], ['bad', 'Not working'], ['add', 'Added, in Review']];
const SPACES = [['s-1', '0.25rem', 'Icon to its label'], ['s-2', '0.5rem', 'Buttons in a row'], ['s-3', '0.75rem', 'Inside a control'], ['s-4', '1rem', 'Fields in a form'], ['s-5', '1.5rem', 'Blocks on a page'], ['s-6', '2rem', 'Groups of blocks'], ['s-7', '3rem', 'Columns side by side']];
const WIDTHS = [['w-side', '14rem', 'Sidebar'], ['w-aside', '19.5rem', 'Column beside an editor'], ['w-reading', '42rem', 'A single setting'], ['w-page', '96rem', 'The widest a page gets']];
const ruler = (list, of) => html`<div class="scale">${list.map(([name, size, use]) => html`<code>${name}</code><span>${use}</span><i style="width:${of ? parseFloat(size) / of * 100 + '%' : size}"></i>`)}</div>`;
const SCREENS = [
  ['Overview', 'Overview', 'stats, segments, bars, flow, ranking'],
  ['List', 'Routes, Services, Middlewares, Certificates', 'search, chips, table, menu'],
  ['List, as a log', "Logs, Who's requesting", 'search, segments, entries, ranking'],
  ['Editor', 'Route, service, middleware, certificate and TLS rules, Review changes', 'stages, fields, list, code, save bar'],
  ['Index', 'Settings, and Menu on a phone', 'links'],
  ['Single setting', 'People, Passkeys, Phones, Sessions, Failed sign-ins, Policies, Plugins, Restart, Display, Alerts, Assist, Updates', 'toggles, fields, table, note'],
  ['Sign-in', 'Sign-in, code, account setup', 'fields, buttons'],
];
const device = () => { const phone = S.device === 'phone'; return html`<div class="show" data-on="${S.device}"><iframe title="${LAYOUTS[S.layout].title} layout on a ${S.device}" src="screen.html#${S.layout}" width="${phone ? 390 : 1280}" height="${phone ? 780 : 800}"></iframe></div>`; };
const fit = () => { const box = document.querySelector('.show'), frame = box?.firstElementChild; if (!frame) return; const k = S.device === 'phone' ? Math.min(1, box.clientWidth / 390) : box.clientWidth / 1280; frame.style.transform = `scale(${k})`; box.style.height = frame.height * k + 2 + 'px'; };
const SYSTEM = [
  ['layouts', 'Layouts', () => [
    html`<div class="whole u-stack"><div class="filters">${u.select({ id: 'layout', label: 'Layout', bare: true, value: S.layout, options: Object.entries(LAYOUTS).map(([value, x]) => ({ value, label: `${x.title}: ${x.use}` })) })}${u.segments({ id: 'device', label: 'Screen', value: S.device, options: [{ value: 'desktop', label: 'Desktop' }, { value: 'phone', label: 'Phone' }] })}</div><div id="showbox">${device()}</div></div>`,
    demo('Every screen uses one of these', u.table({ id: 'screens', label: 'Screens and their layouts', columns: [{ id: 'l', label: 'Layout' }, { id: 's', label: 'Screens' }, { id: 'c', label: 'Made of' }], rows: SCREENS.map(cells => ({ id: cells[0], cells })) }), true),
  ]],
  ['base', 'Colour, size and type', () => [
    demo('Colours', html`<div class="swatches">${COLOURS.map(([name, use]) => html`<div><i style="background:var(--${name})"></i><b>${name}</b><span class="u-hint">${use}</span></div>`)}</div>`, true),
    demo('Space', ruler(SPACES)), demo('Widths', ruler(WIDTHS, 96)),
    demo('Type', html`<div class="types">${[['font-size:1.6rem;font-weight:800;line-height:1.12', 'Page heading', '1.6'], ['font-size:1.2rem;font-weight:700', 'Section heading', '1.2'], ['', 'Body text and values', '1'], ['font-weight:600', 'Labels and buttons', '1'], ['font-size:.94rem;color:var(--soft)', 'Hints', '0.94'], ['font-family:var(--mono);font-size:.92rem', 'http://10.0.0.5:8080', '0.92']].map(([style, text, size]) => html`<div><span style="${style}">${text}</span><span class="u-soft u-num">${size}rem</span></div>`)}</div>`),
    demo('Corners and height', u.facts([['Controls, rows', '6px'], ['Menus, panels', '10px'], ['Control height', '2.75rem, and never under 44px on touch'], ['Small control', '2.1rem, and never under 36px on touch']])),
  ]],
];
const SECTIONS = [
  ...SYSTEM,
  ['actions', 'Actions', () => [
    demo('Buttons', u.buttons(button({ label: 'Save route', kind: 'main' }), button({ label: 'Cancel' }), button({ label: 'Add route', icon: 'plus' }), button({ label: 'More options', kind: 'quiet' }))),
    demo('Two presses to delete, without moving', u.buttons(button({ label: 'Delete route', kind: 'danger', sure: 'Press to confirm', act: 'said', data: { say: 'Route deleted' } }), button({ label: 'Remove phone', icon: 'x', sure: 'Remove?', act: 'said', data: { say: 'Phone removed' } }))),
    demo('Working, switched on, and unavailable with the reason', u.buttons(button({ label: 'Check for updates', act: 'slow' }), button({ label: 'Code', icon: 'code', pressed: false, act: 'press' }), button({ label: 'Restart Traefik', off: 'Only admins can restart Traefik' }))),
    demo('Icon buttons and a menu', u.buttons(button({ label: 'Edit', icon: 'edit', only: true }), button({ label: 'Copy', icon: 'copy', only: true, kind: 'quiet' }), button({ label: 'Zoom out', icon: 'down', only: true, off: 'Already at 30 days' }), u.menu({ id: 'm-demo', label: 'Route actions', showLabel: true, icon: 'route', kind: 'plain', items: [{ label: 'Edit', icon: 'edit', act: 'said', data: { say: 'Edit' } }, { label: 'Test an address', icon: 'look', act: 'said', data: { say: 'Test' } }, { label: 'Move', icon: 'right', off: 'This route is read-only' }, '-', { label: 'Delete', icon: 'bin', tone: 'bad', act: 'gone', data: { name: 'photos' } }] }))),
  ]],
  ['fields', 'Fields', () => [
    demo('Text', html`<div class="u-stack">${u.text({ id: 'f1', label: 'Route name', value: 'photos' })}${u.text({ id: 'f2', label: 'Priority', optional: true, number: true, short: true, placeholder: 'Automatic (38)' })}${u.text({ id: 'f3', label: 'Requests a second', number: true, short: true, value: '100', unit: 'a second' })}</div>`),
    demo('Mistakes', html`<div class="u-stack">${u.text({ id: 'f4', label: 'Domain', value: 'photos.example,com', error: 'Domains can\'t contain a comma.' })}${u.select({ id: 'f5', label: 'Service', placeholder: 'Choose a service', options: ['immich', 'forgejo'], error: 'Choose a service.' })}</div>`),
    demo('Secret, copyable and search', html`<div class="u-stack">${u.secret({ id: 'f6', label: 'API key', value: 'not-a-real-key' })}${u.text({ id: 'f7', label: 'Setup link', fixed: true, mono: true, copy: true, value: 'https://panel.example.com/#setup-4f9a' })}${u.search({ id: 'f8', label: 'Search routes', value: 'git' })}</div>`),
    demo('Longer text and files', html`<div class="u-stack">${u.area({ id: 'f9', label: 'Allowed addresses', hint: 'One on each line.', mono: true, rows: 3, value: '10.0.0.0/8\n192.168.0.0/16' })}${u.file({ id: 'f10', label: 'Certificate file', accept: '.pem,.crt,.cer' })}</div>`),
    demo('Code', u.code({ id: 'f11', label: 'Middleware settings', lines: 6, value: 'headers:\n  stsSeconds: 31536000\n  frameDeny: true\n  customResponseHeaders:\n    X-Robots-Tag: noindex' }), true),
  ]],
  ['choices', 'Choices', () => [
    demo('Pick one, with search', u.combo({ id: 'c1', label: 'Service', value: 'immich', options: [{ value: 'immich', label: 'immich', note: '2 servers', group: 'Web' }, { value: 'forgejo', label: 'forgejo', note: '1 server', group: 'Web' }, { value: 'jellyfin', label: 'jellyfin', note: '1 server', group: 'Web' }, { value: 'api@internal', label: 'api@internal', note: 'Part of Traefik', group: 'Built in' }] })),
    demo('Pick several', u.combo({ id: 'c2', label: 'Routes', many: true, value: ['photos', 'git'], placeholder: 'Add a route', options: ROUTES.map(r => ({ value: r.id, label: r.id, note: r.host })) })),
    demo('Suggestions, or type your own', u.combo({ id: 'c3', label: 'Model', free: true, value: 'claude-sonnet-5-6', options: ['claude-opus-5-6', 'claude-sonnet-5-6', 'claude-haiku-5-5'] })),
    demo('Time range', u.segments({ id: 'c4', label: 'Time shown', value: '24h', options: [['1h', 'Last 1 hour'], ['24h', 'Last 24 hours'], ['72h', 'Last 72 hours'], ['7d', 'Last 7 days'], ['30d', 'Last 30 days']].map(([value, long]) => ({ value, label: value, long })) })),
    demo('Switches and checkboxes', html`<div>${u.toggle({ id: 'c5', label: 'Use policies', on: true })}${u.toggle({ id: 'c6', label: 'Assist' })}${u.check({ id: 'c7', label: 'Keep each visitor on the same server', on: true })}${u.check({ id: 'c8', label: 'Remove my phones too', off: true })}</div>`),
    demo('One of a few', u.choices({ id: 'c9', label: 'HTTPS', value: 'le', options: [{ value: 'le', label: 'Automatic', note: "Let's Encrypt" }, { value: 'file', label: 'Uploaded certificate' }, { value: 'off', label: 'Off' }] })),
    demo('Order', html`<div id="chainbox">${chain()}</div>`),
    demo('Repeating fields', html`<div id="serverbox">${servers()}</div>`),
  ]],
  ['data', 'Data', () => [
    demo('Table', html`<div class="filters">${u.search({ id: 'rq', label: 'Search routes' })}${u.chips({ id: 'rl', label: 'Status', options: Object.entries(LEVELS).map(([value, label]) => ({ value, label, count: ROUTES.filter(r => r.level === value).length })) })}</div><div id="routebox">${routes()}</div>`, true),
    demo('Figures that switch a graph', html`<div id="statbox">${stats()}</div>`, true),
    demo('Ranking', u.ranking({ label: 'Busiest routes', items: [...ROUTES].sort((a, b) => b.hits - a.hits).slice(0, 4).map(r => ({ label: r.id, value: r.hits, to: 'data' })) })),
    demo('Ranking that opens', u.ranking({ label: 'Visitors', unit: 'requests', items: [{ id: 'v1', label: '203.0.113.7', value: 1200, note: 'Chrome on Windows', body: 'Most requested: /' }, { id: 'v2', label: '198.51.100.2', value: 300, note: 'curl', aside: '12 errors', body: 'Most requested: /missing' }] })),
    demo('Bar chart', html`<div id="barbox">${hourly()}</div>`),
    demo('Log', u.entries({ label: 'Log', items: [{ id: 'l1', tone: 'bad', time: '10:42:07', body: html`${status('bad', 'Error')} Unable to obtain a certificate`, under: 'acme: error 400', more: u.facts([['Provider', 'letsencrypt']]) }, { id: 'l2', tone: 'warn', time: '10:41:30', body: html`${status('warn', 'Warning')} Server cloud is down`, more: u.facts([['Service', 'cloud']]) }, { id: 'l3', time: '10:40:02', body: 'Configuration loaded', more: u.facts([['Files', '4']]) }] })),
    demo('Flow', flow(), true),
    demo('Path of a request', u.path({ label: 'Path of a request', steps: [{ note: 'Arrives on', label: 'websecure, port 443' }, { note: 'Matches', label: 'books.example.com' }, { note: 'Password', label: 'sign-in' }, { note: 'This service does not exist', label: 'kavita', bad: true }] })),
    demo('Facts', u.facts([['Covers', '*.example.com'], ['Issuer', "Let's Encrypt"], ['Expires', html`In 61 days ${u.meter({ label: '61 of 90 days left', value: 61, max: 90 })}`]])),
    demo('Status, tags and counts', html`<div class="u-stack"><div class="u-row">${status('ok', 'Up')}${status('warn', '1 of 2 down')}${status('bad', 'Down')}${status('wait', 'First check pending')}</div><div class="u-row">${tag('New, not applied', { tone: 'new' })}${tag('Read-only', { icon: 'lock' })}${tag('TCP')}${u.count(3, 'notifications')}${u.key('Ctrl', 'K')}</div></div>`),
    demo('Changes', html`<div class="u-stack">${u.change({ label: 'Address', before: 'photos.example.com', after: 'pictures.example.com' })}${u.diff([[' ', 'routers:'], [' ', '  photos:'], ['-', '    rule: Host(`photos.example.com`)'], ['+', '    rule: Host(`pictures.example.com`)'], [' ', '    service: immich']])}</div>`, true),
  ]],
  ['feedback', 'Feedback', () => [
    demo('Messages in the page', html`<div class="u-stack">${u.note({ tone: 'warn', title: 'This route serves this page.', body: 'If you lose access, the change is undone after 60 seconds.' })}${u.note({ body: 'Request counts are off.', act: button({ label: 'Turn on', small: true }) })}</div>`),
    demo('Mistakes in a form', html`<div class="u-note u-t-bad">${u.icon('bad')}<div><b>2 fields need fixing</b><ul><li><a href="#f4" data-jump="f4">Domains can't contain a comma.</a></li><li><a href="#f5" data-jump="f5">Choose a service.</a></li></ul></div></div>`),
    demo('Pop-up messages', u.buttons(button({ label: 'Saved', act: 'said', data: { say: 'Route saved.' } }), button({ label: 'With undo', act: 'undo' }), button({ label: 'Failed', act: 'fail' }))),
    demo('Questions that need an answer', u.buttons(button({ label: 'Restart Traefik', act: 'ask' }))),
    demo('Waiting', html`<div class="u-stack">${u.loading({ rows: 2 })}${u.progress({ label: 'Pulling the new image', value: 62 })}${u.progress({ label: 'Restarting Traefik' })}</div>`),
    demo('Nothing here', u.empty({ title: 'No services yet', act: button({ label: 'Add service', icon: 'plus', kind: 'main' }) })),
  ]],
  ['navigation', 'Getting around', () => [
    demo('Page heading', html`<div>${u.crumbs([{ to: 'navigation', label: 'Routes' }], 'photos')}<div class="u-head"><b class="big">Edit photos</b>${button({ label: "Who's requesting" })}</div></div>`),
    demo('Search everything', u.buttons(button({ label: 'Search', icon: 'look', act: 'find' }), u.key('Ctrl', 'K'))),
    demo('Tabs', u.tabs({ id: 'tabs', label: 'Log', items: [{ id: 'traefik', label: 'Traefik', body: 'Traefik log' }, { id: 'requests', label: 'Requests', body: 'Request log' }, { id: 'failed', label: 'Failed', count: 2, body: 'Failed requests' }] })),
    demo('Panel from a button', html`<div>${button({ label: 'Notifications', icon: 'belli', panel: 'p-demo', count: 3 })}${u.panel({ id: 'p-demo', title: 'Notifications', wide: true, body: u.notices({ items: [{ tone: 'new', icon: 'wait', title: '2 pending changes', to: 'feedback', label: 'Review', main: true }, { tone: 'bad', title: 'broken is not working properly', body: 'The service nowhere does not exist.' }, { tone: 'warn', title: 'cloud: 1 of 2 servers down', body: 'Since 14:20', to: 'data', label: 'Open cloud' }] }) })}</div>`),
    demo('Account menu', html`<div>${u.account({ id: 'acc', name: 'Sam Reed', note: 'Admin', side: 'below', items: [{ label: 'People and sign-in', icon: 'ppl', to: 'fields' }, { label: 'Sign out', icon: 'door', act: 'said', data: { say: 'Signed out.' } }] })}</div>`),
    demo('Name and logo', u.brand({ label: 'Traefik Manager', mark: u.icon('route'), to: 'navigation' })),
    demo('Bar above the page', html`<div>${u.banner({ body: html`<b>Can you still use this page?</b> The change is undone in 48 seconds unless you keep it.`, acts: u.buttons(button({ label: 'Keep changes', kind: 'main' }), button({ label: 'Undo now' })) })}</div>`, true),
    demo('Divider', u.divider('or use a password')),
    demo('Folded details', u.more({ label: 'Advanced YAML', body: u.block({ id: 'yml', label: 'YAML', body: 'photos:\n  rule: Host(`photos.example.com`)\n  service: immich' }) })),
    demo('Save bar', html`<div>${u.saveBar({ save: 'Save route', remove: 'Delete route' })}</div>`),
  ]],
];

const side = () => html`<aside id="side" aria-label="Page"><b>Traefik Manager design system</b>${u.nav({ label: 'Sections', on: S.at, items: SECTIONS.map(([to, label]) => ({ to, label })) })}<div class="look">${u.select({ id: 'zoom', label: 'Zoom', value: S.look.zoom, options: ['80', '90', '100', '115', '130'].map(v => ({ value: v, label: v + '%' })) })}<div>${u.toggle({ id: 'contrast', label: 'Stronger contrast' })}${u.toggle({ id: 'motion', label: 'Less motion' })}</div></div></aside>`;
document.getElementById('page').innerHTML = html`${side()}<main tabindex="-1"><h1 class="u-hide">Traefik Manager design system</h1>${SECTIONS.map(([id, title, body]) => html`<section id="${id}" aria-labelledby="${id}-h"><h2 id="${id}-h">${title}</h2><div class="set">${body()}</div></section>`)}</main>`;

const draw = (id, view) => u.patch(document.getElementById(id), view());
const redraw = () => draw('routebox', routes);
const on = (type, fn) => document.addEventListener(type, fn);
const wait = ms => new Promise(r => setTimeout(r, ms));
const ACT = {
  said: b => u.toast(b.dataset.say), slow: b => u.work(b, async () => { await wait(1500); u.toast('Everything is up to date.'); }),
  press: b => b.setAttribute('aria-pressed', b.getAttribute('aria-pressed') !== 'true'),
  gone: b => u.toast(b.dataset.name + ' deleted.', { label: 'Undo', run: () => u.toast(b.dataset.name + ' is back.') }),
  undo: () => u.toast('3 changes applied.', { label: 'Undo', run: () => u.toast('Undone.') }), fail: () => u.toast("Traefik can't be reached.", { tone: 'bad' }),
  ask: async () => { if (await u.ask({ title: 'Restart Traefik?', body: 'Your sites stop answering for a few seconds.', yes: 'Restart' })) u.toast('Traefik is running again.'); },
  stat: b => { S.stat = b.dataset.id; draw('statbox', stats); }, clear: () => { S.q = ''; S.levels = []; document.getElementById('rq').value = ''; document.querySelectorAll('[id^=rl-]').forEach(x => { x.checked = false; }); redraw(); document.getElementById('rq').focus(); },
  bulk: () => { u.toast(S.chosen.length + ' deleted.', { label: 'Undo', run: () => u.toast('They are back.') }); S.chosen = []; redraw(); },
  find: () => u.finder({ label: 'Search routes, services and pages', items: [...SECTIONS.map(([to, label]) => ({ label, note: 'Page', to })), ...ROUTES.map(r => ({ label: r.id, note: 'Route', words: r.host, icon: 'route', to: 'data' }))] }),
};
on('click', ev => { const b = ev.target.closest('[data-a]'); if (b) ACT[b.dataset.a]?.(b); });
on('submit', ev => ev.preventDefault());
on('input', ev => {
  const t = ev.target;
  if (t.id === 'layout') { S.layout = t.value; draw('showbox', device); fit(); }
  if (t.name === 'device') { S.device = t.value; draw('showbox', device); fit(); }
  if (t.id === 'rq') { S.q = t.value; S.page = 1; redraw(); }
  if (t.id.startsWith('rl-')) { S.levels = [...document.querySelectorAll('[id^=rl-]:checked')].map(x => x.value); S.page = 1; redraw(); }
  if (t.dataset.server) S.servers.find(s => s.id === t.dataset.server).url = t.value;
  if (['zoom', 'contrast', 'motion'].includes(t.id)) { const v = t.id === 'zoom' ? t.value : t.checked ? t.id === 'contrast' ? 'more' : 'less' : ''; v ? document.documentElement.dataset[t.id] = v : delete document.documentElement.dataset[t.id]; }
});
on('ui-sort', ev => { S.sort = ev.detail; S.page = 1; redraw(); });
on('ui-page', ev => { S.page = ev.detail.page; redraw(); });
on('ui-pick', ev => { const { ids, shown } = ev.detail; S.chosen = [...S.chosen.filter(x => !shown.includes(x)), ...ids]; redraw(); });
on('ui-order', ev => { S.chain = ev.detail.ids; draw('chainbox', chain); });
on('ui-remove', ev => { const id = ev.detail.id; if (ev.target.id === 'chain') { S.chain = S.chain.filter(x => x !== id); draw('chainbox', chain); } else { S.servers = S.servers.filter(s => s.id !== id); draw('serverbox', servers); } });
on('ui-add', ev => { if (ev.target.id === 'chain') { S.chain.push(Object.keys(NOTES).find(n => !S.chain.includes(n))); draw('chainbox', chain); } else { S.servers.push({ id: 's' + S.n++, url: '' }); draw('serverbox', servers); } });
on('keydown', ev => { if ((ev.ctrlKey || ev.metaKey) && ev.key.toLowerCase() === 'k') { ev.preventDefault(); ACT.find(); } });
new ResizeObserver(fit).observe(document.getElementById('showbox'));
const spy = new IntersectionObserver(l => { const hit = l.find(x => x.isIntersecting); if (hit) document.querySelectorAll('#side .u-nav a').forEach(a => a.hash === '#' + hit.target.id ? a.setAttribute('aria-current', 'page') : a.removeAttribute('aria-current')); }, { rootMargin: '0px 0px -75% 0px' });
document.querySelectorAll('main>section').forEach(s => spy.observe(s));
if (location.hash.length > 1) document.getElementById(location.hash.slice(1))?.scrollIntoView();
