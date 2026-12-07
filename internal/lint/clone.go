package lint

import (
	"slices"

	"assx/internal/semantic"
)

// Clone returns a diagnostic whose nested slices, pointers, and proof data do
// not alias the receiver. Callers that hand a diagnostic across an API
// boundary use it to keep their own state private.
func (d Diagnostic) Clone() Diagnostic {
	d.Edits = slices.Clone(d.Edits)
	d.Sources = slices.Clone(d.Sources)
	d.Renderers = slices.Clone(d.Renderers)
	if d.SourceSpan != nil {
		span := *d.SourceSpan
		d.SourceSpan = &span
	}
	d.FixProof = d.FixProof.clone()
	return d
}

func (proof *FixProof) clone() *FixProof {
	if proof == nil {
		return nil
	}
	out := *proof
	out.SourceEdits = slices.Clone(proof.SourceEdits)
	out.Targets = slices.Clone(proof.Targets)
	out.VerificationBasis = slices.Clone(proof.VerificationBasis)
	out.Interpretations = make([]FixTargetProof, len(proof.Interpretations))
	for i := range proof.Interpretations {
		source := &proof.Interpretations[i]
		target := &out.Interpretations[i]
		*target = *source
		target.StyleFields = slices.Clone(source.StyleFields)
		target.Dialogues = make([]ProofDialogue, len(source.Dialogues))
		for j := range source.Dialogues {
			target.Dialogues[j] = source.Dialogues[j]
			target.Dialogues[j].Before = cloneProofSteps(source.Dialogues[j].Before)
			target.Dialogues[j].After = cloneProofSteps(source.Dialogues[j].After)
		}
	}
	return &out
}

func cloneProofSteps(in []semantic.ProofStep) []semantic.ProofStep {
	out := make([]semantic.ProofStep, len(in))
	for i := range in {
		out[i] = in[i]
		out[i].Arguments = slices.Clone(in[i].Arguments)
		out[i].Slots = slices.Clone(in[i].Slots)
		out[i].Before = cloneProofValues(in[i].Before)
		out[i].After = cloneProofValues(in[i].After)
		out[i].State = cloneStateSnapshot(in[i].State)
	}
	return out
}

func cloneProofValues(in map[string]semantic.ProofValue) map[string]semantic.ProofValue {
	if in == nil {
		return nil
	}
	out := make(map[string]semantic.ProofValue, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}

func cloneStateSnapshot(in semantic.StateSnapshot) semantic.StateSnapshot {
	out := in
	out.Values = cloneProofValues(in.Values)
	if in.Sources != nil {
		out.Sources = make(map[string]int, len(in.Sources))
		for key, value := range in.Sources {
			out.Sources[key] = value
		}
	}
	return out
}
