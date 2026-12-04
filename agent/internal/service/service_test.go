package service

import "testing"

func TestDisplayNameFor(t *testing.T) {
	if got := DisplayNameFor(Name); got != DisplayName {
		t.Fatalf("default display name = %q, want %q", got, DisplayName)
	}
	want := DisplayName + " (nginx-2)"
	if got := DisplayNameFor("nginx-2"); got != want {
		t.Fatalf("custom display name = %q, want %q", got, want)
	}
}