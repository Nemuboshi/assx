package main

import "testing"

func TestValidate(t *testing.T) {
	cases := []struct {
		name    string
		message string
		wantErr bool
	}{
		{"package scope", "lint: refuse edits that expose tags\n", false},
		{"comma scopes", "renderer,semantic: keep unicode space out of exact arguments\n", false},
		{"treewide", "treewide: use LF line endings in every checkout\n", false},
		{"ticket scope", "auth (PROJ-123): fix the login bug\n", false},
		{"body", "lint: add a rule\n\nThe rule names the offending tag.\n", false},
		{"merge", "Merge branch 'main'\n", false},
		{"revert", "Revert \"lint: add a rule\"\n", false},
		{"fixup", "fixup! lint: add a rule\n", false},
		{"type prefix", "fix(lint): add a rule\n", true},
		{"conventional prefix", "feat: add a rule\n", true},
		{"uppercase description", "lint: Add a rule\n", true},
		{"trailing period", "lint: add a rule.\n", true},
		{"missing description", "lint:\n", true},
		{"uppercase scope", "Lint: add a rule\n", true},
		{"no blank line before body", "lint: add a rule\nbody\n", true},
		{"empty", "\n\n", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := Validate(tc.message)
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate(%q) error = %v, want error %v", tc.message, err, tc.wantErr)
			}
		})
	}
}

func TestValidateSkipsComments(t *testing.T) {
	message := "# Please enter the commit message.\n\nlint: add a rule\n"
	if err := Validate(message); err != nil {
		t.Fatal(err)
	}
}
