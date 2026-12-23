---
description: "Compare AEKF and Open Knowledge Format v0.3, including when each is the better choice and how to use both."
icon: lucide/scale
---

# AEKF vs Open Knowledge Format

This page compares AEKF with Open Knowledge Format v0.3.
The OKF statements below were checked against OKF v0.3 `SPEC.md` at commit
`dfef2d1572aba0f9a1b7d305f6cf02836b62cce1` (9 December 2026) in the
[open-knowledge-format/open-knowledge-format](https://github.com/open-knowledge-format/open-knowledge-format)
repository. OKF commands and export output are tied to that same commit in
AEKF's tests and vendored fixture.

## Short verdict

AEKF is the working evidence layer. OKF is the published layer.

Choose AEKF when the question is whether a claim still matches the code or
files it cites. Choose OKF when people and agents need portable, readable
knowledge that outlives one tool or one repository. Use both when an agent
should investigate in AEKF and publish the live conclusions as an OKF bundle
for other readers.

## Comparison

Every OKF statement in the table links to the section of OKF v0.3 it comes
from. The AEKF column describes the current AEKF/2 writer.

| Question | AEKF | OKF v0.3 |
| --- | --- | --- |
| Shape | Append-only line-oriented log. Records are pipe-delimited and cite evidence by record id or path. | [v0.3 §3 Bundle structure: a bundle is a directory tree of Markdown concept documents with YAML frontmatter, and a concept is one of those documents](https://github.com/open-knowledge-format/open-knowledge-format/blob/dfef2d1572aba0f9a1b7d305f6cf02836b62cce1/SPEC.md#3-bundle-structure). |
| Required fields | Record grammar and directives are validated by `aekf lint`; current claims require evidence. | [v0.3 §4.1 Frontmatter: `type` is the only required key, and a concept with only `type` is fully conformant](https://github.com/open-knowledge-format/open-knowledge-format/blob/dfef2d1572aba0f9a1b7d305f6cf02836b62cce1/SPEC.md#41-frontmatter). |
| Provenance | Evidence points at local paths with `@fingerprint` SHA-256 hashes and optional `@subject` Git pins, plus external URLs. | [v0.3 §5.1 Provenance: `sources` lists where a concept came from, with optional `id`, `title`, `author`, `usage_count`, and `last_modified`, and body footnotes join claims to source ids](https://github.com/open-knowledge-format/open-knowledge-format/blob/dfef2d1572aba0f9a1b7d305f6cf02836b62cce1/SPEC.md#51-provenance-sources). |
| Trust | Actors, `verifies` relations, and read-time trust tiers. A stale record is reported as `unverified`. | [v0.3 §5.2 Trust and §5.3 Trust tiers: `generated` records how content was made, `verified` records independent checks, and consumers compute unverified, machine-confirmed, or human-reviewed only from current verification events](https://github.com/open-knowledge-format/open-knowledge-format/blob/dfef2d1572aba0f9a1b7d305f6cf02836b62cce1/SPEC.md#52-trust-generated-and-verified). |
| Actors | Actor declarations use `human:`, `team:`, and `process:` prefixes or an agent value. | [v0.3 §7 Actor convention: agents use `<producer>/<version>`, other actors use `<scheme>:<id>` such as `human:`, `team:`, or `process:`, and only the `human:` scheme yields human-reviewed](https://github.com/open-knowledge-format/open-knowledge-format/blob/dfef2d1572aba0f9a1b7d305f6cf02836b62cce1/SPEC.md#7-actor-convention). |
| Freshness | Computed on read from Git diffs, SHA-256 file hashes, and `stale_after` deadlines, then propagated through evidence and `supports`. | [v0.3 §5.5 Lifecycle: `stale_after` is an optional absolute instant, and a concept is stale when `now >= stale_after`](https://github.com/open-knowledge-format/open-knowledge-format/blob/dfef2d1572aba0f9a1b7d305f6cf02836b62cce1/SPEC.md#55-lifecycle-stale_after). [v0.3 §11.2 Consumer rules: consumers SHOULD calculate staleness only from `stale_after`](https://github.com/open-knowledge-format/open-knowledge-format/blob/dfef2d1572aba0f9a1b7d305f6cf02836b62cce1/SPEC.md#112-consumer-rules). |
| Lifecycle | Corrections append a record with `supersedes`; snapshots keep provenance back to source logs. | [v0.3 §5.4 Lifecycle: `status` is `draft`, `stable`, or `deprecated`, and `superseded_by` points to a replacement concept](https://github.com/open-knowledge-format/open-knowledge-format/blob/dfef2d1572aba0f9a1b7d305f6cf02836b62cce1/SPEC.md#54-lifecycle-status-and-superseded_by). |
| Relationships | Typed relations such as `supports`, `derived_from`, `verifies`, and `supersedes` carry direction and meaning. | [v0.3 §6.1 Links between concepts and §6.4 The bundle graph: Markdown links assert untyped directed relationships, and path fields add edges to the bundle graph](https://github.com/open-knowledge-format/open-knowledge-format/blob/dfef2d1572aba0f9a1b7d305f6cf02836b62cce1/SPEC.md#64-the-bundle-graph). |
| Browse and history files | The journal is the record; `aekf render` makes a lean context pack. | [v0.3 §8 Index files: `index.md` files list directory contents for progressive disclosure](https://github.com/open-knowledge-format/open-knowledge-format/blob/dfef2d1572aba0f9a1b7d305f6cf02836b62cce1/SPEC.md#8-index-files). [v0.3 §9 Log files: an optional `log.md` groups chronological prose entries under `YYYY-MM-DD` headings](https://github.com/open-knowledge-format/open-knowledge-format/blob/dfef2d1572aba0f9a1b7d305f6cf02836b62cce1/SPEC.md#9-log-files). |
| Computations | Records evidence and claims; it does not execute code or attest a computation run. | [v0.3 §10 Attested computations: an Attested Computation concept declares `runtime`, `parameters`, an `executor`, and a deterministic `attester` so a consumer can confirm that a run computed a value the sanctioned way](https://github.com/open-knowledge-format/open-knowledge-format/blob/dfef2d1572aba0f9a1b7d305f6cf02836b62cce1/SPEC.md#10-attested-computations). |
| Conformance | `aekf lint` checks grammar, references, evidence, and trust rules. | [v0.3 §11.1 Bundle conformance: each frontmatter block must parse as a YAML mapping, and reserved `index.md` and `log.md` files must agree with the index and log rules](https://github.com/open-knowledge-format/open-knowledge-format/blob/dfef2d1572aba0f9a1b7d305f6cf02836b62cce1/SPEC.md#111-bundle-conformance). |
| Versioning | Writer emits AEKF/2; readers accept AEKF/1 and AEKF/2. | [v0.3 §12 Versioning: before 1.0 a minor version may contain breaking changes, and each breaking change must be listed with a consumer fallback where one exists](https://github.com/open-knowledge-format/open-knowledge-format/blob/dfef2d1572aba0f9a1b7d305f6cf02836b62cce1/SPEC.md#12-versioning). |

In the [token comparison](performance.md#token-comparison), the OKF export of
`examples/memory-loop.aekf` measured 5,669 tokens across 21 files, while raw
AEKF measured 2,372 tokens in one file and a rendered context pack measured
2,050. That is a difference in shape and detail: the OKF bundle is a
human-readable projection with frontmatter, headings, and source footnotes,
not the full AEKF log.

## When OKF alone is the better choice

1. **Sharing curated knowledge across tools and organizations.** OKF v0.3 §1
   describes a format that a person can read with `cat` and a repository can
   ship with `git clone`; §11.1 keeps conformance to YAML frontmatter and
   reserved files. If the knowledge is not tied to this repository's working
   tree, the Markdown-and-YAML bundle is the simpler shared artifact.
2. **Attested computations.** When a dashboard or report must prove that
   revenue, margin, or another number came from a sanctioned query, OKF v0.3
   §10 gives the computation its own concept with parameters, executor
   receipts, and a deterministic attester. AEKF has no execution or
   attestation engine.
3. **A long-lived, browsable catalog.** Concepts organized into directories
   with `index.md` navigation, `log.md` history, `status` and
   `superseded_by` lifecycle, and source credibility signals fit a
   maintained library that many people and agents browse. That is OKF's
   concept tree, not AEKF's append-only per-agent journals.
4. **Adoption without a runtime.** A consumer only needs a Markdown and YAML
   reader to traverse a conformant bundle. AEKF's toolset is written in Go,
   and its CLI, library, MCP server, and catalog are separate moving parts.

## When AEKF alone is the better choice

- **Agent memory tied to a codebase.** A change to a cited file must mark the
  claims derived from it stale. Neither an OKF `stale_after` date nor a
  hand-edited `status` field catches a source edit that nobody noticed.
- **Auditable exploration history.** Per-agent journals, append-only
  corrections, merge snapshots, provenance tags, and `reverifies` relations
  preserve how a conclusion was reached and checked.
- **Retrieval over working memory.** The SQLite catalog, structural queries,
  semantic ranking, context packs, and the MCP server serve a coding agent
  during a session; raw appended lines are cheaper than a rendered OKF bundle
  in the measured example.
- **Typed working records.** Explorations, questions, actions, observations,
  hypotheses, claims, decisions, artifacts, summaries, next actions, and
  entities model the investigation itself, not only the distilled concept.

## When to use both

Use AEKF for work in progress and OKF for distribution. Keep the journal as
the source of truth, export live observations and claims when another team or
tool needs a readable bundle, and import an OKF bundle into a new journal when
AEKF should track which claims depend on which bundle files.

`aekf export okf` writes a deterministic OKF v0.3 bundle from selected live
`O` and `C` records. Stale, disputed, rejected, and superseded records are
skipped and named in the report; `-include-skipped` emits superseded records
as deprecated with `superseded_by` links. Local filesystem paths and
non-public subjects are not published. See
[Publish to OKF](guides/publish-to-okf.md).

`aekf import okf` writes a new AEKF journal from an OKF bundle. Each concept
becomes an `F` provenance artifact with a SHA-256 `@fingerprint`, and
records cite it, so editing a bundle file later marks derived records stale.
The import report names dropped metadata, source credibility fields,
computation contracts, unsupported links, skipped statuses, and repaired
identifiers. See [Import from OKF](guides/import-okf.md).

```mermaid
flowchart LR
  subgraph Working["AEKF working layer"]
    Journals[Per-agent journals] --> Merge[Merge into snapshot]
    Merge --> Export[aekf export okf]
    Import[aekf import okf] --> Journal[New AEKF journal]
    Journal --> Recheck[Recheck staleness]
  end
  subgraph Published["OKF v0.3 published layer"]
    Bundle[(OKF bundle)]
    Readers[People and other tools]
  end
  Files[Cited files and Git pins] --> Fresh[Compute freshness]
  Fresh --> Export
  Export --> Bundle
  Bundle --> Readers
  Bundle --> Import
  Bundle --> Edit[Edit bundle files]
  Edit --> Recheck
```

## Ideas AEKF adopted from OKF

OKF's trust and freshness vocabulary shaped AEKF/2, and the credit belongs to
OKF v0.3.

- **Verification actors.** OKF v0.3 §7 defines agent, `human:`, `team:`, and
  `process:` actors. AEKF uses the same actor convention in `@def|agent`
  values, checks that a `verifies` source is one declared actor, and keeps
  `team:` and `process:` out of the human tier. See
  [Trust and verification](format/trust.md).
- **Trust tiers.** OKF v0.3 §5.3 computes `unverified`,
  `machine-confirmed`, and `human-reviewed` from current verification
  events. AEKF computes the same three tiers on read from eligible
  independent `verifies` relations, and reports a stale record as
  `unverified`.
- **An absolute expiry instant.** OKF v0.3 §5.5 uses `stale_after` as an
  absolute instant rather than a relative TTL, so the decision does not
  depend on when a consumer read the file. AEKF adds the optional
  `stale_after` trailing tag in the same spirit and treats a malformed or
  repeated deadline conservatively as stale. See
  [Staleness and trust](format/staleness.md).

The [design record](adr/0001-verification-expiry-okf.md) keeps the full
mapping. For the other side of the choice, see
[Limitations](limitations.md).
