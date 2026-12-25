# Traefik Manager

A control panel for Traefik v3. It edits Traefik's dynamic YAML files, checks
every change with Traefik's own code, and reads Traefik's API to show what is
running. It supports Traefik 3.x only.

It runs only in Docker, on 64-bit x86 (amd64) and ARM (arm64), such as a
Raspberry Pi with a 64-bit system.

One program serves the web page (`web/`, plain HTML, CSS and JavaScript with no
build step) and the JSON API behind it.

## Try it first

`try/` runs the panel with sample sites on ports 8880 and 8843, open to this
computer only. It needs Docker, and no domain. On Windows:

- Start: `try\start.cmd`. It prints a link that creates your account.
- Stop: `try\stop.cmd`, or `try\stop.cmd reset` to delete its data too.

Elsewhere, run `docker compose up -d --build --wait`, `docker compose logs manager`
and `docker compose down` in `try/`.

## Set it up

`example/` holds a complete Docker Compose setup. Get it from the source code of
the [latest release](https://github.com/aaronburt/traefik-manager/releases/latest).

1. Put your domain in `example/traefik/dynamic/manager.yml` and your email in
   `example/traefik/traefik.yml`.
2. Make the dynamic folder belong to the user the manager runs as, 1000 by
   default: `sudo chown -R 1000:1000 example/traefik/dynamic`. Set
   `MANAGER_UID` and `MANAGER_GID` to use another one.
3. Put `PUBLIC_URL=https://traefik.example.com` in a file named `.env` in
   `example/`, then run `docker compose up -d` there.
4. `docker compose logs manager` shows a one-time link that creates the first
   admin. Open it in a browser.

Traefik's API has no password, and it returns password hashes from your
middlewares. The example makes it listen only on a private network that just
Traefik and the manager join. Keep it that way if you write your own setup.

Traefik mounts its configuration read-only. Mount the dynamic **folder**, not
single files: Traefik does not notice when a mounted file is replaced.

Already running Traefik? [Add the manager to it](docs/existing-traefik.md).

## Updating

Read the [release notes](CHANGELOG.md), then run this in the folder with your
`compose.yml`:

```sh
docker compose pull && docker compose up -d
```

| Tag | Gets |
| --- | --- |
| `0.1` | Fixes only. The example uses this |
| `0.1.0` | Nothing. It stays on that version |
| `latest` | Every release, also ones that need changes from you |

Until 1.0, a new middle number, such as 0.2, may need changes from you. The
release notes say which. Use the same tag for the manager and its OAuth plugin:

- `ghcr.io/aaronburt/traefik-manager`
- `ghcr.io/aaronburt/traefik-manager-oauth`

## Settings

| Variable | Default | |
| --- | --- | --- |
| `PUBLIC_URL` | required | The address people open |
| `DYNAMIC_DIR` | `/dynamic` | The dynamic folder, as the manager sees it |
| `TRAEFIK_DYNAMIC_DIR` | `/etc/traefik/dynamic` | The same folder, as Traefik sees it |
| `DEFAULT_FILE` | `manager.yml` | Where new entries go |
| `DATA_DIR` | `/data` | People, sessions, settings and pending changes |
| `TRAEFIK_API_URL` | `http://traefik:8080` | May hold a username and password |
| `TRAEFIK_STATIC_FILE` | none | `traefik.yml`, to list certificate resolvers |
| `TRAEFIK_LOG_FILE` | none | To show why a certificate failed. Needs log level `INFO` |
| `RESTARTER_SOCKET` | none | Turns on restarting |
| `PLUGINS` | none | Such as `oauth=http://oauth:9100`. See Plugins |
| `TRUSTED_PROXIES` | none | Networks whose `X-Forwarded-For` is believed |
| `LISTEN` | `:9000` | |

## How a change is made

1. **Saving** checks the change and keeps it. The files are not touched. It is
   refused if Traefik would reject it, if it names something that does not
   exist, or if it needs a newer Traefik than the one running.
2. **Applying** writes only the lines that differ, so comments and layout
   stay. It is refused if someone edited the same entry by hand meanwhile.
3. The manager waits until Traefik's API shows the change.
4. A change that reaches the manager's own route is **undone after 60
   seconds** unless it is confirmed. The last apply can be undone at any time,
   as long as nobody has edited those files since.

Read-only in the manager: entry points, TOML files, files
with Go templates (`{{`), and entries that share values through YAML anchors.

## Routes from elsewhere

The manager shows what is in the config files only. If Traefik also takes routes
from Docker labels or another provider, it keeps serving them, and
Notifications names them. Turn that provider off in `traefik.yml`, or move the
routes into the files.

## Restarting Traefik

No change made here needs a restart. It is there for when Traefik itself
misbehaves. It is refused while a file is broken, because a restarted Traefik
would load no file routes at all.

Access to the Docker socket is control of the whole machine, so the manager
does not have it. A second container, `restarter`, does. It has no network,
and the only thing it can do is restart the container named in
`TRAEFIK_CONTAINER`.

## Signing in

Password and a TOTP code. Single sign-on comes from a plugin.

| Role | Can |
| --- | --- |
| `viewer` | Look at names, addresses, what is connected to what, and status. Other settings, the YAML and the reasons for errors are for admins, because they can hold credentials |
| `admin` | Everything: change, apply and undo, manage people and settings, and restart Traefik |

Locked out:

```sh
docker compose stop manager
docker compose run --rm manager reset-access you@example.com
docker compose start manager
```

The data folder holds TOTP secrets and plugin settings, with their secrets. Protect its
backups.

## Plugins

A plugin is a separate container. Name it in `PLUGINS`, then turn it on under
Settings, Plugins. There is no way to add one from the page, because a sign-in
plugin can sign in as anyone who has an account. Run only plugins you trust, on
a network that only the manager shares with them.

### OAuth sign-in

The one plugin so far, `ghcr.io/aaronburt/traefik-manager-oauth`. No setup runs
it unless you add it. It signs people in with an OpenID Connect provider. It only lets in
people who were already added, by verified email. Give your provider the
redirect address that its settings page shows.

To add it to `example/`, put this in `.env` there, run `docker compose up -d`,
then turn it on under Settings, Plugins. On Windows, use `;` instead of `:`
between the two names.

```sh
COMPOSE_FILE=compose.yml:compose.oauth.yml
```

For `try/`, start it with
`docker compose -f compose.yml -f compose.oauth.yml up -d --build --wait`.

### Writing one

A plugin is an HTTP server that keeps nothing: the manager stores its settings
and sends them with each request. The types are in
[`internal/plugin`](internal/plugin/plugin.go).

| Call | Receives | Answers |
| --- | --- | --- |
| `GET /plugin` | | `{protocol: 1, name, type: "sign-in", version, button, fields}` |
| `POST /check` | `{settings}` | `204`, or `422 {error}` |
| `POST /sign-in/start` | `{settings, redirectUrl, state}` | `{url, data}` |
| `POST /sign-in/finish` | `{settings, redirectUrl, query, data}` | `{email}` or `{failure: "provider" \| "email"}` |

Each entry in `fields` is `{key, label, kind, required}`, where `kind` is
`text`, `url` or `secret`. A saved secret is never shown again, and is dropped
if a `url` field changes. Only answer with an email address that you know
belongs to the person.

## API

Errors look like `{"error": "...", "problems": [{"key", "file", "message"}]}`.
`{section}` is `http/routers`, `http/services`, `http/middlewares`,
`http/serversTransports`, the same four under `tcp`, `udp/routers`,
`udp/services`, `tls/options` or `tls/stores`.

| Call | |
| --- | --- |
| `GET /api/sign-in` | Which plugins are on, does the first admin exist |
| `POST /api/sign-in` | `{user, password}`, answers `{token}` |
| `POST /api/sign-in/code` | `{token, code}` |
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
| `POST /api/test-address` | `{url}`, answers the routes that match, winner first |
| `GET /api/changes` | Before and after each pending change |
| `DELETE /api/changes/{section}/{name}` | Discard one. Certificates use `tls/certificates` |
| `POST /api/apply` | |
| `POST /api/applied/{id}/confirm`, `/undo` | |
| `POST`, `GET /api/restart` | Start a restart, then ask how it went |
| `GET`, `POST /api/people`, `PATCH`, `DELETE /api/people/{id}` | |
| `POST /api/people/{id}/reset` | A new setup link. It signs them out everywhere |
| `GET /api/settings`, `PUT /api/settings/idle` | |
| `GET /api/plugins`, `GET`, `PUT /api/plugins/{id}` | `PUT` takes `{on, settings}` |

`POST` and `PUT` on an entry take one of:

- `{"yaml": "..."}`, the whole entry.
- `{"definition": {...}}` in Traefik's own shape. Routes can send
  `"addresses": [{"host", "match": "all|prefix|exact|regex", "path"}]` instead
  of a rule. `"extra"` holds more YAML to merge in.

Requests that a page makes on a timer should send `X-Background: 1`, so that
they don't keep an idle session alive.

The page is filled from `/api/events` and stays connected while it is in view.
A proxy in front of the manager has to pass the stream through as it arrives, so
don't put a buffering middleware on the panel's route.

## Working on it

```sh
docker build --target test .
```

With Go installed, on Linux, this also tries it against a real Traefik. It uses
ports 18000, 18080 and 18443:

```sh
go test -tags live ./test -traefik v3.8
```

CI runs the tests on both architectures, and fails on known vulnerabilities:
[govulncheck](https://go.dev/doc/security/vuln/) for the Go code and
[Grype](https://github.com/anchore/grype) for the images. It also runs every
Monday. Dependabot opens a pull request each week for newer dependencies.

`third_party/ext` stands in for an empty module that Traefik never published.

When a new Traefik 3.x comes out, update the module and its `replace` lines in
`go.mod`, `LibraryMinor`, and `internal/traefik/since.json`, which lists the
release that added each setting:

```sh
go run ./tools/since DIR_3.0 DIR_3.1 ... # one unpacked Traefik module per release, writes since.json
```

### Releasing

Add a section on top of `CHANGELOG.md`, headed by the version, such as
`## 0.2.0`. Merging it into `main` runs CI, publishes both images, and creates
the tag and the release with that section as its notes. If that fails, fix the
cause and run Actions, Release, Run workflow.

A version such as `0.2.0-rc.1` is published as a pre-release, and leaves
`latest` and `0.2` alone.

## Licence

[AGPL-3.0](LICENSE). If you change Traefik Manager and let others use your
version, also over a network, you have to offer them its source code. Settings
links to it; `internal/version` holds the address. The images hold the licences
of the libraries they use, in `/licenses`. The fonts are under the
[Open Font License](web/OFL.txt).
