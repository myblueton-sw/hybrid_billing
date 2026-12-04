package formula

import (
	"fmt"
	"strings"
	"testing"
)

func TestPrepareGivesTheDraftsPrintDigestAndFindingsOrOnlyACodeAndOffset(t *testing.T) {
	r, _ := open(t)
	profile, limits := testProfile(t), registryLimits()
	text := "variable cost money(USD);formula price target price rank 1 output money(USD) quantum 0.01 mode half_even = mul(var(cost),num(2));"
	preview, failure, err := Prepare(profile, limits.Limits, limits.TextBytes, text)
	if err != nil || failure != nil || len(preview.Findings) != 0 {
		t.Fatalf("%+v %v %v", preview, failure, err)
	}
	view, err := r.Draft("ws", "set", 1, "author", preview.Set)
	if err != nil || view.Digest != preview.Digest || preview.Print != Print(preview.Set) || !strings.Contains(preview.Print, "mul(var(cost), num(2))") {
		t.Fatalf("%+v %v", preview, err)
	}
	again, _, _ := Prepare(profile, limits.Limits, limits.TextBytes, preview.Print)
	if again.Digest != preview.Digest || again.Print != preview.Print {
		t.Fatal("the print does not prepare to itself")
	}
	mismatch, failure, err := Prepare(profile, limits.Limits, limits.TextBytes, strings.Replace(text, "output money(USD)", "output number", 1))
	if err != nil || failure != nil || len(mismatch.Findings) != 1 || mismatch.Findings[0].Code != CodeTypeMismatch || mismatch.Digest == "" {
		t.Fatalf("findings %+v %v %v", mismatch, failure, err)
	}
	if _, failure, err := Prepare(profile, limits.Limits, limits.TextBytes, "variable cost money(USD) ;?"); err != nil || *failure != (SyntaxError{Code: CodeSyntaxByte, Offset: 26}) {
		t.Fatalf("a bad byte: %+v %v", failure, err)
	}
	dense := ""
	for index := 1; len(dense) < MinTextBytes; index++ {
		dense += fmt.Sprintf("formula f%d target t rank %d output number quantum 1 mode floor = add(num(1),num(2));", index, index)
	}
	if fits, failure, err := Prepare(profile, limits.Limits, len(dense)+16, dense); err != nil || failure != nil || len(fits.Print) <= len(dense) {
		t.Fatalf("the dense text with room: %+v %v", failure, err)
	}
	if _, failure, err := Prepare(profile, limits.Limits, len(dense), dense); err != nil || failure == nil || *failure != (SyntaxError{Code: CodeSyntaxTooLong}) {
		t.Fatalf("a print longer than the bound: %+v %v", failure, err)
	}
	if _, _, err := Prepare(profile, Limits{}, limits.TextBytes, text); kind(err) != "invalid" {
		t.Fatalf("invalid limits: %v", err)
	}
}
