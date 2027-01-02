import { S, V, KINDS, many, isAdmin, find, trailTo, inRows, inSettings, adminOnly, soft, waiting, nothing, pick, failed, itemTabs } from './views.js';
import { html } from './ui/html.js';
import { button, buttons, changes, choices, empty, note, saveBar, search, segments, slice, table, tag, text, toggle } from './ui/parts.js';
import { editPage, listPage, settingPage } from './ui/layout.js';

const enc = encodeURIComponent;
let host = {}, got = null;
const WHAT = { route: 'routers', service: 'services', middleware: 'middlewares' };
export const versionsAt = h => {
  if (h === 'versions') return { page: 'list', path: '/api/versions' };
  if (h === 'version-options') return { page: 'options', path: '/api/settings/versions' };
  const one = (h || '').match(/^version\/([0-9a-f]+)(\/restore)?$/);
  if (one) return { page: one[2] ? 'restore' : 'version', id: one[1], path: `/api/versions/${one[1]}${one[2] || ''}` };
  const m = (h || '').match(/^versions\/(route|service|middleware)\/(\w+)\/(.+)$/);
  if (!m) return null;
  let name; try { name = decodeURIComponent(m[3]); } catch { return null; }
  return { page: 'item', screen: m[1], proto: m[2], name, path: `/api/config/${m[2]}/${WHAT[m[1]]}/${enc(name)}/versions` };
};

const stamp = () => JSON.stringify([S.D.lastApplied?.id, S.D.changes.map(c => [c.kind, c.name, c.at])]);
export const loadVersions = async focus => {
  const view = S.view, at = versionsAt(view);
  if (!at || !isAdmin()) return;
  const next = { view, stamp: stamp() };
  try { next.data = await host.api('GET', at.path); } catch (x) { if (!S.D) return; next.error = x.message; }
  if (S.view !== view) return;
  got = next;
  if (focus) host.render('#main h1'); else host.redraw();
};
export const followVersions = () => { if (versionsAt(S.view) && got?.view === S.view && got.stamp !== stamp()) { got.stamp = stamp(); loadVersions(); } };

const when = t => {
  const d = new Date(t), now = new Date(), yesterday = new Date(now); yesterday.setDate(now.getDate() - 1);
  const same = x => x.toDateString() === d.toDateString(), year = d.getFullYear() === now.getFullYear() ? {} : { year: 'numeric' };
  return `${same(now) ? 'Today' : same(yesterday) ? 'Yesterday' : d.toLocaleDateString('en-GB', { day: 'numeric', month: 'short', ...year })}, ${d.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })}`;
};
const label = i => i.kind === 'main' ? 'Main config file' : i.kind === 'file' ? `File ${i.name}` : `${KINDS[i.kind.split('/')[1]] || i.kind} ${i.certificate?.domains[0] || i.label || i.name}`;
const said = i => i.kind === 'more' ? `${i.name} more` : `${label(i)} ${i.action}`;
const TITLES = { first: () => 'First version', undo: () => 'Last apply undone', expired: () => 'Last apply undone automatically', restore: v => `Restored ${when(v.of)}`, back: () => 'Main config file put back', on: () => 'Changes while versions were off' };
const title = v => TITLES[v.how]?.(v) || (v.items.length ? said(v.items[0]) : 'Changed');
const rest = v => (TITLES[v.how] ? v.how === 'back' ? [] : v.items : v.items.slice(1)).map(said).join(', ');
const by = v => v.how === 'file' ? 'File edit' : v.by || '';
const liveTag = () => tag('Live now');
const OFF = () => empty({ title: 'Versions are off.', act: button({ label: 'Options', icon: 'gear', to: 'version-options' }) });

const list = d => {
  const l = S.lists.versions, kind = v => v.how === 'file' ? 'file' : 'panel', all = d?.versions || [];
  const { rows, page } = slice(all.filter(v => !l.only || kind(v) === l.only), { q: l.q, text: v => [title(v), rest(v), by(v), when(v.at), v.id.slice(0, 7)].join(' '), page: l.page, size: 50 });
  l.found = page.total;
  const body = !d ? waiting() : !all.length ? d.on ? empty({ title: 'No versions yet. The next change makes the first one.' }) : OFF() : table({
    id: 'versions', label: 'Versions', of: 'version', page: page.pages > 1 ? page : null, empty: nothing('versions'),
    columns: [{ id: 'what', label: 'Change' }, { id: 'by', label: 'By', phone: 'sub' }, { id: 'at', label: 'Saved', num: true, phone: 'side' }],
    rows: rows.map(v => ({ id: v.id, name: title(v), to: 'version/' + v.id, after: v.id === d.live ? liveTag() : '', under: rest(v), cells: [title(v), by(v), when(v.at)] })),
  });
  return listPage({
    trail: trailTo('preferences'), title: 'Versions', end: button({ label: 'Options', icon: 'gear', to: 'version-options' }), body,
    notice: d?.error ? note({ tone: 'bad', body: d.error }) : d && !d.on && all.length ? note({ body: 'Versions are off, so new changes are not saved.' }) : '',
    search: search({ id: 'q', label: 'Search versions', value: l.q, data: { list: 'versions' } }), filters: [pick('only', [{ value: 'panel', label: 'Panel' }, { value: 'file', label: 'File edits' }], l.only)],
  });
};

const showAs = () => segments({ id: 'vas', label: 'Show as', value: S.versionsAs, options: [{ value: '', label: 'Fields' }, { value: 'yaml', label: 'YAML' }] });
const block = (c, head = {}) => {
  const rows = S.versionsAs || whole(c) ? [] : inRows(c);
  return changes({ id: c.kind + '/' + c.name, title: label(c), note: c.action, rows, lines: rows.length ? null : c.lines, ...head });
};
const whole = c => c.kind === 'file' || c.kind === 'main';
const switchFor = list => list.every(whole) ? '' : showAs();
const MISSING = () => soft('It may have been deleted.');

const version = (d, id) => {
  const trail = trailTo('preferences', 'versions');
  if (!d) return editPage({ id: 'version', trail, here: 'Version', title: 'Version', body: waiting() });
  const v = d.version;
  return editPage({
    id: 'version', trail, here: when(v.at), title: title(v), end: switchFor(d.changes),
    under: html`${TITLES[v.how] ? html`<b>${title(v)}</b> ` : ''}${by(v) ? by(v) + ', ' : ''}<code>${v.id.slice(0, 7)}</code>${d.live ? html` ${liveTag()}` : ''}`,
    body: v.how === 'first' ? html`<p>Everything in your config files when versions were turned on.</p>` : d.changes.map(c => block(c, { end: c.undo ? button({ label: 'Undo', act: 'vundo', small: true, data: { kind: c.kind, id: c.name }, attrs: { 'aria-label': `Undo change to ${label(c)}` } }) : '' })),
    save: d.live ? '' : buttons(button({ label: 'Restore this version', kind: 'main', to: `version/${id}/restore` })),
  });
};

const restore = (d, id) => {
  const at = d ? when(d.version.at) : 'Version', trail = trailTo('preferences', 'versions', { to: 'version/' + id, label: at }), n = S.D.changes.length;
  const show = (body, more) => editPage({ id: 'restoref', trail, here: 'Restore', title: `Restore ${at}`, body, errors: got.problem ? failed(got.problem.message, got.problem.problems) : '', ...more });
  if (!d) return show(waiting());
  if (!d.changes.length) return show(html`<p>This is the same as what is live.</p>`, { save: buttons(button({ label: 'Back', to: 'version/' + id })) });
  return show(html`${d.main ? note({ body: "Traefik's main config file stays as it is." }) : ''}${d.kept.length ? note({ body: `${d.kept.join(', ')} ${d.kept.length === 1 ? 'stays as it is, because versions leave it' : 'stay as they are, because versions leave them'} out.` }) : ''}${n ? note({ body: `Your ${many(n, 'change')} to review ${n === 1 ? 'stays' : 'stay'} pending.`, act: button({ label: 'Review', small: true, to: 'changes' }) }) : ''}${d.changes.map(c => block(c))}`,
    { end: switchFor(d.changes), save: saveBar({ save: `Restore and apply ${many(d.changes.length, 'change')}`, to: 'version/' + id }) });
};

const item = (d, { screen, proto, name }) => {
  const it = find(proto, WHAT[screen], name), tabs = itemTabs[screen](proto, name, S.view);
  const again = v => v.live ? liveTag() : v.kept ? button({ label: 'Restore', act: 'vback', small: true, data: { version: v.id, kind: `${proto}/${WHAT[screen]}`, id: name }, attrs: { 'aria-label': `Restore ${name} from ${when(v.at)}` } }) : '';
  const body = !d ? waiting() : !d.versions.length ? d.on ? empty({ title: 'No versions yet.' }) : OFF() : d.versions.map(v => {
    const head = { id: v.id, title: when(v.at), end: again(v) };
    return v.change ? block(v.change, { ...head, note: `${v.change.action} ${v.how === 'file' ? 'in the file' : 'by ' + v.by}` }) : changes({ ...head, note: 'first version', rows: [] });
  });
  return editPage({ id: 'item', trail: trailTo(screen + 's'), here: name, title: name, tabs: it || d?.versions.length ? tabs : null, body, end: d?.versions.some(v => v.change) ? showAs() : '' });
};

const size = n => n < 1000 ? `${n} bytes` : n < 1e6 ? `${Math.round(n / 1000)} KB` : `${(n / 1e6).toFixed(1)} MB`;
const options = d => settingPage({
  trail: trailTo('preferences', 'versions'), title: 'Options', body: !d ? waiting() : html`${toggle({ id: 'vkeep', label: 'Keep versions', on: d.on })}
${d.on ? choices({ id: 'vfiles', label: 'Files', many: true, switches: true, options: d.files.map(f => ({ value: f.path, label: html`<code>${f.name}</code>`, note: size(f.size) })), value: d.files.filter(f => f.on).map(f => f.path) }) : ''}
${text({ id: 'vpath', label: 'Saved in', value: d.path, mono: true, fixed: true, hint: 'A Git repository on this server. It is never sent anywhere.' })}
${d.count ? buttons(button({ label: 'Delete all versions', sure: 'Confirm', kind: 'danger', act: 'vclear' })) : ''}`,
});

const PAGES = { list, version, restore, item, options };
export const versionsPage = at => {
  if (!isAdmin()) return adminOnly('versions', 'see this');
  const mine = got?.view === S.view ? got : { data: null };
  if (mine.error) return at.page === 'list' || at.page === 'options' ? inSettings('versions', failed(mine.error)) : String(editPage({ id: 'version', trail: trailTo('preferences', 'versions'), here: 'Not found', title: 'Not found', body: html`<p>${mine.error}</p>${at.page === 'item' ? '' : MISSING()}` }));
  return String(PAGES[at.page](mine.data, at.page === 'item' ? at : at.id));
};
V.versions = V['version-options'] = () => versionsPage(versionsAt(S.view));

const putBack = (button, version, before) => host.run(button, async () => {
  const { kind, id } = button.dataset;
  await host.api('POST', `/api/versions/${version}/put-back`, { kind, name: id, before });
  await host.load(); await loadVersions(true); host.saved(kind, id);
});
const setOptions = async (target, body) => host.run(target, async () => {
  got.data = await host.api('PUT', '/api/settings/versions', body); host.render('#' + target.id); host.toast('Saved.');
}, x => { host.toast(x.message); loadVersions(); });
const ACTIONS = {
  vundo: t => putBack(t, versionsAt(S.view).id, true),
  vback: t => putBack(t, t.dataset.version, false),
  vclear: t => host.run(t, async () => { await host.api('DELETE', '/api/versions'); await loadVersions(true); host.toast('All versions deleted. What is live now is the first version again.'); }),
};
const SUBMITS = {
  restoref: b => {
    const at = versionsAt(S.view), d = got.data;
    host.run(b, async () => {
      const r = await host.api('POST', `/api/versions/${at.id}/restore`);
      await host.applied(r, () => `Restored ${when(d.version.at)}. Traefik is using it now.`, () => host.go('versions'));
    }, host.notApplied(x => { got.problem = x; }));
  },
};
document.addEventListener('change', ev => {
  const t = ev.target, d = got?.data;
  if (t.name === 'vas') { S.versionsAs = t.value; host.redraw(); }
  if (t.id === 'vkeep') setOptions(t, { on: t.checked, left: d.files.filter(f => !f.on).map(f => f.path) });
  if (t.closest('#vfiles')) setOptions(t, { on: d.on, left: [...document.querySelectorAll('#vfiles input:not(:checked)')].map(x => x.value) });
});
export const startVersions = (given, acts, submits) => { host = given; Object.assign(acts, ACTIONS); Object.assign(submits, SUBMITS); };
