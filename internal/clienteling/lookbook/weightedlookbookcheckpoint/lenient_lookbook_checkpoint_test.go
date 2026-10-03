package weightedlookbookcheckpoint

import (
	"testing"
)

func TestLenientLookbookCheckpointStartsInOpen(t *testing.T) {
	item := NewLenientLookbookCheckpoint("code-862", "title-73")
	if got, want := item.Status, LenientLookbookCheckpointStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientLookbookCheckpointMovesToInReview(t *testing.T) {
	item := NewLenientLookbookCheckpoint("code-862", "title-73")
	if err := item.MoveTo(LenientLookbookCheckpointStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientLookbookCheckpointStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientLookbookCheckpointRejectsMovesFromArchived(t *testing.T) {
	item := NewLenientLookbookCheckpoint("code-862", "title-73")
	item.Status = LenientLookbookCheckpointStatusArchived
	if err := item.MoveTo(LenientLookbookCheckpointStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}
