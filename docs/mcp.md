---
description: "Connect an MCP client to the AEKF memory tools."
icon: lucide/plug
---

# MCP server

`cmd/aekf-mcp` exposes AEKF memory over the [Model Context Protocol](https://modelcontextprotocol.io/)
using the official Go SDK (`github.com/modelcontextprotocol/go-sdk`).
Transport is **stdio**. The process never mutates an existing AEKF line.

```bash
go build -o bin/aekf-mcp ./cmd/aekf-mcp
# or
xdrun build-mcp
```

## Configuration

| Flag / env | Meaning |
| --- | --- |
| `-root DIR` / `AEKF_MEMORY_ROOT` | Memory root. Tool paths must stay inside this directory. Default: process working directory. |
| `-db PATH` | SQLite catalog. Default: `{root}/.aekf/index.sqlite`. Relative paths are under the root. `:memory:` is allowed for tests. |
| `-allow-human-verification` | Allow `memory_append` to write a `verifies` edge whose source is a declared `human:` actor. Off by default. |

Example Cursor / Claude Desktop style config:

```json
{
  "mcpServers": {
    "aekf": {
      "command": "/absolute/path/to/bin/aekf-mcp",
      "args": ["-root", "/absolute/path/to/memory"]
    }
  }
}
```

Log on stderr. JSON-RPC stays on stdin/stdout.

## Tools at a glance

| Tool | Role |
| --- | --- |
| `memory_query` | Structural query with optional semantic ranking |
| `memory_render` | Lean context pack from one file under the memory root |
| `memory_append` | Lint-gated append to a journal |
| `memory_stale` | Freshness report with trust tiers and causes |
| `memory_merge` | Merge journals into a new file |

## Tools (read)

### `memory_query`

Same structural answer as `aekf query`: `explored`, overall `freshness`,
and `hits`. Empty hits mean not previously explored. Any stale hit means
explored but not fresh.

| Argument | Role |
| --- | --- |
| `types` | Record types (array) |
| `status`, `topic`, `subject`, `entity`, `path`, `symbol` | AND filters |
| `freshness` | `fresh`, `stale`, or `reverified` |
| `min_trust` | Keep factual hits at or above `unverified`, `machine-confirmed`, or `human-reviewed` |
| `documents` | AEKF files under the memory root. Ingested first; digest-skip keeps unchanged files' vectors. |
| `semantic` | Optional cosine rank (`aekf/embed`). Files are still ingested first; unchanged files keep their vectors. |
| `limit` | Top-N ranked hits when `semantic` is set |
| `mock` | Deterministic local vectors |
| `model` | Embedding model id |
| `pin_only` | Union off inside git work trees: keep only the git pin, skip the fingerprint detector |

Freshness labels come from `aekf/stale` with `WorkDir` = the memory root.
Each factual hit includes a computed `trust` field (`unverified`,
`machine-confirmed`, or `human-reviewed`) from `aekf.TrustTiers`, using the
same stale labels and evaluation clock. `min_trust` excludes hits below that
tier and excludes non-factual record types, which have no tier. A stale claim
reports `unverified`; verification never changes freshness. Tiers are advisory
read-time labels, not authentication or access rights.

### Cached freshness

`memory_query`, `memory_render`, and `memory_stale` share one freshness
evaluation per document. A long-lived server keeps a small per-process memo
(32 entries, LRU): a repeat question over an unchanged tree re-validates the
document's cache key (content digest, subject git revisions, cited-file
digests, evaluation instant, and earliest future expiry deadline) and reuses
the stored labels, without re-parsing the document, running `git diff`, or
re-checking the SQLite freshness table. The catalog `freshness` row (see
[SQLite index](sqlite-index.md)) is refreshed on each evaluation, so separate
processes and `aekf query` reuse the same labels.

`memory_append` and `memory_merge` invalidate cached freshness for the
touched documents: the memo entry is dropped and the catalog freshness row is
deleted, so the next read recomputes labels from the new journal or merged
snapshot.

### `memory_render`

Same as `aekf render`: a **new** lean AEKF document (spec Section 14).
The source file is not edited.

| Argument | Role |
| --- | --- |
| `path` | File under the memory root (required) |
| `budget` | Max tokens; `0` means no trim |
| `encoding` | Tiktoken name (heuristic fallback if unavailable) |
| `focus` | Optional record ids to keep |

## Write tools

### `memory_append`

Append one data line to a journal. Existing lines are never rewritten.

| Argument | Role |
| --- | --- |
| `path` | Journal under the memory root |
| `agent` | Must match `@journal` |
| `line` | One AEKF data line. Empty id is allocated as `agent.<type>N`. |
| `label` | Used only when creating a new journal file |

The server lints the existing journal **plus** the candidate line. Any lint
**error** refuses the write, so invalid or unverified current claims never
reach disk. A `verifies` edge whose source actor is declared with a `human:`
value is refused by default with an error naming `-allow-human-verification`;
start `aekf-mcp` with that flag to accept human verification edges.

### `memory_stale`

Computed freshness (`aekf/stale`) for one file. Arguments: `path`, optional
`rev`, optional `pin_only` (union off inside git work trees: keep only the
git pin). Does not write. The result includes the freshness report plus a
`trust` map of computed tiers and a `causes` map of per-record causes; an
elapsed, malformed, or repeated `stale_after` deadline appears as an `expired` cause.

### `memory_merge`

Merge journals into a **new** file. Arguments: `documents`, `output` (must
not exist and must not be an input), optional `created_at`, `source_id`,
`full` (keep every record; default is a merged snapshot), `keep`
(comma-separated types retained even when unreferenced), `explain` (include
per-record keep reasons), `keep_fingerprints` (retain fingerprint entries
even when no kept record cites that path). Batch `@fingerprints` is the
default merge header. The result includes a `retention` report (kept and
dropped counts by type and reason, plus dropped ids). Inputs are not
edited.

## Poisoning guards

`memory_query` and `memory_render` drop **claims** (`C`) that are:

- `disputed`, `rejected`, or `superseded`
- labeled `stale` by `aekf/stale`
- missing `evidence` (unverified)

Pass `include_unsafe: true` to include them. The CLI is unchanged; this is
an MCP-boundary default.

## Testing

The stdio server is exercised through the **mcpdev** CLI by
`cmd/aekf-mcp/mcpdev_test.go`. The test locks the five-tool surface with
`mcpdev inspect`, then runs the declarative suites in
`cmd/aekf-mcp/testdata/mcpdev/smoke.yaml` and
`cmd/aekf-mcp/testdata/mcpdev/smoke-allow-human.yaml` (the latter starts the
server with `-allow-human-verification`). It is skipped when `mcpdev` is not
installed, so a plain `go test ./...` still passes without the optional tool.

```bash
go install github.com/phillarmonic/mcpdev/cmd/mcpdev@latest
xdrun mcpdev
```

## Library

The tools call `aekf/index` and `aekf/embed` directly. See
[SQLite index](sqlite-index.md), [Embeddings](embeddings.md), and
[Go library](library.md).
