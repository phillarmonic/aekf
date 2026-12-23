# AEKF field notes: first full memory loop on this repository

Dogfood of journals, merge, index, query, render, and stale against AEKF
itself. Encoded in [`memory-loop-g1.aekf`](./memory-loop-g1.aekf),
[`memory-loop-g2.aekf`](./memory-loop-g2.aekf), and the merged snapshot
[`memory-loop.aekf`](./memory-loop.aekf). Readable findings:
[`memory-loop-exploration.md`](./memory-loop-exploration.md).

Earlier examples are compiled single-writer logs. This round is the first time
two agents wrote separate journals and we consumed them through the memory
CLI without editing any existing AEKF line.

## What we ran

```bash
go build -o bin/aekf ./cmd/aekf
bin/aekf lint examples/memory-loop-g1.aekf examples/memory-loop-g2.aekf
bin/aekf merge examples/memory-loop-g1.aekf examples/memory-loop-g2.aekf \
  -at 20260905T022000Z -o examples/memory-loop.aekf
bin/aekf index build -db /tmp/aekf-memloop-index.sqlite examples/memory-loop.aekf
bin/aekf query -json -type C -db /tmp/aekf-memloop-index.sqlite examples/memory-loop.aekf
bin/aekf query -json -path aekf/stale/detect.go -db /tmp/aekf-memloop-index.sqlite examples/memory-loop.aekf
bin/aekf render -budget 600 examples/memory-loop.aekf
bin/aekf stale -json -C . examples/memory-loop.aekf
```

Reproduce fingerprint staleness (non-git `-C`, so git mode does not win):

```bash
mkdir -p /tmp/aekf-memloop
for f in \
  aekf/journal/file.go aekf/journal/merge.go aekf/journal/snapshot.go \
  aekf/index/ingest.go aekf/index/query.go aekf/index/render.go \
  aekf/stale/eval.go aekf/stale/detect.go cmd/aekf/main.go
do
  mkdir -p "/tmp/aekf-memloop/$(dirname "$f")"
  cp "$f" "/tmp/aekf-memloop/$f"
done
# before: changed_paths null
bin/aekf stale -json -C /tmp/aekf-memloop examples/memory-loop.aekf
echo '// subject moved' >> /tmp/aekf-memloop/aekf/stale/eval.go
# after: fingerprint hit on aekf/stale/eval.go; g2.a1 and g2.o1 direct; g2.c1 propagated
bin/aekf stale -json -C /tmp/aekf-memloop examples/memory-loop.aekf
```

The snapshot still lints clean after that edit. Labels live in the report.

## What worked

- Namespaced ids and `@journal` lint are strict enough to catch a bare id, and
  loose enough that g2 may cite `g1.c2` before merge (warnings, not errors).
- `merge -o` refused to be a silent overwrite. Compaction dropped answered
  questions and `X` entities while keeping current claims, the accepted
  decision, open next actions, and both final summaries. Implicit provenance
  (namespaced ids on `@merge`) made the snapshot valid without a `provenance=`
  tag on every kept row.
- Index rebuild stats: 1 document, 2 explorations, 47 records, 11 relations.
- Query `-type C` returned eight current claims, `explored: true`,
  `freshness: fresh` while the tree still matched.
- Render with a tight token budget led with those claims. Good agent pack.
- Fingerprint stale after a copy-tree edit matched the spec: direct hits on
  the action and observation that cite `eval.go`, then `supports` into `g2.c1`.
  `g2.s1` stayed fresh (no evidence path through `eval.go`).

## What was awkward

1. **Git mode used to hide working-tree fingerprint drift (fixed).** Earlier
   `aekf stale -C .` treated this checkout as git and compared only `@subject`
   version to `HEAD`, so uncommitted edits to `eval.go` did not appear. The
   union detector now runs both: git `diff <pin>..<compare>` and the
   fingerprint digest, so an uncommitted edit is reported with cause
   `fingerprint`, a moved pin with cause `git`, and both with cause `both`.
   The human report prints the active mode (`git+fingerprint`, `git pin only`,
   or `fingerprint only`) and `-pin-only` reproduces the old pure-git-pin
   behaviour when only committed movement should count.

2. **Merge compaction used to be opaque (now explained).** Default retention
   still drops unreferenced `Q` and `X`. `-keep Q,X` retains those types,
   `-explain` lists every dropped id with a reason, and the snapshot ends
   with `# dropped <reason>: <ids>` comments (comments never affect lint).
   The retention summary goes to stderr and to `memory_merge`. `-full` still
   keeps every input record.

3. **g2 journal used to always warn (now info).** Cross-agent evidence is the
   point of journals. Unresolved `g1.*` cites in `g2` are `info`
   (`ref-cross-agent`), not warnings. `aekf lint -with examples/memory-loop-g1.aekf
   examples/memory-loop-g2.aekf` resolves them without merging.

4. **Fingerprints plus git pin can disagree.** Digests here are SHA-256 of
   current files at exploration time; `@subject` version is `4d7648edd659`.
   After later commits, the git detector marks paths stale while fingerprints
   still describe the old bytes: the union reports cause `both` and reverifies
   once the agent appends a fresh fingerprint and a `reverifies` row. Git is
   an addition, not a replacement; see SPECIFICATION.md 8.2.

## Snapshot size

The committed snapshot uses implicit provenance, one batched `@fingerprints`
line, and only fingerprints still cited by kept rows. Current token counts for
the raw snapshot, a rendered context pack, and an OKF export are generated by
`xdrun bench` in [bench/results/tokens.json](../bench/results/tokens.json).

## Did the memory features help?

Yes. Two agents, one snapshot, structural query, a budgeted pack, and a stale
report after the subject moved, with zero line mutations. The remaining sharp
edges are operator UX (git vs fingerprint, compaction surprise, lint warnings
on live journals), not format holes.

## Second run of the memory loop

Rebuilt `bin/aekf` and `bin/aekf-mcp`, then re-ran merge, index, embed, query,
render, and union `stale` against the same journals. The snapshot is already
the cheaper-header form (implicit provenance, one `@fingerprints` line, unused
paths pruned), so a default merge at `-at 20260905T022000Z` is byte-identical
to `examples/memory-loop.aekf`.

### Token comparison

The compact snapshot headers and pruned fingerprints are the committed form.
`-explain` lists kept records and dropped `unreferenced` records; the snapshot
body matches the default merge, with `# dropped unreferenced: …` already
present. The current token comparison for the committed snapshot, its rendered
context pack, and its OKF export is in
[bench/results/tokens.json](../bench/results/tokens.json).

### Incremental ingest and embed

Against a fresh catalog at `/tmp/aekf-memloop-round2.sqlite`:

```text
index 1: ingested=1 skipped=0  documents=1 explorations=2 records=47 relations=11 embeddings=0
index 2: ingested=0 skipped=1  (same stats)
embed -mock 1: embedded=23 skipped=0 total=23
embed -mock 2: embedded=0  skipped=23 total=23
```

The second index build skipped the unchanged digest. The second mock embed
wrote nothing.

### Freshness cache

`aekf query -json -type C` on this checkout reports `explored: true`,
`freshness: stale`, 8 hits. HEAD has moved past pin `4d7648edd659`, and
several cited files differ in both git and fingerprint (`reason: both` on
ingest, query, merge, snapshot, detect, eval). That is expected: the snapshot
is a historical pin, not a live checkout.

A second query with the same flags on the live tree can miss the cache if
cited files change underfoot. Copying the snapshot and its fingerprinted paths
into a frozen, non-git tree and querying twice with `-C` there exercises the
cache path. Cache-hit evidence is the stable `freshness.computed_at`, not wall
time (process startup dominates on a 47-record file). `-no-cache` still returns
the same labels and does not rewrite the row.

### Union stale: uncommitted fingerprint

`aekf stale -json -C . examples/memory-loop.aekf` reports mode
`git+fingerprint`. Appending one comment to `aekf/journal/file.go` without
committing added:

```text
{"subject":"aekf","path":"aekf/journal/file.go","reason":"fingerprint"}
```

Direct stale includes `g1.a1` and `g1.o1` (they cite that path). The file was
reverted with `git checkout --`; journals and the snapshot were not rewritten.

### Lint

`examples/memory-loop-g2.aekf` alone: 0 errors, 0 warnings, 3
`ref-cross-agent` infos. `aekf lint -with examples/memory-loop-g1.aekf
examples/memory-loop-g2.aekf` is clean. All `examples/*.aekf` lint with zero
warnings (terse infos on older compiled logs only).
