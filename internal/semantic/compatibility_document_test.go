package semantic

import (
	"assx/internal/ass"
	"fmt"
	"strings"
	"testing"
)

func TestDocumentCompatibilitySourceAlignedLayoutsAndTags(t *testing.T) {
	source := "[Script Info]\r\nScriptType: v4.00+\r\n[V4+ Styles]\r\nFormat: Fontname, Name, Fontsize\r\nStyle: Arial,Default,20\r\n[Events]\r\nFormat: Start, End, Layer, Style, Actor, MarginL, MarginR, MarginV, Effect, Text\r\nDialogue: 0:00:00.00,0:00:01.00,0,Default,,0,0,0,,{\\pos(1,,2)\\pos(4,5)}A\r\n"
	findings := CompareDocument(ass.ParseConcreteDocument(source), nil)
	var style, event, args, ownership bool
	for _, f := range findings {
		if f.Dimension == "document/style-layout" && f.Status == CompatibilityDivergent {
			style = true
		}
		if f.Dimension == "document/dialogue-layout" && f.Status == CompatibilityDivergent {
			event = true
		}
		if f.Dimension == "arguments" && f.Status == CompatibilityEquivalent && f.Left.Resolution.Raw == `\pos(1,,2)` {
			args = true
			if source[f.Source.Start:f.Source.End] != `\pos(1,,2)` {
				t.Fatal("dialogue span is not absolute document source")
			}
		}
		if f.Dimension == "ownership" && f.Status == CompatibilityEquivalent && f.Source.Start == strings.Index(source, `\pos(4,5)`) {
			ownership = true
			for _, interpretation := range []*Interpretation{f.Left, f.Right} {
				if owner, ok := interpretation.Owners["position"]; !ok || owner.Start != strings.Index(source, `\pos(1,,2)`) {
					t.Fatalf("lost absolute first owner: %#v", interpretation.Owners)
				}
			}
		}
	}
	if !style || !event || !args || !ownership {
		t.Fatalf("missing comparisons: style=%t event=%t args=%t ownership=%t", style, event, args, ownership)
	}
}

func TestDocumentCompatibilityUnresolvedDialectAndDistinctText(t *testing.T) {
	for _, source := range []string{
		"[Events]\nDialogue: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,,{\\fs20}A\n",
		"[Script Info]\nScriptType: v4.00++\n[Events]\nDialogue: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,,{\\fs20}A\n",
		"[Script Info]\nScriptType: v4.00+\n[Events]\nFormat: Text\nDialogue: {\\fs20}A\n",
	} {
		findings := CompareDocument(ass.ParseConcreteDocument(source), nil)
		if len(findings) == 0 {
			t.Fatal("dropped unresolved document")
		}
		unresolved, notComparable := false, false
		for _, f := range findings {
			unresolved = unresolved || f.Status == CompatibilityUnresolved
			notComparable = notComparable || f.Status == CompatibilityNotComparable
			if f.Dimension == "state" && f.Status == CompatibilityEquivalent {
				t.Fatal("document context invented state equivalence")
			}
		}
		if strings.Contains(source, "Format: Text") {
			if !notComparable {
				t.Fatalf("different Text spans were not marked not comparable: %q", source)
			}
			continue
		}
		if !unresolved {
			t.Fatalf("no unresolved result for %q", source)
		}
	}
}

func TestDocumentCompatibilityIgnoresMalformedFormatKeywords(t *testing.T) {
	for _, source := range []string{
		"[Script Info]\nScriptType: v4.00+\n[Events]\nformat: Text\nDialogue: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,,A\n",
		"[Script Info]\nScriptType: v4.00+\n[Events]\nFormat : Text\nDialogue: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,,A\n",
	} {
		for _, f := range CompareDocument(ass.ParseConcreteDocument(source), nil) {
			if strings.HasSuffix(f.Dimension, "-layout") && f.Status != CompatibilityEquivalent {
				t.Fatalf("libass consumed an ignored Format keyword: %#v", f)
			}
		}
	}
}

func TestDocumentCompatibilityActorAlias(t *testing.T) {
	source := "[Script Info]\nScriptType: v4.00+\n[Events]\nFormat: Layer, Start, End, Style, Actor, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,,A\n"
	for _, f := range CompareDocument(ass.ParseConcreteDocument(source), nil) {
		if strings.HasSuffix(f.Dimension, "-layout") && f.Status != CompatibilityEquivalent {
			t.Fatalf("Actor alias introduced a false difference: %#v", f)
		}
	}
}

func TestDocumentCompatibilityDifferentTextIsNotComparable(t *testing.T) {
	source := "[Script Info]\nScriptType: v4.00+\n[Events]\n" +
		"Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Text, Effect\n" +
		"Dialogue: 0,0:00:00.00,0:00:02.00,Default,,0,0,0,{\\k20}Hi,{\\k10}X\n"
	findings := CompareDocument(ass.ParseConcreteDocument(source), nil)
	layout := false
	for _, f := range findings {
		if f.Dimension == "document/dialogue-layout" && f.Status == CompatibilityNotComparable {
			layout = true
		}
		switch f.Dimension {
		case "dispatch", "arguments", "signature", "state", "ownership", "application":
			t.Fatalf("compared tags on different Text spans: %#v", f)
		}
	}
	if !layout {
		t.Fatalf("missing not-comparable layout finding: %#v", findings)
	}
}

func TestDocumentCompatibilityShiftsCachedDetailSpans(t *testing.T) {
	const tag = `{\pos(1,2)}A`
	source := "[Script Info]\nScriptType: v4.00+\n[Events]\n" +
		"Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n" +
		"Dialogue: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,," + tag + "\n" +
		"Dialogue: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,," + tag + "\n"
	var starts []int
	for at := 0; ; {
		index := strings.Index(source[at:], tag)
		if index < 0 {
			break
		}
		starts = append(starts, at+index)
		at += index + len(tag)
	}
	if len(starts) != 2 {
		t.Fatalf("found %d dialogue texts, want 2", len(starts))
	}
	args, ownership := make(map[int]bool), make(map[int]bool)
	for _, finding := range CompareDocument(ass.ParseConcreteDocument(source), nil) {
		for _, start := range starts {
			switch {
			case finding.Dimension == "arguments" && finding.Source.Start == start+1:
				want := fmt.Sprintf(`"1" at [%d,%d), "2" at [%d,%d)`, start+6, start+7, start+8, start+9)
				if !strings.Contains(finding.Detail, want) {
					t.Fatalf("arguments detail did not shift to occurrence %d: %q", start, finding.Detail)
				}
				args[start] = true
			case finding.Dimension == "ownership" && finding.Source.Start == start+1:
				want := fmt.Sprintf("position=[%d,%d)", start+1, start+10)
				if !strings.Contains(finding.Detail, want) {
					t.Fatalf("ownership detail did not shift to occurrence %d: %q", start, finding.Detail)
				}
				ownership[start] = true
			}
		}
	}
	for _, start := range starts {
		if !args[start] || !ownership[start] {
			t.Fatalf("missing shifted findings for occurrence %d", start)
		}
	}
}
