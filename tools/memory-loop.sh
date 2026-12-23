#!/bin/sh
set -eu

work=$(mktemp -d "${TMPDIR:-/tmp}/aekf-memory-loop.XXXXXXXX")
trap 'rm -rf "$work"' EXIT
trap 'exit 1' HUP INT TERM

snapshot="$work/snapshot.aekf"
catalog="$work/catalog.sqlite"
go run ./cmd/aekf merge -at 20260905T022000Z -o "$snapshot" examples/memory-loop-g1.aekf examples/memory-loop-g2.aekf
cmp examples/memory-loop.aekf "$snapshot"
go run ./cmd/aekf index build -db "$catalog" "$snapshot"
go run ./cmd/aekf embed -mock -db "$catalog" "$snapshot"
subject=.
pinned=
while IFS='|' read -r directive id revision uri; do
    if [ "$directive" = '@subject' ] && [ "$id" = 'aekf' ]; then
        pinned=$revision
        break
    fi
done < examples/memory-loop.aekf
: "${pinned:?missing aekf subject revision in the memory-loop fixture}"

if ! git rev-parse --verify --quiet --end-of-options "$pinned^{commit}" >/dev/null; then
    # Export the current tree so the sample can exercise its fingerprint baseline.
    printf 'Pinned example revision %s is unavailable. Checking the exported tree by fingerprint.\n' "$pinned"
    subject="$work/subject"
    mkdir "$subject"
    git archive --output="$work/tree.tar" HEAD
    tar -xf "$work/tree.tar" -C "$subject"
    export GIT_CEILING_DIRECTORIES="$work"
fi

go run ./cmd/aekf query -type C -C "$subject" -db "$catalog" "$snapshot"
go run ./cmd/aekf stale -C "$subject" examples/memory-loop.aekf
