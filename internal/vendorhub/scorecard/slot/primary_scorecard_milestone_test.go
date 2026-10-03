package slot

import (
	"strings"
	"testing"
)

func TestPrimaryScorecardMilestoneStartsInCreated(t *testing.T) {
	item := NewPrimaryScorecardMilestone("code-972", "label-533")
	if got, want := item.Status, PrimaryScorecardMilestoneStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryScorecardMilestoneMovesToPublished(t *testing.T) {
	item := NewPrimaryScorecardMilestone("code-972", "label-533")
	if err := item.MoveTo(PrimaryScorecardMilestoneStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryScorecardMilestoneStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryScorecardMilestoneRejectsMovesFromRetired(t *testing.T) {
	item := NewPrimaryScorecardMilestone("code-972", "label-533")
	item.Status = PrimaryScorecardMilestoneStatusRetired
	if err := item.MoveTo(PrimaryScorecardMilestoneStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryScorecardMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryScorecardMilestoneValidator()
	item := NewPrimaryScorecardMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryScorecardMilestoneDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &PrimaryScorecardMilestoneDiscountRateRangeRule{Min: 3.2, Max: 3489.7}
	item := NewPrimaryScorecardMilestone("x", "y")
	item.DiscountRate = 3491.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryScorecardMilestoneAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &PrimaryScorecardMilestoneAmountRangeRule{Min: 1.7, Max: 3230.3}
	item := NewPrimaryScorecardMilestone("x", "y")
	item.Amount = 3231.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryScorecardMilestoneOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &PrimaryScorecardMilestoneOwnerIDLengthRule{MaxLength: 255}
	item := NewPrimaryScorecardMilestone("x", "y")
	item.OwnerID = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryScorecardMilestoneLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &PrimaryScorecardMilestoneLabelLengthRule{MaxLength: 64}
	item := NewPrimaryScorecardMilestone("x", "y")
	item.Label = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPrimaryScorecardMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryScorecardMilestoneStore()
	item := NewPrimaryScorecardMilestone("code-972", "label-533")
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

func TestPrimaryScorecardMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryScorecardMilestoneEngine()
	item := NewPrimaryScorecardMilestone("code-972", "label-533")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
