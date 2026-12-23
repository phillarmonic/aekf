# Exploration: AEKF memory loop on this repository

Human-readable findings from a two-agent walk of
[AEKF](https://github.com/andersonpem/aekf) itself, pinned to commit
`4d7648edd659`. Journals are [`memory-loop-g1.aekf`](./memory-loop-g1.aekf)
(researcher) and [`memory-loop-g2.aekf`](./memory-loop-g2.aekf) (reviewer).
The merged snapshot is [`memory-loop.aekf`](./memory-loop.aekf). Notes on how
the loop behaved are in [`memory-loop-field-notes.md`](./memory-loop-field-notes.md).

This is the first example that is a **memory loop** rather than a compiled
single-writer log: two `@journal` files, `aekf merge -o`, `aekf index build`,
`aekf query`, `aekf render`, then `aekf stale` after the cited tree moved.

## What we asked

g1: how this checkout implements append-only journals, merge, index, query, and
render.

g2: how computed staleness labels records after the subject moves, and whether
merge really leaves input journals alone.

## Journals and merge

`journal.File.Append` allocates `g1.local` / `g2.local` ids and writes with
`O_APPEND`. `Open` will not let a second agent append to the same file.

`journal.Merge` requires `CreatedAt` and returns new text. The CLI insists on
`-o` so an input path cannot be the destination. Default merge is a snapshot:
`@merge`, `@snapshot`, compaction. Namespaced ids carry implicit provenance (no
`provenance=` tag on kept rows). Fingerprints emit as one `@fingerprints` line
per subject, and uncited paths are pruned. g2's cites of `g1.c2` are
`ref-cross-agent` info inside the g2 journal and resolve after merge or
`lint -with`.

## Index, query, render

`index.Rebuild` makes the catalog match the given paths. Unchanged file
digests are skipped (`ingested=0 skipped=1` on a second `index build` of this
snapshot). The catalog is not a second source of truth. `aekf embed -mock`
fills 23 prose rows once; a second run reports `embedded 0 skipped 23`.

`index.Query` with `-type C` on the snapshot still returns eight current
claims and `explored: true`. While the tree matched the fingerprints,
overall `freshness` was `fresh`. After later commits it is `stale` with
union causes (see below). Repeat queries over an unchanged tree reuse the
catalog `freshness` row (`-no-cache` re-evaluates and does not store).
`-path aekf/stale/detect.go` returned the inspect action and the two
observations that cite that file.

`aekf render -budget 600` kept the current claims, decisions, next actions, and
summaries, and dropped most observations. The snapshot file itself was
unchanged.

## Staleness after the subject moved

`-C .` on this git checkout is **git+fingerprint** (union). Git still diffs
`<pin>..HEAD`; fingerprints still hash cited files. At pin `4d7648edd659` the
git diff was empty on the first pass. An uncommitted edit used to be invisible
under pure git-pin; it is now `reason: fingerprint`. A committed move of a
cited path that also no longer matches the stored digest is `reason: both`.
`-pin-only` reproduces the old git-pin-only detector.

g2's journal still records the old observation (`g2.o2`: fingerprint skipped
inside git). That line is not rewritten. The engine behaviour is the union
described above.

To exercise fingerprint-only (when `-C` is not a git work tree), we copied
the fingerprinted files into `/tmp/aekf-memloop` and appended a line to
`aekf/stale/eval.go` there. `aekf stale -json -C /tmp/aekf-memloop` then
reported:

- changed path `aekf/stale/eval.go`, reason `fingerprint`
- direct stale: `g2.a1`, `g2.o1`
- propagated stale claim: `g2.c1`

On the second-round dogfood, an uncommitted append to `aekf/journal/file.go`
in this checkout produced `reason: fingerprint` for that path (direct
`g1.a1`, `g1.o1`). The edit was reverted. Journals and the snapshot were not
rewritten. Freshness is a report; labels may be cached in SQLite, never on an
AEKF line.

## Claims we are keeping

1. Journal append is `O_APPEND` with namespaced ids.
2. Merge and snapshot always produce a new document.
3. Namespaced ids in a snapshot are implicit provenance (source journal
   prefix); there is no `provenance=` tag on every kept row.
4. SQLite is derived; unchanged digests skip re-ingest; embeddings keyed by
   text hash survive a rebuild.
5. Query is already-explored plus freshness; render emits a new pack.
6. Staleness is computed at query time and may be cached in the catalog
   `freshness` table. No tool rewrites an existing AEKF line to store a
   label.
7. Inside this git checkout, `aekf stale -C .` unions git pin versus `HEAD`
   with live fingerprint mismatch. Uncommitted edits are `fingerprint`;
   committed movement plus digest drift is `both`.
