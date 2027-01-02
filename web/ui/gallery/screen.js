import { patch } from '../ui.js';
import { LAYOUTS, pick } from './layouts.js';

const look = new URLSearchParams(location.search);
for (const k of ['zoom', 'contrast', 'motion']) if (look.get(k)) document.documentElement.dataset[k] = look.get(k);
const draw = () => {
  const at = location.hash.slice(1), name = LAYOUTS[at] ? at : { services: 'list', middlewares: 'list', certificates: 'list' }[at] || 'overview';
  patch(document.getElementById('screen'), LAYOUTS[name].screen());
  document.documentElement.dataset.layout = name;
};
addEventListener('hashchange', () => { draw(); scrollTo(0, 0); });
document.addEventListener('ui-pick', ev => { if (ev.detail.id != null) { pick(ev.detail.id); draw(); } });
document.addEventListener('submit', ev => ev.preventDefault());
document.addEventListener('click', ev => { if (ev.target.closest('[data-a=skip]')) { ev.preventDefault(); document.getElementById('main').focus(); } });
draw();
