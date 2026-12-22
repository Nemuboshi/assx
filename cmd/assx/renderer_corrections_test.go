package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"assx/internal/lint"
)

// Independent of snapshots: pinned prefix dispatch must not reuse legacy names.
func TestDefaultProfilePrefixCorrections(t *testing.T) {
	for _, tc := range []struct{ source, matched, portable string }{
		{`{\fsvp6}x`, "fs", "fsvp"},
		{`{\frs10}x`, "fr", "frs"},
		{`{\blend(add)}x`, "b", "blend"},
	} {
		t.Run(tc.portable, func(t *testing.T) {
			path := writeRendererFixture(t, tc.source)
			var out, errOut strings.Builder
			if code := run([]string{"--format=json", path}, &out, &errOut); code == 2 {
				t.Fatalf("lint failed: %d %s", code, errOut.String())
			}
			var diagnostics []lint.Diagnostic
			if err := json.Unmarshal([]byte(out.String()), &diagnostics); err != nil {
				t.Fatal(err)
			}
			var invalid, portability bool
			for _, d := range diagnostics {
				invalid = invalid || d.Condition == lint.IssueInvalidValue && d.Tag == tc.matched && d.Severity == lint.Error && d.Column == 3
				portability = portability || d.Condition == lint.IssueVSFilterModTag && d.Tag == tc.portable && d.Severity == lint.Warning
				if d.FixSafety != "" || len(d.Edits) != 0 {
					t.Fatal("prefix collision authorized an edit")
				}
			}
			if !invalid || !portability {
				t.Fatalf("missing actual-prefix validity or purposeful portability: invalid=%t portable=%t", invalid, portability)
			}
		})
	}
}

func TestDefaultCompatibilityAddsScopedObservations(t *testing.T) {
	path := writeRendererFixture(t, `{\a4}x`)
	for _, args := range [][]string{nil, {"--renderer=libass"}} {
		var out, errOut strings.Builder
		if code := run(append(append([]string{"--format=json"}, args...), path), &out, &errOut); code != 0 {
			t.Fatalf("compatibility changed primary success: %d %s", code, errOut.String())
		}
		paired := strings.Contains(out.String(), "\"renderer\": \"xy-VSFilter\"")
		if paired != (args == nil) {
			t.Fatalf("compatibility selection not reflected: args=%v paired=%t", args, paired)
		}
	}
}

func TestRejectedPositionKeepsStrictErrorAndFixFence(t *testing.T) {
	path := writeRendererFixture(t, `{\fs21\fs21\pos(1)\pos(4,5)}x`)
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out, errOut strings.Builder
	if code := run([]string{"--format=json", path}, &out, &errOut); code == 2 {
		t.Fatalf("lint failed: %d %s", code, errOut.String())
	}
	var diagnostics []lint.Diagnostic
	if err := json.Unmarshal([]byte(out.String()), &diagnostics); err != nil {
		t.Fatal(err)
	}
	var strict bool
	for _, diagnostic := range diagnostics {
		strict = strict || diagnostic.Condition == lint.IssueArgumentCount && diagnostic.Severity == lint.Error
		if diagnostic.FixSafety == lint.SafeFix {
			t.Fatal("malformed position lost its fix fence")
		}
	}
	if !strict {
		t.Fatal("malformed position lost its strict error")
	}
	out.Reset()
	errOut.Reset()
	if code := run([]string{"--format=json", "--fix", path}, &out, &errOut); code == 2 {
		t.Fatalf("--fix failed: %d %s", code, errOut.String())
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, original) {
		t.Fatalf("--fix changed a fenced source: %q", after)
	}
}
