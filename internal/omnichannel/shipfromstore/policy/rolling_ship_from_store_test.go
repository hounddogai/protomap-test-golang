package policy

import (
	"testing"
)

func TestRollingShipFromStorePolicyStartsInNew(t *testing.T) {
	item := NewRollingShipFromStorePolicy("code-813", "title-326")
	if got, want := item.Status, RollingShipFromStorePolicyStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingShipFromStorePolicyMovesToQueued(t *testing.T) {
	item := NewRollingShipFromStorePolicy("code-813", "title-326")
	if err := item.MoveTo(RollingShipFromStorePolicyStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingShipFromStorePolicyStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingShipFromStorePolicyRejectsMovesFromFailed(t *testing.T) {
	item := NewRollingShipFromStorePolicy("code-813", "title-326")
	item.Status = RollingShipFromStorePolicyStatusFailed
	if err := item.MoveTo(RollingShipFromStorePolicyStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}
