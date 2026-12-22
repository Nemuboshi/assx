package lint

import (
	"assx/internal/ass/renderer"
	"reflect"
	"strings"
	"testing"
)

func compatibilityFindings(diagnostics []Diagnostic) []Diagnostic {
	var out []Diagnostic
	for _, diagnostic := range diagnostics {
		if diagnostic.Scenario != "" {
			out = append(out, diagnostic)
		}
	}
	return out
}

func TestCompatibilityDiagnosticsSeparateValidityAndFixSafety(t *testing.T) {
	mod, err := renderer.New(renderer.VSFilterMod)
	if err != nil {
		t.Fatal(err)
	}
	libass, _ := renderer.Standard(renderer.Libass)
	doc := defaultDocument(dialogueTestDocument(`{\pos(1,2,3)\pos(4,5)\fsvp6\blend(add)}A`))
	before := analyzeDocumentTest(doc)
	targets := AnalysisTargets{Primary: libass, Compatibility: []renderer.Profile{mod}}
	findings := compatibilityFindings(analyzeTargetsTest(doc, targets))
	var signature, dispatch, ownership bool
	for _, d := range findings {
		if d.Condition == IssueArgumentCount || d.FixSafety != "" || len(d.Edits) != 0 {
			t.Fatalf("compatibility leaked validity or edits: %#v", d)
		}
		if d.Line != 13 || d.Column < 52 {
			t.Fatalf("wrong source position: %#v", d)
		}
		if d.Condition != IssueRendererUnresolved {
			if !strings.Contains(d.Detail, "libass") || !strings.Contains(d.Detail, "VSFilterMod") {
				t.Fatalf("missing one side: %#v", d)
			}
			switch d.Field {
			case "signature":
				signature = true
			case "dispatch":
				dispatch = true
			case "ownership":
				ownership = true
			}
		}
	}
	if !signature || !dispatch || !ownership {
		t.Fatal("deduplication hid distinct failures")
	}
	if !reflect.DeepEqual(before, analyzeDocumentTest(doc)) {
		t.Fatal("comparison changed default diagnostics")
	}
	strict := false
	for _, d := range before {
		if d.Condition == IssueArgumentCount {
			strict = true
		}
	}
	if !strict {
		t.Fatal("default accepted Mod position arity")
	}
	duplicateTargets := AnalysisTargets{Primary: libass, Compatibility: []renderer.Profile{mod, libass}}
	if !reflect.DeepEqual(findings, compatibilityFindings(analyzeTargetsTest(doc, duplicateTargets))) {
		t.Fatal("duplicate target changed diagnostics")
	}
}

func TestDocumentCompatibilityDiagnosticsPhysicalLocations(t *testing.T) {
	source := "[Script Info]\rScriptType: v4.00+\r[Events]\rFormat: Text\rDialogue: {\\fs20}A\r"
	doc := defaultDocument(source)
	findings := compatibilityFindings(analyzeDocumentTest(doc))
	if len(findings) == 0 {
		t.Fatal("an unrepresented event hid document incompatibility")
	}
	for _, d := range findings {
		if d.Line != 5 {
			t.Fatalf("wrong physical line: %#v", d)
		}
		if d.FixSafety != "" || len(d.Edits) != 0 {
			t.Fatal("document comparison introduced a fix")
		}
	}
}

func TestCompatibilityReportsIgnoredAndUnverifiedSeparately(t *testing.T) {
	ignored := compatibilityFindings(analyzeDialogueTest(t, `{\mystery}A`))
	if len(ignored) != 1 || !strings.Contains(ignored[0].Detail, "ignored-or-unsupported") {
		t.Fatalf("unknown command not explicitly ignored: %#v", ignored)
	}
	unresolved := compatibilityFindings(analyzeDialogueTest(t, `{\be200}A`))
	for _, d := range unresolved {
		if d.Field == "behavior/out-of-range" {
			if d.Condition != IssueRendererUnresolved || !strings.Contains(d.Detail, "unresolved") {
				t.Fatal("unverified evidence claimed compatibility")
			}
			return
		}
	}
	t.Fatal("missing unverified scenario")
}
