package lint

import (
	"fmt"
	"strings"

	"assx/internal/ass"
	"assx/internal/ass/renderer"
	"assx/internal/semantic"
)

func analyzeUndefinedStyleReferencesForRenderer(doc renderer.Document, profile renderer.Profile) []Diagnostic {
	return analyzeStyleReferences(doc, profile)
}

func analyzeStyleReferences(doc renderer.Document, profile renderer.Profile) []Diagnostic {
	styles := semantic.DefinedStyleNames(doc.StyleFields)
	trees := make(map[string]ass.ConcreteDialogue)
	var diagnostics []Diagnostic
	for _, dialogue := range doc.Dialogues {
		if name := strings.TrimSpace(dialogue.Style); name != "" && !semantic.ResolveDialogueStyleReference(name, styles) {
			field, exists := dialogue.Field("style")
			span := ass.ConcreteSpan{Start: dialogue.LineStart, End: dialogue.LineStart}
			if exists {
				start := field.Start + strings.Index(field.Value, name)
				span = ass.ConcreteSpan{Start: start, End: start + len(name)}
			}
			diagnostics = append(diagnostics, undefinedStyleDiagnostic(
				dialogue.Line, dialogue.StyleColumn, "", "Style",
				fmt.Sprintf("Dialogue references undefined style %q.", name),
				span,
			))
		}
		checkReset := func(name string, column int, span ass.ConcreteSpan) {
			name = strings.TrimSpace(name)
			if name == "" || semantic.ResolveResetStyleReference(name, styles) {
				return
			}
			diagnostics = append(diagnostics, undefinedStyleDiagnostic(
				dialogue.Line, column, "r", "",
				fmt.Sprintf("Override tag references undefined style %q.", name),
				span.AtDocumentOffset(dialogue.TextStart),
			))
		}
		if !strings.Contains(dialogue.Text, "\\r") {
			continue
		}
		tree, ok := trees[dialogue.Text]
		if !ok {
			tree = ass.ParseConcreteDialogue(dialogue.Text)
			trees[dialogue.Text] = tree
		}
		profile.WalkDialogue(tree, func(result renderer.Result, nested bool) bool {
			if result.Status == renderer.Matched && result.Name == "r" && len(result.Args) > 0 {
				checkReset(result.Args[0].Raw, resolvedLintTag(result, nested).Column, result.Args[0].Span)
			}
			return true
		})
	}
	return diagnostics
}

func undefinedStyleDiagnostic(line, column int, tag, field, detail string, span ass.ConcreteSpan) Diagnostic {
	rule := RuleFor(IssueUndefinedStyle)
	return Diagnostic{
		Condition: rule.Condition, Severity: rule.Severity, Title: rule.Title, Description: rule.Description,
		Fix: rule.Fix, Line: line, Column: column, Tag: tag, Field: field,
		Detail: detail, Sources: rule.Sources, SourceSpan: &span,
	}
}
