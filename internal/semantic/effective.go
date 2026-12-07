package semantic

import (
	"slices"

	"assx/internal/ass"
	"assx/internal/ass/renderer"
	"assx/internal/ass/spec"
)

type NoEffectReason uint8

const (
	SameValue NoEffectReason = iota
	FirstWinsIgnored
	OverwrittenBeforeUse
	ResetBeforeUse
	TransitionNoEffect
)

type NoEffect struct {
	Tag          renderer.Tag
	Reason       NoEffectReason
	OwnerIndex   int
	ProofRevoked bool // An unmodeled operation invalidated the SafeFix proof.
}

// SemanticUncertainty records why a tag cannot be modeled exactly.
// A nonzero value does not by itself imply a dialogue-wide SafeFix barrier:
// time-dependent transforms are represented separately from proof failures.
type SemanticUncertainty uint8

const (
	UncertaintyNone SemanticUncertainty = iota
	UncertaintyMalformed
	UncertaintyUnsupported
	UncertaintyUnresolved
	UncertaintyRendererDependent
	UncertaintyTimeDependent
)

// TagEvent describes the state transition performed by one source tag.
// Before and After correspond to Slots, in the same order. Observers must not
// retain the slices or mutate the state view.
type TagEvent struct {
	Tag         renderer.Tag
	Index       int
	Policy      spec.Behavior
	Slots       []string
	Before      [4]StateValue
	After       [4]StateValue
	Applied     bool
	Known       bool
	Barrier     bool
	Uncertainty SemanticUncertainty
	// Resolution metadata is separate from value certainty and proof status.
	Renderer  renderer.Kind
	Match     renderer.MatchStatus
	Signature renderer.SignatureStatus
	Shadowed  string
	Citation  string
	Ignored   bool
}

// StateView is valid only during an observer callback. It exposes the same
// authoritative state and source provenance to lint and future formatters.
type StateView struct {
	store         *slotStore
	styles        map[string]StyleState
	activeStyle   string
	originalStyle string
	baseValid     bool
}

func (v StateView) Value(slot string) StateValue {
	if value, exists := v.store.get(slot); exists {
		return value
	}
	if !v.baseValid {
		return UnknownValue()
	}
	switch slot {
	case "drawing_scale", "karaoke_cursor":
		return KnownValue("0")
	default:
		return v.styles[v.activeStyle].Values[slot]
	}
}
func (v StateView) Source(slot string) int {
	if v.store.hasOwner(slot) {
		if source := v.store.owner(slot); source.proven {
			return source.index
		}
	}
	return -1
}
func (v StateView) ActiveStyle() string   { return v.activeStyle }
func (v StateView) OriginalStyle() string { return v.originalStyle }
func (v StateView) Style() StyleState     { return v.styles[v.activeStyle] }
func (v StateView) Original() StyleState  { return v.styles[v.originalStyle] }

// Observer receives each tag after its transition and each source text
// boundary after the preceding tags. No snapshots are allocated for text
// unless the consumer explicitly needs to retain a value.
type Observer struct {
	Tag  func(TagEvent, StateView)
	Text func(text string, start int, state StateView)
}

type EvaluationOptions struct {
	Styles        map[string]StyleState
	DialogueStyle string
	Observer      Observer
	// SkipNoEffectProofs avoids provenance/liveness bookkeeping when only
	// effective text state is needed (for example, font coverage analysis).
	SkipNoEffectProofs bool
}

type Evaluation struct {
	NoEffects []NoEffect
}

type owner struct {
	index  int
	start  int
	proven bool
}

type noEffectCandidate struct {
	tag        renderer.Tag
	reason     NoEffectReason
	ownerIndex int
	always     bool
}

// evaluator is the sole owner of style resolution, precedence, effective
// values, and source-tag provenance. Lint consumers never replay assignments.
type evaluator struct {
	options           EvaluationOptions
	profile           renderer.Profile
	position          int
	collisionDisabled bool
	proofsDisabled    bool
	tagIndex          int
	store             slotStore
	allTags           []renderer.Tag
	live              map[int]bool
	candidates        map[int]noEffectCandidate
	originalStyle     string
	activeStyle       string
	baseValid         bool
	operations        map[int]resolvedOperation
	children          map[int][]int
}

// EvaluateResolved evaluates the lossless CST under one pinned renderer.
func EvaluateResolved(tree ass.ConcreteDialogue, profile renderer.Profile, options EvaluationOptions) Evaluation {
	if options.Observer.Text == nil && !tree.HasCandidates() {
		return Evaluation{}
	}
	operations, _ := resolveOperations(tree, profile, false)
	return evaluateProgram(buildProgram(tree), profile, operations, options)
}

// evaluationState is one renderer's state over the shared neutral program.
type evaluationState struct {
	profile    renderer.Profile
	operations map[int]resolvedOperation
	options    EvaluationOptions
	evaluator  *evaluator
}

// evaluateProgram folds the neutral program with one state.
func evaluateProgram(built *program, profile renderer.Profile, operations map[int]resolvedOperation, options EvaluationOptions) Evaluation {
	return evaluateProgramSet(built, []evaluationState{{profile: profile, operations: operations, options: options}})[0]
}

// evaluateProgramSet folds the neutral program once with one state per
// selected renderer. The token sequence, text boundaries, and scope stack are
// shared; each state keeps its own store, owners, and candidates.
func evaluateProgramSet(built *program, states []evaluationState) []Evaluation {
	for i := range states {
		options := states[i].options
		if states[i].profile.ModStyleTransform() {
			options.Styles = modStyleStates(options.Styles)
		}
		states[i].options = options
		name := DialogueStyleLookupName(options.DialogueStyle)
		m := &evaluator{
			options: options, profile: states[i].profile,
			live: make(map[int]bool), candidates: make(map[int]noEffectCandidate),
			originalStyle: name, activeStyle: name, baseValid: true,
			operations: states[i].operations, children: built.children,
		}
		m.store.init()
		if options.SkipNoEffectProofs {
			m.proofsDisabled = true
		}
		states[i].evaluator = m
	}
	for _, token := range built.tokens {
		for i := range states {
			m := states[i].evaluator
			if token.hasTag {
				event := m.consumeTag(m.operations[token.tag.Start].tag)
				if m.options.Observer.Tag != nil {
					m.options.Observer.Tag(event, m.view())
				}
				continue
			}
			m.consumeText(token.text)
			if m.options.Observer.Text != nil {
				m.options.Observer.Text(token.text, token.start, m.view())
			}
		}
	}
	out := make([]Evaluation, len(states))
	for i := range states {
		out[i] = states[i].evaluator.result()
	}
	return out
}

func (m *evaluator) result() Evaluation {
	out := make([]NoEffect, 0, len(m.candidates))
	for index := range m.allTags {
		candidate, ok := m.candidates[index]
		if !ok || (!candidate.always && m.live[index]) {
			continue
		}
		out = append(out, NoEffect{
			Tag: candidate.tag, Reason: candidate.reason, OwnerIndex: candidate.ownerIndex,
			ProofRevoked: m.proofsDisabled,
		})
	}
	return Evaluation{NoEffects: out}
}

func (m *evaluator) view() StateView {
	return StateView{
		store: &m.store, styles: m.options.Styles,
		activeStyle: m.activeStyle, originalStyle: m.originalStyle,
		baseValid: m.baseValid,
	}
}

func (m *evaluator) consumeText(text string) {
	if text != "" {
		m.markActiveLive()
		m.position++
	}
}

// tagTransition is the state effect one consumeTag branch has outside the
// fold: liveness, invalidation scope, latch uncertainty, and the SafeFix
// barrier. Each branch declares its effect set here, so a new branch cannot
// silently skip proof revocation or invalidation.
type tagTransition struct {
	live       bool
	invalidate invalidateScope
	slots      []string
	tagSpec    spec.TagSpec
	uncertain  []string
	barrier    SemanticUncertainty
}

type invalidateScope uint8

const (
	invalidateNothing invalidateScope = iota
	invalidateSlots
	invalidateEverything
	invalidateMalformedSlots
)

// applyTransition applies t in the order the branches have always used: owners
// are marked live before poisoning, because a poisoned owner no longer counts
// as used by source text. The barrier applies here, not at the end of the
// fold: the fold's candidate proofs read proofsDisabled.
func (m *evaluator) applyTransition(event TagEvent, t tagTransition) TagEvent {
	if t.live {
		m.markActiveLive()
	}
	switch t.invalidate {
	case invalidateSlots:
		m.invalidate(t.slots)
	case invalidateEverything:
		m.invalidateAll()
	case invalidateMalformedSlots:
		m.invalidateMalformedTag(t.tagSpec, event.Index)
	case invalidateNothing:
	}
	for _, slot := range t.uncertain {
		m.store.markUncertain(slot)
	}
	if t.barrier != UncertaintyNone {
		m.blockProofs(&event, t.barrier)
	}
	return event
}

func (m *evaluator) markActiveLive() {
	if m.options.SkipNoEffectProofs {
		return
	}
	m.store.eachOwner(func(_ string, witness owner) {
		if witness.index >= 0 {
			m.live[witness.index] = true
		}
	})
}

func (m *evaluator) consumeTag(tag renderer.Tag) TagEvent {
	index := m.tagIndex
	m.tagIndex++
	if !m.options.SkipNoEffectProofs {
		m.allTags = append(m.allTags, tag)
	}
	event := TagEvent{Tag: tag, Index: index}

	if tag.RepeatedSlashes > 0 {
		return m.applyTransition(event, tagTransition{
			live: true, invalidate: invalidateEverything, barrier: UncertaintyUnresolved,
		})
	}

	tagSpec, known := m.policyFor(tag)
	op := m.operationFor(tag)
	event.Renderer = m.profile.Kind()
	event.Match, event.Signature, event.Shadowed = op.match, op.signature, op.shadowed
	event.Citation = op.citation
	// Handle unclosed syntax before the unknown-name fast path to revoke prior proofs.
	if op.unclosed {
		t := tagTransition{live: true, invalidate: invalidateEverything, barrier: UncertaintyMalformed}
		if tag.Name == "clip" || tag.Name == "iclip" {
			t.invalidate = invalidateMalformedSlots
			t.tagSpec = spec.TagSpec{Semantic: spec.SemanticClip}
		}
		return m.applyTransition(event, t)
	}
	switch op.match {
	case renderer.UnknownName, renderer.Ignored, renderer.Disabled:
		event.Ignored = true
		reason := UncertaintyUnsupported
		if op.match == renderer.Disabled {
			reason = UncertaintyRendererDependent
		}
		return m.applyTransition(event, tagTransition{
			live: true, invalidate: invalidateEverything, barrier: reason,
		})
	case renderer.Matched:
	}
	if op.signature == renderer.SignatureRejected {
		// Rejection cannot own a latch, but malformed source remains a fix fence.
		event.Ignored = true
		return m.applyTransition(event, tagTransition{barrier: UncertaintyMalformed})
	}
	if (tag.Name == "fade" || tag.Name == "fad") && len(tag.Args) == 0 {
		// Zero arguments keep the previous fade in all three renderers.
		event.Policy = tagSpec.Behavior
		event.Slots = tagSpec.Slots
		m.fillValues(&event.Before, tagSpec.Slots)
		m.fillValues(&event.After, tagSpec.Slots)
		event.Known = true
		return event
	}
	if !known || tagSpec.VSFilterModOnly && len(tagSpec.Slots) == 0 {
		t := tagTransition{live: true, invalidate: invalidateEverything, barrier: UncertaintyUnsupported}
		if tag.Name == "mover" || tag.Name == "moves3" || tag.Name == "moves4" {
			// These extensions can claim the same EF_MOVE latch as pos/move.
			t.uncertain = []string{"position"}
		}
		return m.applyTransition(event, t)
	}
	if tagSpec.Counts != nil && !slices.Contains(tagSpec.Counts, len(tag.Args)) &&
		op.signature != renderer.SignatureVerified {
		if tagSpec.Behavior == spec.FirstWins {
			// A definite owner wins regardless of whether a later form is
			// supported in this build. Preserve both value and provenance.
			owned := true
			for _, slot := range tagSpec.Slots {
				if m.store.latch(slot) == noLatch {
					owned = false
					break
				}
			}
			if owned && len(tagSpec.Slots) != 0 {
				event.Ignored = true
				event.Uncertainty = UncertaintyUnresolved
				return event
			}
		}
		t := tagTransition{invalidate: invalidateMalformedSlots, tagSpec: tagSpec, barrier: UncertaintyMalformed}
		if op.signature == renderer.SignatureUnknown && tagSpec.Semantic != spec.SemanticClip {
			t.barrier = UncertaintyUnresolved
			if tagSpec.Behavior == spec.FirstWins {
				t.uncertain = tagSpec.Slots
			}
		}
		return m.applyTransition(event, t)
	}
	if tag.Name == "pos" && len(tag.Args) == 3 && m.profile.PositionDepth("pos") {
		return m.applyModPositionDepth(tag, index, event)
	}
	if tagSpec.VSFilterModOnly && op.signature != renderer.SignatureVerified {
		return m.applyTransition(event, tagTransition{
			live: true, invalidate: invalidateSlots, slots: tagSpec.Slots,
			barrier: UncertaintyUnresolved,
		})
	}
	modEffectChild := tag.InTransition && m.profile.EffectInTransform() && op.signature == renderer.SignatureVerified &&
		(tag.Name == "pos" || tag.Name == "move" || tag.Name == "org" || tag.Name == "fad" || tag.Name == "fade")
	if modEffectChild {
		// Mod reaches effect handlers inside transforms without animation.
		// The parent timing model remains conservative.
		event = m.applyTransition(event, tagTransition{barrier: UncertaintyTimeDependent})
	}
	if tag.InTransition && !modEffectChild {
		return m.applyTransition(event, m.handleTransformChild(tag, tagSpec))
	}

	event.Policy = tagSpec.Behavior
	switch tagSpec.Semantic {
	case spec.SemanticStyleReset:
		event.Applied = true
		if !m.resetStyle(tag) {
			event = m.applyTransition(event, tagTransition{barrier: UncertaintyUnresolved})
		}
		return event
	case spec.SemanticTransform:
		noEffect, transition := m.consumeTransform(tag, index)
		event.Applied = true
		if !noEffect {
			// A time-dependent transform never revokes SafeFix proofs.
			event.Uncertainty = UncertaintyTimeDependent
		}
		return m.applyTransition(event, transition)
	case spec.SemanticKaraoke:
		reason := m.accumulate(tag)
		event.Applied = true
		if reason != UncertaintyNone {
			event = m.applyTransition(event, tagTransition{barrier: reason})
		}
		return event
	case spec.SemanticGeneric, spec.SemanticClip, spec.SemanticDrawingMode, spec.SemanticFontSize:
	}

	slots, behavior := resolveAssignmentPolicy(tag, tagSpec)
	event.Policy = behavior
	event.Slots = slots
	m.fillValues(&event.Before, slots)

	if handled, transition := m.handleRelativeFontSize(tag, tagSpec, slots); handled {
		event = m.applyTransition(event, transition)
		m.fillValues(&event.After, slots)
		return event
	}

	values, valuesKnown := m.assignmentValues(tag, tagSpec, slots)
	event.Known = valuesKnown
	if !valuesKnown {
		// Renderer-dependent or malformed assignments cannot justify
		// removing previously tracked tags, even before this boundary.
		event = m.applyTransition(event, tagTransition{barrier: assignmentUncertainty(tag, tagSpec)})
	}
	if behavior == spec.Assign && valuesKnown && m.sameSlotValues(slots, values) {
		if !m.proofsDisabled {
			m.markCandidate(index, tag, SameValue, -1, true)
		}
		m.fillValues(&event.After, slots)
		return event
	}

	var assignedSlots, assignedValues []string
	for slotIndex, slot := range slots {
		if behavior == spec.FirstWins {
			if m.store.uncertainLatch(slot) {
				// A prior unresolved command might have claimed this
				// first-wins slot. Later valid commands cannot restore a
				// definite value or a proved owner.
				m.store.set(slot, UnknownValue())
				m.store.setOwner(slot, owner{index: -1, start: m.position})
				continue
			}
			if first := m.store.latch(slot); first != noLatch {
				if !m.proofsDisabled && !m.store.uncertainLatch(slot) {
					m.markCandidate(index, tag, FirstWinsIgnored, first, false)
				}
				continue
			}
			m.store.setLatch(slot, index)
			if !valuesKnown {
				m.store.markUncertain(slot)
			}
		}
		if m.store.hasOwner(slot) {
			previous := m.store.owner(slot)
			if previous.index >= 0 && previous.start == m.position && previous.proven && !m.proofsDisabled {
				m.markCandidate(previous.index, m.tagAt(previous.index), OverwrittenBeforeUse, index, false)
			}
		}
		m.store.setOwner(slot, owner{index: index, start: m.position, proven: valuesKnown})
		assignedSlots = append(assignedSlots, slot)
		if slot == "position" || slot == "origin" {
			m.collisionDisabled = true
		}
		if valuesKnown {
			assignedValues = append(assignedValues, values[slotIndex])
		}
	}
	m.store.setAssigned(assignedSlots, assignedValues, valuesKnown)
	event.Applied = len(assignedSlots) > 0
	m.fillValues(&event.After, slots)
	return event
}

func (m *evaluator) value(slot string) StateValue {
	return m.view().Value(slot)
}

func (m *evaluator) sameSlotValues(slots, values []string) bool {
	if len(slots) == 0 || len(slots) != len(values) {
		return false
	}
	for i, slot := range slots {
		value := m.value(slot)
		if !value.Known || value.Value != values[i] {
			return false
		}
	}
	return true
}

func (m *evaluator) fillValues(dst *[4]StateValue, slots []string) {
	if m.options.Observer.Tag == nil {
		return
	}
	for i, slot := range slots {
		if i >= len(dst) {
			break
		}
		dst[i] = m.value(slot)
	}
}

func (m *evaluator) invalidate(slots []string) {
	m.store.invalidate(slots)
}

func (m *evaluator) invalidateAll() {
	m.baseValid = false
	m.store.invalidateAllFrom(m.position)
}

// revokeProofs is a dialogue-wide fence: no prior or subsequent no-effect
// candidate can be guaranteed across all supported renderers after an
// unmodeled operation. Existing candidates remain reportable as diagnostics,
// but carry ProofRevoked so lint cannot emit SafeFix edits from them.
// State invalidation remains a separate concern.
func (m *evaluator) revokeProofs() {
	m.proofsDisabled = true
}

// A semantic barrier revokes earlier and later SafeFix proofs, including
// candidates emitted before the unknown operation was encountered.
func (m *evaluator) blockProofs(event *TagEvent, reason SemanticUncertainty) {
	m.revokeProofs()
	event.Barrier = true
	event.Uncertainty = reason
}

func (m *evaluator) markCandidate(index int, tag renderer.Tag, reason NoEffectReason, ownerIndex int, always bool) {
	if previous, exists := m.candidates[index]; exists {
		always = always || previous.always
		if ownerIndex < 0 {
			ownerIndex = previous.ownerIndex
		}
	}
	m.candidates[index] = noEffectCandidate{
		tag: tag, reason: reason, ownerIndex: ownerIndex, always: always,
	}
}

func (m *evaluator) tagAt(index int) renderer.Tag {
	if index >= 0 && index < len(m.allTags) {
		return m.allTags[index]
	}
	return renderer.Tag{}
}
