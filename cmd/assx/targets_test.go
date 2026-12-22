package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"assx/internal/lint"
)

func TestRendererTargetCLI(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want []string
	}{
		{"default", nil, []string{"libass", "xy-VSFilter"}},
		{"primary only", []string{"--renderer=libass"}, []string{"libass"}},
		{"xy primary only", []string{"--renderer", "xy-vsfilter"}, []string{"xy-VSFilter"}},
		{"Mod primary only", []string{"--renderer=vsfiltermod"}, []string{"VSFilterMod"}},
		{"primary and comparison", []string{"--renderer=libass,vsfiltermod"}, []string{"libass", "VSFilterMod"}},
		{"comparison first", []string{"--renderer=vsfiltermod,libass"}, []string{"libass", "VSFilterMod"}},
		{"duplicates removed", []string{"--renderer=xy-vsfilter,libass,libass"}, []string{"libass", "xy-VSFilter"}},
		{"whitespace trimmed", []string{"--renderer=libass, xy-vsfilter"}, []string{"libass", "xy-VSFilter"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := writeRendererFixture(t, `{\fs10\fs21}x`)
			var out, errOut strings.Builder
			args := append([]string{"--format=json"}, tc.args...)
			if code := run(append(args, path), &out, &errOut); code != 0 {
				t.Fatalf("exit %d: %s", code, errOut.String())
			}
			var diagnostics []lint.Diagnostic
			if err := json.Unmarshal([]byte(out.String()), &diagnostics); err != nil {
				t.Fatal(err)
			}
			var proof *lint.FixProof
			for _, d := range diagnostics {
				if d.FixProof != nil {
					proof = d.FixProof
				}
				if len(d.Renderers) == 0 {
					t.Errorf("missing scope for %s", d.Condition)
				}
			}
			if proof == nil {
				t.Fatalf("missing proof: %s", errOut.String())
			}
			if len(proof.Targets) != len(tc.want) {
				t.Fatalf("targets = %v", proof.Targets)
			}
			for i, name := range tc.want {
				if proof.Targets[i].Renderer != name {
					t.Fatalf("target %d = %s", i, proof.Targets[i].Renderer)
				}
			}
			out.Reset()
			errOut.Reset()
			if code := run(append(append([]string{"--format=json", "--fix"}, tc.args...), path), &out, &errOut); code != 0 {
				t.Fatalf("fix exit %d: %s", code, errOut.String())
			}
			fixed, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(fixed), `{\fs21}x`) || strings.Contains(string(fixed), `\fs10`) {
				t.Fatal("requested-target fix was not applied")
			}
		})
	}
}

func TestRendererCLIUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{"--renderer=other"}, {"--renderer=libass,,xy-vsfilter"}, {"--renderer="},
		{"--renderer=libass,"},
		{"--renderer", "invalid"},
		{},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			var out, errOut strings.Builder
			if code := run(append(args, "missing.ass"), &out, &errOut); code != 2 || out.Len() != 0 || errOut.Len() == 0 {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
			}
		})
	}
	var out, errOut strings.Builder
	if code := run([]string{"--help"}, &out, &errOut); code != 0 {
		t.Fatalf("help exit %d", code)
	}
	for _, flag := range []string{"--renderer"} {
		if !strings.Contains(errOut.String(), flag) {
			t.Errorf("help omits %s", flag)
		}
	}
}

func TestPrimaryValidityAndCompatibilityScopes(t *testing.T) {
	path := writeRendererFixture(t, `{\pos(1,2,3)}x`)
	for _, tc := range []struct {
		args      []string
		wantError bool
	}{
		{nil, true}, {[]string{"--renderer=libass,vsfiltermod"}, true},
		{[]string{"--renderer=vsfiltermod,libass"}, false},
	} {
		var out, errOut strings.Builder
		code := run(append(append([]string{"--format=json"}, tc.args...), path), &out, &errOut)
		if (code == 1) != tc.wantError || code == 2 {
			t.Fatalf("args=%v exit=%d stderr=%s", tc.args, code, errOut.String())
		}
		var ds []lint.Diagnostic
		if err := json.Unmarshal([]byte(out.String()), &ds); err != nil {
			t.Fatal(err)
		}
		for _, d := range ds {
			if d.Severity != lint.Error {
				continue
			}
			rejectedPrimary := false
			for _, observation := range d.Renderers {
				if observation.Role == lint.RolePrimary && observation.Status == lint.StatusRejected {
					rejectedPrimary = true
				}
			}
			if !rejectedPrimary {
				t.Fatalf("error without a rejected primary observation: %s", d.Condition)
			}
		}
	}
}

func writeRendererFixture(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "renderer.ass")
	source := "[Script Info]\nPlayResX: 640\nPlayResY: 480\nLayoutResX: 640\nLayoutResY: 480\nYCbCr Matrix: None\n[V4+ Styles]\nFormat: Name, Fontname, Fontsize\nStyle: Default, Arial, 20\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,," + text + "\n"
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
