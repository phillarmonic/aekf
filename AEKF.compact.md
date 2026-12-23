# AEKF/2 compact reference

Agent Exploration Knowledge Format. Line-oriented, append-only knowledge log for agent exploration. This file is the machine-facing spec; enough to read and write valid AEKF.

## Syntax
- UTF-8, one record per line, fields joined by `|`, first field = record type.
- `#` line = comment. `@` line = directive. Blank lines allowed.
- A data line whose first token starts with `¤` (U+00A4) is a terse action (see Records); `¤` is otherwise reserved and must not begin a data line.
- Escapes (only these): `\|`=pipe, `\\`=backslash, `\n`=newline. Any other `\x` is invalid.
- Split on UNescaped `|`; decode escapes AFTER splitting. No raw newline in a field.
- Empty optional field = empty string between pipes. Trailing empty fields are significant.
- Field count per line must equal the schema's required count, optionally +1 for trailing `at`.
- Append-only: never edit a line. Correct by adding a new record + `R|..|supersedes|old`.

## Directives
- `@aekf|2`  first non-comment line (required); a reader also accepts `@aekf|1`.
- `@def|namespace|id|value`  declare custom value (agent/source/relation/topic/...). An `agent` value beginning with `human:`, `team:`, or `process:` names a person, team, or automated process actor (nonempty identity after the colon); any other value names an agent. The declaration stays valid even when unusable as a verifier. `@def|topic|name|desc` opts into a controlled topic vocabulary: once any topic is declared, an undeclared `topic=` value warns. `@def|topics|a,b,c` batch-declares several topics (no descriptions) in one line. `@def|root|id|path` declares a path root: a `loc:id/rest` ref then expands to `loc:path/rest` (id-space is `root:`; saves bytes on deep repeated paths). `@def|default|source|id` names the source that terse actions inherit.
- `@schema|TYPE|field1|field2|...`  required for any non-canonical or modified record type; else canonical schemas below apply.
- `@subject|id|version|uri`  optional; pins the explored artifact version (e.g. a commit) so findings are re-verifiable. May repeat for multi-subject explorations (unique ids); attribute a record with a `subject=id` tag, defaulting to the sole subject when only one is declared.
- `@fingerprint|subject_id|path|sha256`  content hash of a cited file at exploration time. `subject_id` must be a `@subject` declared earlier. `path` = POSIX relative path as cited. `sha256` = 64 lowercase hex chars, optional `sha256:` prefix. Append when first citing the file; never edit an earlier line. Same subject+path with a new digest = later observation (last line wins for "current"). Identical triple = warning. Missing fingerprint for a cited path: warning in single-writer docs, error in journals.
- `@fingerprints|subject_id|path=sha256,path=sha256,...`  batch form of `@fingerprint` for one subject: each comma-separated `path=sha256` entry behaves exactly as its own `@fingerprint|subject_id|path|sha256` line at the same line number (placement, last-wins, redundant-triple warning, cited-path coverage). Invalid entry (no `=`, empty path/digest, bad digest, `..` path) errors the whole line. Header-line savings only; never changes meaning.
- `@journal|agent_id`  this file is that agent's journal. `agent_id` must be a declared agent. All record ids `agent_id.local`; every `E.agent` matches. At most one per document. Omit on standalone explorations and on merge outputs.
- `@merge|created_at|agent_id,agent_id,...`  this file is a merge of journals (new document, never edits inputs). Agent list sorted lexicographically, no duplicates. MUST NOT include `@journal`. MAY also have `@snapshot` (merged snapshot; provenance may be implicit, see below).
- `@snapshot|source_id|created_at|through`  marks a compacted document (see Compaction). Every retained data record in a snapshot MUST carry `provenance=<source record id>`, except **implicit provenance**: in a merged snapshot a record whose id is `agent.local` with `agent` on the `@merge` line may omit it — the provenance is its own id. Explicit `provenance=` stays required when the id was rewritten from the source id or the document has `@snapshot` without `@merge`.
- `@retired|id,id,...`  valid only alongside `@snapshot`, at most once, among the header directives: names records whose bodies a compaction collapsed so a retained relation can still cite them. Non-empty, comma-separated, well-formed ids; an id MUST NOT also be a retained data record. A retained `R` source/target, `evidence`, or `basis` MAY cite a retired id (it resolves to the retired set, not dangling); a `supersedes` relation whose target was retired is retained and resolves through `@retired`. Omitted when nothing was retired.

## IDs
Unique per document on the full string. Local id = `[A-Za-z][A-Za-z0-9]*` (no `.`); base36 recommended. Prefix hints: e expl, q question, a action, o observation, h hypothesis, c claim, d decision, r relation, f artifact, s summary, n next, x entity, g agent.
Two forms: **bare** (`o7`) allowed in single-writer docs; **namespaced** `agent.local` (e.g. `g1.o7`) required in journals, allowed (and merge-ready) in single-writer. Agent prefix must be a declared `@def|agent` id. Do not mix `o7` and `g1.o7` in one document. Refs use the same form as the record id (`g1.o7#L88-L121`); journals must not cite a bare local id.

## Records (canonical schemas)
```
E|id|agent|started_at|status|goal
Q|id|exploration|text|status
A|id|exploration|verb|source|target|status
O|id|exploration|action|evidence|text
H|id|exploration|evidence|text|confidence|status
C|id|exploration|evidence|text|confidence|status
D|id|exploration|basis|text|status
R|id|source|type|target|confidence
F|id|hash|media_type|location|label
S|id|exploration|scope|text
N|id|exploration|basis|text|status
X|id|type|name|canonical_key
```
Terse action (compact spelling of `A`, for repetitive actions): `¤<id>|<verb>|<target>`, optional 4th field overrides status. Expands to `A|id|<nearest preceding E>|verb|<default source>|target|done`. Default source = `@def|default|source` id, else the sole declared source when exactly one exists, else empty. Keeps a real id (referenceable like any `A`). Warns if no preceding `E`; hints if no default source resolves. Use full `A` when a non-default source/exploration/status is needed.
Inherited observation location: an `O` whose `evidence` begins with `#` (a bare fragment) inherits the path from its cited action's target, e.g. action target `apps/server/src/bin.ts` + `O|o6|e1|a5|#L1-L15|...` expands evidence to `loc:apps/server/src/bin.ts#L1-L15`. Runs after terse expansion (resolves against full or terse actions). Path is inherited not stored (compact source is what counts). Warns if the fragment stays bare because the action has no resolvable target. Use a full `loc:` ref when the observation is about a different file than its action touched.
Optional trailing fields on ANY record (zero or more, after required fields): a bare ISO-8601 UTC timestamp = `at` shorthand; or `key=value` tags: `at=`(timestamp; `verifies` requires exactly one valid `at`, bare or `at=`), `topic=`(grouping label; MAY repeat so a record carries several topics at once; warns if outside a declared `@def|topic` set), `sev=`(info|warn|low|medium|high|critical, on O/H/C), `prio=`(positive int urgency, on D/N), `rationale=`(free-text reasoning on D, allowed on H/C; must be non-empty), `tokens=`(non-negative int production cost of the record, any record type; sum over a document for its production cost), `subject=`(declared @subject id), `answer=`(ref, on Q), `provenance=`(source-log record id; **required** on every data record in a `@snapshot` document, error if missing/unresolved, warning if used outside a snapshot — except implicit provenance: on a merged snapshot a record whose id is `agent.local` with `agent` on the `@merge` line may omit it, defaulting to its own id), `stale_after=`(absolute UTC deadline on O/H/C/D; at `now >= stale_after` the record is stale with cause `expired`; malformed, repeated, or misplaced values warn, and a malformed or repeated deadline on a supported record is treated conservatively as stale). Unknown tag key = warning (forward compatible). Advisory only except `provenance=` on snapshots (trust). On `E`, `at`/bare timestamp = ended_at and should not precede started_at.

## Enumerations
- E.status: open done blocked failed cancelled
- Q.status: open answered discarded
- A.status: open done (verb: search inspect read query execute compare test measure fetch write)
- H.status: open supported rejected superseded
- C.status: current disputed rejected superseded
- D.status: proposed accepted implemented rejected superseded
- N.status: open done cancelled
- S.scope: current final handoff checkpoint
- R.type: supports contradicts causes depends_on derived_from implements tested_by supersedes references part_of answers reverifies verifies
- X.type: free; recognised: symbol struct interface enum file path package pkg module service component tool cmd, plus work-graph kinds plan wave task
- sev tag (O/H/C): info warn low medium high critical

## Semantics
- O = directly observed fact (cite an evidence fragment, no reasoning). H = unconfirmed inference (adds a reasoning step). C = asserted current conclusion (backed by O/H). If O-or-C and a fragment exists, prefer O. `sev` tag ranks impact, distinct from `confidence` (certainty).
- `C` with status `current` and empty `evidence` is an **error** (trust). Other statuses may omit evidence only when withdrawn (`rejected`/`superseded`).
- Staleness is computed, never written on a line. **Changed path**: two detectors run per subject — git (path in `git diff <subject.version>..<compare>`, default `HEAD`, only when the subject dir is a local git work tree) and fingerprint (on-disk SHA-256 ≠ latest `@fingerprint` for subject+path **before** the record; a later fingerprint does not auto-clear older rows). Changed = either fires; cause per path = `git`, `fingerprint`, or `both`. `-pin-only` (Config.PinOnly) skips the fingerprint detector for subjects inside a git work tree so the git pin is the only baseline (pure git-pin semantics); outside a git work tree fingerprints stay the only baseline. **Direct hit** = A/O/F/X that cites the path, or an O/H/C/D whose `stale_after` deadline has elapsed (or whose malformed/repeated deadline leaves freshness unresolved), reported in `Report.Expired`; one UTC clock sample per evaluation (`Config.Now`, default now). **Propagate** via `supports` (stale source ⇒ stale target), `derived_from` (stale target ⇒ stale source), and `evidence`/`basis` citations. Not via `contradicts`/`supersedes`. Labels: `fresh` | `stale` | `reverified`. Clear with `R|new|reverifies|old` whose source is fresh; then recompute. **Re-pin** a new git rev with a new `@subject` id + fingerprints (never edit the old subject). Engine: package `aekf/stale`.
- `reverifies`: source = new check, target = earlier record.
- Actors and verification: `R|id|source|verifies|target|confidence|at` names one bare declared actor id as `source`, one whole existing `O`/`H`/`C`/`D` record id as `target`, and exactly one valid trailing `at` (bare or `at=`). A journal allows a bare declared actor id in `R.source` for `verifies` only; row id, target, and all other refs keep journal rules; an unresolved cross-agent `verifies` target waits for merge as `info`, like other cross-agent cites. Invalid or unresolved checks give no tier; lint errors (`verification`/`timestamp`) and a self-check warns (`verification`). Author = target namespace agent, or for a bare target the referenced exploration's `E.agent`; compare author and verifier by actor id or exact declared value, so aliases cannot turn a self-check independent. Self-checks, unknown authors, future checks (after evaluation clock), checks before target `at`, and checks of a superseded record for its replacement give no tier. Tiers per record: none `unverified`, agent/team/process check `machine-confirmed`, any human check `human-reviewed`. Stale freshness overrides tier to `unverified`; `verifies` never changes freshness. Pure library call `aekf.TrustTiers(doc, staleIDs, now)`.
- One semantic claim per record. Short factual statements. No filler. Prose bodies (O/C/H/Q/N) dominate token cost, so write them telegraphically: drop articles/filler, prefer `X = Y` and `X -> Y` shorthand, let `R` relations connect records instead of restating context. `aekf lint` emits an advisory `terse` hint (severity `info`, never blocking) on such a record whose body exceeds an approximate token threshold; `aekf tokens -top N` lists the heaviest records.
- `confidence` ∈ [0,1] or empty (empty = unspecified/asserted): <0.4 weak, 0.4-0.69 plausible, 0.7-0.89 strong, ≥0.9 highly supported. Not a substitute for evidence. Prefer empty over inventing 1.0 for plain facts.
- `evidence`/`basis`/refs point to other IDs; do not copy content. Reference forms: `o1` | `o1,o4,o7` | `f1#L88-L121` | `f2#bytes=100-400` | `x1#L24-L44`. Canonical fragments: `#Lx` / `#Lx-Ly` (lines), `#bytes=a-b`, `#symbol=name`; a malformed `L`/`bytes=` fragment warns, other shapes are source-specific extensions. Scheme-qualified refs (`loc:path#Lx-Ly`, `sym:pkg.Symbol`, `repo://...`, `https://...`) are external and need not resolve; use `loc:` to cite a source location inline instead of minting an `F`, `sym:` for a move-stable symbol ref, and promote a path cited many times to an `X` entity referenced by fragment (`aekf hints` suggests these). A `loc:` whose first segment is a declared `@def|root` id expands to the rooted path. Large content goes in `F` (hash+blob) and is referenced.
- `F` = retrievable content snapshot (hash+location, impl-defined scheme). `X` = stable identity (path/service/symbol). Link with `R|..|derived_from|x?`. Reuse existing `X` entities; avoid duplicate observations. Forward references allowed. An `X` for a symbol should set `canonical_key` to a `sym:` ref (e.g. `sym:pkg.Type`); a matching `sym:` ref resolves to that entity, and `aekf hints` suggests promoting symbols cited repeatedly.
- Risk register (convention, no new record type): risks = `H` records with `sev` (+`confidence`); follow-ups = `N` records with `prio`; open concerns = `Q` with status `open`. Deterministically extractable (`aekf risks`).

## Recommended emit order
E, Q, A, F, O, H, C, R, D, N, S. Order is advisory; correctness must not depend on physical order.

## Journals and merge
Journal = `@journal|agent_id` + namespaced ids `agent_id.local` + matching `E.agent` + fingerprints required for cited paths. One agent per file.
Merge = new document `@merge|created_at|sorted-agents` (never edits journals). Sort data records by timestamp (`at`, else `E.started_at`, else previous timestamp in that journal, else empty+warn), then agent id, then source line. Union `@def`/`@subject`/`@fingerprint` (conflicting same id = error). No `@journal` on the output. Cross-agent refs resolve only after merge — a journal citing another declared agent's `agent.local` id is lint `info` (resolves on merge); resolve them at lint time with `aekf lint -with SIBLING...`. Merged snapshot = `@merge` + `@snapshot`; `provenance=` is implicit (record's own id) on kept records whose id is `agent.local` with `agent` on the `@merge` line, explicit when the id was rewritten.
Engine: package `aekf/journal` (open/append, merge, snapshot). CLI: `aekf journal new`, `aekf merge -o`, `aekf verify JOURNAL RECORD -as VALUE [-at STAMP]` (appends an actor `@def` when missing and a timestamped `verifies` edge, leaving earlier bytes identical). Worked loop in this repo: `examples/memory-loop-g1.aekf` + `examples/memory-loop-g2.aekf` → `examples/memory-loop.aekf`.

## Index
Derived SQLite catalog; AEKF files stay the source of truth. Package `aekf/index`. CLI: `aekf index build [-db PATH] file...` (default db `.aekf/index.sqlite`). Build is incremental by content digest: documents not listed are removed, unchanged files are skipped, changed/new files are parsed+upserted; reports ingested/skipped/removed. Open applies DDL and migrations (`PRAGMA user_version`). Tables: `explorations`, `records` (every data line + `raw`), `relations`, `artifacts`, `entities`, `models` (`model, dim`), `embeddings` (`document, record_id, text_hash, model, vector` unit-length little-endian float32 BLOB); `documents` stores `path, digest (sha256), bytes, records`. Keys are `(document, id)` except embeddings `(document, record_id, text_hash, model)` where `text_hash` = SHA-256 of the record's searchable text. Never mutate an AEKF line from the index.
Embeddings: package `aekf/embed` (`Provider`; default OpenAI-compatible POST `/v1/embeddings`). CLI: `aekf embed [-db PATH] [-url URL] [-key KEY] [-model NAME] [-batch N] [-force] [file...]`. Fills Q/O/H/C/D/S with non-empty text; skips rows that already have a vector for the same (text_hash, model) unless `-force`; provider calls are batched (default 64). PutEmbedding stores unit-length vectors and rejects zeros. Vectors survive re-ingests while their record text is unchanged; rows whose text no longer exists are garbage-collected; readers join on current text_hash so stale vectors are never served.
Structural query: `aekf query` (AND filters: type, status, topic, subject, entity, path, symbol, freshness via `aekf/stale`, `min_trust`). Empty hits = not explored. Any stale hit = explored but not fresh. Each factual hit (`O`/`H`/`C`/`D`) carries a read-time `trust` tier from `aekf.TrustTiers(doc, staleIDs, now)`; stale freshness reports `unverified`, verification never changes freshness, and the tier is advisory with no authentication or access rights. The catalog freshness cache key records the evaluation UTC instant and earliest future `stale_after` deadline; a row is reused only while the query clock is at or after that instant and before the deadline, and schema v8 clears rows that predate the recorded evaluation instant.
Semantic ranking: `aekf query -semantic TEXT` (package `aekf/embed`) dot-product ranks stored unit vectors among those structural hits (query normalized once). Hits without a vector are dropped. Files passed with `-semantic` are ingested first (digest-skip keeps their vectors) then searched. Brute-force until the measured threshold in docs/performance.md; then sqlite-vec or quantized flat (see docs/performance.md and bench/results/performance.json).
Context pack: `aekf render [-budget N]` writes a new lean AEKF document (Section 14): current claims first, superseded omitted, summaries preferred, ids preserved. Budget trims via `aekf/tokens`. Never edits the source.

## MCP
`cmd/aekf-mcp` (official Go MCP SDK, stdio). `-root` / `AEKF_MEMORY_ROOT` (default cwd); `-db` default `{root}/.aekf/index.sqlite`; `-allow-human-verification` permits `memory_append` to write a `verifies` edge from a human: actor (off by default; refusal names the flag). Paths must stay under the root. Never mutates an existing AEKF line.
Read tools: `memory_query` (same filters as `aekf query`, including `min_trust`; factual hits include computed `trust`; optional `semantic` cosine rank) and `memory_render` (`path`, optional `budget`/`focus`). Write tools: `memory_append` (lint the candidate journal+line, refuse errors and human: verifications unless `-allow-human-verification`, then append; never rewrite), `memory_stale` (computed report plus `trust` map and per-record `causes` including `expired`), `memory_merge` (new output file only). Default poisoning guards on query/render: drop `C` that are disputed/rejected/superseded, `stale`, or empty-evidence; override with `include_unsafe`.

## Compaction (optional)
Produce a NEW document (never edit source). Header `@snapshot|source_id|created_at|through`. A dropped superseded id is named in `@retired|id,...` (snapshot-only, header) so a retained relation citing it still resolves.
Keep: current claims; accepted/implemented decisions; open next actions; latest final/handoff summary per exploration; entities/artifacts still referenced; `verifies` edges whose target is retained (with the actor `@def` they need); fingerprints whose subject+path is still cited by a kept record (default prune; `-keep-fingerprints` keeps all); subjects still needed. A **keep list** of record types (e.g. `Q,X`) retains those types even when unreferenced; kept rows still need provenance and closure still applies.
Every kept data record MUST have `provenance=<id in source log>`, except implicit provenance on merged snapshots (own id when `agent.local` matches a `@merge` agent).
Drop (if unreferenced): superseded records + their supersedes relation; observations/actions whose supported claims are all dropped or otherwise backed; discarded questions; rejected hypotheses; cancelled next actions.
Optional trailing comment block `# dropped <reason>: <ids>` (reasons: superseded, rejected, cancelled, unreferenced) records dropped ids; comments never affect validity. The operation reports a retention summary (kept/dropped by type and reason, plus any retired ids) to stderr / memory_merge; `-explain` lists per-record reasons.
Must leave no dangling references, must not drop evidence a retained current claim still needs, and must pass validation. Archive original if audit needed.

## Valid document checklist
first line `@aekf|1` or `@aekf|2`; every record matches schema; field counts >= schema required with valid trailing metadata; unique IDs (namespaced `agent.local` in journals; no bare/namespaced local-part collision); refs resolve or are scheme-qualified external (a journal's cross-agent cite of another agent's `agent.local` is `info` / `ref-cross-agent` until a merge or `-with` sibling resolves it); canonical `L`/`bytes=` fragments well formed; confidence in [0,1] or empty; status in record's enum; required fields present; `at` valid ISO-8601 UTC, `stale_after` valid ISO-8601 UTC on O/H/C/D (warnings for malformed, repeated, or misplaced declarations), `sev` a defined severity, `prio` a positive integer, `topic` non-empty and within a declared vocabulary if any, `rationale` non-empty, `tokens` a non-negative integer, `subject` a declared @subject id; unique `@subject` ids; `@schema` present for non-canonical/modified types; `@subject`/`@snapshot`/`@retired`/`@fingerprint`/`@fingerprints`/`@journal`/`@merge` arg counts and placement correct (a `@retired` list is non-empty, well-formed, snapshot-only, and names no retained record); fingerprint subject declared earlier and digest is SHA-256 hex; batch `@fingerprints` entries each `path=sha256` with valid path and digest; missing cited-path fingerprint warns (single-writer) or errors (journal); current `C` has non-empty evidence; `verifies` has a bare declared actor source, an existing whole `O`/`H`/`C`/`D` target (an unresolved cross-agent target may wait for merge as `info` in a journal) and exactly one valid `at` (journal exempts only the bare declared actor source; self-check warns, never errors); snapshot data records have valid `provenance=` (or implicit provenance on merged snapshots where `agent.local` matches a `@merge` agent); a terse action (`¤`) expands to a valid `A` (warns with no preceding `E`, hints with no default source); a bare-fragment `O` evidence inherits its action's target (warns if the action has no resolvable target); only defined escapes used. Severities: `error` invalidates; `warning` is non-fatal; `info` is advisory only (e.g. the terse prose-density hint) and never affects validity.

## Example
```
@aekf|1
@journal|g1
@def|agent|g1|researcher
@def|source|src1|repository
@subject|auth|rev1|repo://example/auth
@fingerprint|auth|auth/session.go|sha256:91ab4f0123456789aaaa0000bbbb1111cccc2222dddd3333eeee4444ffff5555
E|g1.e1|g1|20260715T102200Z|open|Find why session refresh fails
Q|g1.q1|g1.e1|Why does refresh fail intermittently?|open
A|g1.a1|g1.e1|inspect|src1|auth/session.go|done|20260715T102201Z
F|g1.f1|sha256:91ab4f|text/plain|blob://91ab4f|session.go
O|g1.o1|g1.e1|g1.a1|g1.f1#L88-L121|Token persistence occurs after rotation|20260715T102204Z
H|g1.h1|g1.e1|g1.o1|A failure between rotation and persistence loses the token|0.74|supported
C|g1.c1|g1.e1|g1.o1,g1.h1|Token refresh is not atomic|0.94|current
R|g1.r1|g1.o1|supports|g1.c1|0.98
D|g1.d1|g1.e1|g1.c1|Persist and rotate the token inside one transaction|accepted
N|g1.n1|g1.e1|g1.c1|Add a concurrent refresh integration test|open
S|g1.s1|g1.e1|final|Refresh failures are caused by non-atomic token rotation
```
