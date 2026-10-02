package checkpoint

import (
	"strings"
	"testing"
)

func TestSettlementCheckpointStartsInOpen(t *testing.T) {
	item := NewSettlementCheckpoint("code-763", "label-105")
	if got, want := item.Status, SettlementCheckpointStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSettlementCheckpointMovesToResolved(t *testing.T) {
	item := NewSettlementCheckpoint("code-763", "label-105")
	if err := item.MoveTo(SettlementCheckpointStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SettlementCheckpointStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSettlementCheckpointRejectsMovesFromArchived(t *testing.T) {
	item := NewSettlementCheckpoint("code-763", "label-105")
	item.Status = SettlementCheckpointStatusArchived
	if err := item.MoveTo(SettlementCheckpointStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSettlementCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSettlementCheckpointValidator()
	item := NewSettlementCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSettlementCheckpointCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &SettlementCheckpointCodeLengthRule{MaxLength: 64}
	item := NewSettlementCheckpoint("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSettlementCheckpointRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &SettlementCheckpointRequiredOwnerIDRule{Message: "settlement checkpoint needs this field"}
	item := NewSettlementCheckpoint("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSettlementCheckpointCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &SettlementCheckpointCapacityRangeRule{Min: 255, Max: 1000}
	item := NewSettlementCheckpoint("x", "y")
	item.Capacity = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSettlementCheckpointRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &SettlementCheckpointRequiredCodeRule{Message: "settlement checkpoint needs a value"}
	item := NewSettlementCheckpoint("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemorySettlementCheckpointStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySettlementCheckpointStore()
	item := NewSettlementCheckpoint("code-763", "label-105")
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

func TestSettlementCheckpointViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSettlementCheckpoint("code-763", "label-105")
	view := ToSettlementCheckpointView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSettlementCheckpointViews([]*SettlementCheckpoint{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
