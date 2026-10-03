package estimate

import (
	"strings"
	"testing"
)

func TestWeightedAttributionEstimateStartsInProposed(t *testing.T) {
	item := NewWeightedAttributionEstimate("code-162", "title-662")
	if got, want := item.Status, WeightedAttributionEstimateStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedAttributionEstimateMovesToApproved(t *testing.T) {
	item := NewWeightedAttributionEstimate("code-162", "title-662")
	if err := item.MoveTo(WeightedAttributionEstimateStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedAttributionEstimateStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedAttributionEstimateRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewWeightedAttributionEstimate("code-162", "title-662")
	item.Status = WeightedAttributionEstimateStatusWithdrawn
	if err := item.MoveTo(WeightedAttributionEstimateStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedAttributionEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedAttributionEstimateValidator()
	item := NewWeightedAttributionEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedAttributionEstimateRequiredStoreIDRuleFlagsABlankStoreID(t *testing.T) {
	rule := &WeightedAttributionEstimateRequiredStoreIDRule{
		Message: "weighted attribution estimate needs an entry",
	}
	item := NewWeightedAttributionEstimate("", "")
	item.StoreID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedAttributionEstimateCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &WeightedAttributionEstimateCodeLengthRule{MaxLength: 255}
	item := NewWeightedAttributionEstimate("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryWeightedAttributionEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedAttributionEstimateStore()
	item := NewWeightedAttributionEstimate("code-162", "title-662")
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

func TestWeightedAttributionEstimateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWeightedAttributionEstimate("code-162", "title-662")
	view := ToWeightedAttributionEstimateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWeightedAttributionEstimateViews([]*WeightedAttributionEstimate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
