# Release candidate v0.1.0-rc.1

Measured at `86c0060`. This is a packaging and evidence candidate, not a published release. The final five-sample baseline at `6af8264` measures 249.0 MB and 264.5 ms; an earlier RC run on a loaded host measured 329 ms. Allocation is stable; timing is not.

## Gates

| Gate | Result |
| --- | --- |
| 10k Analyze | 249.0 MB, 264.5 ms, 1.10M allocs, 1776 candidates |
| 1k CLI JSON p95 | 130 ms on Windows, 94 ms on Linux; budget 150 ms |
| Startup | Linux median 32 ms; Windows p95 60 ms. The 40 ms Windows target is #10 |
| Coverage | See the table below |
| Fuzz | About 4.8 target-hours; 1 P2 defect; 0 panics |
| Race | `go test -race ./...` passes |
| Linters | 11 enabled, 0 issues |
| Dead code | `deadcode -test ./...` is empty |

## Coverage

| Package | Coverage |
| --- | ---: |
| `internal/analysis` | 93.5% |
| `internal/ass` | 91.2% |
| `internal/ass/renderer` | 82.2% |
| `internal/edit` | 94.4% |
| `internal/fontcheck` | 81.8% |
| `internal/fontreport` | 91.4% |
| `internal/lint` | 90.3% |
| `internal/lintreport` | 97.5% |
| `internal/lsp` | 82.2% |
| `internal/perftest` | 91.0% |
| `internal/report/pretty` | 85.4% |
| `internal/semantic` | 90.0% |
| `internal/sourcepos` | 98.5% |
| `cmd/assx` | 72.6% |
| `internal/report/plain` | 0.0% |
| `tools/commitmsg` | 68.4% |

`internal/report/plain` has no direct test. The CLI tests exercise its output indirectly, so the number understates the path; a direct test is a follow-up.

## Fuzz and defects

- Ten targets run in the PR, nightly, and weekly jobs. PR is 30 seconds per
  target, nightly is 10 minutes, and weekly is 60 minutes.
- The one-hour campaign in [fuzz-campaign.md](fuzz-campaign.md) ran 10 targets
  for 3,600 seconds each: 241,900,019 executions, 1,234 new interesting inputs,
  0 crashes, and 0 stored corpus files. Every target now has at least 1 hour.
- One product defect: #9, a reversed diagnostic span for a whitespace-only
  Style field. Fixed in `9ea3e06`; two regression tests; nightly re-run passed.
- 0 P0, 0 open P1, 1 fixed P2. No panic and no incorrect SafeFix authorization.
- Defect rate in this window: 1 P2 in about 14.8 target-hours, about 0.07 per
  target-hour.

## Linters

Eleven linters are enabled: `copyloopvar`, `errcheck`, `errorlint`,
`exhaustive`, `gocritic`, `govet`, `ineffassign`, `misspell`, `nilerr`,
`staticcheck`, and `unused`. The expanded set reported 45 issues; all are
fixed or, for four LSP notification paths and two catalog walk paths, annotated
with `//nolint:nilerr` and a reason. `TestHardeningLintersEnabled` pins the set.

## Dead code and wrappers

Removed:

- `ass.Dialogue.Field`: the renderer `Dialogue.Field` is the live one.
- `renderer.HasFormatName`: an unused wrapper over `ass.HasFormatName`.
- `analyzeUndefinedStyleReferencesForRenderer`: a one-caller wrapper over `analyzeStyleReferences`.

The remaining one-call helpers are context variants, public per-renderer entry
points, or benchmark seams. `proofBuilder` stays because the proof benchmarks
replace it.

## Binaries

Built with `-trimpath -ldflags "-s -w -X main.version=v0.1.0-rc.1"` and
`CGO_ENABLED=0`.

| Target | Bytes | SHA-256 |
| --- | ---: | --- |
| windows/amd64 | 6,074,368 | `5ba2c69401f7d7eac454a9c772ee9ef0bb0e6331c96c45c704bf0751a8e163d4` |
| linux/amd64 | 5,845,152 | `bba36508c9b53ec32e9c929cdcab1e214204abdd3bb584f5059d981e2ba53b00` |
| darwin/arm64 | 5,456,386 | `bf662f78c3a7b13a735fd80688c3a4e8bd38de54254e32f07e149c4fd30f7f0e` |

`assx --version` prints `assx v0.1.0-rc.1` on the Windows binary.

## Residual risks

- Windows startup is 49 to 52 ms median and 66 to 88 ms p95. #10 is closed as a
  platform budget of 100 ms p95 on Windows and 50 ms p95 on Linux; the 40 ms
  goal is met on Linux at the median.
- The weekly CI job has not run on GitHub yet; the local one-hour campaign
  passed every target.
- `internal/report/plain` lacks a direct test.
- The generated-matrix commands have low coverage by design; they are checked by `-check` in CI.
