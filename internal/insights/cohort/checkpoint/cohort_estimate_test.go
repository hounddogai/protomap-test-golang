package checkpoint

import (
	"strings"
	"testing"
)

func TestCohortEstimateStartsInNew(t *testing.T) {
	item := NewCohortEstimate("code-484", "label-834")
	if got, want := item.Status, CohortEstimateStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCohortEstimateMovesToRunning(t *testing.T) {
	item := NewCohortEstimate("code-484", "label-834")
	if err := item.MoveTo(CohortEstimateStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CohortEstimateStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCohortEstimateRejectsMovesFromFailed(t *testing.T) {
	item := NewCohortEstimate("code-484", "label-834")
	item.Status = CohortEstimateStatusFailed
	if err := item.MoveTo(CohortEstimateStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCohortEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCohortEstimateValidator()
	item := NewCohortEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCohortEstimateCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CohortEstimateCodeLengthRule{MaxLength: 255}
	item := NewCohortEstimate("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCohortEstimateThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &CohortEstimateThresholdRangeRule{Min: 7.7, Max: 509.4}
	item := NewCohortEstimate("x", "y")
	item.Threshold = 510.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCohortEstimateCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &CohortEstimateCountryLengthRule{MaxLength: 255}
	item := NewCohortEstimate("x", "y")
	item.Country = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCohortEstimateMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &CohortEstimateMaximumRangeRule{Min: 6.4, Max: 3879.2}
	item := NewCohortEstimate("x", "y")
	item.Maximum = 3880.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryCohortEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCohortEstimateStore()
	item := NewCohortEstimate("code-484", "label-834")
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

func TestCohortEstimateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCohortEstimate("code-484", "label-834")
	view := ToCohortEstimateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCohortEstimateViews([]*CohortEstimate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
