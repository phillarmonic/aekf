# Agent Exploration Knowledge Format

Version: AEKF/2

## 1. Purpose

AEKF is a compact, append-only format for recording agent exploration, evidence, conclusions, decisions, and relationships.

It is designed for:

* Low token usage
* Deterministic parsing
* Knowledge graph construction
* Exploration replay
* Evidence traceability
* Incremental updates
* LLM context generation

## 2. Encoding

* UTF-8 text
* One record per line
* Fields separated by `|`
* Record type is the first field
* Empty optional fields remain empty
* Lines starting with `#` are comments
* Lines starting with `@` are directives
* A data line whose first token starts with `¤` is a terse action record
  (Section 5.2); `¤` is otherwise reserved and must not begin a data line
* Newlines inside fields are forbidden
* Literal `|`, `\`, and newline characters must be escaped

Escapes:

```text
\|  literal pipe
\\  literal backslash
\n  logical newline
```

Escaping rules apply uniformly to **every** field, including structural fields
such as artifact hashes, locations, canonical keys, and references. A writer
must not assume any field is escape-exempt. For example, a location that
contains a literal `|` must encode it as `\|`:

```text
F|f1|sha256:91ab4f|text/plain|blob://host/a\|b|session.go
```

Only the three sequences above are defined. A backslash that is not part of a
defined escape is invalid. Parsers must reject `\` followed by any character
other than `|`, `\`, or `n`.

Field splitting is performed on unescaped `|` only. Parsers must decode escapes
after splitting, never before.

### Field count

Each record type has a fixed number of required fields defined by its schema
(see Section 4). A record line, after splitting on unescaped `|`, must contain:

* at least the number of fields required by its schema, and
* zero or more optional trailing metadata fields after them (see Section 5.1).

Lines with too few fields are invalid and must be rejected. Each optional
trailing field must be a valid metadata field (a bare `at` timestamp or a
`key=value` tag); a malformed trailing field is invalid. Trailing empty fields
are significant and are not trimmed.

The Go library exposes this schema model through `CanonicalSchema`,
`ProjectRecord`, and `Document.ProjectRecord`. A projection maps required
record values to their schema field names and parses trailing metadata into a
key/value map; a bare timestamp is represented with the key `at`. Document
projection uses a declared `@schema` in preference to the canonical schema.
Projection does not alter the positional `Record.Fields` representation and
does not replace semantic linting.

## 3. Identifiers

Identifiers must be unique within the document. The unique key is the full
identifier string (bare or namespaced).

Recommended prefixes for the **local** part:

```text
e  exploration
q  question
a  action
o  observation
h  hypothesis
c  claim
d  decision
r  relation
f  artifact
s  summary
n  next action
x  entity
g  agent
```

A local identifier is one or more ASCII letters or digits, typically a prefix
from the list above plus a base36 suffix. It MUST NOT contain `.`.

```text
local      = [A-Za-z][A-Za-z0-9]*
agent_id   = local                 ; declared with @def|agent
namespaced = agent_id "." local    ; e.g. g1.o7
```

Two forms are valid:

* **Bare** (`e1`, `o7`, `c2f`, `f91`): the local identifier alone. Allowed in
  single-writer documents (a standalone exploration written by one agent).
* **Namespaced** (`g1.o7`, `g1.e1`): `agent.local`. The `agent_id` prefix MUST
  be a declared `@def|agent` id. Required on every record in a journal (a
  per-agent append-only stream; journal layout is specified with merge
  semantics). Allowed in single-writer documents, and recommended when the
  document may later merge into a journal.

A document MUST NOT mix a bare id with a namespaced id whose local part is
the same string (`o7` and `g1.o7` together is invalid): references would be
ambiguous. Mixing unrelated bare and namespaced ids in one single-writer
document is allowed but discouraged.

References use the same form as the cited record's id, including fragments
(`g1.o7#L88-L121`) and comma lists (`g1.o1,g1.o4`). In a journal, a bare
local id as a reference is invalid; writers MUST cite `agent.local`.

Base36 local identifiers are recommended.

## 4. Directives

### Format version

```text
@aekf|2
```

AEKF/2 is a superset of AEKF/1. A reader MUST accept `@aekf|1` and `@aekf|2`;
a writer SHOULD emit `@aekf|2`. AEKF/2 adds:

* **Work-graph entities** — `X` may name a plan, wave, or task (Section 5,
  Entity) so knowledge links to the work it informs, not only to code.
* **Production-cost ROI** — any record may carry a `tokens=` tag (Section 5.1);
  summing them gives the cost of producing the knowledge, to compare against
  the replay tokens it saves.
* **Live-knowledge selection** — the supersedes relation (Section 5, Relation)
  plus the trailing `topic`/`tokens` tags make the live claims and observations,
  the retired set, and the topic surface derivable without re-reading history
  (Section 8.1, Section 10).
* **Self-contained snapshots** — a compacted document declares the retired ids
  with `@retired` (Section 4, Retired records), so a retained relation can cite
  a collapsed record.
* **Reconciled severity** — `sev` accepts `low|medium|high|critical` alongside
  the issue-style `info|warn|high|critical` (Section 5.1).

Every AEKF/1 document remains valid AEKF/2, so a v1 corpus needs no rewrite.

### Dictionary entry

```text
@def|namespace|id|value
```

Example:

```text
@def|agent|g1|researcher
@def|source|src1|repository
@def|relation|rel1|supports
@def|topic|concurrency|Thread and lock safety
```

The `topic` namespace declares a controlled vocabulary for the `topic` trailing
tag (Section 5.1). Declaring topics is optional: a document with no `@def|topic`
entries may use any topic label. Once at least one topic is declared, a record
whose `topic` value is not in the declared set is flagged with a warning, which
catches typos that would otherwise silently split a group.

When topics do not need descriptions, the batch shorthand declares several at
once so a controlled vocabulary need not spend one directive line per topic:

```text
@def|topics|purpose,architecture,domain,concurrency
```

Each name in the comma-separated list is trimmed and declared as a topic exactly
as if written with `@def|topic|name|`. The batch and per-topic forms may be
mixed; use the per-topic form when a description is worthwhile. An empty list, or
an empty entry within the list, is invalid.

The `root` namespace declares a path-root abbreviation for `loc:` references
(see Path roots under References): `@def|root|srv|apps/server/src` lets a
citation write `loc:srv/...` instead of repeating the full prefix. The value
must be non-empty.

An `agent` declaration names an actor. A value beginning with `human:`,
`team:`, or `process:` identifies a person, team, or automated process
respectively; any other value identifies an agent. A writer using a reserved
prefix supplies a nonempty identity after the colon. The declaration remains a
valid legacy agent declaration even when its value is unsuitable as a verifier
(Section 8.3).

### Schema declaration

```text
@schema|TYPE|field1|field2|field3
```

Example:

```text
@schema|C|id|evidence|text|confidence|status
```

Schemas may be omitted only when the document uses the canonical AEKF/2
record schemas defined in Section 5 without modification. In that case the
consumer relies on the built-in AEKF/2 schema set.

A document must declare `@schema` for a record type when either of the
following is true:

* the record type is not part of canonical AEKF/2, or
* the record type uses fields, ordering, or optional fields that differ from
  the canonical AEKF/2 definition.

When any `@schema` directive is present, the document is self-describing and a
consumer must parse records according to the declared schemas rather than
built-in assumptions. Writers are encouraged to emit the full `@schema` set for
every record type they use so that documents remain unambiguous across
producers and consumers. Custom values referenced by records (agents, sources,
relation types) should be declared with `@def` so consumers can resolve them
deterministically.

### Subject

```text
@subject|id|version|uri
```

Declares the exact version of the artifact an exploration describes, so findings
can be re-verified against the same input. `version` is an opaque revision token
(for example a commit hash) and `uri` locates the subject.

Example:

```text
@subject|caphsule|f0e70e7|repo://phillarmonic/caphsule
```

A document may declare more than one `@subject` when an exploration spans
multiple subjects (for example when porting one tool's concepts into another).
Each `@subject` id must be unique; a duplicate id is invalid. When more than one
subject is declared, a record attributes itself to one of them with the
`subject=` trailing tag (Section 5.1); with a single declared subject the
attribution defaults to it and the tag may be omitted. A multi-subject document
can be grouped for review with the `aekf subjects` report, which counts the
records attributed to each declared subject and the records left unattributed.
`@subject` is optional but recommended for explorations whose findings are
version sensitive.

### File fingerprint

```text
@fingerprint|subject_id|path|sha256
```

Records the content hash of a cited file at exploration time so later readers
can detect drift (the file on disk no longer matches what the agent saw).
`subject_id` MUST be a `@subject` id declared **earlier** in the document
(forward references are not allowed for fingerprints). `path` is the POSIX
relative path of the file as cited (`loc:` without the scheme, or the same
path used as an action target). `sha256` is the SHA-256 digest of the file
bytes: 64 lowercase hex characters, optionally prefixed with `sha256:`.

Example:

```text
@subject|caphsule|f0e70e7|repo://phillarmonic/caphsule
@fingerprint|caphsule|auth/session.go|sha256:91ab4f0123456789aaaa0000bbbb1111cccc2222dddd3333eeee4444ffff5555
```

Placement: after the matching `@subject`, anywhere among later directives or
records. Append a fingerprint when the agent first cites the file (typically
next to the `A`/`O`/`F` that names it). Fingerprints are ordinary append-only
lines; never edit an earlier fingerprint. A later line with the same
`subject_id` and `path` but a different digest is a new observation of that
file (consumers treat the last matching line as current). An identical
`(subject_id, path, sha256)` repeated is a warning (redundant).

Validation:

* Exactly three arguments after `@fingerprint`.
* `subject_id` resolves to a declared `@subject` that appears before this
  line.
* `path` is non-empty and does not contain `..` path segments.
* `sha256` matches `[0-9a-f]{64}` or `sha256:[0-9a-f]{64}`.
* A cited filesystem path SHOULD have a fingerprint for the record's subject.
  In a single-writer document a missing fingerprint is a warning. In a
  journal it is an error.

This directive pins **content**. Subject `version` pins the repository (or
other) revision. Staleness rules that compare fingerprints to git and to
on-disk bytes are in Section 8.2.

### Batch fingerprint

```text
@fingerprints|subject_id|path=sha256,path=sha256,...
```

Records several file fingerprints for the same subject on one directive line.
`subject_id` follows the same rules as a single `@fingerprint` (a declared
`@subject` appearing **earlier** in the document). The third argument is a
comma-separated list of entries; each entry is `path=sha256`, where `path` and
`sha256` mean exactly what they mean on `@fingerprint` (POSIX relative path as
cited, SHA-256 digest of the file bytes, 64 lowercase hex characters, optional
`sha256:` prefix).

Example:

```text
@subject|caphsule|f0e70e7|repo://phillarmonic/caphsule
@fingerprints|caphsule|auth/session.go=sha256:91ab4f0123456789aaaa0000bbbb1111cccc2222dddd3333eeee4444ffff5555,auth/token.go=sha256:aaaa0000bbbb1111cccc2222dddd3333eeee4444ffff55556666777788889999
```

Consumers MUST treat every entry of a batch line exactly as if it were its own
`@fingerprint|subject_id|path|sha256` line at the **same line number**:
placement, precedence, last-matching-wins, and warning rules are identical to
the single form. In particular, a batch entry whose `(subject_id, path,
sha256)` triple repeats an earlier fingerprint is the same redundant warning as
an identical single `@fingerprint` line, and two entries inside one batch for
the same path are later observations of that path (last entry wins for
"current"). The batch form exists to cut header lines, not to change meaning.

Validation:

* Exactly three arguments after `@fingerprints`; the third is non-empty.
* Every entry matches `path=sha256` (an entry without `=`, or with an empty
  path or digest, is invalid and errors the whole line).
* `subject_id` resolves to a declared `@subject` before this line; each entry's
  path and digest satisfy the single-form rules (`path` non-empty, no `..`
  segments; digest `[0-9a-f]{64}` or `sha256:[0-9a-f]{64}`).
* Each entry counts toward cited-path fingerprint coverage exactly as a single
  `@fingerprint` would (missing fingerprint for a cited path: warning in a
  single-writer document, error in a journal).

### Journal

```text
@journal|agent_id
```

Declares the document as that agent's journal: a single-writer append-only
stream. `agent_id` MUST be a declared `@def|agent` id. At most one `@journal`
per document. A journal MUST use namespaced record ids whose agent prefix
equals `agent_id` (Section 3). Every `E.agent` field MUST equal `agent_id`.
Records from any other agent are invalid in that file.

`@journal` is omitted on standalone single-writer explorations (bare ids
allowed) and on merge outputs (those are multi-agent).

### Merge

```text
@merge|created_at|agent_id,agent_id,...
```

Marks a document produced by merging journals. `created_at` is ISO-8601 UTC.
The agent list is the journals that were inputs, **sorted lexicographically**,
with no duplicates. Merge always writes a **new** document (Section 8.4); it
never edits a journal in place.

A merge output MUST NOT contain `@journal`. It MAY also contain `@snapshot`
when the merge is compacted in the same write (a merged snapshot).

## 5. Core Records

### Exploration

```text
E|id|agent|started_at|status|goal
```

Statuses:

```text
open
done
blocked
failed
cancelled
```

Example:

```text
E|e1|g1|20260715T102200Z|open|Find why session refresh fails
```

### Question

```text
Q|id|exploration|text|status
```

Statuses:

```text
open
answered
discarded
```

Example:

```text
Q|q1|e1|Why does token refresh fail intermittently?|open
```

### Action

```text
A|id|exploration|verb|source|target|status
```

Recommended verbs:

```text
search
inspect
read
query
execute
compare
test
measure
fetch
write
```

Example:

```text
A|a1|e1|inspect|src1|auth/session.go|done
```

### Observation

```text
O|id|exploration|action|evidence|text
```

Example:

```text
O|o1|e1|a1|f1#L88-L121|Token persistence occurs after rotation
```

Observations should describe directly observed facts.

### Hypothesis

```text
H|id|exploration|evidence|text|confidence|status
```

Statuses:

```text
open
supported
rejected
superseded
```

Example:

```text
H|h1|e1|o1|A crash between rotation and persistence loses the token|0.72|open
```

### Claim

```text
C|id|exploration|evidence|text|confidence|status
```

Statuses:

```text
current
disputed
rejected
superseded
```

Example:

```text
C|c1|e1|o1,o3|Refresh token rotation is not atomic|0.94|current
```

A `C` record with status `current` MUST have a non-empty `evidence` field.
Empty evidence on a current claim is an error (Section 8.3). Other claim
statuses may use empty evidence only when the record is explicitly
withdrawn (`rejected` or `superseded`).

### Decision

```text
D|id|exploration|basis|text|status
```

Statuses:

```text
proposed
accepted
implemented
rejected
superseded
```

Example:

```text
D|d1|e1|c1|Persist and rotate the token inside one transaction|accepted
```

### Relation

```text
R|id|source|type|target|confidence
```

Recommended relation types:

```text
supports
contradicts
causes
depends_on
derived_from
implements
tested_by
supersedes
references
part_of
answers
reverifies
verifies
```

Example:

```text
R|r1|o1|supports|c1|0.98
```

`reverifies` marks a later check of an earlier record after a path change
(Section 8.2). The source is the new evidence or claim; the target is the
record being re-checked.

`verifies` records an independent check of an `O`, `H`, `C`, or `D`
(Section 8.3). Its source is one bare declared actor ID (`@def|agent`), its
target is one whole record ID, and it requires exactly one valid trailing `at`
timestamp, written bare or as `at=`. In a `@journal` document only the
`verifies` source may be a bare declared actor ID; the row id, target, and
every other record reference keep the journal rules. Unresolved or malformed
checks have no effect on trust.

### Artifact

```text
F|id|hash|media_type|location|label
```

Example:

```text
F|f1|sha256:91ab4f|text/plain|blob://91ab4f|session.go
```

Large content must be stored externally and referenced through artifacts.

### Summary

```text
S|id|exploration|scope|text
```

Scopes:

```text
current
final
handoff
checkpoint
```

Example:

```text
S|s1|e1|final|Refresh failures are caused by non-atomic token rotation
```

### Next action

```text
N|id|exploration|basis|text|status
```

Statuses:

```text
open
done
cancelled
```

Example:

```text
N|n1|e1|c1|Add a concurrent refresh integration test|open
```

### Entity

```text
X|id|type|name|canonical_key
```

Example:

```text
X|x1|file|auth/session.go|repo:auth/session.go
X|x2|struct|Task|sym:pkg/task.Task
```

An `X` entity gives a path, service, or symbol a stable identity. When the entity
is a language symbol, set its `canonical_key` to a `sym:` reference (Section 6),
for example `sym:pkg/task.Task`. A `sym:` reference elsewhere in the document
that matches that canonical key then resolves to this entity, so symbol identity
and symbol references share one mechanism instead of duplicating the symbol
string. The `aekf hints` tool reports symbols cited repeatedly through `sym:`
that are not yet owned by an `X` entity, so they can be promoted.

X may also name a **work-graph item** (AEKF/2), so knowledge links to the work it
informs rather than only to code: set `type` to `plan`, `wave`, or `task` and
`canonical_key` to the item's slug, alias, or id. A consumer turns each such
entity into an edge from the document to that work item — how an exploration
records the plan or task it belongs to. `X` types outside the recognised set are
accepted with a warning, so the vocabulary can grow without invalidating a
document.

## 5.1 Optional trailing fields

Every core record may carry zero or more optional trailing fields after its
required schema fields. Each trailing field is one of:

* a bare ISO-8601 UTC timestamp, which is shorthand for the `at` tag, or
* a `key=value` tag drawn from the set below.

```text
at      ISO-8601 UTC timestamp, e.g. 20260715T102201Z
topic   grouping label for the record, e.g. topic=lifecycle; may repeat
sev     impact of an O, H, or C record: info, warn, low, medium, high, critical
prio    urgency of a D or N record: a positive integer, e.g. prio=1
rationale  free-text reasoning for a D record (also allowed on H and C)
tokens  cost of producing a record, in tokens: a non-negative integer
subject id of the @subject a record is about, e.g. subject=caphsule
answer     on a Q record, a reference to the record that answers it
provenance snapshot origin: the source-log record id (Section 8.1, 8.3)
stale_after  absolute UTC deadline on O, H, C, or D: at or after it the record is stale (Section 8.2)
```

Trailing fields let a writer attach ordering, grouping, impact, cost, and
answer links without minting extra records. A bare timestamp keeps the common
`at` case compact:

```text
A|a1|e1|inspect|src1|auth/session.go|done|20260715T102201Z
O|o1|e1|a1|f1#L88-L121|Token persistence occurs after rotation|20260715T102204Z|topic=session|sev=high
Q|q1|e1|Why does refresh fail intermittently?|answered|answer=c1
```

Rules:

* Trailing fields are optional and may appear on any core record type.
* A bare (non `key=value`) trailing field must be a valid ISO-8601 UTC
  timestamp and is interpreted as `at`.
* `at` must be a valid ISO-8601 UTC timestamp. On an `E` record `at` is the end
  time of the exploration and should not precede `started_at`. A `verifies`
  relation requires exactly one valid `at` timestamp (Section 5, Section 8.3).
* `sev` is meaningful only on `O`, `H`, and `C`. It records impact, which is
  distinct from `confidence` (certainty). A trivial certain fact and a critical
  certain fact differ in `sev`, not `confidence`.
* `prio` is meaningful only on `D` and `N`. Its value is a positive integer
  ranking urgency, with `prio=1` most urgent. `prio` ranks actions the way `sev`
  ranks facts; using it elsewhere is a warning.
* `rationale` is free-text reasoning for a decision. It is meaningful on a `D`
  record, where it records *why* the decision was taken separately from the
  record's `text` and its evidence `basis`; it is also allowed on `H` and `C`.
  It is escaped like any field (Section 2).
* `tokens` records the cost of producing a record, in tokens. Its value is a
  non-negative integer, and it is allowed on any record type. Summing it over a
  document gives the production cost of that knowledge, which a consumer can
  compare against the replay tokens it saves (Section 10). It is distinct from
  transport-level usage an append call may report.
* `topic` is a grouping label. It MAY be repeated, so a record can belong to
  several topics at once. When the document declares topics with
  `@def|topic|name|...` (Section 4), each `topic` value outside the declared set
  is a warning; with no declarations any label is accepted.
* `subject` attributes a record to a declared `@subject` (Section 4). Its value
  must match a declared subject id; a value with no matching `@subject`, or any
  `subject` tag in a document that declares none, is a warning. With a single
  declared subject the tag may be omitted and defaults to that subject.
* `answer` is meaningful only on `Q`; its value is a reference (Section 6).
* `provenance` names the originating record id in the source log identified by
  `@snapshot`. Required on every retained data record in a snapshot document
  except where provenance is implicit: a merged snapshot (Section 8.4) may
  omit the tag on a record whose namespaced id names a `@merge` agent — the
  value then defaults to the record's own id (Section 8.3). Invalid or
  missing `provenance` where it is required is an error. Outside a snapshot
  the tag is ignored (warning if present).
* `stale_after` is meaningful only on `O`, `H`, `C`, and `D`. Its value
  is an absolute UTC instant in the existing AEKF timestamp syntax
  (`YYYYMMDDTHHMMSSZ` preferred, RFC3339 UTC accepted). Writers emit at most
  one tag. At `now >= stale_after` the record is stale with cause `expired`
  (Section 8.2). A malformed or repeated value leaves freshness unresolved and
  the record is treated conservatively as stale; a misplaced tag is ignored
  for freshness. Each of these warns so existing documents stay valid.
* An unrecognized tag key is allowed but should be treated as a warning, so the
  format stays forward compatible with new tags.
* Tags are advisory metadata except `provenance` on snapshot records, which
  validators and consumers MUST use for trust. Other tags are for ordering,
  grouping, impact ranking, and replay (see Section 10).

## 5.2 Terse action records

Action records dominate a long exploration log by count, and in practice they
are highly repetitive: the `exploration`, `source`, and `status` fields are
near constant across a run while only the `id`, `verb`, and `target` vary.
Spending tokens on the constant fields once per action is wasteful. A terse
action record omits them and lets the parser fill them in.

A terse action is a single token beginning with the reserved sigil `¤` (U+00A4
CURRENCY SIGN) glued to the id, followed by the verb and an optional target:

```text
¤<id>|<verb>|<target>
```

An optional fourth field overrides the status. So `¤a5|inspect|apps/server/src/bin.ts`
is equivalent to:

```text
A|a5|e1|inspect|src1|apps/server/src/bin.ts|done
```

Expansion fills the omitted fields deterministically:

* `exploration` is the id of the nearest preceding `E` record in document order.
* `source` is the document default source: the value of `@def|default|source|<id>`
  if present, otherwise the sole declared source when exactly one
  `@def|source|...` exists, otherwise empty.
* `status` is the optional fourth field, or `done` when omitted.

A terse action expands to an ordinary `A` record, so it keeps a real `id` and
can be referenced like any action (an `O` cites it through its `action` field).
It is not a new record type in the data model; it is a compact spelling of `A`.
The sigil is reserved: a data line must not otherwise begin with `¤`. Because a
terse action carries no explicit exploration or source, a validator warns when
no preceding `E` exists and hints when no default source resolves, since the
expansion would then leave those fields empty. Use the full `A` form whenever a
different source, an explicit exploration, or any non-default field is needed.

The sigil was chosen to stay compact under common byte-pair encodings and
to effectively never begin an exploration line, so it cannot be confused with a
path, an identifier, or ordinary prose. Rewriting repeated full action records
in terse form removes their constant fields with no loss of information; the
current measured token comparison is in
[bench/results/tokens.json](bench/results/tokens.json).

## 6. References

A field may reference:

```text
record
record fragment
multiple records
external location
```

Examples:

```text
o1
f1#L10-L30
f2#bytes=100-400
x1#L24-L44
o1,o4,o7
loc:auth/session.go#L88-L121
sym:phpruntime.VariantMismatchError
repo://host/project@rev/path
```

Any record id may carry a fragment, including an `X` entity id. When a source
file is cited repeatedly, promote it to a single `X` entity and reference it by
fragment (for example `x1#L24-L44`) so the path is stored once instead of on
every citation; reserve inline `loc:` for files cited only once or twice. The
`aekf hints` tool reports paths cited often enough to be worth promoting. In a
document with two or more `@subject` directives, the tool groups citations by
`(subject, path)`, so a repo-relative path shared by two subjects (for example
`README.md`) yields one promotion hint per subject instead of a merged count.

Reference fragments follow a canonical grammar so producers agree on the common
forms:

```text
#Lstart          a single line, e.g. #L88
#Lstart-Lend     a line range, e.g. #L88-L121
#bytes=start-end a byte range, e.g. #bytes=100-400
#symbol=name     a named language symbol, e.g. #symbol=Handler
```

A fragment that begins `L<digit>` or `bytes=` must match the grammar above; a
malformed one (for example `#L42-83` or `#bytes=100`) is a warning. Any other
fragment shape is treated as a source-specific extension and is accepted as-is,
so producers may define additional fragment schemes without breaking validation.

### External references

A reference is *external* when it is scheme-qualified, that is it begins with a
URI scheme followed by `:` (for example `loc:`, `repo://`, `https://`). External
references point outside the document and are not required to resolve to a
record identifier; validators must not flag them as unresolved.

The `loc:` scheme is the recommended lightweight way to cite a source location
inline, for example `loc:path/to/file#L10-L30`, when a full `F` artifact record
is unnecessary. Reserve `F` for content that genuinely needs a hash and a
retrievable blob location.

#### Path roots

A document that cites many files under a common directory may declare a *path
root* to abbreviate the shared prefix:

```text
@def|root|srv|apps/server/src
```

A `loc:` reference whose first `/`-separated segment matches a declared root id
expands to the full path: `loc:srv/orchestration/Engine.ts` resolves to
`loc:apps/server/src/orchestration/Engine.ts`. Roots are opt-in and expand only
inside `loc:` references; a document that declares none is unchanged, and a
`loc:` whose first segment is not a declared root is left literal. The root value
must be non-empty. Roots are chosen so their id does not collide with a real
first path segment the document also cites literally; when a root is declared,
its id always wins.

The `aekf hints` tool reports `root:` abbreviation candidates: directory
prefixes shared by several `loc:` citations, which the citation-count promotion
hint cannot see because each full path may be cited only once. Path roots trade
a small fixed directive cost for a shorter, more readable citation; the byte
saving grows with citation frequency and prefix depth, though a subword
tokenizer already compresses repeated path segments, so the token saving is
usually smaller than the byte saving.

The `sym:` scheme cites a language symbol by name, for example
`sym:phpruntime.VariantMismatchError`. Unlike `loc:`, a symbol reference does not
name a line range, so it stays stable when code moves within a file. It is
external like other schemes and is resolvable only by tools that maintain a
symbol index; validators must not flag it as unresolved.

A symbol worth citing more than once or twice should be promoted to an `X`
entity whose `canonical_key` is that `sym:` reference (Section 5, Entity),
mirroring the `loc:`-to-`X` promotion for source paths. The division of labor is:
use a bare `sym:` reference for a one-off symbol citation, and an `X` entity with
a `sym:` canonical key when a symbol has an identity worth naming or is cited
repeatedly. A `sym:` reference that matches a declared `X` canonical key resolves
to that entity.

### Inherited observation locations

An observation frequently cites the exact location its action just named: the
action targets `apps/server/src/bin.ts`, and the observation's evidence is
`loc:apps/server/src/bin.ts#L1-L15`. Restating the path spends tokens on a value
the observation already points at through its `action` field. An observation may
instead give a *bare fragment* as its evidence, and the parser fills in the path
from the cited action's target:

```text
A|a5|e1|inspect|src1|apps/server/src/bin.ts|done
O|o6|e1|a5|#L1-L15|The entry builds an Effect CLI
```

Here `#L1-L15` expands to evidence `loc:apps/server/src/bin.ts#L1-L15`. Evidence
that begins with `#` always means "inherit the cited action's target path and
append this fragment"; a bare fragment is otherwise meaningless, so the form is
unambiguous. Inheritance runs after terse-action expansion, so a bare fragment
resolves against either a full or a terse action. The path is only inherited, not
stored, so token accounting reflects the compact source. Use a full `loc:`
reference whenever the observation is about a different file than its action
touched, or when there is no action to inherit from. A validator warns when an
observation's evidence stays a bare fragment because its action has no resolvable
target (Section 11).

## 7. Confidence

Confidence is a decimal from `0` to `1`, or empty.

Recommended interpretation:

```text
0.00-0.39  weak
0.40-0.69  plausible
0.70-0.89  strong
0.90-1.00  highly supported
(empty)    unspecified, treated as asserted
```

An empty confidence field is valid and means the writer asserts the record
without attaching a probability. Prefer an empty confidence over inventing a
number such as `1.0` for a structural fact that is simply true.

Confidence does not replace evidence.

## 8. Append-Only Rules

Existing records must not be modified.

Corrections are represented using new records.

Example:

```text
C|c1|e1|o1|The timeout is caused by DNS|0.81|current
C|c2|e1|o2,o3|The timeout is caused by connection pool exhaustion|0.96|current
R|r2|c2|supersedes|c1|1
```

Consumers should treat superseded records as historical.

## 8.1 Compaction and retention

Append-only logs grow without bound. AEKF defines an optional compaction
process that produces a smaller, semantically equivalent document without
violating the append-only contract of the original log.

Compaction is a separate operation that reads a source log and writes a **new**
document. It never edits records in place.

### Snapshot

A compacted document is a snapshot. It is identified by a directive:

```text
@snapshot|source_id|created_at|through
```

* `source_id` identifies the original log.
* `created_at` is the ISO-8601 UTC time the snapshot was produced.
* `through` is the identifier of the last source record included.

Example:

```text
@snapshot|log-9f2|20260715T110000Z|s1
```

### Retired records

A snapshot may collapse the bodies of records the correction chain retired.
When it does, it MUST declare the collapsed ids so a retained relation can still
cite them and a reader can see the omission was deliberate:

```text
@retired|id,id,...
```

* `id` is a record identifier that was present in the source log and whose body
  is absent from the snapshot. Ids are comma-separated, in any order.
* `@retired` is valid only alongside `@snapshot` and appears at most once, among
  the header directives. It is omitted when nothing was retired; an empty list
  is invalid.
* A retained `R` `source`/`target`, `evidence`, or `basis` field MAY cite a
  retired id. Such a cite resolves to the retired set, not to a retained record,
  and is not a dangling reference (Section 8.1 Integrity, Section 11).
* An id MUST NOT be both present as a retained data record and listed in
  `@retired`. A retired id never satisfies coverage a retained record provides,
  and `@retired` does not waive `provenance=` for retained records (Section
  8.3).

Example:

```text
@aekf|1
@snapshot|log-9f2|20260715T110000Z|c2
@retired|o5,c1
R|r9|c2|supersedes|c1|1
```

Here `c1`'s body is gone but the `supersedes` relation still resolves.

### Retention rules

A compactor may omit a record from the snapshot only when omission does not
change the meaning of the retained set. Recommended rules:

* Retain all `current` claims, `accepted` and `implemented` decisions, and
  `open` next actions.
* Retain the latest `final` or `handoff` summary per exploration.
* Retain entities and artifacts still referenced by retained records.
* Retain `@fingerprint` / `@fingerprints` entries whose subject and path are
  still cited by a kept record. Unreferenced fingerprint entries MAY be
  dropped (the default for merge/snapshot). `-keep-fingerprints` retains
  every fingerprint. Retain enough `@subject` lines to resolve those
  fingerprints and `subject=` tags.
* A record superseded via a `supersedes` relation may be dropped together with
  that relation, provided nothing else references it.
* Observations and actions may be dropped once every claim they support is
  itself dropped or is backed by other retained evidence.
* Discarded questions, rejected hypotheses, and cancelled next actions may be
  dropped.

Every retained data record in the snapshot MUST carry `provenance=<source
record id>` (Section 8.3) unless the record has **implicit provenance**: a
merged snapshot (Section 8.4) that preserves the source ids may omit the tag
on a record whose namespaced id is `agent.local` where `agent` is one of the
`@merge` agents — the provenance defaults to that record's own id. Explicit
`provenance=` remains required whenever the record id was rewritten (the
source record id no longer equals the output record id, for example `log.c2`
kept as `c2`) or when the document has `@snapshot` without `@merge`. The
source record id is the identifier in the original log; it may equal the
snapshot record id when ids are preserved.

### Dropped-record comment block

A snapshot writer MAY append an optional trailing comment block that records
what the default retention policy dropped, so a reader can see the compaction
was deliberate rather than lossy by accident. The block is advisory:
comment lines never affect validity, and a snapshot without the block is as
valid as one with it.

Each line groups dropped record ids by the reason the policy dropped them:

```text
# dropped superseded: log.c1
# dropped rejected: log.h2,log.d3
# dropped cancelled: log.n4
# dropped unreferenced: log.o5,log.a6,log.f7
```

Reason labels are `superseded` (dropped with its `supersedes` relation,
nothing else references it), `rejected` (rejected hypotheses, disputed or
rejected decisions), `cancelled` (cancelled next actions), and
`unreferenced` (discarded questions and any evidence/entity/artifact dropped
only because nothing retained references it). Writers SHOULD emit the block
sorted by reason label, then by source id; ids within a line are sorted.
Reasons are advisory labels — a consumer must not rely on their exact
wording.

### Keep list

Compaction options may carry a **keep list** of record types that the default
policy would otherwise drop when unreferenced. A record whose type is on the
keep list is retained even when no retained record references it. Example:
keeping `Q` preserves open and discarded questions as context, and keeping
`X` preserves entities so identity rows survive even after their last citation
disappears.

The keep list does not relax the other rules: a kept row still needs a valid
`provenance=` in a snapshot (Section 8.3), and retained-closure still applies —
if a kept record references a dropped record the reference must resolve to a
retained superseding record or the referenced record is retained too (Section
8.1 Integrity). Keeping a type never requires inventing provenance or keeping
records the source log did not contain.

### Retention summary and explain

The merge/snapshot operation reports a **retention summary**: how many records
were kept and dropped, grouped by type, and how many were dropped by each
reason. The summary is metadata about the write, not part of the output
document: the CLI prints it to stderr (and in `-json` output), and the MCP
`memory_merge` tool returns it in its result. A human-facing summary reads:

```text
kept 14 (C 5, D 2, N 2, O 1, R 3, S 1); dropped 6 (superseded 1, rejected 2, cancelled 1, unreferenced 2)
```

An **explain mode** (`-explain`) lists the per-record decision instead of (or
in addition to) the counts: for each dropped record, its reason; for each
kept record, the rule that retained it (status, latest summary, closure, or
keep list). Explain is diagnostic only and never changes the output.

### Integrity

A compactor must not produce dangling references. If a retained record
references a dropped record, either the referenced record is retained, the
reference is rewritten to a retained superseding record, or the dropped id is
declared in `@retired` (above). A snapshot must pass the same validation rules
as any AEKF document (Section 11), including snapshot provenance (Section 8.3).

The original log should be archived rather than deleted where an audit trail is
required. Snapshots are for context generation and active use, not for erasing
history.

## 8.2 Staleness

Staleness is a **computed** property. It is never written onto an existing
line (Section 8). The engine in package `aekf/stale` compares the live tree
to `@fingerprint` lines and walks relations. Query results may label a
record `fresh`, `stale`, or `reverified`. Those labels are not record
statuses.

### Changed paths (union of git and fingerprints)

For each subject the engine runs two change detectors against the live tree:

* **Git detector.** When the subject's directory is a local git working tree
  (URI resolution, or `SubjectDirs`), a path is changed when it appears in
  `git diff <subject.version>..<compare>` (`compare` defaults to `HEAD`).
* **Fingerprint detector.** Runs for every subject unless `Config.PinOnly`
  keeps only the git detector inside a git working tree. SHA-256 of the file
  on disk is compared to the latest `@fingerprint` for that subject and path
  that **precedes** the record (a later fingerprint does not silently clear
  older rows). A path is changed when the digest differs, or when the file
  no longer exists on disk.

A **changed path** is one that either detector fires on. When the subject's
directory is not a git working tree only the fingerprint detector can fire.
The reported cause is per path: `git`, `fingerprint`, or `both` when both
detectors fire on the same path. The git detector is an addition, not a
replacement: a path that still matches its pinned bytes can still be changed
because the working tree moved on to a new revision.

`Config.PinOnly` (CLI `-pin-only`) reproduces pure git-pin semantics for
subjects whose directory is a git working tree: only the git detector runs
and the fingerprint detector is skipped, exactly as before the union. Subjects
outside a git working tree still use fingerprints, because no git pin exists
there. The human report prints the active mode: `git+fingerprint`, `git pin
only`, or `fingerprint only`.

### Direct hits

A record is a **direct hit** when it cites a changed path:

* an `A` whose `target` is that path
* an `O` whose `evidence` is a `loc:` of that path, a fragment on an `F`/`X`
  that names that path, or a bare fragment inherited from such an action
* an `F` or `X` whose location or identity is that path
* a `@fingerprint` line for that path (the pin itself is the baseline, not
  stale; newer mismatched bytes are the change)

### Expiry

An `O`, `H`, `C`, or `D` record may carry a `stale_after` trailing tag
(Section 5.1). One evaluation takes one UTC clock sample
(`stale.Config.Now`, defaulting to the current time). When
`now >= stale_after` the record is a direct hit and is stale with cause
`expired`; from there it propagates through the same `supports`,
`derived_from`, and `evidence`/`basis` paths as a changed path. A malformed
or repeated `stale_after` on a supported record has unresolved freshness and
is also treated as a direct hit, so it is never fresh; a misplaced tag is
ignored for freshness. Reports list these ids in `stale.Report.Expired`.

Expiry participates in the union of freshness causes. A fresh `reverifies`
source clears an expired target as it clears file drift. To revise an elapsed
deadline, append a replacement record and a `supersedes` edge. The freshness
cache key records the earliest future deadline the evaluation depends on, and
the key stops matching at that instant, so a cached fresh label cannot
outlive its deadline. Records without `stale_after` keep the existing
freshness behavior.

### Propagation

From each direct hit, mark **propagated stale** along:

* `R` edges of type `supports`: stale source ⇒ stale target (evidence no
  longer underpins the conclusion)
* `R` edges of type `derived_from`: stale target ⇒ stale source (the derived
  record depends on the foundation)
* `evidence` and `basis` fields that cite a stale record, even when no `R`
  row exists

Walk until a fixpoint. Cycles must not loop forever; a record is stale if any
path from a direct hit reaches it.

`contradicts` and `supersedes` do not propagate staleness. A superseded
record is historical; a contradicting record is independent evidence.

### Clearing stale: `reverifies` and re-pinning

Appending a new observation of the file (and a new `@fingerprint` when the
digest changed) does not by itself clear old records. Writers MUST also emit:

```text
R|r9|o9|reverifies|o1|
```

`reverifies`: the source is the new check; the target is the earlier record.
After a valid `reverifies` edge whose source is **fresh** (its cited path
matches the latest fingerprint), the target is **reverified** rather than
stale, and propagation that existed **only** through that target is
recomputed. A record that still has another stale support stays stale.

**Subject re-pinning.** `@subject` ids are unique and lines are append-only, so
a new repository revision is a **new** `@subject` id plus new fingerprints:

```text
@subject|auth-v2|abc123|repo://example/auth
@fingerprint|auth-v2|auth/session.go|sha256:...
```

Records tagged `subject=auth` stay bound to the old pin. Relative to
`auth-v2` they are stale until new work (and `reverifies` edges) ties them
to the new subject. Do not edit the old `@subject` line.

## 8.3 Trust

Hard rules (errors), independent of computed staleness:

* A `C` with status `current` and an empty `evidence` field is invalid. A
  current claim must cite at least one record or scheme-qualified evidence
  reference.
* A document that contains `@snapshot` is a snapshot. Every retained data
  record (not comments, not directives) MUST carry a `provenance=` tag whose
  value is the originating record id in the source log named by
  `@snapshot`'s `source_id`. A missing, empty, or unresolved provenance in a
  snapshot is an error. The one exception is **implicit provenance** on a
  merged snapshot (Section 8.4): a kept record whose namespaced id is
  `agent.local`, with `agent` listed on the `@merge` line, may omit
  `provenance=` because it defaults to the record's own id (the merge
  preserved the source ids). Explicit `provenance=` is still required when
  the output id was rewritten from the source id (for example `log.c2` kept
  as `c2`) or when the document has `@snapshot` without `@merge`.
* Compaction MUST copy or emit `provenance=` for each kept record unless
  provenance is implicit as defined above. It MUST NOT invent evidence.
  Dropping an evidence record that a retained current claim still needs is
  invalid (Section 8.1 Integrity).

These rules exist so a merged or compacted memory cannot present an
unattributed current conclusion as trusted fact.

### Actors and verification

An actor is an identity declared with `@def|agent|id|value`. A value beginning
with `human:`, `team:`, or `process:` identifies a person, team, or automated
process respectively; other values identify agents. A writer using a reserved
prefix supplies a nonempty identity after the colon. The declaration remains a
valid legacy agent declaration even when its value is unsuitable as a verifier.

An `R` of type `verifies` records a check of one `O`, `H`, `C`, or `D`. Its
source is one bare declared actor ID and its target is one whole record ID. It
requires exactly one valid trailing `at` timestamp, written bare or as `at=`.
The journal exemption applies only to the source of a `verifies` edge; the row
id, target, and all other record references follow journal rules. Unresolved or
malformed checks have no effect on trust. Inside a journal an unresolved
cross-agent target waits for merge as an `info` cross-agent reference, like
other cross-agent citations.

Use the target ID's namespace to resolve its author. For a bare target, use the
referenced exploration's `E.agent` when available. Compare the resolved author
and verifier by actor ID or exact declared identity value, so an alias cannot
turn a self-check into independent review. A self-check can be recorded for
history, but gives no tier and produces a lint warning (`verification`). A check
with an unknown author also gives no tier because independence cannot be
established.

A verification at or after the target's `at` is current. If the target has no
`at`, comparison against a creation time is skipped. Future checks relative to
the evaluation clock, checks before the target's creation, and checks of a
superseded record when evaluating its replacement do not contribute. The tier
for a particular record follows the highest eligible check.

| Eligible checks | Computed tier |
| --- | --- |
| none | `unverified` |
| one or more from agents, teams, or processes | `machine-confirmed` |
| at least one from a human | `human-reviewed` |

A fresh verification adds a tier, never freshness: a verified record that
becomes stale is reported as `unverified`. Tiers are advisory and computed at
read time from the log's declarations; a trust tier carries no authentication
guarantee or access rights. Verification leaves freshness transitions to the
existing re-verification mechanism (`reverifies`, Section 8.2). The pure
library function `aekf.TrustTiers(doc, staleIDs, now)` computes tiers without
importing `aekf/stale`.

## 8.4 Journals and merge

### Journal document

A journal is one agent's AEKF file, identified by `@journal|agent_id`
(Section 4). Validity on top of Section 11:

* Exactly one `@journal`, and its `agent_id` is a declared agent.
* Every record id is namespaced `agent_id.local`.
* Every `E.agent` equals `agent_id`.
* Cited paths have `@fingerprint` coverage (error if missing).
* The file is append-only for that agent. Other agents never write it.

### Merge

Merge reads one or more journals (optionally plus a previous merge document)
and writes a new file. Inputs are not modified.

**Deterministic record order.** Data records (not comments, not directives)
are sorted by:

1. **Timestamp** — trailing `at` (including a bare timestamp field) if
   present; else `E.started_at` for explorations; else the previous data
   record's timestamp in the **same source journal** (inherited clock);
   else empty (sorts before any dated record, and the merger warns).
   Compare as ISO-8601 UTC strings.
2. **Agent id** — the namespace prefix of the record id (lexicographic).
3. **Line** — 1-based line number of that record in its source journal.

Equal keys are impossible once (3) is included. The merge writer MUST emit
data records in this order so byte-identical inputs yield a byte-identical
body (aside from the `@merge` `created_at` and header directive order).

**Header of the merge output.**

* `@aekf|2` (a reader also accepts `@aekf|1`)
* `@merge|created_at|sorted-agent-ids`
* Union of `@def`, `@subject`, and `@fingerprint` lines. Same
  namespace+id with different values is an error. Emit defs then subjects
  then fingerprints, each group sorted by their fields lexicographically.
* No `@journal`.

**Merged-snapshot validity.** If the output also has `@snapshot`, it is a
merged snapshot: Section 8.1 retention plus Section 8.3 provenance on every
kept data record. Because a merge preserves the journal namespaced ids, a
kept record whose id is `agent.local` with `agent` listed on the `@merge`
line has **implicit provenance**: its own id is the source id, so
`provenance=` may be omitted (Section 8.3). When the merge (or a later
compaction) rewrote the id from the source id, `provenance=` is required
and names the namespaced id in the source journal. A merge that is **not**
compacted keeps every input data record and does not require `provenance=`
(the namespaced ids already identify origin). Either form MUST pass Section
11, including unique full ids, current-claim evidence, and resolving
cross-agent references.

Cross-journal references (`g2.c1` citing `g1.o1`) are valid only in a merge
(or later index); they are unresolved inside a single journal. A journal may
be linted against its sibling journals with `aekf lint -with` so those cites
resolve without merging (Section 11); without siblings a cross-agent cite is
`info`, not a warning, because a merge resolves it.

The engine in package `aekf/journal` opens per-agent files, allocates
`agent.local` ids, merges N journals (plus optional previous merge
documents) into a new file, and emits snapshots using these retention
rules. It never rewrites an input line.

## 9. Canonicalization

Writers should:

* Use short factual statements
* Avoid duplicate observations
* Reuse existing entities
* Use controlled relation names
* Reference evidence instead of copying it
* Store large outputs once
* Avoid conversational filler
* Separate facts from inference
* Store only one semantic claim per record

Bad (invalid: current claim, empty evidence):

```text
C|c1|e1||It seems like maybe the database could possibly be having issues|0.52|current
```

Good:

```text
H|h1|e1|o2|Database connection exhaustion causes the timeout|0.52|open
```

### 9.1 Choosing between observation, hypothesis, and claim

`O`, `H`, and `C` overlap in practice. Use this decision procedure:

* Record an `O` when the statement is directly supported by a cited evidence
  fragment and involves no reasoning step (for example a counted or quoted fact).
* Record an `H` when the statement adds a reasoning step and is not yet
  confirmed. A hypothesis is a candidate explanation.
* Record a `C` when the statement is a conclusion the writer asserts as current,
  backed by one or more observations or supported hypotheses.

When a statement could be either an `O` or a `C` and a direct evidence fragment
exists, prefer `O`; promote it to a `C` only once it is an asserted conclusion
that other records depend on.

### 9.2 Artifacts versus entities

`F` and `X` can both describe a file, so keep their roles distinct:

* `X` is the stable identity of a thing: a file path, a service, a symbol. It
  persists across versions and is what other records refer to conceptually.
* `F` is a specific retrievable content snapshot of a thing: it carries a hash
  and a blob location. Use `F` when a consumer must fetch exact bytes.

Link a snapshot to its identity with a relation, for example
`R|r1|f1|derived_from|x1|1`, or share a canonical key. For a plain source
citation that needs neither bytes nor a stable node, prefer an inline `loc:`
external reference (Section 6) over minting an `F`.

The `F.hash` and `F.location` fields are implementation defined. A producer
should document its hash scheme (what bytes are hashed) and its `location` URI
scheme so consumers can resolve artifacts deterministically.

### 9.3 Streaming logs versus compiled snapshots

AEKF is used in two modes:

* A streaming log is written live as an exploration proceeds. It relies on
  append-only corrections, `supersedes` relations, per-record `at` timestamps,
  and eventual `@snapshot` compaction.
* A compiled snapshot is written retrospectively to summarize a finished
  exploration. It is typically clean, ordered, and free of supersessions; empty
  confidence and `sev` tags are natural here.

A document should not be penalized for omitting streaming-only machinery when it
is a compiled snapshot, nor for interleaving records when it is a live log.

### 9.4 Risk registers

A risk register is a recurring output of exploration, and AEKF encodes it by
convention rather than with a dedicated record type. The canonical pattern is:

* a risk or open concern is an `H` (hypothesis) record. Its `sev` tag ranks
  impact and its `confidence` records certainty, so a likely-but-minor risk and
  an unlikely-but-critical one are distinguishable.
* a follow-up is an `N` (next action) record. Its `prio` tag ranks urgency.
* an unresolved question is a `Q` record whose status is still `open`.

Because this mapping is fixed, a consumer can extract a deterministic risk
register: collect `H` records ordered by `sev`, `N` records ordered by `prio`,
and open `Q` records. The `aekf risks` tool performs exactly this extraction.

### 9.5 Terse record bodies

Once a subword tokenizer is in play, the token cost of a document concentrates in
its prose bodies rather than in its structure. Path citations, ids, relations,
and entities are already compact and compress well; the natural-language text of
`O`, `C`, `H`, `Q`, and `N` records is where most tokens are spent. The lever for
a leaner document is therefore prose density, not more structural abbreviation.

Write record bodies telegraphically:

* Drop articles and filler where meaning survives ("server is event sourced"
  rather than "the server is an event sourced system").
* Prefer `X = Y` and `X -> Y` shorthand over full sentences when stating an
  identity or a flow.
* State one fact per record and lean on `R` relations to connect records instead
  of restating context inside each body.
* Keep a `C` short: it is a conclusion that links its supporting `O` and `H`
  records by id, so it need not re-describe them.

This is a style guideline, not a validity rule. A record that carries genuinely
irreducible detail should keep it. To make verbose bodies easy to find, `aekf
lint` emits an advisory `terse` hint (severity `info`, never blocking) for an
`O`, `C`, `H`, `Q`, or `N` record whose body exceeds an approximate token
threshold, and `aekf tokens -top N` lists the heaviest records directly.

## 10. Ordering

Records should normally appear in event order.

Recommended order:

```text
E
Q
A
F
O
H
C
R
D
N
S
```

Consumers must not depend on physical ordering for correctness.

## 11. Validation

A valid document must satisfy:

* First non-comment line is `@aekf|1` or `@aekf|2`
* Every record matches its schema
* Field count per line is at least the schema requirement, and every optional
  trailing field is a valid metadata field (Section 2, Section 5.1)
* A `C` with status `current` has a non-empty evidence field (Section 8.3)
* Every identifier is unique; namespaced ids follow `agent.local` (Section 3);
  journals require namespaced ids; a bare id MUST NOT collide with the local
  part of a namespaced id in the same document
* Every reference resolves to a known identifier or is a scheme-qualified
  external reference (Section 6)
* Confidence values are between `0` and `1`, or empty (Section 7)
* Status values belong to the record type
* Required fields are present
* Any `at` timestamp is a valid ISO-8601 UTC value, any `sev` tag is a defined
  severity, any `prio` tag is a positive integer, any `tokens` tag is a
  non-negative integer, any `rationale` tag is non-empty, and any `topic` tag is
  non-empty; each `topic` outside a declared `@def|topic` vocabulary warns, and a
  malformed canonical reference fragment warns (Section 5.1, Section 6)
* A `@schema` directive is present for every non-canonical or modified record
  type (Section 4)
* A terse action record (Section 5.2) expands to a valid `A`; a validator warns
  when it has no preceding `E` and hints when no default source resolves
* An observation with bare-fragment evidence (Section 6) inherits its action's
  target path; a validator warns when the evidence stays a bare fragment because
  the cited action has no resolvable target
* `@subject`, `@snapshot`, `@retired`, `@fingerprint`, `@fingerprints`,
  `@journal`, and `@merge` directives carry the required argument count and
  placement rules; every `@subject` id
  is unique; a `subject` tag resolves to a declared subject; a
  fingerprint's `subject_id` resolves to a `@subject` declared earlier, and
  its digest is a SHA-256 hex string; a `@fingerprints` batch is validated
  entry by entry as its own `@fingerprint` lines (each entry matches
  `path=sha256` with path and digest valid); a `@journal` agent is a
  declared agent and all record ids use that prefix; a `@merge` agent list
  is sorted and duplicate-free; a `@retired` list appears only with
  `@snapshot`, names well-formed ids, and names no retained data record
  (Section 4, Section 5.1, Section 8.1, Section 8.4)
* A snapshot document (`@snapshot` present) attaches a valid `provenance=`
  tag to every data record (Section 8.3), except records with implicit
  provenance on a merged snapshot whose namespaced id is `agent.local` with
  `agent` on the `@merge` line
* A `verifies` relation names one bare declared actor ID as its source, one
  existing whole `O`, `H`, `C`, or `D` record id as its target, and carries
  exactly one valid `at` timestamp; in a journal only that source may be a bare
  declared actor ID (Section 5, Section 8.3). An invalid verification event is
  an error (`verification` or `timestamp`); a self-check warns
  (`verification`)
* Only defined escape sequences appear, and escaping is valid (Section 2)

A snapshot document (Section 8.1) must additionally satisfy all rules above and
contain no dangling references after compaction.

Forward references are allowed.

**Reference severity in journals.** Inside a `@journal` document a namespaced
reference to a *different declared agent* (for example `g2.c1` citing
`g1.c1`) is expected to resolve only after a merge (Section 8.4). A linter
reports such an unresolved cross-agent cite as `info` (`ref-cross-agent`),
not `warning`, because
the id is well formed and its target journal may simply not be linted in the
same invocation. An unresolved reference to the journal's own agent, or a bare
id (invalid in a journal by Section 3), keeps the normal severity.

**Sibling resolution (`aekf lint -with`).** `aekf lint` accepts `-with FILE...`
to lint one or more documents against a common identifier set: the ids of the
`-with` siblings are added to the resolvable set for each linted file. This
lets a journal's cross-agent cites resolve at lint time without merging —
citing `g1.c1` in `g2`'s journal is `info` when `g1`'s journal is not
provided, and silent (resolved) when it is passed via `-with`. Siblings are
read-only context; they are validated themselves but their issues are not
reported for the linted file, and they never cause edits.

A validator reports issues at three severities. An `error` makes the document
invalid. A `warning` flags a suspicious but non-fatal condition. An `info` hint
is purely advisory, such as the `terse` prose-density nudge (Section 9.5) or a
cross-agent cite that a merge will resolve; it never affects validity or exit
status.

## 12. Complete Example

Minimal two-journal listing (below). A dogfooded loop against this repository
is `examples/memory-loop-g1.aekf` + `examples/memory-loop-g2.aekf`, merged to
`examples/memory-loop.aekf` (snapshot; implicit provenance on kept
namespaced ids). Field notes record
index, query, render, and stale after the subject tree moved.

Journal for agent `g1` (namespaced ids, fingerprint, `@journal`):

```text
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

Journal for agent `g2` (later timestamp so merge sorts it after `g1`):

```text
@aekf|1
@journal|g2
@def|agent|g2|reviewer
@def|source|src1|repository
@subject|auth|rev1|repo://example/auth

E|g2.e1|g2|20260715T103000Z|open|Review the refresh finding
C|g2.c1|g2.e1|g1.c1|Reviewer agrees rotation is the cause|0.91|current|20260715T103100Z
R|g2.r1|g2.c1|supports|g1.c1|0.9|20260715T103100Z
```

`g2.c1` citing `g1.c1` is unresolved inside `g2`'s journal and becomes valid
in the merge. Full merge output, records ordered by timestamp, then agent
id, then source line:

```text
@aekf|1
@merge|20260715T110000Z|g1,g2
@def|agent|g1|researcher
@def|agent|g2|reviewer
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
E|g2.e1|g2|20260715T103000Z|open|Review the refresh finding
C|g2.c1|g2.e1|g1.c1|Reviewer agrees rotation is the cause|0.91|current|20260715T103100Z
R|g2.r1|g2.c1|supports|g1.c1|0.9|20260715T103100Z
```

A merged snapshot would add `@snapshot|…` and `provenance=` on every kept
data record (Section 8.3, 8.4). Because merge preserves the journal
namespaced ids, each kept record's `provenance=` equals its own id (for
example `provenance=g1.e1`), so the tag may be omitted there — implicit
provenance. Explicit `provenance=` is required only when a kept id was
rewritten from its source id.

## 13. Storage Mapping

AEKF files remain the source of truth. A derived SQLite catalog (package
`aekf/index`, CLI `aekf index build`) is optional and must be fully
rebuildable from those files: opening the database applies DDL and schema
migrations when needed. Builds are incremental and derived: each source file
is stored with a SHA-256 content digest, an unchanged file is skipped (no
row writes), and only changed or newly listed documents are re-parsed and
upserted; documents absent from the file list are removed. Because the
digest decides, a rebuild is idempotent — running it twice over unchanged
files writes nothing — yet a catalog can always be reconstructed from
scratch. `aekf index build` reports ingested/skipped/removed counts. No
index write may edit an AEKF line.

Recommended tables:

```text
explorations
records
relations
artifacts
entities
embeddings
```

`records` holds every data line (id, type, exploration, searchable text,
status, confidence, trailing tags, and `raw`). `explorations`, `relations`,
`artifacts`, and `entities` are projections of `E`, `R`, `F`, and `X`.
Uniqueness is per source document: primary keys are `(document, id)`.
Each indexed data line keeps its raw AEKF text.

The `embeddings` table holds semantic vectors for prose-bearing types (`Q`,
`O`, `H`, `C`, `D`, `S`). Structural records such as `R` and `F` usually do
not need embeddings. Each row is keyed by
`(document, record_id, text_hash, model)` and stores a unit-length
little-endian float32 `vector` BLOB; `text_hash` is the SHA-256 of the
record's searchable text at embedding time. Dimension is stored once per
model in the `models` table `(model, dim)`, not on each embedding row.
Writes reject the zero vector. Semantic ranking is a dot product of the
query (normalized once) against those stored unit vectors, which matches
cosine similarity without per-hit dimension or norm checks in the hot loop.

Package `aekf/embed` defines a `Provider` that maps texts to vectors. The
default client POSTs OpenAI-compatible JSON to `/v1/embeddings` (OpenAI,
Ollama, LM Studio, and other compatible servers). CLI `aekf embed` writes
those BLOBs into the catalog. It never edits an AEKF line. Embedding rows
belong to the record text they vectorized: a re-ingest that leaves a
record's text unchanged keeps its vector row, and rows whose text no longer
exists in the document are garbage-collected, so a build over unchanged
files never loses embeddings. Readers join on the current `text_hash` and
never serve a stale vector for changed text.

Default on-disk path: `.aekf/index.sqlite` (derived; do not treat it as a
source file).

The `freshness` table caches the `aekf/stale` labels per document (keyed on
`document`, one row per document) so a repeated structural query does not
re-parse the document or run `git diff` when the tree is unchanged. The
cache key is a fingerprint of the evaluation inputs: the configuration
(`WorkDir`, `SubjectDirs`, compare revision, `-pin-only`), the document's
content digest, each subject's resolved compare revision (one `git
rev-parse` per subject), the on-disk digest of each fingerprinted cited
path, the UTC instant the labels were evaluated, and the earliest future
`stale_after` deadline on the document (Section 8.2). A query samples the
clock once, hashes the document bytes (no parse), and re-validates the key
before reusing labels. A cached row is reusable only while that clock sample
is not before the recorded evaluation instant and is before the recorded
deadline: a document without a deadline still hits at any later time, while a
document with a deadline flips to stale when the clock reaches it. Editing a
cited file, moving `HEAD`, re-pinning a subject, changing the document, or
reaching the earliest recorded deadline invalidates the row, and ingest also
drops it when a document's digest changes. Schema version 8 clears freshness
rows when an older catalog is opened because their keys predate the recorded
evaluation instant; the next query re-evaluates. `-no-cache` bypasses the
cache for debugging.

Structural query (`aekf query`, package `aekf/index`) reads that catalog.
Filters (AND): record type, status, topic, subject tag, entity (id, name, or
`canonical_key`), path substring (matches `loc:` / action targets / raw
text), symbol substring (`sym:` or entity keys), and freshness
(`fresh` / `stale` / `reverified`) from `aekf/stale` on the source files.
Hits mean the topic was already explored. If any hit is `stale`, the answer
is explored but not fresh. No hits means not explored. Each factual hit
(`O`, `H`, `C`, `D`) also carries a read-time `trust` tier computed by
`aekf.TrustTiers` from the document, stale labels mapped to ids, and the
evaluation clock; a stale record reports `unverified`. A minimum-tier filter
(`-min-trust TIER` on the CLI, `min_trust` in MCP) keeps facts at or above
`unverified`, `machine-confirmed`, or `human-reviewed` and excludes
non-factual types. Tiers are advisory and never written back. Query never
edits AEKF lines.

Semantic ranking (`aekf query -semantic TEXT`, package `aekf/embed`) runs
after those structural filters. It embeds the query with the same `Provider`
used by `aekf embed`, normalizes that vector once, then brute-force
dot-product ranks catalog unit vectors that survived the filters. Hits
without a vector are omitted from the ranked list. Files passed with
`-semantic` are ingested first (digest-skip keeps their vectors intact),
then searched.

Brute-force ranking of unit-length vectors is the default. Measured catalog and
ranking times for this repository live in [docs/performance.md](docs/performance.md),
generated from [bench/results/performance.json](bench/results/performance.json).
Add an ANN (sqlite-vec or a quantized flat index) when a live catalog crosses
the measured threshold recorded there.

Context packs (`aekf render`, package `aekf/index`) emit a **new** AEKF
document for an agent: version plus required directives, current claims
first, superseded records omitted, summaries preferred for completed
explorations, original record ids preserved. `-budget N` trims lower-priority
lines (actions, then extra observations) using `aekf/tokens` until the pack
fits. Rendering does not edit the source file.

## 13.1 MCP server

`cmd/aekf-mcp` is a Model Context Protocol server (official Go SDK
`github.com/modelcontextprotocol/go-sdk`, stdio transport). It wraps the
same library as the CLI. It never mutates an existing AEKF line.

**Memory root.** `-root DIR` or `AEKF_MEMORY_ROOT` (default: process
working directory). Tool paths must resolve inside that directory.
**Catalog.** `-db PATH` (default `{root}/.aekf/index.sqlite`).
**Human verification.** `-allow-human-verification` permits `memory_append`
to append a `verifies` edge from a declared `human:` actor; without it such
an append is refused with an error naming that flag.

Read tools (this section):

| Tool | Role |
| --- | --- |
| `memory_query` | Structural query over the catalog (`aekf/index.Query`), optional cosine rank (`aekf/embed.Search`) |
| `memory_render` | Lean context pack from one AEKF file (`aekf/index.Render`) |

`memory_query` arguments: `types` (array of record types), `status`,
`topic`, `subject`, `entity`, `path`, `symbol`, `freshness`
(`fresh` / `stale` / `reverified`), `min_trust` (`unverified` /
`machine-confirmed` / `human-reviewed`), `documents` (paths under the memory
root), `semantic` (optional query text), `limit` (top-N when ranking),
`mock` (deterministic local vectors). Each factual hit includes its computed
`trust` tier. Empty hits mean not explored. Any
stale hit means explored but not fresh. When `documents` is set, those
files are ingested first (same as `aekf query`); digest-skip means an
unchanged file is a no-op, so `semantic` ranking never loses stored
vectors by ingesting.

`memory_render` arguments: `path` (required, under the memory root),
`budget` (token trim; 0 = none), `encoding` (tiktoken name), `focus`
(optional record ids). Returns a new AEKF document; the source file is
untouched.

Write tools:

| Tool | Role |
| --- | --- |
| `memory_append` | Append one data line to a journal after a full-document lint of the candidate file |
| `memory_stale` | Computed freshness report (`aekf/stale.Evaluate`) for one file |
| `memory_merge` | Merge journals into a **new** output file (`aekf/journal.Merge`) |

`memory_append` arguments: `path` (journal under the memory root), `agent`
(must match `@journal`), `line` (one AEKF data line). The server parses the
line, allocates a namespaced id when the id field is empty, lints the
existing journal plus that line, and **refuses** if the candidate has any
error. Only then does it append. Existing lines are never rewritten.
Invalid or untrusted records do not reach disk. A `verifies` edge from a
`human:` actor is refused unless the server started with
`-allow-human-verification`; the error names that flag.

`memory_stale` arguments: `path`, optional `rev` (git compare revision),
optional `pin_only`. It does not write files. The result includes the
freshness report, a computed `trust` map, and a `causes` map whose entries
include an `expired` reason for elapsed, malformed, or repeated `stale_after` deadlines.

`memory_merge` arguments: `documents` (input journals under the root),
`output` (new path under the root, must not already exist and must not be
an input), optional `created_at`, `source_id`, `full` (keep every record;
default is a merged snapshot), `keep` (comma-separated types retained even
when unreferenced), `explain` (include per-record keep reasons). The tool
result includes a `retention` report. Merge never edits inputs.

**Poisoning guards (query and render, on by default).** `memory_query` and
`memory_render` drop **claims** (`C`) that are `disputed` / `rejected` /
`superseded`, labeled `stale`, or have empty `evidence` (unverified). Pass
`include_unsafe: true` to see them. Guards apply only at the MCP boundary;
the CLI is unchanged.

## 14. Context Rendering

When preparing context for an agent:

* Include the AEKF version
* Include only required schemas
* Include relevant records
* Include current claims before historical claims
* Exclude superseded records unless needed
* Include artifact fragments only when required
* Prefer summaries for completed explorations
* Preserve identifiers so the agent can cite prior knowledge
