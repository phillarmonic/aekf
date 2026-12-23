# AEKF field notes: patches validated on caphsule, and what is next

This is the second round of dogfooding. An earlier round on a larger repository
catalogued gaps in AEKF/1. Those gaps were then patched in the spec and the
validator, and this round re-ran the exercise on the
[caphsule](https://github.com/phillarmonic/caphsule) repository to check that the
patches actually help. The encoded result is
[`caphsule.aekf`](./caphsule.aekf); the readable findings are in
[`caphsule-exploration.md`](./caphsule-exploration.md).

## What was patched

Backward-compatible refinements to AEKF/1 (existing documents still lint):

1. Optional confidence. An empty confidence field is valid and means asserted.
2. External references. Scheme-qualified refs (`loc:`, `repo://`, `https://`)
   are external and need not resolve. `loc:path#Lx-Ly` cites a source location
   inline without an `F` record.
3. Optional trailing metadata. After the required fields a record may carry a
   bare `at` timestamp or `key=value` tags: `at`, `topic`, `sev`, `answer`.
4. `@subject|id|version|uri` pins the explored artifact version.
5. `E` end time. A trailing timestamp on `E` is `ended_at` and is checked
   against `started_at`.

Spec-only clarifications were added for the observation/hypothesis/claim
boundary, the artifact/entity split, and the streaming-log versus
compiled-snapshot modes.

## Did the patches help?

Yes, measurably, on the caphsule encoding.

- No artifact ceremony. `caphsule.aekf` cites 13 observations and 3 hypotheses
  with precise line ranges using `loc:` and contains zero `F` records. In the
  earlier round, `F` was the single most expensive record type and existed only
  so observations had something to cite. That whole tax is gone.
- Grouping is now first class. Every record carries a `topic` tag (`purpose`,
  `architecture`, `domain`, `persistence`, `activation`, `concurrency`,
  `errors`, `extensions`). Reconstructing "all concurrency findings" is now a
  tag filter rather than a scan or a web of `part_of` relations.
- Impact is separable from certainty. The three risk findings are `H` records
  with `sev=high` or `sev=warn`, distinct from their confidence of about 0.5.
  Previously a certain-but-trivial fact and a certain critical risk were
  indistinguishable.
- Certain facts stopped inventing numbers. `c1` (caphsule is an NVM-style
  manager) and the structural `part_of` relations `r7`, `r8`, `r9` carry an
  empty confidence instead of a fabricated `1.0`.
- Version is anchored. `@subject|caphsule|f0e70e7|...` records exactly which
  commit the findings describe, so "13 observations" is reproducible.
- Questions link to answers inline. Each `Q` carries `answer=c1..c5` rather than
  a separate `R|answers` record per question.
- Open risks map cleanly. The exploration's open questions became `h1..h3` with
  `sev`, and `n1..n3` next actions, so the AEKF log and the markdown carry the
  same risk register.

The validator changes are covered by new tests (`TestFeaturesClean`,
`TestOptionalConfidence`, `TestExternalReference`, `TestTrailingTags`,
`TestSubjectDirective`, `TestEndedAtOrdering`, `TestIsExternalRef`) and the full
suite passes.

## What is still awkward, and how to improve further

The patches removed the biggest costs. These are the next candidates, roughly in
priority order.

> Update: items A (controlled topics), C (canonical fragment grammar), and G
> (`prio` on `D`/`N`) were implemented first. Items B (loc: promotion hints via
> `aekf hints` plus `X` fragment references), D (multi-subject attribution with
> the `subject=` tag), E (the `sym:` symbol scheme), and F (the canonical risk
> register, extractable with `aekf risks`) followed. All are backward compatible.
> The descriptions below are kept as the original rationale.

### A. Free-form topics have no safety net

`topic` is an uncontrolled string, so a typo (`concurrency` versus
`concurency`) silently splits a group, exactly the failure mode `@def` and
controlled relation types exist to prevent. Speculation: allow optional
`@def|topic|...` declarations and warn when a record uses an undeclared topic,
mirroring how uncontrolled relation types already warn. Documents that do not
declare topics keep today's permissive behavior.

### B. `loc:` repeats the path on every citation

`loc:` is cheap for a one-off citation but repeats the full path each time a file
is cited. `internal/phpruntime/runtime.go` appears three times in
`caphsule.aekf` (one action target and two `loc:` refs), storing the path three
times. For a file cited many times, an `X` entity referenced by
`x#L24-L44` would store the path once. Speculation: define fragment references
on `X` and recommend a rule of thumb: `loc:` for a file cited once or twice, an
`X` (or `F`) plus fragment when a file is cited repeatedly. A tool could even
suggest the promotion automatically.

### C. No canonical fragment grammar

`#L24-L44`, `#bytes=100-400`, and a hypothetical `#Symbol` are all in use, but
the fragment grammar after `#` is declared source-specific and is never
specified. Two producers can disagree on line-range syntax. Speculation: define
a small canonical fragment grammar (`#Lstart-Lend`, `#bytes=start-end`,
`#symbol=name`) while still allowing source-specific extensions.

### D. Multi-subject explorations cannot attribute records

`@subject` is document-global. An exploration that compares two repositories
(for example porting one tool's concepts into another) cannot say which subject a
given observation is about. Speculation: allow multiple `@subject` directives
with ids and an optional `subject=` trailing tag on records to attribute each
finding, defaulting to the sole subject when only one is declared.

### E. Symbol references, not just locations

`loc:` is path and line based, so it drifts when code moves. A symbol reference
such as `sym:phpruntime.VariantMismatchError` would be more stable across edits.
Speculation: reserve a `sym:` scheme for language symbols, resolvable by tools
that have a symbol index, and treat it as external like other schemes.

### F. Risk is modeled by convention, not structure

Both explorations produced a risk register, and we expressed it as `H` records
with `sev` plus `N` next actions. That works, but risk is common enough that a
first-class notion might be worth it. Speculation: rather than add a record type,
document the `H` + `sev` + `N` pattern as the canonical way to record risks and
open questions, so consumers can extract a risk register deterministically.

### G. Priority for decisions and next actions

`sev` ranks the impact of facts (`O`, `H`, `C`) but there is no way to rank the
urgency of a `D` or `N`. In caphsule, `n1` (lock staleness) is more urgent than
`n3` (INI drift), but the log cannot say so. Speculation: allow a `prio` tag
(for example `prio=1`) on `D` and `N`, parallel to `sev` on facts.

## Takeaway

AEKF/1 with these refinements encodes a real code exploration cleanly and
cheaply: precise citations without artifact overhead, first-class grouping and
impact, and honest handling of certainty and version. The remaining ideas (A to
G) are mostly about controlled vocabularies and reference stability, which are
polish rather than the structural gaps the first round exposed.
