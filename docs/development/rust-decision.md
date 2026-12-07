# Rust decision memo

## Decision

Stay on Go. Do not start a Rust core in this cycle.

The three data sets in #4 do not all point to the language or the state model.
A Rust prototype would not address the measured defect class, and the
maintenance record is too short to justify the rewrite.

## 1. Residual profile

At `86c0060`, the 10k-dialogue Analyze path is 249.1 MB, 329 ms, and 1.10M
allocs, with 1776 candidates. Week 3 measured 277 ms for the same hot path;
the RC run was on a loaded host. Week 3 cut the allocation volume by 44% and
removed the repeated per-occurrence compatibility work.

A CPU profile of the same workload attributes about 40% to 55% of flat
samples to the Go runtime and garbage collector, depending on host load. In the
post-campaign profile it is about 40%. Parse, evaluation, and proof work do not
reach the 70% share that #4 uses to justify a language change. The remaining
cost is allocation and GC, not a semantic bottleneck that Rust enums would
remove.

## 2. Defect types

The fuzz campaign found one product defect:

- #9: a whitespace-only Style field produced a reversed diagnostic span. This
  is an input-boundary and arithmetic error.

There were 0 P0 defects, 0 open P1 defects, and no panic or incorrect SafeFix
authorization. The 10-hour campaign in #11 found no new defect. The semantic
state model already uses typed slots, transitions, and uncertainty barriers.
The observed defect class is not a set of illegal state combinations that a
Rust enum would make unrepresentable.

## 3. Maintenance cost

- #9 was opened at 12:18:32Z and closed at 12:30:31Z: 12 minutes from report to
  verified fix. The fix added two regression tests.
- 40 commits touched `internal/semantic` or `internal/lint` since 2026-11-01.
- One defect was fixed; the post-fix nightly fuzz re-run found no recurrence.
- One month of history is too short for a stable per-month repair rate. The
  available rate is 1 P2 in about 14.8 target-hours, about 0.07 per target-hour,
  with no P0/P1 open.

## Conclusion

All three gates must point to the language or the state model. Only the
allocation profile plausibly favors Rust, and it does not meet the 70% rule.
The defect and maintenance data point to Go. Stay on Go.

The one-CPU-hour fuzz gate is closed by the 10-hour campaign in #11. Re-profile
after the next allocation change. If a future profile moves more than 70% of
CPU into parse, eval, and proof, reopen the Rust question with that profile and
the same fixtures.
