package flags

import (
	"testing"
)

func TestHonorsAllowLists(t *testing.T) {
	registry := NewRegistry()
	registry.Register(&Flag{Name: "beta", Enabled: true, Strategy: &AllowListStrategy{Subjects: []string{"tenant-a"}}})
	if !(registry.Enabled("beta", "tenant-a")) {
		t.Errorf("unexpected tenant-a")
	}
	if !(!registry.Enabled("beta", "tenant-b")) {
		t.Errorf("unexpected tenant-b")
	}
	if !(!registry.Enabled("missing", "tenant-a")) {
		t.Errorf("unexpected missing flag")
	}
}
