---
description: "Explore AEKF files that record real investigations, a two-agent memory loop, and the runnable staleness demo."
icon: lucide/folder-open
---

# Examples

`examples/` holds dogfooded explorations. Most subjects have a log (`*.aekf`, which must lint clean), a human-readable walkthrough (`*-exploration.md`), and field notes (`*-field-notes.md`).

The memory-loop example adds two per-agent journals (`memory-loop-g1.aekf`, `memory-loop-g2.aekf`) plus the merged snapshot (`memory-loop.aekf`).

`examples/stale-demo/` is the sixty-second staleness demo. It contains `session.go`, `health.go`, and a log whose claims cite both files through real SHA-256 fingerprints. Run it from the repository root:

```bash
xdrun demo
```

The task builds `aekf`, copies the example to a temporary directory, and runs `aekf stale` twice. Before the edit all three claims are fresh. The script then changes `SessionTimeout` in `session.go` from 30 to 45 minutes. On the second run, the changed path is `session.go` with a hash mismatch, the two session claims are stale through observation `g1.o1`, and the unrelated health claim `g1.c3` stays fresh. The demo works outside Git history, so a fresh clone gives the same result, and the temporary copy keeps the working tree clean. Golden files in `examples/stale-demo/expected/` pin both reports.

The `xdrun ci` pipeline lints every `examples/*.aekf` file plus `examples/stale-demo/*.aekf`, runs `xdrun demo`, and runs `xdrun memory-loop` (merge, index, embed, query, stale). Remote-tree logs carry `@fingerprint` lines for each cited path (digest is SHA-256 of `subject:path`, because those trees are not in this repo). The memory-loop snapshot fingerprints real files in this checkout. Info-level `terse` hints may still appear; they do not fail lint. `memory-loop-g2.aekf` reports unresolved `g1.*` cites as `info` (`ref-cross-agent`), not warnings. Pass `-with examples/memory-loop-g1.aekf` to resolve them without merging.

| Subject | What it is | What it exercises |
| --- | --- | --- |
| [caphsule](https://github.com/phillarmonic/aekf/blob/master/examples/caphsule.aekf) | NVM-style PHP runtime manager | Inline `loc:`, `topic` / `sev`, optional confidence, `@subject` version pin |
| [drun](https://github.com/phillarmonic/aekf/blob/master/examples/drun.aekf) | Semantic task-automation DSL | `@def\|topic`, `X` fragment promotion, `prio` on next actions |
| [memory-loop](https://github.com/phillarmonic/aekf/blob/master/examples/memory-loop.aekf) | This repository (journals + merge + index + stale) | First two-agent memory loop; merged snapshot with implicit provenance; fingerprint stale after a copied tree moved |
| [stale-demo](https://github.com/phillarmonic/aekf/blob/master/examples/stale-demo/stale-demo.aekf) | Session timeout and health check sample | Real fingerprints, computed staleness, propagated claims, and a fresh unrelated claim |

Use `xdrun example` to lint and token-analyze the caphsule file. Point `xdrun lint` / `parse` / `tokens` at another path with `file=…`.
