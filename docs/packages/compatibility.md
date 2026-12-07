# Differential renderer compatibility

## API boundary

`semantic.CompareDialogue(concreteDialogue, profiles, options)` and
`semantic.CompareDocument(concreteDocument, profiles)` return typed pairwise
observations. `lint.AnalyzeCompatibility(dialogue, profiles)` and
`lint.AnalyzeDocumentCompatibility(document, profiles)` turn findings into
separate diagnostics. An empty target list selects libass + xy-VSFilter;
VSFilterMod is explicit and uses its pinned `_VSMOD` build.
Duplicate profiles are removed without changing caller order.

The default CLI selects libass primary and xy-VSFilter compatibility.
A single `--renderer` name selects only that primary and reports no comparisons.
An explicit empty compatibility value also selects only the primary.
Target-configured analysis normalizes and sorts profiles by renderer.
Compatibility diagnostics never become primary validity errors.
Compatibility APIs provide no edits or safety classification.
SafeFix requires proof for every caller-requested profile.
See [the evidence contract](../rules/verification.md) for application authorization.

Syntax stays in `internal/ass`; source partitioning and renderer evidence stay
in `internal/ass/renderer`; comparison of effective operations and scenario
selection stay in `internal/semantic`; rule selection and diagnostic rendering
stay in `internal/lint`. The formatter can reuse semantic findings without
importing lint.

## What a result means

Each finding names a source span, renderer pair, dimension, status, both
interpretations, explanation, and available citations. Statuses are:

| Status | Meaning within the named dimension |
| --- | --- |
| `equivalent` | Verified observations agree for this dimension only. |
| `divergent` | Independently interpreted, source-backed observations differ. |
| `not-comparable` | The profiles read different source bytes for the record, so no per-tag comparison runs. |
| `ignored-or-unsupported` | Both profiles ignore or do not support the construct; this does not prove useful rendering. |
| `unresolved` | A missing model, inferred evidence, or malformed expression prevents a conclusion. |

Dimensions distinguish dispatch, arguments, accepted/rejected signatures,
application, first-wins ownership, explicit behavior scenarios, tracked state,
and document record layouts. Multiple failures at one span survive diagnostic
deduplication. Findings are deterministic in source and requested target order.
`dispatch` reports proven differences; `unresolved` reports unresolved or ignored
compatibility observations. The diagnostic `field` identifies the dimension
and `renderer` identifies both pinned profiles.
These findings are separate from renderer-local validity diagnostics.

Each profile resolves and evaluates the same neutral source independently.
Observer data is detached before retention and shared as read-only snapshots
across dimensions, so a finding does not repeatedly copy a large state event.
Nested operations have separate observations rather than duplicated recursive
child views. Ownership refers to original
source spans, not tag indices that can differ between profile operation
streams. Nested constructs absent from one stream remain unresolved.

Verified signatures establish argument shapes, not complete state semantics.
Application conclusions require accepted/rejected signatures and certain
transitions. Operations with first-wins ownership additionally require verified
repeat behavior; ordinary assignments do not depend on latch evidence. The
tracked-state dimension shares that gate. Under it, equal known slot
transitions and an equal active Style report `equivalent` for the compared
observations; a known difference reports `divergent`. Outside the gate, state
agreement stays unresolved. Equal tracked state still does not promise
pixel-identical rendering; no `equivalent` dimension does.

## Evidence and reference cases

`docs/reference/ass-tags.xml` explicitly scopes verified scenario cells. The generated
matrix now retains those rows alongside signatures. Missing rows do not inherit
editorial scenario defaults, `status="S"` and unverified renderer cells cannot
prove equivalence. Scenario `requires` metadata guards the VSFilterMod outcome
even when the command itself is core, such as the optional argument-consuming
`fsc` handler.
Disabled branches stay unresolved unless separately verified.
Scenario candidates come from both interpretations. Each candidate's domain is
checked independently on each side before its pinned outcomes are compared;
reversing the renderer pair preserves dimensions and statuses. Rectangular
rounding requires four fully parsed numeric coordinates on both sides, while
empty-component normalization is a parser-level observation independent of
accepted arity. A repeat outcome requires an occupied latch on each side.
Missing or inapplicable evidence remains unresolved.
Distinct labels alone do not prove an
invocation difference: `zero` versus `restored` can produce the same value,
and an integer relative `fs` argument does not reveal fractional truncation.
Reset mechanism differences therefore remain unresolved; the font-size parser
comparison requires exact fractional input.

- `\fsvp6` selects traditional `\fs` with argument `vp6`, versus Mod's
  extension `\fsvp` with argument `6`. Dispatch diverges. The Mod extension has
  a verified signature and modeled scalar state.
- `\frs10` similarly selects traditional `\fr` versus Mod's `\frs`.
- `\pos(1,2,3)` is source-verified rejected by traditional profiles and
  accepted by the pinned Mod build. With a later `\pos(4,5)`, ownership
  diverges while tracked position state stays unresolved.
- `\pos(1,,2)` discards the empty component in all three pinned parsers.
  Each consumes two arguments and can claim the position latch; a subsequent
  valid position has the same source-aligned first owner. The shared resolver
  normalizes parameters while retaining every surviving raw argument's
  original source span.
- `\blend(add)` reaches Mod's **blend** branch when enabled. The earlier claim
  that `be` shadows it contradicts the pinned source: `blend`
  begins with `bl`, not `be`. Traditional profiles select `b`; parenthesized
  prefix/suffix consumption and unmodeled extension state stay unresolved.
  See Mod `RTS.cpp:2548-2557,3716-3730` at
  `7a00567e4a49b6310691b9a6791646b2a018bfa2` and the existing matrix note.
- Verified scenario rows expose blur limits, legacy alignment mapping,
  rectangular clip rounding, charset effects, and reversed move windows.
  For example, `\be200` remains unresolved across traditional profiles
  because the relevant xy scenario cell is unverified.
- `\clip(1.5,,0,10,10)` and `\iclip(1.5,,0,10,10)` become verified
  rectangles in both traditional parsers after empty-component removal, so
  their rounding difference remains visible in either profile order. A true
  five-argument shape or malformed/partially parsed coordinates cannot borrow
  the rounding proof. Conversion overflow and exponent forms that Mod's
  `wcstol` does not fully consume also remain unresolved.

## Document and Style scope

Profiles independently partition ASS v4+ Style and Dialogue records from the
lossless document. libass honors Format names; xy-VSFilter and VSFilterMod
consume fixed field positions. Actor/Name aliases are normalized. Custom
Style or event field order therefore produces a source-backed layout
comparison instead of inheriting one common legacy parse.

Keyword spelling also follows the profile: libass ignores nonexact `Format:`
record keywords while the VSFilter loaders ignore Format records altogether.
Each profile's own Text span is evaluated with Style inputs derived from its
own record layout. Document observations retain absolute decoded-source spans;
lint maps them to physical lines, including CR, LF, and CRLF. Records dropped
by the historical parser remain visible to compatibility analysis.

When two profiles read different bytes as Text for one record, that record is
not comparable. The layout finding keeps the `not-comparable` status, and no
per-tag comparison runs on that record. Each profile still evaluates its own
Text span and Style inputs.

This API verifies source partitioning, not full renderer document loading.
Unsupported dialects, malformed framing, unresolved resets, drawing, karaoke,
and time-dependent transforms remain explicitly unresolved where no sufficient
model/evidence exists. Shared Style canonicalization is an input to the partial
evaluator and cannot authorize Style or pixel equivalence. This boundary avoids
duplicating a complete renderer document loader.

## Style field conversion evidence

[the Style field matrix](../reference/ass-style-fields.xml) records the raw-text-to-value
conversion of each Style field for each pinned renderer. It is separate from
[the tag matrix](../reference/ass-tags.xml). Style fields have no arity, no prefix
dispatch and no paren form, so they cannot use the tag schema. The tag matrix
owns override-tag dispatch. This matrix owns Style value conversion.

The two matrices share the pins, the V/S status, the explicit `verified` scope
and the cite tokens. They do not share a schema. The generator
`internal/ass/renderer/cmd/genstylematrix` emits
`internal/ass/renderer/style_matrix_generated.go`. CI runs it with `-check`.

Each row states a parse step and a post step. A cited row names the pinned line
for its own renderer. A row without a citation must use `unmodeled` for both
steps, so an unverified conversion cannot read as evidence.

This matrix records conversion and drawing evidence. Style validation checks
colour syntax and the ASS v4+ `Alignment` range. Selected renderer comparisons
also report two specific BorderStyle differences. border-box reports box scaling;
border-mode reports mode selection. These rules do not assert complete Style or frame
equivalence. Their conditions are defined in [the condition catalog](../reference/catalog.md).

A Style row is not reported only because its value conversion is unresolved. The
conversion alone does not justify a per-line warning.
The earlier `document/style-values` observation emitted one unresolved finding
for every Style row whenever two profiles were compared. That observation is
removed: it carried no actionable detail and it duplicated the per-field checks
above.

The matrix records these limits as deliberate decisions:

- Colour byte order was not followed to the drawn pixel. libass byte-swaps at
  parse; xy-VSFilter reverses red and blue at use. Only the valid digit in the
  selected base is checked. Equivalence is out of scope.
- `Alignment` is checked as a numpad value in 1 to 9. The source paths select
  the same ordinary positions in that range. The matrix also records invalid
  values, SSA conversion, and override handling. In VSFilter, zero or negative
  Style alignment can prevent `\an` and `\a` from taking effect.
- `BorderStyle` has no accepted-set check. style-integer still checks fractional
  integer input. The matrix now traces mode selection through drawing. Value 4
  selects a whole-event background only in libass. Value 3 selects boxes in
  all three renderers, but geometry, scaling, and draw-pass tests differ.
  border-box reports positive non-100-percent box scaling when comparing Mod with
  either traditional renderer. border-mode reports the value-4 mode difference.
  Both use the resolved BorderStyle field span and selected profile pair.
  Neither rule supplies edits or applies to single-profile validation.
  Matching modes do not prove frame equivalence.
- The VSFilterMod `Spacing` clamp is `_VSMOD`-gated (patch f002). The pinned
  source does not resolve the clamped value, so this field is ignored and
  documented, not checked.
- `Justify` is not read from ASS Style rows by the pinned loaders. The earlier
  libass citation was from its host override API. libass reads that API value
  during line layout. The matrix records this distinction. The field remains
  unmodeled, and assx does not report an issue for it.

## Validation

```sh
go test ./... -count=1
go test -race ./internal/semantic ./internal/lint ./internal/ass/renderer -count=1
go vet ./...
go build -o dist/assx ./cmd/assx
(cd internal/ass/renderer && go run ./cmd/genmatrix -check)
(cd internal/ass/renderer && go run ./cmd/genstylematrix -check)
go test ./internal/semantic -run '^$' -bench '^BenchmarkCompareDialogue$' -benchmem
```

Regression tests cover independent prefix dispatch, signature acceptance,
first-wins ownership and state, empty-component consumption, verified and
unverified scenarios, nested transforms, malformed clips,
resets, drawing, karaoke, detached observations, source spans, deduplication,
custom document layouts, physical lines, and the absence of compatibility
fixes. All three pinned parsers' empty-component removal and the first-wins
arity differences are source-pinned in the matrix. Profile-order, invocation
domain, scalar-application, build-guard, and mechanism-label regressions
prevent unsupported scenario conclusions.
