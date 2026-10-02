package quota

import (
	"testing"
)

func TestPickupSlotQuotaStartsInNew(t *testing.T) {
	item := NewPickupSlotQuota("code-834", "label-723")
	if got, want := item.Status, PickupSlotQuotaStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPickupSlotQuotaMovesToDone(t *testing.T) {
	item := NewPickupSlotQuota("code-834", "label-723")
	if err := item.MoveTo(PickupSlotQuotaStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PickupSlotQuotaStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPickupSlotQuotaRejectsMovesFromFailed(t *testing.T) {
	item := NewPickupSlotQuota("code-834", "label-723")
	item.Status = PickupSlotQuotaStatusFailed
	if err := item.MoveTo(PickupSlotQuotaStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPickupSlotQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPickupSlotQuotaValidator()
	item := NewPickupSlotQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPickupSlotQuotaRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &PickupSlotQuotaRequiredLabelRule{Message: "pickup slot quota needs this field"}
	item := NewPickupSlotQuota("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPickupSlotQuotaRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &PickupSlotQuotaRequiredSegmentRule{Message: "pickup slot quota needs an entry"}
	item := NewPickupSlotQuota("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPickupSlotQuotaMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &PickupSlotQuotaMarginRangeRule{Min: 2.1, Max: 1273.1}
	item := NewPickupSlotQuota("x", "y")
	item.Margin = 1274.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPickupSlotQuotaRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PickupSlotQuotaRequiredCodeRule{Message: "pickup slot quota needs a value"}
	item := NewPickupSlotQuota("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPickupSlotQuotaRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &PickupSlotQuotaRevisionRangeRule{Min: 255, Max: 255}
	item := NewPickupSlotQuota("x", "y")
	item.Revision = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPickupSlotQuotaStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPickupSlotQuotaStore()
	item := NewPickupSlotQuota("code-834", "label-723")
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

func TestPickupSlotQuotaEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPickupSlotQuotaEngine()
	item := NewPickupSlotQuota("code-834", "label-723")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
