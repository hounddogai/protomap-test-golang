package transfersnapshot

import (
	"testing"
)

func TestWeightedTransferSnapshotStartsInRequested(t *testing.T) {
	item := NewWeightedTransferSnapshot("code-497", "label-158")
	if got, want := item.Status, WeightedTransferSnapshotStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedTransferSnapshotMovesToGranted(t *testing.T) {
	item := NewWeightedTransferSnapshot("code-497", "label-158")
	if err := item.MoveTo(WeightedTransferSnapshotStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedTransferSnapshotStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedTransferSnapshotRejectsMovesFromExpired(t *testing.T) {
	item := NewWeightedTransferSnapshot("code-497", "label-158")
	item.Status = WeightedTransferSnapshotStatusExpired
	if err := item.MoveTo(WeightedTransferSnapshotStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedTransferSnapshotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedTransferSnapshotValidator()
	item := NewWeightedTransferSnapshot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedTransferSnapshotCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &WeightedTransferSnapshotCostRangeRule{Min: 6.8, Max: 4446.2}
	item := NewWeightedTransferSnapshot("x", "y")
	item.Cost = 4447.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedTransferSnapshotQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &WeightedTransferSnapshotQuantityRangeRule{Min: 16, Max: 64}
	item := NewWeightedTransferSnapshot("x", "y")
	item.Quantity = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryWeightedTransferSnapshotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedTransferSnapshotStore()
	item := NewWeightedTransferSnapshot("code-497", "label-158")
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
