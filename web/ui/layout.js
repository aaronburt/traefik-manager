import { html, attrs } from './html.js';
import { button, count, crumbs, icon, key, menu, nav, split } from './parts.js';

const cls = (...l) => l.filter(Boolean).join(' ');
const initials = name => name.split(/\s+/).map(w => [...w][0] || '').slice(0, 2).join('').toUpperCase();

export const stack = (body, { gap = 4 } = {}) => html`<div class="l-stack l-gap-${gap}">${body}</div>`;
export const row = (body, { gap = 2, ends } = {}) => html`<div class="${cls('l-row', `l-gap-${gap}`, ends && 'l-ends')}">${body}</div>`;
export const columns = (body, { min = 'm', gap = 5 } = {}) => html`<div class="l-columns l-min-${min} l-gap-${gap}">${body}</div>`;

export const brand = ({ name = 'Traefik Manager', to } = {}) => {
  const face = html`<svg viewBox="0 0 36 36" aria-hidden="true"><rect width="36" height="36" rx="7"/><path d="M18 30V7M18 10h8l3 3-3 3h-8M18 18h-8l-3 3 3 3h8"/></svg><span>${name}</span>`;
  return to ? html`<a class="l-brand" href="#${to}">${face}</a>` : html`<div class="l-brand">${face}</div>`;
};
export const account = ({ name, role, items }) => html`<div class="l-me"><span class="l-face" aria-hidden="true">${initials(name)}</span><span class="u-grow"><b>${name}</b><small>${role}</small></span>${menu({ id: 'account', label: 'Account', icon: 'more', items })}</div>`;
export const frame = ({ on, items, end = [], tabs = [], alert, find, me, banner, body }) => html`<div class="l-frame"><a class="l-skip" href="#main" data-a="skip">Skip to main content</a>
<div class="l-side">${brand({ to: items[0].to })}${find ? button({ label: html`Search${key('Ctrl', 'K')}`, icon: 'look', act: find, attrs: { 'aria-keyshortcuts': 'Control+K' } }) : ''}${nav({ label: 'Main', items, on })}<div class="l-side-end">${end.length ? nav({ label: 'Panel', items: end, on }) : ''}${me ? account(me) : ''}</div></div>
<div class="l-body">${banner ? html`<div class="l-banner">${banner}</div>` : ''}<main id="main" class="l-main" tabindex="-1">${body}</main></div>
${tabs.length ? html`<nav class="l-tabs" aria-label="Main, phone"><ul>${tabs.map(x => html`<li><a href="#${x.to}"${attrs({ 'aria-current': [].concat(x.covers || x.to).includes(on) ? 'page' : null })}>${icon(x.icon)}<span>${x.label}</span>${x.alert ? html`<i class="l-dot" aria-hidden="true"></i><span class="u-hide">, ${x.alert}</span>` : ''}</a></li>`)}</ul></nav>` : ''}</div>`;

export const pageHead = ({ trail, here, title, tools, end, quiet }) => html`<header class="${cls('l-head', tools && 'l-tooled')}">${trail ? crumbs(trail, here || title) : ''}<div class="l-line"><h1 tabindex="-1" class="${quiet ? 'u-hide' : ''}">${title}</h1>${tools ? html`<div class="l-tools">${tools}</div>` : ''}${end ? html`<div class="l-end">${end}</div>` : ''}</div></header>`;

export const overviewPage = ({ title = 'Overview', alerts, figures, range, graph, map, phone }) => html`<div class="l-page l-overview"><h1 class="u-hide" tabindex="-1">${title}</h1>${alerts || ''}<div class="l-line l-figures"><div class="u-grow">${figures}</div>${range || ''}</div>${graph || ''}${phone ? html`<div class="l-wide">${map}</div><div class="l-narrow">${phone}</div>` : map}</div>`;
export const listPage = ({ notice, body, ...head }) => html`<div class="l-page">${pageHead(head)}${notice || ''}${body}</div>`;
export const editPage = ({ id, errors, body, side, sideLabel, save, ...head }) => {
  const form = html`<form id="${id}" novalidate>${body}${save || ''}</form>`;
  return html`<div class="l-page l-edit">${pageHead(head)}${errors || ''}${side ? split({ main: form, side, label: sideLabel }) : form}</div>`;
};
export const indexPage = ({ groups, ...head }) => html`<div class="l-page">${pageHead(head)}<div class="l-columns l-min-l l-index">${groups.map(links)}</div></div>`;
export const settingPage = ({ body, wide, ...head }) => html`<div class="l-page">${pageHead(head)}<div class="${wide ? 'l-stack' : 'l-stack l-reading'} l-gap-5">${body}</div></div>`;
export const gatePage = ({ title, body }) => html`<div class="l-gate"><svg viewBox="0 0 600 900" preserveAspectRatio="xMidYMid slice" aria-hidden="true"><g class="l-road"><path d="M-40 760C260 760 200 450 340 450S480 170 680 170"/><path d="M-40 450H680"/><path d="M-40 140C240 140 200 450 340 450S460 730 680 730"/></g><g class="l-marks"><path d="M-40 760C260 760 200 450 340 450S480 170 680 170"/><path d="M-40 140C240 140 200 450 340 450S460 730 680 730"/></g><circle cx="340" cy="450" r="62"/><circle class="l-hub" cx="340" cy="450" r="34"/></svg><main id="main" tabindex="-1">${brand()}<h1 tabindex="-1">${title}</h1>${body}</main></div>`;

export const links = ({ title, items }) => html`<section class="l-links">${title ? html`<h2>${title}</h2>` : ''}<ul>${items.map(x => html`<li><a href="#${x.to}">${icon(x.icon)}<b>${x.label}</b>${x.count ? count(x.count, x.of) : x.value ? html`<span${attrs({ class: x.tone ? 'u-t-' + x.tone : null })}>${x.value}</span>` : ''}${icon('chev', 's')}</a></li>`)}</ul></section>`;
export const stages = ({ label, items }) => {
  const stop = items.findIndex(x => x.stop);
  return html`<ol class="l-stages" aria-label="${label}">${items.map((x, i) => html`<li${attrs({ 'data-key': 'stage-' + x.id, class: x.stop ? 'l-stop' : x.passed && (stop < 0 || i < stop) ? 'l-passed' : null })}><span class="l-stage" aria-hidden="true">${icon(x.icon)}</span><section aria-labelledby="stage-${x.id}"><div class="l-line"><h2 id="stage-${x.id}">${x.title}</h2>${x.end ? html`<div class="l-end">${x.end}</div>` : ''}</div>${x.stop ? html`<p class="u-error">${icon('bad')}<span>${x.stop}</span></p>` : ''}${x.body}</section></li>`)}</ol>`;
};
