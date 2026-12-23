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
	diagnostics, err := session.Diagnostics(context.Background())
	session.ReleaseProofCache()
	if err != nil {
		t.Fatal(err)
	}
	return diagnostics
}
