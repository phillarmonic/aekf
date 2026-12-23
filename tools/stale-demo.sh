#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
work=$(mktemp -d "${TMPDIR:-/tmp}/aekf-stale-demo.XXXXXXXX")
trap 'rm -rf "$work"' EXIT
trap 'exit 1' HUP INT TERM

(cd "$root" && go build -o "$work/aekf" ./cmd/aekf)
cp -R "$root/examples/stale-demo/." "$work/"
cd "$work"

./aekf lint stale-demo.aekf >/dev/null
./aekf stale -C . stale-demo.aekf > "$work/before.txt"
cat "$work/before.txt"
if ! cmp -s "$root/examples/stale-demo/expected/before.txt" "$work/before.txt"; then
    printf 'before output differs from examples/stale-demo/expected/before.txt\n' >&2
    diff -u "$root/examples/stale-demo/expected/before.txt" "$work/before.txt" >&2 || true
    exit 1
fi

printf '\nEdit session.go: session timeout 30 -> 45 minutes\n\n'
sed 's/const SessionTimeout = 30 \* time.Minute/const SessionTimeout = 45 * time.Minute/' session.go > session.go.tmp
mv session.go.tmp session.go
./aekf stale -C . stale-demo.aekf > "$work/after.txt"
cat "$work/after.txt"
if ! cmp -s "$root/examples/stale-demo/expected/after.txt" "$work/after.txt"; then
    printf 'after output differs from examples/stale-demo/expected/after.txt\n' >&2
    diff -u "$root/examples/stale-demo/expected/after.txt" "$work/after.txt" >&2 || true
    exit 1
fi
