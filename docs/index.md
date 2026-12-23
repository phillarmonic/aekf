---
title: Agent memory that knows when it's stale
description: "Agent memory that knows when it's stale. AEKF is an append-only format and Go toolset for coding agents and their developers: record what was explored, link claims to source files, and flag stale notes before reuse."
icon: lucide/book-open
---

# Agent memory that knows when it's stale

AEKF is an append-only format and Go toolset for coding agents and their developers: record what was explored, link claims to source files, and flag stale notes before reuse.

Editing one constant in `session.go` marks the two session claims stale through observation `g1.o1` while the unrelated health claim `g1.c3` stays fresh. In the [hand-labelled accuracy corpus](performance.md#staleness-accuracy), `aekf stale` detected **5 of 6** expected-stale claims.

<p align="center" class="aekf-hero">
  <img class="aekf-hero-light" src="assets/hero-light.svg" alt="Staleness demo output: editing SessionTimeout in session.go marks g1.c1 and g1.c2 stale while g1.c3 stays fresh" width="720">
  <img class="aekf-hero-dark" src="assets/hero-dark.svg" alt="Staleness demo output: editing SessionTimeout in session.go marks g1.c1 and g1.c2 stale while g1.c3 stays fresh" width="720">
</p>

## Install

Download a prebuilt archive for Linux, macOS, or Windows (`amd64` or `arm64`) from [GitHub Releases](https://github.com/phillarmonic/aekf/releases), or install the CLI with Go 1.27 or newer:

```bash
go install github.com/phillarmonic/aekf/cmd/aekf@latest
```

From a checkout, build it with `go build -o bin/aekf ./cmd/aekf`. [Get started](get-started.md) installs both binaries and walks through a journal whose claim goes stale when its cited file changes.

## Three measured numbers

- **Staleness accuracy.** In the hand-labelled corpus, `aekf stale` detected 5 of 6 expected-stale claims and wrongly flagged 5 expected-fresh claims as stale after comment-only edits, with 24 correctly fresh claims across 35 labels. See [staleness accuracy](performance.md#staleness-accuracy).
- **Token cost.** For `examples/memory-loop.aekf` with `cl100k_base`, raw AEKF is 2,372 tokens, a rendered context pack is 2,050, and an OKF export is 5,669. Raw AEKF costs 322 tokens more than the rendered pack and 3,297 fewer than OKF. See [token comparison](performance.md#token-comparison).
- **Catalog speed.** On an Apple M4 at the 10,000-record benchmark size, a structural query takes 58.1 ms, a warm freshness query takes 80.7 ms, and semantic ranking takes 135.8 ms. The command and machine details live in [`bench/results/performance.json`](https://github.com/phillarmonic/aekf/blob/master/bench/results/performance.json) and [performance](performance.md#catalog-and-ranking-benchmarks).

## What it replaces

Coding agents start every session without the last one's context. They re-read the same files, or they keep a notes file that still claims a timeout is 30 minutes after someone changed it to 45. AEKF replaces that notes file and those repeated reads with append-only exploration whose claims cite source paths. Freshness is computed on read, so a cited file that changes marks dependent claims stale and leaves unrelated claims alone.

## What it does not do

| Limit | What that means |
| --- | --- |
| Semantic staleness | Freshness comes from Git diffs and SHA-256 file hashes. A comment-only edit still marks claims stale, and a citation without a fingerprint cannot be checked outside Git. |
| Authentication | Trust tiers are advisory labels computed from declarations in the document. There are no signatures, access rights, or identity checks. |
| Hosted service | Everything runs locally over files and an optional SQLite catalog. Embeddings call an OpenAI-compatible endpoint, or a deterministic mock in tests. |
| Source of truth | AEKF stores claims and evidence pointers. The code and Git history remain the source of truth. |

[Limitations](limitations.md) covers these in more detail, including unauthenticated actors, file-level staleness, the measured 5 false positives, unhashable sources, readability, and import losses. [AEKF vs OKF](vs-okf.md) compares AEKF with Open Knowledge Format v0.3, including when OKF is the better choice and when to use both.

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

Records carry exploration, actions, observations, hypotheses, claims, decisions, relations, and summaries. Corrections append superseding records instead of rewriting history. `aekf merge` writes a new snapshot from one or more journals, and the SQLite catalog is derived and can be rebuilt from the AEKF files at any time.

## Read next

- [Get started](get-started.md) installs the CLI and MCP server, runs the staleness demo, creates a journal, appends a claim, checks staleness, and connects the MCP server.
- [Format](format/encoding.md): [encoding and identifiers](format/encoding.md), [directives](format/directives.md), [records](format/records.md), [references](format/references.md), [validation](format/validation.md), [staleness and trust](format/staleness.md), [trust and verification](format/trust.md), and [journals and merge](format/journals.md).
- Reference: [CLI](cli.md), [Go library](library.md), [SQLite index](sqlite-index.md), [embeddings](embeddings.md), [MCP server](mcp.md), [performance](performance.md), [limitations](limitations.md), [AEKF vs OKF](vs-okf.md), and [glossary](glossary.md).
- Guides: [examples](examples.md), [publish to OKF](guides/publish-to-okf.md), and [import from OKF](guides/import-okf.md).
- Project: [automation and repo layout](automation.md), [changelog](changelog.md), [decisions](adr/0001-verification-expiry-okf.md), [working on AEKF](workflow.md), [repository](https://github.com/phillarmonic/aekf), and [MIT licence](https://github.com/phillarmonic/aekf/blob/master/LICENSE).
