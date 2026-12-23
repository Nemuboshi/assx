package lint

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"assx/internal/ass/renderer"
)

func TestSafeFixRequestedTargetScope(t *testing.T) {
	libass, _ := renderer.Standard(renderer.Libass)
	xy, _ := renderer.Standard(renderer.XYVSFilter)
	mod, _ := renderer.New(renderer.VSFilterMod)
	doc := parseFontOverrideText(`{\fs21\fs21}A`)
	cases := []AnalysisTargets{
		{Primary: libass}, {Primary: xy}, {Primary: mod},
		{Primary: libass, Compatibility: []renderer.Profile{xy, libass, xy}},
		{Primary: xy, Compatibility: []renderer.Profile{mod, libass, mod}},
	}
	for _, targets := range cases {
		t.Run(ProfileScope(targets.Primary), func(t *testing.T) {
			ds := analyzeTargetsTest(doc, targets)
			safe, _, _ := CountFixes(ds)
			if safe == 0 {
				t.Fatal("no scoped fix")
			}
			fixed, count, err := applyFixesForTargets(doc.Text, ds, false, targets)
			if err != nil || count == 0 || !strings.Contains(fixed, `{\fs21}A`) {
				t.Fatalf("apply: count=%d err=%v", count, err)
			}
			wider := AnalysisTargets{Primary: libass, Compatibility: []renderer.Profile{xy, mod}}
			if len(targets.Profiles()) < len(wider.Profiles()) {
				if _, _, err := applyFixesForTargets(doc.Text, ds, false, wider); err == nil {
					t.Fatal("subset proof authorized wider targets")
				}
			}
			if targets.Primary == mod {
				if _, _, err := applyDefaultFixes(doc.Text, ds, false); err == nil {
					t.Fatal("Mod proof authorized default scope")
				}
			}
		})
	}
}

func TestSafeFixRejectsProofTampering(t *testing.T) {
	doc := parseFontOverrideText(`{\fs21\fs21}A`)
	targets := DefaultAnalysisTargets()
	for _, mutation := range []struct {
		name   string
		change func(*FixProof)
	}{
		{"target subset", func(p *FixProof) { p.Targets = p.Targets[:1] }},
		{"source edits", func(p *FixProof) { p.SourceEdits = nil }},
		{"interpretations", func(p *FixProof) { p.Interpretations = nil }},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			ds := analyzeTargetsTest(doc, targets)
			var proof *FixProof
			for _, d := range ds {
				if d.FixProof != nil {
					proof = d.FixProof
					break
				}
			}
			if proof == nil {
				t.Fatal("no proof")
			}
			mutation.change(proof)
			if _, _, err := applyFixesForTargets(doc.Text, ds, false, targets); err == nil {
				t.Fatal("tampered proof authorized a fix")
			}
		})
	}
}

func TestSafeFixRejectsForeignProfile(t *testing.T) {
	known, _ := renderer.New(renderer.VSFilterMod)
	doc := parseFontOverrideText(`{\fs21\fs21}A`)
	ds := analyzeTargetsTest(doc, AnalysisTargets{Primary: known})
	other, err := renderer.New(renderer.VSFilterMod)
	if err != nil {
		t.Fatal(err)
	}
	if other != known {
		t.Fatal("pinned VSFilterMod profile is not comparable")
	}
	targets := AnalysisTargets{Primary: other}
	if _, _, err := applyFixesForTargets(doc.Text, ds, false, targets); err != nil {
		t.Fatalf("proof rejected the pinned profile: %v", err)
	}
	safe, _, _ := CountFixes(analyzeTargetsTest(doc, targets))
	if safe == 0 {
		t.Fatal("pinned VSFilterMod profile granted no fixes")
	}
}

func TestTargetNormalizationIsDeterministic(t *testing.T) {
	base := DefaultAnalysisTargets()
	mod, _ := renderer.Standard(renderer.VSFilterMod)
	a := AnalysisTargets{Primary: base.Primary, Compatibility: []renderer.Profile{mod, base.Primary, base.Compatibility[0], mod}}
	b := AnalysisTargets{Primary: base.Primary, Compatibility: []renderer.Profile{base.Compatibility[0], mod}}
	if !slices.Equal(a.Profiles(), b.Profiles()) || len(a.Profiles()) != 3 {
		t.Fatalf("normalization retained duplicates: %v", a.Profiles())
	}
}

func TestNewAnalysisTargetsKeepsPrimaryOutOfSortedCompatibility(t *testing.T) {
	libass, _ := renderer.Standard(renderer.Libass)
	xy, _ := renderer.Standard(renderer.XYVSFilter)
	mod, _ := renderer.Standard(renderer.VSFilterMod)
	only := NewAnalysisTargets([]renderer.Profile{libass})
	if only.Primary != libass || only.Compatibility == nil || len(only.Compatibility) != 0 {
		t.Fatalf("libass-only targets = %#v", only)
	}
	targets := NewAnalysisTargets([]renderer.Profile{mod, xy, libass, xy, mod})
	if targets.Primary != mod || !slices.Equal(targets.Compatibility, []renderer.Profile{libass, xy}) {
		t.Fatalf("ordered targets = %#v", targets)
	}
	if empty := NewAnalysisTargets(nil); empty.Compatibility == nil || len(empty.Compatibility) != 0 {
		t.Fatalf("empty targets = %#v", empty)
	}
}

func TestSafeFixRejectsChangedSourceWithRequestedPolicy(t *testing.T) {
	libass, _ := renderer.Standard(renderer.Libass)
	targets := AnalysisTargets{Primary: libass}
	doc := parseFontOverrideText(`{\fs21\fs21}A`)
	ds := analyzeTargetsTest(doc, targets)
	if _, _, err := applyFixesForTargets(doc.Text+"changed", ds, false, targets); err == nil {
		t.Fatal("stale proof authorized changed source")
	}
}

func TestSafeFixScopeDoesNotTrustDiagnosticRenderer(t *testing.T) {
	libass, _ := renderer.Standard(renderer.Libass)
	doc := parseFontOverrideText(`{\fs21\fs21}A`)
	targets := AnalysisTargets{Primary: libass}
	ds := analyzeTargetsTest(doc, targets)
	// Exercise the public JSON boundary, including grouped proof references.
	data, err := json.Marshal(ds)
	if err != nil {
		t.Fatal(err)
	}
	var submitted []Diagnostic
	if err := json.Unmarshal(data, &submitted); err != nil {
		t.Fatal(err)
	}
	for i := range submitted {
		submitted[i].Renderers = append(submitted[i].Renderers, Observation{
			Renderer: "VSFilterMod", Role: RoleCompared, Status: StatusAccepted,
		})
	}
	if _, _, err := applyFixesForTargets(doc.Text, submitted, false, DefaultAnalysisTargets()); err == nil {
		t.Fatal("diagnostic scope expanded proof authorization")
	}
	if _, count, err := applyFixesForTargets(doc.Text, submitted, false, targets); err != nil || count == 0 {
		t.Fatalf("valid caller scope rejected: %v", err)
	}
}
