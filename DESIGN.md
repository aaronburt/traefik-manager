---
name: Traefik Manager
description: A dark, quiet control panel for Traefik, in grey with one blue.
colors:
  bg: "#121417"
  nav: "#0e1012"
  panel: "#1a1d21"
  raise: "#262a30"
  line: "#2b3036"
  edge: "#747c86"
  soft: "#a9b0b8"
  ink: "#e6e8eb"
  key: "#7cb3ff"
  keyink: "#08172b"
  warn: "#e3b95c"
  warnbg: "#332c1d"
  bad: "#ff938a"
  badbg: "#3a2325"
  wire: "#3d4650"
  act: "#343a42"
  acthover: "#454d57"
  tray: "#39404a"
  load: "#7d8894"
  pick: "#1b2838"
  on: "#27466b"
  onwarn: "#574719"
  onbad: "#61332f"
typography:
  title: { fontFamily: "Overpass, Segoe UI, system-ui, sans-serif", fontSize: "1.1rem", fontWeight: 700, lineHeight: 1.3 }
  body: { fontFamily: "Overpass, Segoe UI, system-ui, sans-serif", fontSize: "1rem", fontWeight: 400, lineHeight: 1.5 }
  label: { fontFamily: "Overpass, Segoe UI, system-ui, sans-serif", fontSize: "1rem", fontWeight: 600, lineHeight: 1.25 }
  hint: { fontFamily: "Overpass, Segoe UI, system-ui, sans-serif", fontSize: "0.94rem", fontWeight: 400, lineHeight: 1.5 }
  code: { fontFamily: "Overpass Mono, ui-monospace, Consolas, monospace", fontSize: "0.92rem", fontWeight: 400, lineHeight: 1.6 }
rounded:
  r: "6px"
  r-l: "10px"
spacing:
  s-1: "0.25rem"
  s-2: "0.6rem"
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
  tray: { backgroundColor: "{colors.panel}", textColor: "{colors.soft}", rounded: "8px", padding: "3px" }
  tray-on: { backgroundColor: "{colors.tray}", textColor: "{colors.ink}", rounded: "{rounded.r}", height: "2.15rem" }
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
- **Filled grey** (`act`, `tray`): `act` is the main button, one per page.
  `tray` is the chosen part of a filter, time range, breadcrumb or tab.
- **Blue** (`key`): links, focus, what is selected, and the line in a graph. A
  chosen value in a form is filled with a dark blue (`on`). Never a bright blue
  button.
- **Yellow and red** (`warn`, `bad`): something is wrong with this row. The
  whole row is tinted, and a few words say why. Working things get no colour,
  so "Up" is in the normal text colour. Green is only for new values in
  Review changes, versions and suggested changes.
- **Traffic** (`wire`, `load`): the lines of the map and the bars that show how
  busy something is.

Stronger contrast is a full second set of values, chosen in Settings or by the
system. Every new colour token needs a value in both.

## Typography

Overpass everywhere, and Overpass Mono only for addresses, rules and code.
Three sizes: title, body and hint. Weight does the rest. Figures that
change or line up use tabular numbers (`u-num`). The font files sit their text
too high, so `@font-face` corrects the line with `ascent-override`. Keep those
lines if the files are replaced.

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

`panelFrame` holds every screen except sign-in. Above 800px it is a 13.5rem
sidebar: name, search, the main pages, then Notifications, Settings and the
account at the bottom. Below that, a bottom bar has the four main pages and
Menu, and Menu lists the rest. There is no top bar.

### One layout for each kind of page

| Layout | Screens |
|---|---|
| `overviewPage` | Overview |
| `listPage` | Routes, Services, Middlewares, Certificates, Logs, Notifications, Who's requesting |
| `editPage` | Route, service, middleware, certificate and TLS rules, Review changes, one version |
| `indexPage` | Settings |
| `settingPage` | Every page inside Settings |
| `menuPage` | Menu on a phone |
| `gatePage` | Sign-in, code, account setup |

- **No page titles:** the sidebar already says where you are. Every layout still
  takes a `title`, which screen readers hear as the page's heading.
- **Breadcrumb:** a page below another starts with one, in the same tray as the
  filters, with `>` between its parts. Two levels down, a phone shows only the
  last step back.
- **Controls above a list:** always in the order search, filters, time range,
  and last what acts on the whole list, such as Pause.
- **Adding:** one square icon button fixed at the bottom right, above the
  phone's bottom bar. Pass `add` to `listPage` or `settingPage`. Its name shows
  on hover and focus, and the page leaves room below its last row.
- **Views of one thing:** a route's settings, history, visitors and versions are
  tabs beside the breadcrumb, not items in the sidebar.
- **Settings:** three cards, Sign-in, Traefik and Manager, centred vertically.
  Each lists its settings with their current value.
- **Editing:** always a page with breadcrumbs, never a dialog, since a dialog
  can be clicked away. Save stays in view at the bottom.
- **The path is the form:** the route editor is a `stages` list, in the order a
  request meets each part. When an address is tested, the path is filled up to
  the part where it stops.
- **Beside the form:** `editPage` has a 19.5rem column for what helps while
  editing. It moves below the form in a narrow window.

`stack`, `row` and `columns` arrange things inside a slot, with a gap from the
scale.

### Breakpoints

A page fills the window, however wide it is. Only what is read line by line,
such as a form or a paragraph, has a widest size.

The frame changes at a window width of 800px. Everything inside a page follows
the width of the page (`@container main`) or of the component itself, so it
also holds at every zoom.

## Elevation & Depth

Flat. Depth is a lighter grey. Only what floats over the page has a shadow:
menus, panels, dialogs and pop-up messages.

## Shapes

Controls and rows have 6px corners. Trays have 8px. Cards and what floats have
10px. Only switches, counts and avatars are round. No cards inside cards, and
no card around something a divider can separate.

## Components

Every one has hover, focus, unavailable and, where it waits, busy states, and
works from the keyboard. The full set is in the gallery.

- **Buttons:** plain with a border, `main` filled grey, `danger` in red text.
  Every button with words has a border, since words alone don't look like
  something to press. `quiet` drops it, for icon buttons only. Deleting takes
  two presses, in place. An unavailable button says why.
- **Where buttons go:** on the left, after the title or field they belong to.
- **Filters (`filter`, `segments`):** one tray, one choice at a time, with All
  first and a count beside each. Filters, time ranges, tabs and breadcrumbs all
  look like this.
- **Choices in a form (`chips`, `kinds`):** separate buttons. What is chosen is
  filled with a dark blue. There is no tick box inside them.
- **Close and remove:** the cross is the size of the text beside it.
- **Search boxes:** no border appears around them on focus. The text cursor shows
  where you are.
- **Fields:** label above, hint and mistake under the field. Show and Copy are
  buttons beside the field.
- **Tables:** the row is the link, and what is broken comes first. When the
  table is narrow, columns marked `wide` go away, and then each row becomes a
  small block.
- **Traffic map (`map`):** every route from its entry point, through its
  middlewares, to its service. A thicker line has more requests. Pressing a
  route picks it, and pressing it again opens it. In a narrow page it becomes a
  list of routes, busiest first.
- **Notices (`notices`):** one tinted card for each problem, and the card is the
  link.
- **Review changes (`changes`):** the old value in red, an arrow and the new
  value in green, named the way the form names them. Versions use it too, and can switch to the
  lines of YAML (`lines`), which also show edits that no field covers.
- **Suggested changes (`suggestions`, `review`):** what Assist suggests, with Merge
  and Skip for each change. It sits in a grey block (`slab`) under the field it is
  about, and the field can't be edited until the suggestion is merged or skipped. A
  merge only fills in the form.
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
