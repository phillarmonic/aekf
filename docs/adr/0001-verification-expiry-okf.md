---
description: "Design for expiring claims, recording independent verification, and exchanging live knowledge with Open Knowledge Format."
---

# ADR 0001 · Verification, expiry and OKF interchange

**Status** · Accepted design

AEKF records the evidence and reasoning behind a claim. A cited file can change, and a claim can also need review on a known date even when its evidence stays byte-for-byte identical. Open Knowledge Format (OKF) gives readers a portable Markdown view of that knowledge. The exchange carries what fits in both formats and reports what it leaves behind.

## Expiry

Add the optional `stale_after` trailing tag to `O`, `H`, `C`, and `D`. The value is an absolute UTC instant using the existing AEKF timestamp syntax. Writers emit one tag, in compact UTC form. A reader evaluates against one UTC clock sample per evaluation. At `now >= stale_after`, the record is stale and propagates through the existing evidence, basis, `supports`, and `derived_from` paths.

Expiry participates in the union of freshness causes. A fresh `reverifies` source can clear file drift as before. An elapsed deadline remains a direct cause while that record is live. To revise an elapsed deadline, append a replacement and a `supersedes` edge. A cache entry with a future relevant deadline is usable only before the earliest such deadline. Records without a deadline use the existing freshness behavior.

A valid expiry line and three invalid expiry declarations follow. The final example uses a tag on a record type outside the four supported types.

```aekf
C|g1.c1|g1.e1|g1.o1|Go 1.27 is supported|1|current|20261222T100000Z|stale_after=20261223T000000Z
C|g1.c2|g1.e1|g1.o1|Go 1.27 is supported|1|current|stale_after=tomorrow
C|g1.c3|g1.e1|g1.o1|Go 1.27 is supported|1|current|stale_after=20261223T000000Z|stale_after=20261224T000000Z
N|g1.n1|g1.e1|g1.c1|Update the support matrix|open|stale_after=20261223T000000Z
```

With unchanged evidence, `g1.c1` is fresh at `20261222T235959Z` and stale at `20261223T000000Z`. The timestamp on the record is its creation time. The deadline is a separate trailing field. Warn on malformed, repeated, or misplaced expiry declarations to preserve previously lint-valid documents. A supported record with a malformed or repeated expiry has unresolved freshness and must be treated conservatively as stale. Ignore a misplaced tag for freshness.

## Verification

An actor is an identity declared with `@def|agent`. A value beginning with `human:`, `team:`, or `process:` identifies a person, team, or automated process respectively. Other values identify agents. A writer using a reserved prefix supplies a nonempty identity after the colon. The declaration remains a valid legacy agent declaration even when the value is unsuitable as a verifier.

An `R` of type `verifies` records a check of one `O`, `H`, `C`, or `D`. Its source is one bare declared actor ID and its target is one whole record ID. It requires exactly one valid trailing `at` timestamp, written bare or as `at=`. The journal exemption applies only to the source of a `verifies` edge. The row ID, target, and all other record references still follow journal rules. Unresolved or malformed checks have no effect on trust.

Use the target ID's namespace to resolve its author. For a bare target, use the referenced exploration's `E.agent` when available. Compare the resolved author and verifier by actor ID or exact declared identity value, so an alias cannot turn a self-check into independent review. A self-check can be recorded for history, but gives no tier. A check with an unknown author also gives no tier because independence cannot be established.

A verification at or after the target's `at` is current. If the target has no `at`, comparison against a creation time is skipped. Future checks, checks of a superseded record when evaluating its replacement, and checks before the target's creation do not contribute. The tier for a particular record follows the highest eligible check.

| Eligible checks | Computed tier |
| --- | --- |
| None | `unverified` |
| One or more from agents, teams, or processes | `machine-confirmed` |
| At least one from a human | `human-reviewed` |

```aekf
@def|agent|g1|agent/writer
@def|agent|g2|human:maya
@def|agent|g3|process:nightly
@def|agent|g4|team:release
@journal|g1
R|g1.r1|g3|verifies|g1.c1||20261222T103000Z
R|g1.r2|g2|verifies|g1.c1||at=20261222T110000Z
R|g1.r3|g1|verifies|g1.c1||20261222T111000Z
R|g1.r4|g2|verifies|g1.c1||20261223T010000Z
```

Given the claim above and unchanged evidence, the result at 10:30 UTC on December 22 is fresh and machine-confirmed. At 11:00 it is fresh and human-reviewed. The self-check at 11:10 leaves it human-reviewed. With only the self-check, the claim would be unverified. At 01:00 UTC on December 23, the claim is stale and reported as unverified. The new review records who checked the claim. Freshness still comes from the evidence and deadline.

The following lines are invalid as verification events. They cover an empty actor identity, an undeclared source, a missing timestamp, an invalid timestamp, and a bare journal target.

```aekf
@def|agent|g5|human:
R|g1.r5|g5|verifies|g1.c1||20261222T110000Z
R|g1.r6|g9|verifies|g1.c1||20261222T110000Z
R|g1.r7|g2|verifies|g1.c1|
R|g1.r8|g2|verifies|g1.c1||at=tomorrow
R|g1.r9|g2|verifies|c1||20261222T110000Z
```

Tiers are advisory and computed at read time. Authorship and review derive from the log's declarations. A trust tier carries no authentication guarantee or access rights. Verification leaves freshness transitions to the existing re-verification mechanism.

## Compatibility with the previous reader

Linter output from commit `76445da`, using standalone and journal samples:

| Sample | Observed severity and code |
| --- | --- |
| `stale_after` on each of `O`, `H`, `C`, and `D` | One warning `tag` per row. |
| Malformed expiry, repeated expiry, or expiry on `N` | Warning `tag` for each occurrence, including both repeated tags. |
| Agent, human, team, process, and empty human identity declarations | No diagnostic on the declaration. |
| Standalone `verifies`, including a self-check or a check with no time | Warning `relation-type` on each row. |
| Standalone `verifies` with undeclared source | Warnings `relation-type` and `ref`. |
| Standalone `verifies` with malformed `at=` | Error `timestamp` and warning `relation-type`. |
| Journal `verifies` with declared bare actor and namespaced target | Error `journal` on the source and warning `relation-type`. |
| Journal `verifies` with a bare target that matches no record | Errors `journal` on both endpoints, warnings `relation-type` and `ref`. |

Existing readers can continue consuming expiry-tagged records with warnings. Whether a file containing new verification rows can pass old validation depends on the journal context. Existing valid AEKF/2 documents remain readable by the new reader. Authoring follows the new validation rules whenever it emits the new semantics.

## OKF v0.3 interchange

Use one concept per selected claim or observation. Write a deterministic, sorted root index and generate concept paths from stable record identifiers. Import reads concept paths in lexical order, allocates stable actor and record IDs from that order, and emits one journal. Import treats bundle content as data and uses no model. Resolve in-bundle links relative to the concept or from the bundle root, according to the form of the reference. Keep external URLs as references and leave external filesystem paths unread. Skip reserved indexes and logs as concepts. Report malformed deadlines instead of importing them as fresh. New output paths are exclusive.

### Concept frontmatter

| OKF key | AEKF to OKF | OKF to AEKF |
| --- | --- | --- |
| `type` | `Claim` or `Observation` from the row type | `Observation` maps to `O`. Other types map to `C` and keep the original label in the import report when it differs from `Claim`. |
| `title` | First nonempty line of record text | Use as display text when body and description are absent. A distinct title is otherwise dropped and reported. |
| `description` | One-line record text when available | Import as an `O` observation. Restored exported concepts keep their body text and do not add a separate description row. |
| `resource` | Omit; evidence citations are projected through `sources[]`. | Retain an HTTP(S) or `repo://` URI as external evidence. Other values are reported and dropped, losing the concept's canonical URI role. |
| `tags` | `topic` values | Repeat `topic=` for each nonempty string. A scalar is one tag. |
| `sources[].resource` | Publishable external citations and links to exported evidence concepts | Preserve resolvable concept citations as provenance artifact references. Keep HTTP(S) and `repo://` URIs as external evidence. Asset citations become `loc:` paths. Report and drop external filesystem paths, escapes, and unresolvable paths. |
| `sources[].id` | Stable source keys for footnotes | Join body footnotes to sources. Drop the OKF-local key after resolving it. |
| `sources[].title` | Evidence label when available | Report and drop; provenance artifacts are labelled by the concept title. |
| `sources[].author`, `sources[].usage_count`, `sources[].last_modified` | Omit | Report and drop source credibility metadata. |
| `usage_window.from`, `usage_window.to`, `sources[].usage_window.from`, `sources[].usage_window.to` | Omit | Report and drop usage windows with usage counts. |
| `generated.by`, `generated.at` | Export resolved actor and record `at` when available | Use `at` on the imported factual record. The single import journal owns its record namespace, so report original authorship separately. Use the original identity to exclude self-checks before emitting verification edges. |
| `verified[].by`, `verified[].at` | Export eligible independent checks and their times | Accept a mapping or a list. Declare actors and append checks that are current for the original concept. Drop and report incomplete, self, prior, and future checks. |
| `status` | `stable` for selected live and stale rows; `deprecated` for superseded rows; `draft` for disputed, rejected, and unknown statuses | Import default, `stable`, and `deprecated` concepts. Deprecated claims become `superseded`; `draft` and unknown values are reported and skipped. |
| `superseded_by` | Emit a relative link for deprecated rows when the replacement is exported. | Map a resolvable replacement between imported concepts to a native `supersedes` relation. Report and drop missing, external, escaping, or unimported hints. |
| `stale_after` | Record deadline, written as an RFC 3339 UTC date-time | Normalize a valid timestamp to AEKF UTC form. A date alone means midnight UTC. An absent, null, or empty value adds no tag. |
| `runtime`, `parameters[].name`, `parameters[].type`, `parameters[].required`, `computation`, `executor.resource`, `executor.receipt`, `attester.resource` | Omit | Report and drop computation contracts. Do not execute anything in the bundle or record a computation as attested. |
| `x-aekf-id` | Original record ID | Restore the journal-local record ID when its agent namespace matches and it does not collide; a single shared namespace is inferred when `-agent` is empty. Report invalid, foreign, or colliding hints and allocate a new ID. |
| `x-aekf-confidence` | Record confidence when present | Restore claim confidence when it is a number in `[0,1]`. Report and drop invalid values. Observations carry no confidence. |
| `x-aekf-relations` | Typed incoming and outgoing relation metadata between exported concepts | Report and drop. Markdown links still import as untyped `references` edges. |
| `x-aekf-freshness` | Computed freshness at export, for cases such as file drift with no deadline | Display metadata only. Report and ignore; recompute freshness in AEKF from imported evidence and deadlines. |
| Other extension keys, including nested keys | Omit | Accept and report the top-level key, dropping the whole value from the projection. Input files are never edited. |

The Markdown body carries record text. Render typed links as Markdown links with their relation named in prose. On import, preserve text as escaped AEKF text, count a description as an `O` observation, split body paragraphs on blank lines, turn paragraphs with resolved source footnotes into `C` claims and unattributed paragraphs into `O` observations, and resolve in-bundle concept links to `references` edges. Markdown structure and relation typing do not round-trip. Each imported concept creates a provenance `F` artifact cited by its derived records, and resolved sources add citations. That citation establishes where the imported text came from. An attestation requires work beyond the import.

### Bundle metadata

| Root index key | Export | Import |
| --- | --- | --- |
| `okf_version` | Emit `"0.3"`. | Select the reader conventions. An unknown version uses best-effort parsing and is reported. |
| `title`, `description` | Derive the index heading and scope text from the input. | Keep in the report. Neither becomes a factual row. |
| `license` | Emit only if supplied as bundle metadata. | Report the declared license. No journal field carries it. |
| Extension keys | Omit. | Accept and drop. |

Subdirectory indexes and `log.md` files carry no journal state. Report dropped metadata and unsupported references in stable path and field order. The [OKF v0.3 specification](https://github.com/open-knowledge-format/open-knowledge-format/blob/main/SPEC.md) defines the bundle, frontmatter, and path rules.

### AEKF record projection

| Record | Export disposition | Import result |
| --- | --- | --- |
| `E` exploration | Drop exploration history. | Make one import exploration. |
| `Q` question | Drop. | No questions inferred. |
| `A` action | Drop action history. Terse actions have the same disposition. | Make a read action for each imported observation. |
| `O` observation | Export selected rows as `Observation` concepts. | An `Observation` concept, or a restored exported `O`, becomes an observation. |
| `H` hypothesis | Drop standalone hypotheses. | No hypotheses inferred. |
| `C` claim | Export selected `C` rows as `Claim` concepts; suppressed lifecycle rows are included only with `-include-skipped`. | Other live concept types become claims with evidence; deprecated claims use `superseded` status. |
| `D` decision | Drop standalone decisions. | No decisions inferred. |
| `R` relation | Project eligible `verifies` edges to `verified`. Render supported relation edges between exported concepts as prose links and `x-aekf-relations`. Drop unsupported edges, confidence, and `verifies` row history. | Create `verifies` rows and `references` edges from Markdown links; a resolvable `superseded_by` adds `supersedes`. |
| `F` artifact | Project publishable citation URI and label into source metadata. Drop file bytes, digest, and media type. | Create one provenance artifact per imported concept with SHA-256, media type, label, and location; derived records cite it. |
| `S` summary | Drop. | No summaries inferred. |
| `N` next action | Drop. | No follow-up work inferred. |
| `X` entity | Project a public canonical-key URI and name when an entity is cited as evidence. Drop standalone entity identity and work references. | Create one entity per imported concept; no standalone entity records are inferred. |
| Custom record types | Drop. | No custom rows inferred. |

Custom schemas, subject pins, fingerprints, snapshot provenance, and per-agent journal history stay in the AEKF source. On export, never expose a local filesystem path by treating it as a public URI. On import, an OKF source citation alone never establishes a repository fingerprint. Keep the original format when its history or full metadata must survive.

## Alternatives and consequences

A new record type or AEKF version would require existing readers to handle a new grammar. A relative TTL would depend on when the reader first saw the record. A stored review tier would outlive the facts used to compute it. Use existing records and optional metadata so the log remains append-only and computed results can change without rewriting lines.

The stale engine needs a clock input and a deadline-aware cache. Journal validation needs a narrow reference exception. The bridge belongs in a dedicated package with CLI entry points. It exchanges a projection of live knowledge and leaves repository history and the original bundle available for lossless archival.
