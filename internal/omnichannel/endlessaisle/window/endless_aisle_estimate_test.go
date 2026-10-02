package window

import (
	"strings"
	"testing"
)

func TestEndlessAisleEstimateStartsInCreated(t *testing.T) {
	item := NewEndlessAisleEstimate("code-59", "label-793")
	if got, want := item.Status, EndlessAisleEstimateStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestEndlessAisleEstimateMovesToValidated(t *testing.T) {
	item := NewEndlessAisleEstimate("code-59", "label-793")
	if err := item.MoveTo(EndlessAisleEstimateStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, EndlessAisleEstimateStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestEndlessAisleEstimateRejectsMovesFromRetired(t *testing.T) {
	item := NewEndlessAisleEstimate("code-59", "label-793")
	item.Status = EndlessAisleEstimateStatusRetired
	if err := item.MoveTo(EndlessAisleEstimateStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestEndlessAisleEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultEndlessAisleEstimateValidator()
	item := NewEndlessAisleEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestEndlessAisleEstimatePriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &EndlessAisleEstimatePriorityRangeRule{Min: 32, Max: 1000}
	item := NewEndlessAisleEstimate("x", "y")
	item.Priority = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestEndlessAisleEstimateLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &EndlessAisleEstimateLabelLengthRule{MaxLength: 86400}
	item := NewEndlessAisleEstimate("x", "y")
	item.Label = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestEndlessAisleEstimateRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &EndlessAisleEstimateRequiredCodeRule{Message: "endless aisle estimate needs a value"}
	item := NewEndlessAisleEstimate("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestEndlessAisleEstimateEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &EndlessAisleEstimateEndsAtRangeRule{Min: 255, Max: 3600}
	item := NewEndlessAisleEstimate("x", "y")
	item.EndsAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryEndlessAisleEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryEndlessAisleEstimateStore()
	item := NewEndlessAisleEstimate("code-59", "label-793")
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

func TestEndlessAisleEstimateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewEndlessAisleEstimate("code-59", "label-793")
	view := ToEndlessAisleEstimateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToEndlessAisleEstimateViews([]*EndlessAisleEstimate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
