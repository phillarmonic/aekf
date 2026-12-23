---
description: "Validate, merge, query, and render AEKF files from the command line."
icon: lucide/terminal
---

# CLI

Module path `github.com/phillarmonic/aekf`. Binary from `cmd/aekf`.
The MCP server is a separate binary (`cmd/aekf-mcp`); see
[MCP server](mcp.md).

```bash
go build -o bin/aekf ./cmd/aekf
# or
xdrun build
xdrun install    # go install ./cmd/aekf
```

Go version: `1.27` or newer (the floor in `go.mod`). Tokenizer: `tiktoken-go` (`cl100k_base` by
default). If the tokenizer cannot load, `tokens` falls back to bytes/4 and
prints a warning.

Exit codes: `0` ok, `1` lint errors or failure, `2` usage error.

No files means stdin (`-` is also stdin) for `lint` and `tokens`. Other
commands take a single optional file.

## Commands at a glance

| Command | What it does |
| --- | --- |
| `aekf lint` | Validate documents and report issues |
| `aekf tokens` (alias `stats`) | Token usage by record type |
| `aekf parse` | Emit parsed records as JSON |
| `aekf risks` | Extract the risk register |
| `aekf subjects` | Per-subject record counts |
| `aekf hints` | Suggest `loc:`, `sym:`, and root promotions |
| `aekf stale` | Compute freshness from Git pins, fingerprints, and deadlines |
| `aekf journal new` | Create an empty per-agent journal |
| `aekf merge` | Merge journals into a new document |
| `aekf export okf` | Write an OKF v0.3 bundle from live knowledge |
| `aekf import okf` | Write a new AEKF journal from an OKF bundle |
| `aekf verify` | Append an independent verification |
| `aekf index build` | Rebuild the derived SQLite catalog |
| `aekf query` | Structural query with optional semantic ranking |
| `aekf render` | Emit a lean context pack |
| `aekf embed` | Populate catalog embeddings |

## `lint`

Validate documents. Multiple files allowed. `-json` emits per-file issue
lists. `-with FILE` (repeatable) adds that file's record ids to the
resolvable set so a journal's cross-agent cites can resolve without merging.

```bash
bin/aekf lint examples/caphsule.aekf
bin/aekf lint -json path/to/log.aekf
bin/aekf lint examples/memory-loop-g2.aekf
bin/aekf lint -with examples/memory-loop-g1.aekf examples/memory-loop-g2.aekf
xdrun lint file=examples/drun.aekf
```

Text output: `file:line: severity [code] message`, then a counts line.
Errors fail the process; warnings and info do not.

## `tokens` (alias `stats`)

Token usage by record type. `-enc NAME` selects a tiktoken encoding.
`-top N` lists the heaviest records (id, line, tokens).

```bash
bin/aekf tokens -top 10 examples/drun.aekf
xdrun tokens file=examples/caphsule.aekf enc=cl100k_base
```

Stats include bytes, total tokens, record and directive counts, tokens per
record, tokens per byte, and a per-type table.

## `parse`

Emit the parsed `Document` as indented JSON (directives, records, schemas,
defs). Terse actions and inherited locations are already expanded in
`records`; `raw` still holds the source line.

```bash
bin/aekf parse examples/caphsule.aekf
xdrun parse file=examples/drun.aekf
```

## `risks`

Print the risk register: `H` (with `sev` / confidence / status / topic), `N`
(with `prio`), open `Q`. `-json` for structured output. Sort: risks by
severity then line; actions by priority (`1` first, unset last) then line.

```bash
bin/aekf risks examples/drun.aekf
bin/aekf risks -json examples/drun.aekf
```

## `subjects`

Per-`@subject` record counts, unattributed records, and `subject=` tags that
do not match a declaration. `-json` available.

```bash
bin/aekf subjects examples/memory-loop.aekf
```

## `hints`

Suggest promotions. Default minimum citation count is 3 (`-min N`). `-json`
emits `loc`, `sym`, and `root` arrays.

- **loc:** paths cited often enough to become `X` entities (fragment cites)
- **sym:** symbols cited often enough to get an `X` with `canonical_key`
- **root:** shared `loc:` directory prefixes worth `@def|root`

Inherited bare-fragment evidence is not counted. Multi-subject documents
scope loc hints per subject.

```bash
bin/aekf hints examples/drun.aekf
bin/aekf hints -min 2 -json examples/caphsule.aekf
```

## `stale`

Computed freshness for a document. Never rewrites AEKF lines. Uses
[`aekf/stale`](library.md#staleness-aekfstale): inside a `-C` checkout both
the git detector (`diff <pin>..<HEAD>`) and the fingerprint detector run
(union); outside a checkout only fingerprints apply.

```bash
bin/aekf stale -C /path/to/checkout examples/caphsule.aekf
bin/aekf stale -json -C /path/to/checkout -rev HEAD path/to/log.aekf
bin/aekf stale -pin-only -C /path/to/checkout examples/caphsule.aekf
xdrun stale file=examples/caphsule.aekf dir=.
```

`-C dir` is the subject working tree (default: directory of the input file).
All `@subject` ids are resolved there unless the URI is already a local
path. `-rev REV` changes the git compare revision (default `HEAD`). `-json`
emits changed paths, per-record labels (`direct` / `propagated` /
`reverified`), causes (`git`, `fingerprint`, `both`, or `expired`), the
expired id list, and stale claim/summary ids. A record whose `stale_after`
deadline has elapsed is stale with cause `expired`; malformed or repeated
deadlines are treated as stale. `-pin-only` reproduces pure git-pin semantics inside a
git work tree: the fingerprint detector is skipped, so an uncommitted edit
to a cited file is not flagged.

The human report lists changed paths, stale records with `via` dependencies when propagation reaches a claim, affected claims (`C`), fresh claims (`C`), and affected summaries (`S`), plus a mode hint (`git+fingerprint`, `git pin only`, or `fingerprint only`). Each stale record's causes name the changed path and reason, such as `session.go hash mismatch`, so the path-to-claim chain stays visible.

## `journal new`

Create an empty per-agent journal (`@aekf|1`, `@journal`, `@def|agent`).
Fails if the path already exists.

```bash
bin/aekf journal new memory/g1.aekf -agent g1 -label researcher
```

`-label` defaults to the agent id. Append records with the Go package, or by
writing new lines yourself; never edit earlier lines.

## `merge`

Read one or more journals (or previous merge files) and write a **new**
document. `-o` is required. Default output is a merged snapshot. `-full`
keeps every input record and omits `@snapshot`.

```bash
bin/aekf merge g1.aekf g2.aekf -at 20260715T110000Z -o snapshot.aekf
bin/aekf merge -full -at 20260715T110000Z -o merged.aekf g1.aekf g2.aekf
bin/aekf merge -keep Q,X -explain -at 20260715T110000Z -o snapshot.aekf g1.aekf g2.aekf
xdrun merge files="g1.aekf g2.aekf" out=snapshot.aekf
```

`-at` sets `@merge` / `@snapshot` `created_at` (default: now, basic UTC).
`-source ID` sets `@snapshot` `source_id`. Compaction prints a retention
summary to stderr (`kept N (...); dropped N (...)`). `-keep Q,X` retains
those record types even when unreferenced; `-explain` lists each dropped
and kept id with a reason. Fingerprint headers collapse to one
`@fingerprints` line per subject; `-no-batch` keeps individual
`@fingerprint` lines. Unreferenced fingerprint entries (path not cited by
a kept record) are dropped; `-keep-fingerprints` retains them all. `-json`
writes the same report as JSON on
stdout after the file is written. Warnings from an empty merge clock go
to stderr. See [Journals and merge](format/journals.md).

## `export okf`

Write a deterministic OKF v0.3 bundle from an AEKF document. The output
directory is new by default: an existing file or directory at `-o` is refused
and left untouched. Records are sorted, so exporting the same input with the
same clock and checkout produces byte-identical files.

```bash
bin/aekf export okf -o out/aekf-okf examples/memory-loop.aekf
bin/aekf export okf -o out/aekf-okf -title "AEKF memory loop" -license Apache-2.0 examples/memory-loop.aekf
bin/aekf export okf -o out/included -include-skipped examples/memory-loop.aekf
bin/aekf export okf -o out/pinned -C . -pin-only -rev 4d7648edd659 examples/memory-loop.aekf
```

`-o OUT` is required. `-C dir`, `-rev REV`, and `-pin-only` configure
freshness evaluation like `aekf stale` (defaults: the input file's directory,
`HEAD`, and both git and fingerprint detectors). Stale, disputed, rejected,
and superseded observations and claims are omitted by default, and the
command prints a skipped report naming each id and reason. `-include-skipped`
exports them instead: superseded records become `status: deprecated` with a
`superseded_by` path, disputed and rejected claims become `draft`, and stale
records keep their recorded `stale_after` and `x-aekf-freshness: stale`.
`-title`, `-description`, and `-license` set root bundle metadata.

Each selected observation or claim becomes one concept under `observations/`
or `claims/`, with `type`, `title`/`description`, `tags` from topics,
`generated`, eligible independent `verified` checks, `sources` from evidence,
`stale_after` as RFC 3339 UTC, and `x-aekf-*` extension keys. Evidence paths
resolve through a declared `@subject` repository URI and version to public
repository URLs; local filesystem paths are never published. See
[Publish to OKF](guides/publish-to-okf.md) for the full projection and upstream
validation.

## `import okf`

Write a new AEKF journal from an OKF v0.3 bundle. The output path is new by
default: an existing file or directory at `-o` is refused and left untouched.
The import is deterministic, treats every bundle value as escaped data, and
prints record counts plus a loss report.

```bash
bin/aekf import okf -o out/imported.aekf path/to/bundle
bin/aekf import okf -o out/imported.aekf -agent g1 path/to/exported-bundle
```

`-o OUT` is required. `-agent ID` sets the journal agent namespace; empty
infers a single shared `x-aekf-id` namespace from the bundle, otherwise
`import`. Each concept becomes an `X` entity, an `F` artifact with its SHA-256,
and a `@fingerprint`, so editing the bundle makes derived records stale.
Paragraphs with resolved source footnotes become claims citing those sources;
descriptions and unattributed paragraphs become observations citing the bundle
file and lines. `verified`, `stale_after`, deprecated `superseded_by`, and
Markdown links map to native actors, `verifies` and `supersedes` edges,
deadlines, and untyped `references`. Exported `x-aekf-*` records restore their
id, text, confidence, status, verification, and expiry. Metadata, source
credibility, computation contracts, broken references, and skipped statuses
are named in the loss report. See [Import from OKF](guides/import-okf.md).

## `verify`

Append an independent verification to a journal for one whole `O`, `H`, `C`,
or `D` record. Earlier lines are left byte-for-byte unchanged.

```bash
bin/aekf verify memory/g1.aekf g1.c1 -as human:maya
bin/aekf verify memory/g1.aekf g1.c1 -as human:maya -at 20261222T110000Z
```

`-as VALUE` is the actor declaration value. A `human:NAME`, `team:NAME`, or
`process:NAME` value classifies the actor; any other value is an agent. The
command reuses an existing `@def|agent` with the same value, or appends one
when it is missing, then appends a namespaced `R` record of type `verifies`
with `at=STAMP`. `-at STAMP` sets the verification time (default: now, UTC).
A bare target id is resolved in the journal's own namespace; a missing or
non-factual target and an empty reserved identity are refused before anything
is written. A self-check is appended as history, warns with `verification`,
and gives no trust tier. See [Trust and verification](format/trust.md).

Trust tiers are advisory and computed at read time. They carry no
authentication guarantee or access rights; freshness is separate and stale
records report `unverified`.

## `index build`

Rebuild a derived SQLite catalog from one or more AEKF files. Never writes
those files. Default catalog is `.aekf/index.sqlite`.

```bash
bin/aekf index build examples/caphsule.aekf
bin/aekf index build -json -db /tmp/aekf.sqlite examples/*.aekf
xdrun index-build files="examples/caphsule.aekf examples/drun.aekf"
```

See [SQLite index](sqlite-index.md).

## `query`

Structural lookup over the catalog. Reports whether matching records exist
(`explored`) and overall freshness from `aekf/stale`.

```bash
bin/aekf query -type C -path auth/session.go examples/caphsule.aekf
bin/aekf query -json -freshness stale -type C,O -db .aekf/index.sqlite
bin/aekf query -no-cache -type C -C . examples/memory-loop.aekf
xdrun query files="examples/caphsule.aekf" type=C
```

Flags: `-db`, `-json`, `-type`, `-status`, `-topic`, `-subject`, `-entity`,
`-path`, `-symbol`, `-freshness`, `-min-trust`, `-C`, `-rev`, `-pin-only`,
`-no-cache`. Files are optional: when present they are ingested and the query
is limited to them. `-pin-only` keeps pure git-pin freshness semantics inside
a git work tree (same as `aekf stale`).

Every factual hit carries a computed `trust` field (`unverified`,
`machine-confirmed`, or `human-reviewed`) in JSON, and text output shows it
alongside freshness. `-min-trust TIER` keeps only records at or above that
tier; non-factual record types have no tier and are excluded. A stale record
is reported as `unverified` regardless of its checks, and verification never
changes freshness. Trust tiers are advisory and computed at read time from
the document's declarations; they carry no authentication guarantee or access
rights.

Freshness labels are cached in the catalog (`freshness` table): a repeated
query over an unchanged tree hashes the document and re-checks each subject's
git revision and the fingerprinted cited files, but does not re-parse the
document or run `git diff`. A cached row is reused only while the query clock
is at or after the recorded evaluation instant and before the earliest future
`stale_after` deadline. Editing a cited file, moving `HEAD`, re-pinning a
subject, changing the document, or reaching that deadline invalidates the
cached labels.
`-no-cache` bypasses the cache and re-evaluates every query (debugging).

`-semantic TEXT` cosine-ranks catalog vectors among those hits (see
[Embeddings](embeddings.md)). Files passed with `-semantic` are ingested
first (digest-skip is a no-op on unchanged files, so stored vectors are
kept) and then searched. `-limit N` keeps the top ranked hits. `-mock`,
`-url`, `-key`, and `-model` match `aekf embed`.

See [SQLite index](sqlite-index.md).

## `render`

Emit a new lean AEKF context pack (spec Section 14). Does not edit the
source. Current claims are listed first. Superseded records are omitted.
Completed explorations prefer a final/handoff summary over actions.

```bash
bin/aekf render examples/caphsule.aekf
bin/aekf render -budget 800 -json examples/caphsule.aekf
xdrun render file=examples/caphsule.aekf budget=800
```

`-budget N` trims using the same tokenizer as `tokens` (`-enc`). `-json`
includes the pack text plus token count.

## `embed`

Fill the catalog `embeddings` table for prose records (`Q`, `O`, `H`, `C`,
`D`, `S`). OpenAI-compatible HTTP by default. Never edits AEKF files.

```bash
bin/aekf embed examples/caphsule.aekf
bin/aekf embed -url http://127.0.0.1:11434 -model nomic-embed-text examples/caphsule.aekf
bin/aekf embed -mock -json -db /tmp/aekf.sqlite examples/caphsule.aekf
xdrun embed files="examples/caphsule.aekf"
```

`-db`, `-url`, `-key`, `-model`, `-force`, `-mock`, `-batch N`, `-json`.
Env: `AEKF_EMBED_URL`, `AEKF_EMBED_API_KEY`, `OPENAI_API_KEY`. Files
optional: when present they are ingested and only those documents are
embedded.

Embedding is incremental: a record whose current text already has a vector
for the same model is skipped, so a second run over unchanged files embeds
nothing. `-force` re-embeds every eligible record. Provider requests are
sent in chunks of `-batch` (default 64). Human output reports
embedded/skipped/total; `-json` includes the same counts.

See [Embeddings](embeddings.md).

## Help

`aekf help`, `-h`, `--help`, or no arguments (usage, exit 2).
