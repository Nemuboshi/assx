package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"assx/internal/lint"
)

// These policy invariants remain separate from main@6ba7453 historical goldens.
// Do not pin transitional diagnostics for names subject to prefix dispatch.
func TestDefaultRejectsModOnlyPositionArity(t *testing.T) {
	path := writeRendererFixture(t, `{\pos(1,2,3)}x`)
	var out, errOut strings.Builder
	if code := run([]string{"--format=json", path}, &out, &errOut); code == 2 {
		t.Fatalf("lint failed: %d %s", code, errOut.String())
	}
	var invalid []lint.Diagnostic
	if err := json.Unmarshal([]byte(out.String()), &invalid); err != nil {
		t.Fatal(err)
	}
	invalidPos := false
	for _, d := range invalid {
		if d.Tag == "pos" && d.Severity == lint.Error {
			invalidPos = true
		}
	}
	if !invalidPos {
		t.Fatalf("default renderer accepted a VSFilterMod-only 3-coordinate position: %#v", invalid)
	}

	out.Reset()
	errOut.Reset()
	path = writeRendererFixture(t, `{\pos(1,2)}x`)
	if code := run([]string{"--format=json", path}, &out, &errOut); code == 2 {
		t.Fatalf("lint failed: %d %s", code, errOut.String())
	}
	var valid []lint.Diagnostic
	if err := json.Unmarshal([]byte(out.String()), &valid); err != nil {
		t.Fatal(err)
	}
	for _, d := range valid {
		if d.Tag == "pos" && d.Severity == lint.Error {
			t.Fatalf("default renderer rejected a valid 2-coordinate position: %#v", valid)
		}
	}
}

// Names such as fsvp/frs/blend have renderer-dependent dispatch. A future
// parser may resolve them through fs/fr/be instead of reporting legacy ASS005.
// Until renderer-scoped proof exists, a prefix collision must not authorize a
// retroactive SafeFix for an earlier candidate.
func TestPrefixCollisionsDoNotAuthorizeSafeFix(t *testing.T) {
	for _, name := range []string{"fsvp6", "frs", "blend(add)"} {
		t.Run(name, func(t *testing.T) {
			path := writeRendererFixture(t, "{\\fs10\\fs20\\"+name+"}x")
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
			for _, d := range diagnostics {
				if d.FixSafety == lint.SafeFix {
					t.Fatalf("unproven edit marked SafeFix after a prefix collision: %#v", d)
				}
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
				t.Fatalf("default --fix changed ambiguous prefix input: %q", after)
			}
		})
	}
}

func TestUnknownOperationBlocksRetroactiveSafeFix(t *testing.T) {
	path := writeRendererFixture(t, `{\fs10\fs20\unknownTag}x`)
	var out, errOut strings.Builder
	if code := run([]string{"--format=json", path}, &out, &errOut); code == 2 {
		t.Fatalf("lint failed: %d %s", code, errOut.String())
	}
	var diagnostics []lint.Diagnostic
	if err := json.Unmarshal([]byte(out.String()), &diagnostics); err != nil {
		t.Fatal(err)
	}
	foundUnknown := false
	for _, d := range diagnostics {
		if d.Condition == lint.IssueUnknownTag {
			foundUnknown = true
		}
		if d.FixSafety == lint.SafeFix && len(d.Edits) > 0 {
			t.Fatalf("edit escaped an unknown-operation proof barrier: %#v", d)
		}
	}
	if !foundUnknown {
		t.Fatalf("unknown operation disappeared from default lint diagnostics: %#v", diagnostics)
	}
}
