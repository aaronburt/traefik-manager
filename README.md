# Traefik Manager

A web control panel for Traefik v3. See how requests reach your services, and
change routes, services, middlewares and certificates without editing YAML by
hand.

![The overview: entry points, routes, middlewares and services, with one server down](docs/images/overview.png)

- **See what is running.** A map from entry points to services, with server
  status and certificate problems.
- **Edit in forms or YAML.** HTTP, TCP and UDP. Test a web address to see which
  route answers it.
- **Review before anything changes.** Traefik's own code checks each change,
  and you can undo the last apply.
- **Go back to any version.** Every change is saved in a Git repository on your
  own server, and never sent anywhere.
- **Keep your files.** It edits Traefik's dynamic YAML files, and your comments
  and layout stay.
- **Sign in safely.** A passkey, or a password and a code from an
  authenticator app, with admin and viewer accounts.

![Reviewing two changes, with the values before and after](docs/images/review.png)

It supports Traefik 3.x only, and runs only in Docker, on 64-bit x86 (amd64) and
ARM (arm64), such as a Raspberry Pi with a 64-bit system.

## Install

- **Already running Traefik?** [Add the manager to it](docs/existing-traefik.md).
- **Starting from nothing?** Use the setup below.
- **Just looking?** [Try it first](#try-it-first), no domain needed.

`example/` holds a complete Docker Compose setup. Get it from the source code of
the [latest release](https://github.com/aaronburt/traefik-manager/releases/latest).

1. Put your domain in `example/traefik/dynamic/manager.yml` and your email in
   `example/traefik/traefik.yml`.
2. Make the dynamic folder belong to the user the manager runs as, 1000 by
   default: `sudo chown -R 1000:1000 example/traefik/dynamic`. If you set
   `MANAGER_UID` and `MANAGER_GID` to use another user, also switch the `data`
   volume in `example/compose.yml` to a bind mount owned by that user (or
   `chown` it), because the named volume starts owned by `1000:1000`.
3. Put `PUBLIC_URL=https://traefik.example.com` in a file named `.env` in
   `example/`, then run `docker compose up -d` there.
4. `docker compose logs manager` shows a one-time link that creates the first
   admin. Open it in a browser.

Traefik's API has no password, and it returns password hashes from your
middlewares. The example makes it listen only on a private network that just
Traefik and the manager join. Keep it that way if you write your own setup.

Traefik mounts its configuration read-only. Mount the dynamic **folder**, not
single files: Traefik does not notice when a mounted file is replaced.

## Try it first

`try/` runs the panel with sample sites on ports 8880 and 8843, open to this
computer only. It needs Docker, and no domain. On Windows:

- Start: `try\start.cmd`. It prints a link that creates your account.
- Stop: `try\stop.cmd`, or `try\stop.cmd reset` to delete its data too.

Elsewhere, run `docker compose up -d --build --wait`, `docker compose logs manager`
and `docker compose down` in `try/`.

## Android app

A native app for a phone that does what the web panel does, plus alerts as
notifications, an optional check that the server is online and a widget on the
home screen. See
[android/README.md](android/README.md).

## Updating

Read the [release notes](https://github.com/aaronburt/traefik-manager/releases), then run this in the folder with your
`compose.yml`:

```sh
docker compose pull && docker compose up -d
```

| Tag | Gets |
| --- | --- |
| `latest` | Every release. The example uses this |
| `0.2` | Nothing. It stays on that version |

Every change merged into `main` is a release, numbered `0.2`, `0.3` and so on,
unless it only touches the Android app.
A release may need changes from you, and its notes say so. If your compose file
has `0.1`, change it to `latest`, because `0.1` gets nothing newer. Use the same
tag for the manager and its OAuth plugin:

- `ghcr.io/aaronburt/traefik-manager`
- `ghcr.io/aaronburt/traefik-manager-oauth`

When nothing in the plugin has changed, its new number is the same image as the
last one, so it reports the older version and does not need restarting.

### From the panel

Put `UPDATES=true` in `.env` and run `docker compose up -d`. Settings then has
**Updates**, for admins only. **Check for updates** downloads the newest images
for the tags in your compose file, and changes nothing that is running.
**Update** replaces Traefik, the manager or Prometheus with a container on the new image,
keeping its networks, volumes and settings. If the new one does not stay up, the
old one is started again.

It stays on your tag, so `traefik:v3.8` gets newer 3.8 releases and not 3.9. A
digest (`@sha256:`) is never updated, and images that need a registry sign-in
can't be downloaded.

Updating the manager also updates the restarter, which has a line of its own for
updating it alone. It starts its replacement, and stops itself once that one
answers. If it doesn't, the old one carries on. It refuses if another container
can write to the `/run/restarter` volume, because that may be a second restarter.
A restarter from before this was added needs `docker compose pull && docker compose up -d`
one last time.

If your compose file is not the one in `example/`, give the `restarter` service
`UPDATES: "true"`, and `MANAGER_CONTAINER` with the `container_name` of the
manager to update it too.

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

## Versions

Every change to the config files is saved as a version: an apply, an undo, a
restore, and edits made outside the panel, which it looks for once a minute and
before it changes anything. Versions are in Settings, and on the Versions tab of
each route, service and middleware. Only admins see them.

- **Undo** or **Restore** on one entry saves the old value as a change for you to
  review and apply.
- **Restore this version** writes whole files back as they were, comments
  included. It is checked like an apply, and can be undone like one. Changes you
  haven't applied yet stay.

It covers the YAML and TOML files in the dynamic folder, and `traefik.yml` if the
manager has it. That one is shown but never restored. Certificates and private
keys are not saved, so a version that needs a deleted certificate file can't be
restored.

They are kept in `versions.git` in the data folder, an ordinary Git repository
with no remote. Old versions keep what you have since removed, such as a password
in a file. In Settings, Versions, Options you can leave a file out, turn versions
off, or delete them all.

## Routes from elsewhere

The manager shows what is in the config files only. If Traefik also takes routes
from Docker labels or another provider, it keeps serving them, and
Notifications names them. Turn that provider off in `traefik.yml`, or move the
routes into the files.

## Error pages

Show your own page when a site fails. Under **Middlewares**, press **Add
middleware**, choose **Error page**, set the status codes, such as
`404, 500-599`, and write the HTML next to its preview. Then add the middleware
to the routes that should use it.

`{{status}}` and `{{message}}` in the page become the error's code and name, such
as `503` and `Service Unavailable`.

The pages are kept as files in `error-pages/` in the dynamic folder. A saved edit
is a new file, so visitors see it once you apply it. Files that nothing uses any
more are removed after a day. The manager serves the pages, so Traefik needs a
route to it, as in `example/`. While the manager is stopped, visitors see
Traefik's plain error instead.

An address that no route matches still gets Traefik's own 404, because
middlewares belong to routes.

## Restarting Traefik

No change made here needs a restart. It is there for when Traefik itself
misbehaves. It is refused while a file is broken, because a restarted Traefik
would load no file routes at all.

Access to the Docker socket is control of the whole machine, so the manager
does not have it. A second container, `restarter`, does. It has no network,
and the only thing it can do is restart the container named in
`TRAEFIK_CONTAINER`, and with `UPDATES` on, replace it,
`MANAGER_CONTAINER`, `PROMETHEUS_CONTAINER` and itself with newer images of the same tags.

## Request counts

The Routes page can show how often each web route was hit in the last 1 hour, 24
hours, 72 hours, 7 days and 30 days. An admin turns this on there, or under
Settings, Request counts. The manager
shows the lines it will add to `traefik.yml`, writes them, and restarts Traefik.
If Traefik doesn't come back, the old file is put back and Traefik is restarted
again.

It needs restarting set up, and `traefik.yml` mounted so the manager can write
it: without `:ro`, and owned by the manager's user. If the file already has a
`metrics` section, add `addRoutersLabels: true` under `metrics.prometheus`
yourself. The manager reads the counts from `/metrics` at `TRAEFIK_API_URL`;
set `TRAEFIK_METRICS_URL` if yours are elsewhere. No visitor addresses are
stored.

Once on, the overview shows totals and a chart over time above the map, and the
map puts problem routes first, then the busiest, with thicker lines for more
requests. Click a route to see its figures, and again to open it. Quiet routes
fold away once a day of counting has passed. On a phone the overview lists the
routes instead of the map.

Counting starts when it is turned on. Requests in the few seconds before Traefik
restarts can be missed.

## History and uptime

With a Prometheus container next to the manager, the panel keeps history for as
long as you choose. It draws requests, server errors and response times as
graphs, for everything or for one route, from the last hour to the last year.
Services with a health check get their uptime over 90 days, with every outage.

The setup in `example/` has it. To add it to another one, open **Settings,
History**, copy the lines into your compose file, and run `docker compose up -d`.
It needs Docker Engine 26 or newer, because the container reads its config from
the `prometheus` folder inside the manager's data volume. If your data is in a
bind mount, mount that folder instead, as `./data/prometheus:/config:ro`.

- [Request counts](#request-counts) have to be on. Without the container, they
  carry on as before.
- History starts when the container does. Earlier counts are not carried over.
- **Settings, History** sets how long to keep it and how much space it may use.
  It starts at 1 year and 5 GB. The oldest goes first when the space is full.
- The manager writes Prometheus's config, so don't edit it. Nothing else should
  reach the container, because Prometheus has no password. Keep it on the
  private network, without `ports`.
- The manager looks for it at `http://prometheus:9090`. Set `PROMETHEUS_URL` if
  yours has another name.
- Set `PROMETHEUS_CONTAINER` on the restarter to its `container_name` to update
  it [from the panel](#from-the-panel).

Response times come from Traefik's duration buckets, so they are estimates.
When the panel turns on request counts it adds finer buckets. If you turned
them on earlier, adding
`buckets: [0.01, 0.03, 0.1, 0.3, 1, 3, 10]` under `metrics.prometheus` in
`traefik.yml` makes them closer.

## Who's requesting

An admin can see which addresses and apps requested each domain over the last
hour, day or week, with the paths they asked for. Open a route and press
**Who's requesting**.

The first time, the panel shows the lines it will add to `traefik.yml` to turn on
Traefik's access log, then restarts Traefik. It needs:

- `TRAEFIK_STATIC_FILE`, `TRAEFIK_LOG_FILE` and `RESTARTER_SOCKET`, as in
  `example/compose.yml`, with Traefik's own log written to a file.
- `logs:/traefik/logs` in the `restarter` service's volumes, which lets it empty
  the access log once the manager has read it. Older compose files don't have
  this line. Add it, then run `docker compose pull` and `docker compose up -d`.

The manager keeps a week of totals. Query strings are not kept. The log is
`manager-access.log`, and it is the only file that gets emptied. If `traefik.yml`
already has a JSON access log in the same folder, the manager reads it and leaves
it alone. Behind a proxy such as Cloudflare you see the proxy's addresses unless
the entry point trusts it (`forwardedHeaders.trustedIPs`).

To turn it off, remove the `accessLog` section from `traefik.yml` and restart
Traefik. What was kept is deleted within a week.

## Logs

Admins can read Traefik's log and the latest requests under **Logs**, and search
them. The page updates by itself, and holds still while you scroll down or have
an entry open.

- **Traefik** needs `TRAEFIK_LOG_FILE`, as in `example/compose.yml`, with
  Traefik's log written to a file. It searches the last 2 MB. At Traefik's
  default log level only errors are written; `INFO` shows more.
- **Requests** come from the access log that [Who's requesting](#whos-requesting)
  turns on, up to 10 seconds late. The manager remembers the last 2,000, without
  query strings and without this panel's own background requests. After the
  manager restarts, it only has those still in the access log.

### Assist

Assist asks an AI for help in three places, which an admin can turn on or off
separately under **Settings, Assist**:

- **Logs:** what a warning or error in Traefik's log means and what to do about it
- **Route rules:** say in words what a route should match, such as "only my home
  network, but leave /status open to everyone"
- **YAML editors:** say what to change, ask what the settings do, or have a mistake
  fixed

In rules and YAML it only suggests changes. Each one has **Merge** and **Skip**, and
merging only fills in the form, so you still save, review and apply as always. A
suggestion that Traefik couldn't read is not shown. Assist can be wrong, so check
what you merge.

It is off until an admin turns it on with their own API key for one of:

- **Anthropic**
- **Google Gemini**, through its OpenAI compatible API
- **Other**, any address that speaks OpenAI's chat completions API, such as
  `https://api.openai.com/v1` or a local Ollama at `http://ollama:11434/v1`

Nothing is sent until you press **Ask Assist**. Then only that log entry, rule or
YAML goes to the provider, with your question and Traefik's version. Domains, IP
addresses, emails, web address paths and anything that looks like a password, key or
token are masked first. In YAML, so are custom header values, passwords, plugin
settings, comments and settings Traefik doesn't know. The manager puts the real
values back in the answer. **What gets sent** shows the exact text, so check it if it
holds something unusual. Names of routes and services, and the paths in rules, are not
masked.

The key is kept in `manager.json` in the data folder, and the page never gets it
back. The manager needs to reach the provider over the internet, unless it is on
your network.

## Route policies

Optional rules for your routes, under Settings, Route policies. A policy covers
every route, with exceptions, or only the ones you choose. Each covered route
needs at least one of:

- a middleware you pick, such as your sign-in page
- **Local addresses only**: an IP allowlist with nothing but private ranges in it
  (including `100.64.0.0/10`, which Tailscale uses)

A middleware also counts inside a chain, on the route's service, on its parent
routes, or on every entry point the route uses. If a route has to have two
things, make two policies.

**In the manager**, a change that would break a policy is refused, both when you
save and when you apply. That includes changing a middleware that other routes
rely on. Undoing the last apply is always allowed.

**In files edited by hand**, nothing is blocked or switched off. The route keeps
working, and shows a warning in the list, in Notifications and in your alerts.

A policy looks at which middlewares a route has, not at what they do, so it can't
tell whether a sign-in middleware is set up well. UDP routes can't have
middlewares, so make them exceptions.

## Alerts

Admins can add webhooks under Settings, Alerts: Discord, [ntfy](https://ntfy.sh),
or any address that takes JSON. A message is sent when:

- a certificate expires within 14 days, has expired, or fails to renew
- a route stops working, or breaks a [policy](#route-policies)
- a server fails its health check (Traefik only checks services that have one)
- the manager can't reach Traefik
- there are many failed sign-ins to the panel, 20 in 15 minutes unless you change it

A second message follows when it is fixed. A problem has to last a minute before
anything is sent, and it is sent once, also across restarts of the manager.
Nothing is checked until a webhook is added, and then every 30 seconds, whether
or not the page is open. The manager needs to be able to reach the address.

The JSON has `source`, `status` (`problem`, `resolved` or `test`), `severity`
(`warning` or `critical`, for problems), `title`, `message`, `time` and `panel`.

The manager runs beside Traefik, so it can't tell you that the whole machine is
off.

## Signing in

Password and a TOTP code, or a passkey. Single sign-on comes from a plugin.

Add a passkey under Settings, Passkeys. Bitwarden and other password managers
can keep it. Passkeys need `PUBLIC_URL` to be https with a domain name, and stop
working if that name changes. The password keeps working beside them. Finishing a
new setup link removes a person's passkeys.

After 5 wrong tries an address has to wait, up to 15 minutes. One IPv6 network
(a /64) counts as one address. A browser that signed in within the last 90 days
has its own tries, so somebody else's guesses don't lock it out. After 50 wrong
passwords for one person, browsers that are new to them have to wait too, wherever
they are. Passkeys are not affected by any of this. An admin can change these
rules under Settings, Sign-in rules.

**Failed sign-ins**, for admins on the same page, lists the time, address and username of each
one. It shows what was typed as the username, which can be a password typed in
the wrong box. It is kept for 30 days, and can be shorter, longer or off.

Under **Settings, Sessions** everyone sees the browsers they are signed in on, and can end
one or all of them, or change their password, which signs out their other
browsers. Phones stay paired unless you choose to remove them too.

### Visitors' real addresses

The limits need to see who is asking. If everyone seems to come from one address,
they share one limit, and Settings shows a warning when it can tell:

- `TRUSTED_PROXIES` has to include the network that Traefik reaches the manager
  from, as in `example/compose.yml`.
- With another proxy in front of Traefik, such as Cloudflare, list that proxy in
  `forwardedHeaders.trustedIPs` on Traefik's entry point.
- Docker Desktop, and Docker's own port forwarding on some setups, hide the real
  address. Browsers that signed in before keep their own tries there too.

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

The data folder holds TOTP secrets, webhook addresses and plugin settings, with
their secrets, and old versions of the config files. Protect its backups.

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

To make your own, see [Writing a plugin](docs/plugins.md).

## Settings

The manager is set up with environment variables. `PUBLIC_URL` is the only one
you must set.

| Variable | Default | |
| --- | --- | --- |
| `PUBLIC_URL` | required | The address people open |
| `DYNAMIC_DIR` | `/dynamic` | The dynamic folder, as the manager sees it |
| `TRAEFIK_DYNAMIC_DIR` | `/etc/traefik/dynamic` | The same folder, as Traefik sees it |
| `DEFAULT_FILE` | `manager.yml` | Where new entries go |
| `DATA_DIR` | `/data` | People, sessions, failed sign-ins, settings, pending changes and versions |
| `TRAEFIK_API_URL` | `http://traefik:8080` | May hold a username and password |
| `TRAEFIK_STATIC_FILE` | none | `traefik.yml`, to list certificate resolvers and turn on request counts |
| `TRAEFIK_METRICS_URL` | `/metrics` at the API address | Where the request counts are read from |
| `TRAEFIK_LOG_FILE` | none | To show Traefik's log, and why a certificate failed, which needs log level `INFO` |
| `RESTARTER_SOCKET` | none | Turns on restarting |
| `PLUGINS` | none | Such as `oauth=http://oauth:9100`. See Plugins |
| `TRUSTED_PROXIES` | none | Networks whose `X-Forwarded-For` is believed |
| `ANDROID_APP_CERT` | none | The Android app's certificate fingerprint, to allow passkeys in the app |
| `LISTEN` | `:9000` | |

## Working on it

Run the tests with `docker build --target test .`. More in
[development](docs/development.md), and the [API](docs/api.md).

## Licence

[AGPL-3.0](LICENSE). If you change Traefik Manager and let others use your
version, also over a network, you have to offer them its source code. Settings
links to it; `internal/version` holds the address. The images hold the licences
of the libraries they use, in `/licenses`. The code editor is Microsoft's
[Monaco](https://github.com/microsoft/monaco-editor), under the MIT licence. The fonts are under the
[Open Font License](web/OFL.txt).
