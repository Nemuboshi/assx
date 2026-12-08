# Performance benchmarks

The benchmark suite separates source parsing, dialogue CST construction,
effective-state evaluation, lint analysis, and complete parse-and-lint work.
This is a measurement harness, not a production optimization.

## Workloads

Four deterministic, hand-curated **synthetic but production-shaped** ASS files
are checked in under `testdata/perf/`. Each has complete Script Info, Styles,
and Events sections.

| Fixture | Dialogues | Intended feature coverage |
| --- | ---: | --- |
| `dialogue.ass` | 96 | Mostly plain multilingual dialogue, punctuation and line breaks |
| `typesetting.ass` | 48 | Signs, positioning, resets, karaoke, clipping and style switching |
| `drawing.ass` | 32 | Vector drawings, bezier paths, rectangular/vector clipping |
| `transforms.ass` | 48 | Nested/repeated transforms, resets and animated properties |
| `long_10000` | 10,000 | Deterministically cycles through all four checked-in files' Dialogue lines |
| `scaling_250` … `scaling_10000` | 250, 1000, 4000, 10000 | Curated dialogue lines under one header, each prefixed with one no-effect override block |
| `late_candidate_failure_250` … `_10000` | 250, 1000, 4000, 10000 | Uniform benchmark dialogues; one unknown tag in the final dialogue revokes its three SafeFix candidates |
| `style_edit_proof_250` | 250 | One fractional-integer Style field edit plus three proved no-effect edits per dialogue (750 dialogue proofs) |

`internal/perftest.Long` constructs the long document and
`internal/perftest.Scaling` the scaling documents **before benchmark
timing**; no bulky generated file is tracked. `internal/perftest.StyleEdit`
builds the Style-edit workload the same way. The late-proof-failure workload
reuses `benchmarkASSDocument` and replaces the final dialogue's override
block with an unknown tag. Existing synthetic benchmarks remain available,
including `nested_1000` as a pathological stress case.
The lint stage records `cand/op` (SafeFix candidates) and the semantic
compatibility stage records `finding/op`, so allocation cost is readable per
candidate. Stage tests assert fixture findings and fixed output before any
timing.
These feature-focused fixtures are not an empirical sample of real subtitle
frequency distributions. Licensed/anonymized real-world corpus input may be
a useful later extension.

## Timed regions

| Benchmark | What is timed per operation |
| --- | --- |
| `BenchmarkParseConcreteDialogueFixtures` | Lossless CST parsing for each Dialogue, without document parsing |
| `BenchmarkParseSourceFixtures` | Physical parse only: lines, records, cells, spans. No default view. |
| `BenchmarkDefaultDocumentFixtures` | Default document view from a physical parse. The parse is outside the timer. |
| `BenchmarkEvaluateDialogue` | Explicit libass effective-state evaluation on pre-parsed CSTs |
| `BenchmarkCompareDialogue` | Pairwise compatibility comparison on pre-parsed CSTs |
| `BenchmarkAnalyzeDocumentFixtures` | Discovery plus every SafeFix proof attempt through `Discover` and `ProveFixes`, on a pre-parsed source, including the `late_candidate_failure_N` and `style_edit_proof_N` stages. `cand/op` reports attempted candidates, including failed proofs. |
| `BenchmarkDiscoveryFixtures` | Discovery analysis after one shared view preparation. Parse and view preparation are outside the timer. |
| `BenchmarkSessionDiscovery` | Full `lint.Discover` on a parsed source: view preparation, every lint pass, and candidate recording. No SafeFix proof construction. |
| `BenchmarkParseAndAnalyzeDocumentFixtures` | Complete default document view plus document analysis |

The scaling fixtures (`scaling_250` … `scaling_10000`) separate source-size
growth from feature mix. `long_10000` and `scaling_*` include SafeFix proof
attempts, so read `ns/op` with `cand/op`. `late_candidate_failure_*` isolates a
failing proof at the end of the document, and `style_edit_proof_250` isolates
Style and dialogue proofs. `BenchmarkSessionDiscovery` measures the same
documents with proof construction removed. `BenchmarkSessionProveFixes` and
`BenchmarkApplyFixesScaling` cover the proof and application stages.

Each operation processes one **whole fixture**. Fixture loading, large-input
construction, and prerequisite parsing are outside timed regions. Go reports
`ns/op`, `B/op`, and `allocs/op`; `cand/op` counts attempted SafeFix candidates;
some benchmarks also set bytes processed.

The allocation-heavy `long_10000` and `scaling_10000` cases show up to about a
2x spread between fresh-process samples on a 32 GB workstation. `B/op` and
`allocs/op` stay stable across those samples. Use allocation deltas as the
primary signal that the work changed, and wall time to confirm the user-visible
effect. Do not treat a single large-case `ns/op` sample as a regression.

## Reproduce and compare

Use the same benchmark environment and Go toolchain, preferably with background
processes minimized. Record the full commit, Go version, and OS/architecture.
Run each sample in a fresh process. One process with `-count=5` retains a
multi-gigabyte heap between samples and makes the large fixtures drift upward.
Before publishing benchmark samples, replace host-specific CPU metadata
with the value 'undisclosed' and omit processor models, core counts, and
other device details. Go appends the parallelism level to each benchmark
name (for example `-8`); strip that suffix before publishing.
Keep hardware-specific notes outside the repository.

~~~sh
{
  echo "# commit: $(git rev-parse HEAD)"
  echo "# measured: $(date -u +%F)"
  echo "# samples: 5"
  echo "# command: go test ./internal/ass ./internal/ass/renderer ./internal/semantic ./internal/lint -run '^$' -bench 'Benchmark(ParseSourceFixtures|DefaultDocumentFixtures|ParseConcreteDialogueFixtures|DiscoveryFixtures|SessionDiscovery|EvaluateDialogue|AnalyzeDocumentFixtures|ParseAndAnalyzeDocumentFixtures)$' -benchmem -benchtime=250ms -count=1, five fresh processes"
  for i in 1 2 3 4 5; do
    go test ./internal/ass ./internal/ass/renderer ./internal/semantic ./internal/lint \
      -run '^$' \
      -bench 'Benchmark(ParseSourceFixtures|DefaultDocumentFixtures|ParseConcreteDialogueFixtures|DiscoveryFixtures|SessionDiscovery|EvaluateDialogue|AnalyzeDocumentFixtures|ParseAndAnalyzeDocumentFixtures)$' \
      -benchmem -benchtime=250ms -count=1
  done
} > "docs/development/baseline-$(git rev-parse --short HEAD)-$(go env GOOS)-$(go env GOARCH).txt"
~~~

Run the **same** loop into `after.txt` on an optimization candidate. Install the
separate developer tool (not a project/runtime dependency), then compare
distributions rather than individual timing samples:

~~~sh
go install golang.org/x/perf/cmd/benchstat@latest
benchstat docs/development/baseline-<short-sha>-<os>-<arch>.txt after.txt
~~~

CI runs the new benchmarks once with `-benchtime=1x` as a smoke test, with
no fixed performance threshold: shared CI runners are noisy.

## Pinned baseline

The baseline file header records the measured commit, date, sample count, and
command. The file name carries the short commit and the OS/architecture.

- Raw benchstat input: [baseline-6af8264-windows-amd64.txt](baseline-6af8264-windows-amd64.txt)
- Environment: Windows/amd64, Go 1.27.4
- Sample settings: `-benchmem -benchtime=250ms -count=1`, five fresh processes
- Evidence contract: [the evidence contract](../rules/verification.md)

The baseline was measured at `6af8264`. The `cand/op` metric is measurement-only:
it adds one pass over the discovery findings to count candidates and no second
analysis.

Compare against it with equivalent software and hardware. Use `benchstat`.
A single-sample difference is not a regression.

## Latency budgets

Allocation budgets are enforced by `TestAllocationBudgets` in `internal/lint`.
Latency budgets are measured on a quiet machine; CI keeps only benchmark smoke
tests because shared runners are noisy.

| Path | Measurement | Budget |
| --- | --- | --- |
| `assx --format json`, 1k dialogues, Windows | p95 130 ms | 150 ms |
| `assx --format json`, 1k dialogues, Linux | p95 94 ms | 150 ms |
| `assx` startup, Windows | p95 66 to 88 ms | 100 ms |
| `assx` startup, Linux | p95 42 to 49 ms | 50 ms |
| LSP publish diagnostics, 1k dialogues | 23 ms, 24.3 MB | 50 ms |

The 40 ms startup goal is met on Linux at the median (32 ms), not on Windows
(49 to 52 ms median). #10 is closed as a platform budget: 100 ms p95 on
Windows and 50 ms p95 on Linux. Process creation and image scanning account
for the Windows gap; Go package init stays under 1 ms.

The v0.1.0-rc.1 numbers are in [release-candidate.md](release-candidate.md).
The Rust decision is in [rust-decision.md](rust-decision.md).

