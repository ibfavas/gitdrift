package localgit

import "testing"

func TestParseStashLine(t *testing.T) {
	got := ParseStashLine("stash@{0}: On main: wip local tweak")
	if got.Ref != "stash@{0}" || got.Message != "On main: wip local tweak" {
		t.Fatalf("ParseStashLine = %+v", got)
	}
	got = ParseStashLine("stash@{1}: WIP on feature: abc123 msg")
	if got.Ref != "stash@{1}" || got.Message != "WIP on feature: abc123 msg" {
		t.Fatalf("ParseStashLine colon msg = %+v", got)
	}
	got = ParseStashLine("plain-line")
	if got.Ref != "plain-line" || got.Message != "" {
		t.Fatalf("ParseStashLine plain = %+v", got)
	}
}

func TestSanitizeStashMessage(t *testing.T) {
	msg, err := SanitizeStashMessage("")
	if err != nil || msg != "gitdrift stash" {
		t.Fatalf("empty message = %q, %v", msg, err)
	}
	msg, err = SanitizeStashMessage("  wip before pull  ")
	if err != nil || msg != "wip before pull" {
		t.Fatalf("trimmed message = %q, %v", msg, err)
	}
	if _, err := SanitizeStashMessage("line1\nline2"); err == nil {
		t.Error("expected newline message to be rejected")
	}
	if _, err := SanitizeStashMessage("bad\x00byte"); err == nil {
		t.Error("expected control character message to be rejected")
	}
	long := make([]byte, 201)
	for i := range long {
		long[i] = 'a'
	}
	if _, err := SanitizeStashMessage(string(long)); err == nil {
		t.Error("expected overlong message to be rejected")
	}
}
