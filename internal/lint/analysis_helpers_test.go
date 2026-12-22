package lint

import (
	"context"
	"strings"
	"testing"

	"assx/internal/ass"
	"assx/internal/ass/renderer"
)

const dialogueTestDocumentTemplate = `[Script Info]
ScriptType: v4.00+
PlayResX: 640
PlayResY: 480
LayoutResX: 640
LayoutResY: 480
YCbCr Matrix: None
[V4+ Styles]
Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding
Style: Default,Arial,20,&H00FFFFFF,&H000000FF,&H00000000,&H00000000,0,0,0,0,100,100,0,0,1,2,2,2,0,0,0,1
[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
Dialogue: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,,<DIALOGUE TEXT>
`

func dialogueTestDocument(text string) string {
	return strings.Replace(dialogueTestDocumentTemplate, "<DIALOGUE TEXT>", text, 1)
}

func discoverAndProveSession(source ass.Parsed, targets AnalysisTargets) ([]Diagnostic, int, error) {
	ctx := context.Background()
	session, err := Discover(ctx, source, targets, nil)
	if err != nil {
		return nil, 0, err
	}
	pending := session.Findings()
	var handles []CandidateID
	var ordinals []int
	for i, finding := range pending {
		if finding.HasFixCandidate {
			handles = append(handles, finding.Candidate)
			ordinals = append(ordinals, i)
		}
	}
	proved, err := session.ProveFixes(ctx, handles)
	if err != nil {
		return nil, 0, err
	}
	session.ReleaseProofCache()
	out := make([]Diagnostic, len(pending))
	for i, finding := range pending {
		out[i] = finding.Diagnostic
	}
	for i, diagnostic := range proved {
		out[ordinals[i]] = diagnostic
	}
	return out, len(handles), nil
}

func analyzeTestSession(source ass.Parsed, targets AnalysisTargets) []Diagnostic {
	out, _, err := discoverAndProveSession(source, targets)
	if err != nil {
		panic(err)
	}
	return out
}

func analyzeDocumentSession(tb testing.TB, source ass.Parsed, targets AnalysisTargets) ([]Diagnostic, int) {
	tb.Helper()
	out, candidates, err := discoverAndProveSession(source, targets)
	if err != nil {
		tb.Fatal(err)
	}
	return out, candidates
}

func analyzeDocumentTest(doc renderer.Document) []Diagnostic {
	return analyzeTestSession(ass.ParseSource(doc.Text), DefaultAnalysisTargets())
}

func analyzeTargetsTest(doc renderer.Document, targets AnalysisTargets) []Diagnostic {
	return analyzeTestSession(ass.ParseSource(doc.Text), targets)
}

func analyzeRendererTest(doc renderer.Document, profile renderer.Profile) []Diagnostic {
	return analyzeTestSession(ass.ParseSource(doc.Text), AnalysisTargets{Primary: profile})
}

func analyzeDialogueTest(t *testing.T, text string) []Diagnostic {
	t.Helper()
	out, _ := analyzeDocumentSession(t, ass.ParseSource(dialogueTestDocument(text)), DefaultAnalysisTargets())
	return out
}

func analyzeDialoguePendingTest(t *testing.T, text string, profile renderer.Profile) []PendingFinding {
	t.Helper()
	session, err := Discover(context.Background(), ass.ParseSource(dialogueTestDocument(text)), AnalysisTargets{Primary: profile}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return session.Findings()
}

func pendingDiagnostics(pending []PendingFinding) []Diagnostic {
	out := make([]Diagnostic, len(pending))
	for i, finding := range pending {
		out[i] = finding.Diagnostic
	}
	return out
}
