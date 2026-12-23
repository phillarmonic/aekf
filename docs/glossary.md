---
description: "Definitions for AEKF record types, directives, and freshness terms."
icon: lucide/book-open
---

# Glossary

## AEKF

Agent Exploration Knowledge Format, an append-only line-oriented format for agent exploration. The current version is AEKF/2, read-compatible with AEKF/1; the Go module and CLI are both named `aekf`.

## Exploration record

An `E` record that opens an agent exploration with its agent, start time, status, and goal.

## Question record

A `Q` record that states an open question inside an exploration and is later answered or discarded.

## Action

An `A` record that logs a tool or source action (verb, source, target, and status) performed during an exploration.

## Observation

An `O` record that states a directly observed fact backed by an evidence reference and no reasoning step.

## Hypothesis

An `H` record that states a candidate explanation backed by evidence and carries a confidence and a status.

## Claim

A `C` record that asserts a current conclusion backed by evidence, with a confidence and a status, where a `current` claim requires non-empty evidence.

## Decision record

A `D` record that records a decision, its basis, and its status such as `proposed`, `accepted`, or `implemented`.

## Relation

An `R` record that links a source record to a target record with a relation type such as `supports`, `supersedes`, `reverifies`, or `verifies`.

## Actor

An identity declared with `@def|agent|id|value` that can author a record or record a verification. Its value classifies it as an agent, human, team, or process.

## Actor kind

The classification of a declared actor value: `human:`, `team:`, and `process:` prefixes identify a person, team, or automated process with a nonempty identity after the colon; any other value identifies an agent.

## Verification

An `R` record of type `verifies` recording that one bare declared actor checked one whole `O`, `H`, `C`, or `D` record at a required `at` timestamp. It contributes a trust tier and never changes freshness.

## Self-check

A verification whose actor is the target record's own author by actor id or exact declared identity value. It is recorded for history, gives no trust tier, and produces a lint warning `verification`.

## Trust tier

The advisory, read-time classification of a factual record from its eligible verifications: `unverified`, `machine-confirmed`, or `human-reviewed`. A stale record is reported as `unverified`.

## Unverified

The trust tier of a factual record with no eligible independent verification, or whose computed freshness is stale.

## Machine-confirmed

The trust tier reached by at least one eligible verification from an agent, team, or process actor and none from a human.

## Human-reviewed

The trust tier reached by at least one eligible verification from a human actor.

## Artifact record

An `F` record that points to large external content by hash, media type, and blob location instead of storing it in the log.

## Summary record

An `S` record that condenses an exploration under a scope such as `current`, `final`, `handoff`, or `checkpoint`.

## Next action

An `N` record that records follow-up work, its basis, and its status of `open`, `done`, or `cancelled`.

## Entity

An `X` record that gives a path, symbol, service, or work-graph item (plan, wave, task) a stable identity through its name and canonical key.

## Directive

A line beginning with `@` that declares document structure or metadata, such as `@aekf`, `@def`, `@subject`, `@journal`, or `@snapshot`.

## Subject directive

A `@subject` directive (or `subject=` tag) that pins the exact version and URI of an artifact an exploration describes.

## File fingerprint

A `@fingerprint` (or batch `@fingerprints`) directive recording the SHA-256 digest of a cited file at exploration time for drift detection.

## Journal

A single agent's append-only AEKF stream, declared with an `@journal` directive and using namespaced `agent.local` record ids.

## Journal merge

The deterministic operation that reads one or more journals and writes a new document with sorted records and unioned directives, leaving its inputs untouched.

## Compacted snapshot

A compacted new document marked with an `@snapshot` directive that retains selected records and drops superseded ones.

## Retired record

An id listed in `@retired` inside a snapshot whose body was compacted away while retained references still resolve to it.

## Provenance

The `provenance=` tag on a snapshot record naming the source-log record id it came from, or the record's own id under implicit merged-snapshot provenance.

## Evidence

The `evidence` (or `basis`) field that cites record ids or scheme-qualified references supporting a record instead of copying their content.

## Confidence

A decimal from `0` to `1` (or empty for an asserted fact) expressing certainty on `H`, `C`, and `R` records, distinct from impact severity and no substitute for evidence.

## Terse action

A compact action record starting with `¤` that expands to a full `A` record by inheriting the nearest preceding exploration, the default source, and status `done`, with an optional fourth field overriding the status.

## Path root

A `@def|root` declaration that abbreviates a shared directory prefix so `loc:<root>/...` references expand to the full path.

## Context pack

A new lean AEKF document produced by `aekf render` (or `memory_render`) with current claims first, superseded records omitted, and ids preserved.

## Expiry deadline

The optional `stale_after` trailing tag on an `O`, `H`, `C`, or `D` record, an absolute UTC instant at or after which the record is stale with cause `expired` and propagates staleness like a changed path. A malformed or repeated deadline leaves freshness unresolved and is treated as stale.

## Fresh

A computed freshness label for a record whose cited paths still match the subject pin and fingerprints, so no changed path or propagation makes it stale.

## Stale

A computed freshness label for a record that cites a changed path directly or depends on a stale source through `supports`, derived-from relations, or cited `evidence` and `basis` fields.

## Reverified

A computed freshness label for an earlier record cleared by a valid `reverifies` relation whose source is fresh, unless another stale support remains.

## Propagation

The process of marking records stale along `supports`, derived-from, and `evidence` or `basis` citations from direct hits until a fixpoint, without propagating through `contradicts` or `supersedes`.

## Poisoning guard

The MCP-boundary default in `memory_query` and `memory_render` that drops claims that are disputed, rejected, superseded, stale, or missing evidence unless unsafe records are explicitly included.

## OKF

Open Knowledge Format (OKF), a portable format for knowledge as a directory of Markdown files with YAML frontmatter. AEKF reads and writes OKF version 0.3 through `aekf/okf`.

## OKF bundle

A self-contained directory tree of OKF concept documents, assets, reserved index files, and log files. A bundle-root `index.md` may declare `okf_version`, `title`, `description`, and `license`.

## OKF concept

A Markdown document inside an OKF bundle whose frontmatter has a non-empty `type`. Reserved `index.md` and `log.md` files are not concepts, and a Markdown file without a `type` is skipped.

## OKF path field

A frontmatter field that holds a path or URI, such as `resource`, `sources[].resource`, `computation`, `executor.resource`, `attester.resource`, or `superseded_by`. A value starting with `/` resolves from the bundle root, a relative value resolves from the document's directory, and a path that leaves the root is never read.

## OKF export

The deterministic projection of selected live AEKF observations and claims into an OKF v0.3 bundle by `aekf export okf` or `okf.Export`. An `O` becomes an `Observation` concept and a `C` becomes a `Claim` concept; evidence paths resolve through a declared `@subject` repository URI and version to public repository URLs, while local filesystem paths are never published.

## Skipped record

An observation or claim omitted from an OKF export by default because it is stale, disputed, rejected, or superseded. The export report names each skipped id and reason. `-include-skipped` includes superseded records as deprecated with `superseded_by`, disputed and rejected claims as draft, and stale records with their freshness signal.

## OKF import

The projection of an OKF v0.3 bundle into a new single-agent AEKF journal by `aekf import okf` or `okf.Import`. Each concept becomes an `X` entity and an `F` provenance artifact with its SHA-256 and `@fingerprint`; paragraphs with source footnotes become claims, descriptions and unattributed paragraphs become observations, and all imported text is escaped data.

## Provenance artifact

An `F` record created for an imported OKF concept. It carries the bundle file path, media type, label, and SHA-256 digest, and records cite it so a later edit to that bundle file marks them stale.

## Import report

The deterministic list of items an OKF import dropped or repaired, including bundle metadata, source credibility fields, computation contracts, unsupported links, skipped statuses, self or prior verifications, malformed deadlines, and identity hints that could not be restored.

## Restored record

An exported AEKF observation or claim reconstructed exactly during OKF import from its `x-aekf-id`, `x-aekf-confidence`, status, verification, and expiry fields, with export-rendered evidence and relation blocks stripped from its text.
