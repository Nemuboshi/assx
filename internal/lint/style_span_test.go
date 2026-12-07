package lint

import "testing"

// An all-whitespace Style field has an empty value. Its diagnostic span must
// stay zero-width at the value position, never reversed.
func TestWhitespaceOnlyStyleColourSpanIsOrdered(t *testing.T) {
	source := "[SCript Info]\nScriptType:v4.00+\n\n\n[V4+ StYles]\n\nStyle:0,,0,       ,000000000000000000000000000000000000000000000000000000"
	doc := defaultDocument(source)
	diagnostics := analyzeDocumentForTargetsUnproved(doc, DefaultAnalysisTargets(), nil)
	found := false
	for _, diagnostic := range diagnostics {
		if diagnostic.Condition != IssueMalformedStyleColour {
			continue
		}
		found = true
		if diagnostic.SourceSpan == nil {
			t.Fatal("style-colour diagnostic has no source span")
		}
		span := *diagnostic.SourceSpan
		if span.Start > span.End {
			t.Fatalf("reversed style-colour span: %#v", span)
		}
		if span.Start < 0 || span.End > len(source) {
			t.Fatalf("out-of-range style-colour span: %#v", span)
		}
	}
	if !found {
		t.Fatal("missing style-colour diagnostic")
	}
}
