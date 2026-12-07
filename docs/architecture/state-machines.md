# State machines

This page states which state machines are explicit, which implicit state is
accepted, and the test that guards each explicit machine.

## Policy

- Use one state value when two flags can form an illegal combination, or when a
  lifecycle has more than two phases.
- Keep one bool when it gates one branch.
- Keep independent bits when the flags are facts, not phases.
- Put transitions in one owner function. A test asserts that an illegal
  transition changes nothing.

## Explicit machines

| Machine | Owner | States | Guard |
| --- | --- | --- | --- |
| LSP session | `internal/lsp/session.go` | uninitialized, initialized, shutdown | `TestCodeActionRequiresCurrentPublishedIdentityAndVersionedEdits` |
| Document projection cursor | `internal/ass/renderer/document_cursor.go` | section, Style Format, Event Format, ScriptType flag | renderer projection tests |
| Tag transitions | `internal/semantic/effective.go` | independent transition fields | `tag_branch_test.go` |

The LSP session is the case that motivates the policy. Two booleans could
represent an illegal state; the enum removes it. The tag transition value is
not a phase enum: its fields are independent facts, so they stay separate.

## Accepted implicit state

These machines stay as they are. An enum would add no safety.

- `semantic.slotStore`: per-slot `present`, `known`, owner, uncertain, and
  latch bits. They are independent facts. The store methods own the
  transitions.
- `semantic.evaluator`: `baseValid`, `proofsDisabled`, and
  `collisionDisabled` are independent safety facts.
- Parser cursors: `ass.ParseConcreteDocument`, `ass.ParseConcreteDialogue`,
  and `ass.ParseDrawing` keep local section, offset, and accumulator state.
  They are not lifecycles.

## Verification

- Add a transition test for each explicit state value, including an illegal
  transition that must change nothing.
- Run `go test ./...` and the pinned CLI contract test. Do not change
  diagnostics or SafeFix authorization in a state-only change.
