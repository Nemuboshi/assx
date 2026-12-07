# Lint pipeline

This page states the request path and the failures that must stay closed. The
package pages own their APIs.

## Layer dependencies

`go test ./tools/docguard -run TestPackageLayers` holds the allowed import
edges. Add an edge only with the code that needs it, and update the table in the
same change. `internal/ass` stays independent of `spec` and `renderer`, so the
concrete syntax tree carries no renderer policy.

## Request path

`cmd/assx` runs `ass.DecodeSource`, `ass.ParseSource`, `ass.RecognizeParsed`,
then `analysis.Analyze`. Analysis calls `lint.Discover` and holds the result.
Discovery prepares one projected view per target, runs the primary document and
dialogue passes, stamps their observations, applies compared resolutions, then
runs portability and compatibility. `assemble` merges observations and derives
severity; `policy.apply` filters and disables conditions. The CLI proves
candidates only when it needs an edit, and writes a file only after a byte-exact
round trip.

Compared renderers contribute resolution-level observations (`arity`,
`unknown-tag`, `unresolved`) and their own karaoke and drawing observers. Their
observations never authorize a fix.

## Editor path

The language server publishes findings without proof. A code action reanalyzes
the current snapshot, proves one finding, applies the edit group in memory, and
returns a versioned edit. The diagnostic `Data` field binds the document version
and settings generation; a stale identity yields no action. `docs/usage/lsp.md`
owns the protocol behavior.

## Invariants

| Invariant | Check |
| --- | --- |
| Discovery records candidates but builds no proof | `TestSessionDiscoveryStripsSafeFixAndNeverBuildsProof` |
| Different dialogue text is not compared per tag | `TestDefaultTargetsDoNotCompareDifferentText`, `TestComparedKaraokeSplitsProjectedTexts` |
| A compared renderer observes karaoke without replacing the primary finding | `TestComparedKaraokeAddsObservation` |
| SafeFix requires one proof for the complete edit group across every target | `TestHTMLBarrierRejectsCombinedEditGroup`, `TestApplyRechecksCombinedIndependentProofGroups` |
| A VSFilter target refuses a dialogue edit that changes its HTML tag sequence | `TestHTMLBarrierRejectsCombinedEditGroup` |
| A code action requires the current published identity and versioned edits | `TestCodeActionRequiresCurrentPublishedIdentityAndVersionedEdits` |
| Equal modeled state does not prove equal frames | `tools/rendercheck` in the CI render-equivalence job |
