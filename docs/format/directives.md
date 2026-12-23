---
description: "Declare agents, schemas, journal metadata, subjects, and fingerprints."
icon: lucide/at-sign
---

# Directives

The first non-comment line of a valid document is the format version:

```aekf
@aekf|2
```

AEKF/2 is a superset of AEKF/1. A reader accepts `@aekf|1` and `@aekf|2`; a
writer emits `@aekf|2`. AEKF/2 adds work-graph `X` entities (a plan, wave, or
task), the production-cost `tokens=` tag, the live-knowledge selection built on
the `supersedes` relation, the self-contained `@retired` snapshot, and the
`low`/`medium` severity spellings. Every AEKF/1 document stays valid.

## Dictionary (`@def`)

```aekf
@def|namespace|id|value
```

Common namespaces:

| Namespace | Purpose |
| --- | --- |
| `agent` | Agent id used on `E` |
| `source` | Action source id used on `A` |
| `relation` | Optional named relation types |
| `topic` | Controlled vocabulary for `topic=` tags |
| `root` | Path-root abbreviation for `loc:` (value must be non-empty) |
| `default` with id `source` | Source id inherited by terse actions (`@def|default|source|<id>`) |

An `agent` declaration names an actor. A value beginning with `human:`,
`team:`, or `process:` identifies a person, team, or automated process
respectively (with a nonempty identity after the colon); any other value
identifies an agent. An unusable value is still a valid legacy agent
declaration. See [Trust and verification](trust.md).

Once any `@def|topic` (or batch `@def|topics`) exists, an undeclared `topic=`
value is a warning. With no topic defs, any label is accepted.

Batch topics (no descriptions):

```aekf
@def|topics|purpose,architecture,domain,concurrency
```

Path root:

```aekf
@def|root|srv|apps/server/src
```

Then `loc:srv/orchestration/Engine.ts` expands to
`loc:apps/server/src/orchestration/Engine.ts`. The root id always wins over a
literal first path segment of the same name.

## Schema (`@schema`)

```aekf
@schema|TYPE|field1|field2|field3
```

Required when the type is not canonical AEKF/1, or when field names or order
differ from the built-in schema. If any `@schema` is present, consumers must
honor declared schemas over built-in ones. The Go library does the same:
`Document.ProjectRecord` uses a declared schema when one exists.

Canonical types may omit `@schema` and use the built-in set.

## Subject (`@subject`)

```aekf
@subject|id|version|uri
```

Pins the artifact version under exploration (`version` is opaque, often a
commit; `uri` locates it). Optional but recommended when findings are version
sensitive.

Multiple `@subject` lines are allowed; ids must be unique. Attribute a record
with `subject=<id>`. With a single declared subject the tag may be omitted.
`aekf subjects` counts records per declared subject and unattributed rows.

## File fingerprint (`@fingerprint`)

```aekf
@fingerprint|subject_id|path|sha256
```

Pins the content of a cited file at exploration time. `subject_id` must be a
`@subject` declared **earlier** in the document. `path` is the POSIX relative
path as cited. `sha256` is 64 lowercase hex characters, optionally prefixed
with `sha256:`.

Append a line when the agent first cites the file. Never edit an earlier
fingerprint. A later line with the same subject and path but a new digest is
a new observation (the last matching line is current). An identical triple is
a warning (redundant).

A cited filesystem path should have a fingerprint for the record's subject.
Missing fingerprint: warning in a single-writer document, error in a journal.

Staleness that compares fingerprints to git and on-disk bytes is specified
in [Staleness and trust](staleness.md) and implemented by package `aekf/stale`.
`aekf lint` stores `@fingerprint` on the document and checks argument count,
earlier `@subject`, path shape (no `..` segments), SHA-256 hex digest, and
redundant identical triples (warning). A cited filesystem path without a
fingerprint for the record's subject is a warning in a single-writer
document and an error in a journal.

## Batch fingerprint (`@fingerprints`)

```aekf
@fingerprints|subject_id|path=sha256,path=sha256,...
```

Records several fingerprints for one subject on a single directive line.
`subject_id` follows the single-form rules (a declared `@subject` earlier in
the document); the third argument is a comma-separated list of `path=sha256`
entries where `path` and `sha256` mean exactly what they mean on
`@fingerprint`.

```aekf
@fingerprints|caphsule|auth/session.go=sha256:91ab4f...,auth/token.go=sha256:aaaa00...
```

Consumers treat each entry as its own `@fingerprint|subject_id|path|sha256`
line at the same line number, so placement, precedence, last-matching-wins,
and coverage rules are identical to the single form. An entry that repeats an
earlier `(subject, path, sha256)` triple is the same redundant warning; two
entries for the same path are later observations (last entry wins for
"current").

Validation: exactly three arguments; every entry matches `path=sha256` with a
non-empty path (no `..` segments) and a SHA-256 digest (`[0-9a-f]{64}` or
`sha256:[0-9a-f]{64}`) — an entry without `=`, or with an empty path or
digest, errors the whole line. Each entry counts toward cited-path coverage
exactly as a single `@fingerprint` (missing coverage: warning in a
single-writer document, error in a journal).

## Journal (`@journal`)

```aekf
@journal|agent_id
```

This file is that agent's journal. `agent_id` must be a declared agent.
Record ids are `agent_id.local`. `E.agent` must match. At most one per
document. Omit on standalone explorations and on merge outputs. Only the
`source` field of a `verifies` relation may cite a bare declared actor id in a
journal; every other bare reference is an error.

## Merge (`@merge`)

```aekf
@merge|created_at|agent_id,agent_id,...
```

This file is a merge of journals (new document). Agent list is sorted and
duplicate-free. Must not include `@journal`. See
[Journals and merge](journals.md).

## Snapshot (`@snapshot`)

```aekf
@snapshot|source_id|created_at|through
```

Marks a compacted document. `created_at` should be ISO-8601 UTC. Compaction
rules live in `SPECIFICATION.md` section 8.1; the linter checks argument
count and timestamp shape. Package `aekf/journal` emits snapshots
(`journal.Snapshot` and `Merge` with `Compact`). CLI: `aekf merge -o`
(snapshot by default; `-full` skips compaction).

Every retained data record in a snapshot carries `provenance=<source record
id>`, except **implicit provenance** on merged snapshots: a kept record whose
namespaced id is `agent.local`, with `agent` listed on the `@merge` line, may
omit the tag because its provenance defaults to its own id (the merge
preserved the source ids). Explicit `provenance=` remains required when the
output id was rewritten from the source id or when the document has
`@snapshot` without `@merge`. See [Journals and merge](journals.md).

## Retired records (`@retired`)

```aekf
@retired|id,id,...
```

A compacted snapshot may collapse the bodies of records a correction chain
retired. `@retired` names those dropped ids so a retained relation can still
cite one and a reader can see the omission was deliberate. Valid only
alongside `@snapshot`, at most once, among the header directives; omitted when
nothing was retired, and an empty list is invalid. Ids are comma-separated in
any order and must not also appear as a retained data record.

A retained `R` `source`/`target`, `evidence`, or `basis` field may cite a
retired id. The cite resolves to the retired set instead of a retained record
and is not a dangling reference. A `supersedes` relation whose target was
collapsed is retained and resolves through `@retired`. Package
`aekf/journal` emits `@retired` during compaction (`journal.Snapshot` and
`Merge` with `Compact`), and the retention report names the retired ids.

```aekf
@aekf|1
@snapshot|log-9f2|20260715T110000Z|c2
@retired|o5,c1
R|r9|c2|supersedes|c1|1
```
