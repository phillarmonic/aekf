<div align="center">
  <img src="docs/assets/phillarmonic-symbol.png" alt="AEKF" width="120">
  <h1>AEKF</h1>
  <p><strong>Agent memory that knows when it's stale</strong></p>
  <p>AEKF is an append-only format and Go toolset for coding agents and their developers: record what was explored, link claims to source files, and flag stale notes before reuse.</p>
  <p>
    <a href="go.mod"><img src="https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&amp;logoColor=white" alt="Go 1.27"></a>
    <a href=".github/workflows/ci.yml"><img src="https://github.com/phillarmonic/aekf/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
    <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-green" alt="MIT License"></a>
  </p>
</div>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/hero-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/hero-light.svg">
    <img src="docs/assets/hero-light.svg" alt="Staleness demo output: editing SessionTimeout in session.go marks g1.c1 and g1.c2 stale while g1.c3 stays fresh" width="720">
  </picture>
</p>

## Set it up with a coding agent

Paste this prompt into your agent:

```text
Read https://phillarmonic.github.io/aekf/llms.txt and set me up with AEKF.
```


## Install

Prebuilt `aekf` and `aekf-mcp` archives for Linux, macOS, and Windows (`amd64` and `arm64`) are attached to each [release](https://github.com/phillarmonic/aekf/releases) with a `SHA256SUMS` manifest. Or install the CLI and MCP server with Go 1.27 or newer (the floor declared in `go.mod`):

```bash
go install github.com/phillarmonic/aekf/cmd/aekf@latest
go install github.com/phillarmonic/aekf/cmd/aekf-mcp@latest
```

From a checkout:

```bash
go build -o bin/aekf ./cmd/aekf
go build -o bin/aekf-mcp ./cmd/aekf-mcp
```

## Try the staleness demo

The demo needs Go and `xdrun` (`drun`). From the repository root:

```bash
xdrun demo
```

The demo builds `aekf`, copies `examples/stale-demo/` to a temporary directory, and runs `aekf stale` before and after changing `SessionTimeout` in `session.go` from 30 to 45 minutes. Before the edit, `g1.c1`, `g1.c2`, and `g1.c3` are fresh. After it, the two session claims go stale through observation `g1.o1` while `g1.c3` stays fresh. Output matches the terminal card above, and the working tree stays clean because the demo runs outside Git history in a temporary copy.

## Evidence

- **Staleness accuracy.** In the hand-labelled corpus, `aekf stale` detected 5 of 6 expected-stale claims and wrongly flagged 5 expected-fresh claims as stale after comment-only edits, with 24 correctly fresh claims across 35 labels. See [staleness accuracy](docs/performance.md#staleness-accuracy).
- **Token cost.** For `examples/memory-loop.aekf` with `cl100k_base`, raw AEKF is 2,372 tokens, a rendered context pack is 2,050, and an OKF export is 5,669. Raw AEKF costs 322 tokens more than the rendered pack and 3,297 fewer than OKF. See [token comparison](docs/performance.md#token-comparison).
- **Catalog speed.** On an Apple M4 at the 10,000-record benchmark size, a structural query takes 58.1 ms, a warm freshness query takes 80.7 ms, and semantic ranking takes 135.8 ms. The command and machine details live in [bench/results/performance.json](bench/results/performance.json) and [performance](docs/performance.md#catalog-and-ranking-benchmarks).

## Why it exists

Coding agents start every session without the last one's context. They re-read the same files, or they keep a notes file that still claims a timeout is 30 minutes after someone changed it to 45. AEKF records exploration as append-only lines whose claims cite source paths with `@fingerprint` hashes and optional Git pins. Freshness is computed on read, so a cited file that changes marks dependent claims stale and leaves unrelated claims alone.

The format stays plain text because agents and people both need to read it. A line-oriented log is cheap to append, easy to diff, and usable without a service running.

## How it works

```mermaid
flowchart LR
  Explore[Agent explores] --> Journal[Append to a per-agent journal]
  Journal --> Snapshot[Merge into a new snapshot]
  Snapshot --> Catalog[(SQLite catalog)]
  Snapshot --> Stale[Compute freshness]
  Files[Cited files and Git pins] --> Stale
  Catalog --> Answer[Query and render context]
  Stale --> Answer
  Snapshot --> OKF[Export OKF v0.3]
  OKF --> Import[Import to a new journal]
```

Records carry exploration, actions, observations, hypotheses, claims, decisions, relations, and summaries. Corrections append superseding records instead of rewriting history. `aekf merge` writes a new snapshot from one or more journals, dropping unreferenced records unless you keep them. The SQLite catalog is derived and can be rebuilt from the AEKF files at any time.

## AEKF and OKF together

AEKF is the working memory an agent writes while it investigates. Open Knowledge Format (OKF) v0.3 is a portable bundle for sharing selected knowledge with other tools. `aekf export okf` projects live observations and claims into an OKF bundle with source URLs resolved through the subject revision, and `aekf import okf` writes a new AEKF journal from an OKF bundle with fingerprints so later bundle edits make derived records stale. Both commands name skipped or dropped material instead of hiding it.

Start with [AEKF vs OKF](docs/vs-okf.md) for the comparison and when to use each alone or together, then read [Publish to OKF](docs/guides/publish-to-okf.md) and [Import from OKF](docs/guides/import-okf.md).

## Commands and packages

### Commands

| Command | What it does |
| --- | --- |
| `aekf lint`, `parse`, `tokens` | Validate, inspect, and token-analyze documents |
| `aekf stale` | Compute freshness from Git pins and file fingerprints |
| `aekf journal new`, `merge`, `verify` | Append-only journals, new snapshots, and verification edges |
| `aekf index build`, `query`, `render`, `embed` | Derived catalog, structural and semantic lookup, and context packs |
| `aekf export okf`, `import okf` | Convert between AEKF and OKF v0.3 |

Flags and full syntax live in [CLI](docs/cli.md).

### Packages

| Package | What it gives you |
| --- | --- |
| `aekf` | Format types, parse, lint, named projection, reports, and trust tiers |
| `aekf/stale` | Freshness labels from Git diffs, file hashes, and expiry deadlines |
| `aekf/journal` | Per-agent journals, merge, snapshots, and verification appends |
| `aekf/index` | Incremental SQLite catalog, structural queries, and context rendering |
| `aekf/embed` | Embedding storage and cosine ranking for semantic queries |
| `aekf/okf` | OKF v0.3 export, import, and bundle validation |
| `cmd/aekf-mcp` | MCP stdio server for query, render, append, stale, and merge |

Worked examples for two codebases and a two-agent memory loop are in [`examples/`](examples) and documented in [Examples](docs/examples.md). The full format definition is [`SPECIFICATION.md`](SPECIFICATION.md), with a compact reference in [`AEKF.compact.md`](AEKF.compact.md).

## What it does not do

- **Semantic staleness.** Freshness comes from Git diffs and SHA-256 file hashes. A comment-only edit still marks claims stale, which accounts for the 5 false positives, and a citation without a fingerprint cannot be checked outside Git, which accounts for the one miss in the [accuracy corpus](docs/performance.md#staleness-accuracy).
- **Authentication.** Trust tiers are advisory labels computed from declarations in the document. There are no signatures, access rights, or identity checks.
- **A hosted service.** Everything runs locally over files and an optional SQLite catalog. Embeddings call an OpenAI-compatible endpoint, or a deterministic mock in tests.
- **A replacement for source or Git history.** AEKF stores claims and evidence pointers. The code and history remain the source of truth.

[Limitations](docs/limitations.md) covers the unauthenticated actors, file-level staleness, measured false positives, unhashable sources, single-implementation status, readability, and import losses in detail.

## Docs

- [Documentation site](https://phillarmonic.github.io/aekf/) covers the format, CLI, library, MCP server, and guides.
- [llms.txt](https://phillarmonic.github.io/aekf/llms.txt) is a compact setup guide for coding agents.
- [CLI](docs/cli.md), [Go library](docs/library.md), [SQLite index](docs/sqlite-index.md), [Embeddings](docs/embeddings.md), [MCP server](docs/mcp.md)
- [Get started](docs/get-started.md), [format encoding](docs/format/encoding.md), [staleness and trust](docs/format/staleness.md), [journals and merge](docs/format/journals.md), [validation](docs/format/validation.md)
- [Performance](docs/performance.md), [Examples](docs/examples.md), [Limitations](docs/limitations.md), [Automation](docs/automation.md), [Glossary](docs/glossary.md)
- [AEKF vs OKF](docs/vs-okf.md) compares AEKF with Open Knowledge Format v0.3.

## Development

```bash
xdrun ci
xdrun demo
xdrun herocard
xdrun bench
xdrun docs:build
```

`xdrun ci` runs formatting, documentation checks, dependency boundaries, a strict docs build, lint, tests, security scans, both binaries, example lint, the staleness demo, memory loop, OKF round trip, and the hero card drift check. `xdrun herocard` regenerates `docs/assets/hero-light.svg` and `docs/assets/hero-dark.svg` from the demo output; `xdrun herocard-check` fails when they are out of date. The repository layout and every task are listed in [Automation](docs/automation.md).

## Licence

MIT. See [LICENSE](LICENSE).

By Phillarmonic Software.
