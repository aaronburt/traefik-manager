---
name: Traefik Manager
description: A dark, quiet control panel for Traefik, in grey with one blue.
colors:
  bg: "#121417"
  nav: "#0e1012"
  panel: "#1a1d21"
  raise: "#262a30"
  line: "#32373e"
  edge: "#747c86"
  soft: "#a9b0b8"
  ink: "#e6e8eb"
  key: "#7cb3ff"
  keyhover: "#a3caff"
  keyink: "#08172b"
  warn: "#e3b95c"
  warnbg: "#332c1d"
  bad: "#ff938a"
  badbg: "#3a2325"
  add: "#8fd19e"
  wire: "#3d4650"
  act: "#343a42"
  acthover: "#454d57"
  on: "#27466b"
  onwarn: "#574719"
  onbad: "#61332f"
typography:
  headline: { fontFamily: "Overpass, Segoe UI, system-ui, sans-serif", fontSize: "1.6rem", fontWeight: 800, lineHeight: 1.12, letterSpacing: "-0.01em" }
  title: { fontFamily: "Overpass, Segoe UI, system-ui, sans-serif", fontSize: "1.2rem", fontWeight: 700, lineHeight: 1.3 }
  body: { fontFamily: "Overpass, Segoe UI, system-ui, sans-serif", fontSize: "1rem", fontWeight: 400, lineHeight: 1.5 }
  label: { fontFamily: "Overpass, Segoe UI, system-ui, sans-serif", fontSize: "1rem", fontWeight: 600, lineHeight: 1.25 }
  hint: { fontFamily: "Overpass, Segoe UI, system-ui, sans-serif", fontSize: "0.94rem", fontWeight: 400, lineHeight: 1.5 }
  code: { fontFamily: "Overpass Mono, ui-monospace, Consolas, monospace", fontSize: "0.92rem", fontWeight: 400, lineHeight: 1.6 }
rounded:
  r: "6px"
  r-l: "10px"
spacing:
  s-1: "0.25rem"
  s-2: "0.5rem"
  s-3: "0.75rem"
  s-4: "1rem"
  s-5: "1.5rem"
  s-6: "2rem"
  s-7: "3rem"
components:
  button: { textColor: "{colors.ink}", rounded: "{rounded.r}", height: "2.75rem", padding: "0.4rem 1rem" }
  button-main: { backgroundColor: "{colors.act}", textColor: "{colors.ink}", rounded: "{rounded.r}", height: "2.75rem" }
  button-main-hover: { backgroundColor: "{colors.acthover}", textColor: "{colors.ink}" }
  field: { backgroundColor: "{colors.nav}", textColor: "{colors.ink}", rounded: "{rounded.r}", height: "2.75rem" }
  menu: { backgroundColor: "{colors.panel}", textColor: "{colors.ink}", rounded: "{rounded.r-l}" }
---

# Design System: Traefik Manager

## Overview

The panel is for someone who runs their own server and opens it to answer one
question: is everything up, and if not, what broke? It is calm until something
needs fixing, and then the broken thing is the only colour on the page.

Everything on a page is a component. There are three layers, and each is built
only from the one before it:

| Layer | Where | What it decides |
|---|---|---|
| Tokens | `:root` in `web/ui/ui.css` and `web/ui/layout.css` | Colours, type, space, widths, corners |
| Components | `web/ui/parts.js`, classes starting `u-` | How a control looks and behaves |
| Layouts | `web/ui/layout.js`, classes starting `l-` | Where components go, and what happens on a phone |

A screen picks one layout and fills its slots with components. It writes no
markup for structure and no CSS of its own. If a screen needs something that
doesn't exist, add it to a layer, so that the next screen has it too.

To see all of it, serve `web` with any static file server and open
`/ui/gallery/`.

## Colors

Grey, with one blue.

- **Page, sidebar, raised** (`bg`, `nav`, `panel`, `raise`): four greys, close
  together. Fields use `nav`, so they read as cut into the page.
- **Dividers and borders** (`line`, `edge`): `line` only separates. Anything
  that can be pressed or typed in has an `edge` border, which passes 3:1.
- **Text** (`ink`, `soft`): `soft` is for second facts, never for a value that
  matters.
- **Filled grey** (`act`): the main button, and the chosen part of a switch
  such as 24h. One main button per page.
- **Blue** (`key`): links, ticks, the border of a filter that is on, and the
  figures in a graph. Never a filled button.
- **Yellow and red** (`warn`, `bad`): something is wrong with this row. The
  whole row is tinted, and a few words say why. Working things get no colour,
  so there is no green for "up". `add` is only for added lines in Review
  changes.

Stronger contrast is a full second set of values, chosen in Settings or by the
system. Every new colour token needs a value in both.

## Typography

Overpass everywhere, and Overpass Mono only for addresses, rules and code.
Four sizes: headline, title, body and hint. Weight does the rest. Figures that
change or line up use tabular numbers (`u-num`).

Sizes are in `rem`, because Settings lets people zoom from 80% to 130%. A
layout has to hold at every zoom, and at 320 pixels wide.

## Layout

### Space

| Token | Between |
|---|---|
| `s-1` | An icon and its label |
| `s-2` | Buttons in a row, items in a list |
| `s-3` | The parts inside a control |
| `s-4` | Fields in a form |
| `s-5` | Blocks on a page |
| `s-6` | Groups of blocks |
| `s-7` | Columns side by side |

### The frame

`panelFrame` holds every screen except sign-in. From 56rem up it is a 14rem sidebar:
name, search, the main pages, then Notifications, Settings and the account at
the bottom. Below that, a bottom bar has the four main pages and Menu, and Menu
lists the rest. There is no top bar.

### One layout for each kind of page

| Layout | Screens |
|---|---|
| `overviewPage` | Overview |
| `listPage` | Routes, Services, Middlewares, Certificates, Logs, Who's requesting |
| `editPage` | Route, service, middleware, certificate and TLS rules, Review changes |
| `indexPage` | Settings, and Menu on a phone |
| `settingPage` | Every page inside Settings |
| `gatePage` | Sign-in, code, account setup |

- **Heading:** one line, with the title, then search and filters. On a phone
  the filters drop below it.
- **Adding:** one square icon button that stays at the bottom right, above the
  phone's bottom bar. Pass `add` to `listPage` or `settingPage`. Its name shows
  on hover and focus, and it sits below the last row at the end of the page.
- **Views of one thing:** a route's settings and its visitors are tabs beside
  the title, not items in the sidebar.
- **Editing:** always a page with breadcrumbs, never a dialog, since a dialog
  can be clicked away. Save stays in view at the bottom.
- **The path is the form:** the route editor is a `stages` list, in the order a
  request meets each part. When an address is tested, the path is filled up to
  the part where it stops.
- **Beside the form:** `editPage` has a 19.5rem column for what helps while
  editing. It moves below the form when the page is under 62rem.

`stack`, `row` and `columns` arrange things inside a slot, with a gap from the
scale.

### Breakpoints

The frame changes at a window width of 56rem. Everything inside a page follows
the width of the page (`@container main`), at 62rem, 46rem and 22rem.

## Elevation & Depth

Flat. Depth is a lighter grey. Only what floats over the page has a shadow:
menus, panels, dialogs and pop-up messages.

## Shapes

Controls and rows have 6px corners. What floats has 10px. Only filter chips,
switches, counts and avatars are round. No cards inside cards, and no card
around something a divider can separate.

## Components

Every one has hover, focus, unavailable and, where it waits, busy states, and
works from the keyboard. The full set is in the gallery.

- **Buttons:** plain with a border, `main` filled grey, `danger` in red text.
  Every button with words has a border, since words alone don't look like
  something to press. `quiet` drops it, for icon buttons only. Deleting takes
  two presses, in place. An unavailable button says why.
- **Where buttons go:** on the left, after the title or field they belong to.
- **Filters:** a filter that is on is filled with a dark blue, or a dark yellow
  or red when it stands for a problem. There is no tick box inside it.
- **Close and remove:** the cross is the size of the text beside it.
- **Fields:** label above, hint under the label, mistake under the field.
- **Tables:** the row is the link. On a phone each row becomes a small block,
  and sorting becomes a menu.
- **Links list (`linkRows`):** a row per page with its current value, so Settings
  can be read without opening anything.
- **Waiting and empty:** `loading` keeps the page's shape, and `empty` says
  there is nothing yet.

## Do's and Don'ts

### Do:

- **Do** pick a layout first, and then fill its slots.
- **Do** take every gap from the scale and every colour from a token.
- **Do** show a warning by tinting the row and saying why in a few words.
- **Do** check at 320, 390 and 1280 pixels, and at 90% and 130% zoom.

### Don't:

- **Don't** write a class or a style for one screen.
- **Don't** put text on a page that says what the page already shows.
- **Don't** open a dialog to edit something.
- **Don't** use blue as decoration, or colour for things that work.
- **Don't** put alerts at the top of a page. They go in Notifications.
