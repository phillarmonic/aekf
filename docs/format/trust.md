---
description: "Declare actors, record independent verifications with verifies, and compute trust tiers."
icon: lucide/shield-check
---

# Trust and verification

Trust tiers are advisory and computed at read time from the log's declarations.
A tier carries no authentication guarantee and grants no access rights. The
trust model is specified in `SPECIFICATION.md` sections 8.3 and 5. Freshness is
separate: see [Staleness and trust](staleness.md).

## Actors

An actor is an identity declared with `@def|agent|id|value`. The declaration
remains a valid legacy agent declaration even when its value is unsuitable as a
verifier.

| Value | Actor kind | Eligible tier |
| --- | --- | --- |
| no reserved prefix | `agent` | `machine-confirmed` |
| `human:<identity>` | `human` | `human-reviewed` |
| `team:<identity>` | `team` | `machine-confirmed` |
| `process:<identity>` | `process` | `machine-confirmed` |

A writer using `human:`, `team:`, or `process:` supplies a nonempty identity
after the colon. An empty identity such as `human:` is still accepted as a
legacy declaration, produces no directive diagnostic, and is unusable as a
verification source. A `team:` or `process:` actor never reaches
`human-reviewed`, even if its identity text contains `human:`.

```aekf
@def|agent|g1|agent/writer
@def|agent|g2|human:maya
@def|agent|g3|process:nightly
@def|agent|g4|team:release
```

## The verifies relation

An `R` record of type `verifies` records an independent check of one `O`,
`H`, `C`, or `D` record:

```aekf
R|r1|g2|verifies|c1||at=20261222T110000Z
```

- **Source.** Exactly one bare declared actor id from `@def|agent`. A
  namespaced source, comma list, fragment, or undeclared actor is an error.
- **Target.** One whole existing `O`, `H`, `C`, or `D` record id, with no
  comma or fragment. Inside a `@journal` an unresolved cross-agent target
  waits for merge as an `info` cross-agent reference; a bare target still
  breaks the journal rules.
- **Time.** Exactly one valid trailing `at` timestamp, written bare or as
  `at=`. A missing, repeated, or malformed timestamp is an error.
- **Journal source exemption.** A journal normally rejects bare record
  references. The only exception is the `source` field of a `verifies`
  edge naming a declared actor id; row ids, targets, and every other reference
  keep the journal bare-id error.

Unresolved or malformed checks have no effect on trust. Lint reports invalid
verification events as errors (`verification` or `timestamp`).

## Computed tiers

Use the target id's namespace to resolve its author: `g1.c1` is authored by
`g1`. For a bare target such as `c1`, use the referenced exploration's
`E.agent` when available. An author that is not a declared actor is unknown,
so independence cannot be established and the check gives no tier.

Compare the author and verifier by actor id or exact declared identity value.
An alias with the same declared value cannot turn a self-check into independent
review. A self-check may be recorded for history, but gives no tier and lint
warns with code `verification`.

A verification is eligible when:

- its timestamp is at or after the target's trailing `at` creation time; when
  the target has no `at`, that comparison is skipped;
- it is not a future check relative to the evaluation clock (`now`);
- it is not a check of a superseded record being applied to its replacement;
- the target is not stale.

| Eligible checks | Tier |
| --- | --- |
| none | `unverified` |
| one or more from an agent, team, or process | `machine-confirmed` |
| at least one from a human | `human-reviewed` |

The highest eligible check wins. Verification adds a tier, never freshness: a
verified claim that becomes stale is reported as `unverified`, and a
`verifies` edge does not clear staleness. Freshness transitions stay with the
existing `reverifies` mechanism. The [expiry](staleness.md) and evidence rules
decide whether a record is stale.

## Library

```go
import (
    "time"

    "github.com/phillarmonic/aekf/aekf"
)

tiers := aekf.TrustTiers(doc, staleIDs, now)
// tiers maps each O/H/C/D record id to TrustUnverified,
// TrustMachineConfirmed, or TrustHumanReviewed.
```

`TrustTiers` is pure: it takes the document, a `map[string]bool` of stale record
ids, and the evaluation instant `now`. A zero `now` skips the future-check
comparison. The `aekf` package never imports `aekf/stale`; callers pass the
stale ids from `stale.Report.Labels` (labels equal to `stale`).

## Validation

- Valid `verifies` rows no longer warn as an uncontrolled relation type.
- Missing or repeated `at` is an error with code `timestamp`; a malformed `at`
  is the existing timestamp error.
- Undeclared, namespaced, list, or empty-identity sources and missing, malformed,
  or non-factual targets are errors with code `verification`.
- A self-check warns with code `verification`.
- Merge and snapshot keep `verifies` edges whose target is retained, along
  with the actor `@def` they need; render does the same for a context pack.

## Surfaces

- CLI: `aekf verify JOURNAL RECORD -as human:NAME [-at STAMP]` appends the
  actor definition and verification line; `aekf query -min-trust TIER` filters
  hits by computed tier. See [CLI](../cli.md).
- MCP: `memory_query` accepts `min_trust` and includes `trust` on factual hits;
  `memory_stale` reports `trust` and `causes` including `expired`; and
  `memory_append` refuses `human:` verifications unless `aekf-mcp` starts with
  `-allow-human-verification`. See [MCP server](../mcp.md).
