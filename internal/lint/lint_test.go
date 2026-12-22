package lint

import (
	"strings"
	"testing"
)

func TestAnalyzeReportsUnknownAndRepeatedSlashAsSuggestion(t *testing.T) {
	diagnostics := analyzeDialogueTest(t, `{\\blur2\mystery}`)
	ids := make(map[string]Severity)
	for _, diagnostic := range diagnostics {
		ids[diagnostic.Condition] = diagnostic.Severity
	}
	if ids[IssueRepeatedSlash] != Suggestion || ids[IssueUnknownTag] != Suggestion {
		t.Fatalf("diagnostic severities = %#v", ids)
	}
}

func TestAnalyzeReportsSameValueAssignments(t *testing.T) {
	cases := []struct {
		name string
		text string
		want int
	}{
		{name: "same font size", text: `{\fs21}A{\fs21}B`, want: 1},
		{name: "numeric forms", text: `{\fs21}A{\fs21.0}B`, want: 1},
		{name: "same blur", text: `{\blur1}A{\blur1}B`, want: 1},
		{name: "color alias", text: `{\c&H00FF00&}A{\1c&H00FF00&}B`, want: 1},
		{name: "rotation alias", text: `{\fr1}A{\frz1.0}B`, want: 1},
		{name: "all border slots", text: `{\xbord3\ybord3}A{\bord3}B`, want: 1},
		{name: "partial border slots", text: `{\xbord3\ybord4}A{\bord3}B`},
		{name: "alpha multi-slot alias", text: `{\alpha&HFF&}A{\1a&HFF&}B`, want: 1},
		{name: "reset invalidates prior value", text: `{\fs21\r\fs21}A`, want: 1},
		{name: "relative size is not absolute", text: `{\fs21}A{\fs+10}B`},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			var findings []Diagnostic
			for _, diagnostic := range analyzeDialogueTest(t, test.text) {
				if diagnostic.Condition == IssueNoEffect {
					findings = append(findings, diagnostic)
				}
			}
			if len(findings) != test.want {
				t.Fatalf("no-effect findings = %#v, want %d", findings, test.want)
			}
			if test.name == "reset invalidates prior value" && !strings.Contains(findings[0].Detail, "Reset before") {
				t.Fatalf("reset finding = %#v, want only the pre-reset assignment", findings[0])
			}
		})
	}
}

func TestAnalyzeAssignsMultiSlotTagsOnlyWhenEverySlotMatches(t *testing.T) {
	text := `{\xbord3\ybord3}A{\bord3}B`
	var findings []Diagnostic
	for _, diagnostic := range analyzeDialogueTest(t, text) {
		if diagnostic.Condition == IssueNoEffect {
			findings = append(findings, diagnostic)
		}
	}
	if len(findings) != 1 || findings[0].Tag != "bord" {
		t.Fatalf("multi-slot findings = %#v", findings)
	}
	source := dialogueTestDocument(text)
	fixed, _, err := applyDefaultFixes(source, findings, false)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(source, text, `{\xbord3\ybord3}AB`, 1)
	if fixed != want {
		t.Fatalf("fixed document = %q, want %q", fixed, want)
	}
}

func TestAnalyzeAssignFirstWinsAndTransitionBehavior(t *testing.T) {
	cases := []struct {
		name string
		text string
		want int
	}{
		{name: "assigned override", text: `{\fs10\fs21}x`, want: 1},
		{name: "first wins", text: `{\an5\an1}x`, want: 1},
		{name: "transition retains start value", text: `{\blur6\t(0,650,0.1,\blur0.6)}x`, want: 0},
		{name: "reset before text", text: `{\fs10\r}x`, want: 1},
		{name: "overridden after text remains effective", text: `{\fs10}x{\fs20}y`, want: 0},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			count := 0
			for _, diagnostic := range analyzeDialogueTest(t, test.text) {
				if diagnostic.Condition == IssueNoEffect {
					count++
				}
			}
			if count != test.want {
				t.Fatalf("got %d no-effect findings, want %d", count, test.want)
			}
		})
	}
}

func TestUnverifiedRepeatedSlashEditRemainsUnavailable(t *testing.T) {
	for _, text := range []string{
		`{\\blur2}x`,
		`{\\\blur2}x`,
	} {
		source := dialogueTestDocument(text)
		diagnostics := analyzeDialogueTest(t, text)
		for _, diagnostic := range diagnostics {
			if diagnostic.Condition == IssueRepeatedSlash && (diagnostic.FixSafety != "" || len(diagnostic.Edits) != 0) {
				t.Fatalf("unverified parser-prefix edit remains available: %#v", diagnostic)
			}
		}
		fixed, count, err := applyDefaultFixes(source, diagnostics, false)
		if err != nil || count != 0 || fixed != source {
			t.Errorf("unverified parser-prefix edit changed the source: (%q, %d, %v)", fixed, count, err)
		}
	}
}

func TestSafeFixRemovesOnlyTheRedundantTag(t *testing.T) {
	text := `{\fs10\fs21}word`
	source := dialogueTestDocument(text)
	diagnostics := analyzeDialogueTest(t, text)
	fixed, count, err := applyDefaultFixes(source, diagnostics, false)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(source, text, `{\fs21}word`, 1)
	if count != 1 || fixed != want {
		t.Fatalf("safe fix = (%q, %d), want (%q, 1)", fixed, count, want)
	}
}

func TestHeaderChecksAndUnsafeFixes(t *testing.T) {
	text := "[Script Info]\r\nPlayResX: 1920\r\nPlayResY: 1080\r\nYCbCr Matrix: TV.601\r\n[Events]\r\nFormat: Layer, Start, End, Text\r\nDialogue: 0,0,1,text\r\n"
	doc := defaultDocument(text)
	diagnostics := analyzeHeaders(doc)
	if len(diagnostics) != 2 || diagnostics[0].Condition != IssueMatrixHeader || diagnostics[1].Condition != IssueLayoutRes {
		t.Fatalf("header diagnostics = %#v", diagnostics)
	}
	if diagnostics[0].FixSafety != UnsafeFix || diagnostics[1].FixSafety != UnsafeFix {
		t.Fatalf("header fix safety = %#v", diagnostics)
	}
	unchanged, count, err := applyDefaultFixes(text, diagnostics, false)
	if err != nil || unchanged != text || count != 0 {
		t.Fatalf("safe-only apply = (%q, %d, %v)", unchanged, count, err)
	}
	fixed, count, err := applyDefaultFixes(text, diagnostics, true)
	if err != nil {
		t.Fatal(err)
	}
	if count != 2 || !strings.Contains(fixed, "YCbCr Matrix: TV.709") || !strings.Contains(fixed, "LayoutResX: 1920\r\nLayoutResY: 1080\r\n") {
		t.Fatalf("unsafe fixed text (%d fixes):\n%s", count, fixed)
	}
	if got := len(analyzeHeaders(defaultDocument(fixed))); got != 0 {
		t.Fatalf("fixed headers still produce %d diagnostics", got)
	}
}

func TestMissingMatrixUnsafeFixAddsExplicitNone(t *testing.T) {
	text := "[Script Info]\nPlayResX: 640\nPlayResY: 480\n[Events]\n"
	diagnostics := analyzeHeaders(defaultDocument(text))
	fixed, count, err := applyDefaultFixes(text, diagnostics, true)
	if err != nil {
		t.Fatal(err)
	}
	if count != 2 || !strings.Contains(fixed, "[Script Info]\nYCbCr Matrix: None\nLayoutResX: 640\nLayoutResY: 480\nPlayResX: 640") {
		t.Fatalf("missing header fixes = (%d, %q)", count, fixed)
	}
}

func TestApplyFixesRejectsOverlappingEdits(t *testing.T) {
	diagnostics := []Diagnostic{{
		FixSafety: SafeFix, FixProof: &FixProof{Targets: fixTargets(DefaultAnalysisTargets().Profiles())},
		Edits: []TextEdit{{Start: 1, End: 3}, {Start: 2, End: 4}},
	}}
	if _, _, err := applyDefaultFixes("abcdef", diagnostics, false); err == nil {
		t.Fatal("expected overlapping edit error")
	}
}

// provedNoEffectFix returns one source and its one proved no-effect finding.
func provedNoEffectFix(t *testing.T) (string, Diagnostic) {
	t.Helper()
	doc := parseFontOverrideText(`{\fs21\fs21}A`)
	for _, diagnostic := range analyzeDocumentTest(doc) {
		if diagnostic.Condition == IssueNoEffect && diagnostic.FixProof != nil && len(diagnostic.Edits) == 1 {
			return doc.Text, diagnostic
		}
	}
	t.Fatal("test document has no proved no-effect finding")
	return "", Diagnostic{}
}

// A candidate edit is authorized by the complete proof entry: its rule
// identity, source span, and replacement text must all match a proof edit.
func TestApplyFixesAuthorizesOnlyTheProvedEdit(t *testing.T) {
	source, proved := provedNoEffectFix(t)
	provedEdit := proved.FixProof.SourceEdits[0].Edit
	cases := []struct {
		name    string
		id      string
		edit    TextEdit
		outside bool
	}{
		{"proved edit", proved.Condition, provedEdit, false},
		{"different replacement", proved.Condition, TextEdit{Start: provedEdit.Start, End: provedEdit.End, Replacement: `\fs22`}, true},
		{"wider span", proved.Condition, TextEdit{Start: provedEdit.Start, End: provedEdit.End + 1, Replacement: provedEdit.Replacement}, true},
		{"narrower span", proved.Condition, TextEdit{Start: provedEdit.Start, End: provedEdit.End - 1, Replacement: provedEdit.Replacement}, true},
		{"different rule", IssueRepeatedSlash, provedEdit, true},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			diagnostic := proved
			diagnostic.Condition = test.id
			diagnostic.Edits = []TextEdit{test.edit}
			fixed, count, err := applyDefaultFixes(source, []Diagnostic{diagnostic}, false)
			outside := err != nil && strings.Contains(err.Error(), "outside its proof scope")
			if outside != test.outside {
				t.Fatalf("ApplyFixes error = %v, want outside-proof-scope %v", err, test.outside)
			}
			if test.outside {
				return
			}
			if err != nil || count != 1 || fixed == source {
				t.Fatalf("proved edit application = (%q, %d, %v)", fixed, count, err)
			}
		})
	}
}

// Repeated proof entries authorize the same edit: membership is a set of
// complete entries, not a count. Verification still rejects the duplicate
// later, which is where a proof carrying a repeated edit cannot survive.
func TestApplyFixesAuthorizesRepeatedProofEntry(t *testing.T) {
	source, proved := provedNoEffectFix(t)
	entry := proved.FixProof.SourceEdits[0]
	proof := *proved.FixProof
	proof.SourceEdits = []FixEditProof{entry, entry}
	diagnostic := proved
	diagnostic.Edits = []TextEdit{entry.Edit, entry.Edit}
	diagnostic.FixProof = &proof
	if _, _, err := applyDefaultFixes(source, []Diagnostic{diagnostic}, false); err == nil || strings.Contains(err.Error(), "outside its proof scope") {
		t.Fatalf("repeated proof entries lost authorization: %v", err)
	}
}

// The membership index must answer exactly what the linear scan answers. An
// index broader than the scan authorizes a foreign edit; one narrower rejects a
// proved edit. Rule identity, span, and replacement text are all part of the
// key, and one span can carry two rule identities.
func TestProofEditMembershipMatchesLinearScan(t *testing.T) {
	proved := []FixEditProof{
		{Condition: IssueNoEffect, Edit: TextEdit{Start: 1, End: 4, Replacement: `\b1`}},
		{Condition: IssueNoEffect, Edit: TextEdit{Start: 9, End: 14}},
		{Condition: IssueRepeatedSlash, Edit: TextEdit{Start: 9, End: 14}},
	}
	proof := &FixProof{SourceEdits: proved}
	membership := proofEditsOf(proof)
	probes := append([]FixEditProof{}, proved...)
	probes = append(probes,
		FixEditProof{Condition: IssueNoEffect, Edit: TextEdit{Start: 1, End: 4}},
		FixEditProof{Condition: IssueNoEffect, Edit: TextEdit{Start: 1, End: 5, Replacement: `\b1`}},
		FixEditProof{Condition: IssueNoEffect, Edit: TextEdit{Start: 0, End: 4, Replacement: `\b1`}},
		FixEditProof{Condition: IssueUnknownTag, Edit: TextEdit{Start: 9, End: 14}},
		FixEditProof{Condition: IssueNoEffect, Edit: TextEdit{Start: 100, End: 101}},
	)
	for _, probe := range probes {
		got, want := membership.contains(probe), proofContainsEdit(proof, probe)
		if got != want {
			t.Fatalf("membership index and linear scan disagree on %#v: index=%v scan=%v", probe, got, want)
		}
	}
	if !membership.contains(proved[0]) {
		t.Fatal("membership index rejected a proved edit")
	}
	if membership.contains(probes[len(proved)]) {
		t.Fatal("membership index authorized an edit the proof does not contain")
	}
	if proofEditsOf(&FixProof{}).contains(proved[0]) {
		t.Fatal("empty proof authorized an edit")
	}
}

// Authorization work must grow with the edit count, not with its square.
func TestApplyFixesDoesNotScanEveryProofEdit(t *testing.T) {
	measure := func(dialogues int) (int, int) {
		doc := defaultDocument(benchmarkASSDocument(dialogues))
		findings := analyzeDocumentTest(doc)
		before := proofMembershipComparisons.Load()
		fixed, count, err := applyDefaultFixes(doc.Text, findings, false)
		work := int(proofMembershipComparisons.Load() - before)
		if err != nil || count != 3*dialogues || fixed == doc.Text {
			t.Fatalf("applying %d proved edits: count=%d err=%v", 3*dialogues, count, err)
		}
		return work, count
	}
	small, smallEdits := measure(100)
	large, largeEdits := measure(400)
	if large > small*8 {
		t.Fatalf("membership comparisons grew with the square of the edit count: %d for %d edits, %d for %d edits",
			small, smallEdits, large, largeEdits)
	}
}

func TestRuleRegistryHasStableMetadata(t *testing.T) {
	rules := []struct {
		id, want string
	}{
		{IssueArgumentCount, "arity"}, {IssueInvalidValue, "value"},
		{ConditionDispatch, "dispatch"}, {ConditionState, "state"},
		{ConditionLayout, "layout"}, {IssueFontComma, "font-comma"},
		{IssueVSFilterModTag, "portability"}, {IssueNoEffect, "no-effect"},
		{IssueUnknownTag, "unknown-tag"}, {IssueMatrixHeader, "matrix-header"},
		{IssueLayoutRes, "layout-resolution"}, {IssueRepeatedSlash, "repeated-slash"},
		{IssueStyleInteger, "style-integer"}, {IssueStyleFloat, "style-float"},
		{IssueRedundantStyleOverrides, "redundant-style"}, {IssueRepeatedOpenBrace, "repeated-brace"},
		{IssueUndefinedStyle, "style-reference"},
		{IssueEmptyOverrideBlock, "empty-block"}, {IssueOverrideJunk, "junk"}, {IssueMalformedDrawing, "drawing"},
		{IssueStyleBoxGeometry, "border-box"}, {IssueStyleBorderMode, "border-mode"},
	}
	for _, test := range rules {
		id := test.id
		if id != test.want {
			t.Errorf("rule ID = %q, want %q", id, test.want)
		}
		rule := ruleFor(id)
		if !hasCondition(id) || rule.Condition != id || rule.Title == "" || rule.Description == "" {
			t.Errorf("rule %q is missing required metadata: %#v", id, rule)
		}
	}
}

func TestNoEffectTransformFixRequiresVerifiedSignature(t *testing.T) {
	cases := []struct {
		text        string
		want        string
		wantSafeFix bool
	}{
		{text: `{\pos(100,100)\t()}A`, want: `{\pos(100,100)\t()}A`},
		{text: `{\pos(100,100)\bord3\t(\bord3)}A`, want: `{\pos(100,100)\bord3}A`, wantSafeFix: true},
	}
	for _, test := range cases {
		source := dialogueTestDocument(test.text)
		diagnostics := analyzeDialogueTest(t, test.text)
		var transform []Diagnostic
		for _, diagnostic := range diagnostics {
			if diagnostic.Condition == IssueNoEffect && diagnostic.Tag == "t" {
				transform = append(transform, diagnostic)
			}
		}
		if len(transform) != 1 {
			t.Fatalf("%s: diagnostics = %#v", test.text, diagnostics)
		}
		if !test.wantSafeFix {
			if transform[0].FixSafety != "" || len(transform[0].Edits) != 0 {
				t.Fatalf("unverified transform signature remained fixable: %#v", transform[0])
			}
			for _, includeUnsafe := range []bool{false, true} {
				fixed, count, err := applyDefaultFixes(source, transform, includeUnsafe)
				if err != nil || count != 0 || fixed != source {
					t.Fatalf("unverified transform changed with unsafe=%t: (%q, %d, %v)", includeUnsafe, fixed, count, err)
				}
			}
			continue
		}
		if transform[0].FixSafety != SafeFix {
			t.Fatalf("verified transform fix lacks proof: %#v", transform[0])
		}
		fixed, count, err := applyDefaultFixes(source, transform, false)
		want := strings.Replace(source, test.text, test.want, 1)
		if err != nil || count != 1 || fixed != want {
			t.Fatalf("%s: fixed=%q count=%d, want %q (%v)", test.text, fixed, count, test.want, err)
		}
	}
}
