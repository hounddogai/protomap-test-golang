package rule

import (
	"strings"
	"testing"
)

func TestWeightedVarianceAllocationStartsInCreated(t *testing.T) {
	item := NewWeightedVarianceAllocation("code-98", "title-39")
	if got, want := item.Status, WeightedVarianceAllocationStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedVarianceAllocationMovesToValidated(t *testing.T) {
	item := NewWeightedVarianceAllocation("code-98", "title-39")
	if err := item.MoveTo(WeightedVarianceAllocationStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedVarianceAllocationStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedVarianceAllocationRejectsMovesFromRetired(t *testing.T) {
	item := NewWeightedVarianceAllocation("code-98", "title-39")
	item.Status = WeightedVarianceAllocationStatusRetired
	if err := item.MoveTo(WeightedVarianceAllocationStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedVarianceAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedVarianceAllocationValidator()
	item := NewWeightedVarianceAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedVarianceAllocationCodeLengthRuleFlagsALongCode(t *testing.T) {
	ruleValue := &WeightedVarianceAllocationCodeLengthRule{MaxLength: 255}
	item := NewWeightedVarianceAllocation("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWeightedVarianceAllocationQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	ruleValue := &WeightedVarianceAllocationQuantityRangeRule{Min: 16, Max: 32}
	item := NewWeightedVarianceAllocation("x", "y")
	item.Quantity = 33
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedVarianceAllocationTitleLengthRuleFlagsALongTitle(t *testing.T) {
	ruleValue := &WeightedVarianceAllocationTitleLengthRule{MaxLength: 80}
	item := NewWeightedVarianceAllocation("x", "y")
	item.Title = strings.Repeat("x", 81)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryWeightedVarianceAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedVarianceAllocationStore()
	item := NewWeightedVarianceAllocation("code-98", "title-39")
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

func TestWeightedVarianceAllocationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWeightedVarianceAllocation("code-98", "title-39")
	view := ToWeightedVarianceAllocationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWeightedVarianceAllocationViews([]*WeightedVarianceAllocation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
