# Working on Traefik Manager

One program serves the web page (`web/`, plain HTML, CSS and JavaScript with no
build step) and the JSON [API](api.md) behind it.

The exception is the code editor, Monaco, in `web/editor`. The Docker build
bundles it. Without Docker, run `npm ci --ignore-scripts && npm run build` there
before `go build`; if you don't, the page falls back to plain text boxes. Phones
and tablets always get those, because Monaco doesn't support touch.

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

## Components

`web/ui` holds the page's shared components, so that a button or a table looks
and works the same on every screen. The whole panel is built from them, sign-in
and the sidebar included. `app.css` only places them on a page, and styles no
button, field or other element of its own.

- `parts.js` has a function for each component. It returns HTML, and escapes
  every value put into it.
- `live.js` handles clicks and keys for all of them. Load it once.
- `code.js` turns the code box into a Monaco editor. A page turns that on with
  `editors(address)`; without it, or on a touch screen, the box is a text area.
- `draw.js` draws the traffic map and reads out the bar chart.
- `html.js` has the `html` template tag, and `patch`, which updates part of the
  page without losing focus, typing, open menus or open details.
- `ui.css` has the colours, sizes and styles.
- `layout.js` and `layout.css` have the page frame and one layout for each kind
  of page. `app.css` only has the few things that one screen needs.

`web/history.js` draws the graphs and uptime that come from Prometheus, and loads
their data itself. `internal/history` asks Prometheus and writes its config.

`web/versions.js` has the Versions screens. `internal/versions` keeps the Git
repository, and `internal/config/versions.go` decides when to save one, compares
them and restores them.

`web/assist.js` has Ask Assist in the editors: the question, the suggested changes,
and merging them into the form. `internal/assist` masks what is sent, puts the real
values back and talks to the provider.

[DESIGN.md](../DESIGN.md) says which layout a screen uses and when to use each
colour and size.

To see the layouts and all the components, serve `web` with any static file
server and open `/ui/gallery/`. The gallery is not part of the built program. To
check them in Chrome, including for accessibility, and the page's scripts for names
that don't exist or aren't used:

```sh
cd web/ui/check && npm ci --ignore-scripts && npm run check
```

Set `CHROME` to use another Chromium. Add a name after `--` to run only the
checks that contain it, such as `npm run check -- menu`.

## Releasing

Every merge into `main` is a release. It runs CI, publishes both images as the
next version and as `latest`, and creates the tag and the release, with the
merged pull requests as its notes. The minor number goes up by one each time.
For a new major version, change the number in `.github/major` in a pull request.

If a release fails, run Actions, Release, Run workflow, or merge the fix, which
releases both.
