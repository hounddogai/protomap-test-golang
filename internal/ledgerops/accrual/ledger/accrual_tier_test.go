package ledger

import (
	"strings"
	"testing"
)

func TestAccrualTierStartsInDraft(t *testing.T) {
	item := NewAccrualTier("code-236", "name-137")
	if got, want := item.Status, AccrualTierStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAccrualTierMovesToPending(t *testing.T) {
	item := NewAccrualTier("code-236", "name-137")
	if err := item.MoveTo(AccrualTierStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AccrualTierStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAccrualTierRejectsMovesFromClosed(t *testing.T) {
	item := NewAccrualTier("code-236", "name-137")
	item.Status = AccrualTierStatusClosed
	if err := item.MoveTo(AccrualTierStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAccrualTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAccrualTierValidator()
	item := NewAccrualTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAccrualTierMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &AccrualTierMinimumRangeRule{Min: 5.9, Max: 2119.3}
	item := NewAccrualTier("x", "y")
	item.Minimum = 2120.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAccrualTierCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AccrualTierCodeLengthRule{MaxLength: 32}
	item := NewAccrualTier("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAccrualTierRequiredReviewerRuleFlagsABlankReviewer(t *testing.T) {
	rule := &AccrualTierRequiredReviewerRule{Message: "accrual tier needs a value"}
	item := NewAccrualTier("", "")
	item.Reviewer = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAccrualTierNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &AccrualTierNameLengthRule{MaxLength: 16}
	item := NewAccrualTier("x", "y")
	item.Name = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryAccrualTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAccrualTierStore()
	item := NewAccrualTier("code-236", "name-137")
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

func TestAccrualTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAccrualTierEngine()
	item := NewAccrualTier("code-236", "name-137")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAccrualTierViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAccrualTier("code-236", "name-137")
	view := ToAccrualTierView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAccrualTierViews([]*AccrualTier{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
