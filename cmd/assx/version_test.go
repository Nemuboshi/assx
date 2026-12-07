package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestVersionFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--version"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr.String())
	}
	got := stdout.String()
	if !strings.HasPrefix(got, "assx ") || !strings.Contains(got, version) {
		t.Fatalf("version output = %q", got)
	}
}
