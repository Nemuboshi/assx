package lint

import (
	"encoding/json"
	"strings"
	"testing"

	"assx/internal/ass/renderer"
)

func TestSupportedProofRulesMatchRegistrySafeFix(t *testing.T) {
	for _, id := range conditions() {
		want := rules[id].FixSafety == SafeFix
		if got := supportedProofRule(id); got != want {
			t.Errorf("supportedProofRule(%q) = %v, want %v", id, got, want)
		}
	}
}

func TestSafeFixProofCarriesEveryDefaultRenderer(t *testing.T) {
	doc := parseFontOverrideText(`{\fs21\fs21}A`)
	diagnostics := analyzeDocumentTest(doc)
	var finding *Diagnostic
	for i := range diagnostics {
		if diagnostics[i].Condition == IssueNoEffect && diagnostics[i].FixSafety == SafeFix {
			finding = &diagnostics[i]
			break
		}
	}
	if finding == nil || finding.FixProof == nil {
		t.Fatalf("expected a proved no-effect fix: %#v", diagnostics)
	}
	if len(finding.FixProof.SourceEdits) == 0 {
		t.Fatalf("proof omits edit ranges: %#v", finding.FixProof)
	}
	if len(finding.FixProof.Targets) != 2 || finding.FixProof.Targets[0].Renderer != "libass" ||
		finding.FixProof.Targets[1].Renderer != "xy-VSFilter" {
		t.Fatalf("default proof scope = %#v", finding.FixProof.Targets)
	}
	if len(finding.FixProof.Interpretations) != 2 ||
		len(finding.FixProof.Interpretations[0].Dialogues) == 0 ||
		len(finding.FixProof.Interpretations[0].Dialogues[0].Before) == 0 ||
		len(finding.FixProof.Interpretations[0].Dialogues[0].After) == 0 {
		t.Fatalf("proof omits renderer interpretations, state, or provenance: %#v", finding.FixProof.Interpretations)
	}
	fixed, count, err := applyDefaultFixes(doc.Text, diagnostics, false)
	if err != nil || count != 1 || !strings.Contains(fixed, `\fs21}A`) {
		t.Fatalf("proved fix = (%q, %d, %v)", fixed, count, err)
	}
}

func TestEmptyOverrideSafeFixRequiresResolvedOperations(t *testing.T) {
	for _, test := range []struct {
		name     string
		text     string
		wantSafe bool
	}{
		{name: "resolved", text: `{}A`, wantSafe: true},
		{name: "unknown command", text: `{}{\mystery}A`},
	} {
		t.Run(test.name, func(t *testing.T) {
			diagnostics := analyzeDocumentTest(parseFontOverrideText(test.text))
			for _, diagnostic := range diagnostics {
				if diagnostic.Condition != IssueEmptyOverrideBlock {
					continue
				}
				if test.wantSafe {
					if diagnostic.FixSafety != SafeFix || diagnostic.FixProof == nil {
						t.Fatalf("resolved empty block has no proof: %#v", diagnostic)
					}
				} else if diagnostic.FixSafety == SafeFix || diagnostic.FixProof != nil || len(diagnostic.Edits) != 0 {
					t.Fatalf("unresolved command did not revoke the empty-block fix: %#v", diagnostic)
				}
				return
			}
			t.Fatalf("no empty-block diagnostic for %q", test.text)
		})
	}
}

func TestGroupedProofSerializesOnceWithReferences(t *testing.T) {
	doc := parseFontOverrideText(`{\fs21\fs21}A{\fs22\fs22}B`)
	diagnostics := primaryFindings(analyzeDocumentTest(doc))
	type proofSummary struct {
		FixProof    json.RawMessage `json:"fix_proof"`
		FixProofRef int             `json:"fix_proof_ref"`
	}
	data, err := json.Marshal(diagnostics)
	if err != nil {
		t.Fatal(err)
	}
	var summaries []proofSummary
	if err := json.Unmarshal(data, &summaries); err != nil {
		t.Fatal(err)
	}
	var inline, references int
	for _, summary := range summaries {
		if len(summary.FixProof) != 0 {
			inline++
		}
		if summary.FixProofRef != 0 {
			references++
			if summary.FixProofRef != 1 {
				t.Fatalf("proof reference = %d, want the first group ordinal", summary.FixProofRef)
			}
		}
	}
	if inline != 1 || references != 2 {
		t.Fatalf("group proof JSON has %d inline proofs and %d references: %s", inline, references, data)
	}
	var decoded []Diagnostic
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if safe, unsafe, unfixable := CountFixes(decoded); safe != 2 || unsafe != 0 || unfixable != 0 {
		t.Fatalf("round-tripped fixes = safe %d, unsafe %d, unfixable %d", safe, unsafe, unfixable)
	}
	fixed, count, err := applyDefaultFixes(doc.Text, decoded, false)
	want := strings.ReplaceAll(doc.Text, `\fs21\fs21`, `\fs21`)
	want = strings.ReplaceAll(want, `\fs22\fs22`, `\fs22`)
	if err != nil || count != 2 || fixed != want {
		t.Fatalf("round-tripped proof application = (%q, %d, %v)", fixed, count, err)
	}
	proofs := fixProofsByRef(decoded)
	for i := range decoded {
		if decoded[i].FixProof != nil {
			continue
		}
		conflicting := *proofs[decoded[i].FixProofRef]
		conflicting.VerificationBasis = append([]string(nil), conflicting.VerificationBasis...)
		conflicting.VerificationBasis[0] = "conflicting child evidence"
		decoded[i].FixProof = &conflicting

		if safe, _, unfixable := CountFixes(decoded); safe != 1 || unfixable != 1 {
			t.Fatalf("conflicting reference counts = safe %d, unfixable %d", safe, unfixable)
		}
		if _, _, err := applyDefaultFixes(doc.Text, decoded, false); err == nil {
			t.Fatal("ApplyFixes accepted conflicting inline proof evidence")
		}
		return
	}
	t.Fatal("round-tripped diagnostics have no proof reference")
}

func TestApplyFixesRejectsDanglingProofReference(t *testing.T) {
	diagnostics := []Diagnostic{{
		Condition: IssueNoEffect, FixSafety: SafeFix, FixProofRef: 1,
		Edits: []TextEdit{{Start: 1, End: 2}},
	}}
	if safe, _, unfixable := CountFixes(diagnostics); safe != 0 || unfixable != 1 {
		t.Fatalf("dangling reference counts = safe %d, unfixable %d", safe, unfixable)
	}
	if _, _, err := applyDefaultFixes("abc", diagnostics, false); err == nil {
		t.Fatal("ApplyFixes accepted a dangling proof reference")
	}
}

func TestSafeFixRejectsModifiedProofEvidence(t *testing.T) {
	doc := parseFontOverrideText(`{\fs21\fs21}A`)
	diagnostics := analyzeDocumentTest(doc)
	before, _, _ := CountFixes(diagnostics)
	for i := range diagnostics {
		if diagnostics[i].FixProof != nil {
			diagnostics[i].Edits[0].Start++
			if safe, _, _ := CountFixes(diagnostics); safe != before-1 {
				t.Fatalf("CountFixes counted an edit outside the proof: safe %d, want %d", safe, before-1)
			}
			diagnostics[i].Edits[0].Start--
			diagnostics[i].FixProof.VerificationBasis[0] = "modified evidence"
			if _, _, err := applyDefaultFixes(doc.Text, diagnostics, false); err == nil {
				t.Fatal("ApplyFixes accepted modified proof evidence")
			}
			return
		}
	}
	t.Fatal("test document has no proof")
}

func TestSafeFixCannotUseAModOnlyPrefixProofInDefaultMode(t *testing.T) {
	source := `{\fsvp6}A`
	mod, err := renderer.New(renderer.VSFilterMod)
	if err != nil {
		t.Fatal(err)
	}
	_, err = buildFixProof(source, []FixEditProof{{
		Condition: IssueNoEffect, Edit: TextEdit{Start: 1, End: 7},
	}}, DefaultAnalysisTargets())
	if err == nil {
		t.Fatal("default libass/xy proof accepted removal of the Mod prefix collision")
	}
	defaultTargets := fixTargets(DefaultAnalysisTargets().Profiles())
	if len(defaultTargets) != 2 || defaultTargets[0].Renderer == mod.Kind().String() || defaultTargets[1].Renderer == mod.Kind().String() {
		t.Fatalf("default proof scope includes VSFilterMod: %#v", defaultTargets)
	}
}

func TestDefaultFixApplicationRejectsModOnlyProof(t *testing.T) {
	source := `{\fs20\fs20}A`
	mod, err := renderer.New(renderer.VSFilterMod)
	if err != nil {
		t.Fatal(err)
	}
	edit := TextEdit{Start: 6, End: 11}
	diagnostic := Diagnostic{
		Condition: IssueNoEffect, FixSafety: SafeFix, Edits: []TextEdit{edit},
		FixProof: &FixProof{
			SourceEdits: []FixEditProof{{Condition: IssueNoEffect, Edit: edit}},
			Targets:     fixTargets([]renderer.Profile{mod}),
		},
	}
	if _, _, err := applyDefaultFixes(source, []Diagnostic{diagnostic}, false); err == nil {
		t.Fatal("default ApplyFixes accepted a VSFilterMod-only proof")
	}
}

func TestSafeFixRejectsEditOutsideItsRuleSource(t *testing.T) {
	source := fontOverrideDocument(`{\fs21\fs21}A`, "")
	fieldStart := strings.Index(source, "PlayResX: 640") + len("PlayResX: ")
	edit := TextEdit{Start: fieldStart, End: fieldStart + 3, Replacement: "1280"}
	candidate := FixEditProof{Condition: IssueNoEffect, Edit: edit}
	if _, err := buildFixProof(source, []FixEditProof{candidate}, DefaultAnalysisTargets()); err == nil {
		t.Fatal("no-effect proof accepted a PlayResX edit")
	}
	forged := Diagnostic{
		Condition: IssueNoEffect, FixSafety: SafeFix, Edits: []TextEdit{edit},
		FixProof: &FixProof{
			SourceEdits: []FixEditProof{candidate}, Targets: fixTargets(DefaultAnalysisTargets().Profiles()),
		},
	}
	if _, _, err := applyDefaultFixes(source, []Diagnostic{forged}, false); err == nil {
		t.Fatal("ApplyFixes accepted a caller-supplied no-effect header edit")
	}
}

func TestSafeFixRejectsStaleSourceAndMissingProof(t *testing.T) {
	doc := parseFontOverrideText(`{\fs21\fs21}A`)
	diagnostics := analyzeDocumentTest(doc)
	if _, _, err := applyDefaultFixes(doc.Text+"B", diagnostics, false); err == nil {
		t.Fatal("SafeFix applied after its source changed")
	}
	unproved := []Diagnostic{{
		Condition: IssueNoEffect, FixSafety: SafeFix, Edits: []TextEdit{{Start: 1, End: 2}},
	}}
	fixed, count, err := applyDefaultFixes("abc", unproved, true)
	if err != nil || count != 0 || fixed != "abc" {
		t.Fatalf("unproved fix changed the source: (%q, %d, %v)", fixed, count, err)
	}
	if safe, _, unfixable := CountFixes(unproved); safe != 0 || unfixable != 1 {
		t.Fatalf("unproved fix counts = safe %d, unfixable %d", safe, unfixable)
	}
}

func TestSafeFixProofPreservesFirstWinsOwnership(t *testing.T) {
	doc := parseFontOverrideText(`{\an7\an8}A`)
	diagnostics := analyzeDocumentTest(doc)
	var finding *Diagnostic
	for i := range diagnostics {
		if diagnostics[i].Condition == IssueNoEffect && diagnostics[i].Tag == "an" {
			finding = &diagnostics[i]
			break
		}
	}
	if finding == nil || finding.FixSafety != SafeFix || finding.FixProof == nil {
		t.Fatalf("second first-wins tag has no all-target proof: %#v", diagnostics)
	}
	fixed, count, err := applyDefaultFixes(doc.Text, diagnostics, false)
	if err != nil || count != 1 || !strings.Contains(fixed, `\an7}A`) {
		t.Fatalf("first-wins fixed result = (%q, %d, %v)", fixed, count, err)
	}
}
