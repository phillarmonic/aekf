---
description: "Changes to AEKF's public module, docs, and tools."
---

# Changelog

## [Unreleased]

## [0.1.1] - 2026-12-23

- Release tags now publish prebuilt `aekf` and `aekf-mcp` archives for Linux, macOS, and Windows on `amd64` and `arm64`. Each archive carries the stamped version and the release attaches a sorted `SHA256SUMS` manifest; `xdrun pack version=<version>` builds the same artifacts locally.

## [0.1.0] - 2026-12-23

- GitHub Actions run `xdrun ci` on Linux, macOS, and Windows for pulls and pushes to `master`, deploy the documentation site from `master`, and publish a GitHub release from a `v*` tag after verification with notes taken from the promoted changelog section. `xdrun prepare-release` aligns the version sites and `xdrun release-notes` writes the release body. The module's Go floor is `1.27`, and `.gitattributes` normalizes tracked text to LF.
- `xdrun okf-roundtrip` exports the pinned memory-loop example to OKF and imports it back to a lint-clean journal in a temporary directory. `xdrun ci` runs it in the standard gate, including in a shallow clone without the pinned revision.
- `aekf import okf -o OUT [-agent ID] BUNDLE` and `okf.Import` write a deterministic, lint-clean AEKF journal from an OKF v0.3 bundle. Each concept maps to an `X` entity and an `F` artifact with SHA-256 and `@fingerprint`, so editing the bundle makes derived records stale. Source-attributed paragraphs become claims, descriptions and unattributed paragraphs become observations, `verified`/`stale_after`/deprecated `superseded_by` map to native constructs, and Markdown links become untyped `references`. Exported `x-aekf-*` records restore their id, text, confidence, status, verification, and expiry; hostile body text stays escaped data, existing output is refused, and dropped metadata is reported. See `docs/guides/import-okf.md`.
- `aekf export okf -o OUT FILE` and `okf.Export` write a deterministic OKF v0.3 bundle from live AEKF observations and claims. Each concept carries generated/verified metadata, evidence sources resolved to repository URLs at the subject revision, footnotes, prose relation links, and `x-aekf-*` extension keys. Stale, disputed, rejected, and superseded rows are skipped and named in the report unless `-include-skipped` exports them (superseded as deprecated with `superseded_by`). Existing output paths are refused. See `docs/guides/publish-to-okf.md`.
- `aekf/okf` reads OKF v0.3 bundles into typed concepts, resolving Markdown links and path fields without leaving the bundle root and reporting tolerated defects as findings. The vendored Acme Retail fixture is pinned to OKF commit `dfef2d1572aba0f9a1b7d305f6cf02836b62cce1` with its Apache-2.0 license and attribution.
- `aekf verify JOURNAL RECORD -as human:NAME [-at STAMP]` appends an actor declaration when missing and a timestamped `verifies` edge through `aekf/journal`, leaving earlier bytes identical. `aekf query` and MCP `memory_query` add a computed `trust` field to each factual hit and a minimum-tier filter (`-min-trust`, `min_trust`). MCP `memory_append` refuses a `verifies` edge from a `human:` actor unless `aekf-mcp` starts with `-allow-human-verification` (the refusal error names the flag). MCP `memory_stale` reports computed `trust` tiers and per-record `causes`, including `expired` deadlines.
- `R` records of type `verifies` record an independent check of an `O`, `H`, `C`, or `D` record by a declared actor. Actor values with `human:`, `team:`, or `process:` prefixes classify verifiers; `aekf.TrustTiers(doc, staleIDs, now)` computes `unverified`, `machine-confirmed`, or `human-reviewed` from eligible checks, with self-checks ignored and warned, stale records reported as `unverified`, and `verifies` never changing freshness. Journals allow a bare declared actor id only in the `verifies` source, and merge, snapshot and render keep `verifies` edges with the actor definitions they need. See `docs/format/trust.md`.
- `O`, `H`, `C`, and `D` records can carry a `stale_after` trailing deadline. `aekf stale` reports expiry as a direct cause, propagates it like a changed path, and invalidates a cached freshness row when the earliest future deadline arrives. `stale.Config.Now` pins the evaluation clock; `stale.Report.Expired` lists affected ids.
- The Go module is now `github.com/phillarmonic/aekf`. Update imports and installation commands that use the old path. The CLI and MCP server report the same build version.
- Project checks now include Go formatting, documentation navigation and links, dependency ownership, and a strict documentation build.
- Freshness evaluation reports an unavailable pinned Git revision before returning labels. The bundled memory-loop check can verify fingerprints against an exported tree in a shallow clone.
- The documentation site carries the Phillarmonic identity, Shiki-highlighted code blocks with accessible contrast in both schemes, a fullscreen diagram viewer, a linked glossary, and an open crawl policy with structured metadata.
