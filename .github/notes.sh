#!/bin/sh
if [ $# = 0 ]; then
  exec sed -nE 's/^## ([0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?)$/\1/p;T;q' CHANGELOG.md
fi
awk -v heading="## $1" '
  /^## / { on = $0 == heading; next }
  on && (found || NF) { found = 1; print }
  END { exit !found }
' CHANGELOG.md
