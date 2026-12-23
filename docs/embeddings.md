---
description: "Populate the SQLite catalog with embeddings and search records by similarity."
icon: lucide/sparkles
---

# Embeddings

AEKF files stay the source of truth. Vectors live only in the derived SQLite
catalog (table `embeddings`). `aekf embed` never rewrites a log line.

Package `aekf/embed` defines a `Provider`. The default client POSTs
OpenAI-compatible JSON to `/v1/embeddings`, so OpenAI, Ollama, LM Studio, and
other compatible servers use the same flags.

## Populate

```bash
bin/aekf index build examples/caphsule.aekf
bin/aekf embed examples/caphsule.aekf
bin/aekf embed -url http://127.0.0.1:11434 -model nomic-embed-text examples/caphsule.aekf
bin/aekf embed -mock -json -db /tmp/aekf.sqlite examples/caphsule.aekf
xdrun embed files="examples/caphsule.aekf"
```

Passing files upserts them into `-db` (default `.aekf/index.sqlite`) and
embeds only those documents. Omitting files embeds every matching row already
in the catalog.

Only prose types with non-empty searchable text are sent: `Q`, `O`, `H`,
`C`, `D`, `S`. Rows that already have a vector for the same `-model` and the
same text hash are skipped unless `-force`, so a second `aekf embed` run
over unchanged files embeds nothing. Vectors are keyed by the text they
embedded (`text_hash` = SHA-256 of the record's searchable text): a
re-ingest that leaves a record's text unchanged keeps its vector row, and
rows whose text no longer exists are garbage-collected. A rebuild over
unchanged files therefore loses no embeddings; re-run `embed` after a rebuild
that changed files.

Requests to the provider are sent in fixed-size chunks (`-batch N`, default
64) to cut HTTP round trips. Human output prints embedded/skipped/total and
`-json` returns the same counts.

## Flags and environment

| Flag / env | Role |
| --- | --- |
| `-db PATH` | Catalog (default `.aekf/index.sqlite`) |
| `-url URL` / `AEKF_EMBED_URL` | Endpoint. A host with no path gets `/v1/embeddings` appended |
| `-key KEY` / `AEKF_EMBED_API_KEY` / `OPENAI_API_KEY` | Bearer token (optional for local servers) |
| `-model NAME` | Default `text-embedding-3-small` |
| `-force` | Re-embed every eligible record even when a matching vector exists |
| `-batch N` | Provider request chunk size (default 64) |
| `-mock` | Deterministic local vectors; no HTTP (tests and offline) |
| `-json` | Counts as JSON |

Stored layout: `(document, record_id, text_hash, model)` primary key and a
unit-length little-endian float32 `vector` BLOB. `text_hash` is the SHA-256
of the record's searchable text at embedding time, so readers can tell
whether a stored vector still describes the record's current text. Dimension
lives in the `models` table `(model, dim)` rather than on every row. Writes
reject the zero vector. Ranking is a dot product: the query is normalized
once, stored rows are already unit length, so the score matches cosine
similarity without a per-hit dimension check in the hot loop.

## Library

```go
import (
    "context"
    "github.com/phillarmonic/aekf/aekf/embed"
    "github.com/phillarmonic/aekf/aekf/index"
)

db, err := index.Open(".aekf/index.sqlite")
res, err := embed.Populate(context.Background(), db, &embed.Mock{Dim: 8}, embed.Options{
    Model: "mock",
})
got, ok, err := db.GetEmbedding(path, "c1")
```

Swap `&embed.Mock{}` for `embed.NewHTTP(embed.HTTPConfig{URL: url, APIKey: key})`
against a real server.

## Semantic query

Structural filters run first. Surviving hits that have a stored vector are
ranked by dot product against a once-normalized embedding of `-semantic TEXT`.
Hits without a vector are omitted.

```bash
bin/aekf embed -mock examples/caphsule.aekf
bin/aekf query -semantic "token rotation" -type C examples/caphsule.aekf
bin/aekf query -mock -semantic "token rotation" -limit 5 -json -db .aekf/index.sqlite
```

With `-semantic`, files passed to the command are ingested first (content-
digest skip makes unchanged files a no-op, so stored vectors are never
wiped by ingesting) and then searched. Ranking is a brute-force dot
product of unit-length stored vectors (query normalized once) until a
catalog routinely exceeds the measured ANN threshold in
[Performance](performance.md). Use the same `-mock` / `-url` /
`-model` as `embed`. MCP `memory_query` takes the same `semantic` argument
([MCP server](mcp.md)).

```go
ans, err := embed.Search(ctx, db, provider, "token rotation", index.Filter{Types: []string{"C"}}, embed.SearchOptions{Limit: 5})
```
