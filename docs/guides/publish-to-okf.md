---
description: "Export live AEKF observations and claims as a deterministic OKF v0.3 bundle and validate it."
icon: lucide/upload
---

# Publish to OKF

`aekf export okf` writes a portable Open Knowledge Format v0.3 bundle from the
observations and claims a reader should trust today. The projection is
deterministic: the same input, clock, and checkout produce byte-identical
files. The full field mapping is in
[ADR 0001](../adr/0001-verification-expiry-okf.md).

## Write a bundle

```bash
aekf export okf -o out/aekf-okf -C . -pin-only -rev 4d7648edd659 examples/memory-loop.aekf
aekf export okf -o out/aekf-metadata -C . -pin-only -rev 4d7648edd659 -title "AEKF memory loop" -description "How this repository works" -license Apache-2.0 examples/memory-loop.aekf
```

The first command prints:

```text
exported 18 concepts to out/aekf-okf
```

The pin flags treat the bundled snapshot's old revision as current; the
[Freshness and skipped records](#freshness-and-skipped-records) section explains
why.

`-o OUT` is required and must name a new path. An existing file or directory
is refused and left untouched. `-title`, `-description`, and `-license` set
the root `index.md` metadata; the title defaults to `AEKF knowledge export`
and the description reports the exported concept count.

The output tree is sorted and indexed:

```text
index.md                  root index with okf_version "0.3"
claims/index.md           concept links in record-id order
claims/g1.c1.md           one concept per exported C record
observations/index.md     concept links in record-id order
observations/g1.o1.md     one concept per exported O record
```

## Freshness and skipped records

Freshness is evaluated the same way as `aekf stale`. `-C dir` picks the
subject checkout (default: the input file's directory), `-rev REV` picks the
compare revision (default `HEAD`), and `-pin-only` keeps the git pin and skips
fingerprint comparison inside a git work tree.

A record that is stale, disputed, rejected, or superseded is absent by default
and named in the skipped report:

```text
exported 12 concepts to out/aekf-okf
skipped 2 records:
  g1.c2 C superseded superseded_by=g1.c3
  g1.c6 C stale
```

A claim with an elapsed `stale_after` deadline, a malformed or repeated
deadline, a changed cited path, or propagated staleness is skipped as stale.
`-include-skipped` exports omitted rows instead:

- superseded rows get `status: deprecated` and `superseded_by` pointing at the
  exported replacement concept;
- disputed and rejected claims get `status: draft`;
- stale rows keep their recorded `stale_after` deadline when valid and always
  carry `x-aekf-freshness: stale`.

The bundled memory-loop snapshot pins an old revision. To export its records
as fresh when the checkout has moved past that pin, keep only the git pin and
compare it with itself:

```bash
aekf export okf -o out/memory-loop-okf -C . -pin-only -rev 4d7648edd659 examples/memory-loop.aekf
```

Without those flags the records correctly report as stale against the current
checkout and are skipped.

## What is projected

One concept is written per selected live `O` observation or `C` claim:

| OKF key | Source |
| --- | --- |
| `type` | `Observation` for `O`, `Claim` for `C` |
| `title`, `description` | first nonempty line and one-line form of record text |
| `tags` | `topic` trailing tags |
| `generated.by`, `generated.at` | resolved author actor and the record's `at` when present |
| `verified[]` | eligible independent `verifies` checks and their times |
| `sources[]` | publishable evidence citations and links to exported evidence concepts |
| `status` | `stable` for selected live rows |
| `stale_after` | the record deadline as an RFC 3339 UTC date-time |
| `x-aekf-id` | the original AEKF record id |
| `x-aekf-freshness` | computed freshness at export (`fresh`, `stale`, or `reverified`) |
| `x-aekf-confidence` | the record's confidence when present |
| `x-aekf-relations` | typed incoming and outgoing relations between exported concepts |

The Markdown body carries the record text. Evidence citations are rendered as
footnotes that share source ids with `sources[].id`. Relations between
exported concepts are rendered as prose links naming the relation type. A
`loc:` evidence path resolves through its declared `@subject` revision and URI:
`repo://owner/repo` becomes a public GitHub blob URL at the pinned revision.
External HTTP(S) or `repo://` citations stay as references. Evidence that cites
another exported observation or claim becomes a relative bundle link. Local
filesystem paths, `file:` URIs, and paths in non-public subjects are never
published as URIs.

Dropped from the projection and left in the AEKF source: exploration and action
history, questions, standalone hypotheses and decisions, summaries, next
actions, custom record types, content digests, file bytes, snapshot provenance,
fingerprints, and per-agent journal history. Keep the original AEKF document
when that history must survive.

## Library

```go
import "github.com/phillarmonic/aekf/aekf/okf"

res, err := okf.Export(doc, okf.ExportOptions{
    Title:       "AEKF memory loop",
    License:     "Apache-2.0",
    Now:         evaluationTime,
    WorkDir:     checkoutDir,
    IncludeSkipped: false,
})
err = okf.WriteExport("out/aekf-okf", res)
_ = res.Concepts
_ = res.Skipped
```

`okf.Export` is pure and returns the sorted files; `okf.WriteExport` creates
the new directory tree exclusively. See the
[Go library](../library.md) and [CLI](../cli.md) references.

## Validate the bundle

The upstream OKF validator checks conformance, frontmatter shape, footnotes,
and links. Point it at the exported directory:

```bash
python3 /path/to/open-knowledge-format/skills/okf-generate/scripts/validate.py out/memory-loop-okf --strict
```

The memory-loop export validates as conformant with zero errors, warnings, or
info findings. The vendored fixture in `aekf/okf/testdata/acme_retail` is pinned
to OKF commit `dfef2d1572aba0f9a1b7d305f6cf02836b62cce1` with its Apache-2.0
license and attribution.

## Round-trip limits

OKF carries a projection, not the whole AEKF log. Import restores exported
claims and observations from `x-aekf-id`, `x-aekf-confidence`, status,
verification, and expiry, but Markdown structure and relation typing do not
round-trip: relation links become untyped `references` edges, and
`x-aekf-freshness` is display metadata only. Recompute freshness in AEKF from
imported fingerprints and deadlines rather than trusting `x-aekf-freshness`.
Run `xdrun okf-roundtrip` to exercise the export and import round trip in a
temporary directory; `xdrun ci` runs it with the standard gate. See
[Import from OKF](import-okf.md) and the [glossary](../glossary.md) for OKF
terms.
