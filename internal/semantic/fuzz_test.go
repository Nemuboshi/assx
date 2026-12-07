package semantic

import (
	"fmt"
	"reflect"
	"testing"

	"assx/internal/ass"
	"assx/internal/ass/renderer"
)

func FuzzEvaluateResolved(f *testing.F) {
	for _, seed := range []string{
		"",
		"abc",
		`{\b1\b2}A`,
		`{\fs20\fs20\t(0,500,\fscx120)\rDefault}A`,
		`{\k20\k20}A`,
		`{\clip(0,0,10,10)\clip(1,2,3)}A`,
		`{\pos(1,2,3)\move(1,2,3,4,0,100)}A`,
		`{\t(`,
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, source string) {
		if len(source) > 1<<15 {
			t.Skip()
		}
		tree := ass.ParseConcreteDialogue(source)
		for _, kind := range []renderer.Kind{renderer.Libass, renderer.XYVSFilter, renderer.VSFilterMod} {
			profile, err := renderer.Standard(kind)
			if err != nil {
				t.Fatalf("standard profile %v: %v", kind, err)
			}
			evaluate := func() (Evaluation, []string) {
				var events []string
				evaluation := EvaluateResolved(tree, profile, EvaluationOptions{
					Observer: Observer{
						Tag: func(event TagEvent, state StateView) {
							events = append(events, fmt.Sprintf("tag:%s:%d:%d:%t:%t:%t:%d",
								event.Tag.Name, event.Tag.Start, event.Tag.End,
								event.Applied, event.Known, event.Ignored, event.Uncertainty))
						},
						Text: func(text string, start int, state StateView) {
							events = append(events, fmt.Sprintf("text:%d:%s", start, text))
						},
					},
				})
				return evaluation, events
			}
			first, firstEvents := evaluate()
			second, secondEvents := evaluate()
			if !reflect.DeepEqual(first, second) {
				t.Fatalf("evaluation is not deterministic for %v", kind)
			}
			if !reflect.DeepEqual(firstEvents, secondEvents) {
				t.Fatalf("observer order is not deterministic for %v", kind)
			}
			for _, effect := range first.NoEffects {
				if effect.Tag.Start < 0 || effect.Tag.End > len(source) || effect.Tag.Start > effect.Tag.End {
					t.Fatalf("out-of-range no-effect span: %#v", effect.Tag)
				}
			}
			for _, event := range firstEvents {
				if len(event) == 0 {
					t.Fatal("empty observer event")
				}
			}
		}
	})
}
