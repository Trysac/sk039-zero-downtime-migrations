#!/bin/sh
# Full local validation: build, vet, unit + e2e tests, lite scripts on fixtures, determinism.
set -eu
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM

echo "== build"
go build -o "$tmp/zdm" .
go vet ./...

echo "== unit tests"
go test -count=1 -v -run 'TestUnit' ./... > "$tmp/unit.txt" || { cat "$tmp/unit.txt"; exit 1; }
n=$(grep -c '^--- PASS' "$tmp/unit.txt" || true)
[ "$n" -gt 0 ] || { echo "no unit tests ran"; exit 1; }
echo "unit tests passed: $n"

echo "== e2e tests"
go test -count=1 -v -run 'TestE2E' ./... > "$tmp/e2e.txt" || { cat "$tmp/e2e.txt"; exit 1; }
n=$(grep -c '^--- PASS' "$tmp/e2e.txt" || true)
[ "$n" -gt 0 ] || { echo "no e2e tests ran"; exit 1; }
echo "e2e tests passed: $n"

echo "== binary exit codes"
rc=0; "$tmp/zdm" check testdata/clean > /dev/null || rc=$?
[ "$rc" -eq 0 ] || { echo "clean fixture should exit 0, got $rc"; exit 1; }
rc=0; "$tmp/zdm" check testdata/rules/r01_pos.sql > /dev/null || rc=$?
[ "$rc" -eq 1 ] || { echo "positive fixture should exit 1, got $rc"; exit 1; }
rc=0; "$tmp/zdm" check testdata/missing.sql > /dev/null 2>&1 || rc=$?
[ "$rc" -eq 2 ] || { echo "missing file should exit 2, got $rc"; exit 1; }

echo "== determinism"
"$tmp/zdm" check testdata --format json > "$tmp/a.json" || true
"$tmp/zdm" check testdata --format json > "$tmp/b.json" || true
cmp "$tmp/a.json" "$tmp/b.json"
"$tmp/zdm" plan testdata/rules/r03_pos.sql --format json > "$tmp/p1.json"
"$tmp/zdm" plan testdata/rules/r03_pos.sql --format json > "$tmp/p2.json"
cmp "$tmp/p1.json" "$tmp/p2.json"

echo "== lite skill scripts"
scan=skill/zero-downtime-migrations/scripts/scan.sh
for f in skill/zero-downtime-migrations/scripts/*.sh; do sh -n "$f"; done
rc=0; sh "$scan" testdata/rules/r01_pos.sql > "$tmp/lite1.txt" || rc=$?
[ "$rc" -eq 1 ] || { echo "lite scan should exit 1 on r01_pos, got $rc"; exit 1; }
grep -q 'SK039-R01' "$tmp/lite1.txt"
sh "$scan" testdata/rules/r01_neg.sql > /dev/null
for r in r02 r03 r04 r05; do
  rc=0; sh "$scan" "testdata/rules/${r}_pos.sql" > "$tmp/l.txt" || rc=$?
  [ "$rc" -eq 1 ] || { echo "lite scan: ${r}_pos should exit 1"; exit 1; }
  grep -qi "SK039-$r" "$tmp/l.txt" || { echo "lite scan: missing $r"; exit 1; }
  sh "$scan" "testdata/rules/${r}_neg.sql" > /dev/null
done

echo "check ok"
