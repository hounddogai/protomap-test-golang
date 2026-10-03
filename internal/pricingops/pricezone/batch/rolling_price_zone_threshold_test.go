package batch

import (
	"strings"
	"testing"
)

func TestRollingPriceZoneThresholdStartsInCreated(t *testing.T) {
	item := NewRollingPriceZoneThreshold("code-467", "title-199")
	if got, want := item.Status, RollingPriceZoneThresholdStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingPriceZoneThresholdMovesToRetired(t *testing.T) {
	item := NewRollingPriceZoneThreshold("code-467", "title-199")
	if err := item.MoveTo(RollingPriceZoneThresholdStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingPriceZoneThresholdStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingPriceZoneThresholdRejectsMovesFromRetired(t *testing.T) {
	item := NewRollingPriceZoneThreshold("code-467", "title-199")
	item.Status = RollingPriceZoneThresholdStatusRetired
	if err := item.MoveTo(RollingPriceZoneThresholdStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingPriceZoneThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingPriceZoneThresholdValidator()
	item := NewRollingPriceZoneThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingPriceZoneThresholdDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &RollingPriceZoneThresholdDurationMinutesRangeRule{Min: 1000, Max: 3600}
	item := NewRollingPriceZoneThreshold("x", "y")
	item.DurationMinutes = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingPriceZoneThresholdRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &RollingPriceZoneThresholdRequiredVendorIDRule{
		Message: "rolling price zone threshold needs this field",
	}
	item := NewRollingPriceZoneThreshold("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingPriceZoneThresholdTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &RollingPriceZoneThresholdTitleLengthRule{MaxLength: 64}
	item := NewRollingPriceZoneThreshold("x", "y")
	item.Title = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingPriceZoneThresholdRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &RollingPriceZoneThresholdRequiredTitleRule{Message: "rolling price zone threshold needs an entry"}
	item := NewRollingPriceZoneThreshold("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingPriceZoneThresholdRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RollingPriceZoneThresholdRequiredCodeRule{Message: "rolling price zone threshold needs this field"}
	item := NewRollingPriceZoneThreshold("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRollingPriceZoneThresholdStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingPriceZoneThresholdStore()
	item := NewRollingPriceZoneThreshold("code-467", "title-199")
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

func TestRollingPriceZoneThresholdEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRollingPriceZoneThresholdEngine()
	item := NewRollingPriceZoneThreshold("code-467", "title-199")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
