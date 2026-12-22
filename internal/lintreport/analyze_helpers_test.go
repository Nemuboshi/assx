package lintreport

import (
	"context"
	"testing"

	"assx/internal/ass"
	"assx/internal/ass/renderer"
	"assx/internal/lint"
)

func analyzeDocument(t *testing.T, doc renderer.Document) []lint.Diagnostic {
	t.Helper()
	source := ass.ParseSource(doc.Text)
	session, err := lint.Discover(context.Background(), source, lint.DefaultAnalysisTargets(), nil)
	if err != nil {
		t.Fatal(err)
	}
	pending := session.Findings()
	var handles []lint.CandidateID
	var slots []int
	for i, finding := range pending {
		if finding.HasFixCandidate {
			handles = append(handles, finding.Candidate)
			slots = append(slots, i)
		}
	}
	proved, err := session.ProveFixes(context.Background(), handles)
	if err != nil {
		t.Fatal(err)
	}
	session.ReleaseProofCache()
	diagnostics := make([]lint.Diagnostic, len(pending))
	for i, finding := range pending {
		diagnostics[i] = finding.Diagnostic
	}
	for i, diagnostic := range proved {
		diagnostics[slots[i]] = diagnostic
	}
	return diagnostics
}
