package semantic

import (
	"strings"

	"assx/internal/ass"
	"assx/internal/ass/renderer"
	"assx/internal/ass/spec"
)

// resolvedOperation is the only command/policy input accepted by the state
// engine. Input is always resolved from the neutral CST.
type resolvedOperation struct {
	tag       renderer.Tag
	policy    spec.TagSpec
	known     bool
	match     renderer.MatchStatus
	signature renderer.SignatureStatus
	shadowed  string
	citation  string
	// unclosed preserves a malformed parenthesized expression even when the
	// renderer resolver cannot assign a command name or signature.
	unclosed bool
}

// semanticToken is one step of the neutral dialogue program. A tag token
// carries only its source offsets; each profile resolves it through its own
// operation map. No renderer decision is stored here.
type semanticToken struct {
	text   string
	start  int
	tag    renderer.Tag
	hasTag bool
}

// program is one dialogue flattened once per concrete tree. Transform nesting
// is a child-index map, not a recursive tree. The token stream is neutral:
// every selected renderer walks the same sequence.
type program struct {
	tokens   []semanticToken
	children map[int][]int // parent tag start -> child tag starts, in source order
}

func (m *evaluator) operationFor(tag renderer.Tag) resolvedOperation {
	return m.operations[tag.Start]
}

func (m *evaluator) policyFor(tag renderer.Tag) (spec.TagSpec, bool) {
	op := m.operationFor(tag)
	return op.policy, op.known
}

// buildProgram flattens the CST once. Transform children are found from the
// syntax tree, not from a renderer result, so every profile receives the same
// token sequence.
func buildProgram(tree ass.ConcreteDialogue) *program {
	source := tree.Source
	built := &program{}
	for i := range tree.Nodes {
		node := tree.Nodes[i]
		if node.Block == nil {
			if node.Raw != "" {
				built.tokens = append(built.tokens, semanticToken{text: node.Raw, start: node.Span.Start})
			}
			continue
		}
		subtree := ass.ConcreteDialogue{Source: source, Nodes: tree.Nodes[i : i+1]}
		ass.WalkConcreteTree(subtree, func(current ass.ConcreteExpression, nested bool, parentStart int) (bool, bool) {
			tag := renderer.Tag{
				Start: current.Span.Start, End: current.Span.End,
				Column: current.HeadSpan.Start + 1,
				Paren:  current.Parenthesized, InTransition: nested,
			}
			if length := current.SlashSpan.End - current.SlashSpan.Start; length > 1 {
				tag.RepeatedSlashes = length - 1
			}
			built.tokens = append(built.tokens, semanticToken{tag: tag, hasTag: true})
			if parentStart >= 0 {
				if built.children == nil {
					built.children = make(map[int][]int)
				}
				built.children[parentStart] = append(built.children[parentStart], tag.Start)
			}
			return strings.TrimSpace(current.Head) == "t" && current.Parenthesized, false
		})
	}
	return built
}

// resolvedEntry is one operation in renderer.Profile.WalkDialogue emission
// order: the renderer's own resolution result and its transform nesting flag.
// Prepared dialogues retain these entries so validation and compatibility
// never resolve the same expression twice.
type resolvedEntry struct {
	result renderer.Result
	nested bool
}

// resolveOperations resolves every expression in the neutral program under one
// profile. With collectEntries set, the second result replays
// renderer.Profile.WalkDialogue emission order.
func resolveOperations(tree ass.ConcreteDialogue, profile renderer.Profile, collectEntries bool) (map[int]resolvedOperation, []resolvedEntry) {
	source := tree.Source
	operationCount := 0
	for _, node := range tree.Nodes {
		if node.Block != nil {
			operationCount += len(node.Block.Items)
		}
	}
	operations := make(map[int]resolvedOperation, operationCount)
	var out []resolvedEntry
	if collectEntries {
		out = make([]resolvedEntry, 0, operationCount)
	}
	ass.WalkConcreteTree(tree, func(current ass.ConcreteExpression, nested bool, _ int) (bool, bool) {
		result := profile.Resolve(current, source)
		name := result.Name
		if name == "" {
			name = strings.TrimSpace(result.Head)
		}
		tag := renderer.Tag{
			Name: name, Raw: result.Raw, Start: result.Source.Start,
			End: result.Source.End, SlashStart: current.SlashSpan.Start,
			Column: current.HeadSpan.Start + 1,
			Paren:  current.Parenthesized, InTransition: nested,
		}
		if len(result.Args) > 0 {
			tag.Args = make([]string, 0, len(result.Args))
		}
		if length := current.SlashSpan.End - current.SlashSpan.Start; length > 1 {
			tag.RepeatedSlashes = length - 1
		}
		for _, arg := range result.Args {
			tag.Args = append(tag.Args, renderer.TrimArgumentSpace(arg.Raw))
		}
		operations[tag.Start] = resolvedOperation{
			tag: tag, policy: result.Policy, known: result.HasPolicy,
			match: result.Status, signature: result.Signature,
			shadowed: result.Shadowed, citation: result.Citation,
			unclosed: current.Parenthesized && !current.Closed(),
		}
		if collectEntries {
			out = append(out, resolvedEntry{result: result, nested: nested})
		}
		return strings.TrimSpace(current.Head) == "t" && current.Parenthesized, false
	})
	return operations, out
}
