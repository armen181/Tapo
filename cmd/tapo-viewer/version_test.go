package main

import "testing"

func TestVersion_StampedWins(t *testing.T) {
	old := buildVersion
	t.Cleanup(func() { buildVersion = old })
	buildVersion = "v0.1.0"
	if v := version(); v != "v0.1.0" {
		t.Fatalf("version() = %q, want the stamped v0.1.0", v)
	}
	buildVersion = ""
	if v := version(); v == "v0.1.0" {
		t.Fatalf("version() = %q without a stamp", v)
	}
}
