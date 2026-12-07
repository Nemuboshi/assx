package edit

import "testing"

func FuzzEditApply(f *testing.F) {
	f.Add("abc", 0, 1, "X", 2, 3, "Y")
	f.Add("", 0, 0, "", 0, 0, "")
	f.Add("abcdef", 1, 2, "ZZ", 4, 4, "-")
	f.Add("abcdef", 3, 2, "X", 0, 0, "")
	f.Add("abcdef", -1, 2, "X", 0, 0, "")
	f.Add("abcdef", 0, 99, "X", 0, 0, "")
	f.Fuzz(func(t *testing.T, text string, start1, end1 int, replacement1 string, start2, end2 int, replacement2 string) {
		if len(text) > 4096 || len(replacement1) > 64 || len(replacement2) > 64 {
			t.Skip()
		}
		edits := []TextEdit{
			{Start: start1, End: end1, Replacement: replacement1},
			{Start: start2, End: end2, Replacement: replacement2},
		}
		result, err := Apply(text, edits)
		if err != nil {
			return
		}
		wantLength := len(text) + len(replacement1) + len(replacement2) - (end1 - start1) - (end2 - start2)
		if len(result) != wantLength {
			t.Fatalf("result length = %d, want %d", len(result), wantLength)
		}
		again, err := Apply(text, edits)
		if err != nil || again != result {
			t.Fatalf("apply is not deterministic: %v %q vs %q", err, result, again)
		}
	})
}
