package semantic

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"assx/internal/ass"
	"assx/internal/ass/renderer"
)

// CompareDocument retains absolute decoded-source spans. Record layouts and
// Style input are independently derived for each profile, then the ordinary
// evaluator observes each renderer's own Text field. Layout agreement never
// proves Style value interpretation or whole-document rendering equivalence.
func CompareDocument(tree ass.ConcreteDocument, profiles []renderer.Profile) []CompatibilityFinding {
	return CompareDocumentInMode(tree, profiles, ComparisonMode{})
}

type dialogueComparisonKey struct {
	left, right int
	text        string
	styleLeft   string
	styleRight  string
}

// CompareDocumentInMode is the mode-aware document comparison core.
func CompareDocumentInMode(tree ass.ConcreteDocument, profiles []renderer.Profile, mode ComparisonMode) []CompatibilityFinding {
	if len(profiles) == 0 {
		libass, _ := renderer.Standard(renderer.Libass)
		xy, _ := renderer.Standard(renderer.XYVSFilter)
		profiles = []renderer.Profile{libass, xy}
	}
	unique := make([]renderer.Profile, 0, len(profiles))
	for _, p := range profiles {
		if !slices.Contains(unique, p) {
			unique = append(unique, p)
		}
	}
	if len(unique) < 2 {
		return nil
	}
	preparations := mode.preparations()
	layouts := make([]map[ass.ConcreteSpan]renderer.RecordLayout, len(unique))
	stylesByProfile := make([]map[string]StyleState, len(unique))
	spans := make(map[ass.ConcreteSpan]bool, len(tree.Lines)*2)
	for i, p := range unique {
		rows := mode.layoutsFor(p, tree)
		layouts[i] = make(map[ass.ConcreteSpan]renderer.RecordLayout, len(rows))
		var fields []renderer.StyleField
		for _, row := range rows {
			layouts[i][row.Source] = row
			spans[row.Source] = true
			if row.Kind != "style" || !row.Known {
				continue
			}
			name := layoutValue(row, "name")
			for j, column := range row.Columns {
				if j >= len(row.Cells) || !row.Cells[j].Present {
					continue
				}
				fields = append(fields, renderer.StyleField{StyleName: name, Name: column, Value: strings.TrimSpace(row.Cells[j].Raw), Line: row.Line})
			}
		}
		stylesByProfile[i] = StyleStatesByName(fields)
	}

	var out []CompatibilityFinding
	order := make([]ass.ConcreteSpan, 0, len(spans))
	for span := range spans {
		order = append(order, span)
	}
	sort.Slice(order, func(i, j int) bool { return order[i].Start < order[j].Start })
	for _, span := range order {
		for i := range unique {
			for j := i + 1; j < len(unique); j++ {
				a, b := layouts[i][span], layouts[j][span]
				status := CompatibilityUnresolved
				if a.Known && b.Known {
					switch {
					case a.Kind == "dialogue" && !textCellsComparable(a, b):
						status = CompatibilityNotComparable
					case !slices.Equal(a.Columns, b.Columns) || !slices.Equal(a.Cells, b.Cells):
						status = CompatibilityDivergent
					default:
						status = CompatibilityEquivalent
					}
				}
				left, right := &Interpretation{Profile: unique[i], Present: a.Known}, &Interpretation{Profile: unique[j], Present: b.Known}
				// Lint emits no equivalent layout observation; skip its detail string too.
				if !mode.LintOnly || status != CompatibilityEquivalent {
					var detail detailBuilder
					fmt.Fprintf(&detail.Builder, "%s: ", unique[i].Kind())
					writeLayoutDescription(&detail, a)
					fmt.Fprintf(&detail.Builder, "; %s: ", unique[j].Kind())
					writeLayoutDescription(&detail, b)
					detail.WriteString(".")
					rendered := detail.finish()
					out = append(out, CompatibilityFinding{Source: span, Dimension: "document/" + a.Kind + "-layout", Status: status, Left: left, Right: right, Detail: rendered.rendered, Citations: []string{a.Citation, b.Citation}, detail: rendered})
				}
				out = append(out, compareStyleBorders(a, b, left, right)...)
			}
		}
	}

	// Operation findings depend on the dialogue text and Style, not on its
	// absolute position. Compare each unique pair once and shift the few
	// surviving findings to each occurrence. This keeps one global span map
	// and one observation map per occurrence out of the document pass.
	comparisonCache := make(map[dialogueComparisonKey][]CompatibilityFinding)
	for _, recordSpan := range order {
		base := layouts[0][recordSpan]
		if base.Kind != "dialogue" || !base.Known {
			continue
		}
		for i := range unique {
			for j := i + 1; j < len(unique); j++ {
				leftLayout, rightLayout := layouts[i][recordSpan], layouts[j][recordSpan]
				if !textCellsComparable(leftLayout, rightLayout) {
					continue
				}
				cell, ok := textCell(leftLayout)
				if !ok {
					continue
				}
				key := dialogueComparisonKey{
					left: i, right: j, text: cell.Raw,
					styleLeft: layoutValue(leftLayout, "style"), styleRight: layoutValue(rightLayout, "style"),
				}
				findings, cached := comparisonCache[key]
				if !cached {
					findings = compareDocumentDialogue(unique[i], unique[j], stylesByProfile[i], stylesByProfile[j], preparations, key, mode.LintOnly)
					comparisonCache[key] = findings
				}
				for _, finding := range findings {
					out = append(out, shiftFinding(finding, cell.Span.Start))
				}
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Source.Start < out[j].Source.Start })
	return out
}

func compareDocumentDialogue(left, right renderer.Profile, leftStyles, rightStyles map[string]StyleState, preparations *DialoguePreparations, key dialogueComparisonKey, lintOnly bool) []CompatibilityFinding {
	leftObservations := observePrepared(preparations.PrepareText(left, key.text), EvaluationOptions{Styles: leftStyles, DialogueStyle: key.styleLeft})
	rightObservations := observePrepared(preparations.PrepareText(right, key.text), EvaluationOptions{Styles: rightStyles, DialogueStyle: key.styleRight})
	spans := make(map[ass.ConcreteSpan]bool, len(leftObservations)+len(rightObservations))
	for span := range leftObservations {
		spans[span] = true
	}
	for span := range rightObservations {
		spans[span] = true
	}
	order := make([]ass.ConcreteSpan, 0, len(spans))
	for span := range spans {
		order = append(order, span)
	}
	sort.Slice(order, func(i, j int) bool {
		if order[i].Start == order[j].Start {
			return order[i].End < order[j].End
		}
		return order[i].Start < order[j].Start
	})
	var out []CompatibilityFinding
	for _, span := range order {
		out = append(out, compareInterpretations(span,
			observationAt(leftObservations, span, left),
			observationAt(rightObservations, span, right), lintOnly)...)
	}
	return out
}

func shiftFinding(finding CompatibilityFinding, offset int) CompatibilityFinding {
	finding.Source.Start += offset
	finding.Source.End += offset
	// A finding built without recorded spans keeps its Detail; re-rendering
	// it from an empty structured detail would blank the text.
	if len(finding.detail.spans) != 0 {
		finding.detail = finding.detail.shifted(offset)
		finding.Detail = finding.detail.String()
	}
	finding.Left = shiftInterpretation(finding.Left, offset)
	finding.Right = shiftInterpretation(finding.Right, offset)
	return finding
}

func shiftInterpretation(interpretation *Interpretation, offset int) *Interpretation {
	if interpretation == nil {
		return nil
	}
	shifted := *interpretation
	shifted.Resolution.Source.Start += offset
	shifted.Resolution.Source.End += offset
	shifted.Resolution.Args = slices.Clone(interpretation.Resolution.Args)
	for i := range shifted.Resolution.Args {
		shifted.Resolution.Args[i].Span.Start += offset
		shifted.Resolution.Args[i].Span.End += offset
	}
	shifted.Event = interpretation.Event
	shifted.Event.Tag.Start += offset
	shifted.Event.Tag.End += offset
	if interpretation.Owners == nil {
		shifted.Owners = nil
	} else {
		shifted.Owners = make(map[string]ass.ConcreteSpan, len(interpretation.Owners))
		for slot, owner := range interpretation.Owners {
			owner.Start += offset
			owner.End += offset
			shifted.Owners[slot] = owner
		}
	}
	return &shifted
}

// textCell returns the cell that this renderer reads as Text.
func textCell(row renderer.RecordLayout) (ass.ConcreteCell, bool) {
	index := slices.Index(row.Columns, "text")
	if index < 0 || index >= len(row.Cells) {
		return ass.ConcreteCell{}, false
	}
	return row.Cells[index], true
}

// textCellsComparable reports whether two layouts read the same Text bytes.
// Tag effects are comparable across renderers only on that shared text.
func textCellsComparable(a, b renderer.RecordLayout) bool {
	ac, aok := textCell(a)
	bc, bok := textCell(b)
	return aok && bok && ac.Present && bc.Present && ac.Span == bc.Span && ac.Raw == bc.Raw
}

func layoutValue(row renderer.RecordLayout, name string) string {
	index := slices.Index(row.Columns, name)
	if index < 0 || index >= len(row.Cells) || !row.Cells[index].Present {
		return ""
	}
	return strings.TrimSpace(row.Cells[index].Raw)
}

func writeLayoutDescription(detail *detailBuilder, row renderer.RecordLayout) {
	if !row.Known {
		detail.WriteString("unresolved record dialect or framing")
		return
	}
	for i, column := range row.Columns {
		if i > 0 {
			detail.WriteString(", ")
		}
		cell := row.Cells[i]
		detail.WriteString(column)
		detail.WriteString("=")
		fmt.Fprintf(&detail.Builder, "%q at ", cell.Raw)
		detail.span(cell.Span)
	}
}
