---
description: "Build a SQLite catalog and look up AEKF records, citations, and freshness."
icon: lucide/database
---

# SQLite index

AEKF files stay the source of truth. `aekf/index` builds a derived SQLite
catalog so query and embed have typed tables without mutating
log lines.

Default file: `.aekf/index.sqlite` (gitignored). Driver:
`modernc.org/sqlite` (pure Go).

## Rebuild

```bash
bin/aekf index build examples/caphsule.aekf examples/drun.aekf
bin/aekf index build -db /tmp/aekf.sqlite -json path/to/log.aekf
xdrun index-build files="examples/caphsule.aekf" db=.aekf/index.sqlite
```

`build` is incremental: each file's content digest (SHA-256 of the bytes) is
compared to the stored digest, an unchanged file is skipped, and only changed
or new files are parsed and upserted. Documents whose path is no longer in
the file list are removed. The command reports `ingested`/`skipped`/`removed`
counts in the human output and as the `ingest` object in `-json`. Because an
unchanged document is never rewritten, its derived rows survive a rebuild —
including stored embeddings, which are only dropped when their document
changes. Opening the database applies schema DDL and migrations when
`PRAGMA user_version` is behind the package. A catalog written by a newer
`aekf` is rejected; rebuild with a matching binary.

`-db PATH` selects the catalog (default `.aekf/index.sqlite`). Paths are
stored as absolute paths so a rebuild is stable. `-json` prints counts.

The command never writes AEKF files.

## Query

```bash
bin/aekf query -type C -path auth/session.go examples/caphsule.aekf
bin/aekf query -json -db .aekf/index.sqlite -freshness stale -type C
xdrun query files="examples/caphsule.aekf" type=C
```

Passing files upserts them into `-db` and restricts the search to those
paths. Omitting files searches the existing catalog.

AND filters: `-type`, `-status`, `-topic`, `-subject`, `-entity`, `-path`,
`-symbol`, `-freshness`, `-min-trust`. Freshness labels come from `aekf/stale`
on the source files (`-C`, `-rev`, `-pin-only` as with `stale`). `-no-cache`
bypasses the catalog freshness row.

Each factual hit carries `trust` (`unverified`, `machine-confirmed`, or
`human-reviewed`) computed at read time with `aekf.TrustTiers(doc, staleIDs,
now)`. Stale labels from the query are mapped to ids, and the query clock is
the evaluation instant; a stale record reports `unverified`. `-min-trust TIER`
keeps only records at or above that tier and excludes non-factual types, which
have no tier. Trust tiers are advisory and never written back; verification
does not change freshness. `aekf query -json` includes `trust` on each hit.

Text (and JSON) report `explored` (any hit) and overall `freshness`
(`stale` if any hit is stale). Empty hits mean the query was not previously
explored.

`-semantic TEXT` ranks remaining hits by dot product against stored unit
vectors ([Embeddings](embeddings.md)). Files passed with `-semantic` are
ingested first (digest-skip is a no-op on unchanged files, so stored
vectors survive) and then searched.

## Render

```bash
bin/aekf render examples/caphsule.aekf
bin/aekf render -budget 800 -json path/to/log.aekf
```

Writes a **new** AEKF document for an agent: `@aekf|1` and needed
directives, current claims first, superseded rows omitted, summaries
preferred when an exploration is `done`. `-budget` drops actions and other
low-priority lines using `aekf/tokens` until the pack fits. Source files
are not modified. The MCP tool `memory_render` wraps the same function
([MCP server](mcp.md)).

## Tables

| Table | Contents |
| --- | --- |
| `documents` | Source path, content digest (SHA-256), byte size, record count |
| `records` | Every data line: type, exploration, text, status, tags, `raw` |
| `explorations` | `E` projection |
| `relations` | `R` projection (`rel_type`, source, target) |
| `artifacts` | `F` projection |
| `entities` | `X` projection |
| `embeddings` | Unit-length little-endian float32 BLOBs from `aekf embed` (`Q`/`O`/`H`/`C`/`D`/`S`) |
| `models` | One `(model, dim)` row per embedding model |
| `freshness` | Cached staleness labels per document (cache key, labels, changed paths, computed_at) |

Primary keys are `(document, id)` except `embeddings`, which is
`(document, record_id, text_hash, model)` where `text_hash` is the SHA-256
of the record's searchable text, and `freshness`, which is keyed on
`document` (one row per document). `records.raw` is the original AEKF line.

## Freshness cache

Freshness labels are cached per document in the `freshness` table so a
repeated query over an unchanged tree does not re-parse the document or run
`git diff`. The cache key is a fingerprint of every input staleness reads:
the configuration (`WorkDir`, `SubjectDirs`, compare revision, pin-only
mode), the document's content digest, each subject's resolved compare
revision (`git rev-parse`), the on-disk digest of each fingerprinted
cited path, the UTC instant the labels were evaluated, and the earliest
future `stale_after` deadline on the document. A query hashes the document
bytes (no parse) and re-validates the key with one `git rev-parse` per
subject plus one hash per cited path; only a mismatch falls through to a full
evaluation, which then refreshes the row.

A cached row is reused only while the query clock is at or after the recorded
evaluation instant and before the earliest recorded deadline. A document
without `stale_after` therefore keeps hitting the cache at any later time,
while a document with a deadline flips from fresh to stale exactly when the
clock reaches it, with no file or Git change. A clock sample that precedes the
evaluation instant (for example an earlier `stale.Config.Now`) also misses and
re-evaluates.

The cache is invalidated when any of those inputs change: editing a cited
file, moving `HEAD`, re-pinning a subject, editing the document, or reaching
the earliest recorded `stale_after` deadline all change the key, and `ingest`
also deletes the row when a document's digest changes. Schema version 8 clears
freshness rows when an older catalog is opened, because those keys predate
the recorded evaluation instant; the next query re-evaluates and repopulates
them.
`aekf query -no-cache` (or `index.Filter.NoCache`) bypasses the cache and
re-evaluates every query, for debugging or when you always want fresh work.

## Library

```go
import "github.com/phillarmonic/aekf/aekf/index"

db, err := index.Open(".aekf/index.sqlite")
ing, err := db.Rebuild([]string{"memory/g1.aekf"}) // ing.Ingested / .Skipped / .Removed
st, err := db.Stats()
err = db.Close()
```

`Ingest(path)` makes the catalog match one document, skipping it when the
content digest is unchanged. Fill vectors with
[`aekf embed`](embeddings.md) (`aekf/embed`); embeddings are kept while
their document is unchanged and dropped only when that document changes.
