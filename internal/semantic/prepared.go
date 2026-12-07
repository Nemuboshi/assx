package semantic

import (
	"context"

	"assx/internal/ass"
	"assx/internal/ass/renderer"
)

// PreparedDialogue resolves one dialogue tree once for one exact renderer
// profile. Its operations feed validation, compatibility, and evaluation
// without a second resolution walk. The value belongs to one concrete tree:
// projected text, Style layouts, and edited sources each need their own
// prepared dialogue.
type PreparedDialogue struct {
	tree       ass.ConcreteDialogue
	profile    renderer.Profile
	program    *program
	operations map[int]resolvedOperation
	entries    []resolvedEntry
}

// PrepareDialogue resolves every expression in the tree under the profile.
// A canceled context returns no prepared value.
func PrepareDialogue(ctx context.Context, tree ass.ConcreteDialogue, profile renderer.Profile) (*PreparedDialogue, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return prepareDialogue(tree, profile, buildProgram(tree)), nil
}

func prepareDialogue(tree ass.ConcreteDialogue, profile renderer.Profile, program *program) *PreparedDialogue {
	operations, entries := resolveOperations(tree, profile, true)
	return &PreparedDialogue{tree: tree, profile: profile, program: program, operations: operations, entries: entries}
}

// Evaluate runs the state engine over the prepared operations under the
// profile used for preparation. One dialogue is the atomic cancellation unit;
// request loops check their context between dialogues.
func (p *PreparedDialogue) Evaluate(options EvaluationOptions) Evaluation {
	return evaluatePrepared(p, options)
}

// Tree returns the concrete dialogue the prepared operations belong to.
func (p *PreparedDialogue) Tree() ass.ConcreteDialogue { return p.tree }

// Profile returns the exact renderer profile used for resolution.
func (p *PreparedDialogue) Profile() renderer.Profile { return p.profile }

// OperationCount returns the number of resolved operations. Callers that
// collect one value per operation use it to size their storage once.
func (p *PreparedDialogue) OperationCount() int { return len(p.entries) }

// EachOperation replays the emission order of renderer.Profile.WalkDialogue.
// Results and argument slices are shared read-only state: consumers that
// rewrite spans in place must clone first. Returning false stops the replay.
func (p *PreparedDialogue) EachOperation(visit func(renderer.Result, bool) bool) {
	for _, entry := range p.entries {
		if !visit(entry.result, entry.nested) {
			return
		}
	}
}

// EvaluatePrepared runs the state engine over prepared resolution output.
// One dialogue is the atomic unit: the context is checked at entry only, and
// a canceled evaluation returns no partial observation.
func EvaluatePrepared(ctx context.Context, prepared *PreparedDialogue, options EvaluationOptions) (Evaluation, error) {
	if err := ctx.Err(); err != nil {
		return Evaluation{}, err
	}
	return evaluatePrepared(prepared, options), nil
}

// evaluatePrepared is the context-free core for callers that already check
// cancellation at their request boundaries.
func evaluatePrepared(prepared *PreparedDialogue, options EvaluationOptions) Evaluation {
	if options.Observer.Text == nil && !prepared.tree.HasCandidates() {
		return Evaluation{}
	}
	profile := prepared.profile
	if profile.ModStyleTransform() {
		options.Styles = modStyleStates(options.Styles)
	}
	return evaluateProgram(prepared.program, profile, prepared.operations, options)
}

// DialoguePreparations caches prepared dialogue operations for one analysis
// request. Validation, compatibility, and repeated evaluations of equal
// dialogue text under exact profiles share one resolution walk per pair.
// A nil cache is valid and resolves every request independently.
type DialoguePreparations struct {
	byProfile map[renderer.Profile]map[string]*PreparedDialogue
	programs  map[string]*program
}

func NewDialoguePreparations() *DialoguePreparations {
	return &DialoguePreparations{
		byProfile: make(map[renderer.Profile]map[string]*PreparedDialogue),
		programs:  make(map[string]*program),
	}
}

// Prepare returns operations resolved from the given tree under the profile,
// reusing an earlier value for equal source text.
func (d *DialoguePreparations) Prepare(profile renderer.Profile, tree ass.ConcreteDialogue) *PreparedDialogue {
	if prepared := d.lookup(profile, tree.Source); prepared != nil {
		return prepared
	}
	prepared := prepareDialogue(tree, profile, d.programFor(tree.Source, tree))
	d.store(profile, tree.Source, prepared)
	return prepared
}

// PrepareText returns operations resolved from a fresh parse of text under
// the profile, reusing an earlier value for equal text.
func (d *DialoguePreparations) PrepareText(profile renderer.Profile, text string) *PreparedDialogue {
	if prepared := d.lookup(profile, text); prepared != nil {
		return prepared
	}
	tree := ass.ParseConcreteDialogue(text)
	prepared := prepareDialogue(tree, profile, d.programFor(text, tree))
	d.store(profile, text, prepared)
	return prepared
}

func (d *DialoguePreparations) lookup(profile renderer.Profile, text string) *PreparedDialogue {
	if d == nil {
		return nil
	}
	return d.byProfile[profile][text]
}

// programFor returns the shared neutral program for one dialogue text. Every
// profile that prepares the same text walks the same token sequence.
func (d *DialoguePreparations) programFor(text string, tree ass.ConcreteDialogue) *program {
	if d == nil {
		return buildProgram(tree)
	}
	if built := d.programs[text]; built != nil {
		return built
	}
	built := buildProgram(tree)
	d.programs[text] = built
	return built
}

func (d *DialoguePreparations) store(profile renderer.Profile, text string, prepared *PreparedDialogue) {
	if d == nil {
		return
	}
	byText := d.byProfile[profile]
	if byText == nil {
		byText = make(map[string]*PreparedDialogue)
		d.byProfile[profile] = byText
	}
	byText[text] = prepared
}

// EvaluatePreparedSet folds each neutral program once with one state for every
// prepared dialogue that uses that program. A program holds the token offsets
// of one dialogue text, and an operation map uses the offsets of the text it
// was resolved from. Entries from different texts therefore have different
// programs, and each program gets its own fold. Results stay parallel to the
// input.
func EvaluatePreparedSet(prepared []*PreparedDialogue, options []EvaluationOptions) []Evaluation {
	out := make([]Evaluation, len(prepared))
	if len(prepared) == 0 {
		return out
	}
	type programGroup struct {
		program *program
		indexes []int
	}
	groups := make([]programGroup, 0, 1)
	groupAt := make(map[*program]int, len(prepared))
	for i, entry := range prepared {
		at, seen := groupAt[entry.program]
		if !seen {
			at = len(groups)
			groupAt[entry.program] = at
			groups = append(groups, programGroup{program: entry.program})
		}
		groups[at].indexes = append(groups[at].indexes, i)
	}
	for _, group := range groups {
		first := group.indexes[0]
		skip := !prepared[first].tree.HasCandidates()
		for _, i := range group.indexes {
			if options[i].Observer.Text != nil {
				skip = false
				break
			}
		}
		if skip {
			continue
		}
		states := make([]evaluationState, len(group.indexes))
		for state, i := range group.indexes {
			states[state] = evaluationState{profile: prepared[i].profile, operations: prepared[i].operations, options: options[i]}
		}
		results := evaluateProgramSet(group.program, states)
		for state, i := range group.indexes {
			out[i] = results[state]
		}
	}
	return out
}
