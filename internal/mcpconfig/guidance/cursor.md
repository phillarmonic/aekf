# Agent Instructions for AEKF

## Always Use AEKF Memory Tools First

AEKF (Agent Exploration Knowledge Format) records what a team of agents already
explored. When a question is about prior exploration, evidence, decisions,
citations, or freshness, query the memory before re-reading files or deriving
the same answer again.

The MCP server `aekf-mcp` speaks stdio. It never rewrites an existing AEKF line,
and every write is lint-gated before it is appended.

### Tools

1. **`memory_query`** — Structural query over the AEKF SQLite catalog:
   already-explored records plus freshness and computed trust tiers. Optional
   semantic cosine rank among structural hits; `min_trust` keeps only hits at
   or above `unverified`, `machine-confirmed`, or `human-reviewed`. Drops
   disputed, stale, and unverified claims unless `include_unsafe` is true.
   - Use when: Checking whether a path, symbol, subject, or topic was already
     explored, and whether that knowledge is still fresh.
   - Instead of: grepping AEKF files by hand or trusting notes whose freshness
     is unknown.

2. **`memory_render`** — Emit a lean AEKF context pack from one file under the
   memory root, trimmed to a token budget.
   - Use when: Loading the relevant slice of memory into context.
   - Instead of: pasting whole AEKF documents.

3. **`memory_append`** — Append one data line to a journal after linting the
   candidate document. An empty id is allocated as `agent.<type>N`.
   - Use when: Recording a new observation, conclusion, decision, or action.
   - Never rewrites existing lines; invalid records are refused. It also refuses
     a `verifies` edge from a `human:` actor unless `aekf-mcp` starts with
     `-allow-human-verification`.

4. **`memory_stale`** — Computed freshness report for one AEKF file: the union
   of the git pin and the fingerprint detector, expired causes, and computed
   trust tiers per record.
   - Use when: Deciding whether recorded knowledge still matches the code and
     which records are human-reviewed or machine-confirmed.

5. **`memory_merge`** — Merge journals into a new output file. Never edits its
   inputs and refuses to overwrite an existing path.
   - Use when: Producing a snapshot from per-agent journals.

### Conventions

- Paths passed to tools must stay inside the memory root.
- Prefer querying memory over re-exploration; prefer appending over rewriting.
- Treat stale or disputed claims as leads, not as facts.
- Trust tiers are advisory read-time labels, not authentication or access rights.
