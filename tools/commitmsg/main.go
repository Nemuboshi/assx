// Command commitmsg validates a commit message subject against the repository
// scoped-commit format. A commit-msg hook runs it; the format rules live here,
// not in prose.
package main

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
)

var (
	scope     = `[a-z][a-z0-9-]*`
	subject   = regexp.MustCompile(`^(?:` + scope + `(?: \([A-Z][A-Z0-9]*-[0-9]+\))?(?:,\s*` + scope + `)*|treewide): [a-z]`)
	generated = regexp.MustCompile(`^(?:Merge |Revert |fixup! |squash! )`)
	typeScope = map[string]bool{
		"feat": true, "fix": true, "chore": true, "style": true, "refactor": true,
		"perf": true, "test": true, "build": true, "ci": true,
	}
)

// Validate reports the first format error in a commit message.
func Validate(message string) error {
	lines := strings.Split(strings.ReplaceAll(message, "\r\n", "\n"), "\n")
	subjectAt := -1
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		subjectAt = i
		break
	}
	if subjectAt < 0 {
		return errors.New("commit message has no subject")
	}
	line := strings.TrimSpace(lines[subjectAt])
	if generated.MatchString(line) {
		return nil
	}
	if !subject.MatchString(line) {
		return fmt.Errorf("subject %q does not match %q", line, "<scope>: <lowercase description>")
	}
	scopePart := strings.SplitN(line, ":", 2)[0]
	firstScope := strings.SplitN(strings.SplitN(scopePart, " ", 2)[0], ",", 2)[0]
	if typeScope[firstScope] {
		return fmt.Errorf("subject starts with the commit type %q, not a scope", firstScope)
	}
	if strings.HasSuffix(line, ".") {
		return errors.New("subject must not end with a period")
	}
	for _, rest := range lines[subjectAt+1:] {
		if strings.TrimSpace(rest) == "" {
			return nil
		}
		if strings.HasPrefix(strings.TrimSpace(rest), "#") {
			continue
		}
		return errors.New("subject must be followed by a blank line")
	}
	return nil
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: commitmsg <path-to-commit-message>")
		os.Exit(2)
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if err := Validate(string(data)); err != nil {
		fmt.Fprintln(os.Stderr, "commit message:", err)
		os.Exit(1)
	}
}
