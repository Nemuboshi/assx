package lint

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"assx/internal/ass/renderer"
)

func scopedProfiles(t *testing.T) (renderer.Profile, renderer.Profile, renderer.Profile) {
	t.Helper()
	lib, err := renderer.Standard(renderer.Libass)
	if err != nil {
		t.Fatal(err)
	}
	xy, err := renderer.Standard(renderer.XYVSFilter)
	if err != nil {
		t.Fatal(err)
	}
	mod, err := renderer.New(renderer.VSFilterMod)
	if err != nil {
		t.Fatal(err)
	}
	return lib, xy, mod
}

func hasIssue(ds []Diagnostic, id string) bool {
	for _, d := range ds {
		if d.Condition == id {
			return true
		}
	}
	return false
}

func TestScopedValidityPreservesDefaultStrictness(t *testing.T) {
	lib, xy, mod := scopedProfiles(t)
	for _, tt := range []struct {
		name                string
		profile             renderer.Profile
		invalid, unresolved bool
	}{
		{"libass", lib, true, false},
		{"xy", xy, true, false},
		{"mod", mod, false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ds := pendingDiagnostics(analyzeDialoguePendingTest(t, `{\pos(1,2,3)}A`, tt.profile))
			if hasIssue(ds, IssueArgumentCount) != tt.invalid ||
				hasIssue(ds, IssueRendererUnresolved) != tt.unresolved {
				t.Fatalf("scoped diagnostics: %#v", ds)
			}
			for _, d := range ds {
				if d.RendererNames() != ProfileScope(tt.profile) || d.Edits != nil || d.FixSafety != "" {
					t.Fatalf("unexpected scope or automatic edit: %#v", d)
				}
			}
		})
	}
	if !hasIssue(analyzeDialogueTest(t, `{\pos(1,2,3)}A`), IssueArgumentCount) {
		t.Fatal("default parser silently accepted VSFilterMod-only arity")
	}
}

func TestScopedPrefixCollisionsAndJunk(t *testing.T) {
	lib, xy, mod := scopedProfiles(t)
	for _, raw := range []string{`\fsvp6`, `\frs10`, `\blend(add)`} {
		for _, traditional := range []renderer.Profile{lib, xy} {
			got := pendingDiagnostics(analyzeDialoguePendingTest(t, "{"+raw+"}X", traditional))
			if !hasIssue(got, IssueInvalidValue) {
				t.Errorf("%s %s lost invalid consumed-prefix value: %#v", traditional.Kind(), raw, got)
			}
			if hasIssue(got, IssueUnknownTag) {
				t.Errorf("%s %s confused shadowing with global name lookup: %#v", traditional.Kind(), raw, got)
			}
			if !hasIssue(got, IssueVSFilterModTag) {
				t.Errorf("%s %s lost the Mod-only portability warning: %#v", traditional.Kind(), raw, got)
			}
		}
		got := pendingDiagnostics(analyzeDialoguePendingTest(t, "{"+raw+"}X", mod))
		if hasIssue(got, IssueInvalidValue) || hasIssue(got, IssueUnknownTag) || hasIssue(got, IssueVSFilterModTag) {
			t.Errorf("mod %s uses the wrong command: %#v", raw, got)
		}
	}
	for _, profile := range []renderer.Profile{lib, xy, mod} {
		ds := pendingDiagnostics(analyzeDialoguePendingTest(t, `{\fs20junk}A`, profile))
		if !hasIssue(ds, IssueOverrideJunk) {
			t.Errorf("%s missing consumed suffix diagnostic: %#v", profile.Kind(), ds)
		}
	}
}

func TestScopedMalformedFormsNestedAndState(t *testing.T) {
	lib, xy, mod := scopedProfiles(t)
	for _, profile := range []renderer.Profile{lib, xy, mod} {
		for _, raw := range []string{`{\clip(1,2,3)}A`, `{\iclip(1,2,3)}A`} {
			if ds := pendingDiagnostics(analyzeDialoguePendingTest(t, raw, profile)); !hasIssue(ds, IssueArgumentCount) {
				t.Errorf("%s malformed clip %q: %#v", profile.Kind(), raw, ds)
			}
		}
	}
	for _, profile := range []renderer.Profile{lib, xy} {
		got := pendingDiagnostics(analyzeDialoguePendingTest(t, `{\t(0,100,\pos(1,2,3))}A`, profile))
		if !hasIssue(got, IssueArgumentCount) {
			t.Errorf("%s nested invalid position escaped validation: %#v", profile.Kind(), got)
		}
	}
	for _, tt := range []struct {
		profile      renderer.Profile
		wantNoEffect bool
	}{
		{lib, false}, {xy, false}, {mod, false},
	} {
		got := pendingDiagnostics(analyzeDialoguePendingTest(t, `{\pos(1,2,3)\pos(4,5)}A`, tt.profile))
		if hasIssue(got, IssueNoEffect) != tt.wantNoEffect {
			t.Errorf("%s first-wins semantics: %#v", tt.profile.Kind(), got)
		}
	}
}

func TestScopedDocumentConsumersAndJSON(t *testing.T) {
	lib, _, mod := scopedProfiles(t)
	source := "[Script Info]\nPlayResX: 1920\nPlayResY: 1080\nLayoutResX: 1920\nLayoutResY: 1080\nYCbCr Matrix: None\n" +
		"[V4+ Styles]\nFormat: Name, Fontname, Fontsize\nStyle: Default,Arial,20\n" +
		"[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n" +
		`Dialogue: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,,{\pos(1,2,3)\rMissing}Text` + "\n" +
		`Dialogue: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,,{\k200}Text` + "\n"
	doc := defaultDocument(source)
	traditional := analyzeRendererTest(doc, lib)
	modern := analyzeRendererTest(doc, mod)
	for _, tt := range []struct {
		name                 string
		ds                   []Diagnostic
		hasArity, hasKaraoke bool
	}{
		{"libass", traditional, true, true}, {"VSFilterMod", modern, false, false},
	} {
		if hasIssue(tt.ds, IssueArgumentCount) != tt.hasArity ||
			!hasIssue(tt.ds, IssueUndefinedStyle) ||
			hasIssue(tt.ds, IssueKaraoke) != tt.hasKaraoke {
			t.Fatalf("%s document checks missing: %#v", tt.name, tt.ds)
		}
		for _, d := range tt.ds {
			if d.FixSafety != "" || len(d.Edits) != 0 {
				t.Fatalf("%s single-renderer finding invented fix: %#v", tt.name, d)
			}
		}
		b, err := json.Marshal(tt.ds)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), `"renderer":"`+tt.name+`"`) {
			t.Errorf("%s renderer context missing from JSON: %s", tt.name, b)
		}
	}
	before, err := json.Marshal(analyzeDocumentTest(doc))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(before), `"renderer":"libass"`) {
		t.Fatalf("default JSON omits pinned primary scope: %s", before)
	}
	if !reflect.DeepEqual(modern, analyzeRendererTest(doc, mod)) {
		t.Fatal("renderer scoped diagnostic ordering is nondeterministic")
	}
}

func TestScopedDrawingAndSyntaxSurviveMigration(t *testing.T) {
	lib, _, _ := scopedProfiles(t)
	ds := pendingDiagnostics(analyzeDialoguePendingTest(t, `{\p1}m 0 {\fs20}l 3{\p0}X{garbage\fs20}{\fnArial`, lib))
	if !hasIssue(ds, IssueMalformedDrawing) || !hasIssue(ds, IssueOverrideJunk) ||
		!hasIssue(ds, IssueUnterminatedBlock) {
		t.Fatalf("lost drawing/override syntax checks: %#v", ds)
	}
}

func BenchmarkAnalyzeDocumentRenderer(b *testing.B) {
	const source = "[Script Info]\nPlayResX: 1920\nPlayResY: 1080\n" +
		"[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n" +
		`Dialogue: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,,{\fs30\pos(1,2)\bord2}Hello{\fs32}world` + "\n"
	doc := defaultDocument(source)
	profile, err := renderer.Standard(renderer.Libass)
	if err != nil {
		b.Fatal(err)
	}
	b.Run("default", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = analyzeDocumentTest(doc)
		}
	})
	b.Run("scoped", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = analyzeRendererTest(doc, profile)
		}
	})
}

func TestScopedDiagnosticLocationsAndCertainty(t *testing.T) {
	lib, _, mod := scopedProfiles(t)
	for _, tc := range []struct {
		profile  renderer.Profile
		source   string
		id, tag  string
		severity Severity
	}{
		{lib, `{\pos(1,2,3)}A`, IssueArgumentCount, "pos", Error},
		{mod, `{\pos(1,2,3,4)}A`, IssueArgumentCount, "pos", Error},
		{lib, `{\fsvp6}A`, IssueInvalidValue, "fs", Error},
		{mod, `{\posBogus}A`, IssueRendererUnresolved, "pos", Warning},
		{lib, `{\pos(1,2}A`, IssueRendererUnresolved, "pos", Warning},
	} {
		ds := pendingDiagnostics(analyzeDialoguePendingTest(t, tc.source, tc.profile))
		found := false
		for _, d := range ds {
			if d.Condition != tc.id {
				continue
			}
			found = true
			if d.Line != 13 || d.Column != 3 || d.Tag != tc.tag || d.Severity != tc.severity {
				t.Errorf("%s %q mislocated diagnostic: %#v", tc.profile.Kind(), tc.source, d)
			}
		}
		if !found {
			t.Errorf("%s %q missing %s: %#v", tc.profile.Kind(), tc.source, tc.id, ds)
		}
	}
}

func TestScopedExistingConsumerJSONContext(t *testing.T) {
	_, xy, _ := scopedProfiles(t)
	var got []Diagnostic
	for _, finding := range analyzeDialoguePendingTest(t, `{\pos(1,2)\pos(3,4)}A`, xy) {
		if finding.Diagnostic.Condition == IssueNoEffect {
			got = append(got, finding.Diagnostic)
		}
	}
	if len(got) != 1 || got[0].RendererNames() != ProfileScope(xy) {
		t.Fatalf("renderer-local no-effect omitted scope: %#v", got)
	}
	for _, d := range got {
		if d.Edits != nil || d.FixSafety != "" {
			t.Fatalf("renderer-local observation claimed an edit: %#v", d)
		}
	}
}
