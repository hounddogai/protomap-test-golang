package claim

import (
	"testing"
)

func TestScorecardReservationStartsInDraft(t *testing.T) {
	item := NewScorecardReservation("code-533", "name-105")
	if got, want := item.Status, ScorecardReservationStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScorecardReservationMovesToActive(t *testing.T) {
	item := NewScorecardReservation("code-533", "name-105")
	if err := item.MoveTo(ScorecardReservationStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScorecardReservationStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScorecardReservationRejectsMovesFromClosed(t *testing.T) {
	item := NewScorecardReservation("code-533", "name-105")
	item.Status = ScorecardReservationStatusClosed
	if err := item.MoveTo(ScorecardReservationStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryScorecardReservationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScorecardReservationStore()
	item := NewScorecardReservation("code-533", "name-105")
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
