package plan

import (
	"testing"
)

func TestPayoutHoldScoreStartsInPlanned(t *testing.T) {
	item := NewPayoutHoldScore("code-318", "name-561")
	if got, want := item.Status, PayoutHoldScoreStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPayoutHoldScoreMovesToScheduled(t *testing.T) {
	item := NewPayoutHoldScore("code-318", "name-561")
	if err := item.MoveTo(PayoutHoldScoreStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PayoutHoldScoreStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPayoutHoldScoreRejectsMovesFromCancelled(t *testing.T) {
	item := NewPayoutHoldScore("code-318", "name-561")
	item.Status = PayoutHoldScoreStatusCancelled
	if err := item.MoveTo(PayoutHoldScoreStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryPayoutHoldScoreStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPayoutHoldScoreStore()
	item := NewPayoutHoldScore("code-318", "name-561")
	store.Save(item)
	found, ok := store.Find(item.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, item.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}
