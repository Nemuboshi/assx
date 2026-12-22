package lint

import (
	"testing"

	"assx/internal/ass/renderer"
)

func TestP09PreservesDefaultModValueValidation(t *testing.T) {
	for _, tc := range []struct {
		source        string
		invalidPrefix bool
	}{
		{`{\z(bad)}A`, false},
		{`{\frs(bad)}A`, true},
		{`{\fsvp(bad)}A`, true},
		{`{\fshp(bad)}A`, true},
		{`{\ortho2}A`, false},
	} {
		got := analyzeDialogueTest(t, tc.source)
		if !hasIssue(got, IssueVSFilterModTag) || hasIssue(got, IssueInvalidValue) != tc.invalidPrefix {
			t.Errorf("default portability/prefix validation changed for %s: %#v", tc.source, got)
		}
		for _, diagnostic := range got {
			if diagnostic.FixSafety != "" || len(diagnostic.Edits) != 0 || diagnostic.FixProof != nil {
				t.Errorf("Mod-only source supplied a default fix: %#v", diagnostic)
			}
		}
	}
}

func TestP09ModOrthoFallbackIsNotOutOfRange(t *testing.T) {
	profile, err := renderer.New(renderer.VSFilterMod)
	if err != nil {
		t.Fatal(err)
	}
	for _, finding := range analyzeDialoguePendingTest(t, `{\ortho2}A`, profile) {
		diagnostic := finding.Diagnostic
		if diagnostic.Condition == IssueInvalidValue {
			t.Fatalf("original-Style fallback rejected: %#v", diagnostic)
		}
		if diagnostic.FixSafety != "" || len(diagnostic.Edits) != 0 {
			t.Fatalf("single profile supplied a fix: %#v", diagnostic)
		}
	}
}
