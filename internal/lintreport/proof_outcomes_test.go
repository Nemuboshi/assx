package lintreport

import (
	"encoding/json"
	"testing"

	"assx/internal/lint"
)

func TestReportFixOutcomesUseValidatedGroupedProofs(t *testing.T) {
	source := "[Script Info]\nScriptType: v4.00+\nPlayResX: 640\nPlayResY: 480\nLayoutResX: 640\nLayoutResY: 480\nYCbCr Matrix: None\n[V4+ Styles]\nFormat: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\nStyle: Default,Arial,20,&H00FFFFFF,&H000000FF,&H00000000,&H00000000,0,0,0,0,100,100,0,0,1,2,2,2,0,0,0,1\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,,{\\fs21\\fs21}A{\\fs22\\fs22}B\n"
	doc := defaultDocument(source)
	diagnostics := analyzeDocument(t, doc)
	data, err := json.Marshal(diagnostics)
	if err != nil {
		t.Fatal(err)
	}
	var decoded []lint.Diagnostic
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	for _, ds := range [][]lint.Diagnostic{diagnostics, decoded} {
		safe, unsafe, unfixable := lint.CountFixes(ds)
		view := Build("proof.ass", ds, doc)
		if safe != 2 || view.Remaining.Safe != safe || view.Remaining.Unsafe != unsafe || view.Remaining.Unfixable != unfixable {
			t.Fatalf("presenter totals disagree with verified metadata: %+v", view.Remaining)
		}
	}
	for i := range decoded {
		if decoded[i].FixProof != nil {
			decoded[i].FixProof.SourceEdits = nil
		}
	}
	view := Build("proof.ass", decoded, doc)
	if view.Remaining.Safe != 0 {
		t.Fatal("tampered proof retained a safe badge")
	}
	view = Build("proof.ass", []lint.Diagnostic{{FixSafety: lint.SafeFix, Edits: []lint.TextEdit{{Start: 1, End: 2}}, FixProofRef: 1}}, doc)
	if view.Remaining.Safe != 0 {
		t.Fatal("dangling proof reference retained a safe badge")
	}
}
