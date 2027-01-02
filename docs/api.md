# API

The web page is built on this JSON API.

Errors look like `{"error": "...", "problems": [{"key", "file", "message"}]}`.
`{section}` is `http/routers`, `http/services`, `http/middlewares`,
`http/serversTransports`, the same four under `tcp`, `udp/routers`,
`udp/services`, `tls/options` or `tls/stores`.

| Call | |
| --- | --- |
| `GET /api/sign-in` | Which plugins are on, does anyone have a passkey, does the first admin exist |
| `POST /api/sign-in` | `{user, password}`, answers `{token}` |
| `POST /api/sign-in/code` | `{token, code}` |
| `POST /api/sign-in/passkey/start` | Answers `{token, options}`, with WebAuthn request options as JSON |
| `POST /api/sign-in/passkey` | `{token, credential}` |
| `POST /api/sign-out` | |
| `GET /auth/start/{plugin}` | Sign in with a plugin |
| `POST /api/setup/start` | `{token}`, answers a TOTP secret and QR code |
| `POST /api/setup/finish` | `{token, password, code}`, plus `{name, email}` for the first admin |
| `GET /api/me` | |
| `GET /api/state` | Everything the web page shows, in one answer |
| `GET /api/events` | The same, as server-sent events: everything once, then only what changed |
| `POST /api/events/{id}/sync` | `{n}`, sends that stream its changes now, marked `sync: n` |
| `GET /api/overview` | Version, entry points, certificate resolvers |
| `GET /api/notifications` | What needs fixing |
| `GET /api/config/{section}` | Entries with live status |
| `GET`, `POST`, `PUT`, `DELETE /api/config/{section}/{name}` | `POST` adds, `PUT` replaces |
| `GET /api/certificates` | Uploaded and automatic |
| `POST /api/certificates` | Form with `certificate`, `key` and optional `replace` (an id) |
| `POST /api/hash` | `{password}`, answers the hash that the basicAuth middleware stores |
| `POST /api/yaml` | `{yaml}`, answers `{definition}` |
| `POST /api/error-pages` | `{name, html}`, stores a page and answers the `{service, query}` that an `errors` middleware needs. `service` can be sent to keep your own. Admins only |
| `GET /api/error-pages/{page}` | `{html}`. Admins only |
| `POST /api/error-pages/preview` | Form with `html` and `status`, answers the page. Admins only |
| `GET /error-pages/{page}/{status}` | The page as visitors see it. No sign-in, because Traefik asks for it |
| `POST /api/test-address` | `{url, method, ip, headers}`, answers the routes that match, winner first. Only `url` is required |
| `GET /api/changes` | Before and after each pending change |
| `DELETE /api/changes/{section}/{name}` | Discard one. Certificates use `tls/certificates` |
| `POST /api/apply` | |
| `POST /api/applied/{id}/confirm`, `/undo` | |
| `GET`, `DELETE /api/versions` | Saved versions of the config files, newest first, or delete them all. `how` is `first`, `apply`, `undo`, `expired` (undone because nobody confirmed it), `restore`, `file` (edited outside the panel), `main` or `back` (`traefik.yml` changed or put back) or `on` (versions were off). Admins only, like the rest of these |
| `GET /api/versions/{id}` | What that version changed. `lines` is the same as `[sign, text]` pairs, and `undo` says whether it can still be undone |
| `POST /api/versions/{id}/put-back` | `{kind, name, before}`, saves an entry as it was in that version as a pending change, or as it was just before it |
| `GET`, `POST /api/versions/{id}/restore` | See what would change, then write the files back. Answers like `/api/apply` |
| `GET /api/config/{section}/{name}/versions` | One entry's versions |
| `GET`, `PUT /api/settings/versions` | `{on, left}`, with the `path` of each file to leave out |
| `POST`, `GET /api/restart` | Start a restart, then ask how it went |
| `GET`, `POST /api/counts/setup` | See the change that turns on request counts, then apply it |
| `GET /api/history?from=&to=&route=&service=` | Requests, errors and response times over time. `from` and `to` are seconds ago. With `service`, also how many of its servers were down |
| `GET /api/uptime?zone=` | Uptime in percent, and the seconds down on each of the last 90 days, per service with a health check |
| `GET /api/uptime/{name}` | A service's outages in the last 90 days. `to` is missing while one lasts |
| `GET`, `PUT /api/settings/history` | How long history is kept (`days`, `gb`) and the space used. Admins only |
| `GET /api/visits?period=&domain=&route=` | Who requested a domain. `period` is `1h`, `24h` or `7d`. Admins only |
| `GET`, `POST /api/visits/setup` | See the change that turns on visitor details, then apply it |
| `GET /api/logs/traefik?level=&only=&q=` | The newest 300 lines of Traefik's log. `level` is `debug`, `info`, `warn` or `error`, and lines below it are left out. With `only=` instead, it answers just that level (or all when empty), repeated lines as one with `times` and `since`, and `counts` per level. Admins only |
| `GET /api/logs/requests?level=&only=&q=` | The newest 300 requests. `level` is `error` (400 and up) or `server` (500 and up). With `only=` instead, it answers just `failed` (5xx), `refused` (4xx) or `ok` (or all when empty), and `counts` of each. Admins only |
| `POST /api/logs/explain` | `{text}`, the `ask` text of a log line, answers `{answer, model}`. It goes to the AI provider, masked again first. Admins only |
| `POST /api/assist/suggest` | `{kind, part, type, ask, now, problem, set}` answers `{note, result, addresses, model}`. `part` is `rule`, `yaml` for a whole definition, or `extra` for a form's extra settings, where `type` is the middleware's type and `set` names the settings in the form. `now` is the current text and `result` the whole new one, already checked, or missing when nothing should change. `addresses` is a rule's simple form. With `preview`, it sends nothing and answers the exact text as `{question, masked}`. Nothing is saved. Admins only |
| `GET /api/policies` | `{on, rules}` |
| `PUT /api/policies` | `{on}` |
| `POST /api/policies`, `PUT`, `DELETE /api/policies/{id}` | `{name, all, routes, middlewares, local}`. `routes` are like `http/app`, and are the exceptions when `all` is true |
| `POST /api/policies/check` | The same, answers the routes that break it now |
| `GET /api/updates`, `POST /api/updates/check` | What can be updated, and look for newer images |
| `POST /api/updates/{id}` | Update `traefik`, `manager` (and the restarter with it) or `restarter`, after a check found something |
| `GET`, `POST /api/people`, `PATCH`, `DELETE /api/people/{id}` | |
| `POST /api/people/{id}/reset` | A new setup link. It signs them out everywhere |
| `GET /api/settings`, `PUT /api/settings/idle` | |
| `PUT /api/settings/sign-in` | Any of `{tries, waitMinutes, remember, limitPerson, keepDays, alertAfter}`. `0` turns off `keepDays` and `alertAfter` |
| `GET`, `PUT`, `DELETE /api/settings/assist` | `{on, provider, address, model, key, places}`, with `provider` `anthropic`, `gemini` or `openai`. `address` is for `openai` only. An empty `key` keeps the saved one for the same provider and address. `hasKey` comes back in its place. `places` is any of `logs`, `rules` and `yaml`, and stays as it was when left out. Admins only |
| `GET`, `DELETE /api/sign-ins` | Failed sign-ins, newest first, or clear them. `why` is `password`, `code`, `passkey`, `pairing`, `account` or `blocked`. Admins only |
| `GET`, `POST /api/webhooks` | `POST` takes `{name, format, url, token}`, with `format` `discord`, `ntfy` or `json`. Addresses are not given back in full |
| `POST /api/webhooks/{id}/test`, `DELETE /api/webhooks/{id}` | |
| `GET /api/plugins`, `GET`, `PUT /api/plugins/{id}` | `PUT` takes `{on, settings}` |
| `GET /api/passkeys`, `DELETE /api/passkeys/{id}` | Your own passkeys |
| `POST /api/passkeys/start`, `POST /api/passkeys` | Add one: WebAuthn creation options, then `{token, credential}`. The app sends `{code}` from the authenticator to the first |
| `GET /api/sessions`, `DELETE /api/sessions/{id}` | The browsers you are signed in on |
| `POST /api/sessions/end` | `{here, phones}`, ends your other sessions, and with these also this one and your phones |
| `POST /api/password` | `{current, password, phones}`. Ends your other sessions. The app also sends `code` |
| `GET /api/devices`, `DELETE /api/devices/{id}` | Phones signed in with the app. Admins see everyone's |
| `POST /api/devices/pair` | A one-use link and QR code for the app, for 5 minutes. The app sends `{code}` |
| `POST /api/devices/claim` | `{code, name}` from that link, answers `{token}` |
| `PUT`, `DELETE /api/devices/current/push` | `{url, p256dh, auth}`, a Web Push address for this phone. Admins only |
| `POST /api/devices/current/mute` | `{key, minutes}`, no alerts about one thing on this phone |

The app sends `Authorization: Bearer <token>` in place of the cookie. It gets a
token from `/api/devices/claim`, or from `/api/sign-in/code` when that has a
`device` name, as do `/api/sign-in/passkey` and `/api/setup/finish`. A token
lasts until the phone is removed, the person is reset or removed, or it goes
unused for 90 days.

With `ANDROID_APP_CERT` set, `GET /.well-known/assetlinks.json` names the app
and passkeys made in it are accepted.

`POST` and `PUT` on an entry take one of:

- `{"yaml": "..."}`, the whole entry.
- `{"definition": {...}}` in Traefik's own shape. Routes can send
  `"addresses": [{"host", "match": "all|prefix|exact|regex", "path", "also"}]`
  instead of a rule. `host` is `*` for any domain. `also` lists more conditions,
  as `{"type", "not", "key", "values"}`: `type` is a Traefik matcher such as
  `Method`, `ClientIP` or `Header`, `key` names a header or query parameter, and
  `Method`, `ClientIP` and `ALPN` take several values, any of which may match. `"extra"` holds more YAML to merge in.

Requests that a page makes on a timer should send `X-Background: 1`, so that
they don't keep an idle session alive.

The page is filled from `/api/events` and stays connected while it is in view.
A proxy in front of the manager has to pass the stream through as it arrives, so
don't put a buffering middleware on the panel's route.

Routes come back with `addresses` when they only use domains and paths. A route
with more conditions has `matches` instead, in the same shape, for admins only.
A rule that fits neither has only `definition.rule`.
