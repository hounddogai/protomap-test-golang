package reservation

import (
	"testing"
)

func TestOnboardingReservationStartsInProposed(t *testing.T) {
	item := NewOnboardingReservation("code-931", "name-689")
	if got, want := item.Status, OnboardingReservationStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOnboardingReservationMovesToApproved(t *testing.T) {
	item := NewOnboardingReservation("code-931", "name-689")
	if err := item.MoveTo(OnboardingReservationStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OnboardingReservationStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOnboardingReservationRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewOnboardingReservation("code-931", "name-689")
	item.Status = OnboardingReservationStatusWithdrawn
	if err := item.MoveTo(OnboardingReservationStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryOnboardingReservationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOnboardingReservationStore()
	item := NewOnboardingReservation("code-931", "name-689")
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
