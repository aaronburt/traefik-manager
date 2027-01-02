export const TYPES = {
  headers: ['Response headers', [['stsSeconds', 'Tell browsers to use HTTPS for (seconds)', 'num'], ['frameDeny', 'Block the site from being shown in a frame', 'bool'], ['contentTypeNosniff', 'Stop browsers guessing file types', 'bool']]],
  rateLimit: ['Rate limit', [['average', 'Requests allowed per second, for each visitor', 'num'], ['burst', 'Extra requests allowed in a burst', 'num']]],
  compress: ['Compression', []],
  stripPrefix: ['Remove path prefix', [['prefixes', 'Prefixes to remove, one on each line', 'list']]],
  ipAllowList: ['Allowed IP addresses', [['sourceRange', 'Addresses or CIDR ranges, one on each line', 'list']]],
  redirectScheme: ['Redirect to HTTPS', [['permanent', 'Tell browsers to remember the redirect', 'bool']]],
  basicAuth: ['Password prompt', [['users', 'Users, one on each line as name:password', 'list'], ['removeHeader', 'Hide the password from the service', 'bool']]],
  errors: ['Error page', [['status', 'Status codes', 'codes']]],
};
export const MATCH = { all: 'Any path', prefix: 'Starts with', exact: 'Exactly', regex: 'Regex' };
export const CONDITIONS = {
  Method: ['Method', 'GET, POST', 'list'], ClientIP: ['Visitor IP', '192.168.0.0/16, 10.0.0.5', 'list'], ALPN: ['Protocol (ALPN)', 'h2, http/1.1', 'list'],
  Header: ['Header', 'Value', 'key'], HeaderRegexp: ['Header, regex', '^v[0-9]+$', 'key'], Query: ['Query parameter', 'Value', 'key'], QueryRegexp: ['Query parameter, regex', '^[0-9]+$', 'key'],
  PathPrefix: ['Path prefix', '/shop'], Path: ['Path', '/shop'], PathRegexp: ['Path, regex', '^/item/[0-9]+$'], Host: ['Domain', 'app.example.com'], HostRegexp: ['Domain, regex', '^.+\\.example\\.com$'],
  HostSNI: ['Domain', 'db.example.com'], HostSNIRegexp: ['Domain, regex', '^.+\\.example\\.com$'],
};
export const conditionsFor = p => p === 'tcp' ? ['ClientIP', 'ALPN', 'HostSNI', 'HostSNIRegexp'] : Object.keys(CONDITIONS).filter(t => t !== 'ALPN' && !t.startsWith('HostSNI'));
export const isKeyed = t => CONDITIONS[t][2] === 'key';
const isList = t => CONDITIONS[t][2] === 'list';
const valuesOf = c => isList(c.type) ? c.value.split(',').map(x => x.trim()).filter(Boolean).map(x => c.type === 'Method' ? x.toUpperCase() : x) : c.value ? [c.value] : [];
export const condition = c => ({ type: c.type, not: c.not === 'not', ...(isKeyed(c.type) ? { key: c.key.trim() } : {}), values: valuesOf(c) });
const conditionForm = c => ({ type: c.type, not: c.not ? 'not' : 'is', key: c.key || '', value: (c.values || []).join(', ') });
export const newAddress = () => ({ host: '', match: 'all', path: '', also: [] });
export const conditionText = c => {
  const label = CONDITIONS[c.type][0], name = label.replace(', regex', '') + (isKeyed(c.type) ? ' ' + c.key : ''), not = c.not === 'not', v = valuesOf(c).join(' or ') || 'empty';
  if (c.type === 'PathPrefix') return `Path ${not ? 'doesn\'t start' : 'starts'} with ${v}`;
  return `${name} ${label.endsWith('regex') ? not ? 'doesn\'t match' : 'matches' : not ? 'is not' : 'is'} ${v}`;
};
export const STRATEGIES = { wrr: 'Taking turns', p2c: 'Picking the less busy of two servers', hrw: 'Keeping each visitor on one server', leasttime: 'Picking the fastest server' };

export const get = (o, k) => {
  if (!o || typeof o !== 'object') return undefined;
  if (k in o) return o[k];
  const f = Object.keys(o).find(x => x.toLowerCase() === k.toLowerCase());
  return f && o[f];
};
const without = (o, keys) => Object.fromEntries(Object.entries(o || {}).filter(([k]) => !keys.some(x => x.toLowerCase() === k.toLowerCase())));
export const bare = n => String(n ?? '').replace(/@file$/, '');
const on = v => v === true || String(v).toLowerCase() === 'true';

const plainText = v => /^[A-Za-z_/][\w./-]*$/.test(v) && !/^(true|false|null|yes|no|on|off|y|n)$/i.test(v);
const scalar = v => v === null || v === undefined ? 'null' : typeof v === 'string' && !plainText(v) ? JSON.stringify(v) : String(v);
export const yaml = (v, pad = '') => {
  if (Array.isArray(v)) return v.map(x => {
    if (x === null || typeof x !== 'object') return `${pad}- ${scalar(x)}\n`;
    if (!Object.keys(x).length) return `${pad}- ${Array.isArray(x) ? '[]' : '{}'}\n`;
    return pad + '- ' + yaml(x, pad + '  ').slice(pad.length + 2);
  }).join('');
  return Object.entries(v || {}).map(([k, x]) => {
    const key = pad + scalar(k) + ':';
    if (x === null || typeof x !== 'object') return `${key} ${scalar(x)}\n`;
    if (!Object.keys(x).length) return `${key} ${Array.isArray(x) ? '[]' : '{}'}\n`;
    return `${key}\n${yaml(x, pad + '  ')}`;
  }).join('');
};
const indent = (t, pad) => t.replace(/\s+$/, '').split('\n').map(l => l && pad + l).join('\n') + '\n';

const reEsc = s => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
const call = (name, ...args) => `${name}(${args.map(x => `\`${x}\``).join(', ')})`;
const addrTerms = (a, p) => {
  const cs = (a.also || []).map(condition), out = [];
  if (p === 'tcp') { if (a.host !== '*' || !cs.some(c => !c.not && c.type.startsWith('HostSNI'))) out.push(call('HostSNI', a.host)); }
  else if (a.host !== '*') out.push(a.host.startsWith('*.') ? call('HostRegexp', `^[^.]+${reEsc(a.host.slice(1))}$`) : call('Host', a.host));
  if (p !== 'tcp' && a.match !== 'all') out.push(call({ prefix: 'PathPrefix', exact: 'Path', regex: 'PathRegexp' }[a.match], a.path));
  for (const c of cs) {
    const ts = c.key != null ? [call(c.type, c.key, ...c.values)] : c.values.map(v => call(c.type, v));
    if (c.not) out.push(...ts.map(t => '!' + t));
    else out.push(ts.length > 1 && out.length + cs.length > 1 ? `(${ts.join(' || ')})` : ts.join(' || '));
  }
  return out.length ? out : [call('PathPrefix', '/')];
};
export const rule = d => d.proto === 'udp' ? '' : d.custom != null ? d.custom : d.addr.map(a => addrTerms(a, d.proto)).map((t, i, l) => l.length > 1 && t.length > 1 ? `(${t.join(' && ')})` : t.join(' && ')).join(' || ');
export const showAddr = (a, p) => {
  const path = p === 'tcp' || a.match === 'all' ? '' : a.path + (a.match === 'prefix' ? '*' : a.match === 'regex' ? ' (regex)' : '');
  const also = (a.also || []).map(c => conditionText(c.values ? conditionForm(c) : c));
  return [a.host === '*' && p !== 'tcp' ? path ? `Any domain, ${path}` : also.length ? '' : 'Any domain' : a.host + path, ...also].filter(Boolean).join(', ');
};
const ROUTE = ['rule', 'entryPoints', 'middlewares', 'service', 'priority', 'tls'];

export const entryTls = (eps, names) => {
  const web = eps.filter(p => p.protocol !== 'udp' && p.name !== 'traefik'), def = web.filter(p => p.asDefault);
  return (names?.length ? eps.filter(p => names.includes(p.name)) : def.length ? def : web).find(p => p.tls);
};
export const routeForm = it => {
  const v = it.definition, t = get(v, 'tls'), proto = it.kind.split('/')[0];
  const addr = it.addresses || it.matches, names = [get(v, 'service'), get(t, 'options'), ...(get(v, 'middlewares') || [])].filter(n => n && bare(n) !== n);
  return {
    proto, name: it.name, isNew: false, err: {}, written: Object.fromEntries(names.map(n => [bare(n), n])),
    addr: addr ? addr.map(a => ({ ...a, also: (a.also || []).map(conditionForm) })) : [newAddress()],
    custom: addr || proto === 'udp' ? null : String(get(v, 'rule') ?? ''),
    ep: [...(get(v, 'entryPoints') || [])], anyEp: !get(v, 'entryPoints')?.length, svc: bare(get(v, 'service')), mw: (get(v, 'middlewares') || []).map(bare),
    tls: t === undefined ? 'off' : get(t, 'certResolver') ? 'r:' + get(t, 'certResolver') : 'file',
    opt: bare(get(t, 'options')) || 'default', tlsRest: without(t, ['certResolver', 'options']),
    prio: get(v, 'priority') ? String(get(v, 'priority')) : '', extra: yaml(without(v, ROUTE)).trimEnd(),
  };
};
export const routeDef = d => {
  const o = {}, r = rule(d), as = n => d.written?.[n] || n;
  if (r) o.rule = r;
  if (d.ep.length) o.entryPoints = d.ep;
  if (d.mw.length) o.middlewares = d.mw.map(as);
  if (d.svc) o.service = as(d.svc);
  if (d.prio) o.priority = +d.prio;
  if (d.tls !== 'off' && d.proto !== 'udp') {
    o.tls = { ...d.tlsRest };
    if (d.tls.startsWith('r:')) o.tls.certResolver = d.tls.slice(2);
    if (d.opt !== 'default') o.tls.options = as(d.opt);
  }
  return o;
};
export const routeYaml = d => yaml({ [d.proto]: { routers: { [d.name || 'new-route']: routeDef(d) } } }) + (d.extra.trim() ? indent(d.extra, '      ') : '');

const lbKeys = p => p === 'http' ? ['servers', 'strategy', 'healthCheck', 'sticky'] : ['servers'];
const urlKey = p => p === 'http' ? 'url' : 'address';
export const serviceForm = it => {
  const v = it.definition, proto = it.kind.split('/')[0], lb = get(v, 'loadBalancer');
  if (!lb || Object.keys(v).length > 1) return { id: it.name, proto, err: {}, yaml: yaml(v).trimEnd() };
  const hc = get(lb, 'healthCheck');
  return {
    id: it.name, proto, err: {}, servers: structuredClone(get(lb, 'servers') || []).map(s => ({ url: String(get(s, urlKey(proto)) ?? ''), rest: without(s, [urlKey(proto)]) })),
    check: String(get(hc, 'path') ?? ''), checkRest: without(hc, ['path']), strategy: get(lb, 'strategy') || 'wrr', strategySet: !!get(lb, 'strategy'),
    sticky: get(lb, 'sticky') !== undefined, stickyWas: get(lb, 'sticky'), extra: yaml(without(lb, lbKeys(proto))).trimEnd(),
  };
};
export const serviceDef = d => {
  const lb = { servers: d.servers.map(s => ({ [urlKey(d.proto)]: s.url, ...s.rest })) };
  if (d.proto === 'http') {
    if (d.strategy !== 'wrr' || d.strategySet) lb.strategy = d.strategy;
    if (d.check) lb.healthCheck = { path: d.check, ...d.checkRest };
    if (d.sticky) lb.sticky = d.stickyWas ?? { cookie: {} };
  }
  return { loadBalancer: lb };
};
export const serversOf = it => {
  const l = get(get(it.definition, 'loadBalancer'), 'servers') || [];
  return l.map(s => String(get(s, 'url') ?? get(s, 'address') ?? ''));
};

export const pageOf = c => String(get(c, 'query') ?? '').match(/^\/error-pages\/([A-Za-z0-9][\w.-]*)\/\{status\}$/)?.[1];
export const typeOf = v => {
  const k = Object.keys(v || {}), t = k.length === 1 ? Object.keys(TYPES).find(t => t.toLowerCase() === k[0].toLowerCase()) : undefined;
  return t === 'errors' && !pageOf(v[k[0]]) ? undefined : t;
};
const fieldsOf = t => [...TYPES[t][1].map(f => f[0]), ...(t === 'redirectScheme' ? ['scheme'] : t === 'errors' ? ['service', 'query'] : [])];
export const codes = t => String(t ?? '').split(/[\s,]+/).filter(Boolean);
export const PAGE_HTML = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{message}}</title>
<style>
  body { margin: 0; min-height: 100vh; display: grid; place-content: center; text-align: center; font-family: system-ui, sans-serif; color: #1a1d21; background: #f4f5f7; }
  h1 { margin: 0; font-size: 5rem; }
</style>
</head>
<body>
  <h1>{{status}}</h1>
  <p>{{message}}</p>
</body>
</html>
`;
export const middlewareForm = it => {
  const v = it.definition, proto = it.kind.split('/')[0], type = proto === 'http' ? typeOf(v) : undefined;
  if (!type) return { id: it.name, proto, type: 'yaml', err: {}, yaml: yaml(v).trimEnd() };
  const c = get(v, type) || {}, f = {};
  for (const [k, , t] of TYPES[type][1]) { const x = get(c, k); f[k] = t === 'bool' ? on(x) : t === 'list' ? [].concat(x || []).join('\n') : t === 'codes' ? [].concat(x || []).join(', ') : x === undefined ? '' : String(x); }
  return { id: it.name, proto, type, v: f, scheme: get(c, 'scheme') || 'https', ...(type === 'errors' ? { page: pageOf(c), service: get(c, 'service'), query: get(c, 'query') } : {}), err: {}, extra: yaml(without(c, fieldsOf(type))).trimEnd() };
};
export const lines = t => (t || '').split('\n').map(s => s.trim()).filter(Boolean);
export const middlewareDef = d => {
  const v = {};
  if (d.type === 'redirectScheme') v.scheme = d.scheme || 'https';
  for (const [k, , t] of TYPES[d.type][1]) { const y = d.v[k]; if (t === 'list') { if (lines(y).length) v[k] = lines(y); } else if (t === 'codes') { if (codes(y).length) v[k] = codes(y); } else if (t === 'num') { if (y) v[k] = /^\d+$/.test(y) ? +y : y; } else if (y) v[k] = true; }
  if (d.type === 'errors') Object.assign(v, d.service && { service: d.service }, d.query && { query: d.query });
  return { [d.type]: v };
};

export const middlewareCode = d => {
  const v = middlewareDef(d)[d.type], inner = (Object.keys(v).length ? yaml(v) : '') + (d.extra?.trim() ? d.extra.replace(/\s+$/, '') + '\n' : '');
  return inner ? `${d.type}:\n${indent(inner, '  ')}`.trimEnd() : `${d.type}: {}`;
};

const yes = b => b ? 'On' : 'Off';
export const facts = (kind, v, addresses, resolver, full = true, eps = []) => {
  if (!v) return {};
  const [proto, what] = kind.split('/'), it = { kind, name: '', definition: v, addresses }, rest = t => t.trim() ? { 'Other settings': t.trim().split('\n') } : {};
  if (what === 'routers') {
    const d = routeForm(it), from = proto === 'http' && d.tls === 'off' && entryTls(eps, d.ep);
    return { Addresses: addresses ? addresses.map(a => showAddr(a, proto)) : '', 'Hand-written rule': d.custom ?? '', Service: d.svc, 'Middlewares, in order': d.mw,
      HTTPS: proto === 'udp' ? '' : from ? `From entry point ${from.name}` : d.tls === 'off' ? 'No HTTPS' : d.tls === 'file' ? 'Uploaded certificate' : resolver(d.tls.slice(2)), 'TLS rules': from ? from.tlsOptions || 'default' : d.tls === 'off' ? '' : d.opt,
      'Entry points': d.ep.length ? d.ep : 'All', Priority: d.prio || 'Automatic', ...rest(yaml(d.tlsRest) + d.extra) };
  }
  if (what === 'services') {
    const d = serviceForm(it);
    if (!d.yaml) return { Servers: d.servers.map(s => s.url), ...(proto === 'http' ? { 'Health check path': d.check || 'No checks', 'Shares requests by': STRATEGIES[d.strategy] || d.strategy, 'Same server for each visitor': yes(d.sticky) } : {}),
      ...rest(d.servers.map(s => Object.keys(s.rest).length ? yaml({ [s.url]: s.rest }) : '').join('') + yaml(d.checkRest) + d.extra) };
  }
  if (what === 'middlewares') {
    if (!full) return { 'What it does': TYPES[typeOf(v)]?.[0] || Object.keys(v)[0] || '' };
    const d = middlewareForm(it);
    if (d.type !== 'yaml') return { 'What it does': TYPES[d.type][0], ...Object.fromEntries(TYPES[d.type][1].map(([f, l, t]) => [l.split(', one on')[0], t === 'bool' ? yes(d.v[f]) : t === 'list' ? lines(d.v[f]) : d.v[f]])), ...(d.page ? { 'Page file': d.page + '.html' } : {}), ...rest(d.extra) };
  }
  if (kind === 'tls/options') return { 'Oldest version allowed': tlsName(get(v, 'minVersion')), 'Unknown domains': on(get(v, 'sniStrict')) ? 'Refused' : 'Get the default certificate', ...rest(yaml(without(v, ['minVersion', 'sniStrict']))) };
  return !full && !Object.keys(v).length ? {} : { Settings: yaml(v).trim().split('\n') };
};
export const tlsName = v => ({ VersionTLS10: 'TLS 1.0', VersionTLS11: 'TLS 1.1', VersionTLS13: 'TLS 1.3' })[v] || 'TLS 1.2';
export const tlsForm = (name, v) => ({ id: name, min: get(v, 'minVersion') || 'VersionTLS12', sni: on(get(v, 'sniStrict')), extra: yaml(without(v, ['minVersion', 'sniStrict'])).trimEnd(), err: {} });
export const formKeys = d => d.addr ? ROUTE : d.servers ? lbKeys(d.proto) : d.min ? ['minVersion', 'sniStrict'] : TYPES[d.type] ? fieldsOf(d.type) : [];
export const tlsDef = d => ({ minVersion: d.min, ...(d.sni ? { sniStrict: true } : {}) });

export const diff = (x, y) => {
  const a = x ? x.trimEnd().split('\n') : [], b = y ? y.trimEnd().split('\n') : [], m = a.length, n = b.length;
  const t = Array.from({ length: m + 1 }, () => Array(n + 1).fill(0));
  for (let i = m; i--;) for (let j = n; j--;) t[i][j] = a[i] === b[j] ? 1 + t[i + 1][j + 1] : Math.max(t[i + 1][j], t[i][j + 1]);
  const o = []; let i = 0, j = 0;
  while (i < m || j < n) if (i < m && j < n && a[i] === b[j]) { o.push([' ', a[i++]]); j++; } else if (i < m && (j >= n || t[i + 1][j] >= t[i][j + 1])) o.push(['-', a[i++]]); else o.push(['+', b[j++]]);
  return o;
};
