package analysis

import "assx/internal/lint"

// cloneFinding detaches every mutable value a caller can reach through
// Finding so a returned finding never aliases result state.
func cloneFinding(finding Finding) Finding {
	finding.Diagnostic = finding.Diagnostic.Clone()
	return finding
}

func cloneReturnedDiagnostics(in []lint.Diagnostic) []lint.Diagnostic {
	out := make([]lint.Diagnostic, len(in))
	for i := range in {
		out[i] = in[i].Clone()
	}
	return out
}
