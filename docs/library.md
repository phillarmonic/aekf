---
description: "Parse, validate, and query AEKF documents from a Go program."
icon: lucide/package
---

# Go library

The Go module `github.com/phillarmonic/aekf` is safe to embed in agents. The
CLI is a thin wrapper around the same types. `aekf.Version` is `"2"` (AEKF/2),
and readers accept AEKF/1 documents too.

## Packages

| Package | What it gives you |
| --- | --- |
| `aekf` | Format types, parse, lint, named projection, reports, token analysis, and trust tiers |
| `aekf/stale` | Freshness labels from Git diffs, file hashes, and expiry deadlines |
| `aekf/journal` | Per-agent journals, merge, snapshots, and verification appends |
| `aekf/index` | Incremental SQLite catalog, structural queries, and context rendering |
| `aekf/embed` | Embedding storage and cosine ranking for semantic queries |
| `aekf/okf` | OKF v0.3 export, import, and bundle validation |

The MCP stdio server lives in `cmd/aekf-mcp` and is documented on the
[MCP server](mcp.md) page.

## Parse and lint

```go
import "github.com/phillarmonic/aekf/aekf"

doc, issues, err := aekf.Parse(strings.NewReader(src))
doc, issues, err := aekf.Lint(strings.NewReader(src))
if aekf.HasErrors(issues) {
    // invalid document
}
```

`Parse` expands terse actions and inherited locations, then returns. `Lint`
parses and runs `Document.Validate`. Reader errors are the only hard `error`
from parse (aside from I/O).

`Document` holds `Directives`, `Records`, `Schemas` (from `@schema`),
`Defs` (from `@def`, keys like `agent:g1`, `topic:concurrency`,
`default:source`), and `Fingerprints` (from `@fingerprint`).

`ParseRecordID` accepts a bare local id (`o7`) or `agent.local` (`g1.o7`).
Lint rejects invalid grammar, a namespaced prefix that is not a declared
`@def|agent`, and a mix of `o7` with `g1.o7` in one document. References
use the same full identifier (`g1.o7#L88-L121`). Canonical `R.type` includes
`reverifies` and `verifies`. Trailing `provenance=` is a known tag.

`Record.Fields` is positional (id at index 0). `Record.Raw` is the source
line. After expansion, terse rows have `Type == "A"` but `Raw` still starts
with `¤`.

## Projection

Named fields without changing the positional JSON shape:

```go
projected, err := doc.ProjectRecord(doc.Records[0])
id := projected.Fields["id"]
topic := projected.Metadata["topic"]

fields, ok := aekf.CanonicalSchema("C")
```

`CanonicalSchema` returns a copy. A declared `@schema` overrides canonical
names for `Document.ProjectRecord`. Projection is structural: call `Lint` for
semantic checks. Duplicate metadata keys: last value wins in the map;
`Record.Fields` keeps source order.

## Staleness (`aekf/stale`)

```go
import "github.com/phillarmonic/aekf/aekf/stale"

rep, err := stale.Evaluate(doc, stale.Config{
    SubjectDirs: map[string]string{"auth": checkoutDir},
    Now: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC), // zero means now
})
rep.Expired // ids stale because their stale_after elapsed or was unresolved
```

Labels are `fresh`, `stale`, or `reverified` per record id. Git subjects use
`git diff <version>..<HEAD>`; other subjects compare file hashes to the
fingerprint that precedes each record. `stale.Config.Now` supplies the single
UTC clock sample for `stale_after` deadlines; `stale.Report.Expired` lists
records whose deadline elapsed or was malformed or repeated. See
[Staleness and trust](format/staleness.md).

## Trust tiers

```go
tiers := aekf.TrustTiers(doc, staleIDs, now)
// id -> aekf.TrustUnverified, aekf.TrustMachineConfirmed, or aekf.TrustHumanReviewed
```

`TrustTiers` is pure and takes a `map[string]bool` of stale record ids plus the
evaluation instant, so package `aekf` never imports `aekf/stale`. Tiers are
advisory read-time labels and carry no authentication guarantee or access
rights. `aekf.ParseTrustTier` validates a tier name, and
`aekf.TrustTierAtLeast(tier, minimum)` compares tiers; an empty or unknown
tier is below every minimum. See [Trust and verification](format/trust.md).

## Reports

| Method | Role |
| --- | --- |
| `doc.RiskRegister()` | `H` / `N` / open `Q` as `RiskRegister` |
| `doc.SubjectBreakdown()` | Declared subjects, counts, undeclared tags |
| `doc.LocHints(min)` | Path promotion candidates |
| `doc.SymHints(min)` | Symbol promotion candidates |
| `doc.RootHints(min)` | Path-root abbreviation candidates |
| `doc.PathRoots()` | Declared `@def|root` map |
| `doc.ExpandPath(path)` | Apply roots to a path string |
| `doc.SymbolIndex()` | `sym:` canonical keys to entity ids |

Default hint threshold: `DefaultLocHintThreshold` (3).

## Reference overlap

```go
overlaps := aekf.RefOverlapsPath("loc:internal/store/foo.go", "internal/store/**")
ans, err := db.Query(index.Filter{Types: []string{"C"}, Pattern: "internal/store/**"})
pack, err := index.Render(doc, index.RenderOptions{FocusPaths: []string{"internal/store/**"}})
```

`RefOverlapsPath` compares a `loc:` path, a `sym:` package path (dots become
slashes), or a bare path against a pattern. A trailing `/**` matches the
named directory subtree at a segment boundary, so `internal/store/**` matches
`internal/store/foo.go` but not `internal/storex`; any other pattern is a
single-segment `path.Match` glob. `index.Filter.Pattern` keeps query hits with
an overlapping citation, and `index.RenderOptions.FocusPaths` keeps render
records whose citations overlap a focus path set. CLI: `aekf query -overlaps`,
`aekf render -focus-path`.

## Tokens

```go
counter, encName, err := aekf.DefaultCounter("") // cl100k_base
st := aekf.Analyze(src, counter, encName)
_ = st.Hotspots(10)
_ = aekf.HeuristicCounter // bytes/4 fallback
```

Analysis uses source text (compact `Raw` lines), so terse and inherited
locations stay cheap in the count.

## Journals (`aekf/journal`)

```go
import (
    "github.com/phillarmonic/aekf/aekf"
    "github.com/phillarmonic/aekf/aekf/journal"
)

j, err := journal.Open("memory/g1.aekf", "g1", "researcher")
_, err = j.Append(aekf.Record{Type: "E", Fields: []string{"", "", started, "open", "goal"}})

res, err := journal.Merge([]*aekf.Document{left, right}, journal.MergeOptions{
    CreatedAt: "20260715T110000Z",
    Compact:   true,
    KeepTypes: []string{"Q", "X"},
})
snap, err := journal.Snapshot(merged, journal.SnapshotOptions{
    SourceID: "merge-g1-g2", CreatedAt: "20260715T110000Z",
})
```

Merge and snapshot always return a new document string (`Result.Text`) and a
`Retention` report. Compacted snapshots append `# dropped <reason>:` comment
lines. `File.AppendDirective` appends a header line such as an actor
`@def|agent`, and `File.Append` appends a data record without rewriting earlier
bytes. See [Journals and merge](format/journals.md). CLI: `aekf journal new`,
`aekf merge -o`, `aekf verify`.

## Work-graph, live knowledge, and ROI (AEKF/2)

```go
doc, _, _ := aekf.Parse(strings.NewReader(src))
work := doc.WorkEntities()       // X entities naming a plan, wave, or task
live := doc.LiveClaims()         // C records not retired by a supersedes relation
obs := doc.LiveObservations()    // O records not retired by a supersedes relation
topics := doc.AllTopics()        // sorted topic union across C and O
cost := doc.ExplorationTokens()  // sum of tokens= production cost
```

`SupersededIDs` returns the retired id set, `Document.Retired` lists the ids a
compacted snapshot collapsed, and `SupportedVersion` reports whether a header
value is readable. AEKF/2 keeps every AEKF/1 document valid. See
[Format records](format/records.md) and [Directives](format/directives.md).

## SQLite index (`aekf/index`)

```go
import (
    "strings"
    "github.com/phillarmonic/aekf/aekf"
    "github.com/phillarmonic/aekf/aekf/index"
)

db, err := index.Open(".aekf/index.sqlite")
err = db.Rebuild([]string{"memory/g1.aekf"})
ans, err := db.Query(index.Filter{Types: []string{"C"}, Path: "auth/session.go"})
doc, _, err := aekf.Parse(strings.NewReader(src))
pack, err := index.Render(doc, index.RenderOptions{Budget: 800})
```

AEKF files remain the source of truth. `Rebuild` wipes derived rows and
re-ingests. `Query` answers already-explored plus freshness and a computed
`Trust` tier on each factual `Hit`. `index.Filter.MinTrust` keeps factual hits
at or above that tier; `Filter.SkipFresh` leaves trust unmodified by
freshness, while a normal query maps stale labels to ids for `TrustTiers` and
passes the same evaluation clock. `Render` writes a lean context pack
(Section 14). Tiers are advisory read-time labels, not authentication or
access rights. See [SQLite index](sqlite-index.md). CLI: `aekf index build`,
`aekf query -min-trust`, `aekf render`. MCP: `memory_query` with `min_trust`,
`memory_render`, plus write tools ([MCP server](mcp.md)).

## Embeddings (`aekf/embed`)

```go
import (
    "context"
    "github.com/phillarmonic/aekf/aekf/embed"
    "github.com/phillarmonic/aekf/aekf/index"
)

db, err := index.Open(".aekf/index.sqlite")
res, err := embed.Populate(context.Background(), db, embed.NewHTTP(embed.HTTPConfig{}), embed.Options{})
got, ok, err := db.GetEmbedding(path, "c1")
```

Default HTTP client POSTs `/v1/embeddings`. Tests can use `&embed.Mock{Dim: 8}`.
`embed.Search` ranks `index.Query` hits by dot product against stored unit vectors.
See [Embeddings](embeddings.md). CLI: `aekf embed`, `aekf query -semantic`.

## OKF bundles (`aekf/okf`)

```go
import "github.com/phillarmonic/aekf/aekf/okf"

b, err := okf.Open("bundle")
for _, c := range b.Concepts {
    // c.ID, c.Path, c.Type, c.Title, c.Status, c.StaleAfter
    // c.Verified, c.Sources, c.Links, c.Footnotes, c.Body
}
if b.HasErrors() {
    // invalid frontmatter or a path that left the bundle root
}
```

`Open` reads an Open Knowledge Format v0.3 directory tree into sorted,
typed concepts. It skips dotfiles, reserved `index.md` and `log.md` files,
and Markdown files without a frontmatter `type`; the bundle-root `index.md`
frontmatter becomes `Bundle.Metadata`, including `okf_version`. Concepts keep
the full decoded frontmatter in `Concept.Frontmatter` and unknown top-level
keys in `Concept.Extra`, so a caller can report them without rejecting the
document.

Unknown types, unknown keys, broken links, a bare `verified` mapping,
single-item lists, and date-only timestamps are accepted. A date-only
timestamp means midnight UTC. A malformed `stale_after` keeps `Present` true
and `Valid` false and must not be treated as fresh. Duplicate keys and
oversized files are reported as findings; `DefaultMaxFileBytes` is 4 MiB and
`OpenWithOptions` overrides it.

Links, footnotes, and path fields are parsed into typed values. `Reference`
resolves percent-encoded targets and both bundle-root and relative forms, and
`Open` records `path-escape` findings for `../` paths or symbolic links that
leave the bundle root without opening them. `aekf/okf` is the only package
that imports a Go YAML module.

`okf.Export(doc, okf.ExportOptions{...})` projects selected live observations
and claims into an OKF v0.3 bundle as an `ExportResult` with deterministic
files and a skipped report. `okf.WriteExport(root, result)` writes the tree and
refuses an existing output path.

```go
res, err := okf.Export(doc, okf.ExportOptions{
    Title: "AEKF memory loop",
    License: "Apache-2.0",
    Now: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC),
    WorkDir: checkoutDir,
})
err = okf.WriteExport("out/aekf-okf", res)
// res.Concepts, res.Files, res.Skipped
```

`ExportOptions` carries bundle metadata, the freshness clock and subject
configuration, and `IncludeSkipped` for exporting superseded, disputed,
rejected, and stale rows. Claims become `Claim` concepts under `claims/`,
observations become `Observation` concepts under `observations/`, and evidence
paths resolve through `@subject` repository URIs to public URLs at the subject
revision. See [Publish to OKF](guides/publish-to-okf.md).

`okf.Import(root, okf.ImportOptions{...})` reads a bundle and returns an
`ImportResult` with deterministic journal bytes, record counts, the chosen
agent, and an `ImportFinding` report. `okf.WriteImport(target, result)` writes
the new journal file and refuses an existing path.

```go
res, err := okf.Import("path/to/bundle", okf.ImportOptions{Agent: "g1"})
err = okf.WriteImport("out/imported.aekf", res)
// res.Journal, res.Records, res.Counts, res.Findings
```

`ImportOptions.Agent` defaults to a single shared `x-aekf-id` namespace in the
bundle, or `import`, and `ImportOptions.Now` pins the import clock for stable
output (zero uses the bundle's latest valid timestamp). Concepts become `X`
entities and `F` artifacts with SHA-256 fingerprints, attributed paragraphs
become claims, unattributed text becomes observations, and exported
`x-aekf-*` records restore their exact id, text, confidence, status,
verification, and expiry. See [Import from OKF](guides/import-okf.md).

## Layout

| File | Responsibility |
| --- | --- |
| `doc.go` | Types: `Document`, `Record`, `RecordID`, `Fingerprint`, `Issue`, severities |
| `parse.go` | Split, escapes, directives, `Parse`, `ParseRecordID` |
| `schema.go` | Canonical schemas and enums (including `reverifies`, `verifies`, `provenance`) |
| `trust.go` | Actors and pure trust-tier computation |
| `lint.go` | `Lint`, `Validate` |
| `lint_trust.go` | Current-claim evidence, journals, fingerprints, snapshot provenance |
| `lint_verification.go` | `verifies` validation and self-check warning |
| `projection.go` | Named field maps |
| `terse.go` | `¤` expansion |
| `loc_inherit.go` | Bare-fragment evidence |
| `report.go` | Risks, subjects, hints |
| `tokens.go` | Tiktoken / heuristic stats |
| `aekf_test.go`, `parse_schema_test.go`, `lint_trust_test.go`, `trust_test.go`, `lint_verification_test.go` | Suite; fixtures in `testdata/` |
| `stale/` | Computed freshness: cited paths, git + fingerprint union (`-pin-only` for pure git), graph walk |
| `journal/` | Open/append journals, deterministic merge, snapshot retention |
| `index/` | Rebuildable SQLite catalog, structural query, context packs, embedding BLOBs |
| `embed/` | Provider, populate, unit-vector dot-product rank over structural query hits |
| `okf/` | OKF v0.3 bundle reader, exporter and importer, typed concepts, footnotes, links, safe path resolution |
