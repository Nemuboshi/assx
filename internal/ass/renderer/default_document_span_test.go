package renderer

import "testing"

func TestParseStyleFieldsOrdersWhitespaceOnlyValueSpans(t *testing.T) {
	const content = "Style: Default,Arial,   "
	const offset = 100
	fields := parseStyleFields(content, offset, 1, []string{"name", "fontname", "fontsize"})
	if len(fields) != 3 {
		t.Fatalf("fields = %d, want 3", len(fields))
	}
	last := fields[2]
	if last.Value != "" {
		t.Fatalf("whitespace-only value = %q, want empty", last.Value)
	}
	if last.ValueStart != last.ValueEnd {
		t.Fatalf("whitespace-only span = %d..%d, want zero width", last.ValueStart, last.ValueEnd)
	}
	for _, field := range fields {
		if field.ValueStart > field.ValueEnd {
			t.Fatalf("reversed field span: %#v", field)
		}
		if field.ValueStart < offset || field.ValueEnd > offset+len(content) {
			t.Fatalf("out-of-range field span: %#v", field)
		}
	}
}
