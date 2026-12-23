---
description: "Import an OKF v0.3 bundle into a new AEKF journal with provenance artifacts, source-attributed claims, and a loss report."
icon: lucide/download
---

# Import from OKF

`aekf import okf` reads an Open Knowledge Format v0.3 bundle and writes a
new single-agent AEKF journal. Bundle content is data: nothing is executed,
model output is not consulted, and body text that looks like an AEKF directive
or record is escaped as record text. The full interchange mapping is in
[ADR 0001](../adr/0001-verification-expiry-okf.md).

## Import a bundle

```bash
aekf import okf -o out/imported.aekf aekf/okf/testdata/acme_retail
aekf import okf -o out/imported-g1.aekf -agent g1 aekf/okf/testdata/acme_retail
```

The examples use the vendored Acme Retail bundle. The first command prints:

`-o OUT` is required and must name a new file. An existing file or directory
is refused and left untouched. `-agent ID` sets the journal agent namespace;
when omitted, a bundle whose concepts share one `x-aekf-id` namespace keeps
that agent, otherwise the agent is `import`.

Imports are deterministic. The bundle is read in lexical concept-path order,
record and actor ids are allocated in that order, and the bundle's latest
valid timestamp provides the journal clock when no time is supplied. Import
treats each bundle document as a provenance artifact and fingerprints every
bundle file it reads.

The command prints record counts and a loss report naming dropped metadata,
source credibility fields, computation contracts, unsupported links, skipped
statuses, and repaired identity hints.

```text
imported 185 records as agent import to out/imported.aekf
  E=1
  X=9
  F=9
  A=58
  O=58
  C=5
  R=45
report 77 items:
  attesters/index.md: subdirectory index skipped; indexes carry no journal state
  computations/gross-margin-period.md attester: attester contract dropped; nothing executed or attested
  ...
```

## What is projected

Each imported concept becomes one `X` entity naming the concept and one `F`
artifact with its file path, media type, label, and SHA-256 digest. A
`@fingerprint` line records the same digest, and a `@subject` pointing at the
bundle directory lets `aekf stale` compare the live bundle with that snapshot.
Editing a bundle file marks the artifact and every derived record that cites
it stale.

The journal creates one `E` exploration and one read `A` action per imported
observation. Body paragraphs split on blank lines:

- A paragraph with a resolved source footnote becomes a `C` claim citing those
  sources. An unresolvable footnote does not become a claim; the paragraph is
  imported as an observation and the dropped source is reported.
- A concept description or an unattributed paragraph becomes an `O`
  observation citing its bundle file and lines.
- A concept with no body or description falls back to its display title.

Sources that resolve to another bundle concept cite that concept's `F`
artifact. A source that resolves to a bundle asset cites its `loc:` path;
external HTTP(S) and `repo://` resources stay external evidence. External
filesystem paths, path escapes, and broken bundle references are left unread
and reported. Markdown links become untyped `references` relations; external
HTTP(S) and `repo://` links stay external references.

## Metadata and lifecycle

| OKF field | Import behavior |
| --- | --- |
| `type` | `Observation` becomes an observation; other types become claims with the original label reported when it differs from `Claim`. |
| `tags` | Repeated as `topic=` tags. |
| `generated.by`, `generated.at` | Authorship is reported separately, including for restored records; `at` becomes the imported factual record's time. |
| `verified` | Declares independent actors and appends `verifies` relations at the recorded times. Self, prior, future, and incomplete checks are reported and dropped. |
| `stale_after` | Normalized to AEKF UTC form. A date means midnight UTC. A malformed deadline is reported and not imported as fresh. |
| `status` | Default and `stable` import live. `deprecated` claims import as `superseded`, and `superseded_by` becomes a native `supersedes` relation when the replacement imports. `draft` and unknown statuses are skipped and reported. |
| `resource` | Retained as an external evidence source when it is an HTTP(S) or `repo://` URI; other values are reported and dropped. |
| `sources[]` | Concept sources become provenance artifact references, `loc:` asset paths, or external evidence. Source title, author, usage, and modification metadata are reported as dropped, including on restored records. |
| `runtime`, `parameters`, `computation`, `executor`, `attester` | Dropped and reported. Nothing is executed or recorded as attested. |
| `superseded_by` | Replacement hint for a deprecated concept; mapped to `supersedes` when the replacement is imported. |
| Root `index.md` metadata | Title, description, and license are reported; none becomes a factual row. |
| Subdirectory indexes, `log.md` | Skipped and reported; they carry no journal state. |

No confidence value is invented: a concept without an `x-aekf-confidence` key
produces claims with an empty confidence field.

## Restoring exported records

Concepts exported by `aekf export okf` carry `x-aekf-id`,
`x-aekf-confidence`, and other `x-aekf-*` keys. When those keys are present
the importer restores the exact exported record rather than splitting its body
into new paragraphs: identity, text, confidence, status, verification, and
expiry are preserved. Export-rendered evidence and relation blocks are
stripped from the restored text, and Markdown links still import as untyped
`references` relations. Original authorship, source titles, and typed relation
metadata are reported as dropped metadata; freshness and confidence are
recomputed or dropped when invalid.

To keep exported claim ids such as `g1.c1`, import with the matching agent
namespace, or leave `-agent` empty so the single namespace is inferred. An
`x-aekf-id` that belongs to another agent, is malformed, or collides with an
allocated id is reported and replaced by a new journal-local id. The
`x-aekf-freshness` historical signal is display metadata only: freshness is
recomputed from the imported fingerprints and deadlines.

For example, export the memory-loop snapshot and import it back:

```bash
aekf export okf -o out/memory-loop-okf -C . -pin-only -rev 4d7648edd659 examples/memory-loop.aekf
aekf import okf -o out/restored.aekf out/memory-loop-okf
```

The drun task `xdrun okf-roundtrip` runs the equivalent round trip in a
temporary directory and lints the imported journal.

## Library

```go
import "github.com/phillarmonic/aekf/aekf/okf"

res, err := okf.Import("path/to/bundle", okf.ImportOptions{
    Agent: "g1", // empty infers the exported namespace
})
err = okf.WriteImport("out/imported.aekf", res)
_ = res.Journal
_ = res.Records
_ = res.Counts
_ = res.Findings
```

`okf.Import` is pure and deterministic; `okf.WriteImport` creates the new
journal file exclusively. See the [Go library](../library.md) and
[CLI](../cli.md) references, and [Publish to OKF](publish-to-okf.md) for the
export direction.

## Round-trip limits

OKF carries a projection, not the whole AEKF log. Exploration and action
history, questions, hypotheses, decisions, summaries, next actions, custom
record types, content bytes, snapshot provenance, and relation typing do not
round-trip. Export relation links arrive as untyped `references` edges, and
computation contracts are reported and dropped. Keep the original AEKF
document when that history must survive.
