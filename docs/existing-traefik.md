# Add Traefik Manager to a Traefik you already run

This guide is for a Traefik v3 that already runs in Docker Compose on a 64-bit
machine. To start from nothing, use [`example/`](../example) instead.

The manager edits Traefik's dynamic configuration **files** and nothing else.
Routes that come from Docker labels keep working, but the manager can't show or
edit them until you [move them into files](#5-move-routes-out-of-docker-labels).
You can do that one app at a time.

In the examples, the manager is at `traefik.example.com`, the certificate
resolver is called `letsencrypt`, and an app called `photos` listens on port
2342. Use your own names.

## Before you start

- Copy your Compose file and Traefik's configuration somewhere safe. To go back,
  restore them, run `docker compose up -d --remove-orphans`, and restart Traefik.
- Point a DNS name, such as `traefik.example.com`, at Traefik.
- Find out how Traefik gets its **static** configuration: a `traefik.yml` file,
  or `--flags` under `command:` (or `TRAEFIK_` environment variables). Traefik
  reads only one of these. If you use flags, don't add a `traefik.yml`, because
  Traefik would then ignore the flags.

This guide does not cover a Traefik with `network_mode: host`, or one that runs
outside Docker.

## 1. Change Traefik's static configuration

Traefik needs a folder of configuration files, and an API that only the manager
can reach.

With `traefik.yml`:

```yaml
entryPoints:
  # Keep your own entry points, and add:
  traefik:
    address: "172.30.80.2:8080" # the API, on the private network only

api:
  insecure: true # answers on the address above without a password

providers:
  # Keep providers.docker for now, and add:
  file:
    directory: /etc/traefik/dynamic
```

With flags:

```yaml
    command:
      # Keep your own flags, and add:
      - --entrypoints.traefik.address=172.30.80.2:8080
      - --api.insecure=true
      - --providers.file.directory=/etc/traefik/dynamic
```

With environment variables:

```yaml
    environment:
      # Keep your own variables, and add:
      TRAEFIK_ENTRYPOINTS_TRAEFIK_ADDRESS: "172.30.80.2:8080"
      TRAEFIK_API_INSECURE: "true"
      TRAEFIK_PROVIDERS_FILE_DIRECTORY: /etc/traefik/dynamic
```

- **Don't publish port 8080**, and don't shorten the address to `:8080`. The API
  has no password and returns the password hashes in your middlewares.
- If you already use the **file provider** with `directory`, keep your folder.
  With `filename`, move that file into a folder and use `directory` instead.
- If you already use port 8080 for the **dashboard**, see [the dashboard](#the-dashboard).
- If you use **ping** or **Prometheus metrics** without an entry point of their
  own, they are on port 8080 too, and stop answering elsewhere. See
  [ping and metrics](#ping-and-metrics).

## 2. Add the manager to your Compose file

Add these to the Compose file that holds Traefik:

```yaml
services:
  traefik:
    # Keep everything you have, and add:
    volumes:
      - ./traefik/dynamic:/etc/traefik/dynamic:ro
    networks:
      default: # keep every network Traefik is already on
      control: {ipv4_address: 172.30.80.2}

  traefik-manager:
    image: ghcr.io/aaronburt/traefik-manager:latest
    restart: unless-stopped
    user: "1000:1000" # the owner of ./traefik/dynamic
    read_only: true
    cap_drop: [ALL]
    security_opt: ["no-new-privileges:true"]
    labels: [traefik.enable=false]
    environment:
      PUBLIC_URL: https://traefik.example.com
      TRUSTED_PROXIES: 172.30.80.0/24
    volumes:
      - ./traefik/dynamic:/dynamic
      - traefik-manager-data:/data
    networks: [control]

volumes:
  traefik-manager-data:

networks:
  control:
    ipam: {config: [{subnet: 172.30.80.0/24, ip_range: 172.30.80.128/25}]}
```

- **Networks.** `default` stands for whatever Traefik uses now. If your Traefik
  service already has a `networks:` list, keep it and only add `control`. If it
  has none, `default` is what keeps it connected to your apps. Don't put
  anything else on `control`. If `172.30.80.0/24` is taken, pick another range
  and change it everywhere, including step 1.
- **The folder.** Mount the whole folder, not single files. If Traefik sees it
  somewhere other than `/etc/traefik/dynamic`, set `TRAEFIK_DYNAMIC_DIR` to
  that path.
- **The API address.** The manager looks for Traefik at `http://traefik:8080`.
  If your Traefik service has another name, set `TRAEFIK_API_URL` to
  `http://<service>:8080` (or `http://172.30.80.2:8080`).
- **Another user.** The image creates `/data` owned by `1000:1000`, so the
  named volume `traefik-manager-data` inherits that owner. If you change
  `user:` to match another owner of `./traefik/dynamic`, switch
  `traefik-manager-data:/data` to a bind mount owned by that user (or `chown`
  the volume).

Make the folder, and give it to the user the manager runs as:

```sh
mkdir -p traefik/dynamic
sudo chown -R 1000:1000 traefik/dynamic
```

## 3. Give the manager its route

Save this as `traefik/dynamic/manager.yml`, with your address, your HTTPS entry
point and your certificate resolver:

```yaml
http:
  routers:
    traefik-manager:
      rule: "Host(`traefik.example.com`)" # the same address as PUBLIC_URL
      entryPoints: [websecure]
      service: traefik-manager
      tls: {certResolver: letsencrypt}

  services:
    traefik-manager:
      loadBalancer:
        servers:
          - url: "http://traefik-manager:9000"
```

The page stays connected to show live status, so don't put a buffering
middleware on this route.

If you already have a `manager.yml` of your own, put these entries in another
file in the folder.

## 4. Start it

```sh
docker compose up -d
docker compose restart traefik
docker compose logs traefik-manager
```

The log has a one-time link that creates the first admin. Open it, choose a
password and add the code to an authenticator app.

Then open **Notifications**. It names any broken file, which matters: after a
restart, one bad file stops Traefik loading *every* file route. It also lists
the entries that are not in the files yet.

Your existing files now show in the manager. TOML files, files with Go
templates (`{{`), and entries shared through YAML anchors are read-only.

## 5. Move routes out of Docker labels

Do this one app at a time. Here is an app set up with labels:

```yaml
  photos:
    labels:
      - traefik.enable=true
      - traefik.http.routers.photos.rule=Host(`photos.example.com`)
      - traefik.http.routers.photos.entrypoints=websecure
      - traefik.http.routers.photos.tls.certresolver=letsencrypt
      - traefik.http.routers.photos.middlewares=photos-auth@docker,photos-headers
      - traefik.http.services.photos.loadbalancer.server.port=2342
      - traefik.http.middlewares.photos-auth.basicauth.users=sam:$$apr1$$H6uskkkW$$IgXLP6ewTrSuBkTrqE8wj/
      - traefik.http.middlewares.photos-headers.headers.stsseconds=31536000
      - traefik.http.middlewares.photos-headers.headers.customrequestheaders.X-Hello=yes
```

The same thing as a file, saved as `traefik/dynamic/photos.yml`:

```yaml
http:
  routers:
    photos:
      rule: "Host(`photos.example.com`)"
      entryPoints: [websecure]
      middlewares: [photos-auth, photos-headers]
      service: photos
      tls: {certResolver: letsencrypt}

  services:
    photos:
      loadBalancer:
        servers:
          - url: "http://photos:2342" # the Compose service, and the port inside it

  middlewares:
    photos-auth:
      basicAuth:
        users:
          - "sam:$apr1$H6uskkkW$IgXLP6ewTrSuBkTrqE8wj/"
    photos-headers:
      headers:
        stsSeconds: 31536000
        customRequestHeaders:
          X-Hello: "yes"
```

You can also add the same entries in the manager instead of writing the file.

What changes on the way:

| In a label | In a file |
| --- | --- |
| `$$` | `$` |
| `loadbalancer.server.port=2342` | `url: "http://photos:2342"` |
| No port label | The port the app listens on inside its container |
| `server.scheme=https` | `url: "https://..."` |
| A comma-separated list | A YAML list |
| `tls=true` | `tls: {}` |
| `name@docker` for something you are moving | `name` |
| `traefik.tcp...` or `traefik.udp...` | Under `tcp:` or `udp:`, with `address: "app:port"` |
| Lower-case names, such as `stsseconds` | The names in Traefik's reference, such as `stsSeconds` |

The labels may leave out the router's `service`. In a file, always name it.

Traefik reaches the app by its Compose service name, so the two must share a
network. An app in a different Compose project needs that shared network to be
declared `external`, and its name there must be unique.

Then:

1. Save the file. In the manager, the route should show as working. Traefik now
   has two copies, `photos@file` and `photos@docker`, and either may answer.
2. Remove the app's `traefik.` labels and run `docker compose up -d`.
3. Open the app. Check that it still asks for a password if it did before.

If you set `exposedByDefault: true` (it is the default), a container with no
labels still gets a route. Add the label `traefik.enable=false` to each app you
have moved.

To see everything Traefik still takes from Docker:

```sh
docker compose exec traefik wget -qO- http://172.30.80.2:8080/api/http/routers
docker compose exec traefik wget -qO- http://172.30.80.2:8080/api/http/services
docker compose exec traefik wget -qO- http://172.30.80.2:8080/api/http/middlewares
```

Check `/api/tcp/...` and `/api/udp/...` too if you have TCP or UDP routes, and
look for names that end in `@docker`.

### Turn the Docker provider off

This is optional. Once Notifications no longer lists any entries outside the
files, remove `providers.docker` (or the `--providers.docker` flags or
`TRAEFIK_PROVIDERS_DOCKER` variables) and Traefik's Docker socket mount, then
run `docker compose up -d`.

First search your files and static configuration for `@docker`. Anything that
still points at a label stops working when the provider goes, and Notifications
says it `does not exist`.

## The dashboard

With the API on the private network, port 8080 no longer serves the dashboard
to your browser. Remove its published port, and if you still want it, give it a
route with a password in front. You can add this in the manager:

```yaml
http:
  routers:
    dashboard:
      rule: "Host(`dashboard.example.com`)"
      entryPoints: [websecure]
      service: api@internal
      middlewares: [dashboard-auth]
      tls: {certResolver: letsencrypt}
  middlewares:
    dashboard-auth:
      basicAuth:
        users:
          - "sam:$apr1$H6uskkkW$IgXLP6ewTrSuBkTrqE8wj/" # password "test", make your own
```

`htpasswd -n sam` or `openssl passwd -apr1` makes a password hash. If your
static configuration sets `api.dashboard: false` (or `--api.dashboard=false` or
`TRAEFIK_API_DASHBOARD=false`), remove it so the dashboard is enabled. A
dashboard route that you already have through `api@internal` keeps working.

## Ping and metrics

Give them an entry point of their own. For ping with `traefik.yml`:

```yaml
entryPoints:
  ping:
    address: "127.0.0.1:8082"
ping:
  entryPoint: ping
```

With flags, use `--entrypoints.ping.address=127.0.0.1:8082` and
`--ping.entrypoint=ping`, and check it with
`wget -q --spider http://127.0.0.1:8082/ping`, because `traefik healthcheck`
does not see the flags.

For Prometheus, do the same with `metrics.prometheus.entryPoint`, on an address
that Prometheus can reach.

## Optional extras

Add each to the `traefik-manager` service, then run `docker compose up -d`.

### Certificate resolvers and errors

With `traefik.yml`, this lists your resolvers, even ones no route uses yet:

```yaml
    environment:
      TRAEFIK_STATIC_FILE: /traefik/traefik.yml
    volumes:
      - ./traefik/traefik.yml:/traefik/traefik.yml:ro
```

An admin can also turn on [request counts](../README.md#request-counts) from the
Routes page. For that, drop the `:ro` on this `traefik.yml` mount and make the
file belong to the manager's user.

To show why a certificate failed, Traefik has to write its log to a file at
level `INFO`. Its log then no longer shows in `docker compose logs traefik`.

With `traefik.yml`:

```yaml
log:
  level: INFO
  filePath: /var/log/traefik/traefik.log
```

With flags:

```yaml
    command:
      - --log.level=INFO
      - --log.filepath=/var/log/traefik/traefik.log
```

With environment variables:

```yaml
    environment:
      TRAEFIK_LOG_LEVEL: INFO
      TRAEFIK_LOG_FILEPATH: /var/log/traefik/traefik.log
```

Share the folder:

```yaml
  traefik:
    volumes:
      - traefik-logs:/var/log/traefik
  traefik-manager:
    environment:
      TRAEFIK_LOG_FILE: /traefik/logs/traefik.log
    volumes:
      - traefik-logs:/traefik/logs:ro

volumes:
  traefik-logs:
```

If Traefik runs as a non-root user, use a bind mount owned by that user instead
of a named volume, because a new named volume is created owned by root.

### Restart Traefik from the page

A second container gets the Docker socket, which is control of the whole
machine. It has no network and can only restart one container.

```yaml
  traefik-manager:
    environment:
      RESTARTER_SOCKET: /run/restarter/restarter.sock
    volumes:
      - restarter:/run/restarter:ro

  restarter:
    image: ghcr.io/aaronburt/traefik-manager:latest
    command: [restarter]
    restart: unless-stopped
    user: "0:0"
    read_only: true
    cap_drop: [ALL]
    security_opt: ["no-new-privileges:true"]
    network_mode: none
    healthcheck: {disable: true}
    labels: [traefik.enable=false]
    environment:
      TRAEFIK_CONTAINER: traefik # the name in "docker ps"
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
      - restarter:/run/restarter

volumes:
  restarter:
```

`TRAEFIK_CONTAINER` is the container's name, which is only `traefik` if you set
`container_name: traefik`.

### History and uptime

Prometheus keeps the history behind the graphs and the uptime of your services.
It needs Docker Engine 26 or newer.

```yaml
  prometheus:
    image: prom/prometheus:v3
    container_name: prometheus
    restart: unless-stopped
    read_only: true
    cap_drop: [ALL]
    security_opt: ["no-new-privileges:true"]
    mem_limit: 256m
    command:
      - --config.file=/config/prometheus.yml
      - --storage.tsdb.path=/prometheus
      - --web.enable-lifecycle
      - --enable-feature=created-timestamp-zero-ingestion
    labels: [traefik.enable=false]
    volumes:
      - history:/prometheus
      - {type: volume, source: traefik-manager-data, target: /config, read_only: true, volume: {subpath: prometheus}}
    networks: [control]

volumes:
  history:
```

Start the newest manager first, because it writes the config that Prometheus
reads. [History and uptime](../README.md#history-and-uptime) says more.

### Single sign-on

Optional. The setup above leaves the plugin out, so add this only if you want
single sign-on. The OAuth plugin is a container of its own. Read [Plugins](../README.md#plugins)
first.

```yaml
  traefik-manager:
    environment:
      PLUGINS: oauth=http://oauth:9100
    networks: [control, plugins]

  oauth:
    image: ghcr.io/aaronburt/traefik-manager-oauth:latest
    restart: unless-stopped
    read_only: true
    cap_drop: [ALL]
    security_opt: ["no-new-privileges:true"]
    labels: [traefik.enable=false]
    networks: [plugins]

networks:
  plugins:
```

Then turn it on under Settings, Plugins.

## If something is wrong

| What you see | Why, and what to do |
| --- | --- |
| The manager keeps restarting, `can't write to /dynamic` or `can't write to /data` | The folder belongs to someone else. Run the `chown` in step 2; if you change `user:` from `1000:1000`, make sure `/data` belongs to that user too |
| "Traefik can't be reached" | Check the address in step 1, that both services are on `control`, and restart Traefik. If your Traefik service isn't named `traefik`, set `TRAEFIK_API_URL` |
| `404` at the manager's address | Traefik has not loaded `manager.yml`. Check the folder mount, the file provider and `entryPoints` |
| `502` or `504` for a moved app | The `url` has the wrong name or port, or Traefik and the app share no network |
| The healthcheck for Traefik fails | See [ping and metrics](#ping-and-metrics) |

The settings, roles and what to do when you are locked out are in the
[README](../README.md). In its commands, the service here is `traefik-manager`.
