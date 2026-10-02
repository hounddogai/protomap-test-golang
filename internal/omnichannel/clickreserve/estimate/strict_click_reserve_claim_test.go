package estimate

import (
	"testing"
)

func TestStrictClickReserveClaimStartsInPlanned(t *testing.T) {
	item := NewStrictClickReserveClaim("code-628", "name-195")
	if got, want := item.Status, StrictClickReserveClaimStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStrictClickReserveClaimMovesToScheduled(t *testing.T) {
	item := NewStrictClickReserveClaim("code-628", "name-195")
	if err := item.MoveTo(StrictClickReserveClaimStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StrictClickReserveClaimStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStrictClickReserveClaimRejectsMovesFromCancelled(t *testing.T) {
	item := NewStrictClickReserveClaim("code-628", "name-195")
	item.Status = StrictClickReserveClaimStatusCancelled
	if err := item.MoveTo(StrictClickReserveClaimStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryStrictClickReserveClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStrictClickReserveClaimStore()
	item := NewStrictClickReserveClaim("code-628", "name-195")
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
