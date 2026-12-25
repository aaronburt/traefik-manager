#!/bin/sh
# .github/notes.sh prints the version on top of CHANGELOG.md, such as 0.1.0, or
# nothing. .github/notes.sh 0.1.0 prints what it says about that version.
if [ $# = 0 ]; then
  exec sed -nE 's/^## ([0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?)$/\1/p;T;q' CHANGELOG.md
fi
awk -v heading="## $1" '
  /^## / { on = $0 == heading; next }
  on && (found || NF) { found = 1; print }
  END { exit !found }
' CHANGELOG.md
