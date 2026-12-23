---
description: "See AEKF's current limits: unauthenticated actors, file-level staleness, false positives, unhashable sources, single-implementation status, readability, and import losses."
icon: lucide/shield-check
---

# Limitations

AEKF is an append-only format and Go toolset for coding agents. These are the
known limits of what it does today, including the measured behaviour behind
them.

## Unauthenticated actors

Trust tiers are advisory labels computed from declarations in the document.
There are no signatures, access rights, or identity checks. Anyone who can
edit the file can declare `human:maya` and append a `verifies` relation with
that actor. AEKF checks that the verifier is a declared actor, that the check
is independent, current, and not from the future, and that the target is not
stale; it cannot prove that a person actually reviewed the claim. A team or
process actor never reaches `human-reviewed`. See
[Trust and verification](format/trust.md).

## File-level staleness

Freshness comes from Git diffs and SHA-256 file fingerprints. A path is
changed when either detector fires. The engine does not parse code or compare
semantics, so a comment-only or formatting-only edit still marks every claim
that cites that file stale. A claim can also become stale through propagation
from an observation or supporting record even when its own cited files did not
change. Freshness labels are computed, never written onto an existing line,
so a stale label can change again when the evidence is re-verified or the
subject is re-pinned.

## False positives and the accuracy corpus

The [hand-labelled accuracy corpus](performance.md#staleness-accuracy) has 35
evaluated claim labels across seven cases: 6 expected stale and 29 expected
fresh. `aekf stale` detected 5 of 6 expected-stale claims and correctly left
24 of 29 expected-fresh claims fresh.

The measured false-positive result is **5 expected-fresh claims wrongly flagged
stale**, all from comment-only edits: 3 in `session-comment-only` and 2 in
`health-comment-only`. No claim was wrongly flagged in the baseline,
fact-change, or unrelated-file cases. The one miss was
`retry-fact-change-missing-fingerprint`: the fixture cites `retry.go`
without a fingerprint, so the change could not be seen outside Git.

Those false positives are the direct cost of file-level staleness. A claim is
flagged for review when a cited file's bytes change, which is safe for
correctness and noisy for comments. The corpus is small and hand-labelled;
treat 5 of 6 detected and 5 false positives as the current measurement on that
corpus, not as a guarantee for every repository.

## Unhashable and unpublishable sources

A fingerprint can only be checked for a file whose bytes were hashed and
recorded. Several kinds of evidence cannot be checked that way:

- A `loc:` citation without an `@fingerprint` cannot be detected outside a
  Git work tree. That is the source of the one missed stale claim above.
- Git detection needs the pinned revision in the checkout. A shallow clone
  missing that revision makes `aekf stale` exit with code 1 and emit no
  labels until the history is fetched.
- External HTTP(S) URLs, `repo://` URIs, scope descriptors, and references to
  directories or generated artifacts are kept as pointers, not hashed
  content. A change at the other end does not mark the claim stale.
- OKF export never publishes a local filesystem path or a path in a non-public
  subject as a URI. File bytes, digests, media types, fingerprints, and
  snapshot provenance stay in the AEKF source, so an OKF reader has no hash
  to compare against a live file.
- Importing an OKF bundle fingerprints the bundle files themselves, but a
  source citation alone does not establish a repository fingerprint for the
  external artifact it names.

## Single-implementation status

AEKF/2 has one implementation: the Go module, CLI, and MCP server in this
repository. There is no second independent implementation, no published
conformance suite from another party, and no foundation or standards body
behind it. The first public release is still pending. OKF itself is also
pre-1.0: OKF v0.3 may introduce breaking changes in a minor version, with a
listed consumer fallback where one exists.

Everything runs locally over files and an optional SQLite catalog. There is no
hosted service. Embeddings call an OpenAI-compatible endpoint or use a
deterministic mock in tests. Semantic ranking is brute force until a live
catalog routinely holds more than about 10,000 vectors or p95 ranking exceeds
50 ms; see [Performance](performance.md#ann-threshold).

## Readability

The raw format is built for appending and diffing, not for reading as prose.
A journal line is pipe-delimited and identifiers are often namespaced, and
terse actions start with `¤`. Agents and tools handle that well; people
usually want a rendered view. `aekf render` produces a lean context pack with
current claims first, and `aekf export okf` produces Markdown concepts for
human readers. In [the token comparison](performance.md#token-comparison),
raw AEKF is 322 tokens larger than the rendered context pack for the
memory-loop example, while still smaller than the OKF export because the OKF
bundle carries headings, footnotes, and metadata. Use OKF when the primary
audience is a person or a tool that expects Markdown.

## Import losses

OKF carries a projection, not the whole AEKF log. Export drops exploration and
action history, questions, standalone hypotheses and decisions, summaries,
next actions, custom record types, content digests, file bytes, snapshot
provenance, fingerprints, and per-agent journal history. Keep the original
AEKF document when that history must survive.

Import from OKF has its own losses and reports them:

- Source credibility fields such as `author`, `usage_count`, and
  `last_modified`, usage windows, and the root bundle title, description, and
  license are reported rather than stored as factual rows.
- Computation contracts (`runtime`, `parameters`, `computation`,
  `executor`, and `attester`) are dropped and reported. Nothing in the
  bundle is executed or recorded as attested.
- Subdirectory `index.md` files and `log.md` files are skipped because they
  carry no journal state. `draft` and unknown statuses are skipped; a
  `deprecated` claim becomes `superseded` when its replacement imports.
- Markdown structure and typed relations do not round-trip: links become
  untyped `references` edges. `x-aekf-freshness` is display metadata only, so
  freshness is recomputed from imported fingerprints and deadlines.
- External filesystem paths, escaping paths, broken bundle references, and
  malformed deadlines are left unread and reported instead of being imported
  as fresh. Authorship is reported separately because the import journal owns
  its single namespace.

The full field-by-field behaviour is in [Publish to OKF](guides/publish-to-okf.md),
[Import from OKF](guides/import-okf.md), and
[ADR 0001](adr/0001-verification-expiry-okf.md).

## Other current limits

- **Not a replacement for source or Git history.** AEKF stores claims and
  evidence pointers. The code and Git history remain the source of truth.
- **Append-only editing.** Existing AEKF lines are never rewritten.
  Corrections append superseding records; merge and compaction write a new
  document instead of editing inputs.
- **Large semantic catalogs.** Semantic ranking stays brute force until the
  threshold above is crossed; there is no ANN index yet.
- **Comparison scope.** The choice between AEKF and OKF is covered in
  [AEKF vs OKF](vs-okf.md).
