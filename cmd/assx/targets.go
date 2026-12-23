package main

import (
	"fmt"
	"strings"

	"assx/internal/ass/renderer"
	"assx/internal/lint"
)

func parseAnalysisTargets(rendererNames string) (lint.AnalysisTargets, error) {
	profiles := make([]renderer.Profile, 0, 3)
	seen := make(map[renderer.Kind]bool, 3)
	for _, name := range strings.Split(rendererNames, ",") {
		name = strings.TrimSpace(name)
		if name == "" {
			return lint.AnalysisTargets{}, fmt.Errorf("invalid --renderer list: renderer names cannot be empty")
		}
		kind, err := parseRenderer(name)
		if err != nil {
			return lint.AnalysisTargets{}, err
		}
		if seen[kind] {
			continue
		}
		seen[kind] = true
		profile, err := renderer.New(kind)
		if err != nil {
			return lint.AnalysisTargets{}, err
		}
		profiles = append(profiles, profile)
	}
	return lint.NewAnalysisTargets(profiles), nil
}

func parseRenderer(name string) (renderer.Kind, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "libass":
		return renderer.Libass, nil
	case "xy-vsfilter":
		return renderer.XYVSFilter, nil
	case "vsfiltermod":
		return renderer.VSFilterMod, nil
	default:
		return 0, fmt.Errorf("unknown renderer %q: use libass, xy-vsfilter, or vsfiltermod", name)
	}
}
