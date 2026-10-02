package ids

import (
	"testing"
)

func TestPadsSequenceNumbers(t *testing.T) {
	if got, want := NewID("inv", 42), "INV-000042"; got != want {
		t.Errorf("id: got %v, want %v", got, want)
	}
	if !(IsReference("INV-000042", "inv")) {
		t.Errorf("unexpected reference")
	}
}
