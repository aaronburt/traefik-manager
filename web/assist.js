import { condition, conditionText, diff, formKeys, routeForm, rule, showAddr, MATCH } from './model.js';
import { html, patch } from './ui/html.js';
import { button, buttons, code, inked, masked, more, review, area, note, slab, status, suggestions } from './ui/parts.js';

const $ = s => document.querySelector(s), clone = structuredClone, many = (n, w) => `${n} ${n === 1 ? w : w + 's'}`;
let host = {};

const asks = d => d.ask ||= {};
const stateOf = (d, part) => asks(d)[part] ||= { open: false, text: '', back: [], n: 0 };
const kindOf = d => d.min ? 'tls/options' : `${d.proto}/${d.addr ? 'routers' : d.type ? 'middlewares' : 'services'}`;
const blank = d => d.custom == null && !d.addr.some(a => a.host || a.path || a.also.length);
const textOf = (d, part) => part === 'rule' ? blank(d) ? '' : rule(d) : d[part] || '';
const ABOUT = /no setting called|set by the fields|yaml|line \d|is empty, which|needs exactly|not valid here|newer/i;
const wrong = (d, part) => part === 'rule' ? '' : d.err[part] || (d.err.all && (part === 'yaml' || d.extra?.trim() && ABOUT.test(d.err.all.message)) ? d.err.all.message : '');
const allowed = (on, part) => !!on?.places.includes(part === 'rule' ? 'rules' : 'yaml');
const question = (d, part) => ({ kind: kindOf(d), part, type: d.type && d.type !== 'yaml' ? d.type : '', set: part === 'extra' ? formKeys(d) : [], ask: stateOf(d, part).text, now: textOf(d, part), problem: wrong(d, part) });

const words = t => t.split(/( && | \|\| |[()](?!`))/).filter(Boolean);
const ink = (a, b) => inked(diff(words(a).join('\n'), words(b).join('\n')).reduce((out, [sign, t]) => { const last = out.at(-1); if (last?.[0] === sign) last[1] += t; else out.push([sign, t]); return out; }, []));
const sameCondition = c => JSON.stringify(condition(c));
const same = (x, y) => x.host === y.host && x.match === y.match && (x.match === 'all' || x.path === y.path) && x.also.length === y.also.length && x.also.every(c => y.also.some(e => sameCondition(c) === sameCondition(e)));
const PATHS = { PathPrefix: 'prefix', Path: 'exact', PathRegexp: 'regex' };
const tidy = a => {
  const at = a.match === 'all' ? a.also.filter(c => PATHS[c.type] && c.not === 'is') : [], [c] = at;
  return at.length !== 1 || condition(c).values.length !== 1 ? a : { ...a, match: PATHS[c.type], path: c.value, also: a.also.filter(x => x !== c) };
};
const score = (x, y) => {
  if (same(x, y)) return 100;
  const shared = x.also.filter(c => y.also.some(e => sameCondition(c) === sameCondition(e))).length;
  return (!x.host || x.host === y.host ? 5 : 0) + (x.match === y.match && (x.match === 'all' || x.path === y.path) ? 3 : 0) + Math.min(shared, 2);
};
const pairsOf = (now, next) => {
  const all = now.flatMap((x, i) => next.map((y, j) => [score(x, y), i, j])).filter(p => p[0]).sort((a, b) => b[0] - a[0] || Math.abs(a[1] - a[2]) - Math.abs(b[1] - b[2])), out = [];
  for (const [, i, j] of all) if (!out.some(p => p[0] === i || p[1] === j)) out.push([i, j]);
  return out.sort((a, b) => a[0] - b[0]);
};
const isHost = c => c.type.startsWith('Host');
const domain = a => [a.host === '*' ? a.also.some(isHost) ? '' : 'Any domain' : a.host, ...a.also.filter(isHost).map(conditionText)].filter(Boolean).join(', ');
const path = a => a.match === 'all' ? 'Any path' : `${MATCH[a.match]} ${a.path}`;
const swap = (list, old, fresh) => { const i = list.findIndex(c => sameCondition(c) === sameCondition(old)); if (i >= 0) list.splice(i, 1, ...(fresh ? [clone(fresh)] : [])); };
export const ruleChanges = (now, next, proto) => {
  const pairs = pairsOf(now, next), out = [], add = (label, from, to, merge, skip) => out.push({ label, from, to, merge, skip });
  for (const [i, j] of pairs) {
    const a = now[i], b = next[j], on = now.length > 1 ? ` on address ${i + 1}` : '', moved = a.host !== b.host;
    if (moved) {
      const take = (to, of) => { to.also = [...to.also.filter(c => !isHost(c)), ...clone(of.also.filter(isHost))]; to.host = of.host; };
      add('Domain' + on, a.host || a.also.some(isHost) ? domain(a) : '', domain(b), () => take(a, b), () => take(b, a));
    }
    if (a.match !== b.match || a.match !== 'all' && a.path !== b.path) {
      const take = (to, of) => { to.match = of.match; to.path = of.path; };
      add('Path' + on, path(a), path(b), () => take(a, b), () => take(b, a));
    }
    const mine = a.also.filter(c => !(moved && isHost(c))), yours = b.also.filter(c => !(moved && isHost(c)));
    const gone = mine.filter(c => !yours.some(e => sameCondition(c) === sameCondition(e))), fresh = yours.filter(c => !mine.some(e => sameCondition(c) === sameCondition(e)));
    for (const c of gone) {
      const at = fresh.findIndex(e => e.type === c.type && e.not === c.not && e.key === c.key), e = at >= 0 ? fresh.splice(at, 1)[0] : null;
      if (e) add('Condition' + on, conditionText(c), conditionText(e), () => swap(a.also, c, e), () => swap(b.also, e, c));
      else add('Remove condition' + on, conditionText(c), '', () => swap(a.also, c), () => b.also.push(clone(c)));
    }
    for (const c of fresh) add('New condition' + on, '', conditionText(c), () => a.also.push(clone(c)), () => swap(b.also, c));
  }
  now.forEach((a, i) => { if (!pairs.some(p => p[0] === i)) add('Remove address', showAddr(a, proto), '', () => now.splice(now.indexOf(a), 1), () => next.push(clone(a))); });
  next.forEach((b, j) => { if (!pairs.some(p => p[1] === j)) add('New address', '', showAddr(b, proto), () => now.push(clone(b)), () => next.splice(next.indexOf(b), 1)); });
  return out;
};

export const hunksOf = (now, next) => {
  const out = [];
  for (const [sign, line] of diff(now, next)) {
    let last = out.at(-1);
    if (sign === ' ') { out.push(line); continue; }
    if (typeof last !== 'object') out.push(last = { old: [], new: [] });
    last[sign === '-' ? 'old' : 'new'].push(line);
  }
  return out;
};
const joined = (list, choose) => list.flatMap(x => typeof x === 'string' ? [x] : choose(x)).join('\n');

const changesOf = (d, part) => {
  const s = stateOf(d, part), g = s.got;
  if (!g?.next) return [];
  if (part !== 'rule') {
    const list = hunksOf(d[part] || '', g.next);
    return list.filter(x => typeof x === 'object').map(h => ({ hunk: h, merge: () => { d[part] = joined(list, x => x === h ? x.new : x.old); }, skip: () => { g.next = joined(list, x => x === h ? x.old : x.new); } }));
  }
  if (Array.isArray(g.next)) return ruleChanges(d.addr, g.next, d.proto);
  const now = textOf(d, 'rule');
  return now === g.next ? [] : [{ label: 'Rule', ink: ink(now, g.next), merge: () => { d.custom = g.next; }, skip: () => { g.next = null; } }];
};
const suggested = d => { const g = asks(d).rule?.got; return Array.isArray(g?.next) ? rule({ ...d, addr: g.next }) : g?.next || ''; };
const snap = (d, part) => JSON.stringify(part === 'rule' ? [d.addr, d.custom] : d[part] || '');
const back = (d, part, was) => { const v = JSON.parse(was); if (part === 'rule') [d.addr, d.custom] = v; else d[part] = v; };

const act = (label, name, part, more) => button({ label, small: true, act: 'askdo', id: `ask-${name}-${part}`, data: { do: name, part }, ...more });
const sentBox = (s, who) => {
  const q = s.sent; if (!q) return '';
  return more({ label: s.busy || s.got ? `What was sent to ${who}` : `What gets sent to ${who}`, end: q.masked ? many(q.masked, 'value') + ' masked' : '', body: masked(q.question) });
};
const doneRow = (d, s, part) => html`<div class="u-row" role="status">${status('ok', `${many(s.n, 'change')} merged, not saved yet`)}${s.back.length && s.mark === snap(d, part) ? act('Undo merge', 'undo', part) : ''}</div>`;
const CLIENT = /ClientIP\(/;
const ruleExtras = (d, list) => {
  const from = textOf(d, 'rule'), to = suggested(d);
  return html`${Array.isArray(asks(d).rule.got.next) || d.custom != null ? '' : html`<p>The fields can't show this rule, so merging it switches to writing by hand.</p>`}${CLIENT.test(to) && !CLIENT.test(from) ? note({ tone: 'warn', body: "Behind Cloudflare or another proxy, Visitor IP is the proxy's address." }) : ''}${list.length && !d.prio && from && to.length !== from.length ? html`<p class="u-hint">Automatic priority goes from ${from.length} to ${to.length}. Higher numbers are tried first.</p>` : ''}`;
};
const LABEL = { rule: 'What should this route match?' };
const panel = (on, d, part, answer) => {
  const s = stateOf(d, part), who = on.who, sent = html`<div id="ask-sent-${part}">${sentBox(s, who)}</div>`, show = body => slab({ id: 'ask-box-' + part, label: 'Assist', body });
  if (s.busy) return show(html`<b>${s.text}</b><span role="status">${status('wait', 'Asking ' + who)}</span>${sent}`);
  if (!s.got && s.n) return show(html`${doneRow(d, s, part)}${buttons(act('Ask something else', 'more', part, { icon: 'spark' }), act('Close', 'close', part))}`);
  if (!s.got) return show(html`${area({ id: 'ask-say-' + part, label: LABEL[part] || 'What do you want to change?', rows: 2, value: s.text, error: s.err, data: { say: part } })}${buttons(act('Ask Assist', 'go', part, { kind: 'main', icon: 'spark' }), act('Close', 'close', part))}${sent}`);
  const list = changesOf(d, part), n = list.length, one = (label, name, i, x) => act(label, name, part, { id: `ask-${name}-${part}-${i}`, data: { do: name, part, i }, attrs: { 'aria-label': `${label} ${x}` } });
  return show(html`<b>${s.text}</b><div role="status">${s.got.note ? answer(s.got.note) : n ? '' : html`<p>Nothing to change.</p>`}</div>
${part === 'rule' && n ? html`${suggestions({ label: 'Suggested changes', items: list.map((c, i) => ({ label: c.label, before: c.from, after: c.to, body: c.ink, acts: n > 1 ? buttons(one('Merge', 'merge', i, c.label.toLowerCase()), one('Skip', 'skip', i, c.label.toLowerCase())) : '' })) })}${ruleExtras(d, list)}` : ''}
${buttons(n ? act(n > 1 ? `Merge all ${n}` : 'Merge', 'all', part, { kind: 'main' }) : '', act(n > 1 ? 'Skip all' : n ? 'Skip' : 'Ask something else', 'none', part), n ? '' : act('Close', 'close', part))}${s.n ? doneRow(d, s, part) : ''}
<p class="u-hint">${n ? `${s.got.model} can be wrong, so check it before you save.` : `Written by ${s.got.model}. It can be wrong.`}</p>${sent}`);
};

export const askButton = (on, d, part, more) => allowed(on, part) && !stateOf(d, part).open ? act(wrong(d, part) ? 'Ask Assist to fix it' : 'Ask Assist', 'open', part, { icon: 'spark', ...more }) : '';
export const askPanel = (on, d, part, answer) => allowed(on, part) && stateOf(d, part).open ? panel(on, d, part, answer) : '';
export const reviewing = (on, d, part) => allowed(on, part) && changesOf(d, part).length > 0;
export const askRule = (on, d) => reviewing(on, d, 'rule') && Array.isArray(asks(d).rule.got.next) ? ink(textOf(d, 'rule'), suggested(d)) : null;
export const askCode = (on, d, o, answer) => {
  const part = o.name, show = reviewing(on, d, part), list = show ? hunksOf(d[part] || '', stateOf(d, part).got.next) : [], n = list.filter(x => typeof x === 'object').length;
  let i = -1;
  const acts = () => { i++; return n > 1 ? buttons(...[['Merge', 'merge'], ['Skip', 'skip']].map(([label, name]) => act(label, name, part, { id: `ask-${name}-${part}-${i}`, data: { do: name, part, i }, attrs: { 'aria-label': `${label} change ${i + 1}` } }))) : ''; };
  const open = askButton(on, d, part);
  return html`${show ? review({ id: 'ask-review-' + part, title: o.label, label: 'Suggested changes', lines: list.map(x => typeof x === 'string' ? x : { ...x, acts: acts() }) }) : code(o)}${open ? buttons(open) : ''}${askPanel(on, d, part, answer)}`;
};
export const dropAsks = d => { d.ask = {}; };

let previewing = 0;
const preview = async (d, part, wait) => {
  const s = stateOf(d, part), turn = s.turn = (s.turn || 0) + 1;
  clearTimeout(previewing);
  if (wait) await new Promise(ok => { previewing = setTimeout(ok, 300); });
  let sent; try { sent = await host.api('POST', '/api/assist/suggest', { ...question(d, part), preview: true }, true); } catch { return; }
  if (s.turn !== turn) return;
  s.sent = sent;
  if (host.form() === d && $('#ask-sent-' + part)) patch($('#ask-sent-' + part), sentBox(s, host.on().who));
};
const focusNext = (part, ...first) => {
  for (const id of [...first, `ask-merge-${part}-0`, `ask-all-${part}`, `ask-undo-${part}`, `ask-none-${part}`, `ask-more-${part}`, `ask-say-${part}`, `ask-open-${part}`]) { const t = document.getElementById(id); if (t) return t.focus({ preventScroll: true }); }
};
const again = (part, ...first) => { host.render(); focusNext(part, ...first); };
const settle = (d, part, s) => {
  s.mark = snap(d, part);
  if (!changesOf(d, part).length) Object.assign(s, { got: null, sent: null, text: '' });
};
const merge = (d, part, pick) => {
  const s = stateOf(d, part), was = { was: snap(d, part), got: clone(s.got), sent: s.sent, text: s.text, n: s.n };
  s.n += pick(changesOf(d, part)); s.back.push(was); d.dirty = true; d.err = {};
  settle(d, part, s); again(part);
};
const targetOf = (d, r) => routeForm({ kind: kindOf(d), name: '', definition: { rule: r.result }, addresses: r.addresses }).addr.map(a => d.addr.some(x => same(x, a)) ? a : tidy(a));
const DO = {
  open(d, part, s) { Object.assign(s, { open: true, n: 0, back: [], text: wrong(d, part) ? 'Fix the mistake' : s.text }); again(part, 'ask-say-' + part); preview(d, part); },
  close(d, part, s) { Object.assign(s, { open: false, got: null, sent: null, n: 0, back: [], err: '' }); again(part, 'ask-open-' + part); },
  more(d, part, s) { Object.assign(s, { n: 0, back: [], sent: null }); again(part, 'ask-say-' + part); preview(d, part); },
  none(d, part, s) { Object.assign(s, { got: null, sent: null }); again(part, ...(s.n ? [] : ['ask-say-' + part])); if (!s.n) preview(d, part); },
  all(d, part) { merge(d, part, list => {
    const s = stateOf(d, part);
    if (part === 'rule') list.forEach(c => c.merge()); else d[part] = s.got.next;
    return list.length;
  }); },
  merge(d, part, s, i) { merge(d, part, list => { list[i].merge(); return 1; }); },
  skip(d, part, s, i) { changesOf(d, part)[i].skip(); if (!changesOf(d, part).length) { Object.assign(s, { got: null, sent: null }); if (!s.n) preview(d, part); } again(part); },
  undo(d, part, s) { const b = s.back.pop(); back(d, part, b.was); Object.assign(s, { got: b.got, sent: b.sent, text: b.text, n: b.n, mark: snap(d, part) }); again(part); },
  async go(d, part, s) {
    if (s.busy) return;
    if (!s.text.trim()) { s.err = 'Say what you want first.'; return again(part, 'ask-say-' + part); }
    const body = question(d, part), was = snap(d, part);
    Object.assign(s, { err: '', busy: true, n: 0, back: [] });
    preview(d, part); host.render(); $('#ask-box-' + part)?.focus({ preventScroll: true });
    let r, err = '';
    try { r = await host.api('POST', '/api/assist/suggest', body); } catch (x) { err = x.message; }
    if (!host.on()) return;
    s.busy = false;
    if (asks(d)[part] !== s) return;
    if (r && snap(d, part) !== was) { r = null; err = 'You changed this while Assist was working. Ask again.'; }
    if (!r) s.err = err;
    else s.got = { note: r.note, model: r.model, next: !r.result ? null : part === 'rule' && d.custom == null && r.addresses ? targetOf(d, r) : r.result };
    if (host.form() !== d) return;
    const here = $('#ask-box-' + part)?.contains(document.activeElement);
    if (here) again(part, ...(err ? ['ask-say-' + part] : [])); else host.render();
  },
};
document.addEventListener('input', ev => {
  const part = ev.target.dataset?.say, d = part && host.form(); if (!d) return;
  stateOf(d, part).text = ev.target.value; preview(d, part, true);
});
document.addEventListener('keydown', ev => {
  const part = ev.target.dataset?.say, d = part && host.form();
  if (d && ev.key === 'Enter' && !ev.shiftKey && !ev.isComposing) { ev.preventDefault(); DO.go(d, part, stateOf(d, part)); }
});
export const startAssist = (given, acts) => {
  host = given;
  acts.askdo = t => { const d = host.form(), { do: name, part, i } = t.dataset; if (d) DO[name](d, part, stateOf(d, part), +i); };
};
