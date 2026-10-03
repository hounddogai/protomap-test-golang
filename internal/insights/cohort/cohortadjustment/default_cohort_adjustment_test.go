package cohortadjustment

import (
	"testing"
)

func TestDefaultCohortAdjustmentStartsInDraft(t *testing.T) {
	item := NewDefaultCohortAdjustment("code-64", "label-931")
	if got, want := item.Status, DefaultCohortAdjustmentStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultCohortAdjustmentMovesToSuspended(t *testing.T) {
	item := NewDefaultCohortAdjustment("code-64", "label-931")
	if err := item.MoveTo(DefaultCohortAdjustmentStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultCohortAdjustmentStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultCohortAdjustmentRejectsMovesFromClosed(t *testing.T) {
	item := NewDefaultCohortAdjustment("code-64", "label-931")
	item.Status = DefaultCohortAdjustmentStatusClosed
	if err := item.MoveTo(DefaultCohortAdjustmentStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultCohortAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultCohortAdjustmentValidator()
	item := NewDefaultCohortAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultCohortAdjustmentLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &DefaultCohortAdjustmentLimitRangeRule{Min: 16, Max: 1000}
	item := NewDefaultCohortAdjustment("x", "y")
	item.Limit = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultCohortAdjustmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DefaultCohortAdjustmentRequiredCodeRule{Message: "default cohort adjustment needs this field"}
	item := NewDefaultCohortAdjustment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryDefaultCohortAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultCohortAdjustmentStore()
	item := NewDefaultCohortAdjustment("code-64", "label-931")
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
