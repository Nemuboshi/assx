# Renderer-scoped lint validation

The run order and the proof boundary are in [the lint pipeline](../architecture/lint-pipeline.md).

## Current API boundary

`lint.AnalyzeForRenderer(dialogue, profile)` evaluates a **single pinned
renderer** for one dialogue. Document analysis runs through
`lint.Discover` and checks headers, event fields, Style definitions/references,
drawing syntax, and karaoke timing. These observation-only paths do not
authorize edits.
`Discover` accepts a primary profile and compatibility profiles.
VSFilter primaries project fixed ASS v4+ record slots, including when Format fields differ.
Style and Dialogue rows form separate groups.
A group projects only when every row has a known ASS v4+ layout.
Unknown groups keep the parser's original fields. This is not a complete renderer
loader.
`Analyze` (one dialogue) and `Discover` (one document) call the same concrete/profile pipeline with libass primary and xy-VSFilter compatibility.
There is no historical input adapter or duplicate semantic path.

Only the renderer-neutral concrete syntax tree is used for naming and
argument resolution in every lint path. The selected `renderer.Profile`
owns prefix collisions, command identity, signature evidence, and conditional
build availability. The shared typed decoder takes the resulting explicit
policy. Lint does not mutate the registry or widen a universal `TagSpec.Counts`
list to legalize VSFilterMod-only shapes.

## Finding model

One diagnostic is one condition at one span. `renderers` lists the observations
that decided it, primary first, with the status that renderer produced.
`scenario` refines conditions that have several causes.

The primary renderer runs the dialogue rules and its observation is always
present. A compared renderer reports `arity`, `unknown-tag`, and `unresolved`
from its resolution. It also reports `value` and `font-comma` for a span that
already carries that finding, because those lint-side checks run for that span
only. Karaoke, layout, drawing, and no-effect stay primary-only, because a
compared resolution does not decide them.

`severity` is derived from the observations, not stored per rule: an error-class
condition is an error only when the primary observation is `rejected`; otherwise
it is a warning. Decorative conditions stay suggestions. A `rules` override
replaces the derived severity and can disable the condition entirely.

## Diagnostic scope and policy

- A single-profile analysis never supplies SafeFix edits or an edit safety
  classification. This holds for shared document checks and for the no-effect,
  redundant-style, and font APIs.
- Target-configured analysis supplies fixes only after it proves every requested
  profile. Application recomputes the authorized edits under the same primary and
  compatibility policy.
- A finding lists the observations that decided it, primary first. A compared
  observation appears for resolution-level conditions and for the value checks
  that run per finding.
- The proof rejects a dialogue edit when an xy-VSFilter or VSFilterMod target
  would consume a different HTML tag sequence after the edit. The check follows
  the renderer scan and compares the raw tag text. A block deletion that exposes
  `<b>` fails; an edit elsewhere on a line with a literal `<b>` stays available.
  The check uses the complete candidate group for the dialogue, so two edits
  that expose a tag only together are both refused. The diagnostic stays, but it
  carries no edit. libass-only targets keep their SafeFix edits because libass
  does not parse HTML in dialogue text.
- Before the document-wide proof build, a no-effect or redundant-style
  candidate is compared within its own dialogue. A failed comparison drops the
  candidate without parsing or preparing the whole document. On a document with
  more than 1,000 dialogues, one request then proves at most 64 candidates; the
  remaining findings keep their observation and lose the fix. The bound keeps
  proof evidence and report size finite on very large files.
- Compatibility observations name every compared renderer. Primary tag findings
  use dialogue-relative columns; document findings use physical-line columns.
  Findings keep stable source ordering.
- An error finding produces exit status 1. Warning and suggestion findings do
  not.
- First-wins effects and reset/style provenance come from the semantic evaluator.
  Lint keeps no second state engine.

The [condition catalog](../reference/catalog.md) defines each condition, its
scenario space, and its limits. The profile page owns prefix collisions
and build availability: [profiles](profiles.md). The comparison APIs own
differential results: [compatibility](compatibility.md).

## Regression and performance

`renderer_validation_test.go` exercises independently resolved positions,
prefix collisions, nested transforms, malformed clips,
first-wins outcomes, Style references, karaoke, drawing, source locations,
deterministic ordering, JSON compatibility, and the single-profile SafeFix
barrier. The default CLI golden contracts remain authoritative; do not update
them without independently verified renderer evidence.

Run `go test ./... -count=1`, the pinned CLI contract test,
`go test -race ./internal/lint ./internal/semantic`, `go vet ./...`, and
`go build -o dist/assx ./cmd/assx`. Compare
`go test ./internal/lint -run '^$' -bench '^BenchmarkAnalyzeDocumentRenderer$' -benchmem`
on the same environment, noting that scoped resolution intentionally
requires additional source and signature processing.
