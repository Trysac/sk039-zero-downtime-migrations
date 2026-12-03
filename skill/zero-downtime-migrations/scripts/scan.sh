#!/bin/sh
# Lite scanner for SK039-R01..R05. Usage: sh scan.sh <file.sql> [more files...]
# Exit 0 clean, 1 findings, 2 usage error. Reads files only.
set -eu
here=$(dirname "$0")
[ "$#" -ge 1 ] || { echo "usage: sh scan.sh <file.sql> [...]" >&2; exit 2; }
status=0
for f in "$@"; do
  [ -r "$f" ] || { echo "cannot read $f" >&2; exit 2; }
  if ! LC_ALL=C awk -v file="$f" -f "$here/scan.awk" "$f"; then status=1; fi
done
exit "$status"
