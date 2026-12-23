---
description: "Check record validity, journal constraints, and snapshot integrity."
icon: lucide/shield-check
---

# Validation

`aekf lint` (and `aekf.Lint` in Go) parse then `Validate`. Parse itself only
fails the reader; escape errors are collected as issues during parse.

## Must be true

- First non-comment line is `@aekf|1`
- Every record matches its effective schema
- Field count is at least the required length; extra fields are valid trailing
  metadata
- A `C` with status `current` has non-empty evidence
- IDs are unique (full string). Journals require `agent.local`. A bare id must
  not collide with a namespaced id's local part in the same document.
- Internal references resolve to a known id or are scheme-qualified external
  refs
- Confidence is in `[0, 1]` or empty
- Status values match the record type
- `at` is ISO-8601 UTC; `stale_after` is ISO-8601 UTC and allowed
  only on `O`, `H`, `C`, `D` (malformed, repeated, or misplaced values
  warn); `sev` is a defined severity; `prio` is a positive
  integer; `topic` is non-empty (and in vocabulary if one is declared);
  `rationale` is non-empty; `tokens` is a non-negative integer
- `@schema` exists for non-canonical or modified types
- Terse actions expand to a valid `A`
- Bare-fragment observation evidence inherits an action target (or warns)
- `@subject` / `@snapshot` / `@fingerprint` / `@fingerprints` / `@journal` /
  `@merge` argument counts; unique subject ids; fingerprint subject declared
  earlier; digest is SHA-256 hex; `@fingerprints` batch entries each match
  `path=sha256` with valid path and digest; missing fingerprint for a cited
  path warns (single-writer) or errors (journal); `@journal` agent declared
  and ids prefixed; `@merge` agent list sorted
- Snapshot documents: every data record has a valid `provenance=` tag,
  except records with implicit provenance on a merged snapshot whose
  namespaced id is `agent.local` with `agent` on the `@merge` line
- A `verifies` relation has one bare declared actor id as its source, one
  existing whole `O`/`H`/`C`/`D` target, and exactly one valid `at`
  timestamp; in a journal only that source may be bare (and a cross-agent
  target may wait for merge as `info`)
- Only defined escapes

Forward references are allowed.

## Reference severity in journals

Inside a `@journal` document a namespaced cite of a *different declared
agent* (`g2.c1` citing `g1.c1`) is expected to resolve only after a merge.
`aekf lint` reports such an unresolved cross-agent cite as `info` with code
`ref-cross-agent`, not as a `warning`. An unresolved cite to the journal's own
agent — or a bare id, which Section 3 forbids in journals anyway — keeps its
normal severity.

Pass sibling journals to resolve those cites at lint time without merging:

```bash
bin/aekf lint g2.aekf -with g1.aekf
bin/aekf lint -with g1.aekf g2.aekf
```

Ids of the `-with` files join the resolvable set of every linted file;
siblings are read-only context, validated themselves but not reported for the
linted file. See [Journals and merge](journals.md).

## Severities

| Severity | Effect |
| --- | --- |
| `error` | Document invalid; `aekf lint` exits `1` |
| `warning` | Suspicious, non-fatal |
| `info` | Advisory only (for example `terse` body-density). Never fails lint |

Issue `code` values you will see include `header`, `version`, `directive`,
`escape`, `dup-id`, `id`, `unknown-type`, `field-count`, `status`, `confidence`,
`evidence`, `timestamp`, `expiry`, `verification`, `ref`, `ref-cross-agent`, `topic`,
`tokens`, `subject`, `tag`, `fingerprint`,
`journal`, `provenance`, `terse`, plus related codes for malformed fragments
and terse-action context. `id` covers invalid grammar, undeclared agent
prefixes on `agent.local`, and bare/namespaced local-part collisions.
`evidence` is a current claim with empty evidence. `journal` covers
`@journal` agent declaration, `agent.local` ids, matching `E.agent`, and
bare refs; a cross-agent cite is `ref-cross-agent` at `info` severity (see Reference
severity in journals). `fingerprint` covers directive shape, digest, subject
order, and cited-path coverage. `provenance` is required on every data record
in a `@snapshot` document (implicit provenance excepted on merged snapshots)
and warns outside one. `expiry` covers malformed, repeated, or misplaced
`stale_after` tags; a malformed or repeated deadline still parses as a
warning and the stale engine treats the record as unresolved, hence stale.
`verification` covers invalid `verifies` rows, such as an undeclared or
non-bare actor source, a missing or wrong-typed target, or an empty reserved
identity; a self-check by the record's author warns with `verification` and
gives no tier. A missing, repeated, or malformed `verifies` `at` errors with `timestamp`.

## Compaction

Produce a new document. Do not edit the source. Header
`@snapshot|source_id|created_at|through`.

Keep current claims; accepted or implemented decisions; open next actions;
latest final or handoff summary per exploration; entities and artifacts still
referenced.

Drop unreferenced superseded records and their supersedes relations;
observations and actions whose claims are otherwise backed or dropped;
discarded questions; rejected hypotheses; cancelled next actions.

The compacted document must still pass validation with no dangling refs, and
every kept data record must carry `provenance=` (implicit provenance excepted
on merged snapshots). The repository does not yet ship a compaction command;
`aekf lint` already errors when a `@snapshot`
document omits or mishandles `provenance=`.

Testdata: `aekf/testdata/valid.aekf`, `invalid.aekf`, `features.aekf`, `expiry.aekf`, `trust.aekf`.
