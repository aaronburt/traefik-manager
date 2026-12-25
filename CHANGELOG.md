# Changelog

Versions after 0.1.0 are listed under
[Releases](https://github.com/aaronburt/traefik-manager/releases).

## 0.1.0

The first release: a control panel for Traefik 3.x, for amd64 and arm64.

- Edit routes, services, middlewares, TLS rules and certificates in Traefik's
  dynamic YAML files, in forms or as YAML. Comments and layout stay as they are.
- Every change is checked with Traefik's own code, and waits until you apply it.
  The last apply can be undone. One that reaches the panel's own route is undone
  by itself unless you confirm it.
- Live status from Traefik, with notifications for what needs fixing.
- Sign in with a password and a code from an authenticator app, as an admin or a
  viewer. Viewers don't see settings that can hold credentials. Setup links show
  your email, so password managers save the right login, and a button copies the
  authenticator setup key.
- Single sign-on with an OpenID Connect provider, as a plugin that no setup runs
  unless you add it.
- Restart Traefik from the panel, without giving the panel Docker access.

Images:

- `ghcr.io/aaronburt/traefik-manager:0.1.0`
- `ghcr.io/aaronburt/traefik-manager-oauth:0.1.0`

To set it up, see [Install](https://github.com/aaronburt/traefik-manager#install).
