package lintreport

import (
	"testing"

	"assx/internal/lint"
)

func TestCompatibilityScopeUsesPhysicalColumn(t *testing.T) {
	source := "[Script Info]\nScriptType: v4.00+\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,,{\\blur101}x\n"
	doc := defaultDocument(source)
	findings := analyzeDocument(t, doc)
	view := Build("scope.ass", findings, doc)
	found := false
	for i, diagnostic := range findings {
		if len(diagnostic.Renderers) < 2 || diagnostic.Tag != "blur" {
			continue
		}
		found = true
		shown := view.Groups[0].Diagnostics[i]
		if shown.SourceColumn != diagnostic.Column || shown.Renderer != diagnostic.RendererNames() {
			t.Fatalf("compatibility span or scope changed: column %d to %d", diagnostic.Column, shown.SourceColumn)
		}
	}
	if !found {
		t.Fatal("missing compatibility observation")
	}
}

func TestCompatibilitySpanMapsToDocument(t *testing.T) {
	const prefix = "Dialogue: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,,"
	source := "[Script Info]\nScriptType: v4.00+\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n" +
		prefix + `{\blur101}x` + "\n"
	doc := defaultDocument(source)
	findings := analyzeDocument(t, doc)
	view := Build("scope.ass", findings, doc)
	found := false
	for i, d := range findings {
		if len(d.Renderers) < 2 || d.Tag != "blur" {
			continue
		}
		found = true
		shown := view.Groups[0].Diagnostics[i]
		if shown.SourceColumn != len(prefix)+2 || shown.SourceWidth != len(`\blur101`) || d.SourceSpan == nil {
			t.Fatalf("compatibility span mislocated: %d:%d", shown.SourceColumn, shown.SourceWidth)
		}
	}
	if !found {
		t.Fatal("missing compatibility findings")
	}
}

func TestPrimaryScopeUsesConcretePrefixSpan(t *testing.T) {
	const prefix = "Dialogue: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,,"
	source := "[Script Info]\nScriptType: v4.00+\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n" +
		prefix + `{\fsvp6}x` + "\n"
	doc := defaultDocument(source)
	findings := analyzeDocument(t, doc)
	view := Build("scope.ass", findings, doc)
	found := false
	for i, diagnostic := range findings {
		if diagnostic.Condition != lint.IssueInvalidValue || diagnostic.Tag != "fs" {
			continue
		}
		found = true
		shown := view.Groups[0].Diagnostics[i]
		if shown.SourceColumn != len(prefix)+2 || shown.SourceWidth != len(`\fsvp6`) {
			t.Fatalf("matched prefix lost concrete span: %d:%d", shown.SourceColumn, shown.SourceWidth)
		}
	}
	if !found {
		t.Fatal("missing primary prefix diagnostic")
	}
}
