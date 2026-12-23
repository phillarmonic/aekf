---
description: "Append records to agent journals and combine them into snapshots."
icon: lucide/git-merge
---

# Journals and merge

Specified in `SPECIFICATION.md` section 8.4. Package `aekf/journal` opens
per-agent files, allocates namespaced ids, merges journals into a **new**
document, and emits snapshots. `aekf lint` already validates `@journal`
(agent declaration, namespaced ids, `E.agent`, fingerprint coverage) and
`@merge` (sorted unique agents, not combined with `@journal`).

CLI:

```bash
bin/aekf journal new memory/g1.aekf -agent g1 -label researcher
bin/aekf merge g1.aekf g2.aekf -at 20260715T110000Z -o snapshot.aekf
```

`merge` writes a merged snapshot by default (`@merge` + `@snapshot`;
`provenance=` is omitted when implicit). Pass `-full` to keep every input
record without compacting.
`-keep TYPES` retains listed types even when unreferenced. Fingerprints
collapse to `@fingerprints` unless `-no-batch`; uncited paths are pruned
unless `-keep-fingerprints`. `-o` is required so an input journal is never
overwritten.

## Journal

One agent, one file:

```aekf
@journal|g1
```

- `g1` must be a declared `@def|agent`
- Every record id is `g1.local` (for example `g1.o7`)
- Every `E.agent` is `g1`
- Cited paths need `@fingerprint` coverage (error if missing); the batch
  `@fingerprints|subject|path=sha256,...` directive counts the same as its
  own single `@fingerprint` lines (see [Directives](directives.md))
- Other agents do not append to this file

Standalone explorations may omit `@journal` and keep bare ids.

```go
import (
    "github.com/phillarmonic/aekf/aekf"
    "github.com/phillarmonic/aekf/aekf/journal"
)

j, err := journal.Open(path, "g1", "researcher")
rec, err := j.Append(aekf.Record{
    Type:   "E",
    Fields: []string{"", "", "20260715T102200Z", "open", "Find why refresh fails"},
})
// rec.ID() == "g1.e1"
```

`Append` writes one new line (`O_APPEND`). It never rewrites earlier bytes.
Pass an empty id to allocate `agent.<type><n>` (decimal suffix).
`AppendDirective` adds later `@fingerprint` / `@subject` / extra `@def`
lines; `@journal`, `@merge`, and `@snapshot` are rejected.

## Merge

Always a **new** document. Inputs are not edited.

```aekf
@merge|20260715T110000Z|g1,g2
```

Agent ids are sorted lexicographically. No `@journal` on the output.

```go
res, err := journal.Merge([]*aekf.Document{docG1, docG2}, journal.MergeOptions{
    CreatedAt: "20260715T110000Z",
})
```

Input slice order does not change the body. Data records sort by:

1. Timestamp (`at`, else `E.started_at`, else previous timestamp in that
   journal, else empty with a warning)
2. Agent id (id prefix)
3. Source line number (after canonicalizing source order by journal agent)

Directives are a union of `@def`, `@subject`, and `@fingerprint`. The same
id with two different values is an error. Merge writes fingerprints as one
`@fingerprints` line per subject (sorted by path). Pass `-no-batch` to keep
single `@fingerprint` lines. Compact merge drops fingerprint entries whose
path is not cited by any kept record; `-keep-fingerprints` disables that.

Cross-agent references resolve after merge, not inside a single journal.
Live journals report those cites as `info` until `aekf lint -with` or a merge
makes them resolve.

## Merged snapshot

`MergeOptions.Compact` (or `journal.Snapshot`) writes `@merge` plus
`@snapshot` on the same file. Every kept data record gets `provenance=`
(the namespaced id in the source journal) unless provenance is implicit: a
merge preserves journal namespaced ids, so a kept record whose id is
`agent.local` with `agent` on the `@merge` line may omit `provenance=` — it
defaults to the record's own id (implicit provenance). Explicit
`provenance=` remains required when the output id was rewritten from the
source id (for example `log.c2` kept as `c2`). Retention follows section
8.1: current claims, accepted/implemented decisions, open questions and
next actions, latest final/handoff summary, then evidence and entities those
rows still need. A dropped superseded id is named in `@retired|id,...`
(snapshot-only, header), and a `supersedes` relation whose target was retired
is retained: it resolves through `@retired` instead of dangling.

Transparency of the compaction:

- **Retired records.** `@retired|id,...` names every collapsed superseded id
  (snapshot-only, at most once, among the header directives). A retained
  relation citing one still resolves, and the retention summary lists them.
- **Dropped-record block.** Compacted output appends comment lines such as
  `# dropped superseded: g1.c2` that list dropped ids by reason
  (`superseded`, `rejected`, `cancelled`, `unreferenced`). Comments never
  affect validity.
- **Keep list.** `-keep Q,X` (or `MergeOptions.KeepTypes`) keeps those
  record types even when unreferenced; kept rows still need provenance and
  retained-closure still applies.
- **Retention summary.** Every merge/snapshot reports kept/dropped counts by
  type and drop reason, plus any retired ids — `aekf merge` prints it to
  stderr (also in `-json`) and MCP `memory_merge` returns it. `-explain` lists the per-record reason
  (status, latest summary, closure, keep list) for diagnostic use and does
  not change the document body.

See [Staleness and trust](staleness.md) for provenance as a trust rule.
Worked listings live in `SPECIFICATION.md` section 12. This repo also ships
a two-agent loop: `examples/memory-loop-g1.aekf` and
`examples/memory-loop-g2.aekf` merge to `examples/memory-loop.aekf`
([Examples](../examples.md)).
