package lint

import (
	"strings"

	"assx/internal/ass"
	"assx/internal/ass/renderer"
)

// portabilityModProfile is immutable and shared across requests.
var portabilityModProfile, _ = renderer.Standard(renderer.VSFilterMod)

// portabilityDiagnostics keeps ASS005 for Mod-only names in the strict scope.
// Name recognition does not authorize a Mod signature or an automatic edit.
func portabilityDiagnostics(dialogue renderer.Dialogue, targets AnalysisTargets) []Diagnostic {
	return portabilityDiagnosticsCached(dialogue, targets, nil)
}

// portabilityDiagnosticsCached reuses one parsed dialogue per text across a
// document pass. A nil cache parses independently for a single request.
func portabilityDiagnosticsCached(dialogue renderer.Dialogue, targets AnalysisTargets, trees map[string]ass.ConcreteDialogue) []Diagnostic {
	if !strings.Contains(dialogue.Text, "\\") {
		return nil
	}
	for _, profile := range targets.Profiles() {
		if profile.Kind() == renderer.VSFilterMod {
			return nil
		}
	}
	tree, ok := trees[dialogue.Text]
	if !ok {
		tree = ass.ParseConcreteDialogue(dialogue.Text)
		if trees != nil {
			trees[dialogue.Text] = tree
		}
	}
	analyzer := dialogueAnalyzer{line: dialogue.Line, textStart: dialogue.TextStart}
	portabilityModProfile.WalkDialogue(tree, func(result renderer.Result, nested bool) bool {
		if (result.Status == renderer.Matched || result.Status == renderer.Disabled) && result.HasPolicy && result.Policy.VSFilterModOnly {
			analyzer.add(IssueVSFilterModTag, resolvedLintTag(result, nested), "This VSFilterMod-only name is not portable to the selected renderer targets. Its dispatch or effects can differ; automatic edits require proof for every requested target.")
		}
		return true
	})
	return analyzer.diagnostics
}
