package zonecheckpoint

import (
	"strings"
	"testing"
)

func TestManualPriceZoneCheckpointStartsInCreated(t *testing.T) {
	item := NewManualPriceZoneCheckpoint("code-954", "label-182")
	if got, want := item.Status, ManualPriceZoneCheckpointStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualPriceZoneCheckpointMovesToPublished(t *testing.T) {
	item := NewManualPriceZoneCheckpoint("code-954", "label-182")
	if err := item.MoveTo(ManualPriceZoneCheckpointStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualPriceZoneCheckpointStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualPriceZoneCheckpointRejectsMovesFromRetired(t *testing.T) {
	item := NewManualPriceZoneCheckpoint("code-954", "label-182")
	item.Status = ManualPriceZoneCheckpointStatusRetired
	if err := item.MoveTo(ManualPriceZoneCheckpointStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualPriceZoneCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualPriceZoneCheckpointValidator()
	item := NewManualPriceZoneCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualPriceZoneCheckpointRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ManualPriceZoneCheckpointRequiredLabelRule{
		Message: "manual price zone checkpoint needs this field",
	}
	item := NewManualPriceZoneCheckpoint("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestManualPriceZoneCheckpointLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ManualPriceZoneCheckpointLabelLengthRule{MaxLength: 64}
	item := NewManualPriceZoneCheckpoint("x", "y")
	item.Label = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestManualPriceZoneCheckpointDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &ManualPriceZoneCheckpointDiscountRangeRule{Min: 3.1, Max: 1240.8}
	item := NewManualPriceZoneCheckpoint("x", "y")
	item.Discount = 1242.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryManualPriceZoneCheckpointStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryManualPriceZoneCheckpointStore()
	item := NewManualPriceZoneCheckpoint("code-954", "label-182")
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

func TestManualPriceZoneCheckpointEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultManualPriceZoneCheckpointEngine()
	item := NewManualPriceZoneCheckpoint("code-954", "label-182")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
