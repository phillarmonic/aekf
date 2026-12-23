---
description: "Write escaped fields and identifiers that AEKF readers can resolve."
icon: lucide/file-text
---

# Encoding and identifiers

AEKF is UTF-8 text. One record per line. The first field is the record type.
Fields are separated by unescaped `|`. Blank lines are allowed. Lines starting
with `#` are comments. Lines starting with `@` are directives.

A data line whose first token starts with `¤` (U+00A4) is a [terse
action](references.md#terse-actions). That character is otherwise reserved
and must not begin a data line.

## Format version

The current writer emits AEKF/2, and every reader accepts AEKF/1 and AEKF/2.
AEKF/2 keeps every AEKF/1 document valid while adding work-graph `X` entities,
the `tokens=` production-cost tag, the live-knowledge selection built on
`supersedes`, the self-contained `@retired` snapshot directive, and the
`low`/`medium` severity spellings. Journals and merge, namespaced ids,
`@fingerprint` and batched `@fingerprints`, and trust rules are parsed and
linted. Staleness labels are computed on read by `aekf/stale` from Git diffs,
file hashes, and expiry deadlines; they are never stored on AEKF lines. See
[Directives](directives.md) and [Records](records.md).

## Escapes

Only three sequences are defined. Split on unescaped `|` first, then decode:

```text
\|  literal pipe
\\  literal backslash
\n  logical newline
```

Any other `\x` is invalid. Newlines inside fields are forbidden; use `\n`.
Escaping applies to every field, including hashes, locations, and keys.

Empty optional fields stay empty (consecutive pipes). Trailing empty fields
are significant.

## Field count

Each record type has a required field count from its schema (canonical AEKF/1
or a declared `@schema`). After splitting, a line must have at least that many
fields. Extra fields are optional trailing metadata (`at` or `key=value`). See
[Records](records.md#optional-trailing-fields).

## Identifiers

IDs must be unique in the document on the **full** string. A local id is
`[A-Za-z][A-Za-z0-9]*` and MUST NOT contain `.`. Base36 is recommended.
Prefix hints:

```text
e  exploration    q  question     a  action
o  observation    h  hypothesis   c  claim
d  decision       r  relation     f  artifact
s  summary        n  next action  x  entity
g  agent
```

Two forms:

| Form | Example | Where |
| --- | --- | --- |
| Bare | `o7`, `e1`, `c2f` | Single-writer documents |
| Namespaced `agent.local` | `g1.o7` | Required in journals; allowed (merge-ready) in single-writer docs |

The agent prefix must be a declared `@def|agent` id. Do not mix `o7` and
`g1.o7` in the same document. References use the same form as the record
(`g1.o7#L88-L121`). In a journal, a bare local id as a reference is invalid.

`aekf lint` checks identifier grammar, declared agent prefixes, and
bare/namespaced local-part collisions. Journals (`@journal`) require
`agent.local` ids, matching `E.agent`, and namespaced refs.

## Append-only

Never edit an existing line. Correct by appending a new record and a relation
`R|…|supersedes|old`. Compaction writes a **new** document with `@snapshot`;
it does not rewrite the source. See [Validation](validation.md#compaction).

## Canonicalization (writer habits)

- Prefer one semantic claim per record. Short factual bodies.
- `O` is a directly observed fact. `H` is an unconfirmed inference. `C` is an
  asserted current conclusion. If a fragment exists and the sentence is a
  fact, prefer `O`.
- `F` is a retrievable content snapshot (hash + location). `X` is a stable
  identity (path, service, symbol).
- Event order is recommended (`E`, `Q`, `A`, `F`, `O`, `H`, `C`, `R`, `D`,
  `N`, `S`). Consumers must not require physical order for correctness.
  Forward references are allowed.

Normative detail: `SPECIFICATION.md` sections 1–3, 8–10, and 12–14.
