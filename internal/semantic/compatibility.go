package semantic

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"assx/internal/ass"
	"assx/internal/ass/renderer"
	"assx/internal/ass/spec"
)

// CompatibilityStatus applies only to the named dimension and source span.
// Even equivalent observations never promise pixel-identical rendering.
type CompatibilityStatus string

const (
	CompatibilityEquivalent    CompatibilityStatus = "equivalent"
	CompatibilityDivergent     CompatibilityStatus = "divergent"
	CompatibilityNotComparable CompatibilityStatus = "not-comparable"
	CompatibilityIgnored       CompatibilityStatus = "ignored-or-unsupported"
	CompatibilityUnresolved    CompatibilityStatus = "unresolved"
)

// Interpretation retains a detached observation from one independent run.
// Owners are original source spans, never profile-local operation indices.
type Interpretation struct {
	Profile     renderer.Profile
	Resolution  renderer.Result
	Event       TagEvent
	Owners      map[string]ass.ConcreteSpan
	ActiveStyle string
	Present     bool
}

// CompatibilityFinding keeps dimensions separate: one dispatch difference
// must not conceal a distinct application, ownership or evidence failure.
type CompatibilityFinding struct {
	Source      ass.ConcreteSpan
	Dimension   string
	Status      CompatibilityStatus
	Left, Right *Interpretation
	Detail      string
	Citations   []string
	detail      compatibilityDetail
}

type detailSpan struct {
	offset int
	width  int
	span   ass.ConcreteSpan
}

type compatibilityDetail struct {
	rendered string
	spans    []detailSpan
}

type detailBuilder struct {
	strings.Builder
	spans []detailSpan
}

func detailText(text string) compatibilityDetail {
	return compatibilityDetail{rendered: text}
}

func (b *detailBuilder) span(span ass.ConcreteSpan) {
	offset := b.Len()
	fmt.Fprintf(&b.Builder, "[%d,%d)", span.Start, span.End)
	b.spans = append(b.spans, detailSpan{offset: offset, width: b.Len() - offset, span: span})
}

func (b *detailBuilder) finish() compatibilityDetail {
	return compatibilityDetail{rendered: b.String(), spans: b.spans}
}

func (d compatibilityDetail) String() string {
	if len(d.spans) == 0 {
		return d.rendered
	}
	var out strings.Builder
	at := 0
	for _, span := range d.spans {
		out.WriteString(d.rendered[at:span.offset])
		fmt.Fprintf(&out, "[%d,%d)", span.span.Start, span.span.End)
		at = span.offset + span.width
	}
	out.WriteString(d.rendered[at:])
	return out.String()
}

func (d compatibilityDetail) shifted(offset int) compatibilityDetail {
	if len(d.spans) == 0 {
		return d
	}
	spans := slices.Clone(d.spans)
	for i := range spans {
		spans[i].span.Start += offset
		spans[i].span.End += offset
	}
	return compatibilityDetail{rendered: d.rendered, spans: spans}
}

// ComparisonMode controls one comparison pass.
// LintOnly keeps only findings that lint can emit: it drops equivalent
// observations before their detail strings exist.
// Preparations shares resolved operations across consumers of one request.
// Nil creates a per-call value, so each profile resolves one text once even
// when both the walk replay and the evaluation consume it.
// Layouts optionally supplies record layouts resolved once for the tree,
// keyed by exact profile.
type ComparisonMode struct {
	LintOnly     bool
	Preparations *DialoguePreparations
	Layouts      map[renderer.Profile][]renderer.RecordLayout
}

func (m ComparisonMode) preparations() *DialoguePreparations { return m.Preparations }

// layoutsFor returns the caller's layouts for this profile when supplied,
// so one request resolves record layouts once.
func (m ComparisonMode) layoutsFor(p renderer.Profile, tree ass.ConcreteDocument) []renderer.RecordLayout {
	if rows := m.Layouts[p]; rows != nil {
		return rows
	}
	return p.ResolveDocumentLayouts(tree)
}

// CompareDialogue compares every pair of requested profiles. No profiles
// selects the frozen traditional compatibility scope: libass + xy-VSFilter.
// Input options supply Style context; caller observers are not used.
func CompareDialogue(tree ass.ConcreteDialogue, profiles []renderer.Profile, options EvaluationOptions) []CompatibilityFinding {
	return CompareDialogueInMode(tree, profiles, options, ComparisonMode{})
}

// CompareDialogueInMode is the mode-aware dialogue comparison core.
func CompareDialogueInMode(tree ass.ConcreteDialogue, profiles []renderer.Profile, options EvaluationOptions, mode ComparisonMode) []CompatibilityFinding {
	if len(profiles) == 0 {
		libass, _ := renderer.Standard(renderer.Libass)
		xy, _ := renderer.Standard(renderer.XYVSFilter)
		profiles = []renderer.Profile{libass, xy}
	}
	// Duplicate targets cannot produce useful self-comparisons.
	unique := make([]renderer.Profile, 0, len(profiles))
	for _, p := range profiles {
		if !slices.Contains(unique, p) {
			unique = append(unique, p)
		}
	}
	if len(unique) < 2 || !tree.HasCandidates() {
		return nil
	}
	preparations := mode.preparations()
	runs := make([]map[ass.ConcreteSpan]*Interpretation, len(unique))
	spans := make(map[ass.ConcreteSpan]bool)
	for i, p := range unique {
		runs[i] = observePrepared(preparations.Prepare(p, tree), options)
		for span := range runs[i] {
			spans[span] = true
		}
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
		for i := range unique {
			for j := i + 1; j < len(unique); j++ {
				left, right := observationAt(runs[i], span, unique[i]), observationAt(runs[j], span, unique[j])
				out = append(out, compareInterpretations(span, left, right, mode.LintOnly)...)
			}
		}
	}
	return out
}

func observationAt(run map[ass.ConcreteSpan]*Interpretation, span ass.ConcreteSpan, profile renderer.Profile) *Interpretation {
	if observation := run[span]; observation != nil {
		return observation
	}
	return &Interpretation{Profile: profile}
}

// observePrepared replays one prepared resolution: the walk view fills each
// source span, then the evaluator decorates the same observations. Consumers
// that rewrite argument spans (the document pass) clone first.
func observePrepared(prepared *PreparedDialogue, options EvaluationOptions) map[ass.ConcreteSpan]*Interpretation {
	profile := prepared.Profile()
	count := prepared.OperationCount()
	out := make(map[ass.ConcreteSpan]*Interpretation, count)
	prepared.EachOperation(func(r renderer.Result, _ bool) bool {
		out[r.Source] = &Interpretation{Profile: profile, Resolution: r, Present: true}
		return true
	})
	indexSpans := make([]ass.ConcreteSpan, 0, count)
	options.Observer = Observer{Tag: func(event TagEvent, state StateView) {
		span := ass.ConcreteSpan{Start: event.Tag.Start, End: event.Tag.End}
		observation := out[span]
		indexSpans = append(indexSpans, span)
		event.Slots = slices.Clone(event.Slots)
		observation.Event = event
		observation.ActiveStyle = state.ActiveStyle()
		var owners map[string]ass.ConcreteSpan
		for _, slot := range event.Slots {
			if owner := state.Source(slot); owner >= 0 && owner < len(indexSpans) {
				if owners == nil {
					owners = make(map[string]ass.ConcreteSpan, len(event.Slots))
				}
				owners[slot] = indexSpans[owner]
			}
		}
		observation.Owners = owners
		out[span] = observation
	}}
	evaluatePrepared(prepared, options)
	return out
}

func compareInterpretations(span ass.ConcreteSpan, a, b *Interpretation, lintOnly bool) []CompatibilityFinding {
	var out []CompatibilityFinding
	// Lint emits no equivalent observation; skip its detail string too.
	drops := func(status CompatibilityStatus) bool { return lintOnly && status == CompatibilityEquivalent }
	add := func(dimension string, status CompatibilityStatus, detail compatibilityDetail, citations ...string) {
		if out == nil {
			out = make([]CompatibilityFinding, 0, 4)
		}
		sources := slices.Clone(citations)
		sources = slices.DeleteFunc(sources, func(s string) bool { return s == "" })
		slices.Sort(sources)
		sources = slices.Compact(sources)
		out = append(out, CompatibilityFinding{Source: span, Dimension: dimension, Status: status, Left: a, Right: b, Detail: detail.rendered, Citations: sources, detail: detail})
	}
	if !a.Present || !b.Present {
		add("dispatch", CompatibilityUnresolved, detailText("This source span is visited by only one independently interpreted operation stream."))
		return out
	}
	ar, br := a.Resolution, b.Resolution
	dispatch := CompatibilityEquivalent
	switch {
	case !ar.Closed || !br.Closed || a.Event.Tag.RepeatedSlashes != 0 || b.Event.Tag.RepeatedSlashes != 0:
		dispatch = CompatibilityUnresolved
	case ar.Name != br.Name || ar.Status != br.Status:
		dispatch = CompatibilityDivergent
	case ar.Status != renderer.Matched:
		dispatch = CompatibilityIgnored
	}
	if !drops(dispatch) {
		dispatchSources := []string{dispatchCitation(a.Profile), dispatchCitation(b.Profile)}
		add("dispatch", dispatch, detailText(fmt.Sprintf("%s selects %s; %s selects %s.", a.Profile.Kind(), dispatchDescription(ar), b.Profile.Kind(), dispatchDescription(br))), dispatchSources...)
	}
	if dispatch == CompatibilityUnresolved || dispatch == CompatibilityIgnored {
		return out
	}
	// Inferred shapes and unmodeled parameter scans cannot establish common
	// consumption. Bare suffix differences follow verified dispatch directly.
	args := CompatibilityEquivalent
	if ar.Signature == renderer.SignatureUnknown || br.Signature == renderer.SignatureUnknown || ar.Signature == renderer.SignatureInferred || br.Signature == renderer.SignatureInferred {
		args = CompatibilityUnresolved
	}
	if !slices.Equal(ar.Args, br.Args) && (ar.Form == renderer.Bare && br.Form == renderer.Bare || verifiedSignature(ar.Signature) && verifiedSignature(br.Signature)) {
		args = CompatibilityDivergent
	}
	if !drops(args) {
		var detail detailBuilder
		fmt.Fprintf(&detail.Builder, "%s resolves ", a.Profile.Kind())
		writeArgumentDescription(&detail, ar)
		fmt.Fprintf(&detail.Builder, "; %s resolves ", b.Profile.Kind())
		writeArgumentDescription(&detail, br)
		detail.WriteString(".")
		add("arguments", args, detail.finish(), ar.Citation, br.Citation)
	}
	signature := CompatibilityUnresolved
	if verifiedSignature(ar.Signature) && verifiedSignature(br.Signature) {
		signature = CompatibilityEquivalent
		if ar.Signature != br.Signature {
			signature = CompatibilityDivergent
		} else if ar.Signature == renderer.SignatureRejected {
			signature = CompatibilityIgnored
		}
	}
	if !drops(signature) {
		add("signature", signature, detailText(fmt.Sprintf("%s: %s; %s: %s.", a.Profile.Kind(), signatureDescription(ar.Signature), b.Profile.Kind(), signatureDescription(br.Signature))), ar.Citation, br.Citation)
	}
	ae, be := a.Event, b.Event
	// Application and ownership are observations, not broader proof. Require
	// source-verified accepted/rejected forms and certain evaluator transitions.
	certain := verifiedSignature(ar.Signature) && verifiedSignature(br.Signature) && transitionCertain(ae) && transitionCertain(be) && firstWinsEvidence(a) && firstWinsEvidence(b)
	application := CompatibilityUnresolved
	if certain {
		application = CompatibilityEquivalent
		if ae.Applied != be.Applied || ae.Ignored != be.Ignored {
			application = CompatibilityDivergent
		}
	}
	if !drops(application) {
		add("application", application, detailText(fmt.Sprintf("%s: applied=%t, ignored=%t; %s: applied=%t, ignored=%t.", a.Profile.Kind(), ae.Applied, ae.Ignored, b.Profile.Kind(), be.Applied, be.Ignored)), ar.Citation, br.Citation)
	}
	if ae.Policy == spec.FirstWins || be.Policy == spec.FirstWins {
		ownership := CompatibilityUnresolved
		if certain {
			ownership = CompatibilityEquivalent
			if !sameOwners(a.Owners, b.Owners) {
				ownership = CompatibilityDivergent
			}
		}
		if !drops(ownership) {
			var detail detailBuilder
			fmt.Fprintf(&detail.Builder, "%s owners: ", a.Profile.Kind())
			writeOwnersDescription(&detail, a.Owners)
			fmt.Fprintf(&detail.Builder, "; %s owners: ", b.Profile.Kind())
			writeOwnersDescription(&detail, b.Owners)
			detail.WriteString(".")
			add("ownership", ownership, detail.finish(), ar.Citation, br.Citation)
		}
	}
	if ar.Name == br.Name && ar.Status == renderer.Matched && br.Status == renderer.Matched {
		as, bs := candidateScenarios(a), candidateScenarios(b)
		scenarios := append(slices.Clone(as), bs...)
		slices.Sort(scenarios)
		for _, scenario := range slices.Compact(scenarios) {
			av, bv := scenarioEvidence(a, scenario, as), scenarioEvidence(b, scenario, bs)
			status := compareScenarioOutcomes(ar.Name, scenario, a, b, av, bv)
			if scenario == "coord-round" && !slices.Equal(ar.Args, br.Args) {
				status = CompatibilityUnresolved
			}
			if drops(status) {
				continue
			}
			add("behavior/"+scenario, status, detailText(fmt.Sprintf("%s: %s; %s: %s.", a.Profile.Kind(), behaviorDescription(av), b.Profile.Kind(), behaviorDescription(bv))), av.Citation, bv.Citation)
		}
	}
	// Identical tracked slots are insufficient evidence for pixel identity:
	// the engine is partial and shared canonical values are deliberately
	// conservative across profiles. Under the certain gate, equal known slot
	// transitions and an equal active Style still compare two independent
	// observations, so report equivalence of those observations.
	stateStatus := CompatibilityUnresolved
	if certain {
		switch {
		case knownStateDifference(ae, be):
			stateStatus = CompatibilityDivergent
		case !ae.Applied && !be.Applied:
			// Both actions leave the tracked state untouched, so this span
			// introduces no state difference even when the value is unknown.
			stateStatus = CompatibilityEquivalent
		case sameTrackedState(ae, be, a.ActiveStyle, b.ActiveStyle):
			stateStatus = CompatibilityEquivalent
		}
	}
	if !drops(stateStatus) {
		add("state", stateStatus, detailText(fmt.Sprintf("%s: %s, active Style %q; %s: %s, active Style %q. Tracked state alone cannot prove rendering compatibility.", a.Profile.Kind(), stateDescription(ae), a.ActiveStyle, b.Profile.Kind(), stateDescription(be), b.ActiveStyle)))
	}
	return out
}

func firstWinsEvidence(o *Interpretation) bool {
	if o.Resolution.Signature == renderer.SignatureRejected || o.Event.Policy != spec.FirstWins {
		return true
	}
	return o.Profile.Behavior(o.Resolution.Name, "repeat").Verified
}

func knownStateDifference(a, b TagEvent) bool {
	for i, slot := range a.Slots {
		j := slices.Index(b.Slots, slot)
		if i < len(a.After) && j >= 0 && j < len(b.After) && a.After[i].Known && b.After[j].Known && a.After[i] != b.After[j] {
			return true
		}
	}
	return false
}

// sameTrackedState proves observation equality only from known values.
// An unknown slot, a slot list that does not align, or a different active
// Style keeps the comparison unresolved.
func sameTrackedState(a, b TagEvent, aStyle, bStyle string) bool {
	if aStyle != bStyle || len(a.Slots) != len(b.Slots) {
		return false
	}
	for i, slot := range a.Slots {
		j := slices.Index(b.Slots, slot)
		if j < 0 || i >= len(a.After) || j >= len(b.After) {
			return false
		}
		if !a.After[i].Known || !b.After[j].Known || a.After[i] != b.After[j] {
			return false
		}
	}
	return true
}

func verifiedSignature(s renderer.SignatureStatus) bool {
	return s == renderer.SignatureVerified || s == renderer.SignatureRejected
}

// definiteDelegatedTransition reports whether the parent tag itself applies a
// source-proven, deterministic delegation. \t consumes its measured argument
// window and recursively applies its body before returning; the parent writes
// no tracked slot, so its own transition is not time-dependent. The children
// keep their per-span uncertainty, which the comparison reports separately.
// libass:libass/ass_parse.c:670-727 xy:src/subtitles/RTS.cpp:2670-2702
// vsm:src/subtitles/RTS.cpp:3613-3644 pin the same parent contract.
func definiteDelegatedTransition(e TagEvent) bool {
	return e.Policy == spec.Transition && e.Applied && !e.Ignored && !e.Barrier &&
		len(e.Slots) == 0 && e.Uncertainty == UncertaintyTimeDependent
}

func transitionCertain(e TagEvent) bool {
	// A fix fence does not make a source-verified rejection uncertain.
	if e.Ignored && e.Signature == renderer.SignatureRejected {
		return true
	}
	if definiteDelegatedTransition(e) {
		return true
	}
	return !e.Barrier && e.Uncertainty == UncertaintyNone
}
func sameOwners(a, b map[string]ass.ConcreteSpan) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if other, ok := b[k]; !ok || v != other {
			return false
		}
	}
	return true
}
func writeOwnersDescription(detail *detailBuilder, owners map[string]ass.ConcreteSpan) {
	keys := make([]string, 0, len(owners))
	for key := range owners {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	if len(keys) == 0 {
		detail.WriteString("none proven")
		return
	}
	for i, key := range keys {
		if i > 0 {
			detail.WriteString(", ")
		}
		detail.WriteString(key)
		detail.WriteString("=")
		detail.span(owners[key])
	}
}
func dispatchDescription(r renderer.Result) string {
	statuses := [...]string{"unknown name", "matched", "build-conditional", "disabled", "ignored"}
	name := r.Name
	if name == "" {
		name = r.Head
	}
	detail := fmt.Sprintf("\\%s (%s)", name, statuses[r.Status])
	if r.Fallback != "" {
		detail += ", build-off fallback \\" + r.Fallback
	}
	if r.Shadowed != "" {
		detail += ", shadows \\" + r.Shadowed
	}
	return detail
}
func writeArgumentDescription(detail *detailBuilder, r renderer.Result) {
	fmt.Fprintf(&detail.Builder, "%d argument(s): ", len(r.Args))
	for i, arg := range r.Args {
		if i > 0 {
			detail.WriteString(", ")
		}
		fmt.Fprintf(&detail.Builder, "%q at ", arg.Raw)
		detail.span(arg.Span)
	}
}
func signatureDescription(s renderer.SignatureStatus) string {
	return [...]string{"unresolved argument shape", "verified acceptance", "inferred acceptance (unresolved)", "verified rejection"}[s]
}
func behaviorDescription(e renderer.BehaviorEvidence) string {
	if !e.Verified {
		return "unresolved (no verified scenario outcome)"
	}
	return e.Outcome
}
func stateDescription(e TagEvent) string {
	parts := make([]string, 0, len(e.Slots))
	for i, slot := range e.Slots {
		if i >= len(e.After) {
			break
		}
		value := e.After[i]
		if value.Known {
			parts = append(parts, slot+"="+value.Value)
		} else {
			parts = append(parts, slot+"=unresolved")
		}
	}
	if len(parts) == 0 {
		return "no modeled slot transition"
	}
	return strings.Join(parts, ", ")
}
func dispatchCitation(p renderer.Profile) string {
	switch p.Kind() {
	case renderer.Libass:
		return "libass:libass/ass_parse.c:68-78,355-916"
	case renderer.XYVSFilter:
		return "xy-VSFilter:src/subtitles/RTS.cpp:1716-1769,2155-2163"
	default:
		return "VSFilterMod:src/subtitles/RTS.cpp:2524-2669"
	}
}
