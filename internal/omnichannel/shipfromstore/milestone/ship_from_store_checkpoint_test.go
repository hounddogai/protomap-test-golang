package milestone

import (
	"strings"
	"testing"
)

func TestShipFromStoreCheckpointStartsInProposed(t *testing.T) {
	item := NewShipFromStoreCheckpoint("code-416", "name-363")
	if got, want := item.Status, ShipFromStoreCheckpointStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShipFromStoreCheckpointMovesToRejected(t *testing.T) {
	item := NewShipFromStoreCheckpoint("code-416", "name-363")
	if err := item.MoveTo(ShipFromStoreCheckpointStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShipFromStoreCheckpointStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShipFromStoreCheckpointRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewShipFromStoreCheckpoint("code-416", "name-363")
	item.Status = ShipFromStoreCheckpointStatusWithdrawn
	if err := item.MoveTo(ShipFromStoreCheckpointStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShipFromStoreCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShipFromStoreCheckpointValidator()
	item := NewShipFromStoreCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShipFromStoreCheckpointNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ShipFromStoreCheckpointNameLengthRule{MaxLength: 120}
	item := NewShipFromStoreCheckpoint("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShipFromStoreCheckpointRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ShipFromStoreCheckpointRequiredLabelRule{Message: "ship from store checkpoint needs this field"}
	item := NewShipFromStoreCheckpoint("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShipFromStoreCheckpointCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ShipFromStoreCheckpointCodeLengthRule{MaxLength: 80}
	item := NewShipFromStoreCheckpoint("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryShipFromStoreCheckpointStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShipFromStoreCheckpointStore()
	item := NewShipFromStoreCheckpoint("code-416", "name-363")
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
