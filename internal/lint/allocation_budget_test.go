//go:build !race

package lint

import (
	"context"
	"testing"

	"assx/internal/ass"
	"assx/internal/ass/renderer"
	"assx/internal/perftest"
	"assx/internal/semantic"
)

// TestAllocationBudgets locks the allocation improvement at the 10k-dialogue
// scale. Budgets carry headroom for platform differences; a large regression
// fails the package before it reaches the performance page.
func TestAllocationBudgets(t *testing.T) {
	text := perftest.Long(t)
	source := ass.ParseSource(text)
	tree := ass.ParseConcreteDialogue(`{\pos(960,680)\t(0,800,\t(100,500,\fscx120)\frz15)}Nested animation`)
	libass, err := renderer.Standard(renderer.Libass)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name   string
		bytes  int64
		allocs int64
		run    func(*testing.B)
	}{
		{
			name: "parse_source", bytes: 12 << 20, allocs: 80_000,
			run: func(b *testing.B) {
				for i := 0; i < b.N; i++ {
					_ = ass.ParseSource(text)
				}
			},
		},
		{
			name: "evaluate_dialogue", bytes: 16 << 10, allocs: 200,
			run: func(b *testing.B) {
				for i := 0; i < b.N; i++ {
					_ = semantic.EvaluateResolved(tree, libass, semantic.EvaluationOptions{})
				}
			},
		},
		{
			name: "session_discovery", bytes: 240 << 20, allocs: 1_150_000,
			run: func(b *testing.B) {
				for i := 0; i < b.N; i++ {
					if _, err := Discover(context.Background(), source, DefaultAnalysisTargets(), nil); err != nil {
						b.Fatal(err)
					}
				}
			},
		},
		{
			name: "analyze_document", bytes: 270 << 20, allocs: 1_250_000,
			run: func(b *testing.B) {
				for i := 0; i < b.N; i++ {
					_ = analyzeDocumentSessionTest(b, source)
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := testing.Benchmark(func(b *testing.B) {
				b.ReportAllocs()
				tc.run(b)
			})
			t.Logf("%s: %d B/op, %d allocs/op", tc.name, result.AllocedBytesPerOp(), result.AllocsPerOp())
			if got := result.AllocedBytesPerOp(); got > tc.bytes {
				t.Errorf("%s B/op = %d, budget %d", tc.name, got, tc.bytes)
			}
			if got := result.AllocsPerOp(); got > tc.allocs {
				t.Errorf("%s allocs/op = %d, budget %d", tc.name, got, tc.allocs)
			}
		})
	}
}
