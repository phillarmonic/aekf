#!/bin/sh
set -eu

work=$(mktemp -d "${TMPDIR:-/tmp}/aekf-okf-roundtrip.XXXXXXXX")
trap 'rm -rf "$work"' EXIT
trap 'exit 1' HUP INT TERM

pinned=
while IFS='|' read -r directive id revision uri; do
    if [ "$directive" = '@subject' ] && [ "$id" = 'aekf' ]; then
        pinned=$revision
        break
    fi
done < examples/memory-loop.aekf
: "${pinned:?missing aekf subject revision in the memory-loop fixture}"

subject=.
if ! git rev-parse --verify --quiet --end-of-options "$pinned^{commit}" >/dev/null; then
    # A shallow clone lacks the pinned commit. Give the pin-only comparison a
    # temporary repository whose tag resolves, so -pin-only compares the pin
    # with itself without needing the old history.
    subject="$work/subject"
    mkdir "$subject"
    git -C "$subject" init -q
    GIT_AUTHOR_NAME=aekf GIT_AUTHOR_EMAIL=aekf@example.invalid \
    GIT_COMMITTER_NAME=aekf GIT_COMMITTER_EMAIL=aekf@example.invalid \
        git -C "$subject" -c commit.gpgsign=false commit -q --allow-empty -m baseline
    git -C "$subject" tag "$pinned"
fi

bundle="$work/bundle"
imported="$work/imported.aekf"

go run ./cmd/aekf export okf -o "$bundle" -C "$subject" -pin-only -rev "$pinned" examples/memory-loop.aekf > "$work/export.txt"
grep -Eq '^exported [1-9][0-9]* concepts ' "$work/export.txt"
go run ./cmd/aekf import okf -o "$imported" "$bundle" > "$work/import.txt"
grep -Eq '^imported [1-9][0-9]* records ' "$work/import.txt"
go run ./cmd/aekf lint "$imported"
