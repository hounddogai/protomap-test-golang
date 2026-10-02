package slot

import (
	"testing"
)

func TestScheduledShipFromStorePolicyStartsInCreated(t *testing.T) {
	item := NewScheduledShipFromStorePolicy("code-166", "name-337")
	if got, want := item.Status, ScheduledShipFromStorePolicyStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledShipFromStorePolicyMovesToRetired(t *testing.T) {
	item := NewScheduledShipFromStorePolicy("code-166", "name-337")
	if err := item.MoveTo(ScheduledShipFromStorePolicyStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledShipFromStorePolicyStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledShipFromStorePolicyRejectsMovesFromRetired(t *testing.T) {
	item := NewScheduledShipFromStorePolicy("code-166", "name-337")
	item.Status = ScheduledShipFromStorePolicyStatusRetired
	if err := item.MoveTo(ScheduledShipFromStorePolicyStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}
