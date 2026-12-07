package lint

import (
	"encoding/json"
	"testing"
)

func FuzzLintAnalyzeDocument(f *testing.F) {
	seeds := []string{
		"",
		"[Events]\n",
		"[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,,{\\b1\\b1}Hello\n",
		"[Script Info]\nScriptType: v4.00+\nPlayResX: 640\nPlayResY: 480\n\n[V4+ Styles]\nFormat: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\nStyle: Default,Arial,20,&H00FFFFFF,&H000000FF,&H00000000,&H00000000,0,0,0,0,100,100,0,0,1,2,0,2,10,10,10,1\n\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,,{\\t(0,500,\\fscx120)\\rMissing}x\n",
		"[Events]\nDialogue: broken\n",
		"[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,bad,0:00:01.00,Missing,,0,0,0,,{\\fs\\clip(1,2,3)\\k}x\n",
	}
	for _, seed := range seeds {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, source string) {
		if len(source) > 1<<13 {
			t.Skip()
		}
		doc := defaultDocument(source)
		diagnostics := analyzeDocumentTest(doc)
		previousLine, previousColumn := -1, -1
		hasProof := false
		for _, diagnostic := range diagnostics {
			if diagnostic.Line < previousLine || (diagnostic.Line == previousLine && diagnostic.Column < previousColumn) {
				t.Fatalf("diagnostics are not ordered: (%d,%d) after (%d,%d)",
					diagnostic.Line, diagnostic.Column, previousLine, previousColumn)
			}
			previousLine, previousColumn = diagnostic.Line, diagnostic.Column
			if diagnostic.SourceSpan != nil {
				span := *diagnostic.SourceSpan
				if span.Start < 0 || span.End > len(source) || span.Start > span.End {
					t.Fatalf("out-of-range source span: %#v", span)
				}
			}
			if diagnostic.FixProof != nil {
				hasProof = true
				if diagnostic.FixProof.SourceSHA256 == "" || len(diagnostic.FixProof.Targets) == 0 {
					t.Fatalf("incomplete proof: %#v", diagnostic.FixProof)
				}
			}
			if diagnostic.FixSafety == SafeFix {
				if len(diagnostic.Edits) == 0 {
					t.Fatalf("SafeFix without edits: %#v", diagnostic)
				}
				if diagnostic.FixProof == nil && diagnostic.FixProofRef == 0 {
					t.Fatalf("SafeFix without proof: %#v", diagnostic)
				}
			}
		}
		for _, diagnostic := range diagnostics {
			if diagnostic.FixProofRef > 0 && !hasProof {
				t.Fatalf("proof reference without a proof: %#v", diagnostic)
			}
		}
		first, err := json.Marshal(diagnostics)
		if err != nil {
			t.Fatal(err)
		}
		second, err := json.Marshal(analyzeDocumentTest(doc))
		if err != nil {
			t.Fatal(err)
		}
		if string(first) != string(second) {
			t.Fatal("analysis is not deterministic")
		}
	})
}

func FuzzProofBatchBuild(f *testing.F) {
	for _, seed := range []string{
		"[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,,{\\b1\\b1}Hello\n",
		"[Script Info]\nScriptType: v4.00+\nPlayResX: 640\nPlayResY: 480\n\n[V4+ Styles]\nFormat: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\nStyle: Default,Arial,20,&H00FFFFFF,&H000000FF,&H00000000,&H00000000,0,0,0,0,100,100,0,0,1,2,0,2,10,10,10,1\n\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,,{\\fscx100\\fscx100}Hello\n",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, source string) {
		if len(source) > 1<<12 {
			t.Skip()
		}
		doc := defaultDocument(source)
		diagnostics := analyzeDocumentForTargetsUnproved(doc, DefaultAnalysisTargets(), nil)
		var candidate *Diagnostic
		for i := range diagnostics {
			diagnostic := &diagnostics[i]
			if diagnostic.Condition == IssueNoEffect && diagnostic.FixSafety == SafeFix && len(diagnostic.Edits) > 0 {
				candidate = diagnostic
				break
			}
		}
		if candidate == nil {
			return
		}
		selected := FixEditProof{Condition: candidate.Condition, Edit: candidate.Edits[0]}
		batch := newProofBatch(source, doc, DefaultAnalysisTargets().Profiles())
		proof, err := batch.build([]FixEditProof{selected}, map[FixEditProof]struct{}{selected: {}})
		if err != nil {
			if proof != nil {
				t.Fatalf("proof returned with error %v: %#v", err, proof)
			}
			return
		}
		if proof == nil {
			t.Fatal("nil proof with nil error")
		}
		if proof.SourceSHA256 == "" || len(proof.Targets) == 0 || len(proof.SourceEdits) != 1 {
			t.Fatalf("incomplete proof: %#v", proof)
		}
		if proof.SourceEdits[0] != selected {
			t.Fatalf("proof source edit = %#v, want %#v", proof.SourceEdits[0], selected)
		}
	})
}
