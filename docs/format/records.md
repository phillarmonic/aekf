---
description: "Look up AEKF record fields, statuses, and optional trailing metadata."
icon: lucide/layers
---

# Records

Records connect as explorations gather evidence into claims and decisions:

```mermaid
flowchart LR
  E[E exploration] --> Q[Q questions]
  E --> A[A actions]
  A --> O[O observations]
  O --> H[H hypotheses]
  O --> C[C claims]
  H --> C
  C --> D[D decisions]
  C --> N[N next actions]
  C --> S[S summaries]
  O --> R[R relations]
```

Canonical AEKF/1 schemas (id is always the first data field). The optional
trailing `at` timestamp is not part of the required set.

| Type | Schema | Status / notes |
| --- | --- | --- |
| `E` | `id\|agent\|started_at\|status\|goal` | `open`, `done`, `blocked`, `failed`, `cancelled` |
| `Q` | `id\|exploration\|text\|status` | `open`, `answered`, `discarded` |
| `A` | `id\|exploration\|verb\|source\|target\|status` | `open`, `done`. Recommended verbs: `search`, `inspect`, `read`, `query`, `execute`, `compare`, `test`, `measure`, `fetch`, `write` |
| `O` | `id\|exploration\|action\|evidence\|text` | Observed facts; cite evidence |
| `H` | `id\|exploration\|evidence\|text\|confidence\|status` | `open`, `supported`, `rejected`, `superseded` |
| `C` | `id\|exploration\|evidence\|text\|confidence\|status` | `current`, `disputed`, `rejected`, `superseded`. Status `current` requires non-empty evidence (trust error) |
| `D` | `id\|exploration\|basis\|text\|status` | `proposed`, `accepted`, `implemented`, `rejected`, `superseded` |
| `R` | `id\|source\|type\|target\|confidence` | Types: `supports`, `contradicts`, `causes`, `depends_on`, `derived_from`, `implements`, `tested_by`, `supersedes`, `references`, `part_of`, `answers`, `reverifies`, `verifies` |
| `F` | `id\|hash\|media_type\|location\|label` | External blob; large content stays out of the log |
| `S` | `id\|exploration\|scope\|text` | Scope: `current`, `final`, `handoff`, `checkpoint` |
| `N` | `id\|exploration\|basis\|text\|status` | `open`, `done`, `cancelled` |
| `X` | `id\|type\|name\|canonical_key` | Stable identity. For symbols, set `canonical_key` to a `sym:` ref |

An `R` record of type `verifies` records an independent check of an `O`, `H`,
`C`, or `D` record. Its source is one bare declared actor id, its target is
one whole factual record id, and it requires exactly one valid trailing `at`
timestamp. See [Trust and verification](trust.md).

`X.type` is free (for example `file`, `struct`, `function`). Action verbs are
advisory in the linter, not hard-enforced.

Minimal document:

```aekf
@aekf|1
@def|agent|g1|researcher
@def|source|src1|repository

E|e1|g1|20260715T102200Z|open|Find why session refresh fails
Q|q1|e1|Why does token refresh fail intermittently?|open
A|a1|e1|inspect|src1|auth/session.go|done|20260715T102201Z
F|f1|sha256:91ab4f|text/plain|blob://91ab4f|session.go
O|o1|e1|a1|f1#L88-L121|Token persistence occurs after rotation|20260715T102204Z
H|h1|e1|o1|A crash between rotation and persistence loses the token|0.72|open
C|c1|e1|o1,o3|Refresh token rotation is not atomic|0.94|current
R|r1|o1|supports|c1|0.98
D|d1|e1|c1|Persist and rotate the token inside one transaction|accepted
N|n1|e1|c1|Add a concurrent refresh integration test|open
S|s1|e1|final|Refresh failures are caused by non-atomic token rotation
```

## Optional trailing fields

After required fields, zero or more of:

- a bare ISO-8601 UTC timestamp (shorthand for `at`)
- `key=value` tags

| Tag | Meaning |
| --- | --- |
| `at` | Timestamp. On `E`, this is ended-at and should not precede `started_at`. A `verifies` relation requires exactly one valid `at` (bare or `at=`) |
| `topic` | Grouping label. May repeat, so a record can belong to several topics. Warns if outside a declared topic vocabulary |
| `sev` | Impact on `O`, `H`, `C`: `info`, `warn`, `low`, `medium`, `high`, `critical`. Distinct from confidence |
| `prio` | Urgency on `D` or `N`: positive integer, `1` most urgent |
| `rationale` | Free-text reasoning on a `D` (also allowed on `H` and `C`). Must be non-empty |
| `tokens` | Production cost of the record, in tokens: a non-negative integer. Allowed on any record type |
| `subject` | Declared `@subject` id |
| `answer` | On `Q`, a reference to the answering record |
| `provenance` | On snapshot data records: source-log record id. Required in `@snapshot` documents (error if missing). Warning if used outside a snapshot |
| `stale_after` | On `O`, `H`, `C`, `D`: absolute UTC deadline (`YYYYMMDDTHHMMSSZ` or RFC3339 UTC). At `now >= stale_after` the record is stale with cause `expired`. Malformed, repeated, or misplaced values warn; malformed or repeated deadlines leave freshness unresolved and are treated as stale |

Unknown keys warn (forward compatible). Tags are advisory except
`provenance` on snapshot records, which is a trust requirement. See
[Staleness and trust](staleness.md) and [Trust and verification](trust.md).

A decision can carry its reasoning and its production cost alongside two
topics, so cost accounting and multi-topic grouping need no extra records:

```aekf
D|d1|e1|c1|Persist and rotate the token in one transaction|accepted|topic=session|topic=persistence|rationale=Rotation and persistence must share one transaction to stay atomic|tokens=120
```

An observation can carry an expiry deadline beside its evidence reference:

```aekf
O|o1|e1|a1|loc:auth/session.go#L88|Token persistence occurs after rotation|stale_after=20261223T000000Z
```

## Confidence

On `H`, `C`, and `R`: a decimal in `[0, 1]`, or empty. Empty means asserted
without a probability. Prefer empty over inventing `1.0` for a structural
fact.

```text
0.00–0.39  weak
0.40–0.69  plausible
0.70–0.89  strong
0.90–1.00  highly supported
```

## Risk register (convention)

No extra record type. Extractable with `aekf risks`:

- Risks: `H` records (impact via `sev`, certainty via `confidence`)
- Follow-ups: `N` records (`prio`)
- Open concerns: `Q` with status `open`

Storage mapping and context-rendering advice remain in `SPECIFICATION.md`
sections 13–14. The SQLite catalog and `aekf embed` are documented in
[SQLite index](../sqlite-index.md) and [Embeddings](../embeddings.md).
