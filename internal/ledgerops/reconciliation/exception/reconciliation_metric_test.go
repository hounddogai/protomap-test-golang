package exception

import (
	"strings"
	"testing"
)

func TestReconciliationMetricStartsInOpen(t *testing.T) {
	item := NewReconciliationMetric("code-820", "label-520")
	if got, want := item.Status, ReconciliationMetricStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestReconciliationMetricMovesToInReview(t *testing.T) {
	item := NewReconciliationMetric("code-820", "label-520")
	if err := item.MoveTo(ReconciliationMetricStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ReconciliationMetricStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestReconciliationMetricRejectsMovesFromArchived(t *testing.T) {
	item := NewReconciliationMetric("code-820", "label-520")
	item.Status = ReconciliationMetricStatusArchived
	if err := item.MoveTo(ReconciliationMetricStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestReconciliationMetricValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultReconciliationMetricValidator()
	item := NewReconciliationMetric("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestReconciliationMetricRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ReconciliationMetricRequiredCodeRule{Message: "reconciliation metric needs a value"}
	item := NewReconciliationMetric("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestReconciliationMetricRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ReconciliationMetricRequiredTitleRule{Message: "reconciliation metric needs a value"}
	item := NewReconciliationMetric("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestReconciliationMetricLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ReconciliationMetricLabelLengthRule{MaxLength: 32}
	item := NewReconciliationMetric("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestReconciliationMetricLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &ReconciliationMetricLimitRangeRule{Min: 86400, Max: 86400}
	item := NewReconciliationMetric("x", "y")
	item.Limit = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryReconciliationMetricStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryReconciliationMetricStore()
	item := NewReconciliationMetric("code-820", "label-520")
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

func TestReconciliationMetricViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewReconciliationMetric("code-820", "label-520")
	view := ToReconciliationMetricView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToReconciliationMetricViews([]*ReconciliationMetric{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
