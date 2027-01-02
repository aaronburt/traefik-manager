import { createServer } from 'node:http';
import { readFile } from 'node:fs/promises';
import { createRequire } from 'node:module';
import assert from 'node:assert/strict';
import { chromium } from 'playwright-core';

const web = new URL('../../', import.meta.url), types = { html: 'text/html', js: 'text/javascript', css: 'text/css', woff2: 'font/woff2' };
const server = createServer(async (q, r) => {
  const path = new URL(q.url, 'http://x').pathname.slice(1);
  try { const body = await readFile(new URL(path.endsWith('/') ? path + 'index.html' : path, web)); r.writeHead(200, { 'Content-Type': types[path.split('.').pop()] || 'text/html', 'Content-Security-Policy': "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; font-src 'self'; img-src 'self' data:; connect-src 'self'; frame-src 'self'" }); r.end(body); }
  catch { r.writeHead(404); r.end(); }
}).listen(0);
await new Promise(ok => server.once('listening', ok));
const address = `http://localhost:${server.address().port}/ui/gallery/`;
const browser = await chromium.launch(process.env.CHROME ? { executablePath: process.env.CHROME } : { channel: 'chrome' });
const axe = createRequire(import.meta.url).resolve('axe-core/axe.min.js');
let failed = 0;
const tests = [], test = (...t) => tests.push(t);
const run = async ([name, fn, options = {}]) => {
  const context = await browser.newContext({ viewport: { width: 1280, height: 900 }, reducedMotion: 'reduce', bypassCSP: !!options.axe, ...options }), page = await context.newPage(), errors = [];
  page.setDefaultTimeout(10000);
  page.on('pageerror', x => errors.push(x.message)); page.on('console', m => m.type() === 'error' && errors.push(m.text()));
  try { await page.goto(address); await page.waitForSelector('#navigation'); await fn(page); assert.deepEqual(errors, []); console.log('ok   ' + name); }
  catch (x) { failed++; console.log('FAIL ' + name + '\n     ' + String(x.message).split('\n').slice(0, 12).join('\n     ')); }
  await context.close();
};
const value = (p, id) => p.$eval(`.u-combo:has(#${id}) [data-value]`, x => x.value);
const focused = p => p.evaluate(() => document.activeElement.getAttribute('aria-label') || document.activeElement.textContent.trim() || document.activeElement.id);
const violations = async p => { await p.addScriptTag({ path: axe }); const { violations: v } = await p.evaluate(() => axe.run({ runOnly: ['wcag2a', 'wcag2aa', 'wcag21aa', 'wcag22aa'] })); assert.deepEqual(v.map(x => `${x.id}: ${x.nodes.slice(0, 3).map(n => n.target).join(' | ')}`), []); };

test('escapes text and keeps markup', async p => {
  const out = await p.evaluate(async () => { const u = await import('/ui/ui.js'); return [String(u.html`<b title="${'"<x>'}">${'<img>'}${u.raw('<i></i>')}${[1, null, false, 0]}</b>`), String(u.table({ id: 't', label: '<x>', columns: [{ id: 'a', label: '<y>' }], rows: [{ id: '"z', cells: ['<w>'] }] }))]; });
  assert.equal(out[0], '<b title="&#34;&#60;x&#62;">&#60;img&#62;<i></i>10</b>');
  assert.ok(!/<[wxy]>/.test(out[1]) && !out[1].includes('""z'));
});
test('patch keeps focus, typing, order and open details', async p => {
  const r = await p.evaluate(async () => {
    const u = await import('/ui/ui.js'), box = document.createElement('div'); document.body.append(box);
    u.patch(box, '<input id="pa" value="1"><input id="pb" value="1"><details><summary>s</summary>x</details><ul><li data-key="a">a</li><li data-key="b">b</li></ul>');
    const [a, b] = box.querySelectorAll('input'), li = box.querySelector('li'); a.focus(); a.value = 'typed'; b.value = 'stale'; box.querySelector('details').open = true;
    u.patch(box, '<p>new</p><input id="pa" value="2"><input id="pb" value="2"><details><summary>s</summary>y</details><ul><li data-key="b">b</li><li data-key="c">c</li><li data-key="a">A</li></ul>');
    return [document.activeElement === a, a.value, b.value, box.querySelector('details').open, box.textContent, box.querySelector('[data-key=a]') === li];
  });
  assert.deepEqual(r, [true, 'typed', '2', true, 'newsybcA', true]);
});
test('delete asks twice, in place, and forgets', async p => {
  const b = p.locator('#actions button', { hasText: 'Delete route' }); await b.scrollIntoViewIfNeeded(); const was = await b.boundingBox();
  await b.click(); assert.deepEqual(await b.boundingBox(), was); assert.equal(await p.locator('.u-toast').count(), 0);
  await p.keyboard.press('Tab'); assert.equal(await b.getAttribute('data-asked'), null);
  await b.click(); await b.click(); assert.match(await p.locator('.u-toast').innerText(), /Route deleted/);
});
test('busy and unavailable buttons', async p => {
  const slow = p.locator('[data-a=slow]'); await slow.scrollIntoViewIfNeeded(); const was = await slow.boundingBox(); await slow.click();
  assert.equal(await slow.getAttribute('aria-busy'), 'true'); assert.deepEqual(await slow.boundingBox(), was);
  await p.locator('.u-toast').waitFor(); assert.equal(await slow.getAttribute('aria-busy'), null);
  await p.locator('#actions button', { hasText: 'Restart Traefik' }).focus(); await p.keyboard.press('Shift+Tab'); await p.keyboard.press('Tab');
  assert.equal(await p.locator('#u-tip').innerText(), 'Only admins can restart Traefik');
  await p.keyboard.press('Escape'); assert.equal(await p.locator('#u-tip').isVisible(), false);
});
test('menu by keyboard', async p => {
  await p.locator('#m-demo-b').focus(); await p.keyboard.press('ArrowDown'); await p.waitForTimeout(80);
  assert.equal(await focused(p), 'Edit'); await p.keyboard.press('End'); assert.equal(await focused(p), 'Delete');
  await p.keyboard.press('t'); assert.equal(await focused(p), 'Test an address');
  await p.keyboard.press('Escape'); assert.equal(await p.locator('#m-demo').isVisible(), false); assert.equal(await p.evaluate(() => document.activeElement.id), 'm-demo-b');
});
test('pick one', async p => {
  const f = p.locator('#c1'); await f.click(); await f.fill('fo'); await p.keyboard.press('Enter'); assert.equal(await value(p, 'c1'), 'forgejo'); assert.equal(await f.inputValue(), 'forgejo');
  await f.fill('nonsense'); assert.ok(await p.locator('#c1-l .u-none').isVisible()); await p.keyboard.press('Tab'); assert.equal(await f.inputValue(), 'forgejo');
  await f.click(); await p.locator('#c1-l [role=option]', { hasText: 'jellyfin' }).click(); assert.equal(await value(p, 'c1'), 'jellyfin');
});
test('pick several', async p => {
  const f = p.locator('#c2'); await f.click(); await f.fill('vault'); await p.keyboard.press('Enter'); assert.equal(await value(p, 'c2'), '["photos","git","vault"]');
  await p.keyboard.press('Escape'); await p.keyboard.press('Backspace'); assert.equal(await value(p, 'c2'), '["photos","git"]');
  await p.locator('[aria-label="Remove photos"]').click(); assert.equal(await value(p, 'c2'), '["git"]');
});
test('type your own', async p => { const f = p.locator('#c3'); await f.fill('my-model'); await p.keyboard.press('Tab'); assert.equal(await value(p, 'c3'), 'my-model'); assert.equal(await f.inputValue(), 'my-model'); });
test('reorder by button, by dragging, and undo a drag', async p => {
  const order = () => p.$$eval('#chain li', l => l.map(x => x.dataset.id).join()); await p.locator('[aria-label="Move sign-in down"]').click();
  assert.equal(await order(), 'security-headers,sign-in,compress'); assert.equal(await focused(p), 'Move sign-in down');
  const drag = async end => { const g = await p.locator('#chain li:first-child .u-grip').boundingBox(), to = await p.locator('#chain li:last-child').boundingBox(); await p.mouse.move(g.x + 5, g.y + 10); await p.mouse.down(); await p.mouse.move(g.x + 5, to.y + to.height, { steps: 6 }); await end(); };
  await drag(async () => { await p.keyboard.press('Escape'); await p.mouse.up(); }); assert.equal(await order(), 'security-headers,sign-in,compress');
  await drag(() => p.mouse.up()); assert.equal(await order(), 'sign-in,compress,security-headers');
});
test('repeating fields', async p => {
  await p.locator('#servers [data-add]').click(); assert.equal(await p.locator('#servers li').count(), 3); assert.equal(await p.evaluate(() => document.activeElement.id), 'url-s3');
  for (const n of [3, 2]) await p.locator(`[aria-label="Remove server ${n}"]`).click(); assert.equal(await p.locator('#servers li').count(), 1); assert.equal(await p.locator('[aria-label="Remove server 1"]').getAttribute('aria-disabled'), 'true');
});
test('table: search, sort, choose, pages', async p => {
  const names = () => p.$$eval('#routes tbody th a', l => l.map(x => x.textContent).join()); assert.match(await names(), /^books,cloud,media,photos,status/); await p.locator('#routes [data-sort=name]').click(); assert.match(await names(), /^books,cloud,feeds,git/); assert.equal(await p.locator('#routes [aria-sort]').getAttribute('aria-sort'), 'ascending');
  await p.locator('#routes [data-sort=hits]').click(); assert.equal(await p.locator('#routes [aria-sort]').getAttribute('aria-sort'), 'descending');
  await p.locator('#routes [data-all]').check(); await p.locator('#routes [aria-label="Next page"]').click(); assert.match(await p.locator('#routes .u-bulk').innerText(), /6 chosen/);
  await p.locator('#rq').fill('vault'); assert.equal(await names(), 'vault'); await p.locator('#rq').fill('zzz'); await p.getByText('Clear filters').click(); assert.equal(await p.locator('#rq').inputValue(), ''); await p.locator('#rl label', { hasText: 'Warning' }).click(); assert.equal(await names(), 'cloud');
});
test('a background update leaves an open menu alone', async p => {
  await p.locator('#m-books-b').click(); await p.waitForTimeout(80); const was = await p.locator('#m-books').boundingBox();
  await p.evaluate(async () => { const u = await import('/ui/ui.js'), b = document.getElementById('routebox'), c = b.cloneNode(true); c.querySelectorAll('[style]').forEach(x => x.removeAttribute('style')); u.patch(b, c.innerHTML); });
  assert.deepEqual(await p.locator('#m-books').boundingBox(), was); assert.equal(await focused(p), 'Edit');
});
test('tabs, question and search', async p => {
  await p.locator('#tabs-traefik').focus(); await p.keyboard.press('ArrowLeft'); assert.equal(await p.locator('#tabs-failed-p').isVisible(), true);
  await p.locator('[data-a=ask]').click(); assert.equal(await focused(p), 'Cancel'); await p.keyboard.press('Escape'); await p.locator('dialog').waitFor({ state: 'detached' }); assert.equal(await p.locator('.u-toast').count(), 0);
  await p.keyboard.press('Control+k'); await p.keyboard.type('vault'); await p.keyboard.press('Enter'); await p.locator('dialog').waitFor({ state: 'detached' }); assert.match(p.url(), /#data$/);
});
test('zoom moves no button in the time range', async p => { const at = () => p.$$eval('#c4 label', l => l.map(x => x.offsetTop - l[0].offsetTop).join()); for (const z of ['80', '130']) { await p.selectOption('#zoom', z); assert.equal(await at(), '0,0,0,0,0'); } });
for (const width of [1280, 390, 320]) test(`accessible and no sideways scroll at ${width}`, async p => { for (const z of ['90', '130']) { await p.selectOption('#zoom', z); assert.ok(await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'scrolls sideways at zoom ' + z); } await violations(p); }, { axe: true, viewport: { width, height: 800 } });
test('a busy button follows the page state', async p => {
  const got = await p.evaluate(async () => {
    const u = await import('/ui/ui.js'), box = document.body.appendChild(document.createElement('div'));
    const seen = [false, true, false].map(busy => { u.patch(box, u.button({ label: 'Go', busy })); return box.firstChild.getAttribute('aria-busy'); });
    box.remove(); return seen;
  });
  assert.deepEqual(got, [null, 'true', null]);
});
test('rows inside rows, and one picker for an ordered list', async p => {
  const got = await p.evaluate(async () => {
    const u = await import('/ui/ui.js'), box = document.body.appendChild(document.createElement('div')), rows = [['a'], ['b', 'c']], chain = ['x'], heard = [];
    const row = (n, i) => ({ id: String(i), name: 'inner ' + n, body: u.text({ id: 'in-' + n, aria: n, value: n }) });
    const draw = () => u.patch(box, u.html`${u.list({ id: 'outer', label: 'Outer', move: false, tall: true, add: 'Add outer', items: rows.map((r, i) => ({ id: String(i), name: 'outer ' + i, body: u.list({ id: 'inner-' + i, label: 'Inner', move: false, add: 'Add inner', items: r.map(row) }) })) })}${u.combo({ id: 'mws', label: 'Add', name: 'mws', many: true, quiet: true, options: ['x', 'y'], value: chain })}`);
    box.addEventListener('ui-remove', ev => { heard.push(ev.target.id); ev.target.id === 'outer' ? rows.splice(ev.detail.index, 1) : rows[+ev.target.id.split('-')[1]].splice(ev.detail.index, 1); draw(); });
    draw(); box.querySelector('[aria-label="Remove inner b"]').click(); const first = document.activeElement.getAttribute('aria-label');
    box.querySelector('[aria-label="Remove outer 0"]').click(); const second = document.activeElement.getAttribute('aria-label');
    const chips = box.querySelector('.u-picked').checkVisibility(), stored = box.querySelector('[data-value]').value; box.remove();
    return [heard, first, second, rows, chips, stored];
  });
  assert.deepEqual(got, [['inner-1', 'outer'], 'Remove inner c', 'Remove outer 0', [['c']], false, '["x"]']);
});
test('a code editor survives updates and follows the page', async p => {
  const got = await p.evaluate(async () => {
    const u = await import('/ui/ui.js'), box = document.body.appendChild(document.createElement('div')), draw = value => u.patch(box, u.code({ id: 'cb', label: 'Code', value }));
    draw('a: 1'); const host = document.createElement('div'); host.dataset.own = ''; const code = box.querySelector('.u-code'); code.append(host); code.classList.add('u-live');
    draw('a: 2'); const out = [host.isConnected, code.classList.contains('u-live'), box.querySelector('textarea').value]; box.remove(); return out;
  });
  assert.deepEqual(got, [true, true, 'a: 2']);
});
test('bar chart by keyboard and pointer, kept through updates', async p => {
  const box = p.locator('#hourly'), field = box.getByRole('slider'), read = box.locator('[data-read]');
  assert.equal(await field.getAttribute('aria-valuetext'), 'Latest hour: 640 requests');
  await p.locator('#data .u-ranking summary').last().focus(); await p.keyboard.press('Tab'); assert.equal(await read.innerText(), 'Latest hour: 640 requests');
  await p.keyboard.press('ArrowLeft'); assert.equal(await read.innerText(), '1 hours ago: 680 requests');
  await p.keyboard.press('Home'); assert.equal(await field.getAttribute('aria-valuenow'), '0');
  const kept = await p.evaluate(async () => { const u = await import('/ui/ui.js'), x = document.getElementById('hourly'); u.patch(x.parentNode, u.bars({ id: 'hourly', label: 'Requests per hour', items: [5, 6, -1].map((value, i) => ({ value, text: 'bar ' + i })) })); return [x.isConnected, x.querySelector('[data-read]').textContent, x.querySelectorAll('.u-on').length]; });
  assert.deepEqual(kept, [true, 'bar 0', 1]);
  await p.keyboard.press('End'); assert.equal(await read.innerText(), 'bar 0');
  const r = await box.locator('[data-row]').boundingBox(); await p.mouse.move(r.x + r.width / 2, r.y + 20); assert.equal(await read.innerText(), 'bar 1');
});
test('the traffic map draws, lights a route, picks it and turns into a list when narrow', async p => {
  const box = p.locator('#map'), lit = p.locator('#map path.u-on'); await box.scrollIntoViewIfNeeded();
  const names = () => p.$$eval('#map .u-pickable', l => l.map(x => x.dataset.r).join()); assert.equal(await names(), 'photos,media,cloud,books,printer');
  await box.locator('.u-pickable[data-r=photos]').hover(); assert.ok(await lit.count() > 0);
  await box.locator('.u-pickable[data-r=photos]').click(); assert.equal(await p.locator('#map .u-pickable[data-r=photos]').getAttribute('aria-pressed'), 'true');
  await p.setViewportSize({ width: 390, height: 900 }); await p.waitForSelector('#map .u-ranking'); assert.match(await p.locator('#map li').first().innerText(), /^books/);
});
test('panel: opens beside its button, closes from a link', async p => {
  await p.locator('[popovertarget=p-demo]').first().click(); assert.equal(await p.locator('#p-demo').getAttribute('aria-label'), 'Filters'); assert.equal(await p.locator('#p-demo').isVisible(), true);
  await p.locator('#p-demo').getByText('Open the table').click(); assert.equal(await p.locator('#p-demo').isVisible(), false); assert.match(p.url(), /#data$/);
  await p.locator('#acc-b').focus(); await p.keyboard.press('ArrowDown'); await p.waitForTimeout(80); assert.equal(await focused(p), 'People and sign-in'); await p.keyboard.press('Escape'); assert.equal(await p.evaluate(() => document.activeElement.id), 'acc-b');
});
test('sidebar: a drawer on a phone that an update leaves open', async p => {
  await p.evaluate(async () => {
    const u = await import('/ui/ui.js'), box = document.getElementById('page');
    window.frame = count => u.patch(box, u.frame({ id: 'app', main: 'body', side: u.sidebar({ id: 'side-nav', label: 'Main', top: '', on: 'a', items: [{ to: 'a', label: 'First' }, { to: 'b', label: 'Second' }], end: u.button({ label: 'News', count }) }), top: u.button({ id: 'open', label: 'Menu', icon: 'bars', only: true, drawer: 'side-nav' }) })); window.hits = 0;
    window.frame(1); document.getElementById('body').innerHTML = '<button id="under">Under</button>'; document.getElementById('under').onclick = () => window.hits++;
  });
  const nav = p.locator('#side-nav'), open = p.locator('#open'), on = () => p.evaluate(() => document.activeElement.id);
  assert.equal(await nav.isVisible(), false); await open.click(); assert.equal(await nav.isVisible(), true); assert.equal(await focused(p), 'First');
  await p.evaluate(() => window.frame(2)); assert.equal(await nav.isVisible(), true); assert.match(await nav.innerText(), /2/); assert.equal(await p.locator('#under').count(), 1);
  await p.keyboard.press('Escape'); assert.equal(await nav.isVisible(), false); assert.equal(await on(), 'open');
  await open.click(); await p.mouse.click(380, 400); assert.equal(await nav.isVisible(), false); await p.evaluate(() => { document.getElementById('open').click(); document.getElementById('under').click(); }); assert.equal(await p.evaluate(() => window.hits), 0); await p.locator('#under').click(); assert.equal(await p.evaluate(() => window.hits), 1);
  await open.click(); await p.locator('#side-nav a').last().click(); assert.equal(await nav.isVisible(), false); assert.match(p.url(), /#b$/);
}, { viewport: { width: 390, height: 800 } });
test('accessible with stronger contrast and open pickers', async p => { await p.locator('#contrast').check(); await p.locator('#c2').click(); await violations(p); }, { axe: true });

const layouts = ['overview', 'list', 'log', 'notices', 'visitors', 'edit', 'review', 'index', 'setting', 'menu', 'gate', 'loading', 'empty'];
const open = async (p, name, look = '') => { await p.goto(`${address}screen.html${look}#${name}`); await p.waitForSelector(`[data-layout=${name}] h1`, { state: 'attached' }); };
for (const width of [1280, 390, 320]) test(`layouts are accessible and never scroll sideways at ${width}`, async p => {
  for (const name of layouts) for (const zoom of ['90', '130']) {
    await open(p, name, '?zoom=' + zoom);
    assert.ok(await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `${name} scrolls sideways at zoom ${zoom}`);
    assert.equal(await p.locator('h1').count(), 1, name + ' needs one heading');
    if (await p.locator('.u-add').count()) await p.evaluate(() => scrollTo(0, 1e6));
    if (zoom === '90') await violations(p).catch(x => { throw new Error(name + ': ' + x.message); });
  }
}, { axe: true, viewport: { width, height: 800 } });
test('layouts are accessible with stronger contrast', async p => { for (const name of layouts) { await open(p, name, '?contrast=more'); await violations(p); } }, { axe: true });
test('the frame swaps its sidebar for a bottom bar', async p => {
  await open(p, 'edit'); assert.deepEqual([await p.locator('.u-side').isVisible(), await p.locator('.l-tabs').isVisible()], [true, false]);
  await p.setViewportSize({ width: 390, height: 800 }); assert.deepEqual([await p.locator('.u-side').isVisible(), await p.locator('.l-tabs').isVisible()], [false, true]);
  const save = await p.locator('.u-save').boundingBox(), bar = await p.locator('.l-tabs').boundingBox(); assert.ok(save.y + save.height <= bar.y + 1, 'the save bar sits under the bottom bar');
  await p.locator('.l-tabs a', { hasText: 'Menu' }).click(); await p.waitForSelector('[data-layout=menu]'); assert.equal(await p.locator('.l-tabs [aria-current]').innerText(), 'Menu\n, 4 notifications');
});
for (const [width, height] of [[1280, 500], [390, 800]]) test(`the add button stays in its corner at ${width}`, async p => {
  await open(p, 'list'); const add = p.locator('.u-add'), corner = async () => { const b = await add.boundingBox(), low = width < 800 ? (await p.locator('.l-tabs').boundingBox()).y : height; return [Math.round(low - b.y - b.height), Math.round(width - b.x - b.width)]; };
  assert.equal(await add.getAttribute('aria-label'), 'Add route'); const before = await corner(); assert.ok(before[0] >= 8 && before[0] <= 32 && before[1] <= 40, String(before));
  await p.evaluate(() => scrollTo(0, 1e6)); const after = await corner(); assert.ok(Math.abs(after[0] - before[0]) <= 2 && after[1] === before[1], `${before} then ${after}`);
  const row = await p.locator('.u-table tbody tr').last().boundingBox(), b = await add.boundingBox(); assert.ok(row.y + row.height <= b.y, 'the last row ends above the button');
  await open(p, 'empty'); assert.ok(Math.abs((await corner())[0] - before[0]) <= 2);
}, { viewport: { width, height } });
test('the gallery shows each layout on both screens', async p => {
  await p.selectOption('#layout', 'edit'); await p.frameLocator('.show iframe').locator('h1', { hasText: 'api' }).waitFor({ state: 'attached' });
  await p.locator('#device label', { hasText: 'Phone' }).click(); assert.ok(await p.frameLocator('.show iframe').locator('.l-tabs').isVisible());
});
test('suggested rule changes merge and skip one by one', async p => {
  const r = await p.evaluate(async () => {
    const { ruleChanges } = await import('/assist.js'), { rule } = await import('/model.js');
    const at = (host, path, ...also) => ({ host, match: path ? 'prefix' : 'all', path: path || '', also }), cond = (type, value, not = 'is') => ({ type, not, key: '', value });
    const now = () => [at('a.example.com', '/v1', cond('Method', 'GET')), at('old.example.com')], next = () => [at('b.example.com'), at('a.example.com', '/v2', cond('Method', 'GET, POST'), cond('ClientIP', '10.0.0.0/8')), at('c.example.com', '/c')];
    const text = l => rule({ proto: 'http', addr: l }).split(' || ').sort().join(' || '), names = (a, b) => ruleChanges(a, b, 'http').map(c => c.label);
    const all = now(); ruleChanges(all, next(), 'http').forEach(c => c.merge());
    const one = now(), to = next(); for (let n = 9; ruleChanges(one, to, 'http').length && n--;) ruleChanges(one, to, 'http')[0].merge();
    const kept = now(), gone = next(); for (let n = 9; ruleChanges(kept, gone, 'http').length && n--;) ruleChanges(kept, gone, 'http')[0].skip();
    const any = [at('a.example.com')], sub = [at('*', '', cond('HostRegexp', '^.+\\.example\\.com$'))];
    return { names: names(now(), next()), all: text(all) === text(next()), one: text(one) === text(next()), skip: text(gone) === text(now()), same: names(now(), now().reverse()), any: names(any, sub) };
  });
  assert.deepEqual(r, { names: ['Path on address 1', 'Condition on address 1', 'New condition on address 1', 'Domain on address 2', 'New address'], all: true, one: true, skip: true, same: [], any: ['Domain'] });
});
test('a stop in the path ends the passed stages', async p => {
  const got = await p.evaluate(async () => { const l = await import('/ui/layout.js'), box = document.createElement('div'); box.innerHTML = l.stages({ label: 'Path', items: [{ id: 'a', title: 'A', icon: 'door', passed: true }, { id: 'b', title: 'B', icon: 'route', passed: true, stop: true }, { id: 'c', title: 'C', icon: 'serv', passed: true }] }); return [...box.querySelectorAll('ol>li')].map(x => x.className); });
  assert.deepEqual(got, ['l-passed', 'l-stop', '']);
});

const queue = tests.filter(t => t[0].includes(process.argv[2] || ''));
await Promise.all(Array.from({ length: 4 }, async () => { while (queue.length) await run(queue.shift()); }));
await browser.close(); server.close();
if (failed) { console.log(`${failed} failed`); process.exit(1); }
