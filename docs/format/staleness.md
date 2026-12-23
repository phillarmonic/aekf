---
description: "Understand how file changes propagate through evidence and how AEKF labels records."
icon: lucide/clock
---

# Staleness and trust

Specified in `SPECIFICATION.md` sections 8.2–8.3. Computed labels come from
package `github.com/phillarmonic/aekf/aekf/stale`. The CLI is `aekf stale`
(human report or `-json`).

## Computed, not stored

Staleness is never written onto an existing AEKF line. A query may label a
record `fresh`, `stale`, or `reverified`. Those labels are not `C.status`
values.

## Changed paths (union of git and fingerprints)

Two detectors run for every subject:

- **Git.** When the subject's URI (or `Config.SubjectDirs`) is a local git
  working tree, a path is changed when it appears in
  `git diff <subject.version>..<compare>` (`compare` defaults to `HEAD`).
- **Fingerprint.** Runs unless `-pin-only` keeps the git detector alone
  inside a work tree. SHA-256 of the on-disk file is compared to the latest
  `@fingerprint` for that subject and path that **precedes** the record. A
  later fingerprint does not silently clear older rows. A missing file on
  disk is a change.

A path is changed when **either** detector fires; when the subject is not a
git working tree only the fingerprint detector can fire. The cause is
reported per path: `git`, `fingerprint`, or `both`. Git is an addition, not
a replacement — a path whose bytes still match its pin can still be stale
because the working tree moved to a new revision.

`Config.PinOnly` (CLI `-pin-only`) reproduces pure git-pin semantics for
subjects inside a git working tree: the fingerprint detector is skipped and
`git diff <subject.version>..<compare>` is the only baseline, exactly as
before the union. Subjects outside a git working tree still use fingerprints
because no git pin exists there. The human report prints the active mode:
`git+fingerprint`, `git pin only`, or `fingerprint only`.

If the pinned revision is absent from a Git checkout, `aekf stale` exits with code 1 and emits no freshness labels. Fetch the history containing the pin to use Git comparison. For an explicit fingerprint-only check, pass `-C` with a copy of the subject tree outside Git. That mode can check paths with recorded fingerprints.


Direct hits: `A` targets, `O` evidence (`loc:`, `F`/`X` fragments, inherited
bare fragments already expanded by parse), `F`/`X` identities for that
path, and records whose own expiry deadline has elapsed. Path roots
(`@def|root`) are expanded the same way as lint.

## Expiry

An `O`, `H`, `C`, or `D` record may carry the optional `stale_after`
trailing tag, an absolute UTC instant in AEKF timestamp syntax
(`YYYYMMDDTHHMMSSZ` preferred, RFC3339 UTC accepted). One evaluation samples
the clock once: `stale.Config.Now` when set, otherwise the current time.

At `now >= stale_after` the record is a direct hit and is stale with cause
`expired`; from there it propagates through `supports`, `derived_from`, and
`evidence`/`basis` citations like a changed path. A malformed or repeated
`stale_after` on a supported record has unresolved freshness and is also
treated conservatively as stale. A tag on any other record type warns and is
ignored for freshness. `stale.Report.Expired` lists the ids affected by
expiry, sorted.

Expiry participates in the union of freshness causes. A fresh `reverifies`
source clears an expired target as it clears file drift. To revise an elapsed
deadline, append a replacement record with a `supersedes` edge. Records
without `stale_after` behave exactly as before.

## Propagation

From each direct hit, mark dependents stale:

- `supports`: stale source ⇒ stale target
- `derived_from`: stale target ⇒ stale source
- `evidence` / `basis` fields that cite a stale id

`contradicts` and `supersedes` do not propagate. Walk to a fixpoint.

## `reverifies` and re-pinning

A new observation plus a new fingerprint does not clear old records by
itself. Emit:

```aekf
R|r9|o9|reverifies|o1|
```

Source = fresh check; target = earlier record. Then recompute: the target
becomes `reverified` if that was its only stale support.

A new git revision is a **new** `@subject` id and new fingerprints. Do not
edit the old `@subject` line. Records stay bound to their `subject=` pin.

## Library

```go
import (
    "time"

    "github.com/phillarmonic/aekf/aekf"
    "github.com/phillarmonic/aekf/aekf/stale"
)

doc, _, err := aekf.Parse(r)
rep, err := stale.Evaluate(doc, stale.Config{
    SubjectDirs: map[string]string{"auth": "/path/to/checkout"},
    Now: time.Date(2026, 12, 22, 23, 59, 59, 0, time.UTC), // zero means now
})
_ = rep.Expired // ids stale because their stale_after elapsed or was unresolved
_ = rep.Labels["o1"] // fresh, stale, or reverified
```

`Config.WorkDir` is the default directory for relative URIs. `file://` URIs
are used as paths. `repo://` URIs need `SubjectDirs` (they are not cloned).

## Cached freshness

Evaluating staleness parses the document, runs `git diff` per subject, and
hashes every fingerprinted cited path. The SQLite catalog caches the result
per document (`freshness` table, keyed on `document`) so a repeated query
over an unchanged tree does not re-parse the document or run `git diff`. The
cache key is a fingerprint of the configuration (`WorkDir`, `SubjectDirs`,
compare revision, pin-only mode), the document's content digest, each
subject's resolved compare revision, the on-disk digest of each
fingerprinted cited path, the UTC instant the labels were evaluated, and
the earliest future `stale_after` deadline at evaluation. On a query the
document bytes are hashed (no parse) and the key is re-validated with one
`git rev-parse` per subject and one file hash per cited path; only a
mismatch re-evaluates and refreshes the row.

A cached row is reused only while the query clock is at or after the
recorded evaluation instant and before the earliest recorded deadline. A
document without a deadline keeps hitting at later times, while a deadline
flips from fresh to stale exactly when the clock reaches it. A clock sample
before the evaluation instant also misses and re-evaluates. The row is
invalidated when any input changes: editing a cited file, moving `HEAD`,
re-pinning a subject, changing the document, or reaching the earliest
recorded expiry deadline. Schema version 8 clears freshness rows when an
older catalog is opened because their keys predate the recorded evaluation
instant. Ingest also drops the row when a document's digest changes.
`aekf query -no-cache` (or `index.Filter.NoCache`) bypasses the cache and
always re-evaluates, for debugging.

## Trust (errors)

- `C` with status `current` and empty `evidence` is invalid.
- Every data record in a `@snapshot` document MUST have
  `provenance=<source-log record id>` unless provenance is implicit: on a
  merged snapshot a kept record whose id is `agent.local`, with `agent`
  listed on the `@merge` line, may omit the tag — it defaults to the
  record's own id. Missing or unresolved provenance where it is required is
  an error. Outside a snapshot the tag warns.
- Compaction must emit `provenance=` (or leave it implicit per the merged-
  snapshot rule) and must not drop evidence a retained current claim still
  needs.

`aekf lint` enforces the trust errors (`evidence`, `provenance`).

Actors, the `verifies` relation, computed trust tiers (`unverified`,
`machine-confirmed`, `human-reviewed`), and how staleness forces a verified
record to `unverified` are described in
[Trust and verification](trust.md).
