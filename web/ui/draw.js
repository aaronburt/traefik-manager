import { esc } from './html.js';

const read = (box, at) => {
  const list = [...box.querySelectorAll('[data-t]')], field = box.querySelector('[role=slider]'), k = Math.max(0, Math.min(list.length - 1, at));
  if (!list[k] || 'off' in list[k].dataset) return;
  list.forEach((x, i) => x.classList.toggle('u-on', i === k));
  field.dataset.at = k; field.setAttribute('aria-valuenow', k); field.setAttribute('aria-valuetext', list[k].dataset.t);
  box.querySelector('[data-read]').textContent = list[k].dataset.t;
};
for (const type of ['pointerdown', 'pointermove']) document.addEventListener(type, ev => {
  const row = ev.target.closest?.('.u-bars [data-row]'); if (!row) return;
  const r = row.getBoundingClientRect();
  read(row.closest('.u-bars'), Math.floor((ev.clientX - r.left) / r.width * row.children.length));
});
document.addEventListener('focusin', ev => { const t = ev.target; if (t.matches('.u-bars [role=slider]:focus-visible') && !t.dataset.at) read(t.closest('.u-bars'), Infinity); });
document.addEventListener('keydown', ev => {
  const t = ev.target; if (!t.matches?.('.u-bars [role=slider]') || ev.ctrlKey || ev.metaKey || ev.altKey) return;
  const list = [...t.querySelectorAll('[data-t]')], at = +(t.dataset.at ?? list.length - 1);
  const to = { ArrowLeft: at - 1, ArrowDown: at - 1, ArrowRight: at + 1, ArrowUp: at + 1, PageDown: at - 10, PageUp: at + 10, Home: 0, End: Infinity }[ev.key];
  if (to == null) return;
  ev.preventDefault(); read(t.closest('.u-bars'), Math.max(to, list.findIndex(x => !('off' in x.dataset))));
});

const elbow = (x1, y1, mid, y2, x2) => {
  const d = Math.sign(y2 - y1), q = Math.min(8, Math.abs(y2 - y1) / 2);
  return q < 1 ? `M${x1} ${y1}L${x2} ${y2}` : `M${x1} ${y1}H${mid - q}Q${mid} ${y1} ${mid} ${y1 + d * q}V${y2 - d * q}Q${mid} ${y2} ${mid + q} ${y2}H${x2}`;
};
const named = (root, n) => n && root.querySelector(`[data-n="${CSS.escape(n)}"]`);
const draw = flow => {
  if (!flow.offsetParent) return;
  const b = flow.getBoundingClientRect(), box = x => { const r = x.getBoundingClientRect(); return { l: r.left - b.left, r: r.right - b.left, y: r.top - b.top + r.height / 2 }; };
  let under = '', over = '';
  for (const row of flow.querySelectorAll('.u-lane')) for (const el of row.querySelectorAll('[data-line]')) {
    const { line, from, via, to, tone } = el.dataset, r = box(el), stop = named(row, via), end = named(row, to);
    const path = (a, z, c = '') => `<path data-r="${esc(line)}"${c ? ` class="u-t-${esc(c)}"` : ''} d="${elbow(a.r, a.y, z.l - 18, z.y, z.l)}"/>`;
    for (const n of JSON.parse(from || '[]')) { const x = named(flow, n); if (x) under += path(box(x), r); }
    if (!end) continue;
    const out = stop?.offsetParent ? path(r, box(stop), tone) + path(box(stop), box(end), tone) : path(r, box(end), tone);
    if (tone) over += out; else under += out;
  }
  flow.querySelector('svg').innerHTML = under + over;
};
let near = null;
const light = () => {
  for (const flow of document.querySelectorAll('.u-flow')) {
    const at = near?.isConnected && flow.contains(near) ? near : null, n = at?.dataset.n, row = at?.closest('.u-lane');
    const on = !at ? [] : at.dataset.line ? [at] : [...flow.querySelectorAll('[data-line]')].filter(x => JSON.parse(x.dataset.from || '[]').includes(n) || row.contains(x) && (x.dataset.via === n || x.dataset.to === n));
    const lines = new Set(on.map(x => x.dataset.line));
    flow.classList.toggle('u-lit', lines.size > 0);
    flow.querySelectorAll('path').forEach(p => { const hit = lines.has(p.dataset.r); p.classList.toggle('u-hot', hit); if (hit) p.parentNode.append(p); });
  }
};
const point = ev => { const hit = ev.target.closest?.('.u-flow :is([data-line],[data-n])') || null; if (hit !== near) { near = hit; light(); } };
document.addEventListener('mouseover', point);
document.addEventListener('focusin', point);

const seen = new WeakSet(), sizes = new ResizeObserver(l => { l.forEach(x => draw(x.target)); light(); });
const drawAll = () => {
  document.querySelectorAll('.u-bars').forEach(box => { const t = box.querySelector('[role=slider]'); if (t.dataset.at) read(box, +t.dataset.at); else t.setAttribute('aria-valuetext', [...box.querySelectorAll('[data-t]')].at(-1)?.dataset.t || ''); });
  const flows = document.querySelectorAll('.u-flow'); if (!flows.length) return;
  flows.forEach(x => { draw(x); if (!seen.has(x)) { seen.add(x); sizes.observe(x); } });
  light();
};
document.addEventListener('ui-patched', drawAll);
document.fonts?.ready.then(drawAll);
