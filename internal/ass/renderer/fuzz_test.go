package renderer

import (
	"reflect"
	"testing"

	"assx/internal/ass"
)

func FuzzProfileResolve(f *testing.F) {
	for _, seed := range []string{
		"",
		"abc",
		`{\b1\b2}A`,
		`{\fsvp6\fsvp20}A`,
		`{\pos(1,2,3)\t(0,100,\clip(1,2,3))}A`,
		`{\blend(add)\be1}A`,
		`{\a4\a8\an7}A`,
		`{\t(`,
		`{\\\\fs20\unknown(x,(y,z))}A`,
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, source string) {
		if len(source) > 1<<15 {
			t.Skip()
		}
		tree := ass.ParseConcreteDialogue(source)
		for _, kind := range []Kind{Libass, XYVSFilter, VSFilterMod} {
			profile, err := Standard(kind)
			if err != nil {
				t.Fatalf("standard profile %v: %v", kind, err)
			}
			ass.WalkConcreteExpressions(tree, func(expression ass.ConcreteExpression, nested bool) bool {
				result := profile.Resolve(expression, source)
				if result.Source.Start < 0 || result.Source.End > len(source) || result.Source.Start > result.Source.End {
					t.Fatalf("out-of-range result span: %#v", result.Source)
				}
				if result.Source != expression.Span {
					t.Fatalf("result span %#v does not match expression span %#v", result.Source, expression.Span)
				}
				if result.Raw != source[result.Source.Start:result.Source.End] {
					t.Fatalf("raw text does not match its span: %q", result.Raw)
				}
				if result.Renderer != kind {
					t.Fatalf("renderer = %v, want %v", result.Renderer, kind)
				}
				again := profile.Resolve(expression, source)
				if !reflect.DeepEqual(result, again) {
					t.Fatalf("resolve is not deterministic for %v: %#v vs %#v", kind, result, again)
				}
				return true
			})
		}
	})
}
