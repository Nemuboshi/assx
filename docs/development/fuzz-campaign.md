# One-hour fuzz campaign

Date: 2026-12-08. Code: `86c0060`. Command per target:

```
go test <package> -run '^$' -fuzz '^<target>$' -fuzztime=60m -parallel=1 -timeout=70m
```

Ten targets ran in parallel, one worker each, for 3,600 seconds of wall time per target.

| Target | Elapsed | Executions | New interesting | Result |
| --- | ---: | ---: | ---: | --- |
| `FuzzConcreteDialogueSourceCoverage` | 1h0m0s | 36,550,353 | 25 | PASS |
| `FuzzConcreteDocumentLineCoverage` | 1h0m0s | 33,634,851 | 24 | PASS |
| `FuzzDecodeSource` | 1h0m0s | 36,730,760 | 1 | PASS |
| `FuzzEditApply` | 1h0m0s | 39,951,604 | 0 | PASS |
| `FuzzEvaluateResolved` | 1h0m0s | 15,643,524 | 150 | PASS |
| `FuzzFrameReader` | 1h0m0s | 19,366,455 | 69 | PASS |
| `FuzzLintAnalyzeDocument` | 1h0m1s | 2,998,229 | 422 | PASS |
| `FuzzProfileResolve` | 1h0m0s | 19,943,830 | 36 | PASS |
| `FuzzProofBatchBuild` | 1h0m0s | 7,877,251 | 417 | PASS |
| `FuzzRecognizeParsed` | 1h0m0s | 29,203,162 | 90 | PASS |

Total: 241,900,019 executions, 1,234 new interesting inputs, 0 crashes, 0 stored corpus files.

## CI schedule

- PR: 30 seconds per target.
- Nightly: 10 minutes per target, 02:00 Asia/Shanghai.
- Weekly: 60 minutes per target, Sunday 02:00 Asia/Shanghai, with a manual
  `workflow_dispatch` path.

`TestCIFuzzTargetsCoverEveryFuzzFunction` requires every target to appear in
all three matrices. A failure uploads `**/testdata/fuzz` as an artifact.
