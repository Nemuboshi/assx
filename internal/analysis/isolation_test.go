package analysis_test

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"assx/internal/analysis"
	"assx/internal/ass"
)

const isolationFixture = `[Script Info]
ScriptType: v4.00+
PlayResX: 640
PlayResY: 480
WrapStyle: 0
ScaledBorderAndShadow: yes
YCbCr Matrix: TV.601

[V4+ Styles]
Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding
Style: Default,Arial,20,&H00FFFFFF,&H000000FF,&H00000000,&H00000000,0,0,0,0,100,100,0,0,1,2,0,2,10,10,10,1

[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
Dialogue: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,,{\b1\b1}Hello
`

func analyzeIsolationFixture(t *testing.T) *analysis.Result {
	t.Helper()
	text := isolationFixture
	parsed := ass.ParseSource(text)
	snapshot, err := analysis.NewSnapshot("untitled:isolation.ass", text, nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := analysis.Analyze(context.Background(), snapshot, parsed, analysis.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestReturnedFindingsAreIndependent(t *testing.T) {
	result := analyzeIsolationFixture(t)
	before := mustJSON(t, result.Findings())
	findings := result.Findings()
	if len(findings) == 0 {
		t.Fatal("fixture produced no findings")
	}
	for i := range findings {
		diagnostic := &findings[i].Diagnostic
		diagnostic.Severity = "corrupted"
		diagnostic.Title = "corrupted"
		if len(diagnostic.Renderers) > 0 {
			diagnostic.Renderers[0].Status = "corrupted"
		}
		if len(diagnostic.Sources) > 0 {
			diagnostic.Sources[0] = "corrupted"
		}
		if len(diagnostic.Edits) > 0 {
			diagnostic.Edits[0].Start = -1
		}
		if diagnostic.SourceSpan != nil {
			diagnostic.SourceSpan.Start = -1
		}
		if diagnostic.FixProof != nil {
			diagnostic.FixProof.SourceSHA256 = "corrupted"
			if len(diagnostic.FixProof.Interpretations) > 0 {
				diagnostic.FixProof.Interpretations[0].Target.Renderer = "corrupted"
			}
		}
	}
	after := mustJSON(t, result.Findings())
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("mutating a returned finding changed result state\nbefore: %s\nafter:  %s", before, after)
	}
}

func TestReturnedDiagnosticsAreIndependent(t *testing.T) {
	result := analyzeIsolationFixture(t)
	ctx := context.Background()
	beforeDiagnostics, err := result.Diagnostics(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(beforeDiagnostics) == 0 {
		t.Fatal("fixture produced no diagnostics")
	}
	before := mustJSON(t, beforeDiagnostics)
	for i := range beforeDiagnostics {
		diagnostic := &beforeDiagnostics[i]
		diagnostic.Severity = "corrupted"
		diagnostic.Title = "corrupted"
		if len(diagnostic.Renderers) > 0 {
			diagnostic.Renderers[0].Status = "corrupted"
		}
		if len(diagnostic.Sources) > 0 {
			diagnostic.Sources[0] = "corrupted"
		}
		if len(diagnostic.Edits) > 0 {
			diagnostic.Edits[0].Start = -1
		}
		if diagnostic.SourceSpan != nil {
			diagnostic.SourceSpan.Start = -1
		}
		if diagnostic.FixProof != nil {
			diagnostic.FixProof.SourceSHA256 = "corrupted"
			if len(diagnostic.FixProof.Interpretations) > 0 {
				diagnostic.FixProof.Interpretations[0].Target.Renderer = "corrupted"
			}
		}
	}
	afterDiagnostics, err := result.Diagnostics(ctx)
	if err != nil {
		t.Fatal(err)
	}
	after := mustJSON(t, afterDiagnostics)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("mutating returned diagnostics changed result state\nbefore: %s\nafter:  %s", before, after)
	}
}
