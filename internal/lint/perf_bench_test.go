package lint

import (
	"assx/internal/semantic"
	"context"
	"fmt"
	"strings"
	"testing"

	"assx/internal/ass"
	"assx/internal/perftest"
)

var benchmarkDiagnostics []Diagnostic

var benchmarkFixed string

var benchmarkSession *Session

// benchmarkCandidates is the number of SafeFix candidates the last analyzed
// fixture attempted to prove.
var benchmarkCandidates int

// Measures the production proof path: discovery plus every SafeFix proof
// attempt, with document parsing excluded. cand/op reports attempted
// candidates, including candidates whose proof fails and leaves no edit.
func BenchmarkAnalyzeDocumentFixtures(b *testing.B) {
	for _, test := range perftest.Cases(b) {
		source := ass.ParseSource(test.Text)
		b.Run(test.Name, func(b *testing.B) {
			b.SetBytes(int64(len(test.Text)))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				benchmarkDiagnostics = analyzeDocumentSessionTest(b, source)
			}
			b.ReportMetric(float64(benchmarkCandidates), "cand/op")
		})
	}
	for _, count := range perftest.ScalingCounts {
		benchmarkLateProofFailureStage(b, count)
	}
	benchmarkStyleEditStage(b)
}

// analyzeDocumentSessionTest mirrors analysis.Result.Diagnostics: Discover
// records candidates, ProveFixes proves the request, and the proved
// diagnostics replace their pending slots in report order.
func analyzeDocumentSessionTest(b *testing.B, source ass.Parsed) []Diagnostic {
	session, err := Discover(context.Background(), source, DefaultAnalysisTargets(), nil)
	if err != nil {
		b.Fatal(err)
	}
	pending := session.Findings()
	var handles []CandidateID
	var ordinals []int
	for i, finding := range pending {
		if finding.HasFixCandidate {
			handles = append(handles, finding.Candidate)
			ordinals = append(ordinals, i)
		}
	}
	proved, err := session.ProveFixes(context.Background(), handles)
	if err != nil {
		b.Fatal(err)
	}
	session.ReleaseProofCache()
	benchmarkCandidates = len(handles)
	out := make([]Diagnostic, len(pending))
	for i, finding := range pending {
		out[i] = finding.Diagnostic
	}
	for i, diagnostic := range proved {
		out[ordinals[i]] = diagnostic
	}
	return out
}

func benchmarkLateProofFailureStage(b *testing.B, dialogues int) {
	text := benchmarkLateProofFailure(dialogues)
	failure := defaultDocument(text)
	initial := analyzeDocumentTest(failure)
	firstProof, lateCandidate, lateProof := false, false, false
	lastLine := failure.Dialogues[len(failure.Dialogues)-1].Line
	var candidates int
	for _, diagnostic := range primaryFindings(initial) {
		if diagnostic.Condition != IssueNoEffect {
			continue
		}
		candidates++
		if diagnostic.Tag != "b" || diagnostic.Column != 6 {
			continue
		}
		if diagnostic.Line == failure.Dialogues[0].Line && diagnostic.FixSafety == SafeFix && diagnostic.FixProof != nil {
			firstProof = true
		}
		if diagnostic.Line == lastLine {
			lateCandidate = true
			lateProof = lateProof || diagnostic.FixSafety != "" || diagnostic.FixProof != nil || diagnostic.FixProofRef != 0 || len(diagnostic.Edits) != 0
		}
	}
	if !firstProof || !lateCandidate || lateProof {
		b.Fatalf("late failure stage did not isolate the unresolved candidate at %d dialogues", dialogues)
	}
	if candidates != 3*dialogues {
		b.Fatalf("late failure stage found %d candidates, want %d", candidates, 3*dialogues)
	}
	b.Run(fmt.Sprintf("late_candidate_failure_%d", dialogues), func(b *testing.B) {
		b.SetBytes(int64(len(text)))
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			benchmarkDiagnostics = analyzeDocumentTest(failure)
		}
		b.ReportMetric(float64(candidates), "cand/op")
	})
}

func benchmarkStyleEditStage(b *testing.B) {
	text := perftest.StyleEdit(b)
	doc := defaultDocument(text)
	findings := analyzeDocumentTest(doc)
	var styleProofs, dialogueProofs int
	for _, diagnostic := range primaryFindings(findings) {
		if diagnostic.FixSafety != SafeFix || (diagnostic.FixProof == nil && diagnostic.FixProofRef == 0) {
			continue
		}
		switch diagnostic.Condition {
		case IssueStyleInteger:
			styleProofs++
		case IssueNoEffect:
			dialogueProofs++
		}
	}
	want := perftest.StyleEditDialogueCount * 3
	if styleProofs != 1 || dialogueProofs != want {
		b.Fatalf("style-edit stage proofs: style=%d dialogue=%d, want 1 and %d", styleProofs, dialogueProofs, want)
	}
	fixed, count, err := ApplyFixes(text, findings, false)
	if err != nil || count != 1+want || strings.Contains(fixed, `,0.0,0,0,1`) {
		b.Fatalf("style-edit stage fixed output: applied=%d err=%v", count, err)
	}
	b.Run(fmt.Sprintf("style_edit_proof_%d", perftest.StyleEditDialogueCount), func(b *testing.B) {
		b.SetBytes(int64(len(text)))
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			benchmarkDiagnostics = analyzeDocumentTest(doc)
		}
		b.ReportMetric(float64(1+want), "cand/op")
	})
}

func benchmarkLateProofFailure(dialogues int) string {
	text := benchmarkASSDocument(dialogues)
	before := `\t(0,500,\fscx100)}Benchmark subtitle`
	after := `\t(0,500,\fscx100)\mystery}Benchmark subtitle`
	prefix, suffix, found := strings.CutLast(text, before)
	if !found {
		panic("benchmark dialogue marker not found")
	}
	return prefix + after + suffix
}

func TestBenchmarkLateProofFailure(t *testing.T) {
	const dialogues = 3
	doc := defaultDocument(benchmarkLateProofFailure(dialogues))
	if len(doc.Dialogues) != dialogues {
		t.Fatalf("fixture has %d dialogues, want %d", len(doc.Dialogues), dialogues)
	}
	findings := analyzeDocumentTest(doc)
	primary := primaryFindings(findings)
	for i, dialogue := range doc.Dialogues {
		unknown := strings.Contains(dialogue.Text, `\mystery`)
		if unknown != (i == dialogues-1) {
			t.Fatalf("unknown tag is not isolated to the final dialogue: %q", dialogue.Text)
		}
		var noEffects int
		var finalCandidate bool
		for _, diagnostic := range primary {
			if diagnostic.Line != dialogue.Line {
				continue
			}
			if unknown && (diagnostic.FixSafety != "" || diagnostic.FixProof != nil || diagnostic.FixProofRef != 0 || len(diagnostic.Edits) != 0) {
				t.Fatalf("unresolved final dialogue offers a fix: %#v", diagnostic)
			}
			if diagnostic.Condition != IssueNoEffect {
				continue
			}
			noEffects++
			if diagnostic.Tag == "b" && diagnostic.Column == 6 {
				finalCandidate = true
			} else if diagnostic.Tag != "fs" || (diagnostic.Column != 9 && diagnostic.Column != 14) {
				t.Fatalf("unexpected no-effect candidate: %#v", diagnostic)
			}
			if !unknown && (diagnostic.FixSafety != SafeFix || (diagnostic.FixProof == nil && diagnostic.FixProofRef == 0) || len(diagnostic.Edits) != 1) {
				t.Fatalf("resolved prefix edit lacks proof: %#v", diagnostic)
			}
		}
		if noEffects != 3 || !finalCandidate {
			t.Fatalf("line %d has %d no-effect candidates, repeated bold found=%v", dialogue.Line, noEffects, finalCandidate)
		}
	}
	fixed, count, err := ApplyFixes(doc.Text, findings, false)
	want := strings.Replace(doc.Text, `\b1\b1\fs20\fs20`, `\b1`, dialogues-1)
	if err != nil || count != 3*(dialogues-1) || fixed != want {
		t.Fatalf("safe prefix application: count=%d err=%v, source matches=%v", count, err, fixed == want)
	}
}

// Measures fix authorization over the proved edits of one scale. membership/op
// counts the authorization decisions, so the metric grows with the edit count,
// never with its square.
func BenchmarkApplyFixesScaling(b *testing.B) {
	for _, dialogues := range []int{250, 1000, 4000} {
		doc := defaultDocument(benchmarkASSDocument(dialogues))
		findings := analyzeDocumentTest(doc)
		b.Run(fmt.Sprintf("dialogues_%d", dialogues), func(b *testing.B) {
			b.SetBytes(int64(len(doc.Text)))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				before := proofMembershipComparisons.Load()
				fixed, count, err := ApplyFixes(doc.Text, findings, false)
				if err != nil || count != 3*dialogues {
					b.Fatalf("apply: count=%d err=%v", count, err)
				}
				benchmarkFixed = fixed
				b.ReportMetric(float64(proofMembershipComparisons.Load()-before), "membership/op")
			}
			b.ReportMetric(float64(3*dialogues), "edit/op")
		})
	}
}

// Measures end-to-end ASS parsing and linting for the same workloads.
func BenchmarkParseAndAnalyzeDocumentFixtures(b *testing.B) {
	for _, test := range perftest.Cases(b) {
		b.Run(test.Name, func(b *testing.B) {
			b.SetBytes(int64(len(test.Text)))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				benchmarkDiagnostics = analyzeDocumentTest(defaultDocument(test.Text))
			}
		})
	}
}

// Measures discovery-only analysis: every lint pass without SafeFix proof
// construction. Compare against BenchmarkAnalyzeDocumentFixtures.
func BenchmarkSessionDiscovery(b *testing.B) {
	for _, test := range perftest.Cases(b) {
		doc := ass.ParseSource(test.Text)
		reference, err := Discover(context.Background(), doc, DefaultAnalysisTargets(), nil)
		if err != nil {
			b.Fatal(err)
		}
		candidates := len(allCandidateHandles(reference))
		b.Run(test.Name, func(b *testing.B) {
			b.SetBytes(int64(len(test.Text)))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				benchmarkSession, _ = Discover(context.Background(), doc, DefaultAnalysisTargets(), nil)
			}
			b.ReportMetric(float64(candidates), "cand/op")
		})
	}
	for _, count := range perftest.ScalingCounts {
		text := benchmarkLateProofFailure(count)
		doc := ass.ParseSource(text)
		reference, err := Discover(context.Background(), doc, DefaultAnalysisTargets(), nil)
		if err != nil {
			b.Fatal(err)
		}
		candidates := len(allCandidateHandles(reference))
		if candidates == 0 || candidates >= 3*count {
			b.Fatalf("discovery stage isolated no proof-free candidate set at %d dialogues", count)
		}
		b.Run(fmt.Sprintf("late_candidate_failure_%d", count), func(b *testing.B) {
			b.SetBytes(int64(len(text)))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				benchmarkSession, _ = Discover(context.Background(), doc, DefaultAnalysisTargets(), nil)
			}
			b.ReportMetric(float64(candidates), "cand/op")
		})
	}
}

// Measures one proof request over a session's candidates: the batch proof
// path with its fallback schedule, without discovery. Compare against
// BenchmarkSessionDiscovery and BenchmarkAnalyzeDocumentFixtures for the
// proof share of each workload.
func BenchmarkSessionProveFixes(b *testing.B) {
	for _, test := range perftest.Cases(b) {
		proveFixesStage(b, test.Name, test.Text)
	}
	for _, count := range perftest.ScalingCounts {
		text := benchmarkLateProofFailure(count)
		proveFixesStage(b, fmt.Sprintf("late_candidate_failure_%d", count), text)
	}
	proveFixesStage(b, fmt.Sprintf("style_edit_proof_%d", perftest.StyleEditDialogueCount), perftest.StyleEdit(b))
}

func proveFixesStage(b *testing.B, name, text string) {
	b.Helper()
	session, err := Discover(context.Background(), ass.ParseSource(text), DefaultAnalysisTargets(), nil)
	if err != nil {
		b.Fatal(err)
	}
	handles := allCandidateHandles(session)
	authorized, err := session.ProveFixes(context.Background(), handles)
	if err != nil {
		b.Fatal(err)
	}
	var proved int
	for _, diagnostic := range authorized {
		if diagnostic.FixSafety == SafeFix && (diagnostic.FixProof != nil || diagnostic.FixProofRef != 0) {
			proved++
		}
	}
	b.Run(name, func(b *testing.B) {
		if len(handles) == 0 {
			b.Skip("fixture has no fix candidates")
		}
		b.SetBytes(int64(len(text)))
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			benchmarkDiagnostics, _ = session.ProveFixes(context.Background(), handles)
		}
		b.ReportMetric(float64(proved), "proved/op")
	})
}

// Measures discovery analysis after one shared view preparation. The physical
// parse and view preparation are outside the timer. Each iteration starts a
// fresh dialogue preparation cache, so results do not share resolved work.
func BenchmarkDiscoveryFixtures(b *testing.B) {
	display := DefaultAnalysisTargets()
	for _, test := range perftest.Cases(b) {
		source := ass.ParseSource(test.Text)
		shared, err := PrepareDocument(context.Background(), source, display.Profiles())
		if err != nil {
			b.Fatal(err)
		}
		primary, ok := shared.viewFor(source, display.Primary)
		if !ok {
			b.Fatal("missing primary view")
		}
		b.Run(test.Name, func(b *testing.B) {
			b.SetBytes(int64(len(test.Text)))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				shared.preparations = semantic.NewDialoguePreparations()
				_, _ = analyzeDocumentForTargetsUnprovedContext(context.Background(), source, primary.Document, display, nil, shared)
			}
		})
	}
}
