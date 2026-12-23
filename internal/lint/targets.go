package lint

import (
	"cmp"
	"slices"

	"assx/internal/ass/renderer"
)

// AnalysisTargets selects the renderer used for validity and the profiles
// included in compatibility and SafeFix checks.
type AnalysisTargets struct {
	Primary       renderer.Profile
	Compatibility []renderer.Profile
}

// Profiles returns a deterministic, duplicate-free proof target set.
func (targets AnalysisTargets) Profiles() []renderer.Profile {
	profiles := append([]renderer.Profile{targets.Primary}, targets.Compatibility...)
	slices.SortFunc(profiles, func(a, b renderer.Profile) int {
		return cmp.Compare(a.Kind(), b.Kind())
	})
	return slices.CompactFunc(profiles, func(a, b renderer.Profile) bool {
		return a == b
	})
}

// DefaultAnalysisTargets uses libass validity with libass and xy-VSFilter proof scope.
func DefaultAnalysisTargets() AnalysisTargets {
	libass, _ := renderer.Standard(renderer.Libass)
	xy, _ := renderer.Standard(renderer.XYVSFilter)
	return AnalysisTargets{Primary: libass, Compatibility: []renderer.Profile{xy}}
}

// NewAnalysisTargets selects the first profile as primary and sorts the unique remainder.
func NewAnalysisTargets(profiles []renderer.Profile) AnalysisTargets {
	targets := AnalysisTargets{Compatibility: []renderer.Profile{}}
	if len(profiles) == 0 {
		return targets
	}
	targets.Primary = profiles[0]
	for _, profile := range profiles[1:] {
		if profile != targets.Primary && !slices.Contains(targets.Compatibility, profile) {
			targets.Compatibility = append(targets.Compatibility, profile)
		}
	}
	slices.SortFunc(targets.Compatibility, func(a, b renderer.Profile) int {
		return cmp.Compare(a.Kind(), b.Kind())
	})
	return targets
}

// ProfileScope names the renderer. The pinned revision is internal.
func ProfileScope(profile renderer.Profile) string {
	return profile.Kind().String()
}
