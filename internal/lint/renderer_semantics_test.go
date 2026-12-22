package lint

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"assx/internal/ass"
	"assx/internal/ass/renderer"
)

func TestRendererScopedASS006DoesNotInventSafeFix(t *testing.T) {
	for _, tc := range []struct {
		kind renderer.Kind
		want int
	}{
		{renderer.Libass, 0},
		{renderer.XYVSFilter, 0},
		{renderer.VSFilterMod, 0},
	} {
		var profile renderer.Profile
		var err error
		if tc.kind == renderer.VSFilterMod {
			profile, err = renderer.New(tc.kind)
		} else {
			profile, err = renderer.Standard(tc.kind)
		}
		if err != nil {
			t.Fatal(err)
		}
		var findings []Diagnostic
		for _, finding := range analyzeDialoguePendingTest(t, `{\pos(1,2,3)\pos(4,5)}A`, profile) {
			if finding.Diagnostic.Condition == IssueNoEffect {
				findings = append(findings, finding.Diagnostic)
			}
		}
		if len(findings) != tc.want {
			t.Errorf("%s no-effect=%#v, want %d", tc.kind, findings, tc.want)
		}
		for _, d := range findings {
			if d.Condition != IssueNoEffect || d.FixSafety != "" || len(d.Edits) != 0 {
				t.Errorf("%s local observation promoted to a fix: %#v", tc.kind, d)
			}
		}
	}
}

func TestRendererScopedASS013DoesNotInventSafeFix(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "testdata", "redundant-font.ass"))
	if err != nil {
		t.Fatal(err)
	}
	profile, err := renderer.Standard(renderer.Libass)
	if err != nil {
		t.Fatal(err)
	}
	session, err := Discover(context.Background(), ass.ParseSource(string(content)), AnalysisTargets{Primary: profile}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var findings []PendingFinding
	for _, finding := range session.Findings() {
		if finding.Diagnostic.Condition == IssueRedundantStyleOverrides {
			findings = append(findings, finding)
		}
	}
	if len(findings) != 1 {
		t.Fatalf("scoped style findings = %#v", findings)
	}
	if findings[0].Diagnostic.FixSafety != "" || len(findings[0].Diagnostic.Edits) != 0 {
		t.Fatalf("redundant-style must not promote single-renderer equivalence to a SafeFix: %#v", findings[0])
	}
}
