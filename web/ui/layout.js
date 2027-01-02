import { html, attrs } from './html.js';
import { account, brand, button, count, crumbs, frame, gate, icon, links, nav, sidebar, split } from './parts.js';

const cls = (...l) => l.filter(Boolean).join(' ');
export const stack = (body, { gap = 4 } = {}) => html`<div class="l-stack l-gap-${gap}">${body}</div>`;
export const row = (body, { gap = 2, ends } = {}) => html`<div class="${cls('l-row', `l-gap-${gap}`, ends && 'l-ends')}">${body}</div>`;
export const columns = (body, { min = 'm', gap = 5 } = {}) => html`<div class="l-columns l-min-${min} l-gap-${gap}">${body}</div>`;
export const fields = body => html`<div class="l-fields">${body}</div>`;
export const condition = body => html`<div class="l-condition">${body}</div>`;
export const sides = ({ main, side }) => html`<div class="l-sides"><div>${main}</div><div>${side}</div></div>`;

export const mark = html`<span class="u-mark">${icon('route')}</span>`;
const name = to => brand({ label: 'Traefik Manager', to, mark });
const tabBar = (tabs, on) => html`<nav class="l-tabs" aria-label="Main, phone"><ul>${tabs.map(x => html`<li><a href="#${x.to}"${attrs({ 'aria-current': [].concat(x.covers || x.to).includes(on) ? 'page' : null })}>${icon(x.icon)}<span>${x.label}</span>${x.alert ? html`<i class="l-dot" aria-hidden="true"></i><span class="u-hide">, ${x.alert}</span>` : ''}</a></li>`)}</ul></nav>`;
export const panelFrame = ({ on, items, end = [], tabs = [], find, me, bar, body }) => frame({
  id: 'app', main: 'main', bar, body, foot: tabs.length ? tabBar(tabs, on) : '',
  side: sidebar({
    id: 'side', label: 'Main', items, on,
    top: html`${name(items[0].to)}${find ? button({ label: 'Search', icon: 'look', keys: ['Ctrl', 'K'], act: find, attrs: { 'aria-keyshortcuts': 'Control+K' } }) : ''}`,
    end: html`${end.length ? links(end, on) : ''}${me ? account({ id: 'account', ...me }) : ''}`,
  }),
});

export const pageHead = ({ trail, here, title, tabs, under, end }) => html`<header class="l-head"><h1 class="u-hide" tabindex="-1">${title}</h1>${trail || tabs ? html`<div class="l-trail">${trail ? crumbs(trail, here || title) : ''}${tabs ? nav({ ...tabs, across: true }) : ''}</div>` : ''}${under || end ? html`<div class="l-acts">${under ? html`<span class="u-soft">${under}</span>` : ''}${end || ''}</div>` : ''}</header>`;
export const toolbar = ({ search, filters = [], range, end }) => html`<div class="${cls('l-tools', end && 'l-ended')}">${search || ''}${filters}${range || end ? html`<div class="l-push">${range || end}</div>` : ''}</div>`;
export const addButton = ({ label, icon: i = 'plus', to, act, data, off }) => button({ label, icon: i, only: true, kind: 'add', to, act, data, off, attrs: off ? null : { 'data-tip': null } });
const page = (body, add, kind) => html`<div class="${cls('l-page', kind, add && 'l-adds')}">${body}</div>${add ? addButton(add) : ''}`;

export const quietButton = ({ count: n, open, act, id = 'quiet' }) => { const full = `${open ? 'Hide' : 'Show'} ${n} quiet ${n === 1 ? 'route' : 'routes'}`; return button({ id, label: html`<span class="l-long">${full}</span><span class="l-short">${n} quiet</span>`, icon: open ? 'up' : 'down', small: true, act, attrs: { 'aria-label': full, 'aria-expanded': !!open } }); };
export const overviewPage = ({ title = 'Overview', figures, quiet, range, zoom, graph, map, notice }) => page(html`<h1 class="u-hide" tabindex="-1">${title}</h1>${notice || ''}<div class="l-bar">${figures}<div class="l-push">${quiet || ''}${range || ''}${zoom ? html`<div class="l-zoom">${zoom}</div>` : ''}</div></div>${graph ? html`<div class="l-graph">${graph}</div>` : ''}${map || ''}`, null, 'l-overview');
export const listPage = ({ notice, body, add, search, filters, range, end, ...head }) => page(html`${search || filters || range ? html`${pageHead(head)}${toolbar({ search, filters, range, end })}` : pageHead({ ...head, end })}${notice || ''}${body}`, add);
export const editPage = ({ id, errors, body, side, sideLabel, save, wide, ...head }) => {
  const form = html`<form id="${id}" novalidate>${body}${save || ''}</form>`;
  return page(html`${pageHead(head)}${errors || ''}${side ? split({ main: form, side, label: sideLabel }) : form}`, null, cls('l-edit', wide && 'l-wide'));
};
export const settingPage = ({ body, add, ...head }) => page(html`${pageHead(head)}<div class="l-setting">${body}</div>`, add);
const value = x => x.count ? count(x.count, x.of) : x.value ? html`<span${attrs({ class: x.tone ? 'u-tone u-t-' + x.tone : null })}>${x.value}</span>` : '';
export const indexPage = ({ title, groups }) => page(html`${pageHead({ title })}<div class="l-cards">${groups.map(g => html`<section><h2>${icon(g.icon)}${g.title}</h2><ul>${g.items.map(x => html`<li><a href="#${x.to}"><b>${x.label}</b>${value(x)}${icon('chev')}</a></li>`)}</ul></section>`)}</div>`, null, 'l-index');
export const menuPage = ({ title = 'Menu', items, me }) => page(html`${pageHead({ title })}<ul class="l-menu">${items.map(x => { const face = html`${icon(x.icon)}<b>${x.label}</b>${value(x)}${icon('chev')}`; return html`<li>${x.act ? html`<button type="button" data-a="${x.act}">${face}</button>` : html`<a href="#${x.to}">${face}</a>`}</li>`; })}</ul>${me ? html`<div class="l-me"><span class="u-face" aria-hidden="true">${[...me.name][0].toUpperCase()}</span><div><b>${me.name}</b><small>${me.note}</small></div>${me.end || ''}</div>` : ''}`);

const LANES = [[90, 34], [190, 52], [300, 10], [365, 4], [470, 26], [560, 6], [640, 40], [760, 14]], TALL = LANES.reduce((n, l) => n + l[1], 0);
const roads = LANES.map(([at, wide], i) => {
  const y = 450 - TALL / 2 + LANES.slice(0, i).reduce((n, l) => n + l[1], 0) + wide / 2, to = at + (i % 2 ? 30 : -20), look = { 'stroke-width': wide, class: i === 1 ? 'l-key' : null };
  return html`<path${attrs({ d: `M-20 ${at}C180 ${at} 190 ${y} 372 ${y}`, ...look })}/><path${attrs({ d: `M428 ${y}C600 ${y} 620 ${to} 820 ${to}`, ...look })}/>`;
});
const art = html`<svg viewBox="0 0 800 900" preserveAspectRatio="xMidYMid slice" aria-hidden="true"><g>${roads}</g><rect x="366" y="${430 - TALL / 2}" width="68" height="${TALL + 40}" rx="10"/></svg>`;
export const gatePage = ({ title, body, quiet }) => gate({ id: 'gate', art, brand: name(), body: html`<h1 tabindex="-1" class="${quiet ? 'u-hide' : ''}">${title}</h1>${body}` });

export const stages = ({ label, items }) => {
  const stop = items.findIndex(x => x.stop);
  return html`<ol class="l-stages" aria-label="${label}">${items.map((x, i) => html`<li${attrs({ 'data-key': 'stage-' + x.id, class: x.stop ? 'l-stop' : x.passed && (stop < 0 || i < stop) ? 'l-passed' : null })}><span class="l-stage" aria-hidden="true">${icon(x.icon)}</span><section aria-labelledby="stage-${x.id}"><h2 id="stage-${x.id}">${x.title}</h2>${x.body}</section></li>`)}</ol>`;
};
