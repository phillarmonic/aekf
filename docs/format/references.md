---
description: "Cite records, locations, and symbols, and write compact action records."
icon: lucide/link
---

# References, terse actions, locations

## Reference forms

A field may name a record, a fragment, several records, or an external
location:

```aekf
o1
o1,o4,o7
g1.o7
g1.o1,g1.o4
g1.o7#L88-L121
f1#L88-L121
f2#bytes=100-400
x1#L24-L44
loc:auth/session.go#L88-L121
sym:phpruntime.VariantMismatchError
repo://host/project@rev/path
https://example.com/doc
```

Canonical fragments:

```text
#Lstart          single line
#Lstart-Lend     line range
#bytes=start-end byte range
#symbol=name     named symbol
```

A fragment that begins `L<digit>` or `bytes=` must match that grammar;
malformed ones warn. Other shapes are accepted as source-specific extensions.

Scheme-qualified refs (`loc:`, `sym:`, `repo://`, `https://`, …) are
**external**: they need not resolve to a document id. Use `loc:` for a
one-off path instead of minting `F`. Promote a path cited often to an `X` and
cite fragments on that id. `aekf hints` suggests those promotions.

Namespaced record ids (`g1.o7`) are the same reference grammar: the base is
the full identifier, then an optional fragment. Journals must cite the
namespaced form, not a bare local id.

`sym:` cites a language symbol without a line range (stable when code moves).
An `X` whose `canonical_key` is that `sym:` ref owns the symbol; matching
`sym:` refs resolve to that entity. `aekf hints` also suggests symbol
promotions.

Path roots (`@def|root|…`) expand only inside `loc:` refs. See
[Directives](directives.md).

In a multi-subject document, hints group citations by `(subject, path)` so
the same relative path in two repos does not merge into one count.

## Terse actions

Repetitive `A` lines waste tokens on constant `exploration`, `source`, and
`status`. Compact spelling:

```aekf
¤<id>|<verb>|<target>
```

Optional fourth field overrides status (default `done`). Expansion:

- `exploration`: nearest preceding `E`
- `source`: `@def|default|source|<id>`, else the sole `@def|source`, else empty
- `status`: fourth field or `done`

The result is a normal `A` with a real id (observations can cite it). The
parser keeps the terse `Raw` line so token stats count the compact source.
Lint warns if there is no preceding `E`, and hints if no default source
resolves. Use full `A` when source, exploration, or status is not the default.

## Inherited observation locations

If evidence starts with `#`, the parser prepends the cited action’s target as
`loc:<target><fragment>`:

```aekf
A|a5|e1|inspect|src1|apps/server/src/bin.ts|done
O|o6|e1|a5|#L1-L15|The entry builds an Effect CLI
```

Inheritance runs after terse expansion. The compact source is what token
accounting sees. Use a full `loc:` when the observation is about a different
file. Lint warns if the fragment stays bare because the action has no
resolvable target.

`aekf hints` ignores inherited (bare-fragment) evidence so it does not
recommend promoting paths that were never written in the source.
