package renderer

import (
	"slices"
	"testing"

	"assx/internal/ass"
)

func TestDocumentCursorTracksSectionAndFormats(t *testing.T) {
	tree := ass.ParseConcreteDocument("[Events]\nFormat: Layer, Text\n[V4+ Styles]\nName: x\n")
	var cursor documentCursor
	for _, line := range tree.Lines {
		cursor.enter(line)
	}
	if cursor.Section() != "v4+ styles" {
		t.Fatalf("section = %q", cursor.Section())
	}
	cursor.setEventFormat("Layer, actor", true)
	if cursor.eventFormat[1] != "name" {
		t.Fatalf("event format = %v", cursor.eventFormat)
	}
	cursor.setStyleFormat("Name, Actor", true)
	if cursor.styleFormat[1] != "name" {
		t.Fatalf("style format = %v", cursor.styleFormat)
	}
	cursor.resetStyleFormat()
	if cursor.styleFormatOrDefault(func(string) []string { return []string{"fallback"} })[0] != "fallback" {
		t.Fatalf("style default = %v", cursor.styleFormat)
	}
}

func TestRecordKeyKeepsExactAndLowerForms(t *testing.T) {
	tree := ass.ParseConcreteDocument("Format: Layer\n  Format : Text\n")
	key, exact, ok := recordKey(tree.Lines[0])
	if !ok || key != "format" || exact != "Format" {
		t.Fatalf("record key = %q, %q, %t", key, exact, ok)
	}
	key, exact, ok = recordKey(tree.Lines[1])
	if !ok || key != "format" || exact != "Format " {
		t.Fatalf("indented record key = %q, %q, %t", key, exact, ok)
	}
}

func TestRecordPartitionRulesKeepPassChoices(t *testing.T) {
	libass, err := Standard(Libass)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name               string
		source             string
		defaultFormat      []string
		layoutColumns      []string
		layoutKnown        bool
		defaultHasDialogue bool
	}{
		{
			name:               "format keyword case",
			source:             "[Script Info]\nScriptType: v4.00+\n[Events]\nformat: Layer, Text\nDialogue: 0,hello\n",
			defaultFormat:      []string{"layer", "text"},
			layoutColumns:      assEventColumns,
			layoutKnown:        true,
			defaultHasDialogue: true,
		},
		{
			name:               "actor alias",
			source:             "[Script Info]\nScriptType: v4.00+\n[Events]\nFormat: Layer, Actor, Text\nDialogue: 0,Speaker,hello\n",
			defaultFormat:      []string{"layer", "actor", "text"},
			layoutColumns:      []string{"layer", "name", "text"},
			layoutKnown:        true,
			defaultHasDialogue: true,
		},
		{
			name:               "script type gate",
			source:             "[Script Info]\n[Events]\nFormat: Layer, Text\nDialogue: 0,hello\n",
			defaultFormat:      []string{"layer", "text"},
			layoutColumns:      []string{"layer", "text"},
			layoutKnown:        false,
			defaultHasDialogue: true,
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			source := ass.ParseSource(tt.source)
			doc := DefaultDocument(source)
			if !slices.Equal(doc.EventFormat, tt.defaultFormat) {
				t.Fatalf("default event format = %v, want %v", doc.EventFormat, tt.defaultFormat)
			}
			if (len(doc.Dialogues) > 0) != tt.defaultHasDialogue {
				t.Fatalf("default dialogues = %d, want present=%t", len(doc.Dialogues), tt.defaultHasDialogue)
			}
			layouts := libass.ResolveDocumentLayouts(source.Concrete)
			if len(layouts) != 1 {
				t.Fatalf("libass layouts = %d, want 1", len(layouts))
			}
			if !slices.Equal(layouts[0].Columns, tt.layoutColumns) {
				t.Fatalf("libass columns = %v, want %v", layouts[0].Columns, tt.layoutColumns)
			}
			if layouts[0].Known != tt.layoutKnown {
				t.Fatalf("libass known = %t, want %t", layouts[0].Known, tt.layoutKnown)
			}
		})
	}
}
