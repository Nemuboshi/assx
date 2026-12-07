package lint

import (
	"assx/internal/ass/renderer"
	"assx/internal/edit"
	"assx/internal/semantic"
)

// dialogueProofPrefilter is a variable so tests that exercise the fallback
// schedule can bypass the prefilter and force a failing aggregate build.
var dialogueProofPrefilter = prefilterDialogueProofs

// prefilterDialogueProofs drops dialogue-local candidates whose combined
// per-dialogue comparison already fails. The full build would reject them
// after parsing and preparing the whole document, so this rejects them before
// that work starts. Candidates are grouped by dialogue and compared with all
// of that dialogue's edits applied together, because removing one shadowing
// tag alone can change output while removing the group preserves it.
//
// A candidate is kept whenever the prefilter cannot reproduce the full build's
// inputs exactly: a non-dialogue condition, edits that span dialogues or
// fields, a profile whose projected dialogue differs from the default view, or
// a missing before entry.
func prefilterDialogueProofs(batch *proofBatch, diagnostics []Diagnostic, candidates []int, selected []FixEditProof) ([]int, []FixEditProof, []int) {
	if batch == nil || len(candidates) == 0 {
		return candidates, selected, nil
	}
	keep := make([]bool, len(candidates))
	groups := make(map[int][]int)
	for position, index := range candidates {
		diagnostic := diagnostics[index]
		if diagnostic.Condition != IssueNoEffect && diagnostic.Condition != IssueRedundantStyleOverrides {
			keep[position] = true
			continue
		}
		edits := candidateEdits(diagnostic)
		dialogueIndex, ok := singleDialogueIndex(batch.beforeDoc, edits)
		if !ok {
			keep[position] = true
			continue
		}
		groups[dialogueIndex] = append(groups[dialogueIndex], position)
	}

	var dropped []int
	for dialogueIndex, positions := range groups {
		groupEdits := make([]FixEditProof, 0, len(positions))
		for _, position := range positions {
			groupEdits = append(groupEdits, candidateEdits(diagnostics[candidates[position]])...)
		}
		if dialogueProofPasses(batch, dialogueIndex, groupEdits) {
			for _, position := range positions {
				keep[position] = true
			}
			continue
		}
		proofCandidatesPrefiltered.Add(int64(len(positions)))
		for _, position := range positions {
			dropped = append(dropped, candidates[position])
		}
	}

	keptCandidates := make([]int, 0, len(candidates))
	keptSelected := make([]FixEditProof, 0, len(selected))
	for position, index := range candidates {
		if !keep[position] {
			continue
		}
		keptCandidates = append(keptCandidates, index)
		keptSelected = append(keptSelected, candidateEdits(diagnostics[index])...)
	}
	return keptCandidates, keptSelected, dropped
}

func candidateEdits(diagnostic Diagnostic) []FixEditProof {
	edits := make([]FixEditProof, 0, len(diagnostic.Edits))
	for _, sourceEdit := range diagnostic.Edits {
		edits = append(edits, FixEditProof{Condition: diagnostic.Condition, Edit: sourceEdit})
	}
	return edits
}

func singleDialogueIndex(doc renderer.Document, edits []FixEditProof) (int, bool) {
	byDialogue := dialogueEditsByIndex(doc, edits)
	if len(byDialogue) != 1 {
		return 0, false
	}
	for index := range byDialogue {
		if len(byDialogue[index]) != len(edits) {
			return 0, false
		}
		return index, true
	}
	return 0, false
}

func dialogueProofPasses(batch *proofBatch, dialogueIndex int, edits []FixEditProof) bool {
	dialogue := batch.beforeDoc.Dialogues[dialogueIndex]
	local := make([]edit.TextEdit, 0, len(edits))
	for _, candidate := range edits {
		start := candidate.Edit.Start - dialogue.TextStart
		end := candidate.Edit.End - dialogue.TextStart
		if start < 0 || end > len(dialogue.Text) || start > end {
			return true
		}
		local = append(local, edit.TextEdit{Start: start, End: end, Replacement: candidate.Edit.Replacement})
	}
	fixed, err := edit.Apply(dialogue.Text, local)
	if err != nil {
		return false
	}
	for _, profile := range batch.profiles {
		prep := batch.prep(profile)
		before, ok := prep.beforeDialogue(dialogue.Line)
		if !ok || before.dialogue.TextStart != dialogue.TextStart ||
			before.dialogue.Text != dialogue.Text || before.dialogue.Style != dialogue.Style ||
			before.dialogue.MissingFields {
			return true
		}
		after := prep.afterDialogue(fixed, before)
		comparison := semantic.CompareResolvedProof(before.tree, after, profile,
			semantic.EvaluationOptions{Styles: prep.styles, DialogueStyle: before.dialogue.Style},
			removedRanges(dialogue, edits))
		if !comparison.Equivalent {
			return false
		}
	}
	return true
}

func revokeProofCandidate(diagnostics []Diagnostic, index int) {
	diagnostics[index].FixSafety = ""
	diagnostics[index].Edits = nil
	diagnostics[index].FixProof = nil
	diagnostics[index].FixProofRef = 0
}
